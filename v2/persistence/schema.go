// Package persistence defines the portable SQL ownership and revision boundary.
// A qualified, explicitly approved database driver must supply the *sql.DB.
package persistence

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

type Dialect string

const (
	SQLite  Dialect = "sqlite"
	MySQL   Dialect = "mysql"
	MariaDB Dialect = "mariadb"
)
const SchemaVersion = 2

var ErrOwnership = errors.New("database belongs to another node")
var ErrConflict = errors.New("stale configuration revision")
var ErrUninitialized = errors.New("database not initialized or incompatible")

// DDL is intentionally explicit. It is not executed on ordinary open, failure,
// or reconnect. External-engine DDL can auto-commit; provisioning must be an
// explicitly authorized operation with partial-initialization recovery.
func DDL(d Dialect) ([]string, error) {
	switch d {
	case SQLite, MySQL, MariaDB:
	default:
		return nil, errors.New("unsupported SQL dialect")
	}
	blob := "BLOB"
	num := "INTEGER"
	suffix := ""
	if d != SQLite {
		blob = "LONGBLOB"
		num = "BIGINT"
		suffix = " ENGINE=InnoDB"
	}
	return append([]string{
		"CREATE TABLE npmi_owner (singleton INTEGER NOT NULL PRIMARY KEY CHECK (singleton = 1), node_id VARCHAR(64) NOT NULL, schema_version INTEGER NOT NULL)" + suffix,
		"CREATE TABLE npmi_config (singleton INTEGER NOT NULL PRIMARY KEY CHECK (singleton = 1), revision " + num + " NOT NULL CHECK (revision >= 0), payload " + blob + " NOT NULL)" + suffix,
		"CREATE TABLE npmi_accounts (account_id VARCHAR(64) NOT NULL PRIMARY KEY, username VARCHAR(128) NOT NULL UNIQUE, role VARCHAR(16) NOT NULL CHECK (role IN ('administrator','operator','viewer')), enabled INTEGER NOT NULL CHECK (enabled IN (0,1)), credential_epoch " + num + " NOT NULL CHECK (credential_epoch > 0), password_verifier " + blob + " NOT NULL)" + suffix,
		"CREATE TABLE npmi_sessions (token_hash CHAR(64) NOT NULL PRIMARY KEY, account_id VARCHAR(64) NOT NULL, credential_epoch " + num + " NOT NULL, csrf_hash CHAR(64) NOT NULL, issued_at " + num + " NOT NULL, last_seen " + num + " NOT NULL, idle_until " + num + " NOT NULL, expires_at " + num + " NOT NULL, elevation_scope VARCHAR(32) NOT NULL, elevated_until " + num + " NOT NULL, FOREIGN KEY (account_id) REFERENCES npmi_accounts(account_id) ON DELETE CASCADE)" + suffix,
	}, factorDDL(blob, num, suffix)...), nil
}

type Store struct {
	db   *sql.DB
	node string
}

// OpenExisting never creates tables, adopts another identity, or falls back.
func OpenExisting(ctx context.Context, db *sql.DB, node string) (*Store, error) {
	if db == nil || node == "" || len(node) > 64 {
		return nil, ErrUninitialized
	}
	s := &Store{db: db, node: node}
	if err := s.check(ctx, db); err != nil {
		return nil, err
	}
	return s, nil
}

type querier interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *Store) check(ctx context.Context, q querier) error {
	var node string
	var version int
	if err := q.QueryRowContext(ctx, "SELECT node_id, schema_version FROM npmi_owner WHERE singleton = 1").Scan(&node, &version); err != nil {
		return fmt.Errorf("%w: owner record unavailable", ErrUninitialized)
	}
	if node != s.node {
		return ErrOwnership
	}
	if version != SchemaVersion {
		return ErrUninitialized
	}
	return nil
}

type Snapshot struct {
	Revision int64
	Payload  []byte
}

func (s *Store) Read(ctx context.Context) (Snapshot, error) {
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return Snapshot{}, e
	}
	defer tx.Rollback()
	if e = s.check(ctx, tx); e != nil {
		return Snapshot{}, e
	}
	var v Snapshot
	if e = tx.QueryRowContext(ctx, "SELECT revision,payload FROM npmi_config WHERE singleton = 1").Scan(&v.Revision, &v.Payload); e != nil {
		return Snapshot{}, e
	}
	if e = tx.Commit(); e != nil {
		return Snapshot{}, e
	}
	return v, nil
}

// CompareAndSwap is only a durable SQL primitive. Do not call it directly from
// an administrative save until database/NGINX activation coordination exists.
func (s *Store) CompareAndSwap(ctx context.Context, expected int64, payload []byte) (int64, error) {
	if expected < 0 || expected == int64(^uint64(0)>>1) || len(payload) == 0 || len(payload) > 16<<20 {
		return 0, errors.New("invalid revision or snapshot size")
	}
	tx, e := s.db.BeginTx(ctx, nil)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback()
	if e = s.check(ctx, tx); e != nil {
		return 0, e
	}
	res, e := tx.ExecContext(ctx, "UPDATE npmi_config SET revision = ?, payload = ? WHERE singleton = 1 AND revision = ?", expected+1, payload, expected)
	if e != nil {
		return 0, e
	}
	n, e := res.RowsAffected()
	if e != nil {
		return 0, e
	}
	if n != 1 {
		return 0, ErrConflict
	}
	if e = tx.Commit(); e != nil {
		return 0, fmt.Errorf("database commit outcome requires reconciliation: %w", e)
	}
	return expected + 1, nil
}
