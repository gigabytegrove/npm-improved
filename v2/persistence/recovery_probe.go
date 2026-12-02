package persistence

import (
	"context"
	"database/sql"
)

// Probe checks existing owner and configuration metadata without acquiring
// the activation writer fence or reading the configuration payload. This is
// a diagnostic only, not an authoritative activation decision or schema audit.
func (r *RecoveryReader) Probe(ctx context.Context) error {
	if r == nil || r.store == nil || r.store.db == nil {
		return ErrUninitialized
	}
	tx, err := r.store.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err = r.store.check(ctx, tx); err != nil {
		return err
	}
	var revision, size int64
	if err = tx.QueryRowContext(ctx, "SELECT revision,LENGTH(payload) FROM npmi_config WHERE singleton=1").Scan(&revision, &size); err != nil {
		return err
	}
	if revision < 0 || size < 1 || size > 16<<20 {
		return ErrUninitialized
	}
	return tx.Commit()
}
