package main

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type fakeHandoff struct {
	calls []string
	fail string
	durable transaction
}
func (f *fakeHandoff) call(s string) error {
	f.calls = append(f.calls, s)
	if f.fail == s { return errors.New("injected "+s) }
	return nil
}
func (f *fakeHandoff) Save(tx transaction) error {
	if err := f.call("save:"+string(tx.Phase)); err != nil { return err }
	f.durable = tx
	return nil
}
func (f *fakeHandoff) Stage(_ context.Context, _ *transaction) error { return f.call("stage") }
func (f *fakeHandoff) Quiesce(_ context.Context, _ transaction) error { return f.call("quiesce") }
func (f *fakeHandoff) Snapshot(_ context.Context, _ transaction) error { return f.call("snapshot") }
func (f *fakeHandoff) CreateIncoming(_ context.Context, _ transaction) (string,error) { return "new", f.call("create") }
func (f *fakeHandoff) StartIncoming(_ context.Context, _ transaction) error { return f.call("start") }
func (f *fakeHandoff) VerifyIncoming(_ context.Context, _ transaction) error { return f.call("verify-new") }
func (f *fakeHandoff) PrepareCommit(_ context.Context, _ transaction) error { return f.call("prepare-commit") }
func (f *fakeHandoff) RemoveIncoming(_ context.Context, _ transaction) error { return f.call("remove-new") }
func (f *fakeHandoff) RestoreSnapshot(_ context.Context, _ transaction) error { return f.call("restore") }
func (f *fakeHandoff) ResumeOutgoing(_ context.Context, _ transaction) error { return f.call("resume-old") }
func (f *fakeHandoff) VerifyOutgoing(_ context.Context, _ transaction) error { return f.call("verify-old") }
func (f *fakeHandoff) FinishRollback(_ context.Context, _ transaction) error { return f.call("finish-rollback") }
func (f *fakeHandoff) FinishCommitted(_ context.Context, _ transaction) error { return f.call("finish-commit") }

func newTransaction() transaction {
	return transaction{ID:"test", Outgoing:"old", PreviousImage:"old-image",TargetImage:"new-image",SourceVersion:"v1.8.3",TargetVersion:"v1.8.4",Action:"update"}
}
func TestHandoffCommitOrdering(t *testing.T) {
	f := &fakeHandoff{}
	tx := newTransaction()
	if err := executeHandoff(context.Background(), f, &tx); err != nil { t.Fatal(err) }
	want := []string{"save:preparing","stage","save:quiescing","quiesce","save:snapshot","snapshot","save:creating","create","save:candidate","start","verify-new","prepare-commit","save:committed"}
	if !reflect.DeepEqual(f.calls,want) { t.Fatalf("got %v want %v", f.calls,want) }
	if err := recoverHandoff(context.Background(),f,&tx,"old"); err == nil { t.Fatal("old must not finalize") }
	if err := recoverHandoff(context.Background(),f,&tx,"new"); err != nil { t.Fatal(err) }
	if f.calls[len(f.calls)-1] != "finish-commit" { t.Fatal("cleanup did not execute") }
}
func TestFailedStartRestoresBeforeResumingOld(t *testing.T) {
	f := &fakeHandoff{fail:"start"}
	tx := newTransaction()
	if err := executeHandoff(context.Background(),f,&tx); err == nil { t.Fatal("failure not reported") }
	want := []string{"save:rollback","remove-new","restore","save:rollback","resume-old","verify-old","finish-rollback"}
	if !reflect.DeepEqual(f.calls[len(f.calls)-len(want):],want) { t.Fatal(f.calls) }
}
func TestLostCreateResponseStillRemovesCandidate(t *testing.T) {
	f := &fakeHandoff{fail:"create"}
	tx := newTransaction()
	if err := executeHandoff(context.Background(),f,&tx); err == nil { t.Fatal("failure not reported") }
	if tx.Incoming != "" || !tx.CandidateMayExist || !tx.SnapshotReady { t.Fatal(tx) }
	want := []string{"save:rollback","remove-new","restore","save:rollback","resume-old","verify-old","finish-rollback"}
	if !reflect.DeepEqual(f.calls[len(f.calls)-len(want):],want) { t.Fatal(f.calls) }
}
func TestDownloadFailureDoesNotTouchPersistentState(t *testing.T) {
	f := &fakeHandoff{fail:"stage"}
	tx := newTransaction()
	if err := executeHandoff(context.Background(),f,&tx); err == nil { t.Fatal("failure not reported") }
	want := []string{"save:preparing","stage","save:rollback","verify-old","finish-rollback"}
	if !reflect.DeepEqual(f.calls,want) { t.Fatal(f.calls) }
}
func TestSnapshotFailureResumesWithoutRestore(t *testing.T) {
	f := &fakeHandoff{fail:"snapshot"}
	tx := newTransaction()
	if err := executeHandoff(context.Background(),f,&tx); err == nil { t.Fatal("failure not reported") }
	want := []string{"save:rollback","resume-old","verify-old","finish-rollback"}
	if !reflect.DeepEqual(f.calls[len(f.calls)-len(want):],want) { t.Fatal(f.calls) }
}
func TestRecoveryWillNotRestoreWhileIncomingCannotBeStopped(t *testing.T) {
	f := &fakeHandoff{fail:"remove-new"}
	tx := newTransaction()
	tx.Phase=phaseCandidate
	tx.Incoming="new"
	tx.QuiesceStarted=true
	tx.SnapshotReady=true
	tx.CandidateMayExist=true
	if err := recoverHandoff(context.Background(),f,&tx,"old"); err == nil { t.Fatal("unsafe recovery succeeded") }
	if !reflect.DeepEqual(f.calls,[]string{"save:rollback","remove-new"}) { t.Fatal(f.calls) }
}
func TestIncomingCannotRecoverUncommittedTransaction(t *testing.T) {
	f := &fakeHandoff{}
	tx:=newTransaction()
	tx.Phase=phaseCandidate
	tx.Incoming="new"
	if err:=recoverHandoff(context.Background(),f,&tx,"new"); err==nil { t.Fatal("candidate performed rollback") }
	if len(f.calls)!=0 { t.Fatal(f.calls) }
}
func TestCommitDurabilityFailureDoesNotBlindlyRollback(t *testing.T) {
	f := &fakeHandoff{fail:"save:committed"}
	tx:=newTransaction()
	if err:=executeHandoff(context.Background(),f,&tx); err==nil { t.Fatal("commit failure not reported") }
	if f.durable.Phase!=phaseCandidate { t.Fatal(f.durable) }
	for _,call:=range f.calls { if call=="remove-new" || call=="restore" { t.Fatal(f.calls) } }
}

func TestRestoredRollbackDoesNotOverwriteResumedData(t *testing.T) {
 f:= &fakeHandoff{}
 tx:=newTransaction()
 tx.Phase=phaseRollback
 tx.CandidateMayExist=true
 tx.SnapshotReady=true
 tx.Restored=true
 tx.QuiesceStarted=true
 if err:=recoverHandoff(context.Background(),f,&tx,"old");err!=nil{t.Fatal(err)}
 want:=[]string{"save:rollback","resume-old","verify-old","finish-rollback"}
 if !reflect.DeepEqual(f.calls,want){t.Fatal(f.calls)}
}
