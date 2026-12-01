package persistence

import (
	"context"
	"database/sql"
	"encoding/hex"
	"fmt"
	"math"

	"github.com/gigabytegrove/npm-improved/v2/identity"
)

func factorDDL(blob, num, suffix string) []string {
	return []string{
		"CREATE TABLE npmi_totp (account_id VARCHAR(64) NOT NULL PRIMARY KEY, factor_id CHAR(32) NOT NULL UNIQUE, sealed_secret " + blob + " NOT NULL, last_step " + num + " NOT NULL CHECK (last_step >= 0), UNIQUE (account_id,factor_id), FOREIGN KEY (account_id) REFERENCES npmi_accounts(account_id) ON DELETE CASCADE)" + suffix,
		"CREATE TABLE npmi_recovery_codes (account_id VARCHAR(64) NOT NULL, factor_id CHAR(32) NOT NULL, digest CHAR(64) NOT NULL, PRIMARY KEY (account_id,factor_id,digest), FOREIGN KEY (account_id,factor_id) REFERENCES npmi_totp(account_id,factor_id) ON DELETE CASCADE)" + suffix,
		"CREATE TABLE npmi_factor_policy (scope VARCHAR(16) NOT NULL PRIMARY KEY CHECK (scope IN ('all','administrator','operator','viewer')))" + suffix,
	}
}

const advanceFactorEpoch = `UPDATE npmi_accounts SET credential_epoch=credential_epoch+1 WHERE account_id=? AND enabled=1 AND credential_epoch=?`
const insertFactor = `INSERT INTO npmi_totp (account_id,factor_id,sealed_secret,last_step) VALUES (?,?,?,?)`
const insertRecovery = `INSERT INTO npmi_recovery_codes (account_id,factor_id,digest) VALUES (?,?,?)`
const selectFactor = `SELECT t.factor_id,t.sealed_secret,t.last_step FROM npmi_totp t JOIN npmi_accounts a ON a.account_id=t.account_id WHERE t.account_id=? AND a.enabled=1 AND a.credential_epoch=?`
const consumeStep = `UPDATE npmi_totp SET last_step=? WHERE account_id=? AND factor_id=? AND last_step<? AND EXISTS (SELECT 1 FROM npmi_accounts a WHERE a.account_id=npmi_totp.account_id AND a.enabled=1 AND a.credential_epoch=?)`
const consumeCode = `DELETE FROM npmi_recovery_codes WHERE account_id=? AND factor_id=? AND digest=? AND EXISTS (SELECT 1 FROM npmi_accounts a WHERE a.account_id=npmi_recovery_codes.account_id AND a.enabled=1 AND a.credential_epoch=?)`

// FactorRecord is sensitive internal state, not an account/API response.
type FactorRecord struct {
	ID       string
	Sealed   []byte
	LastStep int64
}

func validFactorID(id string) bool {
	b, e := hex.DecodeString(id)
	return e == nil && len(b) == 16 && hex.EncodeToString(b) == id
}
func oneRow(r sql.Result, e error) error {
	if e != nil {
		return e
	}
	n, e := r.RowsAffected()
	if e != nil {
		return e
	}
	if n != 1 {
		return identity.ErrFactor
	}
	return nil
}
func (s *Store) factorTx(ctx context.Context, account string, epoch int64, fn func(*sql.Tx) error) error {
	if account == "" || len(account) > 64 || epoch < 1 {
		return identity.ErrFactor
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return e
	}
	defer tx.Rollback()
	// Acquire a common write lock before establishing the SQL read snapshot.
	// Other account/policy lifecycle operations must use the same ordering.
	if _, e = tx.ExecContext(ctx, "UPDATE npmi_owner SET schema_version=schema_version WHERE singleton=1 AND node_id=? AND schema_version=?", s.node, SchemaVersion); e != nil {
		return e
	}
	if e = s.check(ctx, tx); e != nil {
		return e
	}
	if e = fn(tx); e != nil {
		return e
	}
	if e = tx.Commit(); e != nil {
		return fmt.Errorf("factor commit outcome requires reconciliation: %w", e)
	}
	return nil
}

// enableTOTP is only for an already authorized, freshly authenticated account
// after proof of possession. The enrollment proof is consumed at activation.
// Existing factors cannot be replaced through this operation. An epoch bump
// invalidates all old sessions, including concurrent login attempts.
func (s *Store) enableTOTP(ctx context.Context, account string, epoch int64, record FactorRecord, digests [][32]byte) error {
	if epoch == math.MaxInt64 || !validFactorID(record.ID) || len(record.Sealed) != 48 || record.LastStep < 0 || len(digests) < 1 || len(digests) > 20 {
		return identity.ErrFactor
	}
	seen := map[[32]byte]bool{}
	for _, d := range digests {
		if d == ([32]byte{}) || seen[d] {
			return identity.ErrFactor
		}
		seen[d] = true
	}
	return s.factorTx(ctx, account, epoch, func(tx *sql.Tx) error {
		if e := oneRow(tx.ExecContext(ctx, advanceFactorEpoch, account, epoch)); e != nil {
			return e
		}
		if _, e := tx.ExecContext(ctx, insertFactor, account, record.ID, record.Sealed, record.LastStep); e != nil {
			return e
		}
		for _, d := range digests {
			if _, e := tx.ExecContext(ctx, insertRecovery, account, record.ID, hex.EncodeToString(d[:])); e != nil {
				return e
			}
		}
		return nil
	})
}
