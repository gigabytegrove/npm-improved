package routing

import (
	"crypto/tls"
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
)

func TestUpstreamPolicyValidation(t *testing.T) {
	b := []Backend{{Address: "127.0.0.1", Port: 443}}
	tests := []UpstreamSettings{
		{Scheme: "ftp"}, {Scheme: "https"}, {HTTPVersion: "2"}, {HostMode: "custom", HostOverride: "foo; return 200"},
		{Scheme: "http", TLS: &UpstreamTLS{}}, {Scheme: "https", TLS: &UpstreamTLS{Verify: true, ServerName: "example.com", CAFile: "/tmp/../bad"}},
		{RequestHeaders: []Header{{Name: "X-Forwarded-For", Value: "spoof"}}}, {RequestHeaders: []Header{{Name: "X-Test", Value: "$remote_addr"}}},
		{ResponseHeaders: []Header{{Name: "Content-Length", Value: "5"}}}, {RequestHeaders: []Header{{Name: "X-A", Value: "one"}, {Name: "x-a", Value: "two"}}},
		{RequestHeaders: []Header{{Name: "X-A", Value: "a\r\nb"}}},
	}
	for i, s := range tests {
		if _, _, err := upstreamDirectives(s, b, false); err == nil {
			t.Errorf("accepted invalid case %d", i)
		}
	}
	if _, _, err := upstreamDirectives(UpstreamSettings{HTTPVersion: "1.0"}, b, true); err == nil {
		t.Error("accepted incompatible WebSocket version")
	}
	if _, _, err := upstreamDirectives(UpstreamSettings{HostMode: "upstream"}, append(b, b...), false); err == nil {
		t.Error("accepted ambiguous pool Host")
	}
	s := UpstreamSettings{TLS: &UpstreamTLS{ServerName: "example.com"}, RequestHeaders: []Header{{Name: "X-A", Value: "before"}}}
	cloned := cloneUpstream(s)
	cloned.TLS.ServerName = "changed"
	cloned.RequestHeaders[0].Value = "changed"
	if s.TLS.ServerName != "example.com" || s.RequestHeaders[0].Value != "before" {
		t.Fatal("snapshot aliases caller")
	}
}
func TestLiveUpstreamPolicy(t *testing.T) {
	nginx, err := exec.LookPath("nginx")
	if err != nil {
		t.Skip("NGINX unavailable")
	}
	root, err := os.MkdirTemp("/tmp", "npmi-tls-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	var sni atomic.Value
	sni.Store("")
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Replace", "old")
		w.Header().Set("X-Remove", "old")
		fmt.Fprintf(w, "%s|%s|%s|%s|%s", r.Host, r.Proto, r.Header.Get("X-Test"), r.Header.Get("X-Remove-Request"), r.Header.Get("X-Forwarded-For"))
	})
	secure := httptest.NewUnstartedServer(handler)
	secure.TLS = &tls.Config{GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) { sni.Store(h.ServerName); return nil, nil }}
	secure.StartTLS()
	defer secure.Close()
	plain := httptest.NewServer(handler)
	defer plain.Close()
	backend := func(s *httptest.Server) Backend {
		h, p, _ := net.SplitHostPort(s.Listener.Addr().String())
		n, _ := strconv.Atoi(p)
		return Backend{Address: h, Port: n}
	}
	ca := filepath.Join(root, "ca.pem")
	if err = os.WriteFile(ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: secure.Certificate().Raw}), 0600); err != nil {
		t.Fatal(err)
	}
	identity := secure.Certificate().DNSNames[0]
	limit := int64(4)
	off := false
	timeout := 2
	options := UpstreamSettings{Scheme: "https", HostMode: "custom", HostOverride: "backend.test", HTTPVersion: "1.0", TLS: &UpstreamTLS{ServerName: identity, CAFile: ca, Verify: true, SNI: true}, BodyBytes: &limit, ConnectSeconds: &timeout, ReadSeconds: &timeout, SendSeconds: &timeout, RequestBuffering: &off, ResponseBuffering: &off, RequestHeaders: []Header{{Name: "X-Test", Value: "injected"}, {Name: "X-Remove-Request", Value: ""}}, ResponseHeaders: []Header{{Name: "X-Replace", Value: "new"}, {Name: "X-Remove", Value: ""}}}
	wrong := cloneUpstream(options)
	wrong.TLS.ServerName = "wrong.example.test"
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	c := Config{Proxies: []Proxy{{Names: []string{"ok.test"}, Pool: Pool{Backends: []Backend{backend(secure)}}, Upstream: options, Locations: []Location{{Prefix: "/plain", Backend: backend(plain), Scheme: "http"}}}, {Names: []string{"wrong.test"}, Pool: Pool{Backends: []Backend{backend(secure)}}, Upstream: wrong}}}
	data, err := Render(Runtime{Root: root, Bind: netip.MustParseAddr("127.0.0.1"), Port: port}, c, "11111111111111111111111111111111")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(root, "active.conf")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(nginx, "-t", "-c", path).CombinedOutput(); err != nil {
		t.Fatalf("config validation: %v %s\n%s", err, out, data)
	}
	log, err := os.Create(filepath.Join(root, "runtime.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	cmd := exec.Command(nginx, "-c", path, "-g", "daemon off;")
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
			b, _ := os.ReadFile(log.Name())
			t.Log(string(b))
		}
	}()
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 2 * time.Second}
	defer client.CloseIdleConnections()
	url := fmt.Sprintf("http://127.0.0.1:%d", port)
	for deadline := time.Now().Add(3 * time.Second); ; {
		r, e := client.Get(url)
		if e == nil {
			r.Body.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(e)
		}
		time.Sleep(30 * time.Millisecond)
	}
	check := func(host, path, body string, code int, expected string) {
		t.Helper()
		method := "GET"
		if body != "" {
			method = "POST"
		}
		req, _ := http.NewRequest(method, url+path, strings.NewReader(body))
		req.Host = host
		req.Header.Set("X-Forwarded-For", "203.0.113.5")
		req.Header.Set("X-Remove-Request", "secret")
		res, e := client.Do(req)
		if e != nil {
			t.Fatal(e)
		}
		defer res.Body.Close()
		b, e := io.ReadAll(res.Body)
		if e != nil || res.StatusCode != code || expected != "" && string(b) != expected {
			t.Fatalf("%s %s: %d %s %v", host, path, res.StatusCode, b, e)
		}
		if code == 200 && (res.Header.Get("X-Replace") != "new" || res.Header.Get("X-Remove") != "") {
			t.Fatal("response header policy failed")
		}
	}
	want := "backend.test|HTTP/1.0|injected||127.0.0.1"
	check("ok.test", "/", "", 200, want)
	if sni.Load() != identity {
		t.Fatalf("wrong SNI %v", sni.Load())
	}
	check("ok.test", "/plain", "", 200, want)
	check("ok.test", "/", "12345", 413, "")
	check("wrong.test", "/", "", 502, "")
}
