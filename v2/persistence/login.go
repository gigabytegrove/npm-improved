package persistence

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gigabytegrove/npm-improved/v2/identity"
)

const loginAccount = `SELECT account_id,username,role,enabled,credential_epoch,CASE WHEN LENGTH(password_verifier)<=256 THEN password_verifier ELSE NULL END FROM npmi_accounts WHERE username=?`

// Authenticate verifies an individual local password and every applicable
// factor. The expensive KDF is outside the SQL transaction, but the subsequent
// factor check and session insertion recheck role and credential epoch.
func (s *Store) Authenticate(ctx context.Context, vault *identity.FactorVault, username string, password []byte, method, code string) (identity.Account, error) {
	var a identity.Account
	if s == nil || s.db == nil {
		return a, ErrUninitialized
	}
	if username == "" || len(username) > 128 || !utf8.ValidString(username) || strings.TrimSpace(username) != username || strings.ContainsAny(username, "\x00\r\n") {
		return a, identity.ErrDenied
	}
	if len(password) > identity.MaxPasswordBytes || len(code) > 128 || (method != "" && method != "totp" && method != "recovery") {
		return a, identity.ErrDenied
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return a, err
	}
	defer tx.Rollback()
	if err = s.check(ctx, tx); err != nil {
		return a, err
	}
	var storedName, role string
	var enabled int
	var verifier []byte
	err = tx.QueryRowContext(ctx, loginAccount, username).Scan(&a.ID, &storedName, &role, &enabled, &a.Epoch, &verifier)
	defer clear(verifier)
	found := err == nil
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return identity.Account{}, err
	}
	if err = tx.Commit(); err != nil {
		return identity.Account{}, err
	}
	match := identity.VerifyPassword(password, verifier)
	a.NodeID, a.Role, a.Enabled = s.node, identity.Role(role), enabled == 1
	if !found || !match || storedName != username || !a.Enabled || !identity.ValidRole(a.Role) || a.ID == "" || a.Epoch < 1 {
		return identity.Account{}, identity.ErrDenied
	}
	if err = ctx.Err(); err != nil {
		return identity.Account{}, err
	}
	if err = s.VerifySecondFactor(ctx, vault, a, method, code, time.Now()); err != nil {
		return identity.Account{}, err
	}
	return a, nil
}
