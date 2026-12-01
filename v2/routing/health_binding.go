package routing

import (
	"errors"
	"strings"

	"github.com/gigabytegrove/npm-improved/v2/health"
)

// HealthKind distinguishes direct and SNI TCP pools from HTTP proxy pools.
// The empty kind preserves existing HTTP health bindings. These are internal
// bindings in an immutable snapshot, not external user-configurable indices.
type HealthKind string

const (
	HTTPPool        HealthKind = ""
	TCPPool         HealthKind = "tcp"
	TCPSNIPool      HealthKind = "tcp-sni"
	TCPFallbackPool HealthKind = "tcp-fallback"
)

type healthKey struct {
	kind                   HealthKind
	object, route, backend int
}

func boundPool(c *Config, b HealthBinding) (*Pool, *Proxy, healthKey, error) {
	key := healthKey{kind: b.Kind, backend: b.Backend}
	invalid := errors.New("invalid or disabled health binding")
	if b.ID == "" || b.Backend < 0 {
		return nil, nil, key, invalid
	}
	var p *Pool
	var proxy *Proxy
	if b.Kind == HTTPPool {
		if b.Proxy < 0 || b.Proxy >= len(c.Proxies) || b.Stream != 0 || b.Route != 0 {
			return nil, nil, key, invalid
		}
		proxy = &c.Proxies[b.Proxy]
		if proxy.Disabled {
			return nil, nil, key, invalid
		}
		p = &proxy.Pool
		key.object = b.Proxy
	} else {
		if b.Stream < 0 || b.Stream >= len(c.Streams) || b.Proxy != 0 || b.Path != "" {
			return nil, nil, key, invalid
		}
		s := &c.Streams[b.Stream]
		if s.Disabled || !s.TCP {
			return nil, nil, key, invalid
		}
		key.object = b.Stream
		switch b.Kind {
		case TCPPool:
			if len(s.SNI) != 0 || b.Route != 0 {
				return nil, nil, key, invalid
			}
			p = &s.Pool
		case TCPSNIPool:
			if b.Route < 0 || b.Route >= len(s.SNI) {
				return nil, nil, key, invalid
			}
			key.route = b.Route
			p = &s.SNI[b.Route].Pool
		case TCPFallbackPool:
			if len(s.SNI) == 0 || s.Fallback == nil || b.Route != 0 {
				return nil, nil, key, invalid
			}
			p = s.Fallback
		default:
			return nil, nil, key, invalid
		}
	}
	if b.Backend >= len(p.Backends) {
		return nil, nil, key, invalid
	}
	return p, proxy, key, nil
}

// HTTP probes target the actual backend address, not the frontend listener.
// Explicit Host and TLS identities follow the approved upstream controls.
// Original Host mode has no incoming request during a probe: use the first
// configured exact host, then the explicit TLS identity or backend address
// when all configured names are wildcards. No fabricated wildcard hostname.
func configureProbe(t *health.Target, p *Proxy) error {
	if p == nil {
		t.Protocol = "tcp"
		return nil
	}
	scheme, _, err := upstreamDirectives(p.Upstream, p.Pool.Backends, p.WebSocket)
	if err != nil {
		return err
	}
	t.Protocol = scheme
	switch p.Upstream.HostMode {
	case "custom":
		t.Host = p.Upstream.HostOverride
	case "upstream":
		t.Host = t.Address
	default:
		for _, n := range p.Names {
			if !strings.HasPrefix(n, "*.") {
				t.Host = n
				break
			}
		}
		if t.Host == "" && p.Upstream.TLS != nil {
			t.Host = p.Upstream.TLS.ServerName
		}
		if t.Host == "" {
			t.Host = t.Address
		}
	}
	t.Host, err = hostIdentity(t.Host)
	if err != nil {
		return err
	}
	if t.Protocol == "https" {
		policy := p.Upstream.TLS
		identity := policy.ServerName
		if identity == "" {
			identity = t.Address
		}
		identity, err = hostIdentity(identity)
		if err != nil {
			return err
		}
		mode := "insecure"
		if policy.Verify {
			mode = "verify"
		}
		t.TLS = health.TLSOptions{Mode: mode, ServerName: identity, CAFile: policy.CAFile, SNI: policy.SNI}
	}
	return nil
}

func rejectDerivedHealth(c Config) error {
	check := func(p Pool) error {
		for _, b := range p.Backends {
			if b.healthExcluded {
				return errors.New("operator snapshot contains derived health state")
			}
		}
		return nil
	}
	for _, p := range c.Proxies {
		if err := check(p.Pool); err != nil {
			return err
		}
		for _, l := range p.Locations {
			if l.Backend.healthExcluded {
				return errors.New("custom location contains derived health state")
			}
		}
	}
	for _, s := range c.Streams {
		if err := check(s.Pool); err != nil {
			return err
		}
		for _, r := range s.SNI {
			if err := check(r.Pool); err != nil {
				return err
			}
		}
		if s.Fallback != nil {
			if err := check(*s.Fallback); err != nil {
				return err
			}
		}
	}
	return nil
}
