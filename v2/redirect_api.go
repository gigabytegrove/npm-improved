package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
	"github.com/gigabytegrove/npm-improved/v2/persistence"
	"github.com/gigabytegrove/npm-improved/v2/routing"
)

const redirectAPIPath = "/api/v2/redirection-hosts"
const redirectRequestMax = 128 << 10

type redirectBackend interface {
	list(context.Context, identity.Account, identity.Session) (redirectList, error)
	save(context.Context, identity.Account, identity.Session, int64, routing.RedirectMutation) (redirectSaveResult, error)
}

type redirectRequest struct {
	Revision  *int64                  `json:"revision"`
	Host      *routing.RedirectFields `json:"host"`
	ConfirmID string                  `json:"confirm_id"`
}

func redirectJSON(w http.ResponseWriter, code int, data any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(data)
}

func redirectError(w http.ResponseWriter, err error) {
	code, message := http.StatusUnprocessableEntity, "save_not_verified"
	switch {
	case errors.Is(err, identity.ErrDenied), errors.Is(err, identity.ErrElevation):
		code, message = http.StatusForbidden, "authorization_denied"
	case errors.Is(err, routing.ErrRedirectInput), errors.Is(err, routing.ErrRedirectConfirmation), errors.Is(err, routing.ErrResourceInput), errors.Is(err, routing.ErrResourceConfirmation):
		code, message = http.StatusBadRequest, "invalid_request_or_confirmation"
	case errors.Is(err, routing.ErrRedirectNotFound), errors.Is(err, routing.ErrResourceNotFound):
		code, message = http.StatusNotFound, "host_not_found"
	case errors.Is(err, routing.ErrActivationPending), errors.Is(err, routing.ErrActivationDatabase), errors.Is(err, persistence.ErrUninitialized), errors.Is(err, persistence.ErrOwnership):
		code, message = http.StatusServiceUnavailable, "database_or_activation_unavailable"
	case errors.Is(err, routing.ErrActivationConflict), errors.Is(err, routing.ErrRedirectIdentity), errors.Is(err, routing.ErrResourceIdentity), errors.Is(err, persistence.ErrConflict):
		code, message = http.StatusConflict, "revision_or_identity_conflict"
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		code, message = http.StatusServiceUnavailable, "operation_not_verified"
	}
	// Never return SQL, filesystem, generated NGINX or credential diagnostics.
	redirectJSON(w, code, map[string]string{"error": message})
}

func readRedirectRequest(w http.ResponseWriter, r *http.Request) (redirectRequest, error) {
	var input redirectRequest
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		return input, routing.ErrRedirectInput
	}
	r.Body = http.MaxBytesReader(w, r.Body, redirectRequestMax)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&input); err != nil {
		return redirectRequest{}, routing.ErrRedirectInput
	}
	if err = decoder.Decode(new(any)); err != io.EOF || input.Revision == nil || *input.Revision < 0 {
		return redirectRequest{}, routing.ErrRedirectInput
	}
	return input, nil
}

// newRedirectAPI protects every method with the actual persistent-session
// guard. The backend accepts only category fields and stable IDs, never raw
// directives or client-supplied account/role/attribution metadata.
func newRedirectAPI(guard *identity.Guard, backend redirectBackend) (http.Handler, error) {
	if guard == nil || backend == nil {
		return nil, errors.New("redirect management unavailable")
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
	mux.Handle("GET "+redirectAPIPath, list)
	for _, route := range []struct{ method, path, operation string }{
		{http.MethodPost, redirectAPIPath, "create"},
		{http.MethodPut, redirectAPIPath + "/{id}", "update"},
		{http.MethodDelete, redirectAPIPath + "/{id}", "delete"},
	} {
		h, err := guard.Require(route.method, identity.ManageServices, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			a, s, ok := identity.AuthorizedRequest(r, identity.ManageServices)
			if !ok {
				redirectError(w, identity.ErrDenied)
				return
			}
			input, err := readRedirectRequest(w, r)
			if err != nil {
				redirectError(w, err)
				return
			}
			// Keep the response deadline bounded but long enough for the verified
			// transaction and its reconciliation. Ordinary reads stay short.
			if err := http.NewResponseController(w).SetWriteDeadline(time.Now().Add(75 * time.Second)); err != nil && !errors.Is(err, http.ErrNotSupported) {
				redirectError(w, routing.ErrActivationPending)
				return
			}
			ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
			defer cancel()
			result, err := backend.save(ctx, a, s, *input.Revision, routing.RedirectMutation{Operation: route.operation, ID: r.PathValue("id"), ConfirmID: input.ConfirmID, Fields: input.Host})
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
		mux.Handle(route.method+" "+route.path, h)
	}
	return mux, nil
}
