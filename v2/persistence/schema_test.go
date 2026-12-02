package persistence

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

func TestDDL(t *testing.T) {
	for _, d := range []Dialect{SQLite, MySQL, MariaDB} {
		v, e := DDL(d)
		if e != nil || len(v) != 8 {
			t.Fatal(d, e)
		}
		for _, q := range v {
			if strings.Contains(q, "IF NOT EXISTS") || strings.Contains(q, "DROP TABLE") {
				t.Fatal("implicit destructive provisioning")
			}
			if d != SQLite && !strings.HasSuffix(q, "ENGINE=InnoDB") {
				t.Fatal("nontransactional engine")
			}
		}
	}
	if _, e := DDL("postgres"); e == nil {
		t.Fatal("unsupported engine accepted")
	}
}

func TestSQLiteSchema(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("Python SQLite test harness unavailable")
	}
	schema, err := DDL(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(map[string]any{"ddl": schema, "version": SchemaVersion})
	if err != nil {
		t.Fatal(err)
	}
	script := `import sqlite3,sys,json,tempfile,pathlib
with tempfile.TemporaryDirectory() as d:
 p=pathlib.Path(d)/'npmi.sqlite'
 c=sqlite3.connect(p);c.execute('PRAGMA foreign_keys=ON')
 config=json.load(sys.stdin)
 for q in config['ddl']: c.execute(q)
 c.execute("INSERT INTO npmi_owner VALUES (1,'node-a',?)",(config['version'],))
 c.execute("INSERT INTO npmi_config VALUES (1,0,?)",(b'original',))
 c.execute("INSERT INTO npmi_accounts VALUES ('a','user','administrator',1,1,?)",(b'test-verifier',))
 c.execute("INSERT INTO npmi_sessions VALUES (?,?,?,?,?,?,?,?,?,?)",('1'*64,'a',1,'2'*64,1,1,10,20,'',0));c.commit()
 assert c.execute('UPDATE npmi_config SET revision=?,payload=? WHERE singleton=1 AND revision=?',(1,b'new',0)).rowcount==1
 c.commit()
 assert c.execute('UPDATE npmi_config SET revision=?,payload=? WHERE singleton=1 AND revision=?',(1,b'stale',0)).rowcount==0
 c.rollback()
 for q in ["INSERT INTO npmi_owner VALUES (2,'node-b',1)","UPDATE npmi_accounts SET role='root'","UPDATE npmi_accounts SET credential_epoch=0","UPDATE npmi_sessions SET account_id='missing'"]:
  try: c.execute(q); raise AssertionError('constraint not enforced: '+q)
  except sqlite3.IntegrityError: c.rollback()
 c.close();c=sqlite3.connect(p);c.execute('PRAGMA foreign_keys=ON')
 assert c.execute('SELECT revision,payload FROM npmi_config').fetchone()==(1,b'new')
 assert c.execute('SELECT node_id FROM npmi_owner').fetchone()==('node-a',)
 c.execute("DELETE FROM npmi_accounts WHERE account_id='a'");c.commit()
 assert c.execute('SELECT COUNT(*) FROM npmi_sessions').fetchone()==(0,)
 c.close()
`
	cmd := exec.Command(python, "-c", script)
	cmd.Stdin = bytes.NewReader(data)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("SQLite qualification: %v: %s", e, out)
	}
}
