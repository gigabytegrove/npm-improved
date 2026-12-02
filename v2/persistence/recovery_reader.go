package persistence

import (
	"context"
	"database/sql"
	"strings"
)

// RecoveryReader is the narrowly scoped activation decision reader. It never
// provisions, migrates, changes ownership or exposes configuration mutation.
// Construction does not require database availability: each fenced decision
// validates ownership and schema, allowing a transient outage to recover.
type RecoveryReader struct{ store *Store }

// NewRecoveryReader requires the existing, explicitly selected SQL connection
// pool and expected node identity. The caller owns the pool's lifetime.
func NewRecoveryReader(db *sql.DB, node string) (*RecoveryReader, error) {
	if db == nil || node == "" || len(node) > 64 || strings.TrimSpace(node) != node {
		return nil, ErrUninitialized
	}
	return &RecoveryReader{store: &Store{db: db, node: node}}, nil
}
func (r *RecoveryReader) ActivationNode() string {
	if r == nil || r.store == nil {
		return ""
	}
	return r.store.ActivationNode()
}
func (r *RecoveryReader) ReadActivation(ctx context.Context) (int64, []byte, error) {
	if r == nil || r.store == nil {
		return 0, nil, ErrUninitialized
	}
	return r.store.ReadActivation(ctx)
}
