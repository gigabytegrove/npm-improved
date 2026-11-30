package health

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func target(t *testing.T, s *httptest.Server, id string) Target {
	t.Helper()
	u, e := url.Parse(s.URL)
	if e != nil {
		t.Fatal(e)
	}
	p, e := strconv.Atoi(u.Port())
	if e != nil {
		t.Fatal(e)
	}
	return Target{ID: id, Protocol: u.Scheme, Address: u.Hostname(), Port: p, Path: "/health", Interval: time.Millisecond * 50, Timeout: time.Millisecond * 40, Failures: 2, Recoveries: 2, ManageEligibility: true, Effective: Eligible}
}
func tick(t *testing.T, m *Monitor) error {
	t.Helper()
	e := m.Tick(context.Background())
	time.Sleep(60 * time.Millisecond)
	return e
}
func TestVerifiedTransitions(t *testing.T) {
	var code atomic.Int32
	code.Store(503)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/health" {
			t.Error("wrong path")
		}
		w.WriteHeader(int(code.Load()))
	}))
	defer s.Close()
	calls := 0
	fail := true
	m, _ := New(2, 8, func(_ context.Context, rev string, c []Change) (Outcome, error) {
		calls++
		if rev != "r1" || len(c) != 1 || c[0].ID != "a" {
			t.Fatal(rev, c)
		}
		if fail {
			return Unchanged, errors.New("verified rollback")
		}
		return Applied, nil
	})
	a := target(t, s, "a")
	if e := m.Replace("r1", []Target{a}); e != nil {
		t.Fatal(e)
	}
	if e := tick(t, m); e != nil || calls != 0 {
		t.Fatal(e, calls)
	}
	if e := tick(t, m); e == nil || calls != 1 {
		t.Fatal(e, calls)
	}
	st := m.Snapshot(time.Now())["a"]
	if st.Eligibility != Eligible || st.ActivationError == "" || st.ConsecutiveFailures != 2 {
		t.Fatal(st)
	}
	fail = false
	if e := tick(t, m); e != nil {
		t.Fatal(e)
	}
	if st = m.Snapshot(time.Now())["a"]; st.Eligibility != Excluded || st.ActivationError != "" {
		t.Fatal(st)
	}
	code.Store(200)
	if e := tick(t, m); e != nil {
		t.Fatal(e)
	}
	if calls != 2 {
		t.Fatal(calls)
	}
	if e := tick(t, m); e != nil {
		t.Fatal(e)
	}
	if st = m.Snapshot(time.Now())["a"]; st.Eligibility != Eligible || calls != 3 {
		t.Fatal(st, calls)
	}
	if st = m.Snapshot(time.Now().Add(time.Second))["a"]; st.Observation != Unknown || st.Eligibility != Eligible {
		t.Fatal(st)
	}
}
func TestUncertainActivation(t *testing.T) {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	defer s.Close()
	calls := 0
	m, _ := New(1, 2, func(context.Context, string, []Change) (Outcome, error) {
		calls++
		return Uncertain, errors.New("unverified rollback")
	})
	a := target(t, s, "a")
	a.Failures = 1
	if e := m.Replace("r", []Target{a}); e != nil {
		t.Fatal(e)
	}
	if e := tick(t, m); e == nil {
		t.Fatal("expected uncertain error")
	}
	if m.Snapshot(time.Now())["a"].Eligibility != Unverified {
		t.Fatal("claimed effective state")
	}
	if e := tick(t, m); e != nil || calls != 1 {
		t.Fatal(e, calls)
	}
}
func TestStaleProbeAndCancellation(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { close(entered); <-release; w.WriteHeader(503) }))
	defer s.Close()
	var calls atomic.Int32
	m, _ := New(1, 2, func(context.Context, string, []Change) (Outcome, error) { calls.Add(1); return Applied, nil })
	a := target(t, s, "old")
	a.Failures = 1
	a.Interval = time.Second
	a.Timeout = time.Second
	if e := m.Replace("old", []Target{a}); e != nil {
		t.Fatal(e)
	}
	done := make(chan error, 1)
	go func() { done <- m.Tick(context.Background()) }()
	<-entered
	if e := m.Replace("new", nil); e != nil {
		t.Fatal(e)
	}
	close(release)
	if e := <-done; e != nil {
		t.Fatal(e)
	}
	if calls.Load() != 0 || len(m.Snapshot(time.Now())) != 0 {
		t.Fatal("stale probe applied")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if !errors.Is(m.Tick(ctx), context.Canceled) {
		t.Fatal("cancellation ignored")
	}
}
func TestTCPAndHTTPS(t *testing.T) {
	l, e := net.Listen("tcp", "127.0.0.1:0")
	if e != nil {
		t.Fatal(e)
	}
	p := l.Addr().(*net.TCPAddr).Port
	a := Target{Protocol: "tcp", Address: "127.0.0.1", Port: p, Timeout: time.Second}
	if e = probe(context.Background(), a); e != nil {
		t.Fatal(e)
	}
	l.Close()
	if e = probe(context.Background(), a); e == nil {
		t.Fatal("closed TCP port reported healthy")
	}
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }))
	defer s.Close()
	a = target(t, s, "tls")
	a.Timeout = time.Second
	if e = probe(context.Background(), a); e == nil {
		t.Fatal("untrusted TLS accepted")
	}
}
func TestBoundsAndNoRedirect(t *testing.T) {
	var current, max, redirected atomic.Int32
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { redirected.Add(1) }))
	defer dest.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := current.Add(1)
		defer current.Add(-1)
		for {
			old := max.Load()
			if n <= old || max.CompareAndSwap(old, n) {
				break
			}
		}
		time.Sleep(15 * time.Millisecond)
		http.Redirect(w, r, dest.URL, 302)
	}))
	defer s.Close()
	m, _ := New(2, 8, func(context.Context, string, []Change) (Outcome, error) {
		t.Fatal("unexpected activation")
		return Uncertain, nil
	})
	targets := make([]Target, 6)
	for i := range targets {
		a := target(t, s, strconv.Itoa(i))
		a.Interval = time.Second
		a.Timeout = time.Second
		a.ManageEligibility = false
		targets[i] = a
	}
	if e := m.Replace("r", targets); e != nil {
		t.Fatal(e)
	}
	if e := m.Tick(context.Background()); e != nil {
		t.Fatal(e)
	}
	if max.Load() != 2 || redirected.Load() != 0 {
		t.Fatal(max.Load(), redirected.Load())
	}
	for _, st := range m.Snapshot(time.Now()) {
		if st.Observation != Unhealthy || st.Eligibility != Eligible {
			t.Fatal(st)
		}
	}
	bad := targets[0]
	bad.Protocol = "udp"
	if e := m.Replace("bad", []Target{bad}); e == nil {
		t.Fatal("UDP probe accepted")
	}
	bad = targets[0]
	bad.Address = "bad;host"
	if e := m.Replace("bad", []Target{bad}); e == nil {
		t.Fatal("unsafe hostname accepted")
	}
	bad = targets[0]
	bad.Disabled = true
	if e := m.Replace("bad", []Target{bad}); e == nil {
		t.Fatal("disabled eligible backend accepted")
	}
	if e := m.Replace("bad", append(targets, targets...)); e == nil {
		t.Fatal("target limit ignored")
	}
	if len(m.Snapshot(time.Now())) != 6 {
		t.Fatal("invalid replacement mutated monitor")
	}
}
