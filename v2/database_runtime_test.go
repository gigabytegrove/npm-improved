package main

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/persistence"
)

func TestDatabaseRuntimeStatusTransitions(t *testing.T) {
	r := newDatabaseRuntime()
	if !r.snapshot().healthyForDiagnostic() {
		t.Fatal("legacy unconfigured health behavior changed")
	}
	r.setRecovery("idle")
	r.setDatabase("checking")
	if r.snapshot().healthyForDiagnostic() {
		t.Fatal("checking reported ready")
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var state atomic.Int32
	var calls atomic.Int32
	done := make(chan struct{})
	go func() {
		defer close(done)
		r.runDatabaseProbe(ctx, 5*time.Millisecond, 100*time.Millisecond, func(ctx context.Context) error {
			calls.Add(1)
			if _, ok := ctx.Deadline(); !ok {
				return errors.New("missing deadline")
			}
			switch state.Load() {
			case 0:
				return errors.New("secret DSN must never be reported")
			case 1:
				return persistence.ErrOwnership
			case 2:
				return persistence.ErrUninitialized
			default:
				return nil
			}
		})
	}()
	for i, want := range []string{"unavailable", "identity_mismatch", "unavailable_or_incompatible", "reachable"} {
		state.Store(int32(i))
		deadline := time.Now().Add(time.Second)
		for r.snapshot().Database != want && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		s := r.snapshot()
		if s.Database != want || s.healthyForDiagnostic() != (i == 3) {
			t.Fatalf("status %+v, want %s", s, want)
		}
	}
	for _, recovery := range []string{"pending", "database_unavailable", "configuration_conflict", "checking", "unavailable"} {
		r.setRecovery(recovery)
		if r.snapshot().healthyForDiagnostic() {
			t.Fatal("pending recovery reported ready", recovery)
		}
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("probe did not stop")
	}
	n := calls.Load()
	time.Sleep(15 * time.Millisecond)
	if calls.Load() != n {
		t.Fatal("probe continued after cancellation")
	}
}

func TestDatabaseRuntimeRejectsInvalidAssembly(t *testing.T) {
	root := t.TempDir()
	open := func(string) (*sql.DB, error) { t.Fatal("invalid configuration opened DB"); return nil, nil }
	for _, tc := range []struct{ conf, node, nginx, want string }{
		{filepath.Join(root, "active.conf"), "", "/usr/sbin/nginx", "not_configured"},
		{filepath.Join(root, "unmanaged.conf"), "node", "/usr/sbin/nginx", "configuration_invalid"},
		{filepath.Join(root, "..", "active.conf"), "node", "/usr/sbin/nginx", "configuration_invalid"},
		{filepath.Join(root, "active.conf"), " node", "/usr/sbin/nginx", "configuration_invalid"},
		{filepath.Join(root, "active.conf"), "node", "nginx", "configuration_invalid"},
	} {
		r := startDatabaseRuntime(context.Background(), root, tc.conf, tc.nginx, tc.node, open)
		if s := r.snapshot(); s.Database != tc.want {
			t.Fatalf("got %+v want %s", s, tc.want)
		}
		if !r.stop(time.Second) {
			t.Fatal("inactive runtime did not stop")
		}
	}
}
