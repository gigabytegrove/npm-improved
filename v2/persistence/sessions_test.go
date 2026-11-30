package persistence

import (
	"bytes"
	"encoding/json"
	"github.com/gigabytegrove/npm-improved/v2/identity"
	"os/exec"
	"testing"
	"time"
)

func TestSessionDigest(t *testing.T) {
	a := identity.Account{NodeID: "n", ID: "a", Role: identity.Viewer, Enabled: true, Epoch: 1}
	s, token, _, e := identity.NewSession(a, time.Now(), time.Hour, time.Hour)
	if e != nil {
		t.Fatal(e)
	}
	h, e := tokenHash(token)
	if e != nil {
		t.Fatal(e)
	}
	d, e := hash32(h)
	if e != nil || d != s.TokenHash {
		t.Fatal("digest mismatch")
	}
	for _, v := range []string{"", token + "=", "invalid"} {
		if _, e := tokenHash(v); e == nil {
			t.Fatal("invalid token accepted")
		}
	}
}
func TestSQLiteSessionStatements(t *testing.T) {
	python, e := exec.LookPath("python3")
	if e != nil {
		t.Skip("SQLite statement harness unavailable")
	}
	ddl, e := DDL(SQLite)
	if e != nil {
		t.Fatal(e)
	}
	data, e := json.Marshal(struct {
		DDL                                              []string
		Insert, Select, Delete, PruneSelect, PruneDelete string
	}{ddl, insertSession, selectSession, deleteSession, pruneSelect, pruneDelete})
	if e != nil {
		t.Fatal(e)
	}
	script := `import sqlite3,json,sys,tempfile,pathlib
q=json.load(sys.stdin)
with tempfile.TemporaryDirectory() as d:
 p=pathlib.Path(d)/'session.db'; c=sqlite3.connect(p);c.execute('PRAGMA foreign_keys=ON')
 for ddl in q['DDL']: c.execute(ddl)
 c.execute("INSERT INTO npmi_owner VALUES (1,'n',1)")
 c.execute("INSERT INTO npmi_accounts VALUES ('a','user','operator',1,1,?)",(b'test',))
 def insert(h,epoch=1,role='operator',idle=10): return c.execute(q['Insert'],(h,'c'*64,1,1,idle,20,'',0,'a',epoch,role)).rowcount
 assert insert('a'*64)==1
 assert insert('b'*64,epoch=2)==0
 assert insert('b'*64,role='viewer')==0
 assert insert('b'*64,idle=3)==1
 c.commit();c.close();c=sqlite3.connect(p);c.execute('PRAGMA foreign_keys=ON')
 assert c.execute(q['Select'],('a'*64,)).fetchone()[:5]==('a','operator',1,1,1)
 assert c.execute(q['PruneSelect'],(4,4,1)).fetchall()==[('b'*64,)]
 assert c.execute(q['PruneDelete'],('a'*64,4,4)).rowcount==0
 assert c.execute(q['PruneDelete'],('b'*64,4,4)).rowcount==1
 c.execute("UPDATE npmi_accounts SET credential_epoch=2 WHERE account_id='a'")
 assert c.execute(q['Select'],('a'*64,)).fetchone()[:5]==('a','operator',1,2,1)
 assert c.execute(q['PruneDelete'],('a'*64,4,4)).rowcount==1
 assert insert('d'*64,epoch=2)==1
 assert c.execute(q['Delete'],('d'*64,)).rowcount==1
 assert c.execute(q['Delete'],('d'*64,)).rowcount==0
 c.commit();c.close()
`
	cmd := exec.Command(python, "-c", script)
	cmd.Stdin = bytes.NewReader(data)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("SQLite statement test: %v: %s", e, out)
	}
}
