package persistence

import (
	"database/sql"
	"database/sql/driver"
	"errors"

	"github.com/mattn/go-sqlite3"
)

// OpenSQLiteExistingPool opens only the approved embedded SQLite engine. A
// missing database is an unavailable existing database, never first-run setup.
// Build with CGO enabled and sqlite_omit_load_extension for qualification.
func OpenSQLiteExistingPool(root string) (*sql.DB, error) {
	_, number, _ := sqlite3.Version()
	if number < 3054001 {
		return nil, errors.New("SQLite core version is below the development security baseline")
	}
	d := &sqlite3.SQLiteDriver{ConnectHook: func(conn *sqlite3.SQLiteConn) error {
		for _, pragma := range []string{"PRAGMA trusted_schema=OFF", "PRAGMA cell_size_check=ON"} {
			if _, err := conn.Exec(pragma, nil); err != nil {
				return err
			}
		}
		for _, check := range []struct {
			query string
			want  int64
		}{{"PRAGMA foreign_keys", 1}, {"PRAGMA synchronous", 2}, {"PRAGMA trusted_schema", 0}, {"PRAGMA cell_size_check", 1}} {
			rows, err := conn.Query(check.query, nil)
			if err != nil {
				return err
			}
			value := make([]driver.Value, 1)
			err = rows.Next(value)
			closeErr := rows.Close()
			if err != nil || closeErr != nil || value[0] != check.want {
				return errors.New("SQLite connection safety settings could not be verified")
			}
		}
		return nil
	}}
	return openSQLiteExistingPool(root, d)
}
