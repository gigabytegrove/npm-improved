package persistence

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"testing"
)

func TestSQLiteSessionRenewalSQL(t *testing.T) {
	python, e := exec.LookPath("python3")
	if e != nil {
		t.Fatal(e)
	}
	ddl, e := DDL(SQLite)
	if e != nil {
		t.Fatal(e)
	}
	data, e := json.Marshal(map[string]any{"ddl": ddl, "renew": renewSession, "already": alreadyRenewed})
	if e != nil {
		t.Fatal(e)
	}
	script := `import sqlite3,sys,json,tempfile,pathlib,threading
q=json.load(sys.stdin)
with tempfile.TemporaryDirectory() as d:
 p=pathlib.Path(d)/'sessions.sqlite'
 def connect():
  c=sqlite3.connect(p,timeout=5);c.execute('PRAGMA foreign_keys=ON');return c
 c=connect()
 for sql in q['ddl']:c.execute(sql)
 c.execute("INSERT INTO npmi_accounts VALUES ('a','admin','administrator',1,1,?)",(b'verifier',))
 h='1'*64;c.execute('INSERT INTO npmi_sessions VALUES (?,?,?,?,?,?,?,?,?,?)',(h,'a',1,'2'*64,1,1,10,20,'',0));c.commit()
 def args(now,seen,idle,newidle,epoch=1,role='administrator'):
  return (now,newidle,h,'a',epoch,seen,idle,20,now,now,role)
 def renewed(now,epoch=1,role='administrator'):
  return c.execute(q['already'],(h,'a',epoch,now,20,now,now,role)).fetchone()==(1,)
 assert c.execute(q['renew'],args(4,1,10,13,role='viewer')).rowcount==0
 assert c.execute(q['renew'],args(4,1,10,13,epoch=2)).rowcount==0
 c.commit()
 gate=threading.Barrier(2);out=[];errs=[]
 def worker():
  db=connect()
  try:
   gate.wait(timeout=5)
   with db:out.append(db.execute(q['renew'],args(4,1,10,13)).rowcount)
  except Exception as e:errs.append(str(e))
  finally:db.close()
 ts=[threading.Thread(target=worker) for _ in range(2)]
 for t in ts:t.start()
 for t in ts:t.join(10)
 assert sorted(out)==[0,1] and not errs,(out,errs)
 assert renewed(4)
 assert c.execute(q['renew'],args(3,1,10,12)).rowcount==0
 assert c.execute('SELECT last_seen,idle_until,expires_at FROM npmi_sessions').fetchone()==(4,13,20)
 assert c.execute(q['renew'],args(13,4,13,20)).rowcount==0
 assert not renewed(13)
 assert c.execute(q['renew'],args(11,4,13,20)).rowcount==1
 assert c.execute('SELECT last_seen,idle_until,expires_at FROM npmi_sessions').fetchone()==(11,20,20)
 assert c.execute(q['renew'],args(20,11,20,20)).rowcount==0
 c.execute('UPDATE npmi_accounts SET credential_epoch=2')
 assert c.execute(q['renew'],args(12,11,20,20)).rowcount==0
 assert not renewed(11)
 c.execute('DELETE FROM npmi_sessions');assert not renewed(11,2)
 c.commit();c.close()
`
	cmd := exec.Command(python, "-c", script)
	cmd.Stdin = bytes.NewReader(data)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("SQLite renewal SQL: %v: %s", e, out)
	}
}
