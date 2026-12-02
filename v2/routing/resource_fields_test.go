package routing

import (
	"encoding/json"
	"errors"
	"net/netip"
	"reflect"
	"strings"
	"testing"
)

func TestServiceCategoryIsolation(t *testing.T) {
	original := Config{Redirects: []Redirect{{ID: strings.Repeat("a", 32), Names: []string{"redirect.test"}, Destination: "https://target.test/", Code: 302}}}
	p := ProxyFields{Names: []string{"Proxy.Test"}, Pool: Pool{Backends: []Backend{{Address: "127.0.0.1", Port: 8080}}}, Upstream: &UpstreamSettings{RequestHeaders: []Header{{Name: "X-Application-Key", Value: "fixture-secret"}}}}
	c, proxyID, err := ApplyProxyMutation(original, ResourceMutation[ProxyFields]{Operation: "create", Fields: &p})
	if err != nil || len(c.Proxies) != 1 || c.Proxies[0].Names[0] != "proxy.test" || !reflect.DeepEqual(c.Redirects, original.Redirects) || len(original.Proxies) != 0 {
		t.Fatal("proxy mutation isolation", err)
	}
	p.Pool.Backends[0].Port = 9090
	p.Upstream.RequestHeaders[0].Value = "changed"
	if c.Proxies[0].Pool.Backends[0].Port != 8080 || c.Proxies[0].Upstream.RequestHeaders[0].Value != "fixture-secret" {
		t.Fatal("proxy fields were aliased")
	}
	records, err := ProxyRecords(c)
	if err != nil || len(records) != 1 || records[0].ID != proxyID {
		t.Fatal(records, err)
	}
	raw, err := json.Marshal(records)
	if err != nil || strings.Contains(string(raw), "fixture-secret") || !strings.Contains(string(raw), "X-Application-Key") {
		t.Fatal("header values not redacted", err)
	}
	input := records[0].ProxyFields
	input.Disabled = true
	c2, id, err := ApplyProxyMutation(c, ResourceMutation[ProxyFields]{Operation: "update", ID: proxyID, Fields: &input})
	if err != nil || id != proxyID || !c2.Proxies[0].Disabled || c2.Proxies[0].Upstream.RequestHeaders[0].Value != "fixture-secret" {
		t.Fatal("omitted write-only fields changed", err)
	}
	// A browser cannot supply even a syntactically valid filesystem path.
	input.Upstream = &UpstreamSettings{Scheme: "https", TLS: &UpstreamTLS{Verify: true, CAFile: "/etc/shadow"}}
	if _, _, err = ApplyProxyMutation(c2, ResourceMutation[ProxyFields]{Operation: "update", ID: proxyID, Fields: &input}); !errors.Is(err, ErrResourceInput) {
		t.Fatal("client trust path accepted", err)
	}
	d := DeadHostFields{Names: []string{"missing.test"}}
	c3, deadID, err := ApplyDeadHostMutation(c2, ResourceMutation[DeadHostFields]{Operation: "create", Fields: &d})
	if err != nil || len(c3.DeadHosts) != 1 || !reflect.DeepEqual(c2.Proxies, c3.Proxies) || !reflect.DeepEqual(c3.Redirects, original.Redirects) {
		t.Fatal("404 mutation isolation", err)
	}
	s := StreamFields{Bind: netip.MustParseAddr("127.0.0.1"), Port: 19000, TCP: true, UDP: true, Pool: Pool{Backends: []Backend{{Address: "127.0.0.1", Port: 19001}}}}
	c4, streamID, err := ApplyStreamMutation(c3, ResourceMutation[StreamFields]{Operation: "create", Fields: &s})
	if err != nil || len(c4.Streams) != 1 || !reflect.DeepEqual(c4.DeadHosts, c3.DeadHosts) {
		t.Fatal("stream mutation isolation", err)
	}
	if _, _, err := ApplyStreamMutation(c4, ResourceMutation[StreamFields]{Operation: "delete", ID: streamID, ConfirmID: deadID}); !errors.Is(err, ErrResourceConfirmation) {
		t.Fatal("cross-category confirmation accepted", err)
	}
	c5, _, err := ApplyStreamMutation(c4, ResourceMutation[StreamFields]{Operation: "delete", ID: streamID, ConfirmID: streamID})
	if err != nil || len(c5.Streams) != 0 || len(c4.Streams) != 1 || !reflect.DeepEqual(c5.DeadHosts, c4.DeadHosts) {
		t.Fatal("stream deletion isolation", err)
	}
	c6, _, err := ApplyDeadHostMutation(c5, ResourceMutation[DeadHostFields]{Operation: "delete", ID: deadID, ConfirmID: deadID})
	if err != nil || len(c6.DeadHosts) != 0 || !reflect.DeepEqual(c6.Proxies, c5.Proxies) {
		t.Fatal("404 deletion isolation", err)
	}
	if _, _, err := ApplyProxyMutation(c6, ResourceMutation[ProxyFields]{Operation: "delete", ID: proxyID, ConfirmID: proxyID}); err != nil {
		t.Fatal(err)
	}
}
