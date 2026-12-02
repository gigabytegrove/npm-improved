package persistence

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

const lockAuditLegacyOwner = `UPDATE npmi_owner SET schema_version=schema_version WHERE singleton=1 AND node_id=? AND schema_version=2`
const advanceAuditLegacyVersion = `UPDATE npmi_owner SET schema_version=? WHERE singleton=1 AND node_id=? AND schema_version=2`

// MigrateSQLiteV2 adds the local audit table to the unreleased development
// schema. Invoke only in an explicit offline development migration workflow
// after resolving all activation intents. Ordinary runtime opens never call it.
func MigrateSQLiteV2(ctx context.Context, db *sql.DB, node string) error {
	if node == "" || len(node) > 64 || strings.TrimSpace(node) != node {
		return ErrOwnership
	}
	tx, err := sqliteTx(ctx, db)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, lockAuditLegacyOwner, node); err != nil {
		return err
	}
	var owner string
	var version int
	if err = tx.QueryRowContext(ctx, "SELECT node_id,schema_version FROM npmi_owner WHERE singleton=1").Scan(&owner, &version); err != nil {
		return ErrUninitialized
	}
	if owner != node {
		return ErrOwnership
	}
	if version != 2 {
		return ErrUninitialized
	}
	var rev, size int64
	if err = tx.QueryRowContext(ctx, "SELECT revision,LENGTH(payload) FROM npmi_config WHERE singleton=1").Scan(&rev, &size); err != nil || rev < 0 || size < 1 || size > 16<<20 {
		return ErrUninitialized
	}
	// Validate the expected development tables before changing schema version.
	for _, q := range []string{
		"SELECT account_id,username,role,enabled,credential_epoch,password_verifier FROM npmi_accounts LIMIT 0",
		"SELECT token_hash,account_id,credential_epoch,csrf_hash,issued_at,last_seen,idle_until,expires_at,elevation_scope,elevated_until FROM npmi_sessions LIMIT 0",
		"SELECT account_id,factor_id,sealed_secret,last_step FROM npmi_totp LIMIT 0",
		"SELECT account_id,factor_id,digest FROM npmi_recovery_codes LIMIT 0",
		"SELECT scope FROM npmi_factor_policy LIMIT 0",
	} {
		rows, err := tx.QueryContext(ctx, q)
		if err != nil {
			return err
		}
		if err = rows.Close(); err != nil {
			return err
		}
	}
	if _, err = tx.ExecContext(ctx, auditDDL("INTEGER", "")); err != nil {
		return err
	}
	if err = oneRow(tx.ExecContext(ctx, advanceAuditLegacyVersion, SchemaVersion, node)); err != nil {
		return err
	}
	if err = (&Store{db: db, node: node}).check(ctx, tx); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("audit migration commit outcome requires reconciliation: %w", err)
	}
	return nil
}
