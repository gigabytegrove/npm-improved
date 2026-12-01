package persistence

import (
	"bytes"
	"encoding/json"
	"os/exec"
	"testing"
)

func TestSQLiteFactorTransactions(t *testing.T) {
	python, e := exec.LookPath("python3")
	if e != nil {
		t.Fatal(e)
	}
	ddl, e := DDL(SQLite)
	if e != nil || len(ddl) != 7 {
		t.Fatal(ddl, e)
	}
	data, e := json.Marshal(map[string]any{"ddl": ddl, "version": SchemaVersion, "advance": advanceFactorEpoch, "insert": insertFactor, "recovery": insertRecovery, "select": selectFactor, "step": consumeStep, "code": consumeCode})
	if e != nil {
		t.Fatal(e)
	}
	script := `import sqlite3,sys,json,tempfile,pathlib,threading
q=json.load(sys.stdin)
with tempfile.TemporaryDirectory() as d:
 p=pathlib.Path(d)/'test.sqlite'
 def connect():
  c=sqlite3.connect(p,timeout=5);c.execute('PRAGMA foreign_keys=ON');return c
 c=connect()
 for s in q['ddl']: c.execute(s)
 c.execute('INSERT INTO npmi_owner VALUES (1,?,?)',('node-a',q['version']))
 c.execute("INSERT INTO npmi_accounts VALUES ('a','admin','administrator',1,1,?)",(b'verifier',))
 c.commit()
 assert c.execute(q['select'],('a',1)).fetchone() is None
 f='f'*32;secret=b'x'*48;digest='1'*64
 with c:
  assert c.execute(q['advance'],('a',1)).rowcount==1
  c.execute(q['insert'],('a',f,secret,100))
  c.execute(q['recovery'],('a',f,digest))
 assert c.execute(q['select'],('a',1)).fetchone() is None
 assert c.execute(q['select'],('a',2)).fetchone()==(f,secret,100)
 try:
  with c:
   assert c.execute(q['advance'],('a',2)).rowcount==1
   c.execute(q['insert'],('a','e'*32,secret,101))
  raise AssertionError('replacement accepted')
 except sqlite3.IntegrityError: pass
 assert c.execute('SELECT credential_epoch FROM npmi_accounts').fetchone()==(2,)
 assert c.execute(q['step'],(100,'a',f,100,2)).rowcount==0
 assert c.execute(q['step'],(101,'a',f,101,1)).rowcount==0
 c.commit();c.close()
 def race(sql,args):
  gate=threading.Barrier(2);out=[];errs=[]
  def worker():
   con=connect()
   try:
    gate.wait(timeout=5)
    with con: out.append(con.execute(sql,args).rowcount)
   except Exception as e: errs.append(str(e))
   finally: con.close()
  ts=[threading.Thread(target=worker) for _ in range(2)]
  for t in ts:t.start()
  for t in ts:t.join(10)
  assert not errs and sorted(out)==[0,1],(errs,out)
 race(q['step'],(101,'a',f,101,2))
 race(q['code'],('a',f,digest,2))
 c=connect()
 assert c.execute(q['select'],('a',2)).fetchone()==(f,secret,101)
 assert c.execute(q['code'],('a',f,digest,2)).rowcount==0
 with c:
  c.execute("UPDATE npmi_accounts SET enabled=0 WHERE account_id='a'")
  assert c.execute(q['step'],(102,'a',f,102,2)).rowcount==0
  c.execute(q['recovery'],('a',f,'2'*64))
  assert c.execute(q['code'],('a',f,'2'*64,2)).rowcount==0
  c.execute("DELETE FROM npmi_accounts WHERE account_id='a'")
 assert c.execute('SELECT COUNT(*) FROM npmi_totp').fetchone()==(0,)
 assert c.execute('SELECT COUNT(*) FROM npmi_recovery_codes').fetchone()==(0,)
 c.close()
`
	cmd := exec.Command(python, "-c", script)
	cmd.Stdin = bytes.NewReader(data)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("SQLite factor SQL: %v: %s", e, out)
	}
}

func TestSQLiteFactorPolicy(t *testing.T) {
	python, e := exec.LookPath("python3")
	if e != nil {
		t.Fatal(e)
	}
	ddl, e := DDL(SQLite)
	if e != nil {
		t.Fatal(e)
	}
	data, e := json.Marshal(map[string]any{"ddl": ddl, "state": factorStateQuery, "admin": enrolledAdmins, "policy": addPolicy, "unpolicy": deletePolicy, "epoch": policyEpoch, "max": maxPolicyEpoch, "advance": advanceFactorEpoch, "insert": insertFactor, "recovery": insertRecovery, "remove": removeFactor, "remove_codes": removeRecovery})
	if e != nil {
		t.Fatal(e)
	}
	script := `import sqlite3,sys,json
q=json.load(sys.stdin);c=sqlite3.connect(':memory:');c.execute('PRAGMA foreign_keys=ON')
for s in q['ddl']: c.execute(s)
for id,role in [('a','administrator'),('o','operator'),('v','viewer')]: c.execute('INSERT INTO npmi_accounts VALUES (?,?,?,1,1,?)',(id,id,role,b'verifier'))
c.commit()
assert c.execute(q['admin']).fetchone()==(0,)
for id,role in [('a','administrator'),('o','operator'),('v','viewer')]: assert c.execute(q['state'],(id,1)).fetchone()==(role,0,None,None,None)
f='a'*32;new='b'*32;secret=b'x'*48
with c:
 assert c.execute(q['advance'],('a',1)).rowcount==1
 c.execute(q['insert'],('a',f,secret,100));c.execute(q['recovery'],('a',f,'1'*64))
assert c.execute(q['admin']).fetchone()==(1,)
with c:
 c.execute(q['policy'],('viewer',));assert c.execute(q['epoch'],('viewer','viewer')).rowcount==1
assert c.execute(q['state'],('v',1)).fetchone() is None
assert c.execute(q['state'],('v',2)).fetchone()==('viewer',1,None,None,None)
assert c.execute(q['state'],('o',1)).fetchone()==('operator',0,None,None,None)
assert c.execute(q['state'],('a',2)).fetchone()==('administrator',0,f,secret,100)
with c:
 c.execute(q['policy'],('all',));assert c.execute(q['epoch'],('all','all')).rowcount==3
assert c.execute(q['state'],('a',3)).fetchone()==('administrator',1,f,secret,100)
assert c.execute(q['state'],('o',2)).fetchone()==('operator',1,None,None,None)
with c:
 assert c.execute(q['unpolicy'],('viewer',)).rowcount==1
 c.execute(q['epoch'],('viewer','viewer'))
assert c.execute(q['state'],('v',4)).fetchone()==('viewer',1,None,None,None)
try:
 with c:
  assert c.execute(q['advance'],('a',3)).rowcount==1
  assert c.execute(q['remove'],('a',f)).rowcount==1
  c.execute(q['insert'],('a',new,secret,-1))
 raise AssertionError('invalid replacement committed')
except sqlite3.IntegrityError: pass
assert c.execute(q['state'],('a',3)).fetchone()==('administrator',1,f,secret,100)
assert c.execute('SELECT COUNT(*) FROM npmi_recovery_codes').fetchone()==(1,)
with c:
 assert c.execute(q['advance'],('a',3)).rowcount==1
 assert c.execute(q['remove'],('a',f)).rowcount==1
 c.execute(q['insert'],('a',new,secret,101));c.execute(q['recovery'],('a',new,'2'*64))
assert c.execute(q['state'],('a',4)).fetchone()==('administrator',1,new,secret,101)
assert c.execute('SELECT digest FROM npmi_recovery_codes').fetchone()==('2'*64,)
with c:
 assert c.execute(q['advance'],('a',4)).rowcount==1
 c.execute(q['remove_codes'],('a',new));c.execute(q['recovery'],('a',new,'3'*64))
assert c.execute('SELECT digest FROM npmi_recovery_codes').fetchone()==('3'*64,)
assert c.execute(q['max'],('all','all',9223372036854775807)).fetchone()==(0,)
c.close()
`
	cmd := exec.Command(python, "-c", script)
	cmd.Stdin = bytes.NewReader(data)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("SQLite factor policy SQL: %v: %s", e, out)
	}
}
