package routing

import (
	"context"
	"errors"
	"math"
	"os"
	"path/filepath"
	"time"
)

// reconcilePending uses the normal transaction lock only when an intent
// exists. Idle polling must not touch the database, reload NGINX, or contend
// with ordinary saves. A concurrent save may finish before the lock is taken.
func (e Engine) reconcilePending(ctx context.Context, store ActivationReader) (bool, error) {
	st, err := os.Lstat(e.Runtime.Root)
	if err != nil || !st.IsDir() || st.Mode().Perm()&0077 != 0 {
		return true, errors.New("invalid managed runtime directory")
	}
	if _, err = os.Lstat(e.path(activationJournal)); os.IsNotExist(err) {
		return false, nil
	} else if err != nil {
		return true, err
	}
	unlock, err := e.lockRoot()
	if err != nil {
		return true, err
	}
	defer unlock()
	a, err := e.readActivationIntent()
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return true, errors.Join(ErrActivationPending, err)
	}
	_, err = e.reconcileActivation(ctx, store, a, false)
	return true, err
}

// RunActivationRecovery is an internal Admin-lifecycle operation. Pass the
// node's fenced decision reader, not an operator session. The caller owns
// cancellation and must provide a prompt, nonblocking report callback.
// Recovery operates on the durable journal, not the current listener settings.
// No replay of a database write occurs, and a clean journal incurs no reload.
func (e Engine) RunActivationRecovery(ctx context.Context, store ActivationReader, interval time.Duration, report func(RecoveryState)) error {
	if store == nil || !activationNodeOK(store.ActivationNode()) || !filepath.IsAbs(e.Runtime.Root) || filepath.Clean(e.Runtime.Root) != e.Runtime.Root || !filepath.IsAbs(e.Nginx) || e.Timeout <= 0 || e.Timeout > time.Duration(math.MaxInt64/8) {
		return errors.New("invalid activation recovery engine or reader")
	}
	return runActivationRecovery(ctx, interval, 8*e.Timeout, func(attempt context.Context) RecoveryState {
		pending, err := e.reconcilePending(attempt, store)
		switch {
		case errors.Is(err, ErrActivationDatabase):
			return RecoveryDatabase
		case errors.Is(err, ErrActivationConflict):
			return RecoveryConflict
		case err != nil:
			return RecoveryPending
		case pending:
			return RecoveryReconciled
		default:
			return RecoveryIdle
		}
	}, report)
}
