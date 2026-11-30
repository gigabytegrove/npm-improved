package persistence

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
)

const insertSession = `INSERT INTO npmi_sessions (token_hash,account_id,credential_epoch,csrf_hash,issued_at,last_seen,idle_until,expires_at,elevation_scope,elevated_until) SELECT ?,account_id,credential_epoch,?,?,?,?,?,?,? FROM npmi_accounts WHERE account_id=? AND enabled=1 AND credential_epoch=? AND role=?`
const selectSession = `SELECT a.account_id,a.role,a.enabled,a.credential_epoch,s.credential_epoch,s.token_hash,s.csrf_hash,s.issued_at,s.last_seen,s.idle_until,s.expires_at,s.elevation_scope,s.elevated_until FROM npmi_sessions s JOIN npmi_accounts a ON a.account_id=s.account_id WHERE s.token_hash=?`
const deleteSession = `DELETE FROM npmi_sessions WHERE token_hash=?`
const pruneSelect = `SELECT s.token_hash FROM npmi_sessions s JOIN npmi_accounts a ON a.account_id=s.account_id WHERE s.idle_until<=? OR s.expires_at<=? OR a.enabled=0 OR a.credential_epoch<>s.credential_epoch ORDER BY s.token_hash LIMIT ?`
const pruneDelete = `DELETE FROM npmi_sessions WHERE token_hash=? AND (idle_until<=? OR expires_at<=? OR EXISTS (SELECT 1 FROM npmi_accounts a WHERE a.account_id=npmi_sessions.account_id AND (a.enabled=0 OR a.credential_epoch<>npmi_sessions.credential_epoch)))`

func tokenHash(token string) (string, error) {
	if len(token) != 43 {
		return "", identity.ErrDenied
	}
	b, e := base64.RawURLEncoding.Strict().DecodeString(token)
	if e != nil || len(b) != 32 {
		return "", identity.ErrDenied
	}
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:]), nil
}
func hash32(s string) ([32]byte, error) {
	var result [32]byte
	b, e := hex.DecodeString(s)
	if e != nil || len(b) != 32 {
		return result, identity.ErrDenied
	}
	copy(result[:], b)
	return result, nil
}

// IssueSession is called only after all applicable factors are verified.
// Credentials are never stored in the session table. An account change between
// verification and insertion causes the conditional insert to fail closed.
func (s *Store) IssueSession(ctx context.Context, a identity.Account, now time.Time, idle, absolute time.Duration) (identity.Session, string, string, error) {
	fail := func(e error) (identity.Session, string, string, error) { return identity.Session{}, "", "", e }
	if a.NodeID != s.node {
		return fail(identity.ErrDenied)
	}
	v, token, csrf, e := identity.NewSession(a, now, idle, absolute)
	if e != nil {
		return fail(e)
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return fail(e)
	}
	defer tx.Rollback()
	if e = s.check(ctx, tx); e != nil {
		return fail(e)
	}
	res, e := tx.ExecContext(ctx, insertSession, hex.EncodeToString(v.TokenHash[:]), hex.EncodeToString(v.CSRFHash[:]), v.Issued.UnixNano(), v.LastSeen.UnixNano(), v.IdleUntil.UnixNano(), v.Expires.UnixNano(), "", int64(0), a.ID, a.Epoch, string(a.Role))
	if e != nil {
		return fail(e)
	}
	n, e := res.RowsAffected()
	if e != nil {
		return fail(e)
	}
	if n != 1 {
		return fail(identity.ErrDenied)
	}
	if e = tx.Commit(); e != nil {
		return fail(e)
	}
	return v, token, csrf, nil
}

// LoadSession rechecks ownership, account epoch, role, enablement and expiry
// on every request, including after a database reconnect or browser restart.
func (s *Store) LoadSession(ctx context.Context, token string, now time.Time) (identity.Account, identity.Session, error) {
	var a identity.Account
	var v identity.Session
	fail := func(e error) (identity.Account, identity.Session, error) {
		return identity.Account{}, identity.Session{}, e
	}
	hash, e := tokenHash(token)
	if e != nil {
		return fail(e)
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return fail(e)
	}
	defer tx.Rollback()
	if e = s.check(ctx, tx); e != nil {
		return fail(e)
	}
	var role, th, ch, scope string
	var enabled int
	var issued, seen, idle, expires, elevated int64
	e = tx.QueryRowContext(ctx, selectSession, hash).Scan(&a.ID, &role, &enabled, &a.Epoch, &v.Epoch, &th, &ch, &issued, &seen, &idle, &expires, &scope, &elevated)
	if errors.Is(e, sql.ErrNoRows) {
		return fail(identity.ErrDenied)
	}
	if e != nil {
		return fail(e)
	}
	a.NodeID = s.node
	a.Role = identity.Role(role)
	a.Enabled = enabled == 1
	v.NodeID = s.node
	v.AccountID = a.ID
	v.TokenHash, e = hash32(th)
	if e != nil {
		return fail(e)
	}
	v.CSRFHash, e = hash32(ch)
	if e != nil {
		return fail(e)
	}
	v.Issued = time.Unix(0, issued)
	v.LastSeen = time.Unix(0, seen)
	v.IdleUntil = time.Unix(0, idle)
	v.Expires = time.Unix(0, expires)
	v.ElevatedScope = identity.Scope(scope)
	if elevated != 0 {
		v.ElevatedUntil = time.Unix(0, elevated)
	}
	if !v.Valid(a, now) || !v.VerifyToken(token) {
		return fail(identity.ErrDenied)
	}
	if e = tx.Commit(); e != nil {
		return fail(e)
	}
	return a, v, nil
}

// RevokeSession is idempotent; the caller must authorize the operation.
func (s *Store) RevokeSession(ctx context.Context, token string) error {
	hash, e := tokenHash(token)
	if e != nil {
		return e
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	if e = s.check(ctx, tx); e != nil {
		return e
	}
	if _, e = tx.ExecContext(ctx, deleteSession, hash); e != nil {
		return e
	}
	return tx.Commit()
}

// PruneSessions removes only a bounded batch of expired or revoked-epoch
// records, rechecking eligibility before deletion in the same transaction.
func (s *Store) PruneSessions(ctx context.Context, now time.Time, limit int) (int, error) {
	if limit < 1 || limit > 1000 {
		return 0, errors.New("invalid session cleanup batch")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	if e = s.check(ctx, tx); e != nil {
		return 0, e
	}
	n := now.UnixNano()
	rows, e := tx.QueryContext(ctx, pruneSelect, n, n, limit)
	if e != nil {
		return 0, e
	}
	hashes := make([]string, 0, limit)
	for rows.Next() {
		var h string
		if e = rows.Scan(&h); e != nil {
			rows.Close()
			return 0, e
		}
		hashes = append(hashes, h)
	}
	if e = rows.Err(); e != nil {
		rows.Close()
		return 0, e
	}
	if e = rows.Close(); e != nil {
		return 0, e
	}
	total := 0
	for _, h := range hashes {
		r, e := tx.ExecContext(ctx, pruneDelete, h, n, n)
		if e != nil {
			return 0, e
		}
		count, e := r.RowsAffected()
		if e != nil {
			return 0, e
		}
		total += int(count)
	}
	if e = tx.Commit(); e != nil {
		return 0, e
	}
	return total, nil
}
