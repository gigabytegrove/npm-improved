package routing

import (
	"fmt"
	"net/netip"
	"path/filepath"
	"regexp"
	"strings"
)

// UpstreamSettings contains native settings only. Nil fields retain existing
// development behavior. No raw directives or arbitrary NGINX variables enter here.
type UpstreamSettings struct {
	Scheme, HostMode, HostOverride, HTTPVersion string
	TLS                                         *UpstreamTLS
	ConnectSeconds, ReadSeconds, SendSeconds    *int
	BodyBytes                                   *int64
	RequestBuffering, ResponseBuffering         *bool
	RequestHeaders, ResponseHeaders             []Header
}

type UpstreamTLS struct {
	ServerName, CAFile string
	Verify, SNI        bool
}

type Header struct{ Name, Value string }

var headerToken = regexp.MustCompile(`^[!#%&'*+.^_` + "`" + `|~0-9A-Za-z-]+$`)

// Render only literal printable header values. Reject NGINX interpolation and
// ambiguous quoting, rather than allowing user input to become a directive.
func headerValue(s string) bool {
	if len(s) > 8192 {
		return false
	}
	for _, r := range s {
		if r < 32 || r > 126 || strings.ContainsRune("\"\\$;{}", r) {
			return false
		}
	}
	return true
}

func hostIdentity(s string) (string, error) {
	if a, err := netip.ParseAddr(s); err == nil {
		if a.Zone() != "" || a.IsUnspecified() || a.IsMulticast() {
			return "", fmt.Errorf("invalid upstream identity")
		}
		return a.String(), nil
	}
	return name(s, false)
}

// upstreamDirectives is called for each location, avoiding NGINX's all-or-none
// proxy_set_header inheritance. Security-critical forwarding headers cannot be
// overwritten by ordinary custom header controls.
func upstreamDirectives(s UpstreamSettings, backends []Backend, ws bool) (string, string, error) {
	if len(backends) == 0 {
		return "", "", fmt.Errorf("upstream requires a backend")
	}
	scheme := s.Scheme
	if scheme == "" {
		scheme = "http"
	}
	if scheme != "http" && scheme != "https" {
		return "", "", fmt.Errorf("unsupported upstream scheme")
	}
	version := s.HTTPVersion
	if version == "" {
		version = "1.1"
	}
	if version != "1.0" && version != "1.1" {
		return "", "", fmt.Errorf("unsupported upstream HTTP version")
	}
	if ws && version != "1.1" {
		return "", "", fmt.Errorf("WebSocket requires upstream HTTP/1.1")
	}
	host := "$host"
	switch s.HostMode {
	case "", "original":
		if s.HostOverride != "" {
			return "", "", fmt.Errorf("Host override requires custom mode")
		}
	case "upstream":
		if len(backends) != 1 || s.HostOverride != "" {
			return "", "", fmt.Errorf("upstream Host requires one backend or a custom Host")
		}
		h, err := hostIdentity(backends[0].Address)
		if err != nil {
			return "", "", err
		}
		host = h
	case "custom":
		h, err := hostIdentity(s.HostOverride)
		if err != nil {
			return "", "", err
		}
		host = h
	default:
		return "", "", fmt.Errorf("invalid Host mode")
	}
	if ip, err := netip.ParseAddr(host); err == nil && ip.Is6() {
		host = "[" + host + "]"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "proxy_http_version %s; proxy_set_header Host %s; proxy_set_header X-Real-IP $remote_addr; proxy_set_header X-Forwarded-For $remote_addr; proxy_set_header X-Forwarded-Proto $scheme; proxy_set_header X-Forwarded-Host $host; proxy_set_header Forwarded \"\"; ", version, host)
	if ws {
		b.WriteString("proxy_set_header Upgrade $http_upgrade; proxy_set_header Connection $npmi_connection; ")
	} else {
		b.WriteString("proxy_set_header Upgrade \"\"; proxy_set_header Connection \"\"; ")
	}
	if scheme == "http" && s.TLS != nil {
		return "", "", fmt.Errorf("TLS settings require HTTPS upstream")
	}
	if scheme == "https" {
		if s.TLS == nil {
			return "", "", fmt.Errorf("HTTPS upstream requires explicit TLS policy")
		}
		t := s.TLS
		identity := t.ServerName
		if identity == "" {
			if len(backends) != 1 {
				return "", "", fmt.Errorf("HTTPS pool requires explicit shared TLS identity")
			}
			identity = backends[0].Address
		}
		identity, err := hostIdentity(identity)
		if err != nil {
			return "", "", err
		}
		if _, err := netip.ParseAddr(identity); err == nil && (t.Verify || t.SNI) {
			return "", "", fmt.Errorf("IP upstream TLS identity verification/SNI is not yet qualified; use an explicit DNS identity")
		}
		fmt.Fprintf(&b, "proxy_ssl_protocols TLSv1.2 TLSv1.3; proxy_ssl_name %s; proxy_ssl_server_name %s; proxy_ssl_verify %s; ", identity, onoff(t.SNI), onoff(t.Verify))
		if t.Verify {
			if !safePath.MatchString(t.CAFile) || filepath.Clean(t.CAFile) != t.CAFile {
				return "", "", fmt.Errorf("verification requires a valid CA file path")
			}
			fmt.Fprintf(&b, "proxy_ssl_trusted_certificate %s; ", t.CAFile)
		} else if t.CAFile != "" {
			return "", "", fmt.Errorf("CA file requires certificate verification")
		}
	}
	for _, opt := range []struct {
		n string
		v *int
	}{{"connect", s.ConnectSeconds}, {"read", s.ReadSeconds}, {"send", s.SendSeconds}} {
		if opt.v != nil {
			if *opt.v < 1 || *opt.v > 86400 {
				return "", "", fmt.Errorf("invalid %s timeout", opt.n)
			}
			fmt.Fprintf(&b, "proxy_%s_timeout %ds; ", opt.n, *opt.v)
		}
	}
	if s.BodyBytes != nil {
		if *s.BodyBytes < 0 || *s.BodyBytes > 1<<40 {
			return "", "", fmt.Errorf("invalid body limit")
		}
		fmt.Fprintf(&b, "client_max_body_size %d; ", *s.BodyBytes)
	}
	if s.RequestBuffering != nil {
		fmt.Fprintf(&b, "proxy_request_buffering %s; ", onoff(*s.RequestBuffering))
	}
	if s.ResponseBuffering != nil {
		fmt.Fprintf(&b, "proxy_buffering %s; ", onoff(*s.ResponseBuffering))
	}
	reserved := map[string]bool{"host": true, "connection": true, "upgrade": true, "x-real-ip": true, "x-forwarded-for": true, "x-forwarded-proto": true, "x-forwarded-host": true, "forwarded": true, "transfer-encoding": true, "content-length": true, "authorization": true, "proxy-authorization": true, "te": true, "trailer": true, "keep-alive": true}
	for _, group := range []struct {
		request bool
		headers []Header
	}{{true, s.RequestHeaders}, {false, s.ResponseHeaders}} {
		seen := map[string]bool{}
		for _, h := range group.headers {
			key := strings.ToLower(h.Name)
			if !headerToken.MatchString(h.Name) || strings.ContainsAny(h.Name, "$;{}\\\"") || !headerValue(h.Value) || reserved[key] || seen[key] {
				return "", "", fmt.Errorf("invalid, protected, or duplicate header %q", h.Name)
			}
			seen[key] = true
			if group.request {
				fmt.Fprintf(&b, "proxy_set_header \"%s\" \"%s\"; ", h.Name, h.Value)
			} else {
				if key == "set-cookie" || key == "www-authenticate" || key == "location" {
					return "", "", fmt.Errorf("protected response header %q", h.Name)
				}
				fmt.Fprintf(&b, "proxy_hide_header \"%s\"; ", h.Name)
				if h.Value != "" {
					fmt.Fprintf(&b, "add_header \"%s\" \"%s\" always; ", h.Name, h.Value)
				}
			}
		}
	}
	return scheme, b.String(), nil
}
func onoff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// Custom locations inherit the parent policy except for their explicit scheme and TLS identity.
func locationSettings(parent UpstreamSettings, l Location) UpstreamSettings {
	if l.Scheme != "" {
		parent.Scheme = l.Scheme
		if l.Scheme == "http" {
			parent.TLS = nil
		}
	}
	if l.TLS != nil {
		parent.TLS = l.TLS
	}
	return parent
}

func cloneUpstream(s UpstreamSettings) UpstreamSettings {
	if s.TLS != nil {
		v := *s.TLS
		s.TLS = &v
	}
	if s.ConnectSeconds != nil {
		v := *s.ConnectSeconds
		s.ConnectSeconds = &v
	}
	if s.ReadSeconds != nil {
		v := *s.ReadSeconds
		s.ReadSeconds = &v
	}
	if s.SendSeconds != nil {
		v := *s.SendSeconds
		s.SendSeconds = &v
	}
	if s.BodyBytes != nil {
		v := *s.BodyBytes
		s.BodyBytes = &v
	}
	if s.RequestBuffering != nil {
		v := *s.RequestBuffering
		s.RequestBuffering = &v
	}
	if s.ResponseBuffering != nil {
		v := *s.ResponseBuffering
		s.ResponseBuffering = &v
	}
	s.RequestHeaders = append([]Header(nil), s.RequestHeaders...)
	s.ResponseHeaders = append([]Header(nil), s.ResponseHeaders...)
	return s
}
