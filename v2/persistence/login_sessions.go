package persistence

import (
	"context"
	"database/sql"
	"encoding/hex"
	"errors"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
)

var ErrSessionCapacity = errors.New("session capacity reached; log out an existing session or retry after expiry")

// Development resource ceilings, not final user-facing policy defaults.
const MaxAccountSessions = 32
const MaxNodeSessions = 4096

func checkSessionCapacity(ctx context.Context, tx *sql.Tx, account string) error {
	var total, own int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM npmi_sessions").Scan(&total); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM npmi_sessions WHERE account_id=?", account).Scan(&own); err != nil {
		return err
	}
	if total >= MaxNodeSessions || own >= MaxAccountSessions {
		return ErrSessionCapacity
	}
	return nil
}

// RevokeAuthenticatedSession accepts only the server-side authenticated
// session digest, not a client-supplied account ID or arbitrary session ID.
func (s *Store) RevokeAuthenticatedSession(ctx context.Context, a identity.Account, v identity.Session) error {
	if s == nil || a.NodeID != s.node || !v.Valid(a, time.Now()) {
		return identity.ErrDenied
	}
	tx, err := s.activationTx(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "DELETE FROM npmi_sessions WHERE token_hash=? AND account_id=? AND credential_epoch=?", hex.EncodeToString(v.TokenHash[:]), a.ID, a.Epoch); err != nil {
		return err
	}
	return tx.Commit()
}
