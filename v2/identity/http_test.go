package identity

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type sessionFixture struct {
	a   Account
	s   Session
	err error
}

func (f *sessionFixture) LoadSession(context.Context, string, time.Time) (Account, Session, error) {
	return f.a, f.s, f.err
}
func TestHTTPGuard(t *testing.T) {
	now := time.Now()
	a := Account{NodeID: "node", ID: "a", Role: Operator, Enabled: true, Epoch: 1}
	s, token, csrf, e := NewSession(a, now, time.Hour, 2*time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	f := &sessionFixture{a: a, s: s}
	g, e := NewGuard(f, "https://admin.test:81", false)
	if e != nil {
		t.Fatal(e)
	}
	g.now = func() time.Time { return now }
	cookie, e := g.Cookie(token, s.Expires)
	if e != nil || !cookie.Secure || !cookie.HttpOnly || cookie.Domain != "" || cookie.Path != "/" || cookie.SameSite != http.SameSiteStrictMode || cookie.Name != "__Host-npmi-session" {
		t.Fatal("unsafe cookie", e)
	}
	called := 0
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called++; w.WriteHeader(204) })
	h, e := g.Require("POST", ManageServices, next)
	if e != nil {
		t.Fatal(e)
	}
	read, e := g.Require("GET", ViewServices, next)
	if e != nil {
		t.Fatal(e)
	}
	if _, e = g.Require("GET", ManageServices, next); e == nil {
		t.Fatal("write action on GET")
	}
	for _, v := range []struct {
		name, method, url, origin, csrf string
		cookie, duplicate               bool
		change                          func()
		want                            int
		read                            bool
	}{
		{name: "valid", method: "POST", url: "https://admin.test:81/", origin: g.origin, csrf: csrf, cookie: true, want: 204},
		{name: "wrong origin", method: "POST", url: "https://admin.test:81/", origin: "https://evil.test", csrf: csrf, cookie: true, want: 403},
		{name: "wrong csrf", method: "POST", url: "https://admin.test:81/", origin: g.origin, csrf: token, cookie: true, want: 403},
		{name: "wrong method", method: "GET", url: "https://admin.test:81/", cookie: true, want: 405},
		{name: "plaintext", method: "POST", url: "http://admin.test:81/", cookie: true, want: 403},
		{name: "wrong host", method: "POST", url: "https://other.test:81/", cookie: true, want: 403},
		{name: "missing cookie", method: "POST", url: "https://admin.test:81/", want: 401},
		{name: "duplicate cookie", method: "POST", url: "https://admin.test:81/", cookie: true, duplicate: true, want: 401},
		{name: "database failure", method: "POST", url: "https://admin.test:81/", cookie: true, change: func() { f.err = errors.New("database unavailable") }, want: 503},
		{name: "revoked epoch", method: "POST", url: "https://admin.test:81/", cookie: true, change: func() { f.a.Epoch++ }, want: 401},
		{name: "viewer write", method: "POST", url: "https://admin.test:81/", cookie: true, origin: g.origin, csrf: csrf, change: func() { f.a.Role = Viewer }, want: 403},
		{name: "viewer read", method: "GET", url: "https://admin.test:81/", cookie: true, change: func() { f.a.Role = Viewer }, want: 204, read: true},
	} {
		t.Run(v.name, func(t *testing.T) {
			f.a = a
			f.s = s
			f.err = nil
			if v.change != nil {
				v.change()
			}
			r := httptest.NewRequest(v.method, v.url, nil)
			r.Header.Set("Origin", v.origin)
			r.Header.Set("X-CSRF-Token", v.csrf)
			if v.cookie {
				r.AddCookie(cookie)
			}
			if v.duplicate {
				r.AddCookie(cookie)
			}
			w := httptest.NewRecorder()
			before := called
			if v.read {
				read.ServeHTTP(w, r)
			} else {
				h.ServeHTTP(w, r)
			}
			if w.Code != v.want || ((called > before) != (v.want == 204)) {
				t.Fatalf("got %d, called=%d", w.Code, called-before)
			}
		})
	}
}
