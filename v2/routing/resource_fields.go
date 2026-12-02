package routing

import (
	"maps"
	"net/netip"
	"os"
	"slices"
	"syscall"
)

// Separate resource DTOs preserve the approved distinct service categories.
// They do not expose a generic Config editor. Nested native routing types
// remain development contracts until the approved UI and API are qualified.
type ProxyFields struct {
	Names           []string          `json:"names"`
	Disabled        bool              `json:"disabled"`
	Pool            Pool              `json:"pool"`
	Locations       *[]Location       `json:"locations,omitempty"`
	WebSocket       bool              `json:"websocket"`
	Upstream        *UpstreamSettings `json:"upstream,omitempty"`
	Certificate     CertificateRef    `json:"certificate"`
	ForceSSL        bool              `json:"force_ssl"`
	ErrorPages      map[int]string    `json:"error_pages"`
	AccessLists     []string          `json:"access_lists"`
	ForwardedSource ForwardedSource   `json:"forwarded_source"`
}

type ProxyRecord struct {
	ID string `json:"id"`
	ProxyFields
	RequestHeaderNames  []string `json:"request_header_names"`
	ResponseHeaderNames []string `json:"response_header_names"`
	CustomTrust         bool     `json:"custom_trust"`
}

type DeadHostFields struct {
	Names      []string       `json:"names"`
	Disabled   bool           `json:"disabled"`
	ErrorPages map[int]string `json:"error_pages"`
}
type DeadHostRecord struct {
	ID string `json:"id"`
	DeadHostFields
}

type StreamFields struct {
	Bind           netip.Addr     `json:"bind"`
	Port           int            `json:"port"`
	TCP            bool           `json:"tcp"`
	UDP            bool           `json:"udp"`
	Disabled       bool           `json:"disabled"`
	ProxyProtocol  bool           `json:"proxy_protocol"`
	Pool           Pool           `json:"pool"`
	SNI            []SNIRoute     `json:"sni"`
	Fallback       *Pool          `json:"fallback"`
	Certificate    CertificateRef `json:"certificate"`
	ConnectSeconds int            `json:"connect_seconds"`
	SessionSeconds int            `json:"session_seconds"`
}
type StreamRecord struct {
	ID string `json:"id"`
	StreamFields
}

func resourceNames(names []string, wildcard bool) ([]string, error) {
	if len(names) < 1 || len(names) > 64 {
		return nil, ErrResourceInput
	}
	out := make([]string, 0, len(names))
	seen := make(map[string]bool, len(names))
	for _, raw := range names {
		n, err := name(raw, wildcard)
		if err != nil || seen[n] {
			return nil, ErrResourceInput
		}
		seen[n] = true
		out = append(out, n)
	}
	return out, nil
}

func resourcePages(pages map[int]string) bool {
	if len(pages) > 5 {
		return false
	}
	for code, id := range pages {
		if (code != 403 && code != 404 && code != 502 && code != 503 && code != 504) || !pageID.MatchString(id) {
			return false
		}
	}
	return true
}

func resourceCertificate(ref CertificateRef) bool {
	return ref == "" || certificateID.MatchString(string(ref))
}

func resourcePool(p Pool, allowEmpty bool) bool {
	if len(p.Backends) > 256 || (!allowEmpty && len(p.Backends) == 0) {
		return false
	}
	for _, b := range p.Backends {
		if b.healthExcluded {
			return false
		}
	}
	return true
}

// The public input may never select a filesystem path. For ordinary
// verification the server uses the Linux image's root-owned system trust
// bundle. Private CA enrollment needs its separate managed-resource workflow.
const systemTrustBundle = "/etc/ssl/certs/ca-certificates.crt"

func materializeResourceTLS(t, prior *UpstreamTLS) (*UpstreamTLS, error) {
	if t == nil {
		return nil, nil
	}
	if t.CAFile != "" {
		return nil, ErrResourceInput
	}
	next := *t
	if next.Verify {
		if prior != nil && prior.Verify && prior.CAFile != "" && prior.CAFile != systemTrustBundle {
			// Never silently replace a deliberately configured private trust
			// store. Omitting the upstream/location edit preserves it.
			return nil, ErrResourceInput
		}
		st, err := os.Stat(systemTrustBundle)
		if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0022 != 0 || st.Size() <= 0 || st.Size() > 2<<20 {
			return nil, ErrResourceInput
		}
		stat, ok := st.Sys().(*syscall.Stat_t)
		if !ok || stat.Uid != 0 {
			return nil, ErrResourceInput
		}
		next.CAFile = systemTrustBundle
	}
	return &next, nil
}

func buildProxyResource(id string, f *ProxyFields, prior *Proxy) (Proxy, error) {
	if f == nil || !resourcePool(f.Pool, false) || !resourceCertificate(f.Certificate) || !resourcePages(f.ErrorPages) || len(f.AccessLists) > 256 || len(f.ForwardedSource.Trusted) > 4096 || (f.ForceSSL && f.Certificate == "") {
		return Proxy{}, ErrResourceInput
	}
	names, err := resourceNames(f.Names, true)
	if err != nil {
		return Proxy{}, err
	}
	p := Proxy{ID: id, Names: names, Disabled: f.Disabled, Pool: f.Pool, WebSocket: f.WebSocket, Certificate: f.Certificate, ForceSSL: f.ForceSSL, ErrorPages: f.ErrorPages, AccessLists: f.AccessLists, ForwardedSource: f.ForwardedSource}
	if prior != nil {
		p.Upstream = prior.Upstream
		p.Locations = prior.Locations
	}
	if f.Upstream != nil {
		if len(f.Upstream.RequestHeaders) > 64 || len(f.Upstream.ResponseHeaders) > 64 {
			return Proxy{}, ErrResourceInput
		}
		next := *f.Upstream
		var oldTLS *UpstreamTLS
		if prior != nil {
			oldTLS = prior.Upstream.TLS
			// Header values are write-only. Omission preserves them; an
			// explicitly supplied empty array deliberately clears them.
			if next.RequestHeaders == nil {
				next.RequestHeaders = prior.Upstream.RequestHeaders
			}
			if next.ResponseHeaders == nil {
				next.ResponseHeaders = prior.Upstream.ResponseHeaders
			}
		}
		next.TLS, err = materializeResourceTLS(next.TLS, oldTLS)
		if err != nil {
			return Proxy{}, err
		}
		p.Upstream = next
	}
	if f.Locations != nil {
		if len(*f.Locations) > 128 {
			return Proxy{}, ErrResourceInput
		}
		p.Locations = slices.Clone(*f.Locations)
		for i := range p.Locations {
			loc := &p.Locations[i]
			var oldTLS *UpstreamTLS
			if prior != nil {
				for _, old := range prior.Locations {
					if old.Prefix == loc.Prefix {
						oldTLS = old.TLS
						break
					}
				}
			}
			loc.TLS, err = materializeResourceTLS(loc.TLS, oldTLS)
			if err != nil || loc.Backend.healthExcluded {
				return Proxy{}, ErrResourceInput
			}
		}
	}
	copied := cloneConfig(Config{Proxies: []Proxy{p}})
	return copied.Proxies[0], nil
}

// ProxyRecords projects only ordinary configuration. Custom header values
// and filesystem trust paths never enter an Operator/Viewer response.
func ProxyRecords(c Config) ([]ProxyRecord, error) {
	if _, err := resourceIdentityIndex(c.Proxies, func(p Proxy) string { return p.ID }); err != nil {
		return nil, err
	}
	out := make([]ProxyRecord, 0, len(c.Proxies))
	for _, p := range cloneConfig(c).Proxies {
		record := ProxyRecord{ID: p.ID, RequestHeaderNames: []string{}, ResponseHeaderNames: []string{}}
		for _, h := range p.Upstream.RequestHeaders {
			record.RequestHeaderNames = append(record.RequestHeaderNames, h.Name)
		}
		for _, h := range p.Upstream.ResponseHeaders {
			record.ResponseHeaderNames = append(record.ResponseHeaderNames, h.Name)
		}
		p.Upstream.RequestHeaders, p.Upstream.ResponseHeaders = nil, nil
		redactTLS := func(t *UpstreamTLS) {
			if t != nil {
				record.CustomTrust = record.CustomTrust || (t.CAFile != "" && t.CAFile != systemTrustBundle)
				t.CAFile = ""
			}
		}
		redactTLS(p.Upstream.TLS)
		for i := range p.Locations {
			redactTLS(p.Locations[i].TLS)
		}
		record.ProxyFields = ProxyFields{Names: p.Names, Disabled: p.Disabled, Pool: p.Pool, Locations: &p.Locations, WebSocket: p.WebSocket, Upstream: &p.Upstream, Certificate: p.Certificate, ForceSSL: p.ForceSSL, ErrorPages: p.ErrorPages, AccessLists: p.AccessLists, ForwardedSource: p.ForwardedSource}
		out = append(out, record)
	}
	return out, nil
}

func ApplyProxyMutation(previous Config, mutation ResourceMutation[ProxyFields]) (Config, string, error) {
	candidate := cloneConfig(previous)
	items, id, err := mutateResourceCollection(candidate.Proxies, mutation, func(p Proxy) string { return p.ID }, buildProxyResource, newRevision)
	if err != nil {
		return Config{}, "", err
	}
	candidate.Proxies = items
	return candidate, id, nil
}

func buildDeadHostResource(id string, f *DeadHostFields, _ *Dead) (Dead, error) {
	if f == nil || !resourcePages(f.ErrorPages) {
		return Dead{}, ErrResourceInput
	}
	names, err := resourceNames(f.Names, true)
	if err != nil {
		return Dead{}, err
	}
	return Dead{ID: id, Names: names, Disabled: f.Disabled, ErrorPages: maps.Clone(f.ErrorPages)}, nil
}

func DeadHostRecords(c Config) ([]DeadHostRecord, error) {
	if _, err := resourceIdentityIndex(c.DeadHosts, func(p Dead) string { return p.ID }); err != nil {
		return nil, err
	}
	out := make([]DeadHostRecord, 0, len(c.DeadHosts))
	for _, d := range c.DeadHosts {
		out = append(out, DeadHostRecord{ID: d.ID, DeadHostFields: DeadHostFields{Names: slices.Clone(d.Names), Disabled: d.Disabled, ErrorPages: maps.Clone(d.ErrorPages)}})
	}
	return out, nil
}

func ApplyDeadHostMutation(previous Config, mutation ResourceMutation[DeadHostFields]) (Config, string, error) {
	candidate := cloneConfig(previous)
	items, id, err := mutateResourceCollection(candidate.DeadHosts, mutation, func(p Dead) string { return p.ID }, buildDeadHostResource, newRevision)
	if err != nil {
		return Config{}, "", err
	}
	candidate.DeadHosts = items
	return candidate, id, nil
}

func buildStreamResource(id string, f *StreamFields, _ *Stream) (Stream, error) {
	if f == nil || !f.Bind.IsValid() || f.Bind.Is4In6() || f.Bind.Zone() != "" || f.Bind.IsMulticast() || f.Port < 1 || f.Port > 65535 || (!f.TCP && !f.UDP) || len(f.SNI) > 64 || !resourcePool(f.Pool, len(f.SNI) > 0) || !resourceCertificate(f.Certificate) {
		return Stream{}, ErrResourceInput
	}
	s := Stream{ID: id, Bind: f.Bind, Port: f.Port, TCP: f.TCP, UDP: f.UDP, Disabled: f.Disabled, ProxyProtocol: f.ProxyProtocol, Pool: f.Pool, SNI: slices.Clone(f.SNI), Fallback: f.Fallback, Certificate: f.Certificate, ConnectSeconds: f.ConnectSeconds, SessionSeconds: f.SessionSeconds}
	for i := range s.SNI {
		names, err := resourceNames(s.SNI[i].Names, false)
		if err != nil || !resourcePool(s.SNI[i].Pool, false) {
			return Stream{}, ErrResourceInput
		}
		s.SNI[i].Names = names
	}
	if s.Fallback != nil && !resourcePool(*s.Fallback, false) {
		return Stream{}, ErrResourceInput
	}
	return cloneStreams([]Stream{s})[0], nil
}

func StreamRecords(c Config) ([]StreamRecord, error) {
	if _, err := resourceIdentityIndex(c.Streams, func(p Stream) string { return p.ID }); err != nil {
		return nil, err
	}
	out := make([]StreamRecord, 0, len(c.Streams))
	for _, s := range cloneStreams(c.Streams) {
		out = append(out, StreamRecord{ID: s.ID, StreamFields: StreamFields{Bind: s.Bind, Port: s.Port, TCP: s.TCP, UDP: s.UDP, Disabled: s.Disabled, ProxyProtocol: s.ProxyProtocol, Pool: s.Pool, SNI: s.SNI, Fallback: s.Fallback, Certificate: s.Certificate, ConnectSeconds: s.ConnectSeconds, SessionSeconds: s.SessionSeconds}})
	}
	return out, nil
}

func ApplyStreamMutation(previous Config, mutation ResourceMutation[StreamFields]) (Config, string, error) {
	candidate := cloneConfig(previous)
	items, id, err := mutateResourceCollection(candidate.Streams, mutation, func(p Stream) string { return p.ID }, buildStreamResource, newRevision)
	if err != nil {
		return Config{}, "", err
	}
	candidate.Streams = items
	return candidate, id, nil
}
