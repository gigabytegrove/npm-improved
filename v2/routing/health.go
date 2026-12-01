package routing

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"maps"
	"os"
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

// HealthSession is a development-stage adapter for the existing file transaction
// engine. It does not persist the operator snapshot or replace the future DB
// coordination layer. Creating a new session after an operator edit is required.
type HealthSession struct {
	mu                                  sync.Mutex
	engine                              Engine
	operatorRevision, effectiveRevision string
	config                              Config
	bindings                            map[string]HealthBinding
	uncertain                           bool
}

func cloneConfig(c Config) Config {
	out := c
	out.Pages.Pages = maps.Clone(c.Pages.Pages)
	out.Pages.Errors = maps.Clone(c.Pages.Errors)
	out.AccessLists = maps.Clone(c.AccessLists)
	for id, list := range out.AccessLists {
		list.Allow = append([]string(nil), list.Allow...)
		list.Deny = append([]string(nil), list.Deny...)
		out.AccessLists[id] = list
	}
	out.Streams = cloneStreams(c.Streams)
	out.Proxies = append([]Proxy(nil), c.Proxies...)
	for i := range out.Proxies {
		p := &out.Proxies[i]
		p.Upstream = cloneUpstream(p.Upstream)
		p.AccessLists = append([]string(nil), p.AccessLists...)
		p.ErrorPages = maps.Clone(p.ErrorPages)
		p.ForwardedSource.Trusted = append([]string(nil), p.ForwardedSource.Trusted...)
		p.Names = append([]string(nil), p.Names...)
		p.Pool.Backends = append([]Backend(nil), p.Pool.Backends...)
		for j := range p.Pool.Backends {
			b := &p.Pool.Backends[j]
			if b.MaxFails != nil {
				n := *b.MaxFails
				b.MaxFails = &n
			}
		}
		p.Locations = append([]Location(nil), p.Locations...)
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
	out.Redirects = append([]Redirect(nil), c.Redirects...)
	for i := range out.Redirects {
		out.Redirects[i].Names = append([]string(nil), c.Redirects[i].Names...)
		out.Redirects[i].ErrorPages = maps.Clone(c.Redirects[i].ErrorPages)
	}
	out.DeadHosts = append([]Dead(nil), c.DeadHosts...)
	for i := range out.DeadHosts {
		out.DeadHosts[i].Names = append([]string(nil), c.DeadHosts[i].Names...)
		out.DeadHosts[i].ErrorPages = maps.Clone(c.DeadHosts[i].ErrorPages)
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
		state := health.Eligible
		if member.Disabled {
			state = health.Excluded
		}
		if excluded[b.ID] {
			if len(pool.Backends) < 2 || member.Disabled {
				return nil, nil, errors.New("invalid derived exclusion for single or disabled backend")
			}
			member.healthExcluded = true
			state = health.Excluded
		}
		target := health.Target{ID: b.ID, Address: member.Address, Port: member.Port, Path: b.Path, Interval: b.Interval, Timeout: b.Timeout, Failures: b.Failures, Recoveries: b.Recoveries, Disabled: member.Disabled, ManageEligibility: len(pool.Backends) > 1 && !member.Disabled, Effective: state}
		if err = configureProbe(&target, proxy); err != nil {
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
	if err = e.verifySnapshot(ctx, effectiveRev, s.config); err != nil {
		return nil, nil, err
	}
	return s, m, nil
}

func (s *HealthSession) apply(ctx context.Context, operatorRev string, changes []health.Change) (health.Outcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.uncertain || operatorRev != s.operatorRevision {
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
