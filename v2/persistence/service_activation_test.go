package persistence

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
)

func TestServiceActivationRejectInvalidIdentity(t *testing.T) {
	now := time.Now()
	operator := identity.Account{NodeID: "node", ID: "user", Role: identity.Operator, Enabled: true, Epoch: 1}
	v, _, _, err := identity.NewSession(operator, now, time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	// No database operation is executed in the constructor; only identity
	// checks are exercised here. The SQL test below uses a real SQLite engine.
	s := &Store{db: &sql.DB{}, node: "node"}
	if _, err := s.AuthorizeServiceActivation(operator, v); err != nil {
		t.Fatal(err)
	}
	for _, a := range []identity.Account{
		{NodeID: "node", ID: "user", Role: identity.Viewer, Enabled: true, Epoch: 1},
		{NodeID: "other", ID: "user", Role: identity.Operator, Enabled: true, Epoch: 1},
		{NodeID: "node", ID: "user", Role: identity.Operator, Enabled: false, Epoch: 1},
		{NodeID: "node", ID: "user", Role: identity.Operator, Enabled: true, Epoch: 2},
	} {
		if _, err := s.AuthorizeServiceActivation(a, v); !errors.Is(err, identity.ErrDenied) {
			t.Fatalf("accepted invalid identity: %+v, %v", a, err)
		}
	}
	var empty *ServiceActivation
	if err := empty.VerifyActivationAuthorization(context.Background()); !errors.Is(err, identity.ErrDenied) {
		t.Fatal(err)
	}
	if err := empty.CommitActivation(context.Background(), 0, [32]byte{}, []byte("new")); !errors.Is(err, identity.ErrDenied) {
		t.Fatal(err)
	}
	if _, _, err := empty.ReadActivation(context.Background()); !errors.Is(err, identity.ErrDenied) {
		t.Fatal(err)
	}
}

func TestServiceActivationSQL(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("Python SQLite test runtime unavailable")
	}
	ddl, err := DDL(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(struct {
		DDL                       []string
		Fence, Check, Read, Write string
		Version                   int
	}{ddl, activationFence, serviceActivationSession, activationRead, activationWrite, SchemaVersion})
	if err != nil {
		t.Fatal(err)
	}
	script := `import json,sqlite3,tempfile,threading,sys
from pathlib import Path
s=json.load(sys.stdin)
now=500
args=('a'*64,'b'*64,'user',7,'operator',100,1000,now,now,now)
with tempfile.TemporaryDirectory() as d:
 p=Path(d)/'npmi.db'
 a=sqlite3.connect(p,timeout=5,isolation_level=None)
 a.execute('PRAGMA foreign_keys=ON')
 for q in s['DDL']: a.execute(q)
 a.execute('INSERT INTO npmi_owner VALUES (1,?,?)',('node',s['Version']))
 a.execute('INSERT INTO npmi_config VALUES (1,0,?)',(b'old',))
 a.execute("INSERT INTO npmi_accounts VALUES ('user','operator-user','operator',1,7,?)",(b'verifier',))
 a.execute("INSERT INTO npmi_sessions VALUES (?, 'user', 7, ?, 100, 200, 800, 1000, '', 0)",('a'*64,'b'*64))
 def allowed(db=a,params=args): return db.execute(s['Check'],params).fetchone()[0]==1
 assert allowed()
 a.execute('UPDATE npmi_sessions SET last_seen=300,idle_until=900')
 assert allowed(), 'valid renewal rejected'
 for mutation in (
  'DELETE FROM npmi_sessions',
  'UPDATE npmi_accounts SET enabled=0',
  "UPDATE npmi_accounts SET role='viewer'",
  'UPDATE npmi_accounts SET credential_epoch=8',
  'UPDATE npmi_sessions SET credential_epoch=8',
  "UPDATE npmi_sessions SET csrf_hash='wrong'",
  "UPDATE npmi_sessions SET token_hash='wrong'",
  'UPDATE npmi_sessions SET issued_at=101',
  'UPDATE npmi_sessions SET expires_at=1001',
  'UPDATE npmi_sessions SET last_seen=99',
  'UPDATE npmi_sessions SET last_seen=501',
  'UPDATE npmi_sessions SET idle_until=500',
 ):
  a.execute('BEGIN'); a.execute(mutation)
  assert not allowed(), mutation
  a.execute('ROLLBACK')
 assert not allowed(params=args[:7]+(1000,1000,1000)), 'absolute expiration accepted'
 assert allowed()
 for commit in (False,True):
  a.execute('BEGIN'); a.execute(s['Fence'],('node',s['Version']))
  a.execute('DELETE FROM npmi_sessions')
  entered=threading.Event(); done=threading.Event(); result=[]
  def save():
   try:
    with sqlite3.connect(p,timeout=5,isolation_level=None) as b:
     b.execute('BEGIN'); entered.set()
     b.execute(s['Fence'],('node',s['Version']))
     authorized=allowed(b); result.append(authorized)
     if authorized: assert b.execute(s['Write'],(1,b'new',0)).rowcount==1
     b.execute('COMMIT')
   except BaseException as e: result.append(e)
   finally: done.set()
  th=threading.Thread(target=save); th.start()
  try:
   assert entered.wait(2)
   assert not done.wait(.1), 'save bypassed revocation fence'
   a.execute('COMMIT' if commit else 'ROLLBACK')
  finally:
   if a.in_transaction: a.execute('ROLLBACK')
   th.join(6)
  assert not th.is_alive()
  assert result==[not commit],result
  assert a.execute(s['Read']).fetchone()==((1,b'new') if not commit else (0,b'old'))
  if not commit: a.execute('UPDATE npmi_config SET revision=0,payload=?',(b'old',))
 a.close()
`
	cmd := exec.Command(python, "-c", script)
	cmd.Stdin = strings.NewReader(string(data))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("SQLite service authorization: %v\n%s", err, out)
	}
}
