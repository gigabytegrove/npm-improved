package routing

import (
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
)

func certPaths(r Runtime, ref CertificateRef, names []string) (string, string, error) {
	cert, key, _, err := managedMaterial(r.Root, ref, names, time.Now())
	return cert, key, err
}

// Stream supports native port-based TCP/UDP and explicit TCP TLS modes.
// SNI uses exact hostname mappings and an optional explicitly configured fallback.
// Missing/unknown SNI without fallback fails closed, not to an arbitrary backend.
type Stream struct {
	ID                                string `json:"ID,omitempty"`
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
			if s.TCP && s.UDP {
				// TCP observations must never change UDP's passive routing.
				udp := s.Pool
				udp.Backends = append([]Backend(nil), udp.Backends...)
				for j := range udp.Backends {
					udp.Backends[j].healthExcluded = false
				}
				p, err := streamPool(udp, id+"_udp")
				if err != nil {
					return "", err
				}
				fragment.WriteString(p)
			}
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
			destination := target
			if !tcp && s.TCP {
				destination = id + "_udp"
			}
			fmt.Fprintf(&servers, "proxy_pass %s; }\n", destination)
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
	out := slices.Clone(in)
	clonePool := func(p Pool) Pool {
		p.Backends = slices.Clone(p.Backends)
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
		s.SNI = slices.Clone(s.SNI)
		for j := range s.SNI {
			s.SNI[j].Names = slices.Clone(s.SNI[j].Names)
			s.SNI[j].Pool = clonePool(s.SNI[j].Pool)
		}
		if s.Fallback != nil {
			v := clonePool(*s.Fallback)
			s.Fallback = &v
		}
	}
	return out
}
