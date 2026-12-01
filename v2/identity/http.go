package identity

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"time"
)

// SessionReader must check current persistent account state on each lookup.
// It must never return a cached role after an account change.
type SessionReader interface {
	LoadSession(context.Context, string, time.Time) (Account, Session, error)
}

// SessionRenewer persists activity after successful authorization.
type SessionRenewer interface {
	TouchSession(context.Context, Account, Session, time.Time, time.Duration) error
}

type Guard struct {
	reader         SessionReader
	origin, host   string
	secure         bool
	now            func() time.Time
	renewer        SessionRenewer
	idle, interval time.Duration
}

// NewGuard binds the management origin, not a forwarded client header.
// Plain HTTP is available only when the operator explicitly selected it.
func NewGuard(reader SessionReader, origin string, allowHTTP bool) (*Guard, error) {
	u, e := url.Parse(origin)
	if reader == nil || e != nil || u == nil || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || (u.Scheme != "https" && !(allowHTTP && u.Scheme == "http")) || u.String() != origin {
		return nil, errors.New("invalid management origin")
	}
	return &Guard{reader: reader, origin: origin, host: u.Host, secure: u.Scheme == "https", now: time.Now}, nil
}

// WithIdleRenewal returns an independently configured guard. The same reader
// must implement persistence; an absent renewer cannot silently enable renewal.
// Durations are explicit configuration, not new product defaults.
func (g *Guard) WithIdleRenewal(idle, interval time.Duration) (*Guard, error) {
	r, ok := g.reader.(SessionRenewer)
	if !ok || interval <= 0 || idle <= interval {
		return nil, errors.New("invalid persistent session renewal configuration")
	}
	copy := *g
	copy.renewer = r
	copy.idle = idle
	copy.interval = interval
	return &copy, nil
}
func (g *Guard) Cookie(token string, expires time.Time) (*http.Cookie, error) {
	if _, e := digestToken(token); e != nil || !expires.After(g.now()) {
		return nil, ErrDenied
	}
	return &http.Cookie{Name: g.cookieName(), Value: token, Path: "/", Expires: expires.UTC(), Secure: g.secure, HttpOnly: true, SameSite: http.SameSiteStrictMode}, nil
}
func (g *Guard) cookieName() string {
	if g.secure {
		return "__Host-npmi-session"
	}
	return "npmi-session"
}

// Require authorizes exactly one HTTP method and declared action before
// entering its handler. It does not replace destructive confirmation or
// transactional authorization at the protected operation itself.
func (g *Guard) Require(method string, action Action, next http.Handler) (http.Handler, error) {
	r, ok := ruleFor(action)
	read := method == http.MethodGet || method == http.MethodHead
	if !ok || next == nil || (read && r.minimum != Viewer) || (!read && method != http.MethodPost && method != http.MethodPut && method != http.MethodPatch && method != http.MethodDelete) {
		return nil, errors.New("invalid protected endpoint")
	}
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if req.Host != g.host || (req.TLS != nil) != g.secure {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if req.Method != method {
			w.Header().Set("Allow", method)
			http.Error(w, "Method not allowed", http.StatusMethodNotAllowed)
			return
		}
		var token string
		count := 0
		for _, c := range req.Cookies() {
			if c.Name == g.cookieName() {
				token = c.Value
				count++
			}
		}
		if count != 1 {
			http.Error(w, "Authentication required", http.StatusUnauthorized)
			return
		}
		if _, e := digestToken(token); e != nil {
			http.Error(w, "Authentication required", http.StatusUnauthorized)
			return
		}
		now := g.now()
		account, session, e := g.reader.LoadSession(req.Context(), token, now)
		if e != nil {
			if errors.Is(e, ErrDenied) {
				http.Error(w, "Authentication required", http.StatusUnauthorized)
			} else {
				http.Error(w, "Authentication unavailable", http.StatusServiceUnavailable)
			}
			return
		}
		if !session.VerifyToken(token) || !session.Valid(account, now) {
			http.Error(w, "Authentication required", http.StatusUnauthorized)
			return
		}
		if !read && (len(req.Header.Values("Origin")) != 1 || req.Header.Get("Origin") != g.origin || len(req.Header.Values("X-CSRF-Token")) != 1 || !session.VerifyCSRF(req.Header.Get("X-CSRF-Token"))) {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if e = Authorize(account, session, action, now); e != nil {
			http.Error(w, "Forbidden", http.StatusForbidden)
			return
		}
		if g.renewer != nil && now.Sub(session.LastSeen) >= g.interval {
			if e = g.renewer.TouchSession(req.Context(), account, session, now, g.idle); e != nil {
				http.Error(w, "Authentication unavailable", http.StatusServiceUnavailable)
				return
			}
		}
		ctx := context.WithValue(req.Context(), requestIdentityKey{}, requestIdentity{account: account, session: session, action: action})
		next.ServeHTTP(w, req.WithContext(ctx))
	}), nil
}
