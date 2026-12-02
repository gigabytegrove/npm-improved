package persistence

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const SQLiteDirectory = "db"
const SQLiteFilename = "npmi.sqlite3"

var ErrSQLitePath = errors.New("existing SQLite database storage is unavailable or unsafe")

// sqliteExistingConnector validates the private storage on every new connection.
// It never creates directories or a database, changes engine, or follows a
// symlink into another application's data. The data root must be owner-managed;
// concurrent out-of-band file replacement is not a supported recovery workflow.
type sqliteExistingConnector struct {
	driver driver.Driver
	root   string
	dsn    string
}

func newSQLiteExistingConnector(root string, d driver.Driver) (*sqliteExistingConnector, error) {
	if d == nil || !filepath.IsAbs(root) || filepath.Clean(root) != root || root == "/" || strings.ContainsAny(root, "\x00\r\n") {
		return nil, ErrSQLitePath
	}
	path := filepath.Join(root, SQLiteDirectory, SQLiteFilename)
	q := url.Values{"mode": {"rw"}, "cache": {"private"}, "_foreign_keys": {"on"}, "_busy_timeout": {"2000"}, "_synchronous": {"FULL"}}
	u := url.URL{Scheme: "file", Path: path, RawQuery: q.Encode()}
	return &sqliteExistingConnector{driver: d, root: root, dsn: u.String()}, nil
}

func (c *sqliteExistingConnector) Driver() driver.Driver { return c.driver }

func (c *sqliteExistingConnector) checkStorage() error {
	dir := filepath.Join(c.root, SQLiteDirectory)
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil || resolved != dir {
		return ErrSQLitePath
	}
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() || st.Mode().Perm()&0077 != 0 {
		return ErrSQLitePath
	}
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		st, err = os.Lstat(filepath.Join(dir, SQLiteFilename+suffix))
		if suffix != "" && os.IsNotExist(err) {
			continue
		}
		if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 {
			return ErrSQLitePath
		}
		stat, ok := st.Sys().(*syscall.Stat_t)
		if !ok || stat.Nlink != 1 {
			return ErrSQLitePath
		}
	}
	return nil
}

func (c *sqliteExistingConnector) Connect(ctx context.Context) (driver.Conn, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := c.checkStorage(); err != nil {
		return nil, err
	}
	conn, err := c.driver.Open(c.dsn)
	if err != nil {
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

// openSQLiteExistingPool keeps the embedded database connection count bounded.
// Connection is lazy, so an unavailable existing database can recover without
// restarting Admin. Every actual connection is opened in SQLite mode=rw.
func openSQLiteExistingPool(root string, d driver.Driver) (*sql.DB, error) {
	connector, err := newSQLiteExistingConnector(root, d)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxIdleTime(30 * time.Second)
	return db, nil
}
