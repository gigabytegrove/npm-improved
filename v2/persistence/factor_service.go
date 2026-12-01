package persistence

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"errors"
	"math"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
)

var ErrEnrollmentRequired = errors.New("second factor enrollment required")
var ErrPolicyConflict = errors.New("second factor policy prevents this operation")

const factorStateQuery = `SELECT a.role, CASE WHEN EXISTS (SELECT 1 FROM npmi_factor_policy p WHERE p.scope='all' OR p.scope=a.role) THEN 1 ELSE 0 END, t.factor_id,t.sealed_secret,t.last_step FROM npmi_accounts a LEFT JOIN npmi_totp t ON t.account_id=a.account_id WHERE a.account_id=? AND a.enabled=1 AND a.credential_epoch=?`
const removeFactor = `DELETE FROM npmi_totp WHERE account_id=? AND factor_id=?`
const removeRecovery = `DELETE FROM npmi_recovery_codes WHERE account_id=? AND factor_id=?`
const enrolledAdmins = `SELECT COUNT(*) FROM npmi_accounts a JOIN npmi_totp t ON t.account_id=a.account_id WHERE a.enabled=1 AND a.role='administrator'`
const addPolicy = `INSERT INTO npmi_factor_policy (scope) VALUES (?)`
const deletePolicy = `DELETE FROM npmi_factor_policy WHERE scope=?`
const policyEpoch = `UPDATE npmi_accounts SET credential_epoch=credential_epoch+1 WHERE (?='all' OR role=?)`
const maxPolicyEpoch = `SELECT COUNT(*) FROM npmi_accounts WHERE (?='all' OR role=?) AND credential_epoch>=?`

// factorState must be read under the node-wide factor transaction lock.
func factorState(ctx context.Context, tx *sql.Tx, account string, epoch int64) (identity.Role, bool, *FactorRecord, error) {
	var role string
	var required int
	var id sql.NullString
	var step sql.NullInt64
	var sealed []byte
	e := tx.QueryRowContext(ctx, factorStateQuery, account, epoch).Scan(&role, &required, &id, &sealed, &step)
	if errors.Is(e, sql.ErrNoRows) {
		return "", false, nil, identity.ErrFactor
	}
	if e != nil {
		return "", false, nil, e
	}
	r := identity.Role(role)
	if !identity.ValidRole(r) || (required != 0 && required != 1) {
		return "", false, nil, identity.ErrFactor
	}
	if !id.Valid {
		if step.Valid || sealed != nil {
			return "", false, nil, identity.ErrFactor
		}
		return r, required == 1, nil, nil
	}
	if !validFactorID(id.String) || !step.Valid || step.Int64 < 0 || len(sealed) != 48 {
		return "", false, nil, identity.ErrFactor
	}
	return r, required == 1, &FactorRecord{ID: id.String, Sealed: sealed, LastStep: step.Int64}, nil
}

// VerifySecondFactor is invoked only after password verification, for the same
// account/epoch. It resolves policy and factor state in one transaction, then
// consumes a valid factor before returning. The subsequent session insertion
// must still check the current account epoch and role (IssueSession does).
// An unenrolled required account cannot authenticate here; enrollment-only
// access must be implemented separately without granting a normal session.
func (s *Store) VerifySecondFactor(ctx context.Context, vault *identity.FactorVault, account identity.Account, method, code string, now time.Time) error {
	if account.NodeID != s.node || !account.Enabled || !identity.ValidRole(account.Role) {
		return identity.ErrFactor
	}
	return s.factorTx(ctx, account.ID, account.Epoch, func(tx *sql.Tx) error {
		role, required, record, e := factorState(ctx, tx, account.ID, account.Epoch)
		if e != nil {
			return e
		}
		if role != account.Role {
			return identity.ErrFactor
		}
		if record == nil {
			if required {
				return ErrEnrollmentRequired
			}
			if method != "" || code != "" {
				return identity.ErrFactor
			}
			return nil
		}
		switch method {
		case "totp":
			secret, e := vault.Open(s.node, account.ID, record.ID, record.Sealed)
			if e != nil {
				return e
			}
			defer clear(secret)
			step, e := identity.MatchTOTP(secret, code, now, record.LastStep)
			if e != nil {
				return e
			}
			return oneRow(tx.ExecContext(ctx, consumeStep, step, account.ID, record.ID, step, account.Epoch))
		case "recovery":
			d, e := identity.RecoveryDigest(code)
			if e != nil {
				return e
			}
			return oneRow(tx.ExecContext(ctx, consumeCode, account.ID, record.ID, hex.EncodeToString(d[:]), account.Epoch))
		default:
			return identity.ErrFactor
		}
	})
}

// ConfirmEnrollment accepts only a server-held pending secret and factor ID
// belonging to the freshly authenticated account. It does not issue a session.
// The caller must protect and expire the pending enrollment challenge.
func (s *Store) ConfirmEnrollment(ctx context.Context, vault *identity.FactorVault, account string, epoch int64, id string, secret []byte, code string, now time.Time, count int) ([]string, error) {
	step, e := identity.MatchTOTP(secret, code, now, -1)
	if e != nil {
		return nil, e
	}
	sealed, e := vault.Seal(s.node, account, id, secret)
	if e != nil {
		return nil, e
	}
	codes, digests, e := identity.NewRecoveryCodes(count)
	if e != nil {
		return nil, e
	}
	if e = s.enableTOTP(ctx, account, epoch, FactorRecord{ID: id, Sealed: sealed, LastStep: step}, digests); e != nil {
		return nil, e
	}
	return codes, nil
}

// DisableTOTP requires recent authorized password and factor verification.
// A required factor cannot be disabled through this operation.
func (s *Store) DisableTOTP(ctx context.Context, account string, epoch int64) error {
	if epoch == math.MaxInt64 {
		return identity.ErrFactor
	}
	return s.factorTx(ctx, account, epoch, func(tx *sql.Tx) error {
		_, required, r, e := factorState(ctx, tx, account, epoch)
		if e != nil {
			return e
		}
		if required {
			return ErrPolicyConflict
		}
		if r == nil {
			return identity.ErrFactor
		}
		if e = oneRow(tx.ExecContext(ctx, advanceFactorEpoch, account, epoch)); e != nil {
			return e
		}
		return oneRow(tx.ExecContext(ctx, removeFactor, account, r.ID))
	})
}

// ReplaceTOTP requires the same recent authorization as DisableTOTP and proof
// of possession of the new, server-held enrollment challenge. The old factor
// and recovery codes are removed only in the transaction publishing the new one.
func (s *Store) ReplaceTOTP(ctx context.Context, vault *identity.FactorVault, account string, epoch int64, id string, secret []byte, code string, now time.Time, count int) ([]string, error) {
	if epoch == math.MaxInt64 || !validFactorID(id) {
		return nil, identity.ErrFactor
	}
	step, e := identity.MatchTOTP(secret, code, now, -1)
	if e != nil {
		return nil, e
	}
	sealed, e := vault.Seal(s.node, account, id, secret)
	if e != nil {
		return nil, e
	}
	codes, digests, e := identity.NewRecoveryCodes(count)
	if e != nil {
		return nil, e
	}
	e = s.factorTx(ctx, account, epoch, func(tx *sql.Tx) error {
		_, _, r, e := factorState(ctx, tx, account, epoch)
		if e != nil {
			return e
		}
		if r == nil || r.ID == id {
			return identity.ErrFactor
		}
		old, e := vault.Open(s.node, account, r.ID, r.Sealed)
		if e != nil {
			return e
		}
		defer clear(old)
		if subtle.ConstantTimeCompare(old, secret) == 1 {
			return identity.ErrFactor
		}
		if e = oneRow(tx.ExecContext(ctx, advanceFactorEpoch, account, epoch)); e != nil {
			return e
		}
		if e = oneRow(tx.ExecContext(ctx, removeFactor, account, r.ID)); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, insertFactor, account, id, sealed, step); e != nil {
			return e
		}
		for _, d := range digests {
			if _, e = tx.ExecContext(ctx, insertRecovery, account, id, hex.EncodeToString(d[:])); e != nil {
				return e
			}
		}
		return nil
	})
	if e != nil {
		return nil, e
	}
	return codes, nil
}

// RotateRecoveryCodes requires recent password and factor verification.
func (s *Store) RotateRecoveryCodes(ctx context.Context, account string, epoch int64, count int) ([]string, error) {
	if epoch == math.MaxInt64 {
		return nil, identity.ErrFactor
	}
	codes, digests, e := identity.NewRecoveryCodes(count)
	if e != nil {
		return nil, e
	}
	e = s.factorTx(ctx, account, epoch, func(tx *sql.Tx) error {
		_, _, r, e := factorState(ctx, tx, account, epoch)
		if e != nil {
			return e
		}
		if r == nil {
			return identity.ErrFactor
		}
		if e = oneRow(tx.ExecContext(ctx, advanceFactorEpoch, account, epoch)); e != nil {
			return e
		}
		if _, e = tx.ExecContext(ctx, removeRecovery, account, r.ID); e != nil {
			return e
		}
		for _, d := range digests {
			if _, e = tx.ExecContext(ctx, insertRecovery, account, r.ID, hex.EncodeToString(d[:])); e != nil {
				return e
			}
		}
		return nil
	})
	if e != nil {
		return nil, e
	}
	return codes, nil
}

// SetFactorPolicy is a protected operation, not an HTTP endpoint. Caller must
// require Administrator, scoped elevation, explicit confirmation and a guided
// enrollment workflow for affected unenrolled users. No rows means off.
func (s *Store) SetFactorPolicy(ctx context.Context, actor identity.Account, scope string, required bool) error {
	if actor.NodeID != s.node || actor.Role != identity.Administrator || !actor.Enabled || (scope != "all" && !identity.ValidRole(identity.Role(scope))) {
		return identity.ErrFactor
	}
	return s.factorTx(ctx, actor.ID, actor.Epoch, func(tx *sql.Tx) error {
		role, _, _, e := factorState(ctx, tx, actor.ID, actor.Epoch)
		if e != nil {
			return e
		}
		if role != identity.Administrator {
			return identity.ErrFactor
		}
		var existing int
		if e = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM npmi_factor_policy WHERE scope=?", scope).Scan(&existing); e != nil {
			return e
		}
		if (existing == 1) == required {
			return nil
		}
		if required && (scope == "all" || scope == string(identity.Administrator)) {
			var count int
			if e = tx.QueryRowContext(ctx, enrolledAdmins).Scan(&count); e != nil {
				return e
			}
			if count == 0 {
				return ErrPolicyConflict
			}
		}
		var over int
		if e = tx.QueryRowContext(ctx, maxPolicyEpoch, scope, scope, int64(math.MaxInt64)).Scan(&over); e != nil {
			return e
		}
		if over != 0 {
			return identity.ErrFactor
		}
		if required {
			_, e = tx.ExecContext(ctx, addPolicy, scope)
		} else {
			e = oneRow(tx.ExecContext(ctx, deletePolicy, scope))
		}
		if e != nil {
			return e
		}
		_, e = tx.ExecContext(ctx, policyEpoch, scope, scope)
		return e
	})
}
