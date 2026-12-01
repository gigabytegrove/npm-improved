// Package health provides bounded active HTTP(S) and TCP backend monitoring.
// It does not change NGINX itself: the caller must supply verified activation.
package health

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Observation string

const (
	Unknown   Observation = "unknown"
	Healthy   Observation = "healthy"
	Unhealthy Observation = "unhealthy"
	Disabled  Observation = "disabled"
)

type Eligibility string

const (
	Eligible   Eligibility = "eligible"
	Excluded   Eligibility = "excluded"
	Unverified Eligibility = "unverified"
)

type Target struct {
	ID, Protocol, Address, Path string
	Port                        int
	Interval, Timeout           time.Duration
	Failures, Recoveries        int
	Disabled, ManageEligibility bool
	Effective                   Eligibility // caller's verified effective routing state
	Host                        string
	TLS                         TLSOptions
}
type Status struct {
	ID                                        string
	Observation                               Observation
	Eligibility                               Eligibility
	LastProbe                                 time.Time
	ConsecutiveFailures, ConsecutiveSuccesses int
	LastError, ActivationError                string
}
type Change struct {
	ID          string
	Eligibility Eligibility
}
type Outcome uint8

const (
	Uncertain Outcome = iota
	Applied           // actual activation verified
	Unchanged         // prior effective configuration verified unchanged
)

// Apply receives an immutable operator configuration revision. It must reject
// stale revisions and only return Applied after verifying actual activation.
// It must not call back into the monitor. A failed/uncertain transaction must
// not be reported as Unchanged unless rollback or non-mutation is verified.
type Apply func(context.Context, string, []Change) (Outcome, error)
type entry struct {
	target Target
	status Status
	next   time.Time
	tls    *tls.Config
}
type Monitor struct {
	mu             sync.Mutex
	rounds         sync.Mutex
	revision       string
	generation     uint64
	entries        map[string]*entry
	workers, limit int
	apply          Apply
}

func New(workers, limit int, apply Apply) (*Monitor, error) {
	if workers < 1 || limit < workers || apply == nil {
		return nil, errors.New("invalid monitor limits or activation callback")
	}
	return &Monitor{workers: workers, limit: limit, apply: apply, entries: make(map[string]*entry)}, nil
}
func validate(t Target) error {
	if t.ID == "" || len(t.ID) > 256 || t.Port < 1 || t.Port > 65535 || t.Address == "" || len(t.Address) > 253 || t.Interval <= 0 || t.Timeout <= 0 || t.Timeout > t.Interval || t.Failures < 1 || t.Recoveries < 1 {
		return errors.New("invalid target settings")
	}
	if ip, e := netip.ParseAddr(t.Address); e == nil {
		if ip.IsUnspecified() || ip.IsMulticast() || ip.Zone() != "" {
			return errors.New("invalid probe IP")
		}
	} else {
		for _, label := range strings.Split(t.Address, ".") {
			if len(label) == 0 || len(label) > 63 || label[0] == '-' || label[len(label)-1] == '-' {
				return errors.New("invalid probe hostname")
			}
			for _, c := range label {
				if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
					return errors.New("invalid probe hostname")
				}
			}
		}
	}
	switch t.Protocol {
	case "tcp":
		if t.Path != "" {
			return errors.New("TCP probes do not accept HTTP paths")
		}
	case "http", "https":
		u, e := url.ParseRequestURI(t.Path)
		if e != nil || u.IsAbs() || !strings.HasPrefix(t.Path, "/") || strings.HasPrefix(t.Path, "//") || u.Host != "" || strings.ContainsAny(t.Path, "\r\n#") || len(t.Path) > 2048 {
			return errors.New("invalid HTTP probe path")
		}
	default:
		return errors.New("unsupported probe protocol")
	}
	if t.Effective != Eligible && t.Effective != Excluded && t.Effective != Unverified {
		return errors.New("effective routing state required")
	}
	return validateHTTPPolicy(t)
}

// Replace atomically installs a configuration snapshot. Previously observed
// state survives only for identical targets and matching verified eligibility.
func (m *Monitor) Replace(revision string, targets []Target) error {
	if revision == "" || len(targets) > m.limit {
		return errors.New("invalid revision or target limit exceeded")
	}
	next := make(map[string]*entry, len(targets))
	for _, t := range targets {
		if err := validate(t); err != nil {
			return fmt.Errorf("target %q: %w", t.ID, err)
		}
		if _, ok := next[t.ID]; ok {
			return fmt.Errorf("duplicate target %q", t.ID)
		}
		s := Status{ID: t.ID, Observation: Unknown, Eligibility: t.Effective}
		if t.Disabled {
			s.Observation = Disabled
			if t.Effective == Eligible {
				return errors.New("disabled target reported eligible")
			}
		}
		prepared, err := prepareTLS(t)
		if err != nil {
			return fmt.Errorf("target %q: %w", t.ID, err)
		}
		next[t.ID] = &entry{target: t, status: s, tls: prepared}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, n := range next {
		if old := m.entries[id]; old != nil && old.target == n.target && n.target.TLS.Mode != "verify" && old.status.Eligibility == n.target.Effective {
			n.status = old.status
			n.next = old.next
		}
	}
	m.entries = next
	m.revision = revision
	m.generation++
	return nil
}

// Snapshot distinguishes stale observations from effective routing state.
func (m *Monitor) Snapshot(now time.Time) map[string]Status {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make(map[string]Status, len(m.entries))
	for id, e := range m.entries {
		s := e.status
		// Subtract separately to avoid overflowing duration arithmetic.
		if !s.LastProbe.IsZero() && now.Sub(s.LastProbe) > e.target.Interval && now.Sub(s.LastProbe)-e.target.Interval > e.target.Timeout {
			s.Observation = Unknown
		}
		out[id] = s
	}
	return out
}
func probe(ctx context.Context, t Target) error {
	prepared, err := prepareTLS(t)
	if err != nil {
		return err
	}
	return probePrepared(ctx, t, prepared)
}
func probePrepared(ctx context.Context, t Target, prepared *tls.Config) error {
	ctx, cancel := context.WithTimeout(ctx, t.Timeout)
	defer cancel()
	addr := net.JoinHostPort(t.Address, strconv.Itoa(t.Port))
	if t.Protocol == "tcp" {
		c, e := (&net.Dialer{}).DialContext(ctx, "tcp", addr)
		if e != nil {
			return e
		}
		return c.Close()
	}
	// No environment proxy, redirect following or body buffering. TLS policy is explicit.
	tr := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 32 << 10, TLSClientConfig: prepared.Clone()}
	if t.TLS.Mode != "" && !t.TLS.SNI {
		// net/http otherwise fills an empty TLS ServerName from the URL host.
		tr.DialTLSContext = func(ctx context.Context, network, address string) (net.Conn, error) {
			raw, err := (&net.Dialer{}).DialContext(ctx, network, address)
			if err != nil {
				return nil, err
			}
			conn := tls.Client(raw, prepared.Clone())
			if err = conn.HandshakeContext(ctx); err != nil {
				_ = raw.Close()
				return nil, err
			}
			return conn, nil
		}
	}
	defer tr.CloseIdleConnections()
	client := http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, e := http.NewRequestWithContext(ctx, "GET", t.Protocol+"://"+addr+t.Path, nil)
	if e != nil {
		return e
	}
	if t.Host != "" {
		req.Host = probeHost(t.Host)
	}
	resp, e := client.Do(req)
	if e != nil {
		return e
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP status %d", resp.StatusCode)
	}
	return nil
}

type result struct {
	id  string
	at  time.Time
	err error
}

// Tick probes due targets with bounded concurrency, then batches transitions.
// Calls are serialized; replacing configuration during probes discards stale
// results. The callback is serialized with Replace and must be bounded.
func (m *Monitor) Tick(ctx context.Context) error {
	m.rounds.Lock()
	defer m.rounds.Unlock()
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	gen, rev := m.generation, m.revision
	now := time.Now()
	type job struct {
		target Target
		tls    *tls.Config
	}
	due := make([]job, 0)
	for _, e := range m.entries {
		if !e.target.Disabled && !now.Before(e.next) {
			due = append(due, job{target: e.target, tls: e.tls})
		}
	}
	m.mu.Unlock()
	if len(due) == 0 {
		return nil
	}
	jobs := make(chan job, len(due))
	results := make(chan result, len(due))
	for _, t := range due {
		jobs <- t
	}
	close(jobs)
	var wg sync.WaitGroup
	for i := 0; i < m.workers && i < len(due); i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				t := j.target
				if ctx.Err() != nil {
					return
				}
				err := probePrepared(ctx, t, j.tls)
				results <- result{t.ID, time.Now(), err}
			}
		}()
	}
	wg.Wait()
	close(results)
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if gen != m.generation {
		return nil
	}
	changes := make([]Change, 0)
	for r := range results {
		e := m.entries[r.id]
		s := &e.status
		t := e.target
		e.next = r.at.Add(t.Interval)
		s.LastProbe = r.at
		if r.err != nil {
			s.Observation = Unhealthy
			s.LastError = r.err.Error()
			s.ConsecutiveSuccesses = 0
			if s.ConsecutiveFailures < t.Failures {
				s.ConsecutiveFailures++
			}
			if t.ManageEligibility && s.Eligibility == Eligible && s.ConsecutiveFailures >= t.Failures {
				changes = append(changes, Change{t.ID, Excluded})
			}
		} else {
			s.Observation = Healthy
			s.LastError = ""
			s.ConsecutiveFailures = 0
			if s.ConsecutiveSuccesses < t.Recoveries {
				s.ConsecutiveSuccesses++
			}
			if t.ManageEligibility && s.Eligibility == Excluded && s.ConsecutiveSuccesses >= t.Recoveries {
				changes = append(changes, Change{t.ID, Eligible})
			}
		}
	}
	if len(changes) == 0 {
		return nil
	}
	outcome, err := m.apply(ctx, rev, append([]Change(nil), changes...))
	if outcome == Applied && err == nil {
		for _, c := range changes {
			e := m.entries[c.ID]
			e.status.Eligibility = c.Eligibility
			e.target.Effective = c.Eligibility
			e.status.ActivationError = ""
		}
		return nil
	}
	if err == nil {
		err = errors.New("activation not verified")
	}
	for _, c := range changes {
		e := m.entries[c.ID]
		e.status.ActivationError = err.Error()
		if outcome != Unchanged {
			e.status.Eligibility = Unverified
			e.target.Effective = Unverified
		}
	}
	return err
}

// Run schedules rounds until cancellation. Failed transitions are reported to
// the caller and retried only after a new qualifying probe, never busy-looped.
func (m *Monitor) Run(ctx context.Context, cadence time.Duration, report func(error)) error {
	if cadence <= 0 || report == nil {
		return errors.New("invalid scheduler settings")
	}
	tick := time.NewTicker(cadence)
	defer tick.Stop()
	for {
		if err := m.Tick(ctx); err != nil && ctx.Err() == nil {
			report(err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-tick.C:
		}
	}
}
