package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/persistence"
	"github.com/gigabytegrove/npm-improved/v2/routing"
)

// Simulate a lost commit response with real durable SQLite data. The fixture
// never modifies production code or substitutes a database engine.
type lostSQLiteDecision struct {
	*persistence.Store
	lost bool
}

func (s *lostSQLiteDecision) ReadActivation(ctx context.Context) (int64, []byte, error) {
	if s.lost {
		return 0, nil, errors.New("injected loss of database response")
	}
	return s.Store.ReadActivation(ctx)
}
func (s *lostSQLiteDecision) CommitActivation(ctx context.Context, rev int64, prior [32]byte, payload []byte) error {
	if err := s.Store.CommitActivation(ctx, rev, prior, payload); err != nil {
		return err
	}
	s.lost = true
	return errors.New("injected lost commit reply")
}

func TestAdminRuntimeRecoversSQLiteDecision(t *testing.T) {
	nginx, err := exec.LookPath("nginx")
	if err != nil {
		t.Skip("NGINX unavailable")
	}
	root, err := os.MkdirTemp("/tmp", "npmi-admin-db-")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(root)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err = os.Mkdir(filepath.Join(root, persistence.SQLiteDirectory), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(filepath.Join(root, persistence.SQLiteDirectory, persistence.SQLiteFilename), nil, 0600); err != nil {
		t.Fatal(err)
	}
	db, err := persistence.OpenSQLiteExistingPool(root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	runtime := routing.Runtime{Root: root, Bind: netip.MustParseAddr("127.0.0.1"), Port: port}
	engine := routing.Engine{Runtime: runtime, Nginx: nginx, Timeout: 3 * time.Second}
	old := routing.Config{Redirects: []routing.Redirect{{Names: []string{"service.test"}, Destination: "https://prior.example/", Code: 302}}}
	next := routing.Config{Redirects: []routing.Redirect{{Names: []string{"service.test"}, Destination: "https://next.example/", Code: 302}}}
	payload, err := routing.EncodeConfig(old)
	if err != nil {
		t.Fatal(err)
	}
	store, err := persistence.ProvisionSQLite(ctx, db, "node-a", persistence.InitialAdmin{ID: "admin", Username: "admin", PasswordVerifier: []byte("test fixture only")}, payload)
	if err != nil {
		t.Fatal(err)
	}
	rev := strings.Repeat("1", 32)
	raw, err := routing.Render(runtime, old, rev)
	if err != nil {
		t.Fatal(err)
	}
	conf := filepath.Join(root, "active.conf")
	if err = os.WriteFile(conf, raw, 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(nginx, "-c", conf, "-g", "daemon off;")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGQUIT)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-done
		}
	}()
	until := func(check func() bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) && ctx.Err() == nil {
			if check() {
				return
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatal("condition was not observed")
	}
	until(func() bool { return routing.ProbeActive(ctx, conf, cmd.Process.Pid) == nil })
	tr := &http.Transport{DisableKeepAlives: true}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr, Timeout: time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	traffic := func(want string) bool {
		req, _ := http.NewRequestWithContext(ctx, "GET", fmt.Sprintf("http://127.0.0.1:%d/", port), nil)
		req.Host = "service.test"
		res, err := client.Do(req)
		if err != nil {
			return false
		}
		res.Body.Close()
		return res.StatusCode == 302 && res.Header.Get("Location") == want
	}
	until(func() bool { return traffic("https://prior.example/") })
	fault := &lostSQLiteDecision{Store: store}
	if _, err := engine.SaveCoordinated(ctx, fault, 0, rev, old, next); !errors.Is(err, routing.ErrActivationPending) || !fault.lost {
		t.Fatal("lost commit not retained for recovery", err)
	}
	until(func() bool { return traffic("https://prior.example/") })
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	r := startDatabaseRuntime(ctx, root, conf, nginx, "node-a", persistence.OpenSQLiteExistingPool)
	defer func() {
		if !r.stop(5 * time.Second) {
			t.Error("Admin recovery did not stop")
		}
	}()
	until(func() bool {
		return r.snapshot().healthyForDiagnostic() && routing.ProbeActive(ctx, conf, cmd.Process.Pid) == nil && traffic("https://next.example/")
	})
	for _, name := range []string{"activation.intent", "rollback.conf"} {
		if _, err := os.Stat(filepath.Join(root, name)); !os.IsNotExist(err) {
			t.Fatal("journal retained after verified reconciliation", name, err)
		}
	}
	checkDB, err := persistence.OpenSQLiteExistingPool(root)
	if err != nil {
		t.Fatal(err)
	}
	defer checkDB.Close()
	reader, err := persistence.NewRecoveryReader(checkDB, "node-a")
	if err != nil {
		t.Fatal(err)
	}
	if revision, _, err := reader.ReadActivation(ctx); revision != 1 || err != nil {
		t.Fatal("recovery replayed original commit", revision, err)
	}
}
