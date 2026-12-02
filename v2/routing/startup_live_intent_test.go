package routing

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestStartupIntentLive(t *testing.T) {
	for _, mode := range []string{"intent-only", "both-journals", "changed-intent"} {
		t.Run(mode, func(t *testing.T) {
			e, a := selectionFixture(t)
			active := e.path("active.conf")
			selectionWrite(t, active, a.next)
			if mode != "intent-only" {
				selectionWrite(t, e.path("rollback.conf"), a.prior)
			}
			if err := e.writeActivationIntent(a); err != nil {
				t.Fatal(err)
			}
			p, err := PrepareStartup(context.Background(), e.Nginx, active, e.Timeout)
			if err != nil || p == nil {
				t.Fatal(p, err)
			}
			defer p.Abort()
			if got, err := os.ReadFile(active); err != nil || !bytes.Equal(got, a.prior) {
				t.Fatal("prior generation not restored", err)
			}
			if unlock, err := e.lockRoot(); err == nil {
				unlock()
				t.Fatal("startup did not retain transaction lock")
			}
			cmd := exec.Command(e.Nginx, "-c", active, "-g", "daemon off;")
			cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			if err := cmd.Start(); err != nil {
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
			if mode == "changed-intent" {
				selectionWrite(t, e.path(activationJournal), []byte("tampered"))
			}
			err = p.Confirm(context.Background(), cmd.Process.Pid)
			if (err != nil) != (mode == "changed-intent") {
				t.Fatalf("unexpected confirmation result: %v", err)
			}
			if err := e.verify(context.Background(), strings.Repeat("1", 32)); err != nil {
				t.Fatal("live prior revision not observed", err)
			}
			if _, err := os.Stat(e.path(activationJournal)); err != nil {
				t.Fatal("startup removed database decision record", err)
			}
			_, err = os.Stat(e.path("rollback.conf"))
			if mode == "changed-intent" && err != nil || mode != "changed-intent" && !os.IsNotExist(err) {
				t.Fatal("incorrect rollback journal handling", err)
			}
		})
	}
}
