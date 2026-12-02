package persistence

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
)

func TestAuditedRedirectActivationOrder(t *testing.T) {
	for _, fail := range []bool{false, true} {
		f := &activationOrderFixture{auditFail: fail}
		db := sql.OpenDB(activationOrderConnector{f})
		s := &Store{db: db, node: "node"}
		a := identity.Account{NodeID: "node", ID: "operator-a", Role: identity.Operator, Enabled: true, Epoch: 1}
		v, _, _, err := identity.NewSession(a, time.Now(), time.Minute, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		id := strings.Repeat("a", 32)
		adapter, err := s.AuthorizeRedirectActivation(a, v, "update", id)
		if err != nil {
			t.Fatal(err)
		}
		if err = adapter.CommitActivation(context.Background(), 4, sha256.Sum256([]byte("prior")), []byte("next")); !errors.Is(err, identity.ErrDenied) || len(f.events) != 0 {
			t.Fatal("audited adapter allowed unfenced direct commit", err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		err = adapter.ActivateAndCommit(ctx, 4, sha256.Sum256([]byte("prior")), []byte("next"), func(context.Context) error {
			f.events = append(f.events, "activate")
			return nil
		})
		cancel()
		_ = db.Close()
		end := "commit"
		if fail {
			end = "rollback"
		}
		want := []string{"begin", "fence", "owner", "authorize", "snapshot", "activate", "authorize", "write", "audit", end}
		if (err != nil) != fail || !reflect.DeepEqual(want, f.events) {
			t.Fatalf("events=%v error=%v expected=%v", f.events, err, want)
		}
		if len(f.auditArgs) != 9 || f.auditArgs[2] != "node" || f.auditArgs[3] != "operator-a" || f.auditArgs[4] != "operator" || f.auditArgs[5] != "redirect.update" || f.auditArgs[6] != "redirect" || f.auditArgs[7] != id || f.auditArgs[8] != int64(5) {
			t.Fatalf("bad audit attribution: %v", f.auditArgs)
		}
	}
}

func TestAuditSQLAtomicityAndRetention(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Fatal(err)
	}
	ddl, err := DDL(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{"ddl": ddl, "version": SchemaVersion, "fence": activationFence, "write": activationWrite, "insert": insertServiceAudit, "prune_select": auditPruneSelect, "prune_delete": auditPruneDelete, "legacy_lock": lockAuditLegacyOwner, "legacy_advance": advanceAuditLegacyVersion})
	if err != nil {
		t.Fatal(err)
	}
	script := `import sqlite3,sys,json,tempfile,pathlib
q=json.load(sys.stdin)
with tempfile.TemporaryDirectory() as d:
 def connect(name):
  c=sqlite3.connect(pathlib.Path(d)/name); c.execute('PRAGMA foreign_keys=ON'); return c
 def seed(c,version):
  c.execute('INSERT INTO npmi_owner VALUES (1,?,?)',('node',version))
  c.execute('INSERT INTO npmi_config VALUES (1,0,?)',(b'prior',))
  c.execute("INSERT INTO npmi_accounts VALUES ('operator-a','operator','operator',1,1,?)",(b'fixture',))
  c.commit()
 def event(at,id,rev):return (at,id,'node','operator-a','operator','redirect.update','redirect','b'*32,rev)
 c=connect('current')
 for sql in q['ddl']:c.execute(sql)
 seed(c,q['version'])
 c.execute('BEGIN');c.execute(q['fence'],('node',q['version']))
 assert c.execute(q['write'],(1,b'next',0)).rowcount==1
 c.execute(q['insert'],event(100,'a'*32,1));c.commit()
 assert c.execute('SELECT actor_id,actor_role,action,resource_id,config_revision,outcome FROM npmi_audit').fetchone()==('operator-a','operator','redirect.update','b'*32,1,'committed')
 c.execute('BEGIN');c.execute(q['fence'],('node',q['version']))
 assert c.execute(q['write'],(2,b'wrong',1)).rowcount==1
 try:
  c.execute(q['insert'],event(200,'a'*32,2));raise AssertionError('duplicate audit event accepted')
 except sqlite3.IntegrityError:c.rollback()
 assert c.execute('SELECT revision,payload FROM npmi_config').fetchone()==(1,b'next')
 assert c.execute('SELECT COUNT(*) FROM npmi_audit').fetchone()==(1,)
 c.execute(q['insert'],event(150,'c'*32,1));c.execute(q['insert'],event(250,'d'*32,1));c.execute("DELETE FROM npmi_accounts WHERE account_id='operator-a'");c.commit()
 assert c.execute('SELECT COUNT(*) FROM npmi_audit').fetchone()==(3,),'actor deletion removed audit evidence'
 c.execute('BEGIN');c.execute(q['fence'],('node',q['version']))
 keys=c.execute(q['prune_select'],(200,1)).fetchall();assert keys==[(100,'a'*32)]
 for at,id in keys:assert c.execute(q['prune_delete'],(at,id,200)).rowcount==1
 c.commit();assert c.execute('SELECT recorded_at FROM npmi_audit ORDER BY recorded_at').fetchall()==[(150,),(250,)]
 c.close()
 c=connect('v2')
 for sql in q['ddl'][:-1]:c.execute(sql)
 seed(c,2)
 c.execute('UPDATE npmi_config SET revision=7');c.commit()
 c.execute('BEGIN');assert c.execute(q['legacy_lock'],('wrong',)).rowcount==0;c.rollback()
 c.execute('BEGIN');assert c.execute(q['legacy_lock'],('node',)).rowcount==1
 try:
  c.execute(q['ddl'][-1]);c.execute(q['ddl'][-1]);raise AssertionError('duplicate DDL accepted')
 except sqlite3.OperationalError:c.rollback()
 assert c.execute('SELECT schema_version FROM npmi_owner').fetchone()==(2,)
 assert c.execute("SELECT COUNT(*) FROM sqlite_schema WHERE name='npmi_audit'").fetchone()==(0,)
 c.execute('BEGIN');c.execute(q['legacy_lock'],('node',));c.execute(q['ddl'][-1]);assert c.execute(q['legacy_advance'],(q['version'],'node')).rowcount==1;c.commit();c.close()
 c=connect('v2');assert c.execute('SELECT node_id,schema_version FROM npmi_owner').fetchone()==('node',q['version'])
 assert c.execute('SELECT revision,payload FROM npmi_config').fetchone()==(7,b'prior')
 assert c.execute('SELECT password_verifier FROM npmi_accounts').fetchone()==(b'fixture',)
 assert c.execute('SELECT COUNT(*) FROM npmi_audit').fetchone()==(0,);c.close()
`
	cmd := exec.Command(python, "-c", script)
	cmd.Stdin = strings.NewReader(string(data))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("SQLite audit qualification: %v\n%s", err, out)
	}
}
