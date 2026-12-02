package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

const sqliteEmpty = `SELECT COUNT(*) FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*'`
const insertOwner = `INSERT INTO npmi_owner (singleton,node_id,schema_version) VALUES (1,?,?)`
const insertInitialConfig = `INSERT INTO npmi_config (singleton,revision,payload) VALUES (1,0,?)`
const insertInitialAdmin = `INSERT INTO npmi_accounts (account_id,username,role,enabled,credential_epoch,password_verifier) VALUES (?,?,'administrator',1,1,?)`
const lockLegacyOwner = `UPDATE npmi_owner SET schema_version=schema_version WHERE singleton=1 AND node_id=? AND schema_version=1`
const advanceLegacyVersion = `UPDATE npmi_owner SET schema_version=? WHERE singleton=1 AND node_id=? AND schema_version=1`

// InitialAdmin must contain the output of the approved password verifier, never
// a plaintext password. Authorization and verifier generation belong to setup.
type InitialAdmin struct {
	ID, Username     string
	PasswordVerifier []byte
}

func validSeed(node string, admin InitialAdmin, payload []byte) bool {
	return node != "" && len(node) <= 64 && strings.TrimSpace(node) == node && admin.ID != "" && len(admin.ID) <= 64 && strings.TrimSpace(admin.ID) == admin.ID && admin.Username != "" && len(admin.Username) <= 128 && strings.TrimSpace(admin.Username) == admin.Username && len(admin.PasswordVerifier) > 0 && len(admin.PasswordVerifier) <= 4096 && len(payload) > 0 && len(payload) <= 16<<20
}

// sqliteTx checks foreign-key enforcement on the same connection used for the
// transaction. It never changes a driver's connection settings silently.
func sqliteTx(ctx context.Context, db *sql.DB) (*sql.Tx, error) {
	if db == nil {
		return nil, ErrUninitialized
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	var enabled int
	if err = tx.QueryRowContext(ctx, "PRAGMA foreign_keys").Scan(&enabled); err != nil || enabled != 1 {
		_ = tx.Rollback()
		return nil, errors.New("SQLite foreign-key enforcement must be enabled on every connection")
	}
	return tx, nil
}

// ProvisionSQLite is an explicit setup operation on a completely empty SQLite
// database. Ordinary opens never invoke it. DDL and seed data commit together;
// neither an existing database nor a failed partial setup is overwritten.
func ProvisionSQLite(ctx context.Context, db *sql.DB, node string, admin InitialAdmin, payload []byte) (*Store, error) {
	if !validSeed(node, admin, payload) {
		return nil, errors.New("invalid initial node, administrator or configuration")
	}
	tx, err := sqliteTx(ctx, db)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var objects int
	if err = tx.QueryRowContext(ctx, sqliteEmpty).Scan(&objects); err != nil {
		return nil, err
	}
	if objects != 0 {
		return nil, errors.New("provisioning requires an empty database")
	}
	ddl, err := DDL(SQLite)
	if err != nil {
		return nil, err
	}
	for _, statement := range ddl {
		if _, err = tx.ExecContext(ctx, statement); err != nil {
			return nil, err
		}
	}
	if _, err = tx.ExecContext(ctx, insertOwner, node, SchemaVersion); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, insertInitialConfig, payload); err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, insertInitialAdmin, admin.ID, admin.Username, admin.PasswordVerifier); err != nil {
		return nil, err
	}
	s := &Store{db: db, node: node}
	if err = s.check(ctx, tx); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("setup commit outcome requires reconciliation: %w", err)
	}
	return s, nil
}

// MigrateSQLiteV1 upgrades the unreleased v1 development schema only. It is
// not a legacy NPMi import and must not be invoked on a production 1.x database.
// Existing accounts, sessions and configuration are preserved; factor policy
// remains off. An unexpected table or SQL failure rolls back the entire upgrade.
func MigrateSQLiteV1(ctx context.Context, db *sql.DB, node string) error {
	if node == "" || len(node) > 64 {
		return ErrOwnership
	}
	tx, err := sqliteTx(ctx, db)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var owner string
	var version int
	if err = tx.QueryRowContext(ctx, "SELECT node_id,schema_version FROM npmi_owner WHERE singleton=1").Scan(&owner, &version); err != nil {
		return ErrUninitialized
	}
	if owner != node {
		return ErrOwnership
	}
	if version != 1 {
		return ErrUninitialized
	}
	if err = oneRow(tx.ExecContext(ctx, lockLegacyOwner, node)); err != nil {
		return err
	}
	// Check that the original schema can be queried before creating new tables.
	for _, q := range []string{
		"SELECT revision,payload FROM npmi_config WHERE singleton=1",
		"SELECT account_id,username,role,enabled,credential_epoch,password_verifier FROM npmi_accounts LIMIT 0",
		"SELECT token_hash,account_id,credential_epoch,csrf_hash,issued_at,last_seen,idle_until,expires_at,elevation_scope,elevated_until FROM npmi_sessions LIMIT 0",
	} {
		rows, e := tx.QueryContext(ctx, q)
		if e != nil {
			return e
		}
		if e = rows.Close(); e != nil {
			return e
		}
	}
	var count int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM npmi_config WHERE singleton=1").Scan(&count); err != nil || count != 1 {
		return ErrUninitialized
	}
	for _, statement := range append(factorDDL("BLOB", "INTEGER", ""), auditDDL("INTEGER", "")) {
		if _, err = tx.ExecContext(ctx, statement); err != nil {
			return err
		}
	}
	if err = oneRow(tx.ExecContext(ctx, advanceLegacyVersion, SchemaVersion, node)); err != nil {
		return err
	}
	if err = (&Store{db: db, node: node}).check(ctx, tx); err != nil {
		return err
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("migration commit outcome requires reconciliation: %w", err)
	}
	return nil
}
