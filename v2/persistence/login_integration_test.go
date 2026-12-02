package persistence

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
)

func TestSQLiteAuthenticationLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	root := t.TempDir()
	dir := filepath.Join(root, SQLiteDirectory)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, SQLiteFilename), nil, 0600); err != nil {
		t.Fatal(err)
	}
	db, err := OpenSQLiteExistingPool(root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	password := []byte("qualification password")
	verifier, err := identity.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	store, err := ProvisionSQLite(ctx, db, "node-a", InitialAdmin{ID: "admin-a", Username: "admin", PasswordVerifier: verifier}, []byte("config"))
	if err != nil {
		t.Fatal(err)
	}
	vault, err := identity.NewFactorVault(make([]byte, 32))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ user, pass string }{{"missing", "qualification password"}, {"admin", "wrong password"}, {"Admin", "qualification password"}} {
		if _, err := store.Authenticate(ctx, vault, tc.user, []byte(tc.pass), "", ""); !errors.Is(err, identity.ErrDenied) {
			t.Fatal("invalid authentication accepted", err)
		}
	}
	account, err := store.Authenticate(ctx, vault, "admin", password, "", "")
	if err != nil || account.ID != "admin-a" || account.Role != identity.Administrator {
		t.Fatal("default password login failed", err)
	}
	session, token, _, err := store.IssueSession(ctx, account, time.Now(), time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if a, v, err := store.LoadSession(ctx, token, time.Now()); err != nil || a != account || v.TokenHash != session.TokenHash {
		t.Fatal("persistent session failed", err)
	}
	if err = store.RevokeAuthenticatedSession(ctx, account, session); err != nil {
		t.Fatal(err)
	}
	if _, _, err = store.LoadSession(ctx, token, time.Now()); !errors.Is(err, identity.ErrDenied) {
		t.Fatal("revoked token accepted", err)
	}
	id, secret, err := identity.NewFactor()
	if err != nil {
		t.Fatal(err)
	}
	sealed, err := vault.Seal(account.NodeID, account.ID, id, secret)
	clear(secret)
	if err != nil {
		t.Fatal(err)
	}
	codes, digests, err := identity.NewRecoveryCodes(2)
	if err != nil {
		t.Fatal(err)
	}
	if err = store.enableTOTP(ctx, account.ID, account.Epoch, FactorRecord{ID: id, Sealed: sealed, LastStep: 0}, digests); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Authenticate(ctx, vault, "admin", password, "", ""); !errors.Is(err, identity.ErrFactor) {
		t.Fatal("enrolled factor bypassed", err)
	}
	if _, _, _, err = store.IssueSession(ctx, account, time.Now(), time.Minute, time.Hour); !errors.Is(err, identity.ErrDenied) {
		t.Fatal("superseded credential epoch accepted", err)
	}
	account, err = store.Authenticate(ctx, vault, "admin", password, "recovery", codes[0])
	if err != nil || account.Epoch != 2 {
		t.Fatal("recovery code failed", err)
	}
	if _, err = store.Authenticate(ctx, vault, "admin", password, "recovery", codes[0]); !errors.Is(err, identity.ErrFactor) {
		t.Fatal("recovery code replay accepted", err)
	}
	// A separate unenrolled role subject to explicit policy cannot bypass it.
	if _, err = db.ExecContext(ctx, "INSERT INTO npmi_accounts VALUES ('viewer-a','viewer','viewer',1,1,?)", verifier); err != nil {
		t.Fatal(err)
	}
	if err = store.SetFactorPolicy(ctx, account, "viewer", true); err != nil {
		t.Fatal(err)
	}
	if _, err = store.Authenticate(ctx, vault, "viewer", password, "", ""); !errors.Is(err, ErrEnrollmentRequired) {
		t.Fatal("unenrolled required account authenticated", err)
	}
}
