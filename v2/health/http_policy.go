package health

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
)

// TLSOptions represents an explicit upstream transport policy. The zero value
// preserves the strict system-trust HTTPS probe behavior. Verification may be
// disabled only by an explicit operator policy, not after a failed handshake.
// CAFile is supplied by the trusted routing resource layer, not an HTTP input.
type TLSOptions struct {
	Mode, ServerName, CAFile string
	SNI                      bool
}

func validIdentity(s string) bool {
	if len(s) == 0 || len(s) > 253 {
		return false
	}
	if ip, err := netip.ParseAddr(s); err == nil {
		return ip.Zone() == "" && !ip.IsUnspecified() && !ip.IsMulticast()
	}
	for _, label := range strings.Split(s, ".") {
		if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
			return false
		}
		for _, c := range label {
			if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
				return false
			}
		}
	}
	return true
}

func validateHTTPPolicy(t Target) error {
	if t.Host != "" && (t.Protocol == "tcp" || !validIdentity(t.Host)) {
		return errors.New("invalid probe Host override")
	}
	p := t.TLS
	if p == (TLSOptions{}) {
		return nil
	}
	if t.Protocol != "https" || !validIdentity(p.ServerName) {
		return errors.New("explicit probe TLS policy requires HTTPS and an identity")
	}
	if _, err := netip.ParseAddr(p.ServerName); err == nil && p.SNI {
		return errors.New("SNI requires a DNS identity")
	}
	switch p.Mode {
	case "verify":
		if !filepath.IsAbs(p.CAFile) || filepath.Clean(p.CAFile) != p.CAFile {
			return errors.New("verified TLS policy requires an absolute CA file")
		}
	case "insecure":
		if p.CAFile != "" {
			return errors.New("CA file requires TLS verification")
		}
	default:
		return errors.New("unknown probe TLS verification policy")
	}
	return nil
}

const maxCABytes = 2 << 20

func trustRoots(path string) (*x509.CertPool, error) {
	before, err := os.Stat(path)
	if err != nil || !before.Mode().IsRegular() || before.Size() <= 0 || before.Size() > maxCABytes {
		return nil, errors.New("probe CA resource is missing, invalid or exceeds the size bound")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.New("probe CA resource cannot be opened")
	}
	defer f.Close()
	current, err := f.Stat()
	if err != nil || !current.Mode().IsRegular() || !os.SameFile(before, current) {
		return nil, errors.New("probe CA resource changed during open")
	}
	pem, err := io.ReadAll(io.LimitReader(f, maxCABytes+1))
	if err != nil || len(pem) > maxCABytes {
		return nil, errors.New("probe CA resource cannot be read")
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(pem) {
		return nil, errors.New("probe CA resource contains no certificates")
	}
	return roots, nil
}

// prepareTLS is called once per installed target. A changed CA resource
// requires a new routing/monitor snapshot, just as a new NGINX configuration
// must be loaded for changed CA material. This avoids rereading it on every probe.
func prepareTLS(t Target) (*tls.Config, error) {
	if err := validateHTTPPolicy(t); err != nil {
		return nil, err
	}
	p := t.TLS
	c := &tls.Config{MinVersion: tls.VersionTLS12}
	if p == (TLSOptions{}) {
		return c, nil
	}
	if p.SNI {
		c.ServerName = p.ServerName
	}
	if p.Mode == "insecure" {
		// Explicitly matches the configured upstream verification-off policy.
		c.InsecureSkipVerify = true
		return c, nil
	}
	roots, err := trustRoots(p.CAFile)
	if err != nil {
		return nil, err
	}
	c.RootCAs = roots
	if p.SNI {
		return c, nil
	}
	// Verify the configured identity without sending an SNI extension. Go's
	// normal automatic verification uses ServerName for both jobs; separate
	// those jobs using an unconditional, fail-closed verification callback.
	c.InsecureSkipVerify = true
	c.VerifyConnection = func(cs tls.ConnectionState) error {
		if len(cs.PeerCertificates) == 0 {
			return errors.New("upstream sent no certificate")
		}
		intermediates := x509.NewCertPool()
		for _, cert := range cs.PeerCertificates[1:] {
			intermediates.AddCert(cert)
		}
		_, err := cs.PeerCertificates[0].Verify(x509.VerifyOptions{
			DNSName: p.ServerName, Roots: roots, Intermediates: intermediates,
			KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		})
		if err != nil {
			return fmt.Errorf("upstream certificate verification: %w", err)
		}
		return nil
	}
	return c, nil
}

func probeHost(s string) string {
	if ip, err := netip.ParseAddr(s); err == nil && ip.Is6() {
		return "[" + s + "]"
	}
	return s
}
