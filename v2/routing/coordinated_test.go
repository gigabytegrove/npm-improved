package routing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"
)

type activationFixtureStore struct {
	mu               sync.Mutex
	node             string
	rev              int64
	payload          []byte
	fault            string
	offline          bool
	writes           int
	entered, release chan struct{}
}

func (s *activationFixtureStore) ActivationNode() string { return s.node }
func (s *activationFixtureStore) ReadActivation(ctx context.Context) (int64, []byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.offline {
		return 0, nil, errors.New("injected offline")
	}
	return s.rev, bytes.Clone(s.payload), ctx.Err()
}
func (s *activationFixtureStore) CommitActivation(ctx context.Context, rev int64, prior [32]byte, payload []byte) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writes++
	if s.entered != nil {
		close(s.entered)
		select {
		case <-s.release:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if s.rev != rev || sha256.Sum256(s.payload) != prior {
		return ErrActivationConflict
	}
	if s.fault == "abort" {
		return errors.New("injected abort")
	}
	if s.fault == "offline-abort" {
		s.offline = true
		return errors.New("injected connection loss")
	}
	s.rev++
	s.payload = bytes.Clone(payload)
	switch s.fault {
	case "lost-reply":
		return errors.New("injected lost reply")
	case "offline-commit":
		s.offline = true
		return errors.New("injected lost reply and outage")
	case "diverge":
		s.payload = []byte("unrelated revision")
		return errors.New("injected divergent DB")
	}
	return nil
}
func activationBackend(t *testing.T, body string) Backend {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, body) }))
	t.Cleanup(s.Close)
	addr := s.Listener.Addr().(*net.TCPAddr)
	return Backend{Address: addr.IP.String(), Port: addr.Port}
}
func activationConfig(member, other Backend) Config {
	return Config{Proxies: []Proxy{{Names: []string{"service.test"}, Pool: Pool{Backends: []Backend{member}}}, {Names: []string{"unrelated.test"}, Pool: Pool{Backends: []Backend{other}}}}}
}

type activationFixture struct {
	e         Engine
	old, next Config
	rev       string
	db        *activationFixtureStore
	cmd       *exec.Cmd
	t         *testing.T
}

func newActivationFixture(t *testing.T) *activationFixture {
	t.Helper()
	nginx, err := exec.LookPath("nginx")
	if err != nil {
		t.Skip("NGINX unavailable")
	}
	root, err := os.MkdirTemp("/tmp", "npmi-p15-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	other := activationBackend(t, "unrelated")
	f := &activationFixture{e: Engine{Runtime: Runtime{Root: root, Bind: netip.MustParseAddr("127.0.0.1"), Port: port}, Nginx: nginx, Timeout: 3 * time.Second}, old: activationConfig(activationBackend(t, "prior"), other), next: activationConfig(activationBackend(t, "next"), other), rev: "11111111111111111111111111111111", t: t}
	p, err := EncodeConfig(f.old)
	if err != nil {
		t.Fatal(err)
	}
	f.db = &activationFixtureStore{node: "node-a", payload: p}
	b, err := Render(f.e.Runtime, f.old, f.rev)
	if err != nil {
		t.Fatal(err)
	}
	if err = replace(f.e.path("active.conf"), b); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		f.stop(false)
		if t.Failed() {
			b, _ := os.ReadFile(f.e.path("fixture.log"))
			t.Log(string(b))
		}
	})
	f.start()
	if err = f.e.verify(context.Background(), f.rev); err != nil {
		t.Fatal(err)
	}
	return f
}
func (f *activationFixture) start() {
	f.t.Helper()
	log, err := os.OpenFile(f.e.path("fixture.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		f.t.Fatal(err)
	}
	defer log.Close()
	f.cmd = exec.Command(f.e.Nginx, "-c", f.e.path("active.conf"), "-g", "daemon off;")
	f.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	f.cmd.Stdout = log
	f.cmd.Stderr = log
	if err = f.cmd.Start(); err != nil {
		f.t.Fatal(err)
	}
}
func (f *activationFixture) stop(kill bool) {
	if f.cmd == nil {
		return
	}
	c := f.cmd
	f.cmd = nil
	sig := syscall.SIGQUIT
	if kill {
		sig = syscall.SIGKILL
	}
	_ = syscall.Kill(-c.Process.Pid, sig)
	done := make(chan error, 1)
	go func() { done <- c.Wait() }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		_ = syscall.Kill(-c.Process.Pid, syscall.SIGKILL)
		<-done
	}
}
func (f *activationFixture) traffic(want string) {
	f.t.Helper()
	transport := &http.Transport{DisableKeepAlives: true}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport, Timeout: time.Second}
	for host, expected := range map[string]string{"service.test": want, "unrelated.test": "unrelated"} {
		req, _ := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/", f.e.Runtime.Port), nil)
		req.Host = host
		resp, err := client.Do(req)
		if err != nil {
			f.t.Fatal(err)
		}
		b, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || resp.StatusCode != 200 || string(b) != expected {
			f.t.Fatalf("%s: %d %q want %q (%v)", host, resp.StatusCode, b, expected, err)
		}
	}
}
func (f *activationFixture) clean() {
	f.t.Helper()
	for _, name := range []string{activationJournal, "rollback.conf"} {
		if _, err := os.Lstat(f.e.path(name)); !os.IsNotExist(err) {
			f.t.Fatalf("unexpected journal %s: %v", name, err)
		}
	}
}
func (f *activationFixture) save() (ActivationResult, error) {
	return f.e.SaveCoordinated(context.Background(), f.db, 0, f.rev, f.old, f.next)
}
func TestCoordinatedLiveSave(t *testing.T) {
	for _, tc := range []struct {
		name, fault, want string
		success, pending  bool
	}{{"normal", "", "next", true, false}, {"aborted", "abort", "prior", false, false}, {"lost-reply", "lost-reply", "next", true, false}, {"offline-before-commit", "offline-abort", "prior", false, true}, {"offline-after-commit", "offline-commit", "prior", false, true}, {"divergent-database", "diverge", "prior", false, true}} {
		t.Run(tc.name, func(t *testing.T) {
			f := newActivationFixture(t)
			f.db.fault = tc.fault
			result, err := f.save()
			if (err == nil) != tc.success {
				t.Fatalf("result=%+v error=%v", result, err)
			}
			f.traffic(tc.want)
			if !tc.pending {
				f.clean()
				if tc.success && (result.DatabaseRevision != 1 || f.db.rev != 1 || result.EffectiveRevision == f.rev) {
					t.Fatal(result)
				}
				if !tc.success && f.db.rev != 0 {
					t.Fatal("aborted DB changed")
				}
				return
			}
			if !errors.Is(err, ErrActivationPending) {
				t.Fatal(err)
			}
			if _, err = f.e.Save(context.Background(), f.rev, f.next); !errors.Is(err, ErrActivationPending) {
				t.Fatalf("file save bypassed gate: %v", err)
			}
			if err = f.e.Recover(); !errors.Is(err, ErrActivationPending) {
				t.Fatalf("file recover bypassed gate: %v", err)
			}
			if err = ProbeActive(context.Background(), f.e.path("active.conf"), f.cmd.Process.Pid); !errors.Is(err, ErrActivationPending) {
				t.Fatalf("readiness failed to report unresolved transaction: %v", err)
			}
			f.db.offline = false
			if tc.fault == "diverge" {
				if _, err = f.e.RecoverCoordinated(context.Background(), f.db); !errors.Is(err, ErrActivationConflict) {
					t.Fatal(err)
				}
				f.traffic("prior")
				return
			}
			result, err = f.e.RecoverCoordinated(context.Background(), f.db)
			if err != nil || result.DatabaseRevision != f.db.rev {
				t.Fatal(result, err)
			}
			want := "prior"
			if f.db.rev == 1 {
				want = "next"
			}
			f.traffic(want)
			f.clean()
			if f.db.writes != 1 {
				t.Fatal("replayed uncertain commit")
			}
			if err = ProbeActive(context.Background(), f.e.path("active.conf"), f.cmd.Process.Pid); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestCoordinatedRejectStaleAndInvalid(t *testing.T) {
	f := newActivationFixture(t)
	ctx := context.Background()
	if _, err := f.e.SaveCoordinated(ctx, f.db, 1, f.rev, f.old, f.next); !errors.Is(err, ErrActivationConflict) {
		t.Fatal(err)
	}
	if _, err := f.e.SaveCoordinated(ctx, f.db, 0, "22222222222222222222222222222222", f.old, f.next); !errors.Is(err, ErrActivationConflict) {
		t.Fatal(err)
	}
	if _, err := f.e.SaveCoordinated(ctx, f.db, 0, f.rev, f.next, f.old); !errors.Is(err, ErrActivationConflict) {
		t.Fatal(err)
	}
	bad := f.next
	bad.Proxies = append(append([]Proxy(nil), f.next.Proxies...), f.next.Proxies[0])
	if _, err := f.e.SaveCoordinated(ctx, f.db, 0, f.rev, f.old, bad); err == nil {
		t.Fatal("duplicate host accepted")
	}
	f.db.offline = true
	if _, err := f.save(); !errors.Is(err, ErrActivationDatabase) {
		t.Fatal(err)
	}
	if f.db.writes != 0 {
		t.Fatal("unexpected DB write")
	}
	f.clean()
	f.traffic("prior")
}
func TestCoordinatedConcurrentSave(t *testing.T) {
	f := newActivationFixture(t)
	f.db.entered = make(chan struct{})
	f.db.release = make(chan struct{})
	done := make(chan error, 1)
	go func() { _, err := f.save(); done <- err }()
	select {
	case <-f.db.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("commit not reached")
	}
	if _, err := f.e.Save(context.Background(), f.rev, f.next); err == nil {
		t.Error("file save acquired busy lock")
	}
	if _, err := f.save(); err == nil {
		t.Error("second coordinated save acquired busy lock")
	}
	close(f.db.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	f.traffic("next")
	f.clean()
}
func TestCoordinatedInterruptedStartup(t *testing.T) {
	for _, committed := range []bool{false, true} {
		t.Run(fmt.Sprint(committed), func(t *testing.T) {
			f := newActivationFixture(t)
			ctx := context.Background()
			prior, err := readRegular(f.e.path("active.conf"))
			if err != nil {
				t.Fatal(err)
			}
			next, err := Render(f.e.Runtime, f.next, "22222222222222222222222222222222")
			if err != nil {
				t.Fatal(err)
			}
			payload, err := EncodeConfig(f.next)
			if err != nil {
				t.Fatal(err)
			}
			a := activationIntent{header: activationHeader{Version: 1, Node: f.db.node, PriorRevision: 0, PriorPayload: sha256.Sum256(f.db.payload), NextPayload: sha256.Sum256(payload), PriorConfig: sha256.Sum256(prior), NextConfig: sha256.Sum256(next), PriorSize: len(prior), NextSize: len(next)}, prior: prior, next: next}
			if err = f.e.writeActivationIntent(a); err != nil {
				t.Fatal(err)
			}
			if err = replace(f.e.path("rollback.conf"), prior); err != nil {
				t.Fatal(err)
			}
			if err = f.e.activate(ctx, next); err != nil {
				t.Fatal(err)
			}
			if committed {
				if err = f.db.CommitActivation(ctx, 0, a.header.PriorPayload, payload); err != nil {
					t.Fatal(err)
				}
			}
			f.traffic("next")
			f.stop(true)
			p, err := PrepareStartup(ctx, f.e.Nginx, f.e.path("active.conf"), f.e.Timeout)
			if err != nil {
				t.Fatal(err)
			}
			if p == nil {
				t.Fatal("startup bypassed recovery")
			}
			f.start()
			if err = p.Confirm(ctx, f.cmd.Process.Pid); err != nil {
				t.Fatal(err)
			}
			f.traffic("prior")
			if _, err = os.Stat(f.e.path(activationJournal)); err != nil {
				t.Fatal("supervisor lost DB intent", err)
			}
			if err = ProbeActive(ctx, f.e.path("active.conf"), f.cmd.Process.Pid); !errors.Is(err, ErrActivationPending) {
				t.Fatal(err)
			}
			result, err := f.e.RecoverCoordinated(ctx, f.db)
			if err != nil {
				t.Fatal(err)
			}
			want := "prior"
			if committed {
				want = "next"
			}
			f.traffic(want)
			if result.DatabaseRevision != f.db.rev {
				t.Fatal(result)
			}
			f.clean()
		})
	}
}
func TestCoordinatedJournalSafety(t *testing.T) {
	f := newActivationFixture(t)
	ctx := context.Background()
	f.db.fault = "offline-abort"
	if _, err := f.save(); !errors.Is(err, ErrActivationPending) {
		t.Fatal(err)
	}
	f.db.offline = false
	a, err := f.e.readActivationIntent()
	if err != nil {
		t.Fatal(err)
	}
	path := f.e.path(activationJournal)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] ^= 1
	if err = replace(path, data); err != nil {
		t.Fatal(err)
	}
	if _, err = f.e.RecoverCoordinated(ctx, f.db); err == nil {
		t.Fatal("tampered journal accepted")
	}
	f.traffic("prior")
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(f.e.Runtime.Root, "external")
	if err = os.WriteFile(target, []byte("untouched"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Symlink(target, path); err != nil {
		t.Fatal(err)
	}
	if _, err = f.e.RecoverCoordinated(ctx, f.db); err == nil {
		t.Fatal("symlink accepted")
	}
	b, err := os.ReadFile(target)
	if err != nil || string(b) != "untouched" {
		t.Fatal("changed symlink target")
	}
	if err = os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err = f.e.writeActivationIntent(a); err != nil {
		t.Fatal(err)
	}
	f.db.node = "wrong-node"
	if _, err = f.e.RecoverCoordinated(ctx, f.db); !errors.Is(err, ErrActivationConflict) {
		t.Fatal(err)
	}
	f.db.node = "node-a"
	if _, err = f.e.RecoverCoordinated(ctx, f.db); err != nil {
		t.Fatal(err)
	}
	f.clean()
}
func TestActivationCanonicalHealth(t *testing.T) {
	a := Config{Proxies: []Proxy{{Pool: Pool{Backends: []Backend{{Address: "127.0.0.1", Port: 80}}}}}}
	p, err := EncodeConfig(a)
	if err != nil {
		t.Fatal(err)
	}
	a.Proxies[0].Pool.Backends[0].healthExcluded = true
	q, err := EncodeConfig(a)
	if err != nil || !bytes.Equal(p, q) {
		t.Fatal("derived health leaked into desired snapshot")
	}
	a.Proxies[0].Pool.Backends[0].Disabled = true
	q, err = EncodeConfig(a)
	if err != nil || bytes.Equal(p, q) {
		t.Fatal("operator disablement not persisted")
	}
}
