package identity

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type renewalFixture struct {
	account Account
	session Session
	calls   int
	err     error
}

func (f *renewalFixture) LoadSession(context.Context, string, time.Time) (Account, Session, error) {
	return f.account, f.session, nil
}
func (f *renewalFixture) TouchSession(_ context.Context, a Account, s Session, now time.Time, idle time.Duration) error {
	f.calls++
	if f.err != nil {
		return f.err
	}
	next, e := s.Touch(a, now, idle)
	if e == nil {
		f.session = next
	}
	return e
}
func TestGuardPersistentRenewal(t *testing.T) {
	start := time.Unix(1700000000, 0)
	a := Account{NodeID: "node", ID: "a", Role: Operator, Enabled: true, Epoch: 1}
	v, token, csrf, e := NewSession(a, start, 10*time.Minute, time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	f := &renewalFixture{account: a, session: v}
	g, e := NewGuard(f, "https://admin.example", false)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = g.WithIdleRenewal(time.Minute, time.Minute); e == nil {
		t.Fatal("invalid interval accepted")
	}
	g, e = g.WithIdleRenewal(10*time.Minute, time.Minute)
	if e != nil {
		t.Fatal(e)
	}
	now := start.Add(2 * time.Minute)
	g.now = func() time.Time { return now }
	ran := 0
	handler, e := g.Require(http.MethodPost, ManageServices, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { ran++; w.WriteHeader(204) }))
	if e != nil {
		t.Fatal(e)
	}
	request := func(origin, proof string) int {
		r := httptest.NewRequest(http.MethodPost, "https://admin.example/service", nil)
		r.AddCookie(&http.Cookie{Name: g.cookieName(), Value: token})
		r.Header.Set("Origin", origin)
		r.Header.Set("X-CSRF-Token", proof)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Code
	}
	if code := request("https://elsewhere.example", csrf); code != 403 || f.calls != 0 {
		t.Fatal("cross-origin renewal", code, f.calls)
	}
	if code := request(g.origin, "invalid"); code != 403 || f.calls != 0 {
		t.Fatal("CSRF renewal", code, f.calls)
	}
	f.account.Role = Viewer
	if code := request(g.origin, csrf); code != 403 || f.calls != 0 {
		t.Fatal("unauthorized renewal", code, f.calls)
	}
	f.account.Role = Operator
	if code := request(g.origin, csrf); code != 204 || f.calls != 1 || ran != 1 {
		t.Fatal("valid renewal", code, f.calls, ran)
	}
	if !f.session.IdleUntil.Equal(now.Add(10*time.Minute)) || !f.session.Expires.Equal(v.Expires) {
		t.Fatal("wrong expiry")
	}
	now = now.Add(30 * time.Second)
	if code := request(g.origin, csrf); code != 204 || f.calls != 1 || ran != 2 {
		t.Fatal("renewal throttling", code, f.calls, ran)
	}
	now = now.Add(time.Minute)
	f.err = errors.New("database offline")
	if code := request(g.origin, csrf); code != 503 || f.calls != 2 || ran != 2 {
		t.Fatal("failed renewal reached handler", code, f.calls, ran)
	}
	f.err = nil
	now = f.session.IdleUntil
	if code := request(g.origin, csrf); code != 401 || f.calls != 2 || ran != 2 {
		t.Fatal("expired renewal", code, f.calls, ran)
	}
}
