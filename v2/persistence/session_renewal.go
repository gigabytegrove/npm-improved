package persistence

import (
	"context"
	"database/sql"
	"encoding/hex"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
)

const renewSession = `UPDATE npmi_sessions SET last_seen=?,idle_until=? WHERE token_hash=? AND account_id=? AND credential_epoch=? AND last_seen=? AND idle_until=? AND expires_at=? AND expires_at>? AND idle_until>? AND EXISTS (SELECT 1 FROM npmi_accounts a WHERE a.account_id=npmi_sessions.account_id AND a.enabled=1 AND a.credential_epoch=npmi_sessions.credential_epoch AND a.role=?)`

const alreadyRenewed = `SELECT COUNT(*) FROM npmi_sessions s JOIN npmi_accounts a ON a.account_id=s.account_id WHERE s.token_hash=? AND s.account_id=? AND s.credential_epoch=? AND s.last_seen>=? AND s.expires_at=? AND s.idle_until>? AND s.expires_at>? AND a.enabled=1 AND a.credential_epoch=s.credential_epoch AND a.role=?`

// TouchSession renews an already verified session, without extending its
// absolute expiration. Compare-and-swap prevents stale requests from reviving
// a session or overwriting a more recent activity timestamp. The HTTP guard
// calls this only after method, origin, CSRF and action authorization succeed.
func (s *Store) TouchSession(ctx context.Context, a identity.Account, current identity.Session, now time.Time, idle time.Duration) error {
	if a.NodeID != s.node {
		return identity.ErrDenied
	}
	next, err := current.Touch(a, now, idle)
	if err != nil {
		return err
	}
	if !now.After(current.LastSeen) {
		return identity.ErrDenied
	}
	return s.factorTx(ctx, a.ID, a.Epoch, func(tx *sql.Tx) error {
		res, e := tx.ExecContext(ctx, renewSession, next.LastSeen.UnixNano(), next.IdleUntil.UnixNano(), hex.EncodeToString(current.TokenHash[:]), a.ID, a.Epoch, current.LastSeen.UnixNano(), current.IdleUntil.UnixNano(), current.Expires.UnixNano(), now.UnixNano(), now.UnixNano(), string(a.Role))
		if e != nil {
			return e
		}
		n, e := res.RowsAffected()
		if e != nil {
			return e
		}
		if n != 1 {
			// A parallel valid request may already have renewed this session.
			// Confirm the exact same active identity, not merely a missing row.
			var count int
			if e = tx.QueryRowContext(ctx, alreadyRenewed, hex.EncodeToString(current.TokenHash[:]), a.ID, a.Epoch, now.UnixNano(), current.Expires.UnixNano(), now.UnixNano(), now.UnixNano(), string(a.Role)).Scan(&count); e != nil {
				return e
			}
			if count != 1 {
				return ErrConflict
			}
		}
		return nil
	})
}
