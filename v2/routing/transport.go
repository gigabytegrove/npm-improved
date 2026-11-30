package routing

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// CertificateRef identifies material provisioned in the managed runtime tree.
// The registry/import and renewal transactions must populate this tree; a path
// supplied by a browser or an arbitrary NGINX directive is never accepted.
type CertificateRef string

var certificateID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$`)

func certPaths(r Runtime, ref CertificateRef, names []string) (string, string, error) {
	if !certificateID.MatchString(string(ref)) {
		return "", "", fmt.Errorf("invalid certificate reference")
	}
	dir := filepath.Join(r.Root, "certificates", string(ref))
	cert, key := filepath.Join(dir, "chain.pem"), filepath.Join(dir, "key.pem")
	// Reject symlinks in the managed certificate subtree and non-private keys.
	for _, p := range []string{filepath.Join(r.Root, "certificates"), dir} {
		st, err := os.Lstat(p)
		if err != nil || !st.IsDir() || st.Mode().Perm()&0022 != 0 {
			return "", "", fmt.Errorf("invalid managed certificate directory")
		}
	}
	for _, p := range []string{cert, key} {
		st, err := os.Lstat(p)
		if err != nil || !st.Mode().IsRegular() || st.Size() > 2<<20 || st.Mode().Perm()&0022 != 0 || (p == key && st.Mode().Perm()&0077 != 0) {
			return "", "", fmt.Errorf("invalid managed certificate material")
		}
	}
	cb, err := os.ReadFile(cert)
	if err != nil {
		return "", "", err
	}
	kb, err := os.ReadFile(key)
	if err != nil {
		return "", "", err
	}
	if err = ValidateCertificate(cb, kb, names, time.Now()); err != nil {
		return "", "", err
	}
	return cert, key, nil
}

// ValidateCertificate verifies the entire PEM chain parses, its leaf and key
// correspond, supplied identities are covered and all certificates are current.
// It intentionally does not assert public trust for imported private PKI.
func ValidateCertificate(chain, key []byte, names []string, now time.Time) error {
	if len(chain) == 0 || len(chain) > 2<<20 || len(key) == 0 || len(key) > 2<<20 {
		return fmt.Errorf("invalid certificate material size")
	}
	rest := chain
	var certs []*x509.Certificate
	for len(strings.TrimSpace(string(rest))) > 0 {
		if !strings.HasPrefix(strings.TrimSpace(string(rest)), "-----BEGIN CERTIFICATE-----") {
			return fmt.Errorf("invalid certificate PEM")
		}
		block, tail := pem.Decode(rest)
		if block == nil || block.Type != "CERTIFICATE" {
			return fmt.Errorf("invalid certificate PEM")
		}
		rest = tail
		c, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return fmt.Errorf("invalid certificate: %w", err)
		}
		if now.Before(c.NotBefore) || !now.Before(c.NotAfter) {
			return fmt.Errorf("certificate outside validity period")
		}
		certs = append(certs, c)
		if len(certs) > 16 {
			return fmt.Errorf("too many certificates")
		}
	}
	if len(certs) == 0 {
		return fmt.Errorf("missing certificate")
	}
	if _, err := tls.X509KeyPair(chain, key); err != nil {
		return fmt.Errorf("certificate/key mismatch or invalid key: %w", err)
	}
	for i := 1; i < len(certs); i++ {
		if err := certs[i-1].CheckSignatureFrom(certs[i]); err != nil {
			return fmt.Errorf("invalid certificate chain order or signature: %w", err)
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
			return fmt.Errorf("certificate not valid for server authentication")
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
				return fmt.Errorf("certificate does not cover wildcard %s", n)
			}
		} else if err := leaf.VerifyHostname(n); err != nil {
			return fmt.Errorf("certificate does not cover %s", n)
		}
	}
	return nil
}

// Stream supports native port-based TCP/UDP and explicit TCP TLS modes.
// SNI uses exact hostname mappings and an optional explicitly configured fallback.
// Missing/unknown SNI without fallback fails closed, not to an arbitrary backend.
type Stream struct {
	Bind                              netip.Addr
	Port                              int
	TCP, UDP, Disabled, ProxyProtocol bool
	Pool                              Pool
	SNI                               []SNIRoute
	Fallback                          *Pool
	Certificate                       CertificateRef
	ConnectSeconds, SessionSeconds    int
}
type SNIRoute struct {
	Names []string
	Pool  Pool
}

func overlaps(a, b netip.Addr) bool {
	return a.Is4() == b.Is4() && (a == b || a.IsUnspecified() || b.IsUnspecified())
}
func streamPool(p Pool, id string) (string, error) {
	// The shared validator handles member addresses/weights/failover. Stream uses
	// native hash rather than HTTP ip_hash, with the same backup incompatibility.
	if p.Algorithm == "hash" {
		p.Algorithm = "ip_hash"
	} else if p.Algorithm == "ip_hash" {
		return "", fmt.Errorf("stream affinity must use hash")
	}
	members, err := pool(p)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, " upstream %s {\n", id)
	switch p.Algorithm {
	case "least_conn":
		b.WriteString("  least_conn;\n")
	case "ip_hash":
		b.WriteString("  hash $remote_addr;\n")
	}
	for _, m := range members {
		fmt.Fprintf(&b, "  server %s;\n", m)
	}
	b.WriteString(" }\n")
	return b.String(), nil
}

func renderStreams(r Runtime, streams []Stream) (string, error) {
	type listener struct {
		bind netip.Addr
		port int
		tcp  bool
	}
	used := []listener{{r.Bind, r.Port, true}}
	if r.HTTPSPort != 0 {
		used = append(used, listener{r.HTTPSBind, r.HTTPSPort, true})
	}
	var pools, servers strings.Builder
	count := 0
	for i, s := range streams {
		if !s.Bind.IsValid() || s.Bind.Is4In6() || s.Bind.Zone() != "" || s.Bind.IsMulticast() || s.Port < 1 || s.Port > 65535 || (!s.TCP && !s.UDP) {
			return "", fmt.Errorf("invalid stream listener")
		}
		if s.ConnectSeconds < 0 || s.ConnectSeconds > 86400 || s.SessionSeconds < 0 || s.SessionSeconds > 86400 {
			return "", fmt.Errorf("invalid stream timeout")
		}
		if s.UDP && (s.ProxyProtocol || s.Certificate != "" || len(s.SNI) > 0 || s.Fallback != nil) {
			return "", fmt.Errorf("TCP-only stream options cannot be applied to UDP")
		}
		if len(s.SNI) > 0 && (s.Certificate != "" || len(s.Pool.Backends) > 0 || s.Pool.Algorithm != "") {
			return "", fmt.Errorf("SNI passthrough conflicts with termination or direct pool")
		}
		if len(s.SNI) == 0 && s.Fallback != nil {
			return "", fmt.Errorf("SNI fallback requires SNI routes")
		}
		var fragment strings.Builder
		id := fmt.Sprintf("npmi_stream_%d", i)
		target := id
		if len(s.SNI) == 0 {
			p, err := streamPool(s.Pool, id)
			if err != nil {
				return "", err
			}
			fragment.WriteString(p)
		} else {
			var mapping strings.Builder
			target = "$" + id + "_target"
			fmt.Fprintf(&mapping, " map $ssl_preread_server_name %s {\n", target)
			fallback := "\"\""
			if s.Fallback != nil {
				fallback = id + "_fallback"
				p, err := streamPool(*s.Fallback, fallback)
				if err != nil {
					return "", err
				}
				fragment.WriteString(p)
			}
			fmt.Fprintf(&mapping, "  default %s;\n", fallback)
			seen := map[string]bool{}
			for j, route := range s.SNI {
				if len(route.Names) == 0 {
					return "", fmt.Errorf("SNI names required")
				}
				pid := fmt.Sprintf("%s_%d", id, j)
				p, err := streamPool(route.Pool, pid)
				if err != nil {
					return "", err
				}
				fragment.WriteString(p)
				for _, n := range route.Names {
					n, err := name(n, false)
					if err != nil || seen[n] {
						return "", fmt.Errorf("invalid or duplicate SNI name")
					}
					seen[n] = true
					fmt.Fprintf(&mapping, "  %s %s;\n", n, pid)
				}
			}
			mapping.WriteString(" }\n")
			fragment.WriteString(mapping.String())
		}
		tlsDirectives := ""
		if s.Certificate != "" {
			c, k, err := certPaths(r, s.Certificate, nil)
			if err != nil {
				return "", err
			}
			tlsDirectives = fmt.Sprintf("ssl_certificate %s; ssl_certificate_key %s; ssl_protocols TLSv1.2 TLSv1.3; ", c, k)
		}
		if s.Disabled {
			continue
		}
		count++
		pools.WriteString(fragment.String())
		for _, tcp := range []bool{true, false} {
			if (tcp && !s.TCP) || (!tcp && !s.UDP) {
				continue
			}
			for _, l := range used {
				if l.tcp == tcp && l.port == s.Port && overlaps(l.bind, s.Bind) {
					return "", fmt.Errorf("conflicting stream listener %s:%d", s.Bind, s.Port)
				}
			}
			used = append(used, listener{s.Bind, s.Port, tcp})
			flags := ""
			if !tcp {
				flags = " udp"
			}
			if s.Certificate != "" {
				flags += " ssl"
			}
			if s.Bind.Is6() {
				flags += " ipv6only=on"
			}
			fmt.Fprintf(&servers, " server { listen %s%s; %s", net.JoinHostPort(s.Bind.String(), strconv.Itoa(s.Port)), flags, tlsDirectives)
			if len(s.SNI) > 0 {
				servers.WriteString("ssl_preread on; ")
			}
			if s.ProxyProtocol {
				servers.WriteString("proxy_protocol on; ")
			}
			if s.ConnectSeconds > 0 {
				fmt.Fprintf(&servers, "proxy_connect_timeout %ds; ", s.ConnectSeconds)
			}
			if s.SessionSeconds > 0 {
				fmt.Fprintf(&servers, "proxy_timeout %ds; ", s.SessionSeconds)
			}
			fmt.Fprintf(&servers, "proxy_pass %s; }\n", target)
		}
	}
	if count == 0 {
		return "", nil
	}
	return "stream {\n" + pools.String() + servers.String() + "}\n", nil
}

func streamModule(r Runtime, stream string) string {
	if stream == "" || r.StreamModule == "" {
		return ""
	}
	return "load_module " + r.StreamModule + ";\n"
}

// cloneStreams preserves immutable snapshots across HTTP-health-driven saves.
func cloneStreams(in []Stream) []Stream {
	out := append([]Stream(nil), in...)
	clonePool := func(p Pool) Pool {
		p.Backends = append([]Backend(nil), p.Backends...)
		for i := range p.Backends {
			if p.Backends[i].MaxFails != nil {
				v := *p.Backends[i].MaxFails
				p.Backends[i].MaxFails = &v
			}
		}
		return p
	}
	for i := range out {
		s := &out[i]
		s.Pool = clonePool(s.Pool)
		s.SNI = append([]SNIRoute(nil), s.SNI...)
		for j := range s.SNI {
			s.SNI[j].Names = append([]string(nil), s.SNI[j].Names...)
			s.SNI[j].Pool = clonePool(s.SNI[j].Pool)
		}
		if s.Fallback != nil {
			v := clonePool(*s.Fallback)
			s.Fallback = &v
		}
	}
	return out
}
