package persistence

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"
)

func TestRecoveryDecisionReader(t *testing.T) {
	f := &activationOrderFixture{}
	db := sql.OpenDB(activationOrderConnector{f})
	defer db.Close()
	if _, err := NewRecoveryReader(nil, "node"); !errors.Is(err, ErrUninitialized) {
		t.Fatal(err)
	}
	for _, node := range []string{"", " node", "node "} {
		if _, err := NewRecoveryReader(db, node); !errors.Is(err, ErrUninitialized) {
			t.Fatal(err)
		}
	}
	r, err := NewRecoveryReader(db, "node")
	if err != nil {
		t.Fatal(err)
	}
	if len(f.events) != 0 || r.ActivationNode() != "node" {
		t.Fatal("construction touched database or changed identity")
	}
	if _, ok := any(r).(interface {
		CommitActivation(context.Context, int64, [32]byte, []byte) error
	}); ok {
		t.Fatal("recovery reader exposes mutation")
	}
	rev, payload, err := r.ReadActivation(context.Background())
	if err != nil || rev != 4 || string(payload) != "prior" {
		t.Fatalf("read %d %s %v", rev, payload, err)
	}
	if want := []string{"begin", "fence", "owner", "snapshot", "commit"}; !reflect.DeepEqual(f.events, want) {
		t.Fatalf("unexpected recovery transaction %v", f.events)
	}
	wrong, err := NewRecoveryReader(db, "wrong")
	if err != nil {
		t.Fatal(err)
	}
	f.events = nil
	if _, _, err = wrong.ReadActivation(context.Background()); !errors.Is(err, ErrOwnership) {
		t.Fatal(err)
	}
	if want := []string{"begin", "fence", "owner", "rollback"}; !reflect.DeepEqual(f.events, want) {
		t.Fatalf("wrong owner reached snapshot %v", f.events)
	}
	var nilReader *RecoveryReader
	if nilReader.ActivationNode() != "" {
		t.Fatal("nil reader has identity")
	}
	if _, _, err = nilReader.ReadActivation(context.Background()); !errors.Is(err, ErrUninitialized) {
		t.Fatal(err)
	}
}
