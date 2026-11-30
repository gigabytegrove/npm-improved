package routing

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// StartupRecovery holds the same exclusive lock used by Save until the
// restored generation is verified or startup is abandoned. The rollback
// journal remains durable across crashes at every step before confirmation.
// This operates only on a generated active.conf with a pending rollback.conf.
type StartupRecovery struct {
	engine  Engine
	old     []byte
	rev     string
	release func()
	once    sync.Once
}

// PrepareStartup restores the last committed generation BEFORE starting NGINX.
// Call only when the supervised master has exited. A nil recovery means there
// is no pending journal (including the unmanaged development fixture path).
func PrepareStartup(ctx context.Context, nginx, conf string, timeout time.Duration) (*StartupRecovery, error) {
	if filepath.Base(conf) != "active.conf" {
		return nil, nil
	}
	root := filepath.Dir(conf)
	e := Engine{Runtime: Runtime{Root: root}, Nginx: nginx, Timeout: timeout}
	if _, err := os.Lstat(e.path("rollback.conf")); os.IsNotExist(err) {
		active, readErr := readRegular(conf)
		if readErr != nil {
			return nil, readErr
		}
		if _, revErr := revision(active); revErr != nil {
			return nil, nil
		}
	} else if err != nil {
		return nil, err
	}
	if !filepath.IsAbs(nginx) || !safePath.MatchString(root) || filepath.Clean(conf) != conf || timeout <= 0 {
		return nil, fmt.Errorf("invalid startup recovery settings")
	}
	unlock, err := e.lockRoot()
	if err != nil {
		return nil, err
	}
	keep := false
	defer func() {
		if !keep {
			unlock()
		}
	}()
	old, err := readRegular(e.path("rollback.conf"))
	if os.IsNotExist(err) {
		return nil, e.clearStaleRevisionSocket()
	}
	if err != nil {
		return nil, err
	}
	rev, err := revision(old)
	if err != nil {
		return nil, fmt.Errorf("invalid rollback journal: %w", err)
	}
	if _, err = e.master(); err == nil {
		return nil, fmt.Errorf("refusing startup recovery while managed NGINX master is live")
	}
	if err = e.command(ctx, "-t", "-c", e.path("rollback.conf")); err != nil {
		return nil, fmt.Errorf("last committed configuration failed validation: %w", err)
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if err = e.clearStaleRevisionSocket(); err != nil {
		return nil, err
	}
	if err = replace(conf, old); err != nil {
		return nil, fmt.Errorf("restore startup configuration: %w", err)
	}
	keep = true
	return &StartupRecovery{engine: e, old: old, rev: rev, release: unlock}, nil
}

// Abort releases the lock without clearing any journal. Call when spawning
// the master fails. Do not call concurrently with Confirm.
func (s *StartupRecovery) Abort() { s.once.Do(s.release) }

// Confirm clears the pending journal only after the newly spawned master with
// the expected PID is observed serving the restored revision. A failure leaves
// the journal intact; a subsequent restart can safely retry recovery.
func (s *StartupRecovery) Confirm(ctx context.Context, pid int) error {
	defer s.Abort()
	ctx, cancel := context.WithTimeout(ctx, s.engine.Timeout)
	defer cancel()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	var m process
	for {
		var err error
		m, err = s.engine.master()
		if err == nil && m.pid == pid {
			break
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("restored master not observed: %w", ctx.Err())
		case <-tick.C:
		}
	}
	if err := s.engine.verify(ctx, s.rev); err != nil {
		return err
	}
	current, err := s.engine.master()
	if err != nil || current.pid != pid || current.started != m.started {
		return fmt.Errorf("restored master changed during verification")
	}
	for _, n := range []string{"active.conf", "rollback.conf"} {
		b, err := readRegular(s.engine.path(n))
		if err != nil {
			return err
		}
		if !bytes.Equal(b, s.old) {
			return fmt.Errorf("startup recovery state changed: %s", n)
		}
	}
	if err := s.engine.clearJournal(); err != nil {
		return fmt.Errorf("startup journal cleanup: %w", err)
	}
	return nil
}

// The revision socket is private to the managed configuration root. A killed
// master can leave the pathname behind. Only unlink an actual socket after
// a refused connection; a live listener or ambiguous failure blocks startup.
func (e Engine) clearStaleRevisionSocket() error {
	if _, err := e.master(); err == nil {
		return fmt.Errorf("managed NGINX master is still live")
	}
	path := e.path("revision.sock")
	st, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if st.Mode()&os.ModeSocket == 0 {
		return fmt.Errorf("revision path is not a socket")
	}
	conn, err := net.DialTimeout("unix", path, 250*time.Millisecond)
	if err == nil {
		conn.Close()
		return fmt.Errorf("revision socket is still listening")
	}
	if !errors.Is(err, syscall.ECONNREFUSED) {
		return fmt.Errorf("revision socket state unknown: %w", err)
	}
	after, err := os.Lstat(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	if !os.SameFile(st, after) {
		return fmt.Errorf("revision socket changed during inspection")
	}
	if err = os.Remove(path); err != nil {
		return err
	}
	return syncDir(e.Runtime.Root)
}
