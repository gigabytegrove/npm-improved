package routing

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"
)

// Named map captures preserve the original escaped path and query. No decoding,
// re-encoding or regex supplied by the operator enters the generated directives.
const redirectMaps = ` map $request_uri $npmi_redirect_path { default /; ~^(?<npmi_rpath>[^?]*) $npmi_rpath; }
 map $request_uri $npmi_redirect_query { default ""; ~^[^?]*[?](?<npmi_rquery>.*)$ $npmi_rquery; }
 map $request_uri $npmi_redirect_append { default ""; ~^[^?]*[?](?<npmi_rappend>.+)$ &$npmi_rappend; }
`

// Detect cycles among enabled redirect objects using NGINX's exact-name then
// longest leading-wildcard precedence. Explicit destinations on unrelated
// ports are not assumed to be this node. Public bridge publication mapping
// remains a separately configured deployment boundary.
func validateRedirectCycles(r Runtime, c Config) error {
	type route struct {
		name     string
		redirect int
	}
	var routes []route
	add := func(names []string, disabled bool, index int) {
		if disabled {
			return
		}
		for _, n := range names {
			if v, err := name(n, true); err == nil {
				routes = append(routes, route{v, index})
			}
		}
	}
	for _, p := range c.Proxies {
		add(p.Names, p.Disabled, -1)
	}
	for _, d := range c.DeadHosts {
		add(d.Names, d.Disabled, -1)
	}
	for i, d := range c.Redirects {
		add(d.Names, d.Disabled, i)
	}
	resolve := func(host string) int {
		best, score := -1, -1
		for _, v := range routes {
			if v.name == host {
				return v.redirect
			}
			if strings.HasPrefix(v.name, "*.") && strings.HasSuffix(host, v.name[1:]) && len(v.name) > score {
				best, score = v.redirect, len(v.name)
			}
		}
		return best
	}
	edges := make([]int, len(c.Redirects))
	for i, d := range c.Redirects {
		edges[i] = -1
		if d.Disabled {
			continue
		}
		u, err := url.Parse(d.Destination)
		if err != nil {
			continue
		}
		if u.Scheme != "http" && u.Scheme != "https" {
			continue
		}
		if p := u.Port(); p != "" {
			v, err := strconv.Atoi(p)
			if err != nil {
				continue
			}
			if u.Scheme == "http" && v != 80 && v != r.Port || u.Scheme == "https" && v != 443 && v != r.HTTPSPort {
				continue
			}
		}
		j := resolve(strings.ToLower(u.Hostname()))
		if j < 0 {
			continue
		}
		if u.Scheme == "https" && c.Redirects[j].Certificate == "" {
			continue
		}
		edges[i] = j
	}
	state := make([]uint8, len(edges))
	for i := range edges {
		if state[i] != 0 {
			continue
		}
		var path []int
		j := i
		for j >= 0 && state[j] == 0 {
			state[j] = 1
			path = append(path, j)
			j = edges[j]
		}
		if j >= 0 && state[j] == 1 {
			return fmt.Errorf("redirect cycle involving %s", strings.Join(c.Redirects[j].Names, ", "))
		}
		for _, v := range path {
			state[v] = 2
		}
	}
	return nil
}
