package routing

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

type testResource struct{ id, value string }

func TestResourceCollectionLifecycle(t *testing.T) {
	a, b, c := strings.Repeat("a", 32), strings.Repeat("b", 32), strings.Repeat("c", 32)
	prior := []testResource{{a, "first"}, {b, "second"}}
	idOf := func(r testResource) string { return r.id }
	build := func(id string, fields *string, old *testResource) (testResource, error) {
		if *fields == "invalid" {
			return testResource{}, ErrResourceInput
		}
		return testResource{id, *fields}, nil
	}
	generate := func() (string, error) { return c, nil }
	value := "new"
	next, id, err := mutateResourceCollection(prior, ResourceMutation[string]{Operation: "create", Fields: &value}, idOf, build, generate)
	if err != nil || id != c || len(next) != 3 || next[2] != (testResource{c, "new"}) {
		t.Fatal(next, id, err)
	}
	value = "changed"
	updated, id, err := mutateResourceCollection(next, ResourceMutation[string]{Operation: "update", ID: a, Fields: &value}, idOf, build, generate)
	if err != nil || id != a || updated[0] != (testResource{a, "changed"}) || next[0].value != "first" {
		t.Fatal(updated, id, err)
	}
	deleted, id, err := mutateResourceCollection(updated, ResourceMutation[string]{Operation: "delete", ID: b, ConfirmID: b}, idOf, build, generate)
	if err != nil || id != b || !reflect.DeepEqual(deleted, []testResource{{a, "changed"}, {c, "new"}}) || len(updated) != 3 || !reflect.DeepEqual(prior, []testResource{{a, "first"}, {b, "second"}}) {
		t.Fatal(deleted, id, err)
	}
	for _, tc := range []struct {
		mutation ResourceMutation[string]
		want     error
	}{{ResourceMutation[string]{Operation: "create", ID: a, Fields: &value}, ErrResourceInput}, {ResourceMutation[string]{Operation: "create"}, ErrResourceInput}, {ResourceMutation[string]{Operation: "update", ID: c, Fields: &value}, ErrResourceNotFound}, {ResourceMutation[string]{Operation: "delete", ID: a, ConfirmID: b}, ErrResourceConfirmation}, {ResourceMutation[string]{Operation: "delete", ID: a, ConfirmID: a, Fields: &value}, ErrResourceConfirmation}, {ResourceMutation[string]{Operation: "update", ID: a, ConfirmID: a, Fields: &value}, ErrResourceInput}} {
		if _, _, err := mutateResourceCollection(prior, tc.mutation, idOf, build, generate); !errors.Is(err, tc.want) {
			t.Fatal(tc, err)
		}
	}
	for _, broken := range [][]testResource{{{"", "missing"}}, {{a, "first"}, {a, "duplicate"}}, {{strings.ToUpper(a), "uppercase"}}} {
		if _, _, err := mutateResourceCollection(broken, ResourceMutation[string]{Operation: "create", Fields: &value}, idOf, build, generate); !errors.Is(err, ErrResourceIdentity) {
			t.Fatal("broken identity accepted", err)
		}
	}
	if _, _, err := mutateResourceCollection(prior, ResourceMutation[string]{Operation: "create", Fields: &value}, idOf, build, func() (string, error) { return a, nil }); !errors.Is(err, ErrResourceIdentity) {
		t.Fatal("duplicate generated identity accepted", err)
	}
}
