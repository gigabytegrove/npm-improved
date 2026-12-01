package identity

import (
	"bytes"
	"net/netip"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestFactorVectors(t *testing.T) {
	secret := []byte("12345678901234567890")
	// Six-digit suffixes of the SHA-1 RFC 6238 Appendix B vectors.
	for _, v := range []struct {
		ts   int64
		code string
	}{{59, "287082"}, {1111111109, "081804"}, {1111111111, "050471"}, {1234567890, "005924"}, {2000000000, "279037"}, {20000000000, "353130"}} {
		now := time.Unix(v.ts, 0)
		step, err := MatchTOTP(secret, v.code, now, -1)
		if err != nil || step != v.ts/30 {
			t.Fatal(v, step, err)
		}
		if _, err = MatchTOTP(secret, v.code, now, step); err == nil {
			t.Fatal("replay accepted")
		}
		if _, err = MatchTOTP(secret, v.code, now.Add(30*time.Second), -1); err != nil {
			t.Fatal("allowed drift rejected", err)
		}
		if _, err = MatchTOTP(secret, v.code, now.Add(90*time.Second), -1); err == nil {
			t.Fatal("out of window accepted")
		}
	}
	for _, code := range []string{"12345", "abcdef", "1234567", "１２３４５６"} {
		if _, err := MatchTOTP(secret, code, time.Unix(59, 0), -1); err == nil {
			t.Fatal("invalid code")
		}
	}
}
func TestFactorVaultAndEnrollment(t *testing.T) {
	key := bytes.Repeat([]byte{3}, 32)
	v, err := NewFactorVault(key)
	if err != nil {
		t.Fatal(err)
	}
	id, secret, err := NewFactor()
	if err != nil {
		t.Fatal(err)
	}
	a, err := v.Seal("node-a", "account-a", id, secret)
	if err != nil {
		t.Fatal(err)
	}
	b, err := v.Seal("node-a", "account-a", id, secret)
	if err != nil || bytes.Equal(a, b) {
		t.Fatal("nonce reuse", err)
	}
	p, err := v.Open("node-a", "account-a", id, a)
	if err != nil || !bytes.Equal(p, secret) {
		t.Fatal("decrypt", err)
	}
	for _, x := range [][3]string{{"node-b", "account-a", id}, {"node-a", "account-b", id}, {"node-a", "account-a", "other"}} {
		if _, err = v.Open(x[0], x[1], x[2], a); err == nil {
			t.Fatal("context substitution")
		}
	}
	a[len(a)-1] ^= 1
	if _, err = v.Open("node-a", "account-a", id, a); err == nil {
		t.Fatal("tampering accepted")
	}
	if _, err = v.Open("node-a", "account-a", id, a[:5]); err == nil {
		t.Fatal("truncation accepted")
	}
	if _, err = NewFactorVault(key[:31]); err == nil {
		t.Fatal("invalid key")
	}
	uri, err := EnrollmentURI("NPMi", "admin@example.test", secret)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(uri)
	if err != nil || u.Scheme != "otpauth" || u.Host != "totp" || u.Path != "/NPMi:admin@example.test" || len(u.Query().Get("secret")) != 32 || u.Query().Get("period") != "30" {
		t.Fatal("bad URI")
	}
	if _, err = EnrollmentURI("bad:issuer", "admin", secret); err == nil {
		t.Fatal("ambiguous issuer")
	}
}
func TestRecoveryCodes(t *testing.T) {
	codes, hashes, err := NewRecoveryCodes(20)
	if err != nil || len(codes) != 20 || len(hashes) != 20 {
		t.Fatal(err)
	}
	seen := map[[32]byte]bool{}
	for i, c := range codes {
		d, e := RecoveryDigest(c)
		if e != nil || d != hashes[i] || seen[d] {
			t.Fatal("digest or uniqueness")
		}
		seen[d] = true
	}
	for _, c := range []string{"", "too-short", codes[0] + "=", "!!!!!!!!!!!!!!!!!!!!!!"} {
		if _, e := RecoveryDigest(c); e == nil {
			t.Fatal("invalid code accepted")
		}
	}
	if _, _, e := NewRecoveryCodes(21); e == nil {
		t.Fatal("unbounded codes")
	}
}
func TestAttemptGate(t *testing.T) {
	g, e := NewAttemptGate(time.Minute, 4, 2, 2, 2)
	if e != nil {
		t.Fatal(e)
	}
	now := time.Unix(100, 0)
	a := netip.MustParseAddr("192.0.2.1")
	b := netip.MustParseAddr("2001:db8::1")
	c := netip.MustParseAddr("192.0.2.2")
	r, ok := g.Acquire(a, now)
	if !ok {
		t.Fatal("initial")
	}
	r2, ok := g.Acquire(b, now)
	if !ok {
		t.Fatal("second")
	}
	if _, ok = g.Acquire(c, now); ok {
		t.Fatal("concurrency")
	}
	r()
	r()
	r2()
	r, ok = g.Acquire(netip.MustParseAddr("::ffff:192.0.2.1"), now)
	if !ok {
		t.Fatal("mapped")
	}
	r()
	if _, ok = g.Acquire(a, now); ok {
		t.Fatal("peer bound")
	}
	if _, ok = g.Acquire(c, now); ok {
		t.Fatal("map bound")
	}
	r, ok = g.Acquire(b, now)
	if !ok {
		t.Fatal("last")
	}
	r()
	if _, ok = g.Acquire(b, now); ok {
		t.Fatal("total")
	}
	if _, ok = g.Acquire(c, now.Add(-time.Second)); ok {
		t.Fatal("clock rollback")
	}
	r, ok = g.Acquire(c, now.Add(time.Minute))
	if !ok {
		t.Fatal("no window recovery")
	}
	r()
}
func TestAttemptGateConcurrent(t *testing.T) {
	g, _ := NewAttemptGate(time.Minute, 100, 100, 4, 1)
	now := time.Unix(100, 0)
	peer := netip.MustParseAddr("192.0.2.1")
	var wg sync.WaitGroup
	var accepted atomic.Int32
	release := make(chan struct{})
	var started sync.WaitGroup
	started.Add(100)
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			done, ok := g.Acquire(peer, now)
			if ok {
				accepted.Add(1)
			}
			started.Done()
			if ok {
				<-release
				done()
			}
		}()
	}
	started.Wait()
	if accepted.Load() != 4 {
		t.Errorf("accepted %d", accepted.Load())
	}
	close(release)
	wg.Wait()
}
