package routing

import (
	"context"
	"errors"
	"testing"
)

type fencedLiveStore struct {
	*activationFixtureStore
	before, after error
	disconnect    context.CancelFunc
	calls         int
}

func (s *fencedLiveStore) VerifyActivationAuthorization(context.Context) error {
	return errors.New("split authorization used instead of fence")
}
func (s *fencedLiveStore) CommitActivation(context.Context, int64, [32]byte, []byte) error {
	return errors.New("unfenced commit used")
}
func (s *fencedLiveStore) ActivateAndCommit(ctx context.Context, rev int64, prior [32]byte, payload []byte, stage func(context.Context) error) error {
	s.calls++
	if s.before != nil {
		return s.before
	}
	if s.disconnect != nil {
		s.disconnect()
	}
	if err := stage(ctx); err != nil {
		return err
	}
	if s.after != nil {
		return s.after
	}
	return s.activationFixtureStore.CommitActivation(ctx, rev, prior, payload)
}

func TestFencedCoordinatedLive(t *testing.T) {
	denied := errors.New("authorization denied")
	for _, tc := range []struct {
		name, fault, traffic string
		before, after        error
		disconnect           bool
		wantRevision         int64
	}{{"normal", "", "next", nil, nil, false, 1}, {"denied before stage", "", "prior", denied, nil, false, 0}, {"denied at commit", "", "prior", nil, denied, false, 0}, {"lost reply", "lost-reply", "next", nil, nil, false, 1}, {"client disconnect", "", "next", nil, nil, true, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			f := newActivationFixture(t)
			f.db.fault = tc.fault
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			s := &fencedLiveStore{activationFixtureStore: f.db, before: tc.before, after: tc.after}
			if tc.disconnect {
				s.disconnect = cancel
			}
			result, err := f.e.SaveCoordinated(ctx, s, 0, f.rev, f.old, f.next)
			if tc.wantRevision == 1 {
				if err != nil || result.DatabaseRevision != 1 || result.EffectiveRevision == f.rev {
					t.Fatal(result, err)
				}
			} else if !errors.Is(err, denied) {
				t.Fatalf("denial lost: %v", err)
			}
			if s.calls != 1 || f.db.rev != tc.wantRevision {
				t.Fatalf("calls=%d revision=%d", s.calls, f.db.rev)
			}
			f.traffic(tc.traffic)
			f.clean()
		})
	}
}
