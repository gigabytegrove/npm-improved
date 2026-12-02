package persistence

import (
	"context"
	"database/sql"
	"encoding/hex"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
)

// All session/account mutations must acquire the same owner writer fence as
// this check. The fence precedes the decision snapshot on every SQL engine.
const serviceActivationSession = `SELECT COUNT(*) FROM npmi_sessions s JOIN npmi_accounts a ON a.account_id=s.account_id WHERE s.token_hash=? AND s.csrf_hash=? AND s.account_id=? AND s.credential_epoch=? AND a.credential_epoch=s.credential_epoch AND a.role=? AND a.enabled=1 AND s.issued_at=? AND s.expires_at=? AND s.last_seen>=s.issued_at AND s.last_seen<=? AND s.idle_until>? AND s.expires_at>?`

// ServiceActivation is a request-scoped adapter for ordinary service saves.
// It checks services.write only and is not an HTTP endpoint or payload policy.
// The caller must also enforce resource-specific restrictions, confirmation,
// and health-state preservation before entering the routing transaction.
type ServiceActivation struct {
	store   *Store
	account identity.Account
	session identity.Session
	audit   *serviceAudit
}

func (s *Store) AuthorizeServiceActivation(a identity.Account, v identity.Session) (*ServiceActivation, error) {
	if s == nil || s.db == nil || s.node == "" || a.NodeID != s.node || identity.Authorize(a, v, identity.ManageServices, time.Now()) != nil {
		return nil, identity.ErrDenied
	}
	return &ServiceActivation{store: s, account: a, session: v}, nil
}

func (s *ServiceActivation) ActivationNode() string {
	if s == nil {
		return ""
	}
	return s.store.ActivationNode()
}

// ReadActivation intentionally remains independent of session validity: a
// revoked actor must not prevent resolving an uncertain prior database commit.
// This method is internal to the coordinated routing boundary.
func (s *ServiceActivation) ReadActivation(ctx context.Context) (int64, []byte, error) {
	if s.ActivationNode() == "" {
		return 0, nil, identity.ErrDenied
	}
	return s.store.ReadActivation(ctx)
}

func (s *ServiceActivation) check(ctx context.Context, tx *sql.Tx) error {
	if s.ActivationNode() == "" || tx == nil {
		return identity.ErrDenied
	}
	a, v := s.account, s.session
	now := time.Now().UnixNano()
	var count int
	err := tx.QueryRowContext(ctx, serviceActivationSession, hex.EncodeToString(v.TokenHash[:]), hex.EncodeToString(v.CSRFHash[:]), a.ID, a.Epoch, string(a.Role), v.Issued.UnixNano(), v.Expires.UnixNano(), now, now, now).Scan(&count)
	if err != nil {
		return err
	}
	if count != 1 {
		return identity.ErrDenied
	}
	return nil
}

// VerifyActivationAuthorization rechecks the observed authenticated identity
// after candidate validation, before any journal or NGINX mutation.
func (s *ServiceActivation) VerifyActivationAuthorization(ctx context.Context) error {
	if s.ActivationNode() == "" {
		return identity.ErrDenied
	}
	tx, err := s.store.activationTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = s.check(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

// CommitActivation repeats authorization under the same writer fence as the
// revision comparison and commit. No cached request role can commit a write
// after a revocation, account change, or expiration has taken effect.
func (s *ServiceActivation) CommitActivation(ctx context.Context, expected int64, prior [32]byte, payload []byte) error {
	if s.ActivationNode() == "" || s.audit != nil {
		return identity.ErrDenied
	}
	_, err := s.store.commitActivationChecked(ctx, expected, &prior, payload, s.check)
	return err
}

// ActivateAndCommit serializes authorized NGINX activation with session and
// account changes. The routing caller supplies a bounded operation context
// independent of HTTP disconnect and a journaled, non-database callback.
func (s *ServiceActivation) ActivateAndCommit(ctx context.Context, expected int64, prior [32]byte, payload []byte, activate func(context.Context) error) error {
	if s.ActivationNode() == "" || activate == nil {
		return identity.ErrDenied
	}
	if _, ok := ctx.Deadline(); !ok {
		return identity.ErrDenied
	}
	_, err := s.store.commitActivationWithActivation(ctx, expected, &prior, payload, s.check, activate, s.recordAudit)
	return err
}
