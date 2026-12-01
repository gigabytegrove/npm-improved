package routing

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Engine operates on the generated configuration only, not the eventual database.
// The caller must invoke Recover before accepting mutations after startup.
type Engine struct {
	Runtime Runtime
	Nginx   string
	Timeout time.Duration
}

func revision(b []byte) (string, error) {
	line, _, _ := strings.Cut(string(b), "\n")
	r := strings.TrimPrefix(line, "# npmi-revision ")
	if !revisionPattern.MatchString(r) || line == r {
		return "", fmt.Errorf("missing managed revision")
	}
	return r, nil
}
func newRevision() (string, error) {
	b := make([]byte, 16)
	_, e := rand.Read(b)
	return hex.EncodeToString(b), e
}
func syncDir(path string) error {
	d, e := os.Open(path)
	if e != nil {
		return e
	}
	defer d.Close()
	return d.Sync()
}
func replace(path string, b []byte) error {
	d := filepath.Dir(path)
	f, e := os.CreateTemp(d, ".write-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	if e == nil {
		e = f.Sync()
	}
	ce := f.Close()
	if e == nil {
		e = ce
	}
	if e != nil {
		return e
	}
	if e = os.Rename(f.Name(), path); e != nil {
		return e
	}
	return syncDir(d)
}
func readRegular(path string) ([]byte, error) {
	s, e := os.Lstat(path)
	if e != nil {
		return nil, e
	}
	if !s.Mode().IsRegular() || s.Size() > 16<<20 {
		return nil, fmt.Errorf("invalid managed file %s", path)
	}
	return os.ReadFile(path)
}
func (e Engine) path(n string) string { return filepath.Join(e.Runtime.Root, n) }
func (e Engine) lock() (func(), error) {
	if err := validateRuntime(e.Runtime); err != nil {
		return nil, err
	}
	if !filepath.IsAbs(e.Nginx) || e.Timeout <= 0 {
		return nil, fmt.Errorf("invalid engine settings")
	}
	return e.lockRoot()
}
func (e Engine) lockRoot() (func(), error) {
	s, err := os.Lstat(e.Runtime.Root)
	if err != nil {
		return nil, err
	}
	if !s.IsDir() || s.Mode().Perm()&0077 != 0 {
		return nil, fmt.Errorf("runtime directory must be private")
	}
	f, err := os.OpenFile(e.path("transaction.lock"), os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		return nil, fmt.Errorf("configuration transaction busy: %w", err)
	}
	return func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN); f.Close() }, nil
}
func (e Engine) command(ctx context.Context, args ...string) error {
	ctx, cancel := context.WithTimeout(ctx, e.Timeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, e.Nginx, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("nginx %s: %w: %s", args[0], err, strings.TrimSpace(string(out)))
	}
	return nil
}
func (e Engine) verify(ctx context.Context, rev string) error {
	ctx, cancel := context.WithTimeout(ctx, e.Timeout)
	defer cancel()
	t := &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", e.path("revision.sock"))
	}}
	defer t.CloseIdleConnections()
	client := http.Client{Transport: t, Timeout: 250 * time.Millisecond}
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	matches := 0
	for {
		req, _ := http.NewRequestWithContext(ctx, "GET", "http://localhost/", nil)
		resp, err := client.Do(req)
		if err == nil {
			b, re := io.ReadAll(io.LimitReader(resp.Body, 128))
			resp.Body.Close()
			if re == nil && resp.StatusCode == 200 && string(b) == rev {
				matches++
				if matches == 3 {
					return nil
				}
			} else {
				matches = 0
			}
		} else {
			matches = 0
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("revision %s not observed: %w", rev, ctx.Err())
		case <-tick.C:
		}
	}
}

// Snapshot master and current worker identities. No signal is sent to an unrecognized master.
// Linux procfs is available in the target Linux container; production privilege tests remain required.
type process struct {
	pid, parent int
	started     string
	title       string
}

func proc(pid int) (process, error) {
	p := process{pid: pid}
	root := fmt.Sprintf("/proc/%d", pid)
	b, err := os.ReadFile(filepath.Join(root, "stat"))
	if err != nil {
		return p, err
	}
	s := string(b)
	i := strings.LastIndex(s, ")")
	if i < 0 {
		return p, fmt.Errorf("invalid process stat")
	}
	f := strings.Fields(s[i+1:])
	if len(f) < 20 {
		return p, fmt.Errorf("short process stat")
	}
	p.parent, err = strconv.Atoi(f[1])
	if err != nil {
		return p, err
	}
	p.started = f[19]
	b, err = os.ReadFile(filepath.Join(root, "cmdline"))
	if err != nil {
		return p, err
	}
	p.title = strings.TrimRight(strings.ReplaceAll(string(b), "\x00", " "), " ")
	return p, nil
}
func (e Engine) master() (process, error) {
	b, err := readRegular(e.path("nginx.pid"))
	if err != nil {
		return process{}, err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid < 2 {
		return process{}, fmt.Errorf("invalid nginx pid")
	}
	p, err := proc(pid)
	if err != nil {
		return p, err
	}
	if !strings.HasPrefix(p.title, "nginx: master process ") || !strings.Contains(p.title, " -c "+e.path("active.conf")+" ") {
		return p, fmt.Errorf("unrecognized nginx master")
	}
	return p, nil
}
func workers(master process) ([]process, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	out := []process{}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		p, err := proc(pid)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			if p.parent == master.pid {
				return nil, err
			}
			continue
		}
		if p.parent == master.pid && strings.HasPrefix(p.title, "nginx: worker process") {
			out = append(out, p)
		}
	}
	return out, nil
}
func (e Engine) waitDrain(ctx context.Context, master process, old []process) error {
	ctx, cancel := context.WithTimeout(ctx, e.Timeout)
	defer cancel()
	tick := time.NewTicker(50 * time.Millisecond)
	defer tick.Stop()
	for {
		m, err := e.master()
		if err != nil || m.pid != master.pid || m.started != master.started {
			return fmt.Errorf("nginx master changed during activation")
		}
		draining := true
		for _, w := range old {
			p, err := proc(w.pid)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				return err
			}
			if p.started == w.started && p.title != "" && !strings.HasPrefix(p.title, "nginx: worker process is shutting down") {
				draining = false
				break
			}
		}
		if draining {
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("old worker generation not draining: %w", ctx.Err())
		case <-tick.C:
		}
	}
}
func (e Engine) activate(ctx context.Context, b []byte) error {
	rev, err := revision(b)
	if err != nil {
		return err
	}
	master, err := e.master()
	if err != nil {
		return err
	}
	old, err := workers(master)
	if err != nil {
		return err
	}
	if err = replace(e.path("active.conf"), b); err != nil {
		return err
	}
	if err = e.command(ctx, "-s", "reload", "-c", e.path("active.conf")); err != nil {
		return err
	}
	if err = e.waitDrain(ctx, master, old); err != nil {
		return err
	}
	if err = e.verify(ctx, rev); err != nil {
		return err
	}
	m, err := e.master()
	if err != nil || m.pid != master.pid || m.started != master.started {
		return fmt.Errorf("nginx master changed during verification")
	}
	return nil
}
func (e Engine) clearJournal() error {
	if err := os.Remove(e.path("rollback.conf")); err != nil {
		return err
	}
	return syncDir(e.Runtime.Root)
}
func (e Engine) restore(old []byte) error {
	ctx, cancel := context.WithTimeout(context.Background(), 4*e.Timeout)
	defer cancel()
	if err := replace(e.path("active.conf"), old); err != nil {
		return fmt.Errorf("rollback file restoration failed; recovery required: %w", err)
	}
	if err := e.activate(ctx, old); err != nil {
		return fmt.Errorf("rollback restored on disk but not verified; recovery required: %w", err)
	}
	if err := e.clearJournal(); err != nil {
		return fmt.Errorf("rollback verified but journal cleanup failed: %w", err)
	}
	return nil
}

// Recover conservatively restores a pending transaction's prior configuration.
func (e Engine) Recover() error {
	unlock, err := e.lock()
	if err != nil {
		return err
	}
	defer unlock()
	if err = e.noActivationIntent(); err != nil {
		return err
	}
	old, err := readRegular(e.path("rollback.conf"))
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return e.restore(old)
}

// Save rejects stale revisions and returns success only after observing the new
// worker configuration and durably clearing rollback state. This is a file-layer
// primitive; database coordination and end-to-end route verification are separate.
func (e Engine) Save(ctx context.Context, expected string, c Config) (string, error) {
	unlock, err := e.lock()
	if err != nil {
		return "", err
	}
	defer unlock()
	if err = e.noActivationIntent(); err != nil {
		return "", err
	}
	if _, err = os.Lstat(e.path("rollback.conf")); err == nil {
		return "", fmt.Errorf("pending recovery required")
	} else if !os.IsNotExist(err) {
		return "", err
	}
	old, err := readRegular(e.path("active.conf"))
	if err != nil {
		return "", err
	}
	current, err := revision(old)
	if err != nil {
		return "", err
	}
	if current != expected {
		return "", fmt.Errorf("stale revision")
	}
	if err = e.verify(ctx, current); err != nil {
		return "", fmt.Errorf("current revision unverified: %w", err)
	}
	rev, err := newRevision()
	if err != nil {
		return "", err
	}
	candidate, err := Render(e.Runtime, c, rev)
	if err != nil {
		return "", err
	}
	if len(candidate) > 16<<20 {
		return "", fmt.Errorf("candidate exceeds development size bound")
	}
	if bytes.Equal(candidate, old) {
		return "", fmt.Errorf("revision collision")
	}
	f, err := os.CreateTemp(e.Runtime.Root, "candidate-")
	if err != nil {
		return "", err
	}
	path := f.Name()
	defer os.Remove(path)
	_, err = f.Write(candidate)
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err != nil {
		return "", err
	}
	if err = e.command(ctx, "-t", "-c", path); err != nil {
		return "", err
	}
	if err = ctx.Err(); err != nil {
		return "", err
	}
	if err = replace(e.path("rollback.conf"), old); err != nil {
		return "", err
	}
	if err = e.activate(ctx, candidate); err != nil {
		if re := e.restore(old); re != nil {
			return "", errors.Join(err, re)
		}
		return "", fmt.Errorf("activation failed; previous revision restored: %w", err)
	}
	if err = e.clearJournal(); err != nil {
		return "", fmt.Errorf("new revision observed but durable commit uncertain: %w", err)
	}
	return rev, nil
}
