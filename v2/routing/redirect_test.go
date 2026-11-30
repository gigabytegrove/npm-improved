package routing

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestRedirectCycles(t *testing.T) {
	r := Runtime{Root: "/tmp/npmi", Bind: netip.MustParseAddr("127.0.0.1"), Port: 80}
	cfg := Config{Redirects: []Redirect{{Names: []string{"a.test"}, Destination: "http://b.test", Code: 301}, {Names: []string{"b.test"}, Destination: "http://c.test", Code: 302}, {Names: []string{"c.test"}, Destination: "http://a.test", Code: 303}}}
	if _, err := Render(r, cfg, initial); err == nil || !strings.Contains(err.Error(), "cycle") {
		t.Fatal("indirect cycle accepted", err)
	}
	cfg.Redirects[2].Disabled = true
	if _, err := Render(r, cfg, initial); err != nil {
		t.Fatal(err)
	}
	cfg.Redirects = []Redirect{{Names: []string{"a.test"}, Destination: "http://b.example.test", Code: 301}, {Names: []string{"*.example.test"}, Destination: "http://a.test", Code: 302}}
	if _, err := Render(r, cfg, initial); err == nil {
		t.Fatal("wildcard cycle accepted")
	}
	cfg.DeadHosts = []Dead{{Names: []string{"b.example.test"}}}
	if _, err := Render(r, cfg, initial); err != nil {
		t.Fatal("exact host should take priority", err)
	}
}
func TestLiveRedirectCodes(t *testing.T) {
	nginx, err := exec.LookPath("nginx")
	if err != nil {
		t.Skip("NGINX unavailable")
	}
	root, err := os.MkdirTemp("/tmp", "npmi-redirect-")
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
	cfg := Config{}
	codes := []int{301, 302, 303, 307, 308}
	for _, c := range codes {
		cfg.Redirects = append(cfg.Redirects, Redirect{Names: []string{fmt.Sprintf("r%d.test", c)}, Destination: "https://target.test/base/?fixed=1#section", Code: c, PreservePath: true})
	}
	cfg.Redirects = append(cfg.Redirects, Redirect{Names: []string{"fixed.test"}, Destination: "http://target.test/a?x=2#part", Code: 302}, Redirect{Names: []string{"origin.test"}, Destination: "https://target.test", Code: 308, PreservePath: true}, Redirect{Names: []string{"empty.test"}, Destination: "https://target.test/base?", Code: 307, PreservePath: true})
	r := Runtime{Root: root, Bind: netip.MustParseAddr("127.0.0.1"), Port: port}
	e := Engine{Runtime: r, Nginx: nginx, Timeout: 4 * time.Second}
	b, err := Render(r, cfg, initial)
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
	if err = e.verify(context.Background(), initial); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Timeout: 2 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(host, path string, code int, location string) {
		t.Helper()
		q, _ := http.NewRequest("POST", "http://127.0.0.1:"+strconv.Itoa(port)+path, strings.NewReader("payload"))
		q.Host = host
		res, err := client.Do(q)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != code || res.Header.Get("Location") != location {
			t.Fatalf("%s%s: %d %q wanted %d %q", host, path, res.StatusCode, res.Header.Get("Location"), code, location)
		}
	}
	for _, c := range codes {
		get(fmt.Sprintf("r%d.test", c), "/escaped%2Fpart?q=a%20b&z=2", c, "https://target.test/base/escaped%2Fpart?fixed=1&q=a%20b&z=2#section")
		get(fmt.Sprintf("r%d.test", c), "/root", c, "https://target.test/base/root?fixed=1#section")
	}
	get("fixed.test", "/discard?q=1", 302, "http://target.test/a?x=2#part")
	get("origin.test", "/a%2Fb?x=1", 308, "https://target.test/a%2Fb?x=1")
	get("empty.test", "/path?x=1", 307, "https://target.test/base/path?x=1")
}

func TestNewSnapshotIsolation(t *testing.T) {
	c := Config{Pages: PageLibrary{Pages: map[string]Page{"x": {Title: "old"}}, Errors: map[int]string{403: "x"}}, AccessLists: map[string]AccessList{"a": {Allow: []string{"127.0.0.1"}}}, Proxies: []Proxy{{AccessLists: []string{"a"}, ErrorPages: map[int]string{403: "x"}, ForwardedSource: ForwardedSource{Trusted: []string{"127.0.0.1"}}}}, Redirects: []Redirect{{ErrorPages: map[int]string{403: "x"}}}, DeadHosts: []Dead{{ErrorPages: map[int]string{404: "x"}}}}
	n := cloneConfig(c)
	n.Pages.Pages["x"] = Page{Title: "new"}
	n.Pages.Errors[403] = "new"
	n.AccessLists["a"].Allow[0] = "new"
	n.Proxies[0].AccessLists[0] = "new"
	n.Proxies[0].ErrorPages[403] = "new"
	n.Proxies[0].ForwardedSource.Trusted[0] = "new"
	n.Redirects[0].ErrorPages[403] = "new"
	n.DeadHosts[0].ErrorPages[404] = "new"
	if c.Pages.Pages["x"].Title != "old" || c.Pages.Errors[403] != "x" || c.AccessLists["a"].Allow[0] != "127.0.0.1" || c.Proxies[0].AccessLists[0] != "a" || c.Proxies[0].ErrorPages[403] != "x" || c.Proxies[0].ForwardedSource.Trusted[0] != "127.0.0.1" || c.Redirects[0].ErrorPages[403] != "x" || c.DeadHosts[0].ErrorPages[404] != "x" {
		t.Fatal("snapshot aliases new fields")
	}
}
