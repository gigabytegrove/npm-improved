package routing

import (
	"context"
	"errors"
	"math"
	"strconv"

	"github.com/gigabytegrove/npm-improved/v2/health"
)

// targetForBinding builds the probe and effective eligibility from a validated
// pool binding. Derived exclusion remains separate from operator disablement.
func targetForBinding(pool *Pool, proxy *Proxy, b HealthBinding) (health.Target, error) {
	member := pool.Backends[b.Backend]
	eligible := len(pool.Backends) > 1 && !member.Disabled
	state := health.Eligible
	if member.healthExcluded && !eligible {
		return health.Target{}, errors.New("invalid derived health exclusion")
	}
	if member.Disabled || member.healthExcluded {
		state = health.Excluded
	}
	target := health.Target{ID: b.ID, Address: member.Address, Port: member.Port, Path: b.Path, Interval: b.Interval, Timeout: b.Timeout, Failures: b.Failures, Recoveries: b.Recoveries, Disabled: member.Disabled, ManageEligibility: eligible, Effective: state}
	if err := configureProbe(&target, proxy); err != nil {
		return health.Target{}, err
	}
	return target, nil
}

// carryHealthExclusions retains only exclusions of identical, still eligible
// probe targets with the same stable ID. Binding indexes may move when objects
// are reordered; the caller's stable identity mapping must remain authoritative.
// A newly configured or operator-disabled backend inherits no stale observation.
func carryHealthExclusions(previous *Config, previousBindings map[string]HealthBinding, candidate *Config, bindings []HealthBinding) (map[string]bool, error) {
	if err := rejectDerivedHealth(*candidate); err != nil {
		return nil, err
	}
	out := make(map[string]bool)
	for _, nextBinding := range bindings {
		nextPool, nextProxy, _, err := boundPool(candidate, nextBinding)
		if err != nil {
			return nil, err
		}
		priorBinding, ok := previousBindings[nextBinding.ID]
		if !ok {
			continue
		}
		priorPool, priorProxy, _, err := boundPool(previous, priorBinding)
		if err != nil {
			return nil, err
		}
		if !priorPool.Backends[priorBinding.Backend].healthExcluded {
			continue
		}
		prior, err := targetForBinding(priorPool, priorProxy, priorBinding)
		if err != nil {
			return nil, err
		}
		next, err := targetForBinding(nextPool, nextProxy, nextBinding)
		if err != nil {
			return nil, err
		}
		prior.Effective, next.Effective = health.Eligible, health.Eligible
		if next.ManageEligibility && prior == next {
			out[nextBinding.ID] = true
		}
	}
	return out, nil
}

// SaveOperator coordinates a new operator snapshot with the current health
// generation. The store must be a fenced authorized operation adapter; the
// caller must enforce resource authorization, confirmation, and stable IDs.
// It prepares a replacement monitor before mutation, retains valid exclusions,
// and retires the old session only after the DB and NGINX commit is verified.
// The caller owns scheduling the returned monitor and stopping the old one.
// Its fresh probe observations are Unknown; effective eligibility is verified.
func (s *HealthSession) SaveOperator(ctx context.Context, store ActivationStore, expectedDB int64, candidate Config, bindings []HealthBinding, workers, limit int) (ActivationResult, *HealthSession, *health.Monitor, error) {
	var zero ActivationResult
	if s == nil || store == nil || expectedDB < 0 || expectedDB == math.MaxInt64 || workers < 1 || limit < workers || len(bindings) > limit {
		return zero, nil, nil, errors.New("invalid operator health transaction")
	}
	if _, ok := store.(fencedActivationStore); !ok {
		return zero, nil, nil, errors.New("operator save requires fenced authorization")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.uncertain || s.retired {
		return zero, nil, nil, ErrActivationPending
	}
	if s.operatorRevision != strconv.FormatInt(expectedDB, 10) {
		return zero, nil, nil, ErrActivationConflict
	}
	// Never mutate caller-owned desired state or the live health generation.
	nextConfig := cloneConfig(candidate)
	excluded, err := carryHealthExclusions(&s.config, s.bindings, &nextConfig, bindings)
	if err != nil {
		return zero, nil, nil, err
	}
	nextSession, monitor, err := prepareHealthSession(s.engine, strconv.FormatInt(expectedDB+1, 10), "", nextConfig, bindings, excluded, workers, limit)
	if err != nil {
		return zero, nil, nil, err
	}
	result, err := s.engine.SaveCoordinated(ctx, store, expectedDB, s.effectiveRevision, s.config, nextSession.config)
	if err != nil {
		verifyCtx, cancel := context.WithTimeout(context.Background(), s.engine.Timeout)
		defer cancel()
		if errors.Is(err, ErrActivationConflict) || errors.Is(err, ErrActivationPending) || s.engine.verifySnapshot(verifyCtx, s.effectiveRevision, s.config) != nil {
			s.uncertain = true
		}
		return zero, nil, nil, err
	}
	nextSession.effectiveRevision = result.EffectiveRevision
	s.retired = true
	return result, nextSession, monitor, nil
}
