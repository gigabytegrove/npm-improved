package routing

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func adminFixture(t *testing.T, root, ref, name string, now time.Time, life time.Duration) (tls.Certificate, AdminTLSInfo) {
	t.Helper()
	key, e := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	tpl := x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: name}, DNSNames: []string{name}, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(life), KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	der, e := x509.CreateCertificate(rand.Reader, &tpl, &tpl, &key.PublicKey, key)
	if e != nil {
		t.Fatal(e)
	}
	pk, e := x509.MarshalECPrivateKey(key)
	if e != nil {
		t.Fatal(e)
	}
	chain := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	priv := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: pk})
	pair, e := tls.X509KeyPair(chain, priv)
	if e != nil {
		t.Fatal(e)
	}
	if ref != "" {
		d := filepath.Join(root, "certificates", ref)
		if e = os.MkdirAll(d, 0700); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(d, "chain.pem"), chain, 0600); e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(filepath.Join(d, "key.pem"), priv, 0600); e != nil {
			t.Fatal(e)
		}
	}
	info, _ := certificateInfo(pair, "managed", CertificateRef(ref), now)
	return pair, info
}
func TestAdminTLSLiveSelection(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	boot, bi := adminFixture(t, root, "", "localhost", now, 365*24*time.Hour)
	a, ai := adminFixture(t, root, "cert-a", "admin.test", now, 90*24*time.Hour)
	b, by := adminFixture(t, root, "cert-b", "admin.test", now, 90*24*time.Hour)
	_, _ = adminFixture(t, root, "expired", "admin.test", now, -time.Minute)
	count := 0
	bootstrap := func() (tls.Certificate, error) { count++; return boot, nil }
	m, e := OpenAdminTLS(root, root, bootstrap, now)
	if e != nil || count != 1 || m.Info(now).Fingerprint != bi.Fingerprint {
		t.Fatal(e, count)
	}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, "admin") }))
	srv.TLS = &tls.Config{MinVersion: tls.VersionTLS12, GetCertificate: m.GetCertificate}
	srv.StartTLS()
	defer srv.Close()
	get := func(pair tls.Certificate, name string) {
		t.Helper()
		leaf, e := x509.ParseCertificate(pair.Certificate[0])
		if e != nil {
			t.Fatal(e)
		}
		roots := x509.NewCertPool()
		roots.AddCert(leaf)
		tr := &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: name, MinVersion: tls.VersionTLS12}}
		defer tr.CloseIdleConnections()
		client := http.Client{Transport: tr, Timeout: 2 * time.Second}
		resp, e := client.Get(srv.URL)
		if e != nil {
			t.Fatal(e)
		}
		body, e := io.ReadAll(resp.Body)
		resp.Body.Close()
		if e != nil || resp.StatusCode != 200 || string(body) != "admin" || len(resp.TLS.PeerCertificates) == 0 || !resp.TLS.PeerCertificates[0].Equal(leaf) {
			t.Fatal("wrong certificate or response")
		}
	}
	get(boot, "localhost")
	if e = m.SelectManaged("cert-a", []string{"wrong.test"}, bi.Fingerprint, ai.Fingerprint, now); e == nil {
		t.Fatal("wrong identity accepted")
	}
	if e = m.SelectManaged("cert-a", []string{"admin.test"}, "stale", ai.Fingerprint, now); e == nil {
		t.Fatal("stale selection accepted")
	}
	if e = m.SelectManaged("cert-a", []string{"admin.test"}, bi.Fingerprint, "unconfirmed", now); e == nil {
		t.Fatal("unconfirmed selection")
	}
	if e = m.SelectManaged("cert-a", []string{"admin.test"}, bi.Fingerprint, ai.Fingerprint, now); e != nil {
		t.Fatal(e)
	}
	get(a, "admin.test")
	if e = m.SelectManaged("expired", []string{"admin.test"}, ai.Fingerprint, "", now); e == nil {
		t.Fatal("expired selection")
	}
	get(a, "admin.test")
	if e = m.SelectManaged("cert-b", []string{"admin.test"}, ai.Fingerprint, by.Fingerprint, now); e != nil {
		t.Fatal(e)
	}
	get(b, "admin.test")
	restarted, e := OpenAdminTLS(root, root, bootstrap, now)
	if e != nil || count != 1 || restarted.Info(now).Fingerprint != by.Fingerprint {
		t.Fatal("selection not persistent", e, count)
	}
	st, e := os.Stat(filepath.Join(root, "admin-tls.json"))
	if e != nil || st.Mode().Perm() != 0600 {
		t.Fatal("selection not private", e)
	}
	if restarted.Info(now.Add(70*24*time.Hour)).State != "expires_soon" || restarted.Info(now.Add(100*24*time.Hour)).State != "invalid_time" {
		t.Fatal("expiry status")
	}
	// An invalid persisted replacement must not fall back to bootstrap.
	if e = os.WriteFile(filepath.Join(root, "certificates", "cert-b", "key.pem"), []byte("invalid"), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = OpenAdminTLS(root, root, bootstrap, now); e == nil || count != 1 {
		t.Fatal("silent bootstrap fallback", e, count)
	}
	get(b, "admin.test") // current live state retained until explicit restart.
}
func TestAdminTLSStorageBoundaries(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	now := time.Now()
	boot, bi := adminFixture(t, root, "", "localhost", now, time.Hour)
	_, ai := adminFixture(t, outside, "cert-a", "admin.test", now, time.Hour)
	bootstrap := func() (tls.Certificate, error) { return boot, nil }
	m, e := OpenAdminTLS(root, outside, bootstrap, now)
	if e != nil {
		t.Fatal(e)
	}
	if e = m.SelectManaged("cert-a", []string{"admin.test"}, bi.Fingerprint, ai.Fingerprint, now); e == nil {
		t.Fatal("outside root accepted")
	}
	if e = os.Symlink(outside, filepath.Join(root, "escape")); e != nil {
		t.Fatal(e)
	}
	m, e = OpenAdminTLS(root, filepath.Join(root, "escape"), bootstrap, now)
	if e != nil {
		t.Fatal(e)
	}
	if e = m.SelectManaged("cert-a", []string{"admin.test"}, bi.Fingerprint, ai.Fingerprint, now); e == nil {
		t.Fatal("symlink escape accepted")
	}
	if e = os.WriteFile(filepath.Join(root, "admin-tls.json"), []byte(`{"reference":"missing","names":["admin.test"],"fingerprint":"bad"}`), 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = OpenAdminTLS(root, root, bootstrap, now); e == nil {
		t.Fatal("invalid selection accepted")
	}
}

func TestAdminTLSConcurrentSelection(t *testing.T) {
	root := t.TempDir()
	now := time.Now()
	boot, bi := adminFixture(t, root, "", "localhost", now, time.Hour)
	_, a := adminFixture(t, root, "a", "admin.test", now, time.Hour)
	_, b := adminFixture(t, root, "b", "admin.test", now, time.Hour)
	bootstrap := func() (tls.Certificate, error) { return boot, nil }
	first, e := OpenAdminTLS(root, root, bootstrap, now)
	if e != nil {
		t.Fatal(e)
	}
	second, e := OpenAdminTLS(root, root, bootstrap, now)
	if e != nil {
		t.Fatal(e)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	go func() {
		<-start
		results <- first.SelectManaged("a", []string{"admin.test"}, bi.Fingerprint, a.Fingerprint, now)
	}()
	go func() {
		<-start
		results <- second.SelectManaged("b", []string{"admin.test"}, bi.Fingerprint, b.Fingerprint, now)
	}()
	close(start)
	n := 0
	for i := 0; i < 2; i++ {
		if <-results == nil {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("%d selections committed", n)
	}
	current, e := OpenAdminTLS(root, root, bootstrap, now)
	if e != nil {
		t.Fatal(e)
	}
	fp := current.Info(now).Fingerprint
	if fp != a.Fingerprint && fp != b.Fingerprint {
		t.Fatal("invalid persisted winner")
	}
}
