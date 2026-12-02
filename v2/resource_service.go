package main

import (
	"context"
	"errors"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
	"github.com/gigabytegrove/npm-improved/v2/persistence"
	"github.com/gigabytegrove/npm-improved/v2/routing"
)

type resourceList[R any] struct {
	Revision int64 `json:"revision"`
	Items    []R    `json:"items"`
}

type resourceService[F, R any] struct {
	engine  routing.Engine
	open    func(context.Context) (*persistence.Store, error)
	kind    string
	records func(routing.Config) ([]R, error)
	mutate  func(routing.Config, routing.ResourceMutation[F]) (routing.Config, string, error)
}

func (s resourceService[F, R]) list(ctx context.Context, account identity.Account, session identity.Session) (resourceList[R], error) {
	var zero resourceList[R]
	if err := identity.Authorize(account, session, identity.ViewServices, time.Now()); err != nil {
		return zero, err
	}
	store, err := s.open(ctx)
	if err != nil {
		return zero, errors.Join(routing.ErrActivationDatabase, err)
	}
	snapshot, err := store.Read(ctx)
	if err != nil {
		return zero, errors.Join(routing.ErrActivationDatabase, err)
	}
	c, err := routing.DecodeConfig(snapshot.Payload)
	if err != nil || snapshot.Revision < 0 {
		return zero, routing.ErrActivationConflict
	}
	items, err := s.records(c)
	if err != nil {
		return zero, err
	}
	return resourceList[R]{Revision: snapshot.Revision, Items: items}, nil
}

func (s resourceService[F, R]) save(ctx context.Context, account identity.Account, session identity.Session, expected int64, mutation routing.ResourceMutation[F]) (redirectSaveResult, error) {
	if err := identity.Authorize(account, session, identity.ManageServices, time.Now()); err != nil {
		return redirectSaveResult{}, err
	}
	if expected < 0 {
		return redirectSaveResult{}, routing.ErrResourceInput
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
	candidate, id, err := s.mutate(prior, mutation)
	if err != nil {
		return redirectSaveResult{}, err
	}
	effective, err := s.engine.VerifiedOperatorRevision(ctx, prior)
	if err != nil {
		return redirectSaveResult{}, err
	}
	adapter, err := store.AuthorizeRoutingActivation(account, session, s.kind, mutation.Operation, id)
	if err != nil {
		return redirectSaveResult{}, err
	}
	result, err := s.engine.SaveCoordinated(ctx, adapter, expected, effective, prior, candidate)
	if err != nil {
		return redirectSaveResult{}, err
	}
	return redirectSaveResult{ID: id, Revision: result.DatabaseRevision}, nil
}
