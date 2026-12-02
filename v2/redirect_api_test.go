package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
	"github.com/gigabytegrove/npm-improved/v2/routing"
)

type redirectTestSessions struct {
	account identity.Account
	session identity.Session
}

func (s *redirectTestSessions) LoadSession(context.Context, string, time.Time) (identity.Account, identity.Session, error) {
	return s.account, s.session, nil
}

type redirectTestBackend struct {
	config routing.Config
	rev    int64
	calls  int
	actor  string
	fault  error
}

func (b *redirectTestBackend) list(context.Context, identity.Account, identity.Session) (redirectList, error) {
	b.calls++
	hosts, err := routing.RedirectRecords(b.config)
	return redirectList{Revision: b.rev, Hosts: hosts}, err
}
func (b *redirectTestBackend) save(_ context.Context, a identity.Account, _ identity.Session, rev int64, mutation routing.RedirectMutation) (redirectSaveResult, error) {
	b.calls++
	b.actor = a.ID
	if b.fault != nil {
		return redirectSaveResult{}, b.fault
	}
	if rev != b.rev {
		return redirectSaveResult{}, routing.ErrActivationConflict
	}
	next, id, err := routing.ApplyRedirectMutation(b.config, mutation)
	if err != nil {
		return redirectSaveResult{}, err
	}
	b.config = next
	b.rev++
	return redirectSaveResult{ID: id, Revision: b.rev}, nil
}

func TestRedirectHTTPAuthorizationAndLifecycle(t *testing.T) {
	account := identity.Account{NodeID: "node-a", ID: "operator-a", Role: identity.Operator, Enabled: true, Epoch: 1}
	session, token, csrf, err := identity.NewSession(account, time.Now(), time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	reader := &redirectTestSessions{account: account, session: session}
	guard, err := identity.NewGuard(reader, "https://npmi.test", false)
	if err != nil {
		t.Fatal(err)
	}
	cookie, err := guard.Cookie(token, session.Expires)
	if err != nil {
		t.Fatal(err)
	}
	backend := &redirectTestBackend{}
	h, err := newRedirectAPI(guard, backend)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, body, origin, csrfValue string, authenticated bool) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "https://npmi.test"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", origin)
		r.Header.Set("X-CSRF-Token", csrfValue)
		if authenticated {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	create := `{"revision":0,"host":{"names":["service.test"],"destination":"https://target.test/","code":302}}`
	for _, tc := range []struct {
		role                identity.Role
		origin, token, body string
		cookie              bool
		want                int
	}{{identity.Operator, "https://npmi.test", csrf, create, false, 401}, {identity.Viewer, "https://npmi.test", csrf, create, true, 403}, {identity.Operator, "https://evil.test", csrf, create, true, 403}, {identity.Operator, "https://npmi.test", "bad", create, true, 403}, {identity.Operator, "https://npmi.test", csrf, `{"revision":0,"actor":"administrator","host":{}}`, true, 400}, {identity.Operator, "https://npmi.test", csrf, create + `{}`, true, 400}} {
		reader.account.Role = tc.role
		w := request(http.MethodPost, redirectAPIPath, tc.body, tc.origin, tc.token, tc.cookie)
		if w.Code != tc.want || backend.calls != 0 {
			t.Fatalf("unauthorized or malformed request reached backend: code=%d want=%d calls=%d", w.Code, tc.want, backend.calls)
		}
	}
	reader.account.Role = identity.Operator
	w := request(http.MethodPost, redirectAPIPath, create, "https://npmi.test", csrf, true)
	var saved redirectSaveResult
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &saved) != nil || saved.ID == "" || saved.Revision != 1 || backend.actor != account.ID {
		t.Fatal("create failed", w.Code, w.Body.String())
	}
	reader.account.Role = identity.Viewer
	w = request(http.MethodGet, redirectAPIPath, "", "", "", true)
	if w.Code != 200 || !strings.Contains(w.Body.String(), saved.ID) {
		t.Fatal("viewer read failed", w.Code, w.Body.String())
	}
	reader.account.Role = identity.Operator
	if w = request(http.MethodPost, redirectAPIPath, create, "https://npmi.test", csrf, true); w.Code != 409 || backend.rev != 1 {
		t.Fatal("stale create accepted", w.Code)
	}
	path := redirectAPIPath + "/" + saved.ID
	if w = request(http.MethodPut, path, `{"revision":1,"host":{"names":["service.test"],"destination":"https://changed.test/","code":307,"disabled":true}}`, "https://npmi.test", csrf, true); w.Code != 200 || backend.rev != 2 || backend.config.Redirects[0].ID != saved.ID || !backend.config.Redirects[0].Disabled {
		t.Fatal("update failed", w.Code, w.Body.String())
	}
	if w = request(http.MethodDelete, path, `{"revision":2}`, "https://npmi.test", csrf, true); w.Code != 400 || backend.rev != 2 {
		t.Fatal("unconfirmed deletion accepted", w.Code)
	}
	backend.fault = errors.Join(routing.ErrActivationPending, errors.New("secret /path/to/key.pem"))
	body := `{"revision":2,"confirm_id":"` + saved.ID + `"}`
	if w = request(http.MethodDelete, path, body, "https://npmi.test", csrf, true); w.Code != 503 || strings.Contains(w.Body.String(), "secret") || strings.Contains(w.Body.String(), "key.pem") || backend.rev != 2 {
		t.Fatal("unsafe uncertain result", w.Code, w.Body.String())
	}
	backend.fault = nil
	if w = request(http.MethodDelete, path, body, "https://npmi.test", csrf, true); w.Code != 200 || backend.rev != 3 || len(backend.config.Redirects) != 0 {
		t.Fatal("confirmed deletion failed", w.Code, w.Body.String())
	}
}
