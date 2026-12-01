package persistence

import (
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestActivationRejectUninitialized(t *testing.T) {
	var s *Store
	if s.ActivationNode() != "" {
		t.Fatal("nil owner")
	}
	if _, _, err := s.ReadActivation(context.Background()); !errors.Is(err, ErrUninitialized) {
		t.Fatalf("read: %v", err)
	}
	if err := s.CommitActivation(context.Background(), 0, [32]byte{}, []byte("test")); !errors.Is(err, ErrUninitialized) {
		t.Fatalf("commit: %v", err)
	}
}

func TestActivationSQLFence(t *testing.T) {
	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("Python SQLite test runtime unavailable")
	}
	ddl, err := DDL(SQLite)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(struct {
		DDL                []string
		Fence, Read, Write string
		Version            int
	}{ddl, activationFence, activationRead, activationWrite, SchemaVersion})
	if err != nil {
		t.Fatal(err)
	}
	script := `import json,sqlite3,tempfile,threading,sys
from pathlib import Path
s=json.load(sys.stdin)
with tempfile.TemporaryDirectory() as d:
 p=Path(d)/'npmi.db'
 a=sqlite3.connect(p,timeout=5)
 for q in s['DDL']: a.execute(q)
 a.execute('INSERT INTO npmi_owner VALUES (1,?,?)',('node',s['Version']))
 a.execute('INSERT INTO npmi_config VALUES (1,0,?)',(b'old',))
 a.commit()
 for commit in (False,True):
  a.execute('BEGIN')
  a.execute(s['Fence'],('node',s['Version']))
  assert a.execute(s['Read']).fetchone()==(0,b'old')
  assert a.execute(s['Write'],(1,b'new',0)).rowcount==1
  entered=threading.Event(); done=threading.Event(); result=[]
  def reader():
   try:
    with sqlite3.connect(p,timeout=5) as b:
     b.execute('BEGIN'); entered.set()
     b.execute(s['Fence'],('node',s['Version']))
     result.append(b.execute(s['Read']).fetchone())
   except BaseException as e: result.append(e)
   finally: done.set()
  th=threading.Thread(target=reader); th.start()
  assert entered.wait(2)
  assert not done.wait(.15),'decision reader bypassed writer fence'
  if commit: a.commit()
  else: a.rollback()
  th.join(6); assert not th.is_alive()
  assert result==([(1,b'new')] if commit else [(0,b'old')]),result
 a.execute('BEGIN'); a.execute(s['Fence'],('node',s['Version']))
 assert a.execute(s['Write'],(2,b'stale',0)).rowcount==0
 a.rollback()
 assert a.execute(s['Read']).fetchone()==(1,b'new')
 a.close()
`
	cmd := exec.Command(python, "-c", script)
	cmd.Stdin = strings.NewReader(string(data))
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("SQLite fence: %v\n%s", err, out)
	}
}
