package persistence

import (
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestProvisionSeedValidation(t *testing.T) {
	a := InitialAdmin{ID: "a", Username: "admin", PasswordVerifier: []byte("test-verifier")}
	if !validSeed("node", a, []byte("{}")) {
		t.Fatal("valid seed rejected")
	}
	for _, n := range []string{"", " node", strings.Repeat("n", 65)} {
		if validSeed(n, a, []byte("{}")) {
			t.Fatal("bad node accepted")
		}
	}
	for _, bad := range []InitialAdmin{{}, {ID: "a", Username: "admin"}, {ID: "a", Username: " admin", PasswordVerifier: []byte("test")}} {
		if validSeed("node", bad, []byte("{}")) {
			t.Fatal("bad administrator accepted")
		}
	}
	if validSeed("node", a, nil) || validSeed("node", a, make([]byte, (16<<20)+1)) {
		t.Fatal("invalid payload accepted")
	}
	if _, e := ProvisionSQLite(context.Background(), nil, "node", a, []byte("{}")); e == nil {
		t.Fatal("nil database accepted")
	}
}

func TestSQLiteLifecycleTransactions(t *testing.T) {
	python, e := exec.LookPath("python3")
	if e != nil {
		t.Fatal(e)
	}
	ddl, e := DDL(SQLite)
	if e != nil {
		t.Fatal(e)
	}
	data, e := json.Marshal(map[string]any{"ddl": ddl, "factors": append(factorDDL("BLOB", "INTEGER", ""), auditDDL("INTEGER", "")), "empty": sqliteEmpty, "owner": insertOwner, "config": insertInitialConfig, "admin": insertInitialAdmin, "lock": lockLegacyOwner, "advance": advanceLegacyVersion, "version": SchemaVersion})
	if e != nil {
		t.Fatal(e)
	}
	script := `import sqlite3,sys,json,tempfile,pathlib
q=json.load(sys.stdin)
with tempfile.TemporaryDirectory() as d:
 def connect(name):
  c=sqlite3.connect(pathlib.Path(d)/name);c.execute('PRAGMA foreign_keys=ON');return c
 def seed(c,version):
  c.execute(q['owner'],('node',version));c.execute(q['config'],(b'original',));c.execute(q['admin'],('a','admin',b'verifier'))
 c=connect('fresh')
 assert c.execute(q['empty']).fetchone()==(0,)
 c.execute('CREATE TABLE sqliteX (id INTEGER)');assert c.execute(q['empty']).fetchone()==(1,)
 c.execute('DROP TABLE sqliteX');c.commit()
 assert c.execute(q['empty']).fetchone()==(0,)
 c.execute('BEGIN')
 try:
  for sql in q['ddl']:c.execute(sql)
  seed(c,q['version'])
  c.execute(q['admin'],('a','duplicate',b'verifier'))
  raise AssertionError('duplicate account accepted')
 except sqlite3.IntegrityError:c.rollback()
 assert c.execute(q['empty']).fetchone()==(0,)
 c.execute('BEGIN')
 for sql in q['ddl']:c.execute(sql)
 seed(c,q['version']);c.commit();c.close()
 c=connect('fresh')
 assert c.execute(q['empty']).fetchone()[0]>0
 assert c.execute('SELECT node_id,schema_version FROM npmi_owner').fetchone()==('node',q['version'])
 assert c.execute('SELECT revision,payload FROM npmi_config').fetchone()==(0,b'original')
 assert c.execute('SELECT role,enabled,credential_epoch,password_verifier FROM npmi_accounts').fetchone()==('administrator',1,1,b'verifier')
 assert c.execute('SELECT COUNT(*) FROM npmi_factor_policy').fetchone()==(0,)
 c.close()
 c=connect('legacy')
 c.execute('BEGIN')
 for sql in q['ddl'][:4]:c.execute(sql)
 seed(c,1)
 c.execute('UPDATE npmi_config SET revision=17')
 c.execute('INSERT INTO npmi_sessions VALUES (?,?,?,?,?,?,?,?,?,?)',('1'*64,'a',1,'2'*64,1,1,10,20,'',0))
 c.commit()
 c.execute('BEGIN')
 assert c.execute(q['lock'],('other',)).rowcount==0
 c.rollback()
 c.execute('BEGIN')
 assert c.execute(q['lock'],('node',)).rowcount==1
 try:
  c.execute(q['factors'][0]);c.execute(q['factors'][0]);raise AssertionError('partial duplicate accepted')
 except sqlite3.OperationalError:c.rollback()
 assert c.execute('SELECT schema_version FROM npmi_owner').fetchone()==(1,)
 assert c.execute("SELECT COUNT(*) FROM sqlite_schema WHERE name='npmi_totp'").fetchone()==(0,)
 c.execute('BEGIN')
 assert c.execute(q['lock'],('node',)).rowcount==1
 for sql in q['factors']:c.execute(sql)
 assert c.execute(q['advance'],(q['version'],'node')).rowcount==1
 c.commit();c.close()
 c=connect('legacy')
 assert c.execute('SELECT node_id,schema_version FROM npmi_owner').fetchone()==('node',q['version'])
 assert c.execute('SELECT revision,payload FROM npmi_config').fetchone()==(17,b'original')
 assert c.execute('SELECT account_id,username,password_verifier FROM npmi_accounts').fetchone()==('a','admin',b'verifier')
 assert c.execute('SELECT token_hash FROM npmi_sessions').fetchone()==('1'*64,)
 for table in ('npmi_totp','npmi_recovery_codes','npmi_factor_policy','npmi_audit'):assert c.execute('SELECT COUNT(*) FROM '+table).fetchone()==(0,)
 assert c.execute(q['lock'],('node',)).rowcount==0
 c.rollback();c.close()
`
	cmd := exec.Command(python, "-c", script)
	cmd.Stdin = bytes.NewReader(data)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("SQLite lifecycle SQL: %v: %s", e, out)
	}
}
