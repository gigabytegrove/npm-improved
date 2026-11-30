package routing

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestImportedCertificateStaging(t *testing.T) {
	r := transportRuntime(t)
	chain, key, name := transportCertificate(t, r)
	info, err := StageImportedCertificate(r, chain, key, []string{name}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if info.Reference == "" || len(info.Fingerprint) != 64 || len(info.DNSNames) == 0 || !info.NotAfter.After(time.Now()) {
		t.Fatal("incorrect public metadata")
	}
	cp, kp, err := certPaths(r, info.Reference, []string{name})
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string][]byte{cp: chain, kp: key} {
		b, e := os.ReadFile(path)
		if e != nil || !bytes.Equal(b, want) {
			t.Fatal("material mismatch", e)
		}
		st, e := os.Stat(path)
		if e != nil || st.Mode().Perm() != 0600 {
			t.Fatal("not private", e)
		}
	}
	if _, err = StageImportedCertificate(r, chain, []byte("invalid"), nil, time.Now()); err == nil {
		t.Fatal("invalid material accepted")
	}
	second, err := StageImportedCertificate(r, chain, key, nil, time.Now())
	if err != nil || second.Reference == info.Reference {
		t.Fatal("reference reused", err)
	}
	if _, _, err = certPaths(r, info.Reference, []string{name}); err != nil {
		t.Fatal("existing certificate lost", err)
	}
	items, err := os.ReadDir(filepath.Join(r.Root, "certificates"))
	if err != nil {
		t.Fatal(err)
	}
	for _, i := range items {
		if len(i.Name()) > 0 && i.Name()[0] == '.' {
			t.Fatal("temporary material leaked")
		}
	}
}
func TestImportRejectsSymlink(t *testing.T) {
	r := transportRuntime(t)
	chain, key, _ := transportCertificate(t, r)
	dir := filepath.Join(r.Root, "certificates")
	target := t.TempDir()
	if err := os.Rename(dir, dir+"-old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, dir); err != nil {
		t.Fatal(err)
	}
	if _, err := StageImportedCertificate(r, chain, key, nil, time.Now()); err == nil {
		t.Fatal("symlink accepted")
	}
	items, err := os.ReadDir(target)
	if err != nil || len(items) != 0 {
		t.Fatal("unexpected writes", err)
	}
}
