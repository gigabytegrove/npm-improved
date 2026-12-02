package main

import (
	"context"
	"time"
)

// Session expiry is enforced on every request; maintenance merely reclaims
// bounded batches. It does not remove accounts or audit evidence.
func (r *databaseRuntime) runSessionMaintenance(ctx context.Context) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, 3*time.Second)
		if store, err := r.openStore(attempt); err == nil {
			_, _ = store.PruneSessions(attempt, time.Now(), 256)
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
