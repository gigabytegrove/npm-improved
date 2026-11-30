// Package identity implements the node-local authorization and session primitives.
// No HTTP endpoint or password verifier is installed by this package.
package identity

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"time"
)

type Role string

const (
	Administrator Role = "administrator"
	Operator      Role = "operator"
	Viewer        Role = "viewer"
)

type Action string

const (
	ViewServices       Action = "services.read"
	ViewAnalytics      Action = "analytics.read"
	ViewHealth         Action = "health.read"
	ManageServices     Action = "services.write"
	ManageAccessLists  Action = "access-lists.write"
	ManageCertificates Action = "certificates.write"
	ManageProtection   Action = "protection.write"
	ManageAccounts     Action = "accounts.write"
	ManageAuth         Action = "authentication.write"
	RecoverAccount     Action = "accounts.recover"
	ManageNetwork      Action = "network.write"
	ManageFirewall     Action = "firewall.write"
	ManageCluster      Action = "cluster.write"
	ManageDatabase     Action = "database.write"
	ManageBackup       Action = "backup.write"
	RestoreNode        Action = "backup.restore"
	ManageUpdates      Action = "updates.write"
	DiscloseSecrets    Action = "secrets.disclose"
)

type Scope string

const (
	AccountSecurity     Scope = "account-security"
	NetworkSecurity     Scope = "network-security"
	ClusterAuthority    Scope = "cluster-authority"
	DatabaseSecurity    Scope = "database-security"
	NodeRecovery        Scope = "node-recovery"
	SoftwareMaintenance Scope = "software-maintenance"
	SecretAccess        Scope = "secret-access"
)

type rule struct {
	minimum   Role
	elevation Scope
}

func ruleFor(a Action) (rule, bool) {
	switch a {
	case ViewServices, ViewAnalytics, ViewHealth:
		return rule{minimum: Viewer}, true
	case ManageServices, ManageAccessLists, ManageCertificates, ManageProtection:
		return rule{minimum: Operator}, true
	case ManageAccounts, ManageAuth, RecoverAccount:
		return rule{Administrator, AccountSecurity}, true
	case ManageNetwork, ManageFirewall:
		return rule{Administrator, NetworkSecurity}, true
	case ManageCluster:
		return rule{Administrator, ClusterAuthority}, true
	case ManageDatabase:
		return rule{Administrator, DatabaseSecurity}, true
	case ManageBackup:
		return rule{minimum: Administrator}, true
	case RestoreNode:
		return rule{Administrator, NodeRecovery}, true
	case ManageUpdates:
		return rule{Administrator, SoftwareMaintenance}, true
	case DiscloseSecrets:
		return rule{Administrator, SecretAccess}, true
	default:
		return rule{}, false
	}
}
func rank(r Role) int {
	switch r {
	case Viewer:
		return 1
	case Operator:
		return 2
	case Administrator:
		return 3
	}
	return 0
}
func ValidRole(r Role) bool { return rank(r) > 0 }

// Account is a verified, current node-local identity; credential epoch must
// change on role, password, factor, disablement or recovery changes.
type Account struct {
	NodeID, ID string
	Role       Role
	Enabled    bool
	Epoch      int64
}
type Session struct {
	NodeID, AccountID                    string
	Epoch                                int64
	TokenHash, CSRFHash                  [32]byte
	Issued, LastSeen, IdleUntil, Expires time.Time
	ElevatedScope                        Scope
	ElevatedUntil                        time.Time
	Revoked                              bool
}

var ErrDenied = errors.New("authorization denied")
var ErrElevation = errors.New("recent authentication required")

func (s Session) Valid(a Account, now time.Time) bool {
	return !s.Revoked && a.Enabled && ValidRole(a.Role) && a.ID != "" && a.NodeID != "" && a.ID == s.AccountID && a.NodeID == s.NodeID && a.Epoch > 0 && a.Epoch == s.Epoch && !s.Issued.IsZero() && !s.Issued.After(s.LastSeen) && !s.LastSeen.After(now) && now.Before(s.IdleUntil) && now.Before(s.Expires)
}

// Authorize fails closed for unknown actions, identities and scopes. Explicit
// destructive-action confirmation and resource-specific checks remain independent.
func Authorize(a Account, s Session, action Action, now time.Time) error {
	r, ok := ruleFor(action)
	if !ok || !s.Valid(a, now) || rank(a.Role) < rank(r.minimum) {
		return ErrDenied
	}
	if r.elevation != "" && (s.ElevatedScope != r.elevation || !now.Before(s.ElevatedUntil)) {
		return ErrElevation
	}
	return nil
}
func digestToken(token string) ([32]byte, error) {
	var zero [32]byte
	if len(token) != 43 {
		return zero, ErrDenied
	}
	raw, err := base64.RawURLEncoding.Strict().DecodeString(token)
	if err != nil || len(raw) != 32 {
		return zero, ErrDenied
	}
	return sha256.Sum256(raw), nil
}
func randomToken() (string, [32]byte, error) {
	var raw [32]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", [32]byte{}, err
	}
	return base64.RawURLEncoding.EncodeToString(raw[:]), sha256.Sum256(raw[:]), nil
}
func (s Session) VerifyToken(token string) bool {
	d, e := digestToken(token)
	return e == nil && subtle.ConstantTimeCompare(d[:], s.TokenHash[:]) == 1
}
func (s Session) VerifyCSRF(token string) bool {
	d, e := digestToken(token)
	return e == nil && subtle.ConstantTimeCompare(d[:], s.CSRFHash[:]) == 1
}

// NewSession is called ONLY after the authentication boundary has verified
// all applicable factors. Durations are explicit inputs, not product defaults.
func NewSession(a Account, now time.Time, idle, absolute time.Duration) (Session, string, string, error) {
	if !a.Enabled || !ValidRole(a.Role) || a.ID == "" || a.NodeID == "" || a.Epoch < 1 || now.IsZero() || idle <= 0 || absolute < idle {
		return Session{}, "", "", ErrDenied
	}
	token, hash, e := randomToken()
	if e != nil {
		return Session{}, "", "", e
	}
	csrf, ch, e := randomToken()
	if e != nil {
		return Session{}, "", "", e
	}
	return Session{NodeID: a.NodeID, AccountID: a.ID, Epoch: a.Epoch, TokenHash: hash, CSRFHash: ch, Issued: now, LastSeen: now, IdleUntil: now.Add(idle), Expires: now.Add(absolute)}, token, csrf, nil
}

// Touch never extends the absolute lifetime or revives an expired session.
func (s Session) Touch(a Account, now time.Time, idle time.Duration) (Session, error) {
	if idle <= 0 || !s.Valid(a, now) {
		return Session{}, ErrDenied
	}
	s.LastSeen = now
	s.IdleUntil = now.Add(idle)
	if s.IdleUntil.After(s.Expires) {
		s.IdleUntil = s.Expires
	}
	return s, nil
}
