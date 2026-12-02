package routing

import (
	"encoding/hex"
	"errors"
	"slices"
)

var ErrResourceInput = errors.New("invalid service resource operation")
var ErrResourceIdentity = errors.New("service resource identity requires reconciliation")
var ErrResourceNotFound = errors.New("service resource not found")
var ErrResourceConfirmation = errors.New("explicit resource deletion confirmation required")

const maxServiceResources = 4096

type ResourceMutation[F any] struct {
	Operation, ID, ConfirmID string
	Fields                   *F
}

func resourceIDOK(id string) bool {
	if len(id) != 32 {
		return false
	}
	raw, err := hex.DecodeString(id)
	return err == nil && hex.EncodeToString(raw) == id
}

func resourceIdentityIndex[T any](prior []T, idOf func(T) string) (map[string]int, error) {
	if len(prior) > maxServiceResources || idOf == nil {
		return nil, ErrResourceIdentity
	}
	index := make(map[string]int, len(prior))
	for i, item := range prior {
		id := idOf(item)
		if !resourceIDOK(id) {
			return nil, ErrResourceIdentity
		}
		if _, exists := index[id]; exists {
			return nil, ErrResourceIdentity
		}
		index[id] = i
	}
	return index, nil
}

// mutateResourceCollection changes only one named resource. Callers provide a
// category-specific builder/validator and deep-copy nested input fields before
// publication. The existing collection and caller-supplied IDs never mutate.
func mutateResourceCollection[T, F any](prior []T, mutation ResourceMutation[F], idOf func(T) string, build func(string, *F, *T) (T, error), nextID func() (string, error)) ([]T, string, error) {
	index, err := resourceIdentityIndex(prior, idOf)
	if err != nil {
		return nil, "", err
	}
	if build == nil || nextID == nil {
		return nil, "", ErrResourceInput
	}
	if mutation.Operation == "create" {
		if mutation.ID != "" || mutation.ConfirmID != "" || mutation.Fields == nil || len(prior) >= maxServiceResources {
			return nil, "", ErrResourceInput
		}
		id, err := nextID()
		if err != nil {
			return nil, "", err
		}
		if _, exists := index[id]; exists || !resourceIDOK(id) {
			return nil, "", ErrResourceIdentity
		}
		item, err := build(id, mutation.Fields, nil)
		if err != nil {
			return nil, "", err
		}
		if idOf(item) != id {
			return nil, "", ErrResourceIdentity
		}
		return append(slices.Clone(prior), item), id, nil
	}
	if (mutation.Operation != "update" && mutation.Operation != "delete") || !resourceIDOK(mutation.ID) {
		return nil, "", ErrResourceInput
	}
	i, exists := index[mutation.ID]
	if !exists {
		return nil, "", ErrResourceNotFound
	}
	candidate := slices.Clone(prior)
	if mutation.Operation == "delete" {
		if mutation.Fields != nil || mutation.ConfirmID != mutation.ID {
			return nil, "", ErrResourceConfirmation
		}
		return slices.Delete(candidate, i, i+1), mutation.ID, nil
	}
	if mutation.ConfirmID != "" || mutation.Fields == nil {
		return nil, "", ErrResourceInput
	}
	item, err := build(mutation.ID, mutation.Fields, &candidate[i])
	if err != nil {
		return nil, "", err
	}
	if idOf(item) != mutation.ID {
		return nil, "", ErrResourceIdentity
	}
	candidate[i] = item
	return candidate, mutation.ID, nil
}
