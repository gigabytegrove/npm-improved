package routing

import (
	"fmt"
	"net/netip"
	"sort"
	"strings"
)

// AccessList is a reusable network policy. A list grants if its allow rule
// matches or its explicit default is allow. Any matching explicit deny across
// all attached lists vetoes every grant. Default denial is not a veto.
// Basic credentials are not accepted by this native network compiler yet.
type AccessList struct {
	Allow, Deny        []string
	DefaultAllow       bool
	BasicCredentialRef string
	Mode               string
}

// ForwardedSource uses the directly observed peer by default. Only configured
// trusted proxy CIDRs may supply an X-Forwarded-For chain, which NGINX resolves
// recursively to the last nontrusted address. No client-supplied trust flags.
type ForwardedSource struct {
	Trusted []string
}

func normalizedPrefixes(in []string) ([]string, error) {
	if len(in) > 4096 {
		return nil, fmt.Errorf("too many network rules")
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, s := range in {
		p, err := netip.ParsePrefix(s)
		if err != nil {
			a, e := netip.ParseAddr(s)
			if e != nil || a.Zone() != "" {
				return nil, fmt.Errorf("invalid network address %q", s)
			}
			p = netip.PrefixFrom(a, a.BitLen())
		}
		if p.Addr().Is4In6() || p.Addr().Zone() != "" {
			return nil, fmt.Errorf("use native IPv4 or IPv6 network")
		}
		n := p.Masked().String()
		if !seen[n] {
			seen[n] = true
			out = append(out, n)
		}
	}
	sort.Strings(out)
	return out, nil
}
func sourceDirectives(s ForwardedSource) (string, error) {
	prefixes, err := normalizedPrefixes(s.Trusted)
	if err != nil {
		return "", err
	}
	if len(prefixes) == 0 {
		return "", nil
	}
	var b strings.Builder
	for _, p := range prefixes {
		// A globally trusted proxy range accepts arbitrary spoofed headers.
		// Reject it rather than allow accidental anonymous source substitution.
		if p == "0.0.0.0/0" || p == "::/0" {
			return "", fmt.Errorf("trusted forwarding requires a bounded proxy network")
		}
		fmt.Fprintf(&b, "  set_real_ip_from %s;\n", p)
	}
	b.WriteString("  real_ip_header X-Forwarded-For; real_ip_recursive on;\n")
	return b.String(), nil
}

type accessCompiler struct {
	lists   map[string]AccessList
	indices map[string]int
	globals strings.Builder
}

func newAccessCompiler(lists map[string]AccessList) (*accessCompiler, error) {
	if len(lists) > 256 {
		return nil, fmt.Errorf("too many access lists")
	}
	a := &accessCompiler{lists: lists, indices: map[string]int{}}
	ids := make([]string, 0, len(lists))
	for id := range lists {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if !pageID.MatchString(id) {
			return nil, fmt.Errorf("invalid access list identifier")
		}
		p := lists[id]
		if p.Mode != "" && p.Mode != "both" && p.Mode != "either" {
			return nil, fmt.Errorf("invalid access list mode")
		}
		allow, err := normalizedPrefixes(p.Allow)
		if err != nil {
			return nil, err
		}
		deny, err := normalizedPrefixes(p.Deny)
		if err != nil {
			return nil, err
		}
		if p.BasicCredentialRef != "" {
			if !pageID.MatchString(p.BasicCredentialRef) {
				return nil, fmt.Errorf("invalid Basic Authentication credential reference")
			}
			continue
		}
		index := len(a.indices)
		a.indices[id] = index
		defaultGrant := 0
		if p.DefaultAllow {
			defaultGrant = 1
		}
		fmt.Fprintf(&a.globals, " geo $remote_addr $npmi_allow_%d { default %d;\n", index, defaultGrant)
		for _, n := range allow {
			fmt.Fprintf(&a.globals, "  %s 1;\n", n)
		}
		a.globals.WriteString(" }\n")
		fmt.Fprintf(&a.globals, " geo $remote_addr $npmi_deny_%d { default 0;\n", index)
		for _, n := range deny {
			fmt.Fprintf(&a.globals, "  %s 1;\n", n)
		}
		a.globals.WriteString(" }\n")
	}
	return a, nil
}
func (a *accessCompiler) host(refs []string, index int) (string, error) {
	if len(refs) == 0 {
		return "", nil
	}
	if len(refs) > 256 {
		return "", fmt.Errorf("too many access list assignments")
	}
	seen := map[string]bool{}
	ids := make([]string, 0, len(refs))
	for _, id := range refs {
		if !seen[id] {
			ids = append(ids, id)
			seen[id] = true
		}
	}
	sort.Strings(ids)
	var allows []string
	var b strings.Builder
	for _, id := range ids {
		p, ok := a.lists[id]
		if !ok {
			return "", fmt.Errorf("missing access list reference %s", id)
		}
		if p.BasicCredentialRef != "" {
			return "", fmt.Errorf("Basic Authentication policy is not yet qualified; refusing partial activation")
		}
		n := a.indices[id]
		allows = append(allows, fmt.Sprintf("${npmi_allow_%d}", n))
		fmt.Fprintf(&b, "  if ($npmi_deny_%d = 1) { return 403; }\n", n)
	}
	// Inputs are exclusively native 0/1 geo variables, and the expression is
	// order independent. Server rewrite restrictions also precede 503 returns
	// and all custom location routing; error locations are internal only.
	variable := fmt.Sprintf("npmi_host_grant_%d", index)
	fmt.Fprintf(&a.globals, " map %s $%s { default 0; ~1 1; }\n", nginxLiteral(strings.Join(allows, ":")), variable)
	fmt.Fprintf(&b, "  if ($%s = 0) { return 403; }\n", variable)
	return b.String(), nil
}
