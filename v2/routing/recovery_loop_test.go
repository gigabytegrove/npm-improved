package routing

import (
	"context"
	"errors"
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

func TestActivationRecoveryLoopTransitions(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	states := []RecoveryState{RecoveryDatabase, RecoveryDatabase, RecoveryConflict, RecoveryReconciled, RecoveryIdle}
	var observed []RecoveryState
	calls := 0
	err := runActivationRecovery(ctx, time.Millisecond, 100*time.Millisecond, func(attempt context.Context) RecoveryState {
		if _, ok := attempt.Deadline(); !ok {
			t.Fatal("missing attempt deadline")
		}
		state := states[calls]
		calls++
		return state
	}, func(state RecoveryState) {
		observed = append(observed, state)
		if state == RecoveryIdle {
			cancel()
		}
	})
	want := []RecoveryState{RecoveryDatabase, RecoveryConflict, RecoveryReconciled, RecoveryIdle}
	if !errors.Is(err, context.Canceled) || calls != len(states) || !reflect.DeepEqual(observed, want) {
		t.Fatalf("calls=%d states=%v error=%v", calls, observed, err)
	}
}

func TestActivationRecoveryLoopBoundedAttempts(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	var active atomic.Int32
	var calls int
	var lastEnd time.Time
	err := runActivationRecovery(ctx, 10*time.Millisecond, 5*time.Millisecond, func(attempt context.Context) RecoveryState {
		if active.Add(1) != 1 {
			t.Fatal("overlapping recovery")
		}
		defer active.Add(-1)
		if !lastEnd.IsZero() && time.Since(lastEnd) < 10*time.Millisecond {
			t.Fatal("retry began before interval")
		}
		<-attempt.Done()
		if !errors.Is(attempt.Err(), context.DeadlineExceeded) {
			t.Fatalf("unexpected attempt termination: %v", attempt.Err())
		}
		calls++
		lastEnd = time.Now()
		if calls == 3 {
			cancel()
		}
		return RecoveryPending
	}, nil)
	if !errors.Is(err, context.Canceled) || calls != 3 || active.Load() != 0 {
		t.Fatalf("calls=%d active=%d error=%v", calls, active.Load(), err)
	}
}

func TestActivationRecoveryLoopInvalidAndCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	attempt := func(context.Context) RecoveryState {
		t.Fatal("unexpected recovery attempt")
		return RecoveryPending
	}
	if err := runActivationRecovery(ctx, time.Second, time.Second, attempt, nil); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	for _, v := range []struct {
		interval, timeout time.Duration
		attempt           func(context.Context) RecoveryState
	}{{0, time.Second, attempt}, {time.Second, 0, attempt}, {time.Second, time.Second, nil}} {
		if err := runActivationRecovery(context.Background(), v.interval, v.timeout, v.attempt, nil); err == nil {
			t.Fatal("accepted invalid recovery settings")
		}
	}
}
