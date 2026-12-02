package routing

import (
	"context"
	"errors"
	"testing"
	"time"
)

type fencedActivationFunc func(context.Context, int64, [32]byte, []byte, func(context.Context) error) error

func (f fencedActivationFunc) ActivateAndCommit(ctx context.Context, rev int64, digest [32]byte, payload []byte, stage func(context.Context) error) error {
	return f(ctx, rev, digest, payload, stage)
}

func TestFencedActivationDispatch(t *testing.T) {
	denied := errors.New("denied")
	stageFailure := errors.New("stage failed")
	for _, tc := range []struct {
		name       string
		invoke     bool
		stageErr   error
		commitErr  error
		wantStaged bool
		wantErr    error
	}{{"success", true, nil, nil, true, nil}, {"denied before activation", false, nil, denied, false, denied}, {"failed activation", true, stageFailure, nil, false, stageFailure}, {"commit denied after activation", true, nil, denied, true, denied}} {
		t.Run(tc.name, func(t *testing.T) {
			requestCtx, disconnect := context.WithCancel(context.Background())
			defer disconnect()
			var calls int
			store := fencedActivationFunc(func(ctx context.Context, rev int64, digest [32]byte, payload []byte, stage func(context.Context) error) error {
				disconnect()
				if ctx.Err() != nil {
					t.Fatal("browser disconnect canceled accepted operation")
				}
				if deadline, ok := ctx.Deadline(); !ok || time.Until(deadline) > 6*time.Second {
					t.Fatal("operation not bounded")
				}
				if rev != 5 || digest != [32]byte{1} || string(payload) != "next" {
					t.Fatal("database decision inputs changed")
				}
				if tc.invoke {
					if err := stage(ctx); err != nil {
						return err
					}
					if err := stage(ctx); err == nil {
						t.Fatal("repeated activation callback permitted")
					}
				}
				return tc.commitErr
			})
			staged, err := runFencedActivation(requestCtx, time.Second, store, 5, [32]byte{1}, []byte("next"), func(ctx context.Context) error {
				calls++
				if ctx.Err() != nil {
					t.Fatal(ctx.Err())
				}
				return tc.stageErr
			})
			wantCalls := 0
			if tc.invoke {
				wantCalls = 1
			}
			if staged != tc.wantStaged || !errors.Is(err, tc.wantErr) || calls != wantCalls {
				t.Fatalf("staged=%t err=%v calls=%d", staged, err, calls)
			}
		})
	}
}

func TestFencedActivationCanceledOrMissingStage(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	store := fencedActivationFunc(func(context.Context, int64, [32]byte, []byte, func(context.Context) error) error {
		t.Fatal("canceled operation reached database")
		return nil
	})
	stage := func(context.Context) error { t.Fatal("unexpected activation"); return nil }
	if staged, err := runFencedActivation(ctx, time.Second, store, 0, [32]byte{}, nil, stage); staged || !errors.Is(err, context.Canceled) {
		t.Fatal(staged, err)
	}
	store = fencedActivationFunc(func(context.Context, int64, [32]byte, []byte, func(context.Context) error) error { return nil })
	if staged, err := runFencedActivation(context.Background(), time.Second, store, 0, [32]byte{}, nil, stage); staged || err == nil {
		t.Fatal("missing stage treated as success", staged, err)
	}
}
