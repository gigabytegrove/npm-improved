package main

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/persistence"
	"github.com/gigabytegrove/npm-improved/v2/routing"
)

// These development cadence values are not production installation defaults.
const databaseProbeInterval = 5 * time.Second
const databaseProbeTimeout = 3 * time.Second
const databaseRecoveryInterval = time.Second
const databaseRecoveryTimeout = 3 * time.Second

// No credentials, database paths or raw driver errors enter this diagnostic.
type databaseRuntimeStatus struct {
	Database string `json:"database"`
	Recovery string `json:"activation_recovery"`
}

type databaseRuntime struct {
	mu     sync.RWMutex
	status databaseRuntimeStatus
	cancel context.CancelFunc
	done   chan struct{}
	db     *sql.DB
	node   string
}

func newDatabaseRuntime() *databaseRuntime {
	return &databaseRuntime{status: databaseRuntimeStatus{Database: "not_configured", Recovery: "not_configured"}}
}

func (r *databaseRuntime) snapshot() databaseRuntimeStatus {
	if r == nil {
		return databaseRuntimeStatus{Database: "not_configured", Recovery: "not_configured"}
	}
	r.mu.RLock()
	defer r.mu.RUnlock()
	return r.status
}

func (r *databaseRuntime) setDatabase(state string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status.Database = state
}

func (r *databaseRuntime) setRecovery(state string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.status.Recovery = state
}

// healthyForDiagnostic does not claim full Admin or upstream readiness. The
// legacy unconfigured development fixture retains its traffic-only healthz.
func (s databaseRuntimeStatus) healthyForDiagnostic() bool {
	return s.Database == "not_configured" || (s.Database == "reachable" && (s.Recovery == string(routing.RecoveryIdle) || s.Recovery == string(routing.RecoveryReconciled)))
}

// startDatabaseRuntime is called once after the independent Admin listener
// has bound. It owns the SQL pool and both workers, even during a DB outage.
// No implicit provisioning or engine fallback is performed.
func startDatabaseRuntime(ctx context.Context, data, conf, nginx, node string, open func(string) (*sql.DB, error)) *databaseRuntime {
	r := newDatabaseRuntime()
	if node == "" {
		return r
	}
	r.status = databaseRuntimeStatus{Database: "configuration_invalid", Recovery: "unavailable"}
	rel, err := filepath.Rel(data, conf)
	if err != nil || !filepath.IsAbs(data) || filepath.Clean(data) != data || filepath.Base(conf) != "active.conf" || filepath.Clean(conf) != conf || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || !filepath.IsAbs(nginx) || len(node) > 64 || strings.TrimSpace(node) != node || open == nil {
		return r
	}
	db, err := open(data)
	if err != nil || db == nil {
		return r
	}
	reader, err := persistence.NewRecoveryReader(db, node)
	if err != nil {
		_ = db.Close()
		return r
	}
	engine := routing.Engine{Runtime: routing.Runtime{Root: filepath.Dir(conf)}, Nginx: nginx, Timeout: databaseRecoveryTimeout}
	r.status = databaseRuntimeStatus{Database: "checking", Recovery: "checking"}
	child, cancel := context.WithCancel(ctx)
	r.cancel, r.done = cancel, make(chan struct{})
	r.db, r.node = db, node
	go func() {
		defer close(r.done)
		defer db.Close()
		var wg sync.WaitGroup
		wg.Add(3)
		go func() {
			defer wg.Done()
			r.runSessionMaintenance(child)
		}()
		go func() {
			defer wg.Done()
			r.runDatabaseProbe(child, databaseProbeInterval, databaseProbeTimeout, reader.Probe)
		}()
		go func() {
			defer wg.Done()
			err := engine.RunActivationRecovery(child, reader, databaseRecoveryInterval, func(state routing.RecoveryState) {
				r.setRecovery(string(state))
			})
			if err != nil && child.Err() == nil {
				r.setRecovery("unavailable")
			}
		}()
		wg.Wait()
	}()
	return r
}

// A slow or unavailable DB cannot block an HTTP health request. A single
// periodic probe measures owner/config reachability separately from recovery.
func (r *databaseRuntime) runDatabaseProbe(ctx context.Context, interval, timeout time.Duration, probe func(context.Context) error) {
	for ctx.Err() == nil {
		attempt, cancel := context.WithTimeout(ctx, timeout)
		err := probe(attempt)
		cancel()
		if ctx.Err() != nil {
			return
		}
		switch {
		case err == nil:
			r.setDatabase("reachable")
		case errors.Is(err, persistence.ErrOwnership):
			r.setDatabase("identity_mismatch")
		case errors.Is(err, persistence.ErrUninitialized):
			r.setDatabase("unavailable_or_incompatible")
		default:
			r.setDatabase("unavailable")
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

// The supervisor already bounds child shutdown. If an in-flight driver call
// cannot stop within the remaining budget, the durable intent is retained for
// the next startup; never close a pool concurrently with its recovery worker.
func (r *databaseRuntime) stop(timeout time.Duration) bool {
	if r == nil || r.cancel == nil {
		return true
	}
	r.cancel()
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-r.done:
		return true
	case <-timer.C:
		return false
	}
}
