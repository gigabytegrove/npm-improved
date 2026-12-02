package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
	"github.com/gigabytegrove/npm-improved/v2/routing"
)

type deadHostTestBackend struct {
	config routing.Config
	rev    int64
	calls  int
}

func (b *deadHostTestBackend) list(context.Context, identity.Account, identity.Session) (resourceList[routing.DeadHostRecord], error) {
	b.calls++
	items, err := routing.DeadHostRecords(b.config)
	return resourceList[routing.DeadHostRecord]{Revision: b.rev, Items: items}, err
}
func (b *deadHostTestBackend) save(_ context.Context, _ identity.Account, _ identity.Session, rev int64, mutation routing.ResourceMutation[routing.DeadHostFields]) (redirectSaveResult, error) {
	b.calls++
	if rev != b.rev {
		return redirectSaveResult{}, routing.ErrActivationConflict
	}
	next, id, err := routing.ApplyDeadHostMutation(b.config, mutation)
	if err != nil {
		return redirectSaveResult{}, err
	}
	b.config = next
	b.rev++
	return redirectSaveResult{ID: id, Revision: b.rev}, nil
}

func TestTypedResourceHTTP(t *testing.T) {
	account := identity.Account{NodeID: "node-a", ID: "operator", Role: identity.Operator, Enabled: true, Epoch: 1}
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
	backend := &deadHostTestBackend{}
	h, err := newResourceAPI[routing.DeadHostFields, routing.DeadHostRecord](guard, deadHostAPIPath, backend)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, body, csrfValue string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "https://npmi.test"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.Header.Set("Origin", "https://npmi.test")
		r.Header.Set("X-CSRF-Token", csrfValue)
		r.AddCookie(cookie)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	body := `{"revision":0,"item":{"names":["missing.test"]}}`
	reader.account.Role = identity.Viewer
	if w := request(http.MethodPost, deadHostAPIPath, body, csrf); w.Code != 403 || backend.calls != 0 {
		t.Fatal("viewer write accepted", w.Code)
	}
	reader.account.Role = identity.Operator
	if w := request(http.MethodPost, deadHostAPIPath, body, "wrong"); w.Code != 403 || backend.calls != 0 {
		t.Fatal("invalid CSRF reached resource", w.Code)
	}
	if w := request(http.MethodPost, deadHostAPIPath, `{"revision":0,"item":{"names":["missing.test"],"pool":{"Backends":[]}}}`, csrf); w.Code != 400 || backend.calls != 0 {
		t.Fatal("another category's fields accepted", w.Code)
	}
	w := request(http.MethodPost, deadHostAPIPath, body, csrf)
	var saved redirectSaveResult
	if w.Code != 201 || json.Unmarshal(w.Body.Bytes(), &saved) != nil || saved.ID == "" || saved.Revision != 1 {
		t.Fatal("create failed", w.Code, w.Body.String())
	}
	if w = request(http.MethodPost, deadHostAPIPath, body, csrf); w.Code != 409 || backend.rev != 1 {
		t.Fatal("stale revision accepted", w.Code)
	}
	if w = request(http.MethodDelete, deadHostAPIPath+"/"+saved.ID, `{"revision":1}`, csrf); w.Code != 400 || backend.rev != 1 {
		t.Fatal("unconfirmed delete accepted", w.Code)
	}
	if w = request(http.MethodDelete, deadHostAPIPath+"/"+saved.ID, `{"revision":1,"confirm_id":"`+saved.ID+`"}`, csrf); w.Code != 200 || backend.rev != 2 || len(backend.config.DeadHosts) != 0 {
		t.Fatal("confirmed deletion failed", w.Code)
	}
}
