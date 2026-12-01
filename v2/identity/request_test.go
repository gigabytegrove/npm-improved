package identity

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type requestSessionReader struct {
	account Account
	session Session
}

func (r requestSessionReader) LoadSession(context.Context, string, time.Time) (Account, Session, error) {
	return r.account, r.session, nil
}

func TestAuthorizedRequestActionBinding(t *testing.T) {
	now := time.Now()
	a := Account{NodeID: "node", ID: "user", Role: Operator, Enabled: true, Epoch: 1}
	s, token, csrf, err := NewSession(a, now, time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	g, err := NewGuard(requestSessionReader{a, s}, "https://npmi.test", false)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	h, err := g.Require(http.MethodPost, ManageServices, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		calls++
		gotAccount, gotSession, ok := AuthorizedRequest(req, ManageServices)
		if !ok || gotAccount != a || gotSession != s {
			t.Fatal("authorized identity not delivered")
		}
		if _, _, ok := AuthorizedRequest(req, ManageAccessLists); ok {
			t.Fatal("request identity reused for different action")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, origin, csrf string
		cookie             bool
		want               int
	}{{"authorized", "https://npmi.test", csrf, true, 204}, {"missing session", "https://npmi.test", csrf, false, 401}, {"wrong origin", "https://other.test", csrf, true, 403}, {"bad CSRF", "https://npmi.test", "bad", true, 403}} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "https://npmi.test/service", nil)
			req.Header.Set("Origin", tc.origin)
			req.Header.Set("X-CSRF-Token", tc.csrf)
			if tc.cookie {
				req.AddCookie(&http.Cookie{Name: g.cookieName(), Value: token})
			}
			if _, _, ok := AuthorizedRequest(req, ManageServices); ok {
				t.Fatal("unguarded request has identity")
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tc.want {
				t.Fatalf("status=%d want=%d", w.Code, tc.want)
			}
		})
	}
	if calls != 1 {
		t.Fatalf("authorized handler calls=%d", calls)
	}
}
