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
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const initial = "11111111111111111111111111111111"

func fixture(t *testing.T, value string) (Backend, *httptest.Server) {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s %s %s", value, r.URL.RequestURI(), r.Header.Get("X-Forwarded-For"))
	}))
	t.Cleanup(s.Close)
	host, p, _ := net.SplitHostPort(strings.TrimPrefix(s.URL, "http://"))
	port, _ := strconv.Atoi(p)
	return Backend{Address: host, Port: port}, s
}
func sample(a, b Backend) Config {
	replacement := "/new/"
	return Config{Proxies: []Proxy{{Names: []string{"one.test", "alias.test"}, Pool: Pool{Backends: []Backend{a}}, Locations: []Location{{Prefix: "/api/", Backend: b, ReplacePrefix: &replacement}}}}, Redirects: []Redirect{{Names: []string{"redirect.test"}, Destination: "https://target.test", Code: 308, PreservePath: true}}, DeadHosts: []Dead{{Names: []string{"dead.test"}}}}
}
func TestRejectInvalid(t *testing.T) {
	r := Runtime{Root: "/tmp/npmi", Bind: netip.MustParseAddr("127.0.0.1"), Port: 12345}
	a := Backend{Address: "127.0.0.1", Port: 80}
	for _, tc := range []struct {
		name   string
		mutate func(*Config)
	}{
		{"duplicate across categories", func(c *Config) { c.DeadHosts[0].Names = []string{"ONE.test"} }},
		{"directive injection", func(c *Config) { c.Proxies[0].Names = []string{"foo; return 200;"} }},
		{"invalid backend port", func(c *Config) { c.Proxies[0].Pool.Backends[0].Port = 0 }},
		{"backend injection", func(c *Config) { c.Proxies[0].Pool.Backends[0].Address = "x;" }},
		{"duplicate backend", func(c *Config) { c.Proxies[0].Pool.Backends = append(c.Proxies[0].Pool.Backends, a) }},
		{"unsupported algorithm", func(c *Config) { c.Proxies[0].Pool.Algorithm = "random" }},
		{"ip affinity backup", func(c *Config) {
			c.Proxies[0].Pool.Algorithm = "ip_hash"
			b := a
			b.Port++
			b.Backup = true
			c.Proxies[0].Pool.Backends = append(c.Proxies[0].Pool.Backends, b)
		}},
		{"location injection", func(c *Config) { c.Proxies[0].Locations[0].Prefix = "/x {" }},
		{"redirect injection", func(c *Config) { c.Redirects[0].Destination = "https://target.test/$host" }},
		{"redirect self loop", func(c *Config) { c.Redirects[0].Destination = "http://redirect.test" }},
		{"unsupported redirect code", func(c *Config) { c.Redirects[0].Code = 305 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := sample(a, a)
			tc.mutate(&c)
			if _, e := Render(r, c, initial); e == nil {
				t.Fatal("accepted invalid configuration")
			}
		})
	}
}
func TestLiveTransactions(t *testing.T) {
	nginx, err := exec.LookPath("nginx")
	if err != nil {
		t.Skip("NGINX unavailable")
	}
	root := t.TempDir()
	if err = os.Chmod(root, 0700); err != nil {
		t.Fatal(err)
	}
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	r := Runtime{Root: root, Bind: netip.MustParseAddr("127.0.0.1"), Port: port}
	e := Engine{Runtime: r, Nginx: nginx, Timeout: 3 * time.Second}
	a, sa := fixture(t, "A")
	b, _ := fixture(t, "B")
	c := sample(a, b)
	data, err := Render(r, c, initial)
	if err != nil {
		t.Fatal(err)
	}
	if err = replace(e.path("active.conf"), data); err != nil {
		t.Fatal(err)
	}
	log, err := os.Create(e.path("nginx.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	cmd := exec.Command(nginx, "-c", e.path("active.conf"), "-g", "daemon off;")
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
		case <-time.After(5 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
		if t.Failed() {
			log.Sync()
			b, _ := os.ReadFile(log.Name())
			t.Log(string(b))
		}
	}()
	ctx := context.Background()
	if err = e.verify(ctx, initial); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(host, path string) (int, string, string) {
		t.Helper()
		req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d%s", port, path), nil)
		req.Host = host
		req.Header.Set("X-Forwarded-For", "203.0.113.7")
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(body), resp.Header.Get("Location")
	}
	expect := func(host, path string, code int, body string) {
		t.Helper()
		status, got, _ := get(host, path)
		if status != code || !strings.Contains(got, body) {
			t.Fatalf("%s%s: got %d %q want %d %q", host, path, status, got, code, body)
		}
	}
	expect("one.test", "/hello?q=x", 200, "A /hello?q=x 127.0.0.1")
	expect("alias.test", "/api/item?q=x", 200, "B /new/item?q=x 127.0.0.1")
	expect("dead.test", "/", 404, "")
	expect("unknown.test", "/", 404, "")
	if status, _, loc := get("redirect.test", "/x?q=1"); status != 308 || loc != "https://target.test/x?q=1" {
		t.Fatal(status, loc)
	}
	c.Proxies[0].Pool = Pool{Algorithm: "round_robin", Backends: []Backend{a, b}}
	rev, err := e.Save(ctx, initial, c)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[byte]int{}
	for i := 0; i < 12; i++ {
		code, body, _ := get("one.test", "/")
		if code != 200 || len(body) == 0 {
			t.Fatal(code, body)
		}
		seen[body[0]]++
	}
	if seen['A'] == 0 || seen['B'] == 0 {
		t.Fatal("no distribution", seen)
	}
	if _, err = e.Save(ctx, initial, c); err == nil {
		t.Fatal("stale save accepted")
	}
	bad := sample(a, b)
	bad.Proxies[0].Pool.Backends[0].Address = "nonexistent.invalid"
	if _, err = e.Save(ctx, rev, bad); err == nil {
		t.Fatal("NGINX validation should fail")
	}
	if err = e.verify(ctx, rev); err != nil {
		t.Fatal(err)
	}
	// Inject a failure at the reload command once; rollback uses real NGINX.
	wrapper := filepath.Join(root, "nginx-wrapper")
	flag := filepath.Join(root, "fail-reload")
	script := fmt.Sprintf("#!/bin/sh\nif [ \"$1\" = -s ] && [ -f '%s' ]; then rm '%s'; exit 42; fi\nexec '%s' \"$@\"\n", flag, flag, nginx)
	if err = os.WriteFile(wrapper, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(flag, nil, 0600); err != nil {
		t.Fatal(err)
	}
	fault := e
	fault.Nginx = wrapper
	if _, err = fault.Save(ctx, rev, sample(b, a)); err == nil || !strings.Contains(err.Error(), "previous revision restored") {
		t.Fatal(err)
	}
	if err = e.verify(ctx, rev); err != nil {
		t.Fatal(err)
	}
	// Simulate an interrupted transaction after activation, before commit.
	prior, err := readRegular(e.path("active.conf"))
	if err != nil {
		t.Fatal(err)
	}
	candidate, err := Render(r, sample(b, a), "22222222222222222222222222222222")
	if err != nil {
		t.Fatal(err)
	}
	if err = replace(e.path("rollback.conf"), prior); err != nil {
		t.Fatal(err)
	}
	if err = e.activate(ctx, candidate); err != nil {
		t.Fatal(err)
	}
	if _, err = e.Save(ctx, rev, c); err == nil {
		t.Fatal("pending transaction was ignored")
	}
	if err = e.Recover(); err != nil {
		t.Fatal(err)
	}
	if err = e.verify(ctx, rev); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(e.path("rollback.conf")); !os.IsNotExist(err) {
		t.Fatal("journal not cleared", err)
	}
	// Confirm a backup receives traffic after the primary listener stops.
	backup := b
	backup.Backup = true
	c.Proxies[0].Pool = Pool{Backends: []Backend{a, backup}}
	rev, err = e.Save(ctx, rev, c)
	if err != nil {
		t.Fatal(err)
	}
	expect("one.test", "/", 200, "A /")
	sa.Close()
	expect("one.test", "/", 200, "B /")
	// Disabling/deleting the route removes it in the same activation.
	c.Proxies[0].Disabled = true
	rev, err = e.Save(ctx, rev, c)
	if err != nil {
		t.Fatal(err)
	}
	expect("one.test", "/", 404, "")
	c.Proxies = nil
	if _, err = e.Save(ctx, rev, c); err != nil {
		t.Fatal(err)
	}
	expect("dead.test", "/", 404, "")
}
