package routing

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// Deliberately does not expose CommitActivation.
type recoveryDecisionFixture struct {
	store *activationFixtureStore
	reads atomic.Int64
}

func (r *recoveryDecisionFixture) ActivationNode() string { return r.store.ActivationNode() }
func (r *recoveryDecisionFixture) ReadActivation(ctx context.Context) (int64, []byte, error) {
	r.reads.Add(1)
	return r.store.ReadActivation(ctx)
}

func TestReadOnlyRecoveryLive(t *testing.T) {
	f := newActivationFixture(t)
	r := &recoveryDecisionFixture{store: f.db}
	f.db.mu.Lock()
	f.db.fault = "offline-commit"
	f.db.mu.Unlock()
	if _, err := f.save(); !errors.Is(err, ErrActivationPending) {
		t.Fatal(err)
	}
	f.traffic("prior")
	// Recovery does not require current HTTP, HTTPS or stream listener settings.
	e := Engine{Runtime: Runtime{Root: f.e.Runtime.Root}, Nginx: f.e.Nginx, Timeout: f.e.Timeout}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reports := make(chan RecoveryState, 16)
	done := make(chan error, 1)
	go func() {
		done <- e.RunActivationRecovery(ctx, r, 20*time.Millisecond, func(state RecoveryState) { reports <- state })
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Error(err)
			}
		case <-time.After(30 * time.Second):
			t.Error("recovery did not stop")
		}
	})
	wait := func(want RecoveryState) {
		t.Helper()
		timeout := time.NewTimer(15 * time.Second)
		defer timeout.Stop()
		for {
			select {
			case got := <-reports:
				if got == want {
					return
				}
			case <-timeout.C:
				t.Fatalf("state %s not observed", want)
			}
		}
	}
	wait(RecoveryDatabase)
	f.traffic("prior")
	f.db.mu.Lock()
	f.db.offline = false
	f.db.mu.Unlock()
	wait(RecoveryReconciled)
	wait(RecoveryIdle)
	f.traffic("next")
	f.clean()
	f.db.mu.Lock()
	writes := f.db.writes
	f.db.mu.Unlock()
	if writes != 1 {
		t.Fatalf("database commit replayed %d", writes)
	}
	reads := r.reads.Load()
	time.Sleep(80 * time.Millisecond)
	if r.reads.Load() != reads {
		t.Fatal("idle recovery read database")
	}
}
