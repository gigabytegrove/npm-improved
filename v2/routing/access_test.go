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
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestAccessPolicyValidation(t *testing.T) {
	for _, p := range []string{"bad", "::ffff:192.0.2.1", "127.0.0.1;return 200", "fe80::1%eth0"} {
		if _, e := normalizedPrefixes([]string{p}); e == nil {
			t.Fatal("accepted", p)
		}
	}
	if _, err := sourceDirectives(ForwardedSource{Trusted: []string{"0.0.0.0/0"}}); err == nil {
		t.Fatal("unbounded forwarding trust accepted")
	}
	a, err := newAccessCompiler(map[string]AccessList{"a": {Allow: []string{"192.0.2.10/24", "192.0.2.0/24"}}, "basic": {BasicCredentialRef: "credential"}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(a.globals.String(), "192.0.2.0/24") != 1 {
		t.Fatal("duplicate prefix")
	}
	for _, refs := range [][]string{{"missing"}, {"a", "basic"}} {
		if _, err = a.host(refs, 0); err == nil {
			t.Fatal("incomplete protection accepted")
		}
	}
}

func TestLiveAccessLists(t *testing.T) {
	nginx, err := exec.LookPath("nginx")
	if err != nil {
		t.Skip("NGINX unavailable")
	}
	root, err := os.MkdirTemp("/tmp", "npmi-access-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s %s", r.URL.Path, r.Header.Get("X-Forwarded-For"))
	}))
	defer up.Close()
	h, ptext, _ := net.SplitHostPort(up.Listener.Addr().String())
	p, _ := strconv.Atoi(ptext)
	for _, family := range []string{"127.0.0.1", "::1"} {
		t.Run(family, func(t *testing.T) {
			l, err := net.Listen("tcp", net.JoinHostPort(family, "0"))
			if err != nil {
				t.Fatal(err)
			}
			port := l.Addr().(*net.TCPAddr).Port
			l.Close()
			dir, err := os.MkdirTemp(root, "family-")
			if err != nil {
				t.Fatal(err)
			}
			cfg := Config{AccessLists: map[string]AccessList{"inside": {Allow: []string{"127.0.0.2", "2001:db8:1::/48"}}, "outside": {Allow: []string{"192.0.2.0/24", "2001:db8:2::/48"}, Deny: []string{"192.0.2.66", "127.0.0.2/32", "2001:db8:1::66"}}, "override": {DefaultAllow: true, Deny: []string{"127.0.0.3"}}}, Pages: PageLibrary{Pages: map[string]Page{"denied": {Title: "Policy blocked"}}, Errors: map[int]string{403: "denied"}}, Proxies: []Proxy{
				{Names: []string{"both.test"}, Pool: Pool{Backends: []Backend{{Address: h, Port: p}}}, Locations: []Location{{Prefix: "/custom", Backend: Backend{Address: h, Port: p}}}, AccessLists: []string{"inside", "outside", "inside"}, ForwardedSource: ForwardedSource{Trusted: []string{"127.0.0.1", "::1"}}},
				{Names: []string{"default.test"}, Pool: Pool{Backends: []Backend{{Address: h, Port: p}}}, AccessLists: []string{"override"}},
			}}
			r := Runtime{Root: dir, Bind: netip.MustParseAddr(family), Port: port}
			e := Engine{Runtime: r, Nginx: nginx, Timeout: 4 * time.Second}
			rev := "11111111111111111111111111111111"
			b, err := Render(r, cfg, rev)
			if err != nil {
				t.Fatal(err)
			}
			if err = os.WriteFile(e.path("active.conf"), b, 0600); err != nil {
				t.Fatal(err)
			}
			if err = e.command(context.Background(), "-t", "-c", e.path("active.conf")); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(nginx, "-c", e.path("active.conf"), "-g", "daemon off;")
			log, err := os.Create(e.path("test.log"))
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
				case <-time.After(4 * time.Second):
					_ = cmd.Process.Kill()
					<-done
				}
				if t.Failed() {
					b, _ := os.ReadFile(log.Name())
					t.Log(string(b))
				}
			}()
			if err = e.verify(context.Background(), rev); err != nil {
				t.Fatal(err)
			}
			get := func(src, host, path, xff string, code int, body string) {
				t.Helper()
				tr := &http.Transport{DisableKeepAlives: true, DialContext: (&net.Dialer{LocalAddr: &net.TCPAddr{IP: net.ParseIP(src)}}).DialContext}
				defer tr.CloseIdleConnections()
				client := http.Client{Transport: tr, Timeout: 2 * time.Second}
				req, _ := http.NewRequest("GET", "http://"+net.JoinHostPort(family, strconv.Itoa(port))+path, nil)
				req.Host = host
				if xff != "" {
					req.Header.Set("X-Forwarded-For", xff)
				}
				res, err := client.Do(req)
				if err != nil {
					t.Fatal(err)
				}
				defer res.Body.Close()
				b, err := io.ReadAll(res.Body)
				if err != nil || res.StatusCode != code || !strings.Contains(string(b), body) {
					t.Fatalf("src=%s xff=%s host=%s path=%s code=%d body=%q err=%v", src, xff, host, path, res.StatusCode, string(b)[:min(len(b), 160)], err)
				}
			}
			get(family, "both.test", "/", "192.0.2.10", 200, "/ 192.0.2.10")
			get(family, "both.test", "/custom", "2001:db8:1::5", 200, "/custom 2001:db8:1::5")
			get(family, "both.test", "/", "2001:db8:2::5", 200, "/ 2001:db8:2::5")
			get(family, "both.test", "/", "192.0.2.66", 403, "Policy blocked")
			get(family, "both.test", "/custom", "2001:db8:1::66", 403, "Policy blocked")
			get(family, "both.test", "/", "198.51.100.4", 403, "Policy blocked")
			get(family, "both.test", "/", "127.0.0.2", 403, "Policy blocked")
			get(family, "both.test", "/", "192.0.2.10, 198.51.100.4", 403, "Policy blocked")
			get(family, "default.test", "/", "192.0.2.66", 200, "/ "+family)
			if family == "127.0.0.1" {
				get("127.0.0.3", "both.test", "/custom", "192.0.2.10", 403, "Policy blocked")
				get("127.0.0.3", "default.test", "/", "127.0.0.1", 403, "Policy blocked")
			}
			// Assignment ordering and duplicates must not alter generated behavior.
			cfg.Proxies[0].AccessLists = []string{"outside", "inside"}
			b2, err := Render(r, cfg, rev)
			if err != nil || string(b2) != string(b) {
				t.Fatal("unordered assignments changed effective configuration", err)
			}
		})
	}
}
