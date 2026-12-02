package routing

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/health"
)

func handoffBinding(id string, backend int) HealthBinding {
	return HealthBinding{ID: id, Backend: backend, Path: "/ready", Interval: time.Second, Timeout: 100 * time.Millisecond, Failures: 1, Recoveries: 1}
}

func TestHealthHandoffIdentity(t *testing.T) {
	prior := Config{Proxies: []Proxy{{Names: []string{"service.test"}, Pool: Pool{Backends: []Backend{{Address: "127.0.0.1", Port: 12001, healthExcluded: true}, {Address: "127.0.0.1", Port: 12002}}}}}}
	old := map[string]HealthBinding{"a": handoffBinding("a", 0)}
	for _, tc := range []struct {
		name   string
		change func(*Config, *HealthBinding)
		want   bool
	}{
		{"unchanged", func(*Config, *HealthBinding) {}, true},
		{"reordered", func(c *Config, b *HealthBinding) {
			p := &c.Proxies[0].Pool
			p.Backends[0], p.Backends[1] = p.Backends[1], p.Backends[0]
			b.Backend = 1
		}, true},
		{"different port", func(c *Config, _ *HealthBinding) { c.Proxies[0].Pool.Backends[0].Port++ }, false},
		{"different host", func(c *Config, _ *HealthBinding) { c.Proxies[0].Names[0] = "changed.test" }, false},
		{"different path", func(_ *Config, b *HealthBinding) { b.Path = "/new" }, false},
		{"disabled", func(c *Config, _ *HealthBinding) { c.Proxies[0].Pool.Backends[0].Disabled = true }, false},
		{"single backend", func(c *Config, _ *HealthBinding) { c.Proxies[0].Pool.Backends = c.Proxies[0].Pool.Backends[:1] }, false},
		{"different ID", func(_ *Config, b *HealthBinding) { b.ID = "new" }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next := cloneConfig(prior)
			next.Proxies[0].Pool.Backends[0].healthExcluded = false
			b := handoffBinding("a", 0)
			tc.change(&next, &b)
			got, err := carryHealthExclusions(&prior, old, &next, []HealthBinding{b})
			if err != nil || got[b.ID] != tc.want {
				t.Fatalf("exclusions %v, error %v, want %t", got, err, tc.want)
			}
			if !prior.Proxies[0].Pool.Backends[0].healthExcluded {
				t.Fatal("prior mutated")
			}
		})
	}
	if _, err := carryHealthExclusions(&prior, old, &prior, []HealthBinding{handoffBinding("a", 0)}); err == nil {
		t.Fatal("accepted operator-supplied derived exclusion")
	}
}

func TestHealthCloneCanonical(t *testing.T) {
	maxFails := 2
	c := Config{Proxies: []Proxy{{Names: []string{"service.test"}, Pool: Pool{Backends: []Backend{{Address: "127.0.0.1", Port: 12001, MaxFails: &maxFails}}}, Locations: []Location{}, AccessLists: []string{}, ForwardedSource: ForwardedSource{Trusted: []string{}}, Upstream: UpstreamSettings{RequestHeaders: []Header{}, ResponseHeaders: []Header{}}, ErrorPages: map[int]string{}}}, Redirects: []Redirect{}, DeadHosts: []Dead{}, Streams: []Stream{{Pool: Pool{Backends: []Backend{}}, SNI: []SNIRoute{{Names: []string{}, Pool: Pool{Backends: []Backend{}}}}, Fallback: &Pool{Backends: []Backend{}}}}, AccessLists: map[string]AccessList{"a": {Allow: []string{}, Deny: []string{}}}}
	for _, input := range []Config{{}, c} {
		a, err := EncodeConfig(input)
		if err != nil {
			t.Fatal(err)
		}
		b, err := EncodeConfig(cloneConfig(input))
		if err != nil || !bytes.Equal(a, b) {
			t.Fatalf("canonical snapshot changed: %s vs %s: %v", a, b, err)
		}
	}
	next := cloneConfig(c)
	next.Proxies[0].Names[0] = "changed.test"
	*next.Proxies[0].Pool.Backends[0].MaxFails = 3
	if c.Proxies[0].Names[0] != "service.test" || maxFails != 2 {
		t.Fatal("clone mutated caller state")
	}
}

func TestHealthOperatorSaveLive(t *testing.T) {
	nginx, err := exec.LookPath("nginx")
	if err != nil {
		t.Skip("nginx not installed")
	}
	makeBackend := func(body string) Backend {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, body) }))
		t.Cleanup(s.Close)
		a := s.Listener.Addr().(*net.TCPAddr)
		return Backend{Address: a.IP.String(), Port: a.Port}
	}
	primary, backup := makeBackend("primary"), makeBackend("backup")
	backup.Backup = true
	root, err := os.MkdirTemp("/tmp", "npmi-health-save-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	engine := Engine{Runtime: Runtime{Root: root, Bind: netip.MustParseAddr("127.0.0.1"), Port: port}, Nginx: nginx, Timeout: 3 * time.Second}
	old := Config{Proxies: []Proxy{{Names: []string{"service.test"}, Pool: Pool{Backends: []Backend{primary, backup}}}}}
	desired, err := EncodeConfig(old)
	if err != nil {
		t.Fatal(err)
	}
	db := &activationFixtureStore{node: "node-a", payload: desired}
	rev := strings.Repeat("1", 32)
	effective := cloneConfig(old)
	effective.Proxies[0].Pool.Backends[0].healthExcluded = true
	raw, err := Render(engine.Runtime, effective, rev)
	if err != nil {
		t.Fatal(err)
	}
	if err = replace(engine.path("active.conf"), raw); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(nginx, "-c", engine.path("active.conf"), "-g", "daemon off;")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGQUIT)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-done
		}
	}()
	ctx := context.Background()
	if err = engine.verify(ctx, rev); err != nil {
		t.Fatal(err)
	}
	tr := &http.Transport{DisableKeepAlives: true}
	defer tr.CloseIdleConnections()
	client := http.Client{Transport: tr, Timeout: time.Second}
	traffic := func(want string) {
		t.Helper()
		req, err := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/", port), nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = "service.test"
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != 200 || string(b) != want {
			t.Fatalf("traffic %d %s %v, want %s", res.StatusCode, b, err, want)
		}
	}
	binding := handoffBinding("a", 0)
	bindings := []HealthBinding{binding, handoffBinding("b", 1)}
	session, _, err := NewHealthSession(ctx, engine, "0", rev, old, bindings, map[string]bool{"a": true}, 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	traffic("backup")
	next := cloneConfig(old)
	next.Proxies[0].Pool.Algorithm = "least_conn"
	denied := errors.New("denied")
	store := &fencedLiveStore{activationFixtureStore: db, before: denied}
	if _, _, _, err = session.SaveOperator(ctx, store, 0, next, bindings, 1, 4); !errors.Is(err, denied) || session.retired || session.uncertain {
		t.Fatalf("failed save invalidated session: %v", err)
	}
	traffic("backup")
	store.before = nil
	result, replacement, monitor, err := session.SaveOperator(ctx, store, 0, next, bindings, 1, 4)
	if err != nil {
		t.Fatal(err)
	}
	if result.DatabaseRevision != 1 || replacement == nil || monitor == nil || !session.retired || !replacement.config.Proxies[0].Pool.Backends[0].healthExcluded || next.Proxies[0].Pool.Backends[0].healthExcluded {
		t.Fatal("bad handoff")
	}
	traffic("backup")
	status := monitor.Snapshot(time.Now())["a"]
	if status.Observation != health.Unknown || status.Eligibility != health.Excluded {
		t.Fatalf("bad status %+v", status)
	}
	want, err := EncodeConfig(next)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(want, db.payload) {
		t.Fatal("derived health leaked into DB")
	}
	if out, err := session.apply(ctx, "0", []health.Change{{ID: "a", Eligibility: health.Eligible}}); err == nil || out != health.Uncertain {
		t.Fatal("retired session mutated traffic")
	}
	traffic("backup")
	if err := monitor.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	traffic("primary")
	status = monitor.Snapshot(time.Now())["a"]
	if status.Observation != health.Healthy || status.Eligibility != health.Eligible {
		t.Fatalf("probe failed to recover %+v", status)
	}
	if db.rev != 1 || !bytes.Equal(want, db.payload) {
		t.Fatal("health reload wrote desired DB")
	}
}
