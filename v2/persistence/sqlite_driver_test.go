package persistence

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// These tests require the actual pinned CGO driver, not a fixture driver.
func TestSQLiteExistingDriverLifecycle(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	root := t.TempDir()
	db, err := OpenSQLiteExistingPool(root)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err = db.PingContext(ctx); !errors.Is(err, ErrSQLitePath) {
		t.Fatalf("missing database: %v", err)
	}
	dir := filepath.Join(root, SQLiteDirectory)
	if _, err = os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("ordinary open created storage")
	}
	if err = os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, SQLiteFilename)
	if err = os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	reader, err := NewRecoveryReader(db, "node-a")
	if err != nil {
		t.Fatal(err)
	}
	if err = reader.Probe(ctx); err == nil {
		t.Fatal("empty database reported initialized")
	}
	var count int
	if err = db.QueryRowContext(ctx, "SELECT COUNT(*) FROM sqlite_schema WHERE name NOT GLOB 'sqlite_*'").Scan(&count); err != nil || count != 0 {
		t.Fatalf("ordinary open provisioned database: %d %v", count, err)
	}
	store, err := ProvisionSQLite(ctx, db, "node-a", InitialAdmin{ID: "admin", Username: "admin", PasswordVerifier: []byte("test fixture only")}, []byte("prior"))
	if err != nil {
		t.Fatal(err)
	}
	if err = reader.Probe(ctx); err != nil {
		t.Fatal(err)
	}
	wrong, err := NewRecoveryReader(db, "node-b")
	if err != nil {
		t.Fatal(err)
	}
	if err = wrong.Probe(ctx); !errors.Is(err, ErrOwnership) {
		t.Fatal("wrong node accepted", err)
	}
	for _, check := range []struct {
		query string
		want  int
	}{{"PRAGMA foreign_keys", 1}, {"PRAGMA synchronous", 2}, {"PRAGMA trusted_schema", 0}, {"PRAGMA cell_size_check", 1}} {
		var n int
		if err = db.QueryRowContext(ctx, check.query).Scan(&n); err != nil || n != check.want {
			t.Fatalf("%s: %d %v", check.query, n, err)
		}
	}
	if _, err = db.ExecContext(ctx, "SELECT load_extension('/nonexistent-npmi-extension')"); err == nil {
		t.Fatal("extension loading unexpectedly permitted")
	}
	if rev, err := store.CompareAndSwap(ctx, 0, []byte("next")); err != nil || rev != 1 {
		t.Fatal(rev, err)
	}
	if err = db.Close(); err != nil {
		t.Fatal(err)
	}
	reopened, err := OpenSQLiteExistingPool(root)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	reader, err = NewRecoveryReader(reopened, "node-a")
	if err != nil {
		t.Fatal(err)
	}
	rev, payload, err := reader.ReadActivation(ctx)
	if err != nil || rev != 1 || string(payload) != "next" {
		t.Fatal(rev, string(payload), err)
	}
}
