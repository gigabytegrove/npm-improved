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

func TestPageValidation(t *testing.T) {
	for _, p := range []Page{{Title: "\x00"}, {Message: strings.Repeat("x", 4097)}, {Foreground: "#ffffff"}, {Accent: "#000000;display:none"}, {Logo: "data:image/svg+xml;base64,AAAA"}, {HTML: "<p>x</p>", Title: "mixed"}, {HTML: strings.Repeat("x", maxPageBytes+1)}} {
		if _, err := pageBody(p, 404, false); err == nil {
			t.Errorf("accepted invalid page %#v", p)
		}
	}
	body, err := pageBody(Page{Title: `<script>alert(1)</script>`, Message: `a & b $host`}, 404, false)
	if err != nil || strings.Contains(body, "<script>") || !strings.Contains(body, "&lt;script&gt;") {
		t.Fatal("structured branding not escaped", err)
	}
	if _, err = newPageCompiler(PageLibrary{Errors: map[int]string{503: "missing"}}); err == nil {
		t.Fatal("missing referenced page accepted")
	}
	if _, err = newPageCompiler(PageLibrary{Default: DefaultSite{Code: 201}}); err == nil {
		t.Fatal("unsupported default status accepted")
	}
	if _, err = newPageCompiler(PageLibrary{Pages: map[string]Page{"x": {}}, Errors: map[int]string{401: "x"}}); err == nil {
		t.Fatal("unsupported error status accepted")
	}
}

func TestLivePublicPages(t *testing.T) {
	nginx, err := exec.LookPath("nginx")
	if err != nil {
		t.Skip("NGINX unavailable")
	}
	root, err := os.MkdirTemp("/tmp", "npmi-pages-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	listen := func() int {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		p := l.Addr().(*net.TCPAddr).Port
		l.Close()
		return p
	}
	p := listen()
	closedPort := listen()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			time.Sleep(1400 * time.Millisecond)
			fmt.Fprint(w, "slow")
			return
		}
		if r.URL.Path == "/error" {
			w.WriteHeader(503)
			fmt.Fprint(w, "APPLICATION-OWN-503")
			return
		}
		fmt.Fprint(w, "healthy")
	}))
	defer upstream.Close()
	h, portText, _ := net.SplitHostPort(upstream.Listener.Addr().String())
	upPort, _ := strconv.Atoi(portText)
	one := 1
	// Include literals crossing chunk boundaries, quotes, backslash, newline,
	// Unicode, NGINX variables and directive-looking text. They must be served
	// verbatim, not interpreted. The response CSP forbids active content.
	custom := `<!doctype html><html><body><script>document.body.innerHTML='bad'</script><p>$http_host ${request_uri} " ' ; } \` + "\n" + strings.Repeat("Ω界", 1200) + `</p></body></html>`
	cfg := Config{Pages: PageLibrary{Pages: map[string]Page{"global404": {Title: "Global missing"}, "host404": {HTML: custom}, "global502": {Title: "Our bad gateway"}, "global503": {Title: "Our unavailable"}, "global504": {Title: "Our timeout"}}, Errors: map[int]string{404: "global404", 502: "global502", 503: "global503", 504: "global504"}}, Proxies: []Proxy{
		{Names: []string{"ok.test"}, Pool: Pool{Backends: []Backend{{Address: h, Port: upPort}}}, Upstream: UpstreamSettings{ReadSeconds: &one}},
		{Names: []string{"bad.test"}, Pool: Pool{Backends: []Backend{{Address: "127.0.0.1", Port: closedPort}}}},
		{Names: []string{"down.test"}, Pool: Pool{Backends: []Backend{{Address: h, Port: upPort, healthExcluded: true}, {Address: "127.0.0.1", Port: closedPort, healthExcluded: true}}}},
	}, DeadHosts: []Dead{{Names: []string{"missing.test"}}, {Names: []string{"custom.test"}, ErrorPages: map[int]string{404: "host404"}}}}
	r := Runtime{Root: root, Bind: netip.MustParseAddr("127.0.0.1"), Port: p}
	rev := "11111111111111111111111111111111"
	data, err := Render(r, cfg, rev)
	if err != nil {
		t.Fatal(err)
	}
	engine := Engine{Runtime: r, Nginx: nginx, Timeout: 4 * time.Second}
	if err = os.WriteFile(engine.path("active.conf"), data, 0600); err != nil {
		t.Fatal(err)
	}
	if err = engine.command(context.Background(), "-t", "-c", engine.path("active.conf")); err != nil {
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
		case <-time.After(4 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
		if t.Failed() {
			b, _ := os.ReadFile(log.Name())
			t.Log(string(b))
		}
	}()
	ctx := context.Background()
	if err = engine.verify(ctx, rev); err != nil {
		t.Fatal(err)
	}
	client := http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 4 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	get := func(host, path string, code int, contains string, branded bool) string {
		t.Helper()
		req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d%s", p, path), nil)
		req.Host = host
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, err := io.ReadAll(res.Body)
		if err != nil || res.StatusCode != code || !strings.Contains(string(b), contains) {
			t.Fatalf("%s%s: code=%d body=%q err=%v", host, path, res.StatusCode, string(b)[:min(len(b), 180)], err)
		}
		if branded {
			if !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") || !strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox; default-src 'none'") || res.Header.Get("X-Content-Type-Options") != "nosniff" {
				t.Fatal("missing branded-page security headers", res.Header)
			}
		} else if res.Header.Get("Content-Security-Policy") != "" {
			t.Fatal("branded headers applied to upstream")
		}
		return string(b)
	}
	get("unknown.test", "/", 404, "You're in the<br>right place.", true)
	get("missing.test", "/", 404, "Global missing", true)
	if got := get("custom.test", "/", 404, "$http_host", true); got != custom {
		t.Fatalf("uploaded body changed, got %d want %d", len(got), len(custom))
	}
	get("bad.test", "/", 502, "Our bad gateway", true)
	get("down.test", "/", 503, "Our unavailable", true)
	get("ok.test", "/slow", 504, "Our timeout", true)
	get("ok.test", "/error", 503, "APPLICATION-OWN-503", false)
	get("ok.test", "/", 200, "healthy", false)
	// Missing asset references must fail validation, not disable known-good pages.
	bad := cfg
	bad.Pages = PageLibrary{Errors: map[int]string{404: "missing"}}
	if _, err = engine.Save(ctx, rev, bad); err == nil {
		t.Fatal("invalid page reference activated")
	}
	get("missing.test", "/", 404, "Global missing", true)
	cfg.Pages.Default = DefaultSite{Code: 200, Page: "global404"}
	newRev, err := engine.Save(ctx, rev, cfg)
	if err != nil || newRev == rev {
		t.Fatal("default page save failed", err)
	}
	get("unknown.test", "/", 200, "Global missing", true)
	get("missing.test", "/", 404, "Global missing", true)
}
