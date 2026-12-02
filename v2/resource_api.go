package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
	"github.com/gigabytegrove/npm-improved/v2/persistence"
	"github.com/gigabytegrove/npm-improved/v2/routing"
)

const proxyAPIPath = "/api/v2/proxy-hosts"
const deadHostAPIPath = "/api/v2/404-hosts"
const streamAPIPath = "/api/v2/streams"

func managedServicePath(path string) bool {
	for _, base := range []string{redirectAPIPath, proxyAPIPath, deadHostAPIPath, streamAPIPath} {
		if path == base || strings.HasPrefix(path, base+"/") {
			return true
		}
	}
	return false
}

type resourceBackend[F, R any] interface {
	list(context.Context, identity.Account, identity.Session) (resourceList[R], error)
	save(context.Context, identity.Account, identity.Session, int64, routing.ResourceMutation[F]) (redirectSaveResult, error)
}

type resourceRequest[F any] struct {
	Revision  *int64 `json:"revision"`
	Item      *F     `json:"item"`
	ConfirmID string `json:"confirm_id"`
}

func readResourceRequest[F any](w http.ResponseWriter, r *http.Request) (resourceRequest[F], error) {
	var input resourceRequest[F]
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return input, routing.ErrResourceInput
	}
	r.Body = http.MaxBytesReader(w, r.Body, redirectRequestMax)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&input); err != nil {
		return resourceRequest[F]{}, routing.ErrResourceInput
	}
	if err = decoder.Decode(new(any)); err != io.EOF || input.Revision == nil || *input.Revision < 0 {
		return resourceRequest[F]{}, routing.ErrResourceInput
	}
	return input, nil
}

// The transport is shared, but every installed endpoint has its own typed
// category schema and server-side mutator. There is no arbitrary Config API.
func newResourceAPI[F, R any](guard *identity.Guard, path string, backend resourceBackend[F, R]) (http.Handler, error) {
	if guard == nil || backend == nil || (path != proxyAPIPath && path != deadHostAPIPath && path != streamAPIPath) {
		return nil, errors.New("service management unavailable")
	}
	mux := http.NewServeMux()
	list, err := guard.Require(http.MethodGet, identity.ViewServices, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a, s, ok := identity.AuthorizedRequest(r, identity.ViewServices)
		if !ok {
			redirectError(w, identity.ErrDenied)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		result, err := backend.list(ctx, a, s)
		if err != nil {
			redirectError(w, err)
			return
		}
		redirectJSON(w, http.StatusOK, result)
	}))
	if err != nil {
		return nil, err
	}
	mux.Handle("GET "+path, list)
	for _, route := range []struct{ method, suffix, operation string }{
		{http.MethodPost, "", "create"},
		{http.MethodPut, "/{id}", "update"},
		{http.MethodDelete, "/{id}", "delete"},
	} {
		h, err := guard.Require(route.method, identity.ManageServices, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			a, s, ok := identity.AuthorizedRequest(r, identity.ManageServices)
			if !ok {
				redirectError(w, identity.ErrDenied)
				return
			}
			input, err := readResourceRequest[F](w, r)
			if err != nil {
				redirectError(w, err)
				return
			}
			if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(75 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
				redirectError(w, routing.ErrActivationPending)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
			defer cancel()
			result, err := backend.save(ctx, a, s, *input.Revision, routing.ResourceMutation[F]{Operation: route.operation, ID: r.PathValue("id"), ConfirmID: input.ConfirmID, Fields: input.Item})
			if err != nil {
				redirectError(w, err)
				return
			}
			code := http.StatusOK
			if route.operation == "create" {
				code = http.StatusCreated
			}
			redirectJSON(w, code, result)
		}))
		if err != nil {
			return nil, err
		}
		mux.Handle(route.method+" "+path+route.suffix, h)
	}
	return mux, nil
}

func newManagedServiceMux(guard *identity.Guard, engine routing.Engine, open func(context.Context) (*persistence.Store, error)) (http.Handler, error) {
	if open == nil {
		return nil, errors.New("database service unavailable")
	}
	redirect, err := newRedirectAPI(guard, redirectService{engine: engine, open: open})
	if err != nil {
		return nil, err
	}
	proxy, err := newResourceAPI[routing.ProxyFields, routing.ProxyRecord](guard, proxyAPIPath, resourceService[routing.ProxyFields, routing.ProxyRecord]{engine: engine, open: open, kind: "proxy", records: routing.ProxyRecords, mutate: routing.ApplyProxyMutation})
	if err != nil {
		return nil, err
	}
	dead, err := newResourceAPI[routing.DeadHostFields, routing.DeadHostRecord](guard, deadHostAPIPath, resourceService[routing.DeadHostFields, routing.DeadHostRecord]{engine: engine, open: open, kind: "dead_host", records: routing.DeadHostRecords, mutate: routing.ApplyDeadHostMutation})
	if err != nil {
		return nil, err
	}
	stream, err := newResourceAPI[routing.StreamFields, routing.StreamRecord](guard, streamAPIPath, resourceService[routing.StreamFields, routing.StreamRecord]{engine: engine, open: open, kind: "stream", records: routing.StreamRecords, mutate: routing.ApplyStreamMutation})
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	for path, h := range map[string]http.Handler{redirectAPIPath: redirect, proxyAPIPath: proxy, deadHostAPIPath: dead, streamAPIPath: stream} {
		mux.Handle(path, h)
		mux.Handle(path+"/", h)
	}
	return mux, nil
}
