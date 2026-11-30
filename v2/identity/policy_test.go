package identity

import (
	"errors"
	"testing"
	"time"
)

func TestAuthorizationMatrix(t *testing.T) {
	now := time.Now()
	for _, r := range []Role{Viewer, Operator, Administrator} {
		a := Account{NodeID: "node", ID: "account", Role: r, Enabled: true, Epoch: 1}
		s, _, _, e := NewSession(a, now, time.Minute, time.Hour)
		if e != nil {
			t.Fatal(e)
		}
		cases := []struct {
			action Action
			min    Role
			scope  Scope
		}{
			{ViewServices, Viewer, ""}, {ViewAnalytics, Viewer, ""}, {ViewHealth, Viewer, ""},
			{ManageServices, Operator, ""}, {ManageAccessLists, Operator, ""}, {ManageCertificates, Operator, ""}, {ManageProtection, Operator, ""},
			{ManageAccounts, Administrator, AccountSecurity}, {ManageAuth, Administrator, AccountSecurity}, {RecoverAccount, Administrator, AccountSecurity},
			{ManageNetwork, Administrator, NetworkSecurity}, {ManageFirewall, Administrator, NetworkSecurity}, {ManageCluster, Administrator, ClusterAuthority},
			{ManageDatabase, Administrator, DatabaseSecurity}, {ManageBackup, Administrator, ""}, {RestoreNode, Administrator, NodeRecovery},
			{ManageUpdates, Administrator, SoftwareMaintenance}, {DiscloseSecrets, Administrator, SecretAccess}, {"unknown", "", ""},
		}
		for _, c := range cases {
			want := error(nil)
			if c.min == "" || (r == Viewer && c.min != Viewer) || (r == Operator && c.min == Administrator) {
				want = ErrDenied
			} else if c.scope != "" {
				want = ErrElevation
			}
			if got := Authorize(a, s, c.action, now); !errors.Is(got, want) {
				t.Fatalf("%s %s: %v want %v", r, c.action, got, want)
			}
			if want == ErrElevation {
				s.ElevatedScope = c.scope
				s.ElevatedUntil = now.Add(time.Second)
				if e := Authorize(a, s, c.action, now); e != nil {
					t.Fatal(e)
				}
				s.ElevatedScope = ""
			}
		}
	}
}
func TestSessionBoundaries(t *testing.T) {
	now := time.Now()
	a := Account{NodeID: "node", ID: "account", Role: Administrator, Enabled: true, Epoch: 5}
	s, token, csrf, e := NewSession(a, now, time.Minute, 2*time.Minute)
	if e != nil {
		t.Fatal(e)
	}
	if !s.VerifyToken(token) || !s.VerifyCSRF(csrf) || s.VerifyToken(csrf) || s.VerifyCSRF(token) || s.VerifyToken(token+"=") {
		t.Fatal("token separation failed")
	}
	for _, v := range []Account{{NodeID: "other", ID: a.ID, Role: a.Role, Enabled: true, Epoch: 5}, {NodeID: a.NodeID, ID: a.ID, Role: a.Role, Enabled: false, Epoch: 5}, {NodeID: a.NodeID, ID: a.ID, Role: a.Role, Enabled: true, Epoch: 6}} {
		if s.Valid(v, now) {
			t.Fatal("invalid identity accepted")
		}
	}
	if s.Valid(a, now.Add(time.Minute)) {
		t.Fatal("idle expiry failed")
	}
	s, e = s.Touch(a, now.Add(50*time.Second), 2*time.Minute)
	if e != nil || !s.IdleUntil.Equal(s.Expires) {
		t.Fatal("absolute expiry not enforced")
	}
	if s.Valid(a, s.Expires) {
		t.Fatal("expired session accepted")
	}
	s.ElevatedScope = AccountSecurity
	s.ElevatedUntil = now.Add(time.Minute)
	if e := Authorize(a, s, ManageUpdates, now.Add(51*time.Second)); e != ErrElevation {
		t.Fatal("scope crossed", e)
	}
	if e := Authorize(a, s, ManageAccounts, now.Add(time.Minute)); e != ErrElevation {
		t.Fatal("expired elevation", e)
	}
	s.Revoked = true
	if s.Valid(a, now.Add(51*time.Second)) {
		t.Fatal("revoked session accepted")
	}
}
