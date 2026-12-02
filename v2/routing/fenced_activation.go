package routing

import (
	"context"
	"errors"
	"math"
	"time"
)

// fencedActivationStore is implemented by the request-scoped SQL adapter.
// It authorizes and holds the database writer fence while stage runs, then
// rechecks authorization before committing. Stage must not access the DB.
type fencedActivationStore interface {
	ActivateAndCommit(context.Context, int64, [32]byte, []byte, func(context.Context) error) error
}

// runFencedActivation returns whether the candidate was activated and must be
// reconciled. Once the operation starts it has a bounded lifetime independent
// of browser disconnect; an expired or failed DB transaction is not success.
func runFencedActivation(ctx context.Context, timeout time.Duration, store fencedActivationStore, expected int64, prior [32]byte, payload []byte, stage func(context.Context) error) (bool, error) {
	if ctx == nil || timeout <= 0 || timeout > time.Duration(math.MaxInt64/8) || store == nil || stage == nil {
		return false, errors.New("invalid fenced activation settings")
	}
	if err := ctx.Err(); err != nil {
		return false, err
	}
	bounded, cancel := context.WithTimeout(context.WithoutCancel(ctx), 6*timeout)
	defer cancel()
	called, staged := false, false
	var stageErr error
	err := store.ActivateAndCommit(bounded, expected, prior, payload, func(opCtx context.Context) error {
		if called {
			return errors.New("activation callback already used")
		}
		called = true
		stageErr = stage(opCtx)
		staged = stageErr == nil
		return stageErr
	})
	if !staged {
		if stageErr != nil {
			return false, stageErr
		}
		if err == nil {
			return false, errors.New("database did not activate candidate")
		}
	}
	return staged, err
}
