package identity

import "net/http"

type requestIdentityKey struct{}
type requestIdentity struct {
	account Account
	session Session
	action  Action
}

// AuthorizedRequest returns only the identity established by the Guard for
// this exact action. It carries hashes rather than raw cookie or CSRF tokens.
// Operation-level authorization must still recheck current persistent state.
func AuthorizedRequest(r *http.Request, action Action) (Account, Session, bool) {
	if r != nil {
		if v, ok := r.Context().Value(requestIdentityKey{}).(requestIdentity); ok && v.action == action {
			return v.account, v.session, true
		}
	}
	return Account{}, Session{}, false
}
