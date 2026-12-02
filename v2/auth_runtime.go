package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
)

func (r *databaseRuntime) TouchSession(ctx context.Context, a identity.Account, v identity.Session, now time.Time, idle time.Duration) error {
	store, err := r.openStore(ctx)
	if err != nil {
		return err
	}
	return store.TouchSession(ctx, a, v, now, idle)
}

func configureAuthRuntime(c config) (http.Handler, error) {
	origin := os.Getenv("NPMI_ADMIN_ORIGIN")
	if origin == "" {
		return nil, nil
	}
	if c.Transport != "https" || c.database == nil || c.database.db == nil {
		return nil, errors.New("authentication requires existing SQLite node and HTTPS")
	}
	vault, err := readFactorVault(c.Data)
	if err != nil {
		return nil, err
	}
	guard, err := identity.NewGuard(c.database, origin, false)
	if err != nil {
		return nil, err
	}
	gate, err := identity.NewAttemptGate(time.Minute, 60, 10, 1, 256)
	if err != nil {
		return nil, err
	}
	return newAuthAPI(guard, origin, gate, localAuthBackend{open: c.database.openStore, vault: vault})
}
