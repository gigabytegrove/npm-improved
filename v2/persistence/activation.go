package persistence

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"math"
)

const activationFence = "UPDATE npmi_owner SET schema_version=schema_version WHERE singleton=1 AND node_id=? AND schema_version=?"
const activationRead = "SELECT revision,payload FROM npmi_config WHERE singleton=1"
const activationWrite = "UPDATE npmi_config SET revision=?,payload=? WHERE singleton=1 AND revision=?"

func (s *Store) ActivationNode() string {
	if s == nil {
		return ""
	}
	return s.node
}

// Take the same owner writer lock used by the factor transactions before
// establishing a snapshot. MySQL may report zero changed rows for a no-op;
// explicitly validate ownership rather than relying on that affected count.
func (s *Store) activationTx(ctx context.Context) (*sql.Tx, error) {
	if s == nil || s.db == nil || s.node == "" {
		return nil, ErrUninitialized
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	if _, err = tx.ExecContext(ctx, activationFence, s.node, SchemaVersion); err == nil {
		err = s.check(ctx, tx)
	}
	if err != nil {
		_ = tx.Rollback()
		return nil, err
	}
	return tx, nil
}
func activationSnapshot(ctx context.Context, tx *sql.Tx) (Snapshot, error) {
	var v Snapshot
	if err := tx.QueryRowContext(ctx, activationRead).Scan(&v.Revision, &v.Payload); err != nil {
		return Snapshot{}, err
	}
	if v.Revision < 0 || len(v.Payload) < 1 || len(v.Payload) > 16<<20 {
		return Snapshot{}, ErrUninitialized
	}
	return v, nil
}

// ReadActivation is a fenced decision read rather than an ordinary reporting
// snapshot. The lock waits for an in-flight config writer's commit or abort.
func (s *Store) ReadActivation(ctx context.Context) (int64, []byte, error) {
	tx, err := s.activationTx(ctx)
	if err != nil {
		return 0, nil, err
	}
	defer tx.Rollback()
	v, err := activationSnapshot(ctx, tx)
	if err != nil {
		return 0, nil, err
	}
	if err = tx.Commit(); err != nil {
		return 0, nil, err
	}
	return v.Revision, v.Payload, nil
}
func (s *Store) CommitActivation(ctx context.Context, expected int64, prior [32]byte, payload []byte) error {
	_, err := s.commitActivation(ctx, expected, &prior, payload)
	return err
}
func (s *Store) commitActivation(ctx context.Context, expected int64, prior *[32]byte, payload []byte) (int64, error) {
	return s.commitActivationChecked(ctx, expected, prior, payload, nil)
}
func (s *Store) commitActivationChecked(ctx context.Context, expected int64, prior *[32]byte, payload []byte, authorize func(context.Context, *sql.Tx) error) (int64, error) {
	return s.commitActivationWithActivation(ctx, expected, prior, payload, authorize, nil, nil)
}

// commitActivationWithActivation holds the writer fence across the authorized
// runtime callback. The callback must not perform another database operation
// on this store. Its caller owns durable traffic journaling and reconciliation.
func (s *Store) commitActivationWithActivation(ctx context.Context, expected int64, prior *[32]byte, payload []byte, authorize func(context.Context, *sql.Tx) error, activate func(context.Context) error, record func(context.Context, *sql.Tx, int64) error) (int64, error) {
	if expected < 0 || expected == math.MaxInt64 || len(payload) < 1 || len(payload) > 16<<20 || (activate != nil && authorize == nil) {
		return 0, errors.New("invalid revision, snapshot or activation authorization")
	}
	tx, err := s.activationTx(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if authorize != nil {
		if err = authorize(ctx, tx); err != nil {
			return 0, err
		}
	}
	current, err := activationSnapshot(ctx, tx)
	if err != nil {
		return 0, err
	}
	if current.Revision != expected || (prior != nil && sha256.Sum256(current.Payload) != *prior) {
		return 0, ErrConflict
	}
	if activate != nil {
		if err = ctx.Err(); err != nil {
			return 0, err
		}
		if err = activate(ctx); err != nil {
			return 0, err
		}
		// Absolute/idle expiry may occur during activation. A failed check
		// aborts the transaction and the routing journal recovers prior traffic.
		if err = authorize(ctx, tx); err != nil {
			return 0, err
		}
	}
	r, err := tx.ExecContext(ctx, activationWrite, expected+1, payload, expected)
	if err != nil {
		return 0, err
	}
	n, err := r.RowsAffected()
	if err != nil {
		return 0, err
	}
	if n != 1 {
		return 0, ErrConflict
	}
	if record != nil {
		if err = record(ctx, tx, expected+1); err != nil {
			return 0, err
		}
	}
	if err = tx.Commit(); err != nil {
		return 0, errors.New("database commit outcome requires reconciliation")
	}
	return expected + 1, nil
}
