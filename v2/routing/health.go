package routing

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/health"
)

// HealthBinding identifies a backend in one immutable operator snapshot.
// The eventual database layer must supply stable IDs and the snapshot revision.
type HealthBinding struct {
	ID                   string
	Proxy, Backend       int
	Kind                 HealthKind
	Stream, Route        int
	Path                 string
	Interval, Timeout    time.Duration
	Failures, Recoveries int
}

// HealthSession binds derived traffic state to an operator snapshot. A
// successful coordinated operator save retires this session and returns a
// verified replacement; old probe callbacks cannot mutate the new generation.
type HealthSession struct {
	mu                                  sync.Mutex
	engine                              Engine
	operatorRevision, effectiveRevision string
	config                              Config
	bindings                            map[string]HealthBinding
	uncertain, retired                  bool
}

func cloneConfig(c Config) Config {
	out := c
	out.Pages.Pages = maps.Clone(c.Pages.Pages)
	out.Pages.Errors = maps.Clone(c.Pages.Errors)
	out.AccessLists = maps.Clone(c.AccessLists)
	for id, list := range out.AccessLists {
		list.Allow = slices.Clone(list.Allow)
		list.Deny = slices.Clone(list.Deny)
		out.AccessLists[id] = list
	}
	out.Streams = cloneStreams(c.Streams)
	out.Proxies = slices.Clone(c.Proxies)
	for i := range out.Proxies {
		p := &out.Proxies[i]
		p.Upstream = cloneUpstream(p.Upstream)
		p.AccessLists = slices.Clone(p.AccessLists)
		p.ErrorPages = maps.Clone(p.ErrorPages)
		p.ForwardedSource.Trusted = slices.Clone(p.ForwardedSource.Trusted)
		p.Names = slices.Clone(p.Names)
		p.Pool.Backends = slices.Clone(p.Pool.Backends)
		for j := range p.Pool.Backends {
			b := &p.Pool.Backends[j]
			if b.MaxFails != nil {
				n := *b.MaxFails
				b.MaxFails = &n
			}
		}
		p.Locations = slices.Clone(p.Locations)
		for j := range p.Locations {
			l := &p.Locations[j]
			if l.TLS != nil {
				v := *l.TLS
				l.TLS = &v
			}
			if l.ReplacePrefix != nil {
				v := *l.ReplacePrefix
				l.ReplacePrefix = &v
			}
			if l.Backend.MaxFails != nil {
				v := *l.Backend.MaxFails
				l.Backend.MaxFails = &v
			}
		}
	}
	out.Redirects = slices.Clone(c.Redirects)
	for i := range out.Redirects {
		out.Redirects[i].Names = slices.Clone(out.Redirects[i].Names)
		out.Redirects[i].ErrorPages = maps.Clone(out.Redirects[i].ErrorPages)
	}
	out.DeadHosts = slices.Clone(c.DeadHosts)
	for i := range out.DeadHosts {
		out.DeadHosts[i].Names = slices.Clone(out.DeadHosts[i].Names)
		out.DeadHosts[i].ErrorPages = maps.Clone(out.DeadHosts[i].ErrorPages)
	}
	return out
}

// verifySnapshot checks durable file identity and live revision with no pending
// rollback record. This is conservative: any failure is an unknown outcome.
func (e Engine) verifySnapshot(ctx context.Context, rev string, c Config) error {
	unlock, err := e.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if err = e.noActivationIntent(); err != nil {
		return err
	}
	if _, err = os.Lstat(e.path("rollback.conf")); err == nil {
		return errors.New("pending recovery required")
	} else if !os.IsNotExist(err) {
		return err
	}
	actual, err := readRegular(e.path("active.conf"))
	if err != nil {
		return err
	}
	expected, err := Render(e.Runtime, c, rev)
	if err != nil {
		return err
	}
	if !bytes.Equal(actual, expected) {
		return errors.New("effective snapshot changed")
	}
	return e.verify(ctx, rev)
}

// NewHealthSession binds a monitor to a verified initial routing snapshot. The
// caller supplies previously excluded members explicitly; no persisted health
// state is inferred from a failed probe or an unchecked file.
func NewHealthSession(ctx context.Context, e Engine, operatorRev, effectiveRev string, c Config, bindings []HealthBinding, excluded map[string]bool, workers, limit int) (*HealthSession, *health.Monitor, error) {
	s, m, err := prepareHealthSession(e, operatorRev, effectiveRev, c, bindings, excluded, workers, limit)
	if err != nil {
		return nil, nil, err
	}
	if err = e.verifySnapshot(ctx, effectiveRev, s.config); err != nil {
		return nil, nil, err
	}
	return s, m, nil
}

// prepareHealthSession validates and prepares probe resources without touching
// live traffic. Only a successful verified startup or Save may publish it.
func prepareHealthSession(e Engine, operatorRev, effectiveRev string, c Config, bindings []HealthBinding, excluded map[string]bool, workers, limit int) (*HealthSession, *health.Monitor, error) {
	if operatorRev == "" || len(bindings) > limit {
		return nil, nil, errors.New("invalid health session")
	}
	s := &HealthSession{engine: e, operatorRevision: operatorRev, effectiveRevision: effectiveRev, config: cloneConfig(c), bindings: make(map[string]HealthBinding, len(bindings))}
	seen := make(map[healthKey]bool)
	targets := make([]health.Target, 0, len(bindings))
	if err := rejectDerivedHealth(s.config); err != nil {
		return nil, nil, err
	}
	for _, b := range bindings {
		pool, proxy, key, err := boundPool(&s.config, b)
		if err != nil {
			return nil, nil, err
		}
		if seen[key] {
			return nil, nil, errors.New("duplicate backend health binding")
		}
		seen[key] = true
		if _, ok := s.bindings[b.ID]; ok {
			return nil, nil, errors.New("duplicate health ID")
		}
		s.bindings[b.ID] = b
		member := &pool.Backends[b.Backend]
		if excluded[b.ID] {
			member.healthExcluded = true
		}
		target, err := targetForBinding(pool, proxy, b)
		if err != nil {
			return nil, nil, err
		}
		targets = append(targets, target)
	}
	for id, value := range excluded {
		if _, ok := s.bindings[id]; value && !ok {
			return nil, nil, fmt.Errorf("unknown excluded backend %q", id)
		}
	}
	m, err := health.New(workers, limit, s.apply)
	if err != nil {
		return nil, nil, err
	}
	if err = m.Replace(operatorRev, targets); err != nil {
		return nil, nil, err
	}
	return s, m, nil
}

func (s *HealthSession) apply(ctx context.Context, operatorRev string, changes []health.Change) (health.Outcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.uncertain || s.retired || operatorRev != s.operatorRevision {
		return health.Uncertain, errors.New("health snapshot requires reconciliation")
	}
	next := cloneConfig(s.config)
	seen := make(map[string]bool, len(changes))
	for _, c := range changes {
		b, ok := s.bindings[c.ID]
		if !ok || seen[c.ID] || (c.Eligibility != health.Excluded && c.Eligibility != health.Eligible) {
			return health.Uncertain, errors.New("invalid health transition")
		}
		p, _, _, err := boundPool(&next, b)
		if err != nil || len(p.Backends) < 2 || p.Backends[b.Backend].Disabled {
			return health.Uncertain, errors.New("invalid pool health transition")
		}
		seen[c.ID] = true
		p.Backends[b.Backend].healthExcluded = c.Eligibility == health.Excluded
	}
	rev, err := s.engine.Save(ctx, s.effectiveRevision, next)
	if err != nil {
		verifyCtx, cancel := context.WithTimeout(context.Background(), s.engine.Timeout)
		defer cancel()
		if ve := s.engine.verifySnapshot(verifyCtx, s.effectiveRevision, s.config); ve == nil {
			return health.Unchanged, err
		} else {
			s.uncertain = true
			return health.Uncertain, errors.Join(err, ve)
		}
	}
	s.config = next
	s.effectiveRevision = rev
	return health.Applied, nil
}
