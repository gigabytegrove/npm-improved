// Package routing implements the first-party NGINX HTTP configuration compiler.
package routing

import (
	"fmt"
	"net"
	"net/netip"
	"net/url"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// These are development-stage configuration types, not a migration schema or API.
type Backend struct {
	Address            string
	Port               int
	Weight             int
	Backup             bool
	MaxFails           *int
	FailTimeoutSeconds int
	healthExcluded     bool // derived effective state; never an operator setting
}
type Pool struct {
	Algorithm string
	Backends  []Backend
}
type Location struct {
	Prefix        string
	Backend       Backend
	ReplacePrefix *string
}
type Proxy struct {
	Names     []string
	Disabled  bool
	Pool      Pool
	Locations []Location
	WebSocket bool
}
type Redirect struct {
	Names        []string
	Disabled     bool
	Destination  string
	Code         int
	PreservePath bool
}
type Dead struct {
	Names    []string
	Disabled bool
}
type Config struct {
	Proxies   []Proxy
	Redirects []Redirect
	DeadHosts []Dead
}
type Runtime struct {
	Root string
	Bind netip.Addr
	Port int
}

var label = regexp.MustCompile(`^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$`)
var safePath = regexp.MustCompile(`^/[a-zA-Z0-9._/-]+$`)
var literalPath = regexp.MustCompile(`^/[a-zA-Z0-9._~/-]*$`)
var revisionPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)

func name(s string, wildcard bool) (string, error) {
	s = strings.ToLower(s)
	prefix := ""
	if wildcard && strings.HasPrefix(s, "*.") {
		prefix = "*."
		s = s[2:]
	}
	if len(s) > 253 || len(s) == 0 || strings.HasSuffix(s, ".") {
		return "", fmt.Errorf("invalid hostname %q", s)
	}
	for _, part := range strings.Split(s, ".") {
		if !label.MatchString(part) {
			return "", fmt.Errorf("invalid hostname %q", s)
		}
	}
	return prefix + s, nil
}
func address(b Backend) (string, error) {
	if b.Port < 1 || b.Port > 65535 {
		return "", fmt.Errorf("invalid backend port %d", b.Port)
	}
	a := b.Address
	if ip, e := netip.ParseAddr(a); e == nil {
		if ip.Zone() != "" || ip.IsUnspecified() || ip.IsMulticast() {
			return "", fmt.Errorf("invalid backend IP %q", a)
		}
		a = ip.String()
	} else {
		var e error
		a, e = name(a, false)
		if e != nil {
			return "", e
		}
	}
	return net.JoinHostPort(a, strconv.Itoa(b.Port)), nil
}
func pool(p Pool) ([]string, error) {
	if len(p.Backends) == 0 {
		return nil, fmt.Errorf("pool has no backends")
	}
	switch p.Algorithm {
	case "", "round_robin", "least_conn", "ip_hash":
	default:
		return nil, fmt.Errorf("unsupported algorithm %q", p.Algorithm)
	}
	seen := map[string]bool{}
	primary := 0
	result := []string{}
	for _, b := range p.Backends {
		a, e := address(b)
		if e != nil {
			return nil, e
		}
		if seen[a] {
			return nil, fmt.Errorf("duplicate backend %s", a)
		}
		seen[a] = true
		if b.Weight < 0 || b.Weight > 65535 || b.FailTimeoutSeconds < 0 || b.FailTimeoutSeconds > 86400 || (b.MaxFails != nil && (*b.MaxFails < 0 || *b.MaxFails > 65535)) {
			return nil, fmt.Errorf("invalid backend parameters for %s", a)
		}
		if b.Backup {
			if p.Algorithm == "ip_hash" {
				return nil, fmt.Errorf("ip_hash cannot use backup servers")
			}
			a += " backup"
		} else {
			primary++
		}
		if b.Weight != 0 {
			a += fmt.Sprintf(" weight=%d", b.Weight)
		}
		if b.MaxFails != nil {
			a += fmt.Sprintf(" max_fails=%d", *b.MaxFails)
		}
		if b.FailTimeoutSeconds != 0 {
			a += fmt.Sprintf(" fail_timeout=%ds", b.FailTimeoutSeconds)
		}
		if b.healthExcluded {
			a += " down"
		}
		result = append(result, a)
	}
	if primary == 0 {
		return nil, fmt.Errorf("pool requires a primary backend")
	}
	return result, nil
}
func pathOK(s string) bool {
	if !literalPath.MatchString(s) || strings.Contains(s, "//") {
		return false
	}
	for _, p := range strings.Split(s, "/") {
		if p == "." || p == ".." {
			return false
		}
	}
	return true
}
func destination(d Redirect) (string, error) {
	u, e := url.Parse(d.Destination)
	if e != nil || u == nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil || u.Opaque != "" || u.Hostname() == "" || strings.ContainsAny(d.Destination, "\x00\r\n\t \"'\\$;{}#") {
		return "", fmt.Errorf("invalid redirect URL")
	}
	if ip, e := netip.ParseAddr(u.Hostname()); e != nil {
		if _, e = name(u.Hostname(), false); e != nil {
			return "", e
		}
	} else if ip.Zone() != "" {
		return "", fmt.Errorf("invalid redirect address")
	}
	if p := u.Port(); p != "" {
		n, e := strconv.Atoi(p)
		if e != nil || n < 1 || n > 65535 {
			return "", fmt.Errorf("invalid redirect port")
		}
	}
	switch d.Code {
	case 301, 302, 303, 307, 308:
	default:
		return "", fmt.Errorf("unsupported redirect status")
	}
	if d.PreservePath {
		if (u.Path != "" && u.Path != "/") || u.RawQuery != "" || u.ForceQuery {
			return "", fmt.Errorf("path preservation requires an origin-only destination in this development compiler")
		}
		return strings.TrimSuffix(d.Destination, "/") + "$request_uri", nil
	}
	return d.Destination, nil
}
func validateRuntime(r Runtime) error {
	if !safePath.MatchString(r.Root) || filepath.Clean(r.Root) != r.Root || len(filepath.Join(r.Root, "revision.sock")) > 100 || !r.Bind.IsValid() || r.Bind.Zone() != "" || r.Bind.IsMulticast() || r.Port < 1 || r.Port > 65535 {
		return fmt.Errorf("invalid runtime root or listener")
	}
	return nil
}

// Render compiles the complete development HTTP configuration. It accepts no raw directives.
// Frontend TLS, HTTPS upstream policy, access lists, custom pages, and streams
// are not implemented by this compiler yet, except for derived HTTP pool exclusion.
// No UI/API exposes this partial model.
func Render(r Runtime, c Config, rev string) ([]byte, error) {
	if e := validateRuntime(r); e != nil {
		return nil, e
	}
	if !revisionPattern.MatchString(rev) {
		return nil, fmt.Errorf("invalid revision")
	}
	var upstreams, servers strings.Builder
	used := map[string]bool{}
	names := func(ss []string, enabled bool) (string, error) {
		if len(ss) == 0 {
			return "", fmt.Errorf("hostnames required")
		}
		out := []string{}
		local := map[string]bool{}
		for _, s := range ss {
			n, e := name(s, true)
			if e != nil {
				return "", e
			}
			if local[n] || (enabled && used[n]) {
				return "", fmt.Errorf("duplicate hostname %s", n)
			}
			local[n] = true
			if enabled {
				used[n] = true
			}
			out = append(out, n)
		}
		return strings.Join(out, " "), nil
	}
	listen := net.JoinHostPort(r.Bind.String(), strconv.Itoa(r.Port))
	start := func(n string) { fmt.Fprintf(&servers, " server { listen %s; server_name %s;\n", listen, n) }
	for i, p := range c.Proxies {
		n, e := names(p.Names, !p.Disabled)
		if e != nil {
			return nil, e
		}
		members, e := pool(p.Pool)
		if e != nil {
			return nil, e
		}
		paths := map[string]bool{}
		for _, l := range p.Locations {
			if !pathOK(l.Prefix) || l.Prefix == "/" || paths[l.Prefix] {
				return nil, fmt.Errorf("invalid or duplicate custom location %q", l.Prefix)
			}
			paths[l.Prefix] = true
			if _, e = address(l.Backend); e != nil {
				return nil, e
			}
			if l.Backend.Weight != 0 || l.Backend.Backup || l.Backend.MaxFails != nil || l.Backend.FailTimeoutSeconds != 0 {
				return nil, fmt.Errorf("custom location requires a single plain backend")
			}
			if l.ReplacePrefix != nil && !pathOK(*l.ReplacePrefix) {
				return nil, fmt.Errorf("invalid replacement prefix")
			}
		}
		if p.Disabled {
			continue
		}
		id := fmt.Sprintf("npmi_pool_%d", i)
		fmt.Fprintf(&upstreams, " upstream %s {\n", id)
		if p.Pool.Algorithm == "least_conn" || p.Pool.Algorithm == "ip_hash" {
			fmt.Fprintf(&upstreams, "  %s;\n", p.Pool.Algorithm)
		}
		for _, m := range members {
			fmt.Fprintf(&upstreams, "  server %s;\n", m)
		}
		upstreams.WriteString(" }\n")
		start(n)
		servers.WriteString("  proxy_http_version 1.1; proxy_set_header Host $host; proxy_set_header X-Real-IP $remote_addr; proxy_set_header X-Forwarded-For $remote_addr; proxy_set_header X-Forwarded-Proto $scheme; proxy_set_header X-Forwarded-Host $host; proxy_set_header Forwarded \"\";\n")
		if p.WebSocket {
			servers.WriteString("  proxy_set_header Upgrade $http_upgrade; proxy_set_header Connection $npmi_connection;\n")
		} else {
			servers.WriteString("  proxy_set_header Upgrade \"\"; proxy_set_header Connection \"\";\n")
		}
		allExcluded := true
		for _, member := range p.Pool.Backends {
			if !member.healthExcluded {
				allExcluded = false
				break
			}
		}
		if allExcluded {
			servers.WriteString("  location / { return 503; }\n")
		} else {
			fmt.Fprintf(&servers, "  location / { proxy_pass http://%s; }\n", id)
		}
		for _, l := range p.Locations {
			a, _ := address(l.Backend)
			if l.ReplacePrefix != nil {
				a += *l.ReplacePrefix
			}
			fmt.Fprintf(&servers, "  location ^~ %s { proxy_pass http://%s; }\n", l.Prefix, a)
		}
		servers.WriteString(" }\n")
	}
	for _, d := range c.Redirects {
		n, e := names(d.Names, !d.Disabled)
		if e != nil {
			return nil, e
		}
		target, e := destination(d)
		if e != nil {
			return nil, e
		}
		u, _ := url.Parse(d.Destination)
		for _, s := range d.Names {
			n, _ := name(s, true)
			h := strings.ToLower(u.Hostname())
			if n == h || (strings.HasPrefix(n, "*.") && strings.HasSuffix(h, n[1:])) {
				return nil, fmt.Errorf("redirect loops to source hostname %s", h)
			}
		}
		if !d.Disabled {
			start(n)
			fmt.Fprintf(&servers, "  return %d \"%s\";\n }\n", d.Code, target)
		}
	}
	for _, d := range c.DeadHosts {
		n, e := names(d.Names, !d.Disabled)
		if e != nil {
			return nil, e
		}
		if !d.Disabled {
			start(n)
			servers.WriteString("  return 404;\n }\n")
		}
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# npmi-revision %s\nworker_processes 1;\npid %s/nginx.pid;\nerror_log stderr;\nevents { worker_connections 128; }\nhttp {\n access_log off;\n map $http_upgrade $npmi_connection { default upgrade; '' close; }\n server { listen %s default_server; server_name _; return 404; }\n server { listen unix:%s/revision.sock; server_name _; location / { return 200 '%s'; } }\n", rev, r.Root, listen, r.Root, rev)
	b.WriteString(upstreams.String())
	b.WriteString(servers.String())
	b.WriteString("}\n")
	return []byte(b.String()), nil
}
