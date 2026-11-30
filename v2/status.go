package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const statusHeartbeat = time.Second
const statusMaxAge = 4 * time.Second

type processIdentity struct {
	PID     int    `json:"pid"`
	Started string `json:"started"`
}

type status struct {
	State    string          `json:"state"`
	Starts   int             `json:"starts"`
	Identity processIdentity `json:"identity"`
}

type statusSnapshot struct {
	Version    int               `json:"version"`
	Published  time.Time         `json:"published"`
	Supervisor processIdentity   `json:"supervisor"`
	Services   map[string]status `json:"services"`
}

// Linux process start ticks distinguish a reused PID. Stopped and zombie
// processes do not count as live. All approved images run a Linux kernel.
func processID(pid int) (processIdentity, error) {
	if pid < 1 {
		return processIdentity{}, errors.New("invalid pid")
	}
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return processIdentity{}, err
	}
	end := strings.LastIndexByte(string(b), ')')
	if end < 0 {
		return processIdentity{}, errors.New("invalid process stat")
	}
	fields := strings.Fields(string(b[end+1:]))
	if len(fields) < 20 || strings.Contains("ZXTtx", fields[0]) {
		return processIdentity{}, errors.New("process unavailable")
	}
	if _, err = strconv.ParseUint(fields[19], 10, 64); err != nil {
		return processIdentity{}, errors.New("invalid process start time")
	}
	return processIdentity{PID: pid, Started: fields[19]}, nil
}
func (p processIdentity) live() bool {
	actual, err := processID(p.PID)
	return err == nil && actual == p
}

type statusPublisher struct {
	path     string
	producer processIdentity
	last     time.Time
	previous string
}

func (p *statusPublisher) publish(services map[string]status, now time.Time) error {
	b, err := json.Marshal(services)
	if err != nil {
		return err
	}
	if string(b) == p.previous && now.Sub(p.last) >= 0 && now.Sub(p.last) < statusHeartbeat {
		return nil
	}
	b2, err := json.Marshal(statusSnapshot{Version: 1, Published: now, Supervisor: p.producer, Services: services})
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p.path), ".status-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b2)
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), p.path); err != nil {
		return err
	}
	p.previous, p.last = string(b), now
	return nil
}
func readStatus(path string, now time.Time) status {
	unknown := status{State: "unknown"}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return unknown
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() > 64<<10 {
		return unknown
	}
	b, err := io.ReadAll(io.LimitReader(f, (64<<10)+1))
	var snap statusSnapshot
	if err != nil || len(b) > 64<<10 || json.Unmarshal(b, &snap) != nil || snap.Version != 1 || snap.Published.IsZero() || now.Sub(snap.Published) > statusMaxAge || snap.Published.After(now.Add(time.Second)) || !snap.Supervisor.live() {
		return unknown
	}
	s, ok := snap.Services["nginx"]
	if !ok || s.Starts < 0 {
		return unknown
	}
	switch s.State {
	case "running", "recovering", "stopping":
		if !s.Identity.live() {
			return status{State: "unknown", Starts: s.Starts}
		}
	case "backoff", "recovery_required":
	default:
		return unknown
	}
	return s
}
