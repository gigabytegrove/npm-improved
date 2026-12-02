package routing

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
)

// startupSelection is made while holding the runtime transaction lock. The
// durable coordinated intent, when present, is the conservative source of the
// prior generation even if the separate rollback file was already removed.
// Database reconciliation after startup determines the authoritative outcome.
type startupSelection struct {
	config  []byte
	journal bool
	restore bool
	intent  *activationIntent
}

func (e Engine) selectStartup(ctx context.Context) (startupSelection, error) {
	var result startupSelection
	active, activeErr := readRegular(e.path("active.conf"))
	if activeErr != nil && !os.IsNotExist(activeErr) {
		return result, activeErr
	}
	rollback, rollbackErr := readRegular(e.path("rollback.conf"))
	if rollbackErr != nil && !os.IsNotExist(rollbackErr) {
		return result, rollbackErr
	}
	intent, intentErr := e.readActivationIntent()
	switch {
	case intentErr == nil:
		if activeErr == nil && !bytes.Equal(active, intent.prior) && !bytes.Equal(active, intent.next) {
			return result, errors.Join(ErrActivationPending, ErrActivationConflict)
		}
		if rollbackErr == nil && !bytes.Equal(rollback, intent.prior) {
			return result, errors.Join(ErrActivationPending, ErrActivationConflict)
		}
		result = startupSelection{config: intent.prior, journal: rollbackErr == nil, restore: !bytes.Equal(active, intent.prior), intent: &intent}
	case !os.IsNotExist(intentErr):
		return result, errors.Join(ErrActivationPending, intentErr)
	case rollbackErr == nil:
		result = startupSelection{config: rollback, journal: true, restore: !bytes.Equal(active, rollback)}
	default:
		if activeErr != nil {
			return result, activeErr
		}
		result = startupSelection{config: active}
	}
	if _, err := revision(result.config); err != nil {
		return startupSelection{}, fmt.Errorf("invalid managed startup configuration: %w", err)
	}
	// Test the exact selected bytes. In particular, the coordinated prior
	// generation may exist only inside activation.intent, not as a .conf file.
	if err := e.validateActivationCandidate(ctx, result.config); err != nil {
		return startupSelection{}, fmt.Errorf("last known configuration failed validation: %w", err)
	}
	return result, nil
}

// confirmStartupIntent detects unexpected journal replacement or appearance.
// Never remove the DB intent here: only a fenced database decision may do so.
func (e Engine) confirmStartupIntent(expected *activationIntent) error {
	actual, err := e.readActivationIntent()
	if expected == nil {
		if os.IsNotExist(err) {
			return nil
		}
		return ErrActivationPending
	}
	if err != nil || actual.header != expected.header || !bytes.Equal(actual.prior, expected.prior) || !bytes.Equal(actual.next, expected.next) {
		return errors.Join(ErrActivationPending, ErrActivationConflict)
	}
	return nil
}
