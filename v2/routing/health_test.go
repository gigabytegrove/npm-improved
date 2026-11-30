package routing

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"strconv"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/health"
)

func TestLiveHealthFailover(t *testing.T) {
	nginx, err := exec.LookPath("nginx")
	if err != nil {
		t.Skip("NGINX unavailable")
	}
	root, err := os.MkdirTemp("/tmp", "npmi-health-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	fixture := func(id string) (Backend, *atomic.Bool, *atomic.Int32) {
		healthy := &atomic.Bool{}
		healthy.Store(true)
		requests := &atomic.Int32{}
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/health" {
				if !healthy.Load() {
					w.WriteHeader(503)
				}
				return
			}
			requests.Add(1)
			fmt.Fprint(w, id)
		}))
		t.Cleanup(s.Close)
		h, p, _ := net.SplitHostPort(s.Listener.Addr().String())
		port, _ := strconv.Atoi(p)
		return Backend{Address: h, Port: port}, healthy, requests
	}
	a, ah, ar := fixture("primary")
	b, bh, br := fixture("backup")
	other, _, _ := fixture("other")
	b.Backup = true
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	cfg := Config{Proxies: []Proxy{{Names: []string{"pool.test"}, Pool: Pool{Backends: []Backend{a, b}}, Locations: []Location{{Prefix: "/other", Backend: other}}}, {Names: []string{"other.test"}, Pool: Pool{Backends: []Backend{other}}}}}
	engine := Engine{Runtime: Runtime{Root: root, Bind: netip.MustParseAddr("127.0.0.1"), Port: port}, Nginx: nginx, Timeout: 3 * time.Second}
	rev := "11111111111111111111111111111111"
	data, err := Render(engine.Runtime, cfg, rev)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(engine.path("active.conf"), data, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(nginx, "-c", engine.path("active.conf"), "-g", "daemon off;")
	log, err := os.Create(engine.path("test.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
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
	bindings := []HealthBinding{{ID: "primary", Proxy: 0, Backend: 0, Path: "/health", Interval: 100 * time.Millisecond, Timeout: 80 * time.Millisecond, Failures: 2, Recoveries: 2}, {ID: "backup", Proxy: 0, Backend: 1, Path: "/health", Interval: 100 * time.Millisecond, Timeout: 80 * time.Millisecond, Failures: 2, Recoveries: 2}}
	session, m, err := NewHealthSession(ctx, engine, "operator-1", rev, cfg, bindings, nil, 2, 8)
	if err != nil {
		t.Fatal(err)
	}
	tr := &http.Transport{DisableKeepAlives: true}
	defer tr.CloseIdleConnections()
	client := http.Client{Transport: tr, Timeout: time.Second}
	get := func(host, path string, wantCode int, wantBody string) {
		t.Helper()
		req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d%s", port, path), nil)
		req.Host = host
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(res.Body)
		res.Body.Close()
		if err != nil || res.StatusCode != wantCode || (wantBody != "" && string(body) != wantBody) {
			t.Fatalf("%s%s: %d %q (%v)", host, path, res.StatusCode, body, err)
		}
	}
	rounds := func(n int) {
		t.Helper()
		for i := 0; i < n; i++ {
			if err := m.Tick(ctx); err != nil {
				t.Fatal(err)
			}
			time.Sleep(115 * time.Millisecond)
		}
	}
	get("pool.test", "/", 200, "primary")
	ah.Store(false)
	rounds(2)
	if s := m.Snapshot(time.Now())["primary"]; s.Eligibility != health.Excluded {
		t.Fatal(s)
	}
	previous := ar.Load()
	get("pool.test", "/", 200, "backup")
	if ar.Load() != previous {
		t.Fatal("excluded primary received traffic")
	}
	bh.Store(false)
	rounds(2)
	previous = ar.Load()
	backupPrevious := br.Load()
	get("pool.test", "/", 503, "")
	if ar.Load() != previous || br.Load() != backupPrevious {
		t.Fatal("excluded backend received traffic")
	}
	get("other.test", "/", 200, "other")
	get("pool.test", "/other", 200, "other")
	ah.Store(true)
	rounds(2)
	get("pool.test", "/", 200, "primary")
	bh.Store(true)
	rounds(2)
	get("pool.test", "/", 200, "primary")
	if cfg.Proxies[0].Pool.Backends[0].healthExcluded || cfg.Proxies[0].Pool.Backends[1].healthExcluded {
		t.Fatal("operator config mutated")
	}
	// A real concurrent operator revision invalidates the previous health session.
	newConfig := cloneConfig(cfg)
	newConfig.DeadHosts = []Dead{{Names: []string{"new.test"}}}
	if _, err = engine.Save(ctx, session.effectiveRevision, newConfig); err != nil {
		t.Fatal(err)
	}
	ah.Store(false)
	if err = m.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	time.Sleep(115 * time.Millisecond)
	if err = m.Tick(ctx); err == nil {
		t.Fatal("stale health session overwrote operator edit")
	}
	if m.Snapshot(time.Now())["primary"].Eligibility != health.Unverified {
		t.Fatal("stale session claimed verified eligibility")
	}
	get("pool.test", "/", 200, "primary")
	get("new.test", "/", 404, "")
}
