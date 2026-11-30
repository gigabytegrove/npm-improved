package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestStatusHeartbeat(t *testing.T) {
	path := filepath.Join(t.TempDir(), "status.json")
	id, err := processID(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	p := statusPublisher{path: path, producer: id}
	m := map[string]status{"nginx": {State: "running", Starts: 3, Identity: id}}
	if err = p.publish(m, now); err != nil {
		t.Fatal(err)
	}
	if got := readStatus(path, now); got.State != "running" || got.Starts != 3 {
		t.Fatal(got)
	}
	if err = p.publish(m, now.Add(500*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if !p.last.Equal(now) {
		t.Fatal("unchanged state rewritten before heartbeat")
	}
	if err = p.publish(m, now.Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	if !p.last.Equal(now.Add(time.Second)) {
		t.Fatal("heartbeat not refreshed")
	}
	if got := readStatus(path, now.Add(6*time.Second)); got.State != "unknown" {
		t.Fatal("stale status accepted", got)
	}
	if got := readStatus(path, now.Add(-2*time.Second)); got.State != "unknown" {
		t.Fatal("future status accepted", got)
	}
	m["nginx"] = status{State: "recovery_required", Starts: 3}
	if err = p.publish(m, now.Add(1100*time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	if got := readStatus(path, now.Add(1100*time.Millisecond)); got.State != "recovery_required" {
		t.Fatal(got)
	}
}

func TestStatusRejectsInvalidEvidence(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "status.json")
	id, err := processID(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	base := statusSnapshot{Version: 1, Published: now, Supervisor: id, Services: map[string]status{"nginx": {State: "running", Starts: 1, Identity: id}}}
	cases := []struct {
		name   string
		mutate func(*statusSnapshot)
	}{
		{"version", func(s *statusSnapshot) { s.Version = 0 }},
		{"producer PID reuse", func(s *statusSnapshot) { s.Supervisor.Started = "1" }},
		{"worker PID reuse", func(s *statusSnapshot) { v := s.Services["nginx"]; v.Identity.Started = "1"; s.Services["nginx"] = v }},
		{"missing PID", func(s *statusSnapshot) {
			v := s.Services["nginx"]
			v.Identity = processIdentity{}
			s.Services["nginx"] = v
		}},
		{"unknown state", func(s *statusSnapshot) { v := s.Services["nginx"]; v.State = "healthy"; s.Services["nginx"] = v }},
		{"missing service", func(s *statusSnapshot) { delete(s.Services, "nginx") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s := base
			s.Services = map[string]status{"nginx": base.Services["nginx"]}
			tc.mutate(&s)
			b, _ := json.Marshal(s)
			if err := os.WriteFile(path, b, 0600); err != nil {
				t.Fatal(err)
			}
			if got := readStatus(path, now); got.State != "unknown" {
				t.Fatal(got)
			}
		})
	}
	b, _ := json.Marshal(base)
	if err = os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(path, 0644); err != nil {
		t.Fatal(err)
	}
	if readStatus(path, now).State != "unknown" {
		t.Fatal("non-private status accepted")
	}
	if err = os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err = os.Symlink(path, link); err != nil {
		t.Fatal(err)
	}
	if readStatus(link, now).State != "unknown" {
		t.Fatal("symlink accepted")
	}
}
