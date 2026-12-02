package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/gigabytegrove/npm-improved/v2/identity"
	"github.com/gigabytegrove/npm-improved/v2/persistence"
	"github.com/gigabytegrove/npm-improved/v2/routing"
)

const setupMarker = ".setup-incomplete"
const factorKeyFile = "factor.key"

func syncDirectory(path string) error {
	d, err := os.Open(path)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

func writePrivateNew(path string, content []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return err
	}
	_, err = f.Write(content)
	if err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return syncDirectory(filepath.Dir(path))
}

func readFactorVault(root string) (*identity.FactorVault, error) {
	f, err := os.OpenFile(filepath.Join(root, factorKeyFile), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, errors.New("factor key unavailable")
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() != 32 {
		return nil, errors.New("invalid factor key storage")
	}
	stat, ok := st.Sys().(*syscall.Stat_t)
	if !ok || stat.Nlink != 1 {
		return nil, errors.New("invalid factor key ownership")
	}
	key, err := io.ReadAll(io.LimitReader(f, 33))
	defer clear(key)
	if err != nil || len(key) != 32 {
		return nil, errors.New("invalid factor key")
	}
	return identity.NewFactorVault(key)
}

func setupIdentityOK(s string, max int) bool {
	return s != "" && len(s) <= max && utf8.ValidString(s) && strings.TrimSpace(s) == s && !strings.ContainsAny(s, "\x00\r\n")
}

// setupTestNode is intentionally explicit and restricted to a private, empty
// disposable data root. It will never migrate or overwrite existing data.
// The password arrives only on stdin (EOF-terminated; one optional newline).
func setupTestNode(c config, input io.Reader) error {
	// Refuse terminal input to avoid echoing the password on a console.
	if f, ok := input.(*os.File); ok {
		st, err := f.Stat()
		if err != nil || st.Mode()&os.ModeCharDevice != 0 {
			return errors.New("supply initial password through a protected stdin pipe")
		}
	}
	adminName := os.Getenv("NPMI_INITIAL_ADMIN")
	origin, err := url.Parse(os.Getenv("NPMI_ADMIN_ORIGIN"))
	if err != nil || origin.Scheme != "https" || origin.Hostname() == "" || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.ForceQuery || origin.Fragment != "" || c.Transport != "https" || !setupIdentityOK(c.DatabaseNode, 64) || !setupIdentityOK(adminName, 128) {
		return errors.New("explicit HTTPS Admin origin, node identity and initial administrator required")
	}
	if !filepath.IsAbs(c.Data) || filepath.Clean(c.Data) != c.Data || c.Data == "/" || c.Conf != filepath.Join(c.Data, "runtime", "active.conf") {
		return errors.New("test-node configuration must use the dedicated data root/runtime/active.conf")
	}
	resolved, err := filepath.EvalSymlinks(c.Data)
	if err != nil || resolved != c.Data {
		return errors.New("test-node root must not traverse symlinks")
	}
	st, err := os.Lstat(c.Data)
	if err != nil || !st.IsDir() || st.Mode().Perm() != 0700 {
		return errors.New("test-node root must be an existing private 0700 directory")
	}
	entries, err := os.ReadDir(c.Data)
	if err != nil || len(entries) != 0 {
		return errors.New("test-node setup requires an empty data root")
	}
	runtime, err := trafficRuntime(c)
	if err != nil {
		return err
	}
	password, err := io.ReadAll(io.LimitReader(input, identity.MaxPasswordBytes+2))
	defer clear(password)
	if err != nil || len(password) > identity.MaxPasswordBytes+1 {
		return identity.ErrPasswordPolicy
	}
	password = bytes.TrimSuffix(password, []byte{'\n'})
	verifier, err := identity.HashPassword(password)
	if err != nil {
		return err
	}
	defer clear(verifier)
	var accountID, revision [16]byte
	var key [32]byte
	defer clear(key[:])
	for _, material := range [][]byte{accountID[:], revision[:], key[:]} {
		if _, err = rand.Read(material); err != nil {
			return err
		}
	}
	desired := routing.Config{}
	payload, err := routing.EncodeConfig(desired)
	if err != nil {
		return err
	}
	generated, err := routing.Render(runtime, desired, hex.EncodeToString(revision[:]))
	if err != nil {
		return err
	}
	// Publish a durable incomplete marker before changing any storage. A
	// second setup or ordinary supervisor start cannot silently use it.
	if err = writePrivateNew(filepath.Join(c.Data, setupMarker), []byte("test-node setup incomplete\n")); err != nil {
		return err
	}
	for _, dir := range []string{runtime.Root, filepath.Join(c.Data, persistence.SQLiteDirectory)} {
		if err = os.Mkdir(dir, 0700); err != nil {
			return errors.New("test-node directory creation failed; incomplete marker retained")
		}
	}
	if err = syncDirectory(c.Data); err != nil {
		return err
	}
	if err = writePrivateNew(c.Conf, generated); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err = exec.CommandContext(ctx, c.Nginx, "-t", "-c", c.Conf).Run(); err != nil {
		return errors.New("initial NGINX configuration failed validation; incomplete marker retained")
	}
	if err = writePrivateNew(filepath.Join(c.Data, factorKeyFile), key[:]); err != nil {
		return err
	}
	if err = writePrivateNew(filepath.Join(c.Data, persistence.SQLiteDirectory, persistence.SQLiteFilename), nil); err != nil {
		return err
	}
	db, err := persistence.OpenSQLiteExistingPool(c.Data)
	if err != nil {
		return errors.New("initial SQLite connection failed; incomplete marker retained")
	}
	defer db.Close()
	store, err := persistence.ProvisionSQLite(ctx, db, c.DatabaseNode, persistence.InitialAdmin{ID: hex.EncodeToString(accountID[:]), Username: adminName, PasswordVerifier: verifier}, payload)
	if err != nil {
		return errors.New("initial SQLite provisioning failed; incomplete marker retained")
	}
	snapshot, err := store.Read(ctx)
	if err != nil || snapshot.Revision != 0 || !bytes.Equal(snapshot.Payload, payload) {
		return errors.New("initial SQLite verification failed; incomplete marker retained")
	}
	if err = db.Close(); err != nil {
		return errors.New("initial SQLite close failed; incomplete marker retained")
	}
	if err = syncDirectory(filepath.Join(c.Data, persistence.SQLiteDirectory)); err != nil {
		return err
	}
	if err = os.Remove(filepath.Join(c.Data, setupMarker)); err != nil {
		return err
	}
	return syncDirectory(c.Data)
}
