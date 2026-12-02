package main

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
	"github.com/gigabytegrove/npm-improved/v2/persistence"
	"github.com/gigabytegrove/npm-improved/v2/routing"
)

func (r *databaseRuntime) openStore(ctx context.Context) (*persistence.Store, error) {
	if r == nil || r.db == nil || r.node == "" {
		return nil, persistence.ErrUninitialized
	}
	return persistence.OpenExisting(ctx, r.db, r.node)
}

// LoadSession reopens the existing node-bound store logically on each request,
// never caches account state, and never falls back to an in-memory session.
func (r *databaseRuntime) LoadSession(ctx context.Context, token string, now time.Time) (identity.Account, identity.Session, error) {
	store, err := r.openStore(ctx)
	if err != nil {
		return identity.Account{}, identity.Session{}, err
	}
	return store.LoadSession(ctx, token, now)
}

// configureRedirectRuntime is an opt-in development endpoint for an existing
// node and existing sessions. It does not provision or enable a login bypass.
// Listener settings must match the existing rendered configuration at Save.
func configureRedirectRuntime(c config) (http.Handler, error) {
	origin := os.Getenv("NPMI_ADMIN_ORIGIN")
	if origin == "" {
		return nil, nil
	}
	u, err := url.Parse(origin)
	if err != nil || u.Scheme != c.Transport || c.database == nil || c.database.db == nil {
		return nil, errors.New("invalid redirection management configuration")
	}
	runtime, err := trafficRuntime(c)
	if err != nil {
		return nil, err
	}
	guard, err := identity.NewGuard(c.database, origin, c.Transport == "http")
	if err != nil {
		return nil, err
	}
	guard, err = guard.WithIdleRenewal(authIdle, time.Minute)
	if err != nil {
		return nil, err
	}
	return newRedirectAPI(guard, redirectService{engine: routing.Engine{Runtime: runtime, Nginx: c.Nginx, Timeout: databaseRecoveryTimeout}, open: c.database.openStore})
}

// trafficRuntime is shared by setup and the actual operator service.
func trafficRuntime(c config) (routing.Runtime, error) {
	bind, err := netip.ParseAddr(os.Getenv("NPMI_HTTP_BIND"))
	if err != nil {
		return routing.Runtime{}, errors.New("explicit HTTP binding required for development service management")
	}
	port, err := strconv.Atoi(os.Getenv("NPMI_HTTP_PORT"))
	if err != nil || port < 1 || port > 65535 {
		return routing.Runtime{}, errors.New("explicit HTTP port required for development service management")
	}
	runtime := routing.Runtime{Root: filepath.Dir(c.Conf), Bind: bind, Port: port, StreamModule: os.Getenv("NPMI_STREAM_MODULE")}
	httpsBind, httpsPort := os.Getenv("NPMI_HTTPS_BIND"), os.Getenv("NPMI_HTTPS_PORT")
	if httpsBind != "" || httpsPort != "" {
		runtime.HTTPSBind, err = netip.ParseAddr(httpsBind)
		if err != nil {
			return routing.Runtime{}, errors.New("invalid HTTPS binding")
		}
		runtime.HTTPSPort, err = strconv.Atoi(httpsPort)
		if err != nil || runtime.HTTPSPort < 1 || runtime.HTTPSPort > 65535 {
			return routing.Runtime{}, errors.New("invalid HTTPS port")
		}
	}
	if _, err = routing.Render(runtime, routing.Config{}, strings.Repeat("0", 32)); err != nil {
		return routing.Runtime{}, errors.New("invalid traffic runtime configuration")
	}
	return runtime, nil
}
