package health

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func testCA(t *testing.T) (tls.Certificate, []byte) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "NPMi probe fixture CA"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), BasicConstraintsValid: true, IsCA: true, KeyUsage: x509.KeyUsageCertSign}
	der, err := x509.CreateCertificate(rand.Reader, ca, ca, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	root, err := x509.ParseCertificate(der)
	if err != nil {
		t.Fatal(err)
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	leaf := &x509.Certificate{SerialNumber: big.NewInt(2), Subject: pkix.Name{CommonName: "upstream.test"}, DNSNames: []string{"upstream.test"}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, root, &leafKey.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{leafDER}, PrivateKey: leafKey}, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

func TestExplicitProbeTLS(t *testing.T) {
	cert, ca := testCA(t)
	_, otherCA := testCA(t)
	path := filepath.Join(t.TempDir(), "ca.pem")
	other := filepath.Join(t.TempDir(), "other.pem")
	if err := os.WriteFile(path, ca, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, otherCA, 0600); err != nil {
		t.Fatal(err)
	}
	var seen atomic.Value
	seen.Store("")
	var requests atomic.Int32
	s := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		if r.Host != "virtual.test" || r.URL.RequestURI() != "/ready?full=1" {
			w.WriteHeader(421)
			return
		}
		w.WriteHeader(204)
	}))
	s.Config.ErrorLog = nil
	s.TLS = &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12, GetConfigForClient: func(h *tls.ClientHelloInfo) (*tls.Config, error) { seen.Store(h.ServerName); return nil, nil }}
	s.StartTLS()
	defer s.Close()
	_, portString, err := net.SplitHostPort(s.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(portString)
	if err != nil {
		t.Fatal(err)
	}
	base := Target{ID: "https", Protocol: "https", Address: "localhost", Port: port, Path: "/ready?full=1", Host: "virtual.test", Interval: time.Second, Timeout: time.Second, Failures: 1, Recoveries: 1, Effective: Eligible, TLS: TLSOptions{Mode: "verify", ServerName: "upstream.test", CAFile: path, SNI: true}}
	for _, tc := range []struct {
		name   string
		adjust func(*Target)
		pass   bool
		sni    string
	}{
		{"verified SNI", func(*Target) {}, true, "upstream.test"},
		{"verified without SNI", func(v *Target) { v.TLS.SNI = false }, true, ""},
		{"wrong identity", func(v *Target) { v.TLS.ServerName = "wrong.test" }, false, "wrong.test"},
		{"wrong identity without SNI", func(v *Target) { v.TLS.ServerName = "wrong.test"; v.TLS.SNI = false }, false, ""},
		{"untrusted CA", func(v *Target) { v.TLS.CAFile = other }, false, "upstream.test"},
		{"untrusted without SNI", func(v *Target) { v.TLS.CAFile = other; v.TLS.SNI = false }, false, ""},
		{"explicit verification off", func(v *Target) { v.TLS.Mode = "insecure"; v.TLS.CAFile = "" }, true, "upstream.test"},
		{"explicit verification off without SNI", func(v *Target) { v.TLS.Mode = "insecure"; v.TLS.CAFile = ""; v.TLS.SNI = false }, true, ""},
		{"default trust rejects private CA", func(v *Target) { v.TLS = TLSOptions{} }, false, "localhost"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			target := base
			tc.adjust(&target)
			before := requests.Load()
			if err := probe(context.Background(), target); (err == nil) != tc.pass {
				t.Fatalf("probe outcome: %v", err)
			}
			if seen.Load().(string) != tc.sni {
				t.Fatalf("SNI=%q, wanted %q", seen.Load(), tc.sni)
			}
			expected := before
			if tc.pass {
				expected++
			}
			if requests.Load() != expected {
				t.Fatal("unexpected HTTP request after TLS outcome")
			}
		})
	}
	m, err := New(1, 1, func(context.Context, string, []Change) (Outcome, error) { return Applied, nil })
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Replace("one", []Target{base}); err != nil {
		t.Fatal(err)
	}
	if err = m.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if m.Snapshot(time.Now())[base.ID].Observation != Healthy {
		t.Fatal("trusted probe not healthy")
	}
	if err = os.WriteFile(path, []byte("not a certificate"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = m.Replace("two", []Target{base}); err == nil {
		t.Fatal("invalid CA accepted")
	}
	if m.Snapshot(time.Now())[base.ID].Observation != Healthy {
		t.Fatal("failed replacement corrupted prior snapshot")
	}
	if err = os.WriteFile(path, otherCA, 0600); err != nil {
		t.Fatal(err)
	}
	if err = m.Replace("three", []Target{base}); err != nil {
		t.Fatal(err)
	}
	if m.Snapshot(time.Now())[base.ID].Observation != Unknown {
		t.Fatal("old health retained across trust replacement")
	}
	if err = m.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
	if m.Snapshot(time.Now())[base.ID].Observation != Unhealthy {
		t.Fatal("changed trust not enforced")
	}
}

func TestProbePolicyValidation(t *testing.T) {
	for _, v := range []Target{
		{Protocol: "http", TLS: TLSOptions{Mode: "insecure", ServerName: "good.test"}},
		{Protocol: "tcp", Host: "good.test"},
		{Protocol: "https", Host: "good.test\r\nInjected: 1"},
		{Protocol: "https", TLS: TLSOptions{Mode: "verify", ServerName: "bad/name", CAFile: "/ca.pem"}},
		{Protocol: "https", TLS: TLSOptions{Mode: "verify", ServerName: "good.test", CAFile: "relative"}},
		{Protocol: "https", TLS: TLSOptions{Mode: "insecure", ServerName: "good.test", CAFile: "/ca.pem"}},
		{Protocol: "https", TLS: TLSOptions{Mode: "verify", ServerName: "127.0.0.1", CAFile: "/ca.pem", SNI: true}},
		{Protocol: "https", TLS: TLSOptions{Mode: "typo", ServerName: "good.test"}},
	} {
		if err := validateHTTPPolicy(v); err == nil {
			t.Fatalf("accepted invalid policy: %+v", v)
		}
	}
}

func TestSchedulerLifecycle(t *testing.T) {
	var healthy atomic.Bool
	var attempts atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts.Add(1)
		if !healthy.Load() {
			w.WriteHeader(503)
		}
	}))
	defer s.Close()
	h, p, err := net.SplitHostPort(s.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	port, err := strconv.Atoi(p)
	if err != nil {
		t.Fatal(err)
	}
	changes := make(chan Change, 8)
	m, err := New(1, 1, func(_ context.Context, rev string, c []Change) (Outcome, error) {
		if rev != "scheduled" || len(c) != 1 {
			return Uncertain, errors.New("unexpected transition")
		}
		changes <- c[0]
		return Applied, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = m.Replace("scheduled", []Target{{ID: "backend", Protocol: "http", Address: h, Port: port, Path: "/", Interval: 30 * time.Millisecond, Timeout: 25 * time.Millisecond, Failures: 2, Recoveries: 2, ManageEligibility: true, Effective: Eligible}}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- m.Run(ctx, 10*time.Millisecond, func(err error) { t.Log(err) }) }()
	await := func(want Eligibility) {
		t.Helper()
		select {
		case c := <-changes:
			if c.ID != "backend" || c.Eligibility != want {
				t.Fatal(c)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("scheduler did not transition")
		}
	}
	await(Excluded)
	if attempts.Load() < 2 {
		t.Fatal("failure threshold bypassed")
	}
	healthy.Store(true)
	await(Eligible)
	cancel()
	select {
	case err = <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("scheduler failed to stop")
	}
	count := attempts.Load()
	time.Sleep(70 * time.Millisecond)
	if attempts.Load() != count {
		t.Fatal("probes continued after shutdown")
	}
}
