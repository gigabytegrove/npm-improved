package main

import (
	"encoding/json"
	"errors"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"
)

type service struct {
	name                  string
	args                  []string
	pid, failures, starts int
	started, next         time.Time
}
type status struct {
	State  string `json:"state"`
	Starts int    `json:"starts"`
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
	services := []*service{{name: "admin", args: adminArgs}, {name: "nginx", args: nginxArgs}}
	sig := make(chan os.Signal, 16)
	signal.Notify(sig, syscall.SIGCHLD, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(sig)
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	var previous string
	stopping := false
	var deadline time.Time
	publish := func() error {
		m := map[string]status{}
		for _, s := range services {
			state := "backoff"
			if s.pid != 0 {
				state = "running"
			}
			m[s.name] = status{state, s.starts}
		}
		b, e := json.Marshal(m)
		if e != nil {
			return e
		}
		if string(b) == previous {
			return nil
		}
		tmp := path + ".tmp"
		if e = os.WriteFile(tmp, b, 0600); e != nil {
			return e
		}
		if e = os.Rename(tmp, path); e != nil {
			return e
		}
		previous = string(b)
		return nil
	}
	for {
		now := time.Now()
		for {
			var st syscall.WaitStatus
			pid, e := syscall.Wait4(-1, &st, syscall.WNOHANG, nil)
			if errors.Is(e, syscall.EINTR) {
				continue
			}
			if e != nil || pid <= 0 {
				break
			}
			for _, s := range services {
				if s.pid == pid {
					log.Printf("%s exited: %v", s.name, st)
					_ = syscall.Kill(-pid, syscall.SIGKILL)
					s.pid = 0
					s.failed(now)
				}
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
			if !alive {
				return nil
			}
		} else {
			for _, s := range services {
				if s.pid != 0 || now.Before(s.next) {
					continue
				}
				p, e := os.StartProcess(s.args[0], s.args, &os.ProcAttr{Env: os.Environ(), Files: []*os.File{os.Stdin, os.Stdout, os.Stderr}, Sys: &syscall.SysProcAttr{Setpgid: true}})
				if e != nil {
					log.Printf("%s start failed: %v", s.name, e)
					s.failed(now)
					continue
				}
				s.pid = p.Pid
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
