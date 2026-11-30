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
// generated configuration is verified or startup is abandoned. A pending
// rollback journal remains durable until the restored generation is verified.
type StartupRecovery struct {
	engine  Engine
	old     []byte
	rev     string
	journal bool
	release func()
	once    sync.Once
}

// PrepareStartup validates every managed startup and restores the last
// committed generation if a rollback journal exists. Unmanaged development
// fixtures are identified by their distinct configuration filename.
func PrepareStartup(ctx context.Context, nginx, conf string, timeout time.Duration) (*StartupRecovery, error) {
	if filepath.Base(conf) != "active.conf" {
		return nil, nil
	}
	root := filepath.Dir(conf)
	e := Engine{Runtime: Runtime{Root: root}, Nginx: nginx, Timeout: timeout}
	if !filepath.IsAbs(nginx) || !safePath.MatchString(root) || filepath.Clean(conf) != conf || len(e.path("revision.sock")) > 100 || timeout <= 0 {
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
	if _, err = e.master(); err == nil {
		return nil, fmt.Errorf("refusing startup while managed NGINX master is live")
	}
	path := e.path("rollback.conf")
	old, err := readRegular(path)
	journal := true
	if os.IsNotExist(err) {
		journal = false
		path = conf
		old, err = readRegular(path)
	}
	if err != nil {
		return nil, err
	}
	rev, err := revision(old)
	if err != nil {
		return nil, fmt.Errorf("invalid managed startup configuration: %w", err)
	}
	if err = e.command(ctx, "-t", "-c", path); err != nil {
		return nil, fmt.Errorf("last committed configuration failed validation: %w", err)
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	if err = e.clearStaleRevisionSocket(); err != nil {
		return nil, err
	}
	if journal {
		if err = replace(conf, old); err != nil {
			return nil, fmt.Errorf("restore startup configuration: %w", err)
		}
	}
	keep = true
	return &StartupRecovery{engine: e, old: old, rev: rev, journal: journal, release: unlock}, nil
}

// Abort releases the lock without clearing any journal. Call when spawning
// the master fails. Do not call concurrently with Confirm.
func (s *StartupRecovery) Abort() { s.once.Do(s.release) }

// Confirm checks the exact managed master and its served revision. A failed
// confirmation retains any journal and must trigger isolated recovery.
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
			return fmt.Errorf("managed master not observed: %w", ctx.Err())
		case <-tick.C:
		}
	}
	if err := s.engine.verify(ctx, s.rev); err != nil {
		return err
	}
	current, err := s.engine.master()
	if err != nil || current.pid != pid || current.started != m.started {
		return fmt.Errorf("managed master changed during verification")
	}
	b, err := readRegular(s.engine.path("active.conf"))
	if err != nil || !bytes.Equal(b, s.old) {
		return fmt.Errorf("managed startup configuration changed")
	}
	if s.journal {
		b, err = readRegular(s.engine.path("rollback.conf"))
		if err != nil || !bytes.Equal(b, s.old) {
			return fmt.Errorf("startup rollback journal changed")
		}
		if err := s.engine.clearJournal(); err != nil {
			return fmt.Errorf("startup journal cleanup: %w", err)
		}
	} else if _, err = os.Lstat(s.engine.path("rollback.conf")); !os.IsNotExist(err) {
		return fmt.Errorf("unexpected rollback state during startup")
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
