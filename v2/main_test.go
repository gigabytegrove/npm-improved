package main

import (
	"bytes"
	"crypto/x509"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestTrustedSources(t *testing.T) {
	for _, v := range []struct {
		remote   string
		networks []netip.Prefix
		want     bool
	}{
		{"127.0.0.1:5000", nil, true}, {"[::1]:5000", nil, true}, {"[::ffff:127.0.0.1]:5000", nil, true}, {"192.168.1.1:5000", nil, false}, {"invalid", nil, false},
		{"192.168.1.4:5000", []netip.Prefix{netip.MustParsePrefix("192.168.1.0/24")}, true}, {"127.0.0.1:5000", []netip.Prefix{netip.MustParsePrefix("192.168.1.0/24")}, false}, {"[2001:db8::3]:5000", []netip.Prefix{netip.MustParsePrefix("2001:db8::/64")}, true},
	} {
		if got := allowed(v.remote, v.networks); got != v.want {
			t.Errorf("%s got %v want %v", v.remote, got, v.want)
		}
	}
}
func TestBootstrapPersistence(t *testing.T) {
	c := config{Data: t.TempDir(), Addr: "127.0.0.1:81"}
	a, e := bootstrap(c)
	if e != nil {
		t.Fatal(e)
	}
	b, e := bootstrap(c)
	if e != nil || !bytes.Equal(a.Certificate[0], b.Certificate[0]) {
		t.Fatalf("certificate changed: %v", e)
	}
	cert, e := x509.ParseCertificate(a.Certificate[0])
	if e != nil || cert.VerifyHostname("127.0.0.1") != nil {
		t.Fatal("certificate identity failed")
	}
	path := filepath.Join(c.Data, "admin-bootstrap.pem")
	st, e := os.Stat(path)
	if e != nil || st.Mode().Perm() != 0600 {
		t.Fatal("wrong permissions")
	}
	if e = os.WriteFile(path, []byte("invalid"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = bootstrap(c); e == nil {
		t.Fatal("invalid certificate silently replaced")
	}
	data, _ := os.ReadFile(path)
	if string(data) != "invalid" {
		t.Fatal("existing material modified")
	}
}
func TestHealthTruthAndHeaderSpoof(t *testing.T) {
	path := filepath.Join(t.TempDir(), "status.json")
	h := handler(config{}, path)
	req := httptest.NewRequest("GET", "/healthz", nil)
	req.RemoteAddr = "198.51.100.4:4000"
	req.Header.Set("X-Forwarded-For", "127.0.0.1")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 403 {
		t.Fatal(w.Code)
	}
	req.RemoteAddr = "127.0.0.1:4000"
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 503 || !bytes.Contains(w.Body.Bytes(), []byte("unknown")) {
		t.Fatal(w.Code, w.Body.String())
	}
	id, e := processID(os.Getpid())
	if e != nil {
		t.Fatal(e)
	}
	p := statusPublisher{path: path, producer: id}
	if e := p.publish(map[string]status{"nginx": {State: "running", Starts: 1, Identity: id}}, time.Now()); e != nil {
		t.Fatal(e)
	}
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK || !bytes.Contains(w.Body.Bytes(), []byte("unverified")) {
		t.Fatal(w.Code, w.Body.String())
	}
	req.Method = "POST"
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 405 {
		t.Fatal(w.Code)
	}
}
func TestBackoff(t *testing.T) {
	s := service{}
	now := time.Now()
	for i, want := range []int{1, 2, 4, 8, 16, 32, 32, 32} {
		s.failed(now)
		if s.next.Sub(now) != time.Duration(want)*time.Second {
			t.Fatalf("step %d: %v", i, s.next.Sub(now))
		}
	}
	s.started = now.Add(-31 * time.Second)
	s.failed(now)
	if s.next.Sub(now) != time.Second {
		t.Fatal("stable run did not reset backoff")
	}
}
func TestConfiguration(t *testing.T) {
	t.Setenv("NPMI_DATA_ROOT", t.TempDir())
	t.Setenv("NPMI_NGINX_CONFIG", "/tmp/nginx.conf")
	t.Setenv("NPMI_NGINX_BIN", "/usr/sbin/nginx")
	t.Setenv("NPMI_ADMIN_ADDR", ":81")
	t.Setenv("NPMI_ADMIN_TRANSPORT", "https")
	t.Setenv("NPMI_TRUSTED_NETWORKS", "192.0.2.4,2001:db8::/64")
	c, e := load()
	if e != nil || len(c.Trusted) != 2 {
		t.Fatal(c, e)
	}
	for _, v := range []string{"nonsense", "192.0.2.0/99", "::ffff:192.0.2.4/128"} {
		t.Setenv("NPMI_TRUSTED_NETWORKS", v)
		if _, e := load(); e == nil {
			t.Fatal("accepted", v)
		}
	}
}
