package routing

import (
	"bytes"
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestStartupRecovery(t *testing.T) {
	nginx, err := exec.LookPath("nginx")
	if err != nil {
		t.Skip("NGINX unavailable")
	}
	r := transportRuntime(t)
	r.HTTPSPort = 0
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r.Port = l.Addr().(*net.TCPAddr).Port
	l.Close()
	const rev = "11111111111111111111111111111111"
	old, err := Render(r, Config{}, rev)
	if err != nil {
		t.Fatal(err)
	}
	active, journal := filepath.Join(r.Root, "active.conf"), filepath.Join(r.Root, "rollback.conf")
	candidate := []byte("# npmi-revision 22222222222222222222222222222222\ninvalid_candidate;")
	for _, f := range []struct {
		path string
		data []byte
	}{{active, candidate}, {journal, old}} {
		if err = os.WriteFile(f.path, f.data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := PrepareStartup(context.Background(), nginx, active, 3*time.Second)
	if err != nil || p == nil {
		t.Fatalf("prepare: %v", err)
	}
	if b, _ := os.ReadFile(active); !bytes.Equal(b, old) {
		t.Fatal("candidate still active")
	}
	if _, err = os.Stat(journal); err != nil {
		t.Fatal("journal removed before verification")
	}
	if _, err = (Engine{Runtime: r, Nginx: nginx, Timeout: time.Second}).Save(context.Background(), rev, Config{}); err == nil {
		t.Fatal("save acquired startup lock")
	}
	p.Abort()
	if _, err = os.Stat(journal); err != nil {
		t.Fatal("abort lost journal")
	}
	p, err = PrepareStartup(context.Background(), nginx, active, 3*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(nginx, "-c", active, "-g", "daemon off;")
	if err = cmd.Start(); err != nil {
		p.Abort()
		t.Fatal(err)
	}
	defer func() { cmd.Process.Signal(os.Interrupt); cmd.Wait() }()
	if err = p.Confirm(context.Background(), cmd.Process.Pid); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(journal); !os.IsNotExist(err) {
		t.Fatal("journal not cleared")
	}
	if p, err = PrepareStartup(context.Background(), nginx, active, time.Second); p != nil || err == nil {
		t.Fatalf("live managed master must block another launch: %v", err)
	}
}
func TestStartupRejectsCorruptJournal(t *testing.T) {
	nginx, err := exec.LookPath("nginx")
	if err != nil {
		t.Skip("NGINX unavailable")
	}
	r := transportRuntime(t)
	r.HTTPSPort = 0
	active, journal := filepath.Join(r.Root, "active.conf"), filepath.Join(r.Root, "rollback.conf")
	original := []byte("unchanged")
	if err = os.WriteFile(active, original, 0600); err != nil {
		t.Fatal(err)
	}
	for _, bad := range [][]byte{[]byte("bad"), []byte("# npmi-revision 11111111111111111111111111111111\ninvalid_directive;")} {
		if err = os.WriteFile(journal, bad, 0600); err != nil {
			t.Fatal(err)
		}
		if p, err := PrepareStartup(context.Background(), nginx, active, time.Second); p != nil || err == nil {
			t.Fatal("invalid rollback accepted")
		}
		if b, _ := os.ReadFile(active); !bytes.Equal(b, original) {
			t.Fatal("active configuration changed")
		}
		if b, _ := os.ReadFile(journal); !bytes.Equal(b, bad) {
			t.Fatal("rollback journal changed")
		}
	}
}

func TestRevisionSocketSafety(t *testing.T) {
	r := transportRuntime(t)
	e := Engine{Runtime: r}
	path := e.path("revision.sock")
	if err := os.WriteFile(path, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := e.clearStaleRevisionSocket(); err == nil {
		t.Fatal("removed regular file")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: path, Net: "unix"})
	if err != nil {
		t.Fatal(err)
	}
	l.SetUnlinkOnClose(false)
	if err = e.clearStaleRevisionSocket(); err == nil {
		t.Fatal("removed live socket")
	}
	if _, err = os.Lstat(path); err != nil {
		t.Fatal(err)
	}
	l.Close()
	if err = e.clearStaleRevisionSocket(); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("stale socket retained")
	}
}
