package main

import (
	"context"
	"errors"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
	"github.com/gigabytegrove/npm-improved/v2/persistence"
	"github.com/gigabytegrove/npm-improved/v2/routing"
)

// A category-specific service, never an arbitrary Config-replacement endpoint.
type redirectService struct {
	engine routing.Engine
	open   func(context.Context) (*persistence.Store, error)
}

type redirectList struct {
	Revision int64                    `json:"revision"`
	Hosts    []routing.RedirectRecord `json:"hosts"`
}
type redirectSaveResult struct {
	ID       string `json:"id"`
	Revision int64  `json:"revision"`
}

func (s redirectService) list(ctx context.Context, account identity.Account, session identity.Session) (redirectList, error) {
	if err := identity.Authorize(account, session, identity.ViewServices, time.Now()); err != nil {
		return redirectList{}, err
	}
	store, err := s.open(ctx)
	if err != nil {
		return redirectList{}, errors.Join(routing.ErrActivationDatabase, err)
	}
	snapshot, err := store.Read(ctx)
	if err != nil {
		return redirectList{}, errors.Join(routing.ErrActivationDatabase, err)
	}
	c, err := routing.DecodeConfig(snapshot.Payload)
	if err != nil || snapshot.Revision < 0 {
		return redirectList{}, routing.ErrActivationConflict
	}
	hosts, err := routing.RedirectRecords(c)
	if err != nil {
		return redirectList{}, err
	}
	return redirectList{Revision: snapshot.Revision, Hosts: hosts}, nil
}

func (s redirectService) save(ctx context.Context, account identity.Account, session identity.Session, expected int64, mutation routing.RedirectMutation) (redirectSaveResult, error) {
	if err := identity.Authorize(account, session, identity.ManageServices, time.Now()); err != nil {
		return redirectSaveResult{}, err
	}
	if expected < 0 {
		return redirectSaveResult{}, routing.ErrRedirectInput
	}
	store, err := s.open(ctx)
	if err != nil {
		return redirectSaveResult{}, errors.Join(routing.ErrActivationDatabase, err)
	}
	rev, payload, err := store.ReadActivation(ctx)
	if err != nil {
		return redirectSaveResult{}, errors.Join(routing.ErrActivationDatabase, err)
	}
	if rev != expected {
		return redirectSaveResult{}, routing.ErrActivationConflict
	}
	prior, err := routing.DecodeConfig(payload)
	if err != nil {
		return redirectSaveResult{}, err
	}
	candidate, id, err := routing.ApplyRedirectMutation(prior, mutation)
	if err != nil {
		return redirectSaveResult{}, err
	}
	effective, err := s.engine.VerifiedOperatorRevision(ctx, prior)
	if err != nil {
		return redirectSaveResult{}, err
	}
	adapter, err := store.AuthorizeRedirectActivation(account, session, mutation.Operation, id)
	if err != nil {
		return redirectSaveResult{}, err
	}
	result, err := s.engine.SaveCoordinated(ctx, adapter, expected, effective, prior, candidate)
	if err != nil {
		return redirectSaveResult{}, err
	}
	return redirectSaveResult{ID: id, Revision: result.DatabaseRevision}, nil
}
