package routing

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// CertificateRef identifies material provisioned in the managed runtime tree.
// The registry/import and renewal transactions must populate this tree; a path
// supplied by a browser or an arbitrary NGINX directive is never accepted.
type CertificateRef string

var certificateID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

// managedMaterial shares validation between NGINX and the independent Admin
// listener. The certificate store publishes immutable, privately owned pairs.
func managedMaterial(root string, ref CertificateRef, names []string, now time.Time) (string, string, tls.Certificate, error) {
	fail := func(e error) (string, string, tls.Certificate, error) { return "", "", tls.Certificate{}, e }
	if !filepath.IsAbs(root) || filepath.Clean(root) != root || !certificateID.MatchString(string(ref)) {
		return fail(fmt.Errorf("invalid certificate reference or root"))
	}
	dir := filepath.Join(root, "certificates", string(ref))
	cert, key := filepath.Join(dir, "chain.pem"), filepath.Join(dir, "key.pem")
	for _, p := range []string{root, filepath.Join(root, "certificates"), dir} {
		st, e := os.Lstat(p)
		if e != nil || !st.IsDir() || st.Mode().Perm()&0022 != 0 {
			return fail(fmt.Errorf("invalid managed certificate directory"))
		}
	}
	for _, p := range []string{cert, key} {
		st, e := os.Lstat(p)
		if e != nil || !st.Mode().IsRegular() || st.Size() > 2<<20 || st.Mode().Perm()&0022 != 0 || (p == key && st.Mode().Perm()&0077 != 0) {
			return fail(fmt.Errorf("invalid managed certificate material"))
		}
	}
	cb, e := os.ReadFile(cert)
	if e != nil {
		return fail(e)
	}
	kb, e := os.ReadFile(key)
	if e != nil {
		return fail(e)
	}
	defer clear(kb)
	pair, e := validatedCertificate(cb, kb, names, now)
	if e != nil {
		return fail(e)
	}
	return cert, key, pair, nil
}

// ValidateCertificate verifies the entire PEM chain parses, its leaf and key
// correspond, supplied identities are covered and all certificates are current.
// It intentionally does not assert public trust for imported private PKI.
func ValidateCertificate(chain, key []byte, names []string, now time.Time) error {
	_, e := validatedCertificate(chain, key, names, now)
	return e
}

func validatedCertificate(chain, key []byte, names []string, now time.Time) (tls.Certificate, error) {
	if len(chain) == 0 || len(chain) > 2<<20 || len(key) == 0 || len(key) > 2<<20 {
		return tls.Certificate{}, fmt.Errorf("invalid certificate material size")
	}
	rest := chain
	var certs []*x509.Certificate
	for len(strings.TrimSpace(string(rest))) > 0 {
		if !strings.HasPrefix(strings.TrimSpace(string(rest)), "-----BEGIN CERTIFICATE-----") {
			return tls.Certificate{}, fmt.Errorf("invalid certificate PEM")
		}
		block, tail := pem.Decode(rest)
		if block == nil || block.Type != "CERTIFICATE" {
			return tls.Certificate{}, fmt.Errorf("invalid certificate PEM")
		}
		rest = tail
		c, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return tls.Certificate{}, fmt.Errorf("invalid certificate: %w", err)
		}
		if now.Before(c.NotBefore) || !now.Before(c.NotAfter) {
			return tls.Certificate{}, fmt.Errorf("certificate outside validity period")
		}
		certs = append(certs, c)
		if len(certs) > 16 {
			return tls.Certificate{}, fmt.Errorf("too many certificates")
		}
	}
	if len(certs) == 0 {
		return tls.Certificate{}, fmt.Errorf("missing certificate")
	}
	pair, err := tls.X509KeyPair(chain, key)
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("certificate/key mismatch or invalid key: %w", err)
	}
	for i := 1; i < len(certs); i++ {
		if err := certs[i-1].CheckSignatureFrom(certs[i]); err != nil {
			return tls.Certificate{}, fmt.Errorf("invalid certificate chain order or signature: %w", err)
		}
	}
	leaf := certs[0]
	if len(leaf.ExtKeyUsage) > 0 {
		ok := false
		for _, u := range leaf.ExtKeyUsage {
			if u == x509.ExtKeyUsageServerAuth || u == x509.ExtKeyUsageAny {
				ok = true
			}
		}
		if !ok {
			return tls.Certificate{}, fmt.Errorf("certificate not valid for server authentication")
		}
	}
	for _, n := range names {
		if strings.HasPrefix(n, "*.") {
			ok := false
			for _, v := range leaf.DNSNames {
				if strings.EqualFold(v, n) {
					ok = true
				}
			}
			if !ok {
				return tls.Certificate{}, fmt.Errorf("certificate does not cover wildcard %s", n)
			}
		} else if err := leaf.VerifyHostname(n); err != nil {
			return tls.Certificate{}, fmt.Errorf("certificate does not cover %s", n)
		}
	}
	return pair, nil
}
