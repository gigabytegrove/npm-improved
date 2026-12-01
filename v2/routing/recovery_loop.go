package routing

import (
	"context"
	"errors"
	"time"
)

// RecoveryState is safe to report without exposing database or configuration
// contents. Idle means no activation intent was observed, not traffic health.
type RecoveryState string

const (
	RecoveryIdle       RecoveryState = "idle"
	RecoveryReconciled RecoveryState = "reconciled"
	RecoveryPending    RecoveryState = "pending"
	RecoveryDatabase   RecoveryState = "database_unavailable"
	RecoveryConflict   RecoveryState = "configuration_conflict"
)

// runActivationRecovery performs one immediate attempt, then waits after each
// completed attempt. There are no overlapping attempts or unbounded retry
// queues. The owner supplies the retry interval and attempt deadline.
func runActivationRecovery(ctx context.Context, interval, timeout time.Duration, attempt func(context.Context) RecoveryState, report func(RecoveryState)) error {
	if ctx == nil || interval <= 0 || timeout <= 0 || attempt == nil {
		return errors.New("invalid activation recovery settings")
	}
	var previous RecoveryState
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		bounded, cancel := context.WithTimeout(ctx, timeout)
		state := attempt(bounded)
		cancel()
		if state != previous {
			previous = state
			if report != nil {
				report(state)
			}
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
