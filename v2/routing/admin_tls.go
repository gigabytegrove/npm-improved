package routing

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// AdminTLS is independent of NGINX. The selection is node-local and points to
// the shared immutable managed certificate store; it contains no private key.
// An invalid selected certificate never causes an automatic bootstrap fallback.
type AdminTLS struct {
	mu         sync.RWMutex
	path, root string
	pair       tls.Certificate
	selection  adminTLSSelection
	info       AdminTLSInfo
}
type adminTLSSelection struct {
	Reference   CertificateRef `json:"reference"`
	Names       []string       `json:"names"`
	Fingerprint string         `json:"fingerprint"`
}
type AdminTLSInfo struct {
	Mode        string         `json:"mode"`
	Reference   CertificateRef `json:"reference,omitempty"`
	Fingerprint string         `json:"sha256"`
	NotBefore   time.Time      `json:"not_before"`
	NotAfter    time.Time      `json:"not_after"`
	State       string         `json:"state"`
}

func certificateInfo(pair tls.Certificate, mode string, ref CertificateRef, now time.Time) (AdminTLSInfo, error) {
	if len(pair.Certificate) == 0 || pair.PrivateKey == nil {
		return AdminTLSInfo{}, errors.New("missing Admin TLS material")
	}
	leaf, e := x509.ParseCertificate(pair.Certificate[0])
	if e != nil {
		return AdminTLSInfo{}, e
	}
	notBefore, notAfter := leaf.NotBefore, leaf.NotAfter
	for _, der := range pair.Certificate {
		c, e := x509.ParseCertificate(der)
		if e != nil {
			return AdminTLSInfo{}, e
		}
		if c.NotBefore.After(notBefore) {
			notBefore = c.NotBefore
		}
		if c.NotAfter.Before(notAfter) {
			notAfter = c.NotAfter
		}
		if now.Before(c.NotBefore) || !now.Before(c.NotAfter) {
			return AdminTLSInfo{}, errors.New("Admin TLS certificate outside validity period; authorized recovery required")
		}
	}
	h := sha256.Sum256(leaf.Raw)
	return AdminTLSInfo{Mode: mode, Reference: ref, Fingerprint: hex.EncodeToString(h[:]), NotBefore: notBefore, NotAfter: notAfter, State: "valid"}, nil
}
func adminNames(names []string) error {
	if len(names) < 1 || len(names) > 32 {
		return errors.New("explicit Admin certificate identity required")
	}
	for _, n := range names {
		if n == "" || len(n) > 253 || strings.ContainsAny(n, "* /\\\r\n\t\x00[]") {
			return errors.New("invalid Admin certificate identity")
		}
	}
	return nil
}
func readAdminSelection(path string) (adminTLSSelection, error) {
	var s adminTLSSelection
	st, e := os.Lstat(path)
	if e != nil {
		return s, e
	}
	if !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() > 8192 {
		return s, errors.New("invalid private Admin TLS selection")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		return s, e
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if e = d.Decode(&s); e != nil {
		return s, e
	}
	if e = d.Decode(new(any)); e != io.EOF {
		return s, errors.New("trailing Admin TLS selection data")
	}
	if e = adminNames(s.Names); e != nil {
		return s, e
	}
	if !certificateID.MatchString(string(s.Reference)) || len(s.Fingerprint) != 64 {
		return s, errors.New("invalid Admin TLS selection")
	}
	return s, nil
}

// OpenAdminTLS loads the persisted selection. Bootstrap generation is called
// only when no selection exists, not when a selected certificate is invalid.
func OpenAdminTLS(data, root string, bootstrap func() (tls.Certificate, error), now time.Time) (*AdminTLS, error) {
	if !filepath.IsAbs(data) || filepath.Clean(data) != data || !filepath.IsAbs(root) || filepath.Clean(root) != root || bootstrap == nil {
		return nil, errors.New("invalid Admin TLS storage")
	}
	st, e := os.Lstat(data)
	if e != nil || !st.IsDir() || st.Mode().Perm()&0022 != 0 {
		return nil, errors.New("invalid Admin TLS data root")
	}
	m := &AdminTLS{path: filepath.Join(data, "admin-tls.json"), root: root}
	sel, e := readAdminSelection(m.path)
	if os.IsNotExist(e) {
		p, e := bootstrap()
		if e != nil {
			return nil, e
		}
		info, e := certificateInfo(p, "bootstrap", "", now)
		if e != nil {
			return nil, e
		}
		m.pair = p
		m.info = info
		return m, nil
	}
	if e != nil {
		return nil, e
	}
	if e = m.checkRoot(); e != nil {
		return nil, e
	}
	_, _, p, e := managedMaterial(root, sel.Reference, sel.Names, now)
	if e != nil {
		return nil, fmt.Errorf("selected Admin certificate unavailable: %w", e)
	}
	info, e := certificateInfo(p, "managed", sel.Reference, now)
	if e != nil {
		return nil, e
	}
	if info.Fingerprint != sel.Fingerprint {
		return nil, errors.New("selected Admin certificate fingerprint changed")
	}
	m.selection = sel
	m.pair = p
	m.info = info
	return m, nil
}
func (m *AdminTLS) checkRoot() error {
	data, e := filepath.EvalSymlinks(filepath.Dir(m.path))
	if e != nil {
		return e
	}
	root, e := filepath.EvalSymlinks(m.root)
	if e != nil {
		return e
	}
	rel, e := filepath.Rel(data, root)
	if e != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("managed Admin certificate root must be inside data root")
	}
	return nil
}
func (m *AdminTLS) Info(now time.Time) AdminTLSInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()
	v := m.info
	if now.Before(v.NotBefore) || !now.Before(v.NotAfter) {
		v.State = "invalid_time"
	} else if v.NotAfter.Sub(now) < 30*24*time.Hour {
		v.State = "expires_soon"
	}
	return v
}
func (m *AdminTLS) GetCertificate(_ *tls.ClientHelloInfo) (*tls.Certificate, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	now := time.Now()
	if now.Before(m.info.NotBefore) || !now.Before(m.info.NotAfter) {
		return nil, errors.New("Admin certificate outside validity period")
	}
	p := m.pair
	return &p, nil
}

// SelectManaged requires a previously authorized administrator, confirmation
// of the candidate fingerprint and the expected current fingerprint. It is
// not exposed as an HTTP endpoint. Validate first, then durably replace the
// selection, then publish the in-memory TLS state for new handshakes.
func (m *AdminTLS) SelectManaged(ref CertificateRef, names []string, expected, candidate string, now time.Time) error {
	if e := adminNames(names); e != nil {
		return e
	}
	if e := m.checkRoot(); e != nil {
		return e
	}
	_, _, p, e := managedMaterial(m.root, ref, names, now)
	if e != nil {
		return e
	}
	info, e := certificateInfo(p, "managed", ref, now)
	if e != nil {
		return e
	}
	if candidate != info.Fingerprint {
		return errors.New("candidate fingerprint not confirmed")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if expected != m.info.Fingerprint {
		return errors.New("stale Admin TLS selection")
	}
	lock, e := os.OpenFile(m.path+".lock", os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if e != nil {
		return e
	}
	defer lock.Close()
	st, e := lock.Stat()
	if e != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
		return errors.New("invalid Admin TLS selection lock")
	}
	if e = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); e != nil {
		return fmt.Errorf("Admin TLS selection busy: %w", e)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)

	// Refuse external changes rather than overwriting a concurrent selection.
	var old []byte
	prior, e := readAdminSelection(m.path)
	if os.IsNotExist(e) {
		if m.selection.Reference != "" {
			return errors.New("Admin TLS selection disappeared")
		}
	} else if e != nil {
		return e
	} else {
		if prior.Reference != m.selection.Reference || prior.Fingerprint != m.selection.Fingerprint || !equalNames(prior.Names, m.selection.Names) {
			return errors.New("Admin TLS selection changed externally")
		}
		old, e = os.ReadFile(m.path)
		if e != nil {
			return e
		}
	}

	sel := adminTLSSelection{Reference: ref, Names: append([]string(nil), names...), Fingerprint: info.Fingerprint}
	data, e := json.Marshal(sel)
	if e != nil {
		return e
	}
	data = append(data, '\n')
	renamed, e := writeAdminSelection(m.path, data)
	if e != nil {
		if renamed {
			var rollback error
			if old == nil {
				rollback = os.Remove(m.path)
				if rollback == nil {
					rollback = syncAdminDir(filepath.Dir(m.path))
				}
			} else {
				_, rollback = writeAdminSelection(m.path, old)
			}
			if rollback != nil {
				return errors.Join(e, fmt.Errorf("Admin TLS selection recovery required: %w", rollback))
			}
		}
		return e
	}
	m.selection = sel
	m.pair = p
	m.info = info
	return nil
}
func equalNames(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
func syncAdminDir(path string) error {
	d, e := os.Open(path)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func writeAdminSelection(path string, data []byte) (bool, error) {
	f, e := os.CreateTemp(filepath.Dir(path), ".admin-tls-")
	if e != nil {
		return false, e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(data)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return false, e
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return false, e
	}
	return true, syncAdminDir(filepath.Dir(path))
}
