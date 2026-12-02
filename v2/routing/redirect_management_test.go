package routing

import (
	"bytes"
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestRedirectResourceLifecycle(t *testing.T) {
	prior := Config{Proxies: []Proxy{{Names: []string{"unrelated.test"}, Pool: Pool{Backends: []Backend{{Address: "127.0.0.1", Port: 8080}}}}}, DeadHosts: []Dead{{Names: []string{"gone.test"}}}, AccessLists: map[string]AccessList{"lan": {Allow: []string{"10.0.0.0/8"}}}}
	before, err := EncodeConfig(prior)
	if err != nil {
		t.Fatal(err)
	}
	fields := &RedirectFields{Names: []string{"Service.Test"}, Destination: "https://target.test/", Code: 302, ErrorPages: map[int]string{404: "not-found"}}
	candidate, id, err := ApplyRedirectMutation(prior, RedirectMutation{Operation: "create", Fields: fields})
	if err != nil || !revisionPattern.MatchString(id) || len(candidate.Redirects) != 1 || candidate.Redirects[0].ID != id || candidate.Redirects[0].Names[0] != "service.test" {
		t.Fatal(candidate.Redirects, id, err)
	}
	if !reflect.DeepEqual(prior.Proxies, candidate.Proxies) || !reflect.DeepEqual(prior.DeadHosts, candidate.DeadHosts) || !reflect.DeepEqual(prior.AccessLists, candidate.AccessLists) {
		t.Fatal("redirect create modified unrelated category")
	}
	if after, _ := EncodeConfig(prior); !bytes.Equal(before, after) || fields.Names[0] != "Service.Test" {
		t.Fatal("caller-owned snapshot or input changed")
	}
	fields.Destination = "https://changed.test/"
	fields.Disabled = true
	updated, got, err := ApplyRedirectMutation(candidate, RedirectMutation{Operation: "update", ID: id, Fields: fields})
	if err != nil || got != id || updated.Redirects[0].ID != id || !updated.Redirects[0].Disabled || candidate.Redirects[0].Disabled {
		t.Fatal("update did not preserve identity", err)
	}
	records, err := RedirectRecords(updated)
	if err != nil || len(records) != 1 || records[0].ID != id || records[0].Destination != fields.Destination {
		t.Fatal(records, err)
	}
	records[0].Names[0] = "mutated.test"
	records[0].ErrorPages[404] = "mutated"
	if updated.Redirects[0].Names[0] != "service.test" || updated.Redirects[0].ErrorPages[404] != "not-found" {
		t.Fatal("readback exposed mutable configuration")
	}
	for _, bad := range []RedirectMutation{{Operation: "delete", ID: id}, {Operation: "delete", ID: id, ConfirmID: strings.Repeat("b", 32)}, {Operation: "delete", ID: id, ConfirmID: id, Fields: fields}} {
		if _, _, err = ApplyRedirectMutation(updated, bad); !errors.Is(err, ErrRedirectConfirmation) {
			t.Fatal("unconfirmed deletion accepted", err)
		}
	}
	deleted, got, err := ApplyRedirectMutation(updated, RedirectMutation{Operation: "delete", ID: id, ConfirmID: id})
	if err != nil || got != id || len(deleted.Redirects) != 0 || len(updated.Redirects) != 1 || !reflect.DeepEqual(deleted.Proxies, prior.Proxies) {
		t.Fatal("delete failed or changed unrelated objects", err)
	}
}

func TestRedirectResourceRejections(t *testing.T) {
	id := strings.Repeat("a", 32)
	for _, c := range []Config{{Redirects: []Redirect{{}}}, {Redirects: []Redirect{{ID: id}, {ID: id}}}} {
		if _, err := RedirectRecords(c); !errors.Is(err, ErrRedirectIdentity) {
			t.Fatal("unresolved identity accepted", err)
		}
		if _, _, err := ApplyRedirectMutation(c, RedirectMutation{Operation: "create"}); !errors.Is(err, ErrRedirectIdentity) {
			t.Fatal("mutation overwrote unresolved identity", err)
		}
	}
	for _, fields := range []RedirectFields{{Names: []string{"x.test"}, Destination: "https://user:password@target.test/", Code: 302}, {Names: []string{"x.test", "X.TEST"}, Destination: "https://target.test/", Code: 302}, {Names: []string{"x.test"}, Destination: "javascript:bad", Code: 302}, {Names: []string{"x.test"}, Destination: "https://target.test/", Code: 200}, {Names: []string{"x.test"}, Destination: "https://target.test/", Code: 302, ForceSSL: true}} {
		if _, _, err := ApplyRedirectMutation(Config{}, RedirectMutation{Operation: "create", Fields: &fields}); !errors.Is(err, ErrRedirectInput) {
			t.Fatal("invalid input accepted", fields, err)
		}
	}
	if _, _, err := ApplyRedirectMutation(Config{}, RedirectMutation{Operation: "update", ID: id}); !errors.Is(err, ErrRedirectNotFound) {
		t.Fatal("missing update identity accepted", err)
	}
}

func TestDecodeCanonicalOperatorSnapshot(t *testing.T) {
	c := Config{Redirects: []Redirect{{ID: strings.Repeat("a", 32), Names: []string{"service.test"}, Destination: "https://target.test/", Code: 302}}}
	b, err := EncodeConfig(c)
	if err != nil {
		t.Fatal(err)
	}
	got, err := DecodeConfig(b)
	if err != nil || !reflect.DeepEqual(got, c) {
		t.Fatal("canonical decode failed", err)
	}
	for _, raw := range [][]byte{nil, []byte("null"), []byte("{}"), []byte("{\"Unknown\":1}"), append(bytes.Clone(b), '\n'), append([]byte("{\"Redirects\":null,"), b[1:]...)} {
		if _, err := DecodeConfig(raw); !errors.Is(err, ErrActivationConflict) {
			t.Fatal("noncanonical configuration accepted", string(raw), err)
		}
	}
}
