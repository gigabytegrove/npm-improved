package routing

import (
	"context"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/health"
)

func TestHTTPSHealthActivation(t *testing.T) {
	nginx, err := exec.LookPath("nginx")
	if err != nil {
		t.Skip("NGINX unavailable")
	}
	root, err := os.MkdirTemp("/tmp", "npmi-h14-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	type fixture struct {
		server          *httptest.Server
		healthy         atomic.Bool
		probes, traffic atomic.Int32
	}
	makeFixture := func(id string) *fixture {
		f := &fixture{}
		f.healthy.Store(true)
		f.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Host != "virtual.test" || r.TLS.ServerName != "example.com" {
				w.WriteHeader(421)
				return
			}
			if r.URL.Path == "/ready" {
				f.probes.Add(1)
				if !f.healthy.Load() {
					w.WriteHeader(503)
					return
				}
				w.WriteHeader(204)
				return
			}
			f.traffic.Add(1)
			fmt.Fprint(w, id)
		}))
		t.Cleanup(f.server.Close)
		return f
	}
	a, b, d := makeFixture("primary"), makeFixture("backup"), makeFixture("disabled")
	if err := a.server.Certificate().VerifyHostname("example.com"); err != nil {
		t.Fatal(err)
	}
	ca := filepath.Join(root, "ca.pem")
	if err := os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: a.server.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	backend := func(s *httptest.Server) Backend {
		h, p, _ := net.SplitHostPort(s.Listener.Addr().String())
		port, _ := strconv.Atoi(p)
		return Backend{Address: h, Port: port}
	}
	pa, pb, pd := backend(a.server), backend(b.server), backend(d.server)
	pb.Backup = true
	pd.Disabled = true
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "unrelated") }))
	defer other.Close()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	cfg := Config{Proxies: []Proxy{{Names: []string{"pool.test"}, Pool: Pool{Backends: []Backend{pa, pb, pd}}, Upstream: UpstreamSettings{Scheme: "https", HostMode: "custom", HostOverride: "virtual.test", TLS: &UpstreamTLS{Verify: true, SNI: true, ServerName: "example.com", CAFile: ca}}}, {Names: []string{"other.test"}, Pool: Pool{Backends: []Backend{backend(other)}}}}, Pages: PageLibrary{Pages: map[string]Page{"outage": {Title: "Pool offline"}}, Errors: map[int]string{503: "outage"}}}
	engine := Engine{Runtime: Runtime{Root: root, Bind: netip.MustParseAddr("127.0.0.1"), Port: port}, Nginx: nginx, Timeout: 4 * time.Second}
	rev := "11111111111111111111111111111111"
	data, err := Render(engine.Runtime, cfg, rev)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(engine.path("active.conf"), data, 0600); err != nil {
		t.Fatal(err)
	}
	log, err := os.Create(engine.path("test.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	cmd := exec.Command(nginx, "-c", engine.path("active.conf"), "-g", "daemon off;")
	cmd.Stdout = log
	cmd.Stderr = log
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = cmd.Process.Signal(syscall.SIGQUIT)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
		if t.Failed() {
			data, _ := os.ReadFile(log.Name())
			t.Log(string(data))
		}
	}()
	ctx := context.Background()
	if err = engine.verify(ctx, rev); err != nil {
		t.Fatal(err)
	}
	bindings := []HealthBinding{}
	for i, id := range []string{"primary", "backup", "disabled"} {
		bindings = append(bindings, HealthBinding{ID: id, Backend: i, Path: "/ready", Interval: 100 * time.Millisecond, Timeout: 80 * time.Millisecond, Failures: 2, Recoveries: 2})
	}
	_, m, err := NewHealthSession(ctx, engine, "operator-1", rev, cfg, bindings, nil, 3, 8)
	if err != nil {
		t.Fatal(err)
	}
	runctx, cancel := context.WithCancel(ctx)
	stopped := make(chan error, 1)
	failures := make(chan error, 20)
	go func() {
		stopped <- m.Run(runctx, 20*time.Millisecond, func(e error) {
			select {
			case failures <- e:
			default:
			}
		})
	}()
	defer func() { cancel(); <-stopped }()
	tr := &http.Transport{DisableKeepAlives: true}
	defer tr.CloseIdleConnections()
	client := http.Client{Transport: tr, Timeout: 2 * time.Second}
	get := func(host string, code int, body string) {
		t.Helper()
		req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/", port), nil)
		req.Host = host
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != code || !strings.Contains(string(raw), body) {
			t.Fatalf("%s: got %d %q (%v)", host, res.StatusCode, raw, err)
		}
	}
	await := func(id string, elig health.Eligibility, obs health.Observation) {
		t.Helper()
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) {
			select {
			case e := <-failures:
				t.Fatal(e)
			default:
			}
			s := m.Snapshot(time.Now())[id]
			if s.Eligibility == elig && s.Observation == obs {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("waiting for %s %s %s: %+v", id, elig, obs, m.Snapshot(time.Now()))
	}
	await("primary", health.Eligible, health.Healthy)
	await("backup", health.Eligible, health.Healthy)
	get("pool.test", 200, "primary")
	a.healthy.Store(false)
	await("primary", health.Excluded, health.Unhealthy)
	n := a.traffic.Load()
	get("pool.test", 200, "backup")
	if a.traffic.Load() != n {
		t.Fatal("excluded primary received customer traffic")
	}
	b.healthy.Store(false)
	await("backup", health.Excluded, health.Unhealthy)
	n = b.traffic.Load()
	get("pool.test", 503, "Pool offline")
	get("other.test", 200, "unrelated")
	if b.traffic.Load() != n {
		t.Fatal("excluded backup received customer traffic")
	}
	a.healthy.Store(true)
	await("primary", health.Eligible, health.Healthy)
	get("pool.test", 200, "primary")
	await("disabled", health.Excluded, health.Disabled)
	if d.probes.Load() != 0 || d.traffic.Load() != 0 {
		t.Fatal("disabled backend used")
	}
	if cfg.Proxies[0].Pool.Backends[0].healthExcluded {
		t.Fatal("operator snapshot mutated")
	}
}

func TestStreamHealthIsolation(t *testing.T) {
	addr := netip.MustParseAddr("127.0.0.1")
	p := Pool{Backends: []Backend{{Address: "127.0.0.1", Port: 12345}, {Address: "127.0.0.2", Port: 12345, Disabled: true}}}
	cfg := Config{Streams: []Stream{{Bind: addr, Port: 23456, TCP: true, UDP: true, Pool: p}, {Bind: addr, Port: 23457, TCP: true, SNI: []SNIRoute{{Names: []string{"example.test"}, Pool: p}}, Fallback: &p}, {Bind: addr, Port: 23458, UDP: true, Pool: p}}}
	c := cloneConfig(cfg)
	for _, b := range []HealthBinding{{ID: "direct", Kind: TCPPool}, {ID: "sni", Kind: TCPSNIPool, Stream: 1}, {ID: "fallback", Kind: TCPFallbackPool, Stream: 1}} {
		pool, proxy, _, err := boundPool(&c, b)
		if err != nil || proxy != nil {
			t.Fatalf("binding %v: %v", b, err)
		}
		pool.Backends[0].healthExcluded = true
	}
	if err := rejectDerivedHealth(cfg); err != nil {
		t.Fatal("original mutated", err)
	}
	if rejectDerivedHealth(c) == nil {
		t.Fatal("derived state accepted as operator input")
	}
	for _, b := range []HealthBinding{{ID: "udp", Kind: TCPPool, Stream: 2}, {ID: "path", Kind: TCPPool, Path: "/"}, {ID: "bad", Kind: TCPSNIPool, Stream: 1, Route: 4}, {ID: "bad", Kind: TCPFallbackPool}} {
		if _, _, _, err := boundPool(&c, b); err == nil {
			t.Fatalf("accepted invalid binding %+v", b)
		}
	}
	rendered, err := renderStreams(Runtime{Bind: addr, Port: 8080}, c.Streams)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"upstream npmi_stream_0 {\n  server 127.0.0.1:12345 down;\n  server 127.0.0.2:12345 down;", "upstream npmi_stream_0_udp {\n  server 127.0.0.1:12345;\n  server 127.0.0.2:12345 down;", "proxy_pass npmi_stream_0_udp;", "upstream npmi_stream_1_fallback {\n  server 127.0.0.1:12345 down;"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("missing %q in %s", want, rendered)
		}
	}
}
