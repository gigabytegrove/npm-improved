package routing

import (
	"crypto/tls"
	"crypto/x509"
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
	"strings"
	"testing"
	"time"
)

func transportRuntime(t *testing.T) Runtime {
	t.Helper()
	root, err := os.MkdirTemp("/tmp", "npmi-tls-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	return Runtime{Root: root, Bind: netip.MustParseAddr("127.0.0.1"), Port: 18080, HTTPSBind: netip.MustParseAddr("127.0.0.1"), HTTPSPort: 18443}
}
func transportCertificate(t *testing.T, r Runtime) ([]byte, []byte, string) {
	t.Helper()
	s := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer s.Close()
	c := s.TLS.Certificates[0]
	chain := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: c.Certificate[0]})
	k, err := x509.MarshalPKCS8PrivateKey(c.PrivateKey)
	if err != nil {
		t.Fatal(err)
	}
	key := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: k})
	dir := filepath.Join(r.Root, "certificates", "test")
	if err = os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "chain.pem"), chain, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(dir, "key.pem"), key, 0600); err != nil {
		t.Fatal(err)
	}
	return chain, key, s.Certificate().DNSNames[0]
}
func TestCertificateMaterial(t *testing.T) {
	r := transportRuntime(t)
	chain, key, name := transportCertificate(t, r)
	if err := ValidateCertificate(chain, key, []string{name}, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		chain, key []byte
		names      []string
		now        time.Time
	}{{chain, key, []string{"wrong.test"}, time.Now()}, {chain, []byte("broken"), nil, time.Now()}, {append(append([]byte(nil), chain...), []byte("junk")...), key, nil, time.Now()}, {chain, key, nil, time.Date(2200, 1, 1, 0, 0, 0, 0, time.UTC)}} {
		if ValidateCertificate(tc.chain, tc.key, tc.names, tc.now) == nil {
			t.Fatal("accepted invalid material")
		}
	}
	if _, _, err := certPaths(r, "../test", nil); err == nil {
		t.Fatal("accepted path escape")
	}
	if err := os.Chmod(filepath.Join(r.Root, "certificates/test/key.pem"), 0644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := certPaths(r, "test", nil); err == nil {
		t.Fatal("accepted public key file permissions")
	}
}
func TestStreamRendering(t *testing.T) {
	r := transportRuntime(t)
	transportCertificate(t, r)
	pool := Pool{Backends: []Backend{{Address: "127.0.0.1", Port: 9999}, {Address: "127.0.0.1", Port: 9998, Backup: true}}}
	s := Stream{Bind: r.Bind, Port: 19000, TCP: true, UDP: true, Pool: pool, ConnectSeconds: 2, SessionSeconds: 30}
	c := Config{Streams: []Stream{s, {Bind: r.Bind, Port: 19001, TCP: true, ProxyProtocol: true, Certificate: "test", Pool: pool}, {Bind: r.Bind, Port: 19002, TCP: true, SNI: []SNIRoute{{Names: []string{"one.test"}, Pool: pool}}}}}
	b, err := Render(r, c, "11111111111111111111111111111111")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"stream {", "listen 127.0.0.1:19000;", "listen 127.0.0.1:19000 udp;", "proxy_protocol on;", "listen 127.0.0.1:19001 ssl;", "ssl_preread on;", "default \"\";", "one.test npmi_stream_2_0;", "proxy_connect_timeout 2s;", "proxy_timeout 30s;"} {
		if !strings.Contains(string(b), want) {
			t.Fatalf("missing %s", want)
		}
	}
	for _, bad := range []Stream{{Bind: r.Bind, Port: r.Port, TCP: true, Pool: pool}, {Bind: r.Bind, Port: r.HTTPSPort, TCP: true, Pool: pool}, {Bind: r.Bind, Port: 19000, UDP: true, ProxyProtocol: true, Pool: pool}, {Bind: r.Bind, Port: 19000, TCP: true, Pool: pool, SNI: []SNIRoute{{Names: []string{"one.test"}, Pool: pool}}}, {Bind: r.Bind, Port: 19000, TCP: true, SNI: []SNIRoute{{Names: []string{"one.test", "ONE.TEST"}, Pool: pool}}}, {Bind: r.Bind, Port: 19000, TCP: true, Pool: Pool{Algorithm: "hash", Backends: pool.Backends}}} {
		if _, err := Render(r, Config{Streams: []Stream{bad}}, "11111111111111111111111111111111"); err == nil {
			t.Fatalf("accepted invalid stream %+v", bad)
		}
	}
}
func TestLiveFrontendTLS(t *testing.T) {
	nginx, err := exec.LookPath("nginx")
	if err != nil {
		t.Skip("NGINX unavailable")
	}
	r := transportRuntime(t)
	chain, _, name := transportCertificate(t, r)
	listener := func() net.Listener {
		l, e := net.Listen("tcp", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		return l
	}
	a, b := listener(), listener()
	r.Port = a.Addr().(*net.TCPAddr).Port
	r.HTTPSPort = b.Addr().(*net.TCPAddr).Port
	a.Close()
	b.Close()
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "frontend-tls-ok") }))
	defer upstream.Close()
	u := upstream.Listener.Addr().(*net.TCPAddr)
	cfg := Config{Proxies: []Proxy{{Names: []string{name}, Certificate: "test", ForceSSL: true, Pool: Pool{Backends: []Backend{{Address: "127.0.0.1", Port: u.Port}}}}}}
	// The standard test certificate contains a wildcard first; use a concrete covered DNS name for the actual client.
	if strings.HasPrefix(name, "*.") {
		name = "fixture." + name[2:]
	}
	data, err := Render(r, cfg, "11111111111111111111111111111111")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(r.Root, "active.conf")
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if out, e := exec.Command(nginx, "-t", "-c", path).CombinedOutput(); e != nil {
		t.Fatalf("nginx validation: %v %s", e, out)
	}
	cmd := exec.Command(nginx, "-c", path, "-g", "daemon off;")
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Signal(os.Interrupt); cmd.Wait() }()
	roots := x509.NewCertPool()
	roots.AppendCertsFromPEM(chain)
	tr := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: name, MinVersion: tls.VersionTLS12}, DisableKeepAlives: true}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req := func(scheme string, p int) (*http.Response, error) {
		q, _ := http.NewRequest("GET", fmt.Sprintf("%s://127.0.0.1:%d/path?q=1", scheme, p), nil)
		q.Host = name
		return client.Do(q)
	}
	var resp *http.Response
	for deadline := time.Now().Add(3 * time.Second); ; {
		resp, err = req("https", r.HTTPSPort)
		if err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(30 * time.Millisecond)
	}
	body, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil || resp.StatusCode != 200 || string(body) != "frontend-tls-ok" {
		t.Fatalf("HTTPS %d %s %v", resp.StatusCode, body, err)
	}
	resp, err = req("http", r.Port)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 308 || resp.Header.Get("Location") != fmt.Sprintf("https://%s:%d/path?q=1", name, r.HTTPSPort) {
		t.Fatalf("redirect %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	cfg.Proxies[0].Names = []string{"wrong.test"}
	if _, err = Render(r, cfg, "11111111111111111111111111111111"); err == nil {
		t.Fatal("accepted mismatched cert")
	}
}

func TestStreamSnapshotIsolation(t *testing.T) {
	n := 2
	pool := Pool{Backends: []Backend{{Address: "127.0.0.1", Port: 9999, MaxFails: &n}}}
	in := []Stream{{Pool: pool, SNI: []SNIRoute{{Names: []string{"one.test"}, Pool: pool}}, Fallback: &pool}}
	out := cloneStreams(in)
	out[0].Pool.Backends[0].Port = 100
	*out[0].Pool.Backends[0].MaxFails = 3
	out[0].SNI[0].Names[0] = "two.test"
	out[0].SNI[0].Pool.Backends[0].Port = 101
	out[0].Fallback.Backends[0].Port = 102
	if in[0].Pool.Backends[0].Port != 9999 || n != 2 || in[0].SNI[0].Names[0] != "one.test" || in[0].SNI[0].Pool.Backends[0].Port != 9999 || in[0].Fallback.Backends[0].Port != 9999 {
		t.Fatal("snapshot mutated")
	}
}
