package routing

import (
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

// CertificateInfo contains public metadata only. The reference is immutable:
// replacing an existing association requires a separate verified transaction.
type CertificateInfo struct {
	Reference           CertificateRef
	DNSNames            []string
	IPAddresses         []string
	Fingerprint         string
	NotBefore, NotAfter time.Time
}

// StageImportedCertificate creates a new, private immutable certificate resource.
// No existing reference is overwritten. The caller must persist resource
// ownership and associations via the approved database/activation boundary.
func StageImportedCertificate(r Runtime, chain, key []byte, names []string, now time.Time) (CertificateInfo, error) {
	var info CertificateInfo
	if err := validateRuntime(r); err != nil {
		return info, err
	}
	if err := ValidateCertificate(chain, key, names, now); err != nil {
		return info, err
	}
	root, err := os.Lstat(r.Root)
	if err != nil {
		return info, err
	}
	if !root.IsDir() || root.Mode().Perm()&0077 != 0 {
		return info, errors.New("runtime root must be private")
	}
	dir := filepath.Join(r.Root, "certificates")
	if err = os.Mkdir(dir, 0700); err != nil && !os.IsExist(err) {
		return info, err
	}
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || st.Mode().Perm()&0077 != 0 {
		return info, errors.New("certificate directory must be private")
	}
	lock, err := os.OpenFile(filepath.Join(dir, "import.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return info, err
	}
	defer lock.Close()
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return info, fmt.Errorf("certificate import busy: %w", err)
	}
	defer syscall.Flock(int(lock.Fd()), syscall.LOCK_UN)
	block, _ := pem.Decode(chain)
	if block == nil {
		return info, errors.New("missing certificate")
	}
	leaf, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return info, err
	}
	ref, err := newRevision()
	if err != nil {
		return info, err
	}
	stage, err := os.MkdirTemp(dir, ".import-")
	if err != nil {
		return info, err
	}
	defer os.RemoveAll(stage)
	if err = replace(filepath.Join(stage, "chain.pem"), chain); err != nil {
		return info, err
	}
	if err = replace(filepath.Join(stage, "key.pem"), key); err != nil {
		return info, err
	}
	// No reader can see a partial pair. The private directory and import lock
	// serialize all cooperating writers; existing immutable IDs are never replaced.
	dest := filepath.Join(dir, ref)
	if _, err = os.Lstat(dest); err == nil {
		return info, errors.New("certificate ID collision")
	} else if !os.IsNotExist(err) {
		return info, err
	}
	if err = os.Rename(stage, dest); err != nil {
		return info, err
	}
	if err = syncDir(dir); err != nil {
		return info, fmt.Errorf("certificate publication uncertain: %w", err)
	}
	if err = syncDir(r.Root); err != nil {
		return info, fmt.Errorf("certificate publication uncertain: %w", err)
	}
	sum := sha256.Sum256(leaf.Raw)
	info = CertificateInfo{Reference: CertificateRef(ref), DNSNames: append([]string(nil), leaf.DNSNames...), Fingerprint: hex.EncodeToString(sum[:]), NotBefore: leaf.NotBefore, NotAfter: leaf.NotAfter}
	for _, ip := range leaf.IPAddresses {
		info.IPAddresses = append(info.IPAddresses, ip.String())
	}
	return info, nil
}
