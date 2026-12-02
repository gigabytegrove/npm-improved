package persistence

import (
	"context"
	"database/sql/driver"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"testing"
)

type sqlitePathTestDriver struct {
	calls int
	dsn   string
}

func (d *sqlitePathTestDriver) Open(dsn string) (driver.Conn, error) {
	d.calls++
	d.dsn = dsn
	return nil, errors.New("fixture stops before opening database")
}

func TestExistingSQLiteStoragePolicy(t *testing.T) {
	root := filepath.Join(t.TempDir(), "data ?#%")
	if err := os.Mkdir(root, 0700); err != nil {
		t.Fatal(err)
	}
	d := &sqlitePathTestDriver{}
	c, err := newSQLiteExistingConnector(root, d)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(c.dsn)
	if err != nil || u.Path != filepath.Join(root, SQLiteDirectory, SQLiteFilename) || u.Query().Get("mode") != "rw" || u.Query().Get("cache") != "private" || u.Query().Get("_foreign_keys") != "on" || u.Query().Get("_busy_timeout") != "2000" || u.Query().Get("_synchronous") != "FULL" {
		t.Fatalf("invalid SQLite connection parameters: %s %v", c.dsn, err)
	}
	bad := func() {
		t.Helper()
		if _, err := c.Connect(context.Background()); !errors.Is(err, ErrSQLitePath) || d.calls != 0 {
			t.Fatalf("unsafe storage opened: calls=%d error=%v", d.calls, err)
		}
	}
	bad()
	dir := filepath.Join(root, SQLiteDirectory)
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	bad()
	path := filepath.Join(dir, SQLiteFilename)
	outside := filepath.Join(root, "outside")
	if err := os.WriteFile(outside, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, path); err != nil {
		t.Fatal(err)
	}
	bad()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(outside, path); err != nil {
		t.Fatal(err)
	}
	bad()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0644); err != nil {
		t.Fatal(err)
	}
	bad()
	if err := os.Chmod(path, 0600); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"-wal", "-shm", "-journal"} {
		if err := os.Symlink(outside, path+suffix); err != nil {
			t.Fatal(err)
		}
		bad()
		if err := os.Remove(path + suffix); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(dir, 0755); err != nil {
		t.Fatal(err)
	}
	bad()
	if err := os.Chmod(dir, 0700); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.Connect(ctx); !errors.Is(err, context.Canceled) || d.calls != 0 {
		t.Fatal("canceled connection reached driver", err)
	}
	if _, err := c.Connect(context.Background()); err == nil || d.calls != 1 || d.dsn != c.dsn {
		t.Fatal("safe connection failed to reach selected driver", err)
	}
	if b, err := os.ReadFile(outside); err != nil || string(b) != "keep" {
		t.Fatal("outside file changed", err)
	}
}

func TestSQLitePoolIsLazy(t *testing.T) {
	root := filepath.Join(t.TempDir(), "missing")
	d := &sqlitePathTestDriver{}
	db, err := openSQLiteExistingPool(root, d)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if d.calls != 0 || db.Stats().MaxOpenConnections != 1 {
		t.Fatal("unexpected eager connection or pool limit")
	}
	if err := db.PingContext(context.Background()); !errors.Is(err, ErrSQLitePath) || d.calls != 0 {
		t.Fatal("missing database reached driver", err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("existing-only pool created missing root")
	}
	for _, path := range []string{"", "relative", "/", "/tmp/../tmp"} {
		if _, err := openSQLiteExistingPool(path, d); !errors.Is(err, ErrSQLitePath) {
			t.Fatal("invalid root accepted", path, err)
		}
	}
}
