package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/routing"
)

type service struct {
	name                  string
	args                  []string
	pid, failures, starts int
	started, next         time.Time
	recovery              chan error
	recoveryFailed        bool
	stopAt                time.Time
}

func (s *service) failed(now time.Time) {
	if !s.started.IsZero() && now.Sub(s.started) >= 30*time.Second {
		s.failures = 0
	}
	if s.failures < 6 {
		s.failures++
	}
	s.next = now.Add(time.Second * time.Duration(1<<uint(s.failures-1)))
	s.started = time.Time{}
}

// Each service has an independent lifecycle. Only this loop calls wait4.
func supervise(adminArgs, nginxArgs []string, path string) error {
	// PID 1 adopts orphaned descendants automatically. The same invariant is
	// needed during native development runs, where the supervisor is not PID 1.
	if os.Getpid() != 1 {
		const prSetChildSubreaper = 36
		if _, _, errno := syscall.Syscall6(syscall.SYS_PRCTL, prSetChildSubreaper, 1, 0, 0, 0, 0); errno != 0 {
			return errno
		}
	}
	producer, err := processID(os.Getpid())
	if err != nil {
		return err
	}
	publisher := statusPublisher{path: path, producer: producer}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	services := []*service{{name: "admin", args: adminArgs}, {name: "nginx", args: nginxArgs}}
	sig := make(chan os.Signal, 16)
	signal.Notify(sig, syscall.SIGCHLD, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(sig)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	stopping := false
	var deadline time.Time
	publish := func() error {
		m := map[string]status{}
		for _, s := range services {
			state := "backoff"
			if s.recoveryFailed {
				state = "recovery_required"
			}
			var identity processIdentity
			if s.pid != 0 {
				identity, _ = processID(s.pid)
				state = "running"
				if stopping || !s.stopAt.IsZero() {
					state = "stopping"
				} else if s.recovery != nil {
					state = "recovering"
				} else if s.recoveryFailed {
					state = "recovery_required"
				}
			}
			m[s.name] = status{State: state, Starts: s.starts, Identity: identity}
		}
		return publisher.publish(m, time.Now())
	}
	for {
		now := time.Now()
		childrenRemain := true
		for {
			var st syscall.WaitStatus
			pid, e := syscall.Wait4(-1, &st, syscall.WNOHANG, nil)
			if errors.Is(e, syscall.EINTR) {
				continue
			}
			if errors.Is(e, syscall.ECHILD) {
				childrenRemain = false
				break
			}
			if e != nil || pid <= 0 {
				break
			}
			for _, s := range services {
				if s.pid == pid {
					log.Printf("%s exited: %v", s.name, st)
					_ = syscall.Kill(-pid, syscall.SIGKILL)
					s.pid = 0
					s.stopAt = time.Time{}
					s.failed(now)
				}
			}
		}
		for _, s := range services {
			if s.recovery != nil {
				select {
				case err := <-s.recovery:
					s.recovery = nil
					s.recoveryFailed = err != nil
					if err != nil {
						log.Printf("nginx startup recovery unverified: %v", err)
						if s.pid != 0 && !stopping {
							_ = syscall.Kill(-s.pid, syscall.SIGTERM)
							s.stopAt = now.Add(2 * time.Second)
						}
					} else {
						log.Print("nginx startup recovery verified")
					}
				default:
				}
			}
		}
		for _, s := range services {
			if s.pid != 0 && !s.stopAt.IsZero() && now.After(s.stopAt) {
				_ = syscall.Kill(-s.pid, syscall.SIGKILL)
			}
		}
		if stopping {
			alive := false
			for _, s := range services {
				if s.pid != 0 {
					alive = true
					if now.After(deadline) {
						_ = syscall.Kill(-s.pid, syscall.SIGKILL)
					}
				}
			}
			if !alive && !childrenRemain {
				return nil
			}
			if !alive && now.After(deadline) {
				return errors.New("adopted child cleanup exceeded shutdown budget")
			}
		} else {
			for _, s := range services {
				if s.pid != 0 || s.recovery != nil || now.Before(s.next) {
					continue
				}
				var pending *routing.StartupRecovery
				if s.name == "nginx" && len(s.args) >= 3 && s.args[1] == "-c" {
					var err error
					pending, err = routing.PrepareStartup(ctx, s.args[0], s.args[2], 3*time.Second)
					if err != nil {
						log.Printf("nginx startup recovery blocked: %v", err)
						s.recoveryFailed = true
						s.failed(time.Now())
						continue
					}
				}
				p, e := os.StartProcess(s.args[0], s.args, &os.ProcAttr{Env: os.Environ(), Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}, Sys: &syscall.SysProcAttr{Setpgid: true}})
				if e != nil {
					if pending != nil {
						pending.Abort()
					}
					log.Printf("%s start failed: %v", s.name, e)
					s.failed(now)
					continue
				}
				s.pid = p.Pid
				s.recoveryFailed = false
				if pending != nil {
					result := make(chan error, 1)
					s.recovery = result
					go func(pending *routing.StartupRecovery, pid int) { result <- pending.Confirm(ctx, pid) }(pending, p.Pid)
				}
				_ = p.Release()
				s.started = now
				s.starts++
				log.Printf("%s started pid=%d", s.name, s.pid)
			}
		}
		if e := publish(); e != nil {
			log.Printf("status publication failed: %v", e)
		}
		select {
		case <-tick.C:
		case v := <-sig:
			if v != syscall.SIGCHLD && !stopping {
				stopping = true
				cancel()
				deadline = time.Now().Add(10 * time.Second)
				for _, s := range services {
					if s.pid != 0 {
						signal := syscall.SIGTERM
						if s.name == "nginx" {
							signal = syscall.SIGQUIT
						}
						_ = syscall.Kill(-s.pid, signal)
					}
				}
			}
		}
	}
}
func runSupervisor(nginx, conf string) error {
	self, e := os.Executable()
	if e != nil {
		return e
	}
	dir, e := os.MkdirTemp("", "npmi-supervisor-")
	if e != nil {
		return e
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "status.json")
	return supervise([]string{self, "admin", path}, []string{nginx, "-c", conf, "-g", "daemon off;"}, path)
}
