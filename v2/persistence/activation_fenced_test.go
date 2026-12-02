package persistence

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"reflect"
	"testing"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
)

// This driver exercises the real database/sql transaction boundary and exact
// SQL dispatch. It is a test fixture, not a substitute for SQL engine tests.
type activationOrderFixture struct {
	events    []string
	checks    int
	deny      int
	stale     bool
	live      bool
	fail      error
	auditFail bool
	auditArgs []driver.Value
}

type activationOrderConnector struct{ f *activationOrderFixture }

func (c activationOrderConnector) Connect(context.Context) (driver.Conn, error) { return c.f, nil }
func (c activationOrderConnector) Driver() driver.Driver                        { return c }
func (c activationOrderConnector) Open(string) (driver.Conn, error)             { return c.f, nil }
func (f *activationOrderFixture) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("unexpected prepare")
}
func (f *activationOrderFixture) Close() error { return nil }
func (f *activationOrderFixture) Begin() (driver.Tx, error) {
	if f.live {
		return nil, errors.New("nested transaction")
	}
	f.live = true
	f.events = append(f.events, "begin")
	return f, nil
}
func (f *activationOrderFixture) Commit() error {
	f.live = false
	f.events = append(f.events, "commit")
	return f.fail
}
func (f *activationOrderFixture) Rollback() error {
	f.live = false
	f.events = append(f.events, "rollback")
	return nil
}
func (f *activationOrderFixture) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if !f.live {
		return nil, errors.New("write outside transaction")
	}
	switch query {
	case activationFence:
		f.events = append(f.events, "fence")
	case activationWrite:
		f.events = append(f.events, "write")
	case insertServiceAudit:
		f.events = append(f.events, "audit")
		for _, arg := range args {
			f.auditArgs = append(f.auditArgs, arg.Value)
		}
		if f.auditFail {
			return nil, errors.New("injected audit write failure")
		}
	default:
		return nil, errors.New("unexpected SQL write")
	}
	return driver.RowsAffected(1), nil
}
func (f *activationOrderFixture) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if !f.live {
		return nil, errors.New("read outside transaction")
	}
	switch query {
	case "SELECT node_id, schema_version FROM npmi_owner WHERE singleton = 1":
		f.events = append(f.events, "owner")
		return &activationOrderRows{values: []driver.Value{"node", int64(SchemaVersion)}}, nil
	case serviceActivationSession:
		f.events = append(f.events, "authorize")
		f.checks++
		count := int64(1)
		if f.checks == f.deny {
			count = 0
		}
		return &activationOrderRows{values: []driver.Value{count}}, nil
	case activationRead:
		f.events = append(f.events, "snapshot")
		rev := int64(4)
		if f.stale {
			rev++
		}
		return &activationOrderRows{values: []driver.Value{rev, []byte("prior")}}, nil
	default:
		return nil, errors.New("unexpected SQL read")
	}
}

type activationOrderRows struct {
	values []driver.Value
	sent   bool
}

func (r *activationOrderRows) Columns() []string { return make([]string, len(r.values)) }
func (r *activationOrderRows) Close() error      { return nil }
func (r *activationOrderRows) Next(dest []driver.Value) error {
	if r.sent {
		return io.EOF
	}
	copy(dest, r.values)
	r.sent = true
	return nil
}

func TestFencedServiceActivationOrder(t *testing.T) {
	callbackErr := errors.New("activation failed")
	for _, tc := range []struct {
		name                   string
		deny                   int
		stale                  bool
		callbackErr, commitErr error
		want                   []string
		wantErr                error
		uncertain              bool
	}{
		{"success", 0, false, nil, nil, []string{"begin", "fence", "owner", "authorize", "snapshot", "activate", "authorize", "write", "commit"}, nil, false},
		{"revoked before activation", 1, false, nil, nil, []string{"begin", "fence", "owner", "authorize", "rollback"}, identity.ErrDenied, false},
		{"expired before commit", 2, false, nil, nil, []string{"begin", "fence", "owner", "authorize", "snapshot", "activate", "authorize", "rollback"}, identity.ErrDenied, false},
		{"stale revision", 0, true, nil, nil, []string{"begin", "fence", "owner", "authorize", "snapshot", "rollback"}, ErrConflict, false},
		{"activation failure", 0, false, callbackErr, nil, []string{"begin", "fence", "owner", "authorize", "snapshot", "activate", "rollback"}, callbackErr, false},
		{"lost commit reply", 0, false, nil, errors.New("lost connection"), []string{"begin", "fence", "owner", "authorize", "snapshot", "activate", "authorize", "write", "commit"}, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &activationOrderFixture{deny: tc.deny, stale: tc.stale, fail: tc.commitErr}
			db := sql.OpenDB(activationOrderConnector{f})
			defer db.Close()
			s := &Store{db: db, node: "node"}
			a := identity.Account{NodeID: "node", ID: "user", Role: identity.Operator, Enabled: true, Epoch: 1}
			v, _, _, err := identity.NewSession(a, time.Now(), time.Minute, time.Hour)
			if err != nil {
				t.Fatal(err)
			}
			adapter, err := s.AuthorizeServiceActivation(a, v)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			err = adapter.ActivateAndCommit(ctx, 4, sha256.Sum256([]byte("prior")), []byte("next"), func(context.Context) error {
				if !f.live {
					t.Fatal("activation escaped transaction")
				}
				f.events = append(f.events, "activate")
				return tc.callbackErr
			})
			errorOK := errors.Is(err, tc.wantErr)
			if tc.uncertain {
				errorOK = err != nil && err.Error() == "database commit outcome requires reconciliation"
			}
			if !errorOK || !reflect.DeepEqual(f.events, tc.want) || f.live {
				t.Fatalf("events=%v error=%v live=%t, want=%v error=%v", f.events, err, f.live, tc.want, tc.wantErr)
			}
		})
	}
}
