package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
	"github.com/gigabytegrove/npm-improved/v2/persistence"
)

const authAPIPath = "/api/v2/auth"
const csrfCookieName = "__Host-npmi-csrf"

// Development policy values are explicit until native resource and session
// policy qualification. The authentication gate allows one 64 MiB KDF at once.
const authIdle = 30 * time.Minute
const authAbsolute = 12 * time.Hour

type authBackend interface {
	login(context.Context, string, []byte, string, string) (identity.Account, identity.Session, string, string, error)
	logout(context.Context, identity.Account, identity.Session) error
}
type localAuthBackend struct {
	open  func(context.Context) (*persistence.Store, error)
	vault *identity.FactorVault
}

func (b localAuthBackend) login(ctx context.Context, username string, password []byte, method, code string) (identity.Account, identity.Session, string, string, error) {
	store, err := b.open(ctx)
	if err != nil {
		return identity.Account{}, identity.Session{}, "", "", err
	}
	a, err := store.Authenticate(ctx, b.vault, username, password, method, code)
	if err != nil {
		return identity.Account{}, identity.Session{}, "", "", err
	}
	v, token, csrf, err := store.IssueSession(ctx, a, time.Now(), authIdle, authAbsolute)
	return a, v, token, csrf, err
}
func (b localAuthBackend) logout(ctx context.Context, a identity.Account, s identity.Session) error {
	store, err := b.open(ctx)
	if err != nil {
		return err
	}
	return store.RevokeAuthenticatedSession(ctx, a, s)
}

type loginInput struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Method   string `json:"method"`
	Code     string `json:"code"`
}

func loginRequest(w http.ResponseWriter, r *http.Request) (loginInput, error) {
	var in loginInput
	media, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || media != "application/json" {
		return in, identity.ErrDenied
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8192)
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err = d.Decode(&in); err != nil {
		return loginInput{}, identity.ErrDenied
	}
	if err = d.Decode(new(any)); err != io.EOF || in.Username == "" || len(in.Username) > 128 || in.Password == "" || len(in.Password) > identity.MaxPasswordBytes || len(in.Code) > 128 {
		return loginInput{}, identity.ErrDenied
	}
	return in, nil
}

func authFailure(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, persistence.ErrEnrollmentRequired):
		redirectJSON(w, http.StatusForbidden, map[string]string{"error": "enrollment_required"})
	case errors.Is(err, identity.ErrDenied), errors.Is(err, identity.ErrFactor):
		redirectJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_credentials"})
	case errors.Is(err, persistence.ErrSessionCapacity):
		redirectJSON(w, http.StatusTooManyRequests, map[string]string{"error": "session_capacity"})
	default:
		redirectJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "authentication_unavailable"})
	}
}

// Authentication is deliberately HTTPS-only for test-node provisioning. The
// pre-existing explicit plaintext diagnostic mode remains independent.
func newAuthAPI(guard *identity.Guard, origin string, gate *identity.AttemptGate, backend authBackend) (http.Handler, error) {
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != "https" || u.Host == "" || guard == nil || gate == nil || backend == nil {
		return nil, errors.New("invalid authentication configuration")
	}
	mux := http.NewServeMux()
	mux.HandleFunc("POST "+authAPIPath+"/login", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if r.TLS == nil || r.Host != u.Host || len(r.Header.Values("Origin")) != 1 || r.Header.Get("Origin") != origin {
			redirectJSON(w, http.StatusForbidden, map[string]string{"error": "origin_denied"})
			return
		}
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			authFailure(w, identity.ErrDenied)
			return
		}
		peer, err := netip.ParseAddr(host)
		if err != nil {
			authFailure(w, identity.ErrDenied)
			return
		}
		release, ok := gate.Acquire(peer, time.Now())
		if !ok {
			w.Header().Set("Retry-After", "60")
			redirectJSON(w, http.StatusTooManyRequests, map[string]string{"error": "login_rate_limited"})
			return
		}
		defer release()
		in, err := loginRequest(w, r)
		if err != nil {
			redirectJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_login_request"})
			return
		}
		password := []byte(in.Password)
		in.Password = ""
		defer clear(password)
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
		defer cancel()
		a, session, token, csrf, err := backend.login(ctx, in.Username, password, in.Method, in.Code)
		if err != nil {
			authFailure(w, err)
			return
		}
		cookie, err := guard.Cookie(token, session.Expires)
		if err != nil {
			authFailure(w, err)
			return
		}
		http.SetCookie(w, cookie)
		// The second cookie is intentionally readable by same-origin UI
		// JavaScript; the session cookie itself remains HttpOnly.
		http.SetCookie(w, &http.Cookie{Name: csrfCookieName, Value: csrf, Path: "/", Secure: true, SameSite: http.SameSiteStrictMode, Expires: session.Expires.UTC()})
		redirectJSON(w, http.StatusOK, map[string]any{"account_id": a.ID, "role": a.Role, "csrf_token": csrf, "expires_at": session.Expires.UTC()})
	})
	logout, err := guard.Require(http.MethodPost, identity.ViewServices, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, s, ok := identity.AuthorizedRequest(r, identity.ViewServices)
		if !ok {
			authFailure(w, identity.ErrDenied)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		if err := backend.logout(ctx, a, s); err != nil {
			authFailure(w, err)
			return
		}
		for _, name := range []string{"__Host-npmi-session", csrfCookieName} {
			http.SetCookie(w, &http.Cookie{Name: name, Path: "/", Secure: true, HttpOnly: name != csrfCookieName, SameSite: http.SameSiteStrictMode, MaxAge: -1, Expires: time.Unix(1, 0)})
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	if err != nil {
		return nil, err
	}
	mux.Handle("POST "+authAPIPath+"/logout", logout)
	return mux, nil
}
