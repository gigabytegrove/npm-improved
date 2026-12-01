package routing

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

type countingRecoveryStore struct {
	*activationFixtureStore
	reads atomic.Int64
}

func (s *countingRecoveryStore) ReadActivation(ctx context.Context) (int64, []byte, error) {
	s.reads.Add(1)
	return s.activationFixtureStore.ReadActivation(ctx)
}

func TestAutomaticCoordinatedRecovery(t *testing.T) {
	f := newActivationFixture(t)
	s := &countingRecoveryStore{activationFixtureStore: f.db}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reports := make(chan RecoveryState, 16)
	done := make(chan error, 1)
	go func() {
		done <- f.e.RunActivationRecovery(ctx, s, 20*time.Millisecond, func(state RecoveryState) { reports <- state })
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Error(err)
			}
		case <-time.After(30 * time.Second):
			t.Error("recovery worker did not stop")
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
				t.Fatalf("recovery state %q not observed", want)
			}
		}
	}
	wait(RecoveryIdle)
	time.Sleep(80 * time.Millisecond)
	if s.reads.Load() != 0 {
		t.Fatal("idle recovery polled database")
	}
	f.db.mu.Lock()
	f.db.fault = "offline-commit"
	f.db.mu.Unlock()
	if _, err := f.save(); !errors.Is(err, ErrActivationPending) {
		t.Fatal(err)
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
		t.Fatalf("uncertain commit replayed: writes=%d", writes)
	}
	reads := s.reads.Load()
	time.Sleep(80 * time.Millisecond)
	if s.reads.Load() != reads {
		t.Fatal("clean recovery performed additional database reads")
	}
}

type authorizationFixtureStore struct {
	*activationFixtureStore
	before, commit error
}

func (s *authorizationFixtureStore) VerifyActivationAuthorization(context.Context) error {
	return s.before
}

func (s *authorizationFixtureStore) CommitActivation(ctx context.Context, rev int64, prior [32]byte, payload []byte) error {
	if s.commit != nil {
		return s.commit
	}
	return s.activationFixtureStore.CommitActivation(ctx, rev, prior, payload)
}

func TestCoordinatedServiceAuthorization(t *testing.T) {
	denied := errors.New("injected authorization denial")
	for _, tc := range []struct {
		name          string
		before, commit error
	}{{"before activation", denied, nil}, {"at commit", nil, denied}} {
		t.Run(tc.name, func(t *testing.T) {
			f := newActivationFixture(t)
			s := &authorizationFixtureStore{activationFixtureStore: f.db, before: tc.before, commit: tc.commit}
			if _, err := f.e.SaveCoordinated(context.Background(), s, 0, f.rev, f.old, f.next); !errors.Is(err, denied) {
				t.Fatalf("authorization outcome not preserved: %v", err)
			}
			f.traffic("prior")
			f.clean()
			if f.db.rev != 0 || f.db.writes != 0 {
				t.Fatal("unauthorized configuration committed")
			}
		})
	}
}
