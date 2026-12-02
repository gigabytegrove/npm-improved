package routing

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"syscall"
)

const activationJournal = "activation.intent"
const maxActivationConfig = 16 << 20
const maxActivationHeader = 4096

var ErrActivationPending = errors.New("database/traffic activation requires reconciliation")
var ErrActivationDatabase = errors.New("configuration database unavailable or commit unverified")
var ErrActivationConflict = errors.New("configuration database or effective revision changed")

// ActivationReader is the node-local fenced decision boundary. A read after
// an uncertain commit must wait for that transaction's resolution.
type ActivationReader interface {
	ActivationNode() string
	ReadActivation(context.Context) (int64, []byte, error)
}

// ActivationStore adds mutation to the fenced decision boundary. Recovery
// receives only an ActivationReader and never needs a commit capability.
type ActivationStore interface {
	ActivationReader
	CommitActivation(context.Context, int64, [32]byte, []byte) error
}
type ActivationResult struct {
	DatabaseRevision  int64
	EffectiveRevision string
}
type activationHeader struct {
	Version                   int
	Node                      string
	PriorRevision             int64
	PriorPayload, NextPayload [32]byte
	PriorConfig, NextConfig   [32]byte
	PriorSize, NextSize       int
}
type activationIntent struct {
	header      activationHeader
	prior, next []byte
}

func activationNodeOK(s string) bool { return s != "" && len(s) <= 64 && strings.TrimSpace(s) == s }
func activationSizeOK(n int) bool    { return n > 0 && n <= maxActivationConfig }
func (a activationIntent) validate() error {
	h := a.header
	if h.Version != 1 || !activationNodeOK(h.Node) || h.PriorRevision < 0 || h.PriorRevision == math.MaxInt64 || !activationSizeOK(h.PriorSize) || !activationSizeOK(h.NextSize) || h.PriorSize != len(a.prior) || h.NextSize != len(a.next) || sha256.Sum256(a.prior) != h.PriorConfig || sha256.Sum256(a.next) != h.NextConfig {
		return errors.New("invalid activation recovery record")
	}
	old, err := revision(a.prior)
	if err != nil {
		return err
	}
	next, err := revision(a.next)
	if err != nil || old == next {
		return errors.New("invalid activation generation pair")
	}
	return nil
}
func (e Engine) noActivationIntent() error {
	if _, err := os.Lstat(e.path(activationJournal)); !os.IsNotExist(err) {
		return ErrActivationPending
	}
	return nil
}

// EncodeConfig stores the canonical operator snapshot; unexported derived
// health flags are deliberately not persisted as operator settings.
func EncodeConfig(c Config) ([]byte, error) {
	b, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	if !activationSizeOK(len(b)) {
		return nil, errors.New("configuration payload exceeds size bound")
	}
	return b, nil
}
func (e Engine) writeActivationIntent(a activationIntent) error {
	if err := a.validate(); err != nil {
		return err
	}
	if err := e.noActivationIntent(); err != nil {
		return err
	}
	header, err := json.Marshal(a.header)
	if err != nil || len(header) > maxActivationHeader {
		return errors.New("invalid activation header")
	}
	f, err := os.CreateTemp(e.Runtime.Root, ".activation-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	defer f.Close()
	var prefix [4]byte
	binary.BigEndian.PutUint32(prefix[:], uint32(len(header)))
	for _, part := range [][]byte{prefix[:], header, a.prior, a.next} {
		if _, err = f.Write(part); err != nil {
			return err
		}
	}
	if err = f.Sync(); err != nil {
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	if err = os.Rename(f.Name(), e.path(activationJournal)); err != nil {
		return err
	}
	return syncDir(e.Runtime.Root)
}
func (e Engine) readActivationIntent() (activationIntent, error) {
	var a activationIntent
	f, err := os.OpenFile(e.path(activationJournal), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return a, err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm()&0077 != 0 || st.Size() > 4+maxActivationHeader+2*maxActivationConfig {
		return a, errors.New("invalid activation recovery file")
	}
	var prefix [4]byte
	if _, err = io.ReadFull(f, prefix[:]); err != nil {
		return a, err
	}
	n := binary.BigEndian.Uint32(prefix[:])
	if n == 0 || n > maxActivationHeader {
		return a, errors.New("invalid activation header length")
	}
	header := make([]byte, int(n))
	if _, err = io.ReadFull(f, header); err != nil {
		return a, err
	}
	if err = json.Unmarshal(header, &a.header); err != nil {
		return a, err
	}
	h := a.header
	canonical, err := json.Marshal(h)
	if err != nil || !bytes.Equal(canonical, header) || !activationSizeOK(h.PriorSize) || !activationSizeOK(h.NextSize) || st.Size() != int64(4+int(n)+h.PriorSize+h.NextSize) {
		return a, errors.New("invalid activation recovery lengths or fields")
	}
	a.prior, a.next = make([]byte, h.PriorSize), make([]byte, h.NextSize)
	if _, err = io.ReadFull(f, a.prior); err != nil {
		return a, err
	}
	if _, err = io.ReadFull(f, a.next); err != nil {
		return a, err
	}
	var extra [1]byte
	if n, err := f.Read(extra[:]); n != 0 || err != io.EOF {
		return a, errors.New("activation recovery file changed")
	}
	return a, a.validate()
}
func (e Engine) clearActivationIntent(a activationIntent) error {
	if err := os.Remove(e.path(activationJournal)); err != nil {
		return err
	}
	if err := syncDir(e.Runtime.Root); err != nil {
		// If deletion durability is uncertain, try to restore the recovery gate.
		return errors.Join(err, e.writeActivationIntent(a))
	}
	return nil
}
func (e Engine) validateActivationCandidate(ctx context.Context, b []byte) error {
	if !activationSizeOK(len(b)) {
		return errors.New("invalid candidate size")
	}
	f, err := os.CreateTemp(e.Runtime.Root, "candidate-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	ce := f.Close()
	if err == nil {
		err = ce
	}
	if err != nil {
		return err
	}
	return e.command(ctx, "-t", "-c", f.Name())
}

// SaveCoordinated couples verified NGINX activation to the authoritative DB
// commit. Previous and candidate are immutable effective snapshots, including
// derived health flags. The caller must enforce resource authorization and
// preserve eligible health state. No operator draft or second Apply exists.
func (e Engine) SaveCoordinated(ctx context.Context, store ActivationStore, expectedDB int64, expectedEffective string, previous, candidate Config) (ActivationResult, error) {
	var zero ActivationResult
	if store == nil || !activationNodeOK(store.ActivationNode()) || expectedDB < 0 || expectedDB == math.MaxInt64 || e.Timeout > math.MaxInt64/8 {
		return zero, errors.New("invalid activation store or revision")
	}
	unlock, err := e.lock()
	if err != nil {
		return zero, err
	}
	defer unlock()
	if err = e.noActivationIntent(); err != nil {
		return zero, err
	}
	if _, err = os.Lstat(e.path("rollback.conf")); !os.IsNotExist(err) {
		return zero, errors.New("pending traffic recovery required")
	}
	priorPayload, err := EncodeConfig(previous)
	if err != nil {
		return zero, err
	}
	nextPayload, err := EncodeConfig(candidate)
	if err != nil {
		return zero, err
	}
	dbCtx, cancel := context.WithTimeout(ctx, e.Timeout)
	dbRev, stored, err := store.ReadActivation(dbCtx)
	cancel()
	if err != nil {
		return zero, ErrActivationDatabase
	}
	if dbRev != expectedDB || !bytes.Equal(stored, priorPayload) {
		return zero, ErrActivationConflict
	}
	old, err := readRegular(e.path("active.conf"))
	if err != nil {
		return zero, err
	}
	current, err := revision(old)
	if err != nil || current != expectedEffective {
		return zero, ErrActivationConflict
	}
	rendered, err := Render(e.Runtime, previous, current)
	if err != nil || !bytes.Equal(rendered, old) {
		return zero, ErrActivationConflict
	}
	if err = e.verify(ctx, current); err != nil {
		return zero, err
	}
	rev, err := newRevision()
	if err != nil {
		return zero, err
	}
	next, err := Render(e.Runtime, candidate, rev)
	if err != nil {
		return zero, err
	}
	if err = e.validateActivationCandidate(ctx, next); err != nil {
		return zero, err
	}
	fenced, useFence := store.(fencedActivationStore)
	// The SQL operator adapter checks authorization inside the activation
	// fence. Retain the existing preflight for internal legacy test adapters.
	if !useFence {
		if authorizer, ok := store.(interface{ VerifyActivationAuthorization(context.Context) error }); ok {
			authCtx, stop := context.WithTimeout(ctx, e.Timeout)
			err = authorizer.VerifyActivationAuthorization(authCtx)
			stop()
			if err != nil {
				return zero, err
			}
		}
	}
	if err = ctx.Err(); err != nil {
		return zero, err
	}
	a := activationIntent{header: activationHeader{Version: 1, Node: store.ActivationNode(), PriorRevision: expectedDB, PriorPayload: sha256.Sum256(priorPayload), NextPayload: sha256.Sum256(nextPayload), PriorConfig: sha256.Sum256(old), NextConfig: sha256.Sum256(next), PriorSize: len(old), NextSize: len(next)}, prior: old, next: next}
	stage := func(stageCtx context.Context) error {
		if err := stageCtx.Err(); err != nil {
			return err
		}
		if err := e.writeActivationIntent(a); err != nil {
			return errors.Join(ErrActivationPending, err)
		}
		if err := replace(e.path("rollback.conf"), old); err != nil {
			return errors.Join(ErrActivationPending, err)
		}
		if err := e.activate(stageCtx, next); err != nil {
			// No DB commit attempted. Restore before clearing the recovery gate.
			if re := e.restore(old); re != nil {
				return errors.Join(ErrActivationPending, err, re)
			}
			if re := e.clearActivationIntent(a); re != nil {
				return errors.Join(ErrActivationPending, err, re)
			}
			return fmt.Errorf("activation failed; prior configuration restored: %w", err)
		}
		return nil
	}
	var commitErr error
	if useFence {
		staged, fencedErr := runFencedActivation(ctx, e.Timeout, fenced, expectedDB, a.header.PriorPayload, nextPayload, stage)
		if !staged {
			return zero, fencedErr
		}
		commitErr = fencedErr
	} else {
		if err = stage(ctx); err != nil {
			return zero, err
		}
		dbCtx, cancel = context.WithTimeout(ctx, e.Timeout)
		commitErr = store.CommitActivation(dbCtx, expectedDB, a.header.PriorPayload, nextPayload)
		cancel()
	}
	// Do not treat a lost commit reply as an abort. Recovery is independent of
	// cancellation of the initiating HTTP request, but remains bounded.
	recoveryCtx, stop := context.WithTimeout(context.Background(), 8*e.Timeout)
	defer stop()
	result, err := e.reconcileActivation(recoveryCtx, store, a, true)
	if err != nil {
		return zero, err
	}
	if result.DatabaseRevision != expectedDB+1 {
		if commitErr == nil {
			return zero, errors.New("database commit not confirmed; prior configuration restored")
		}
		return zero, fmt.Errorf("database commit failed; prior configuration restored: %w", commitErr)
	}
	return result, nil
}

// RecoverCoordinated never retries a database commit. The supervisor may
// restore rollback.conf without the DB; this separate durable intent remains
// until a fenced read determines the authoritative generation.
func (e Engine) RecoverCoordinated(ctx context.Context, store ActivationReader) (ActivationResult, error) {
	var zero ActivationResult
	if store == nil || !activationNodeOK(store.ActivationNode()) {
		return zero, errors.New("invalid activation store")
	}
	unlock, err := e.lock()
	if err != nil {
		return zero, err
	}
	defer unlock()
	a, err := e.readActivationIntent()
	if err != nil {
		return zero, err
	}
	return e.reconcileActivation(ctx, store, a, false)
}
func (e Engine) reconcileActivation(ctx context.Context, store ActivationReader, a activationIntent, activatedHere bool) (ActivationResult, error) {
	var zero ActivationResult
	if err := a.validate(); err != nil {
		return zero, errors.Join(ErrActivationPending, err)
	}
	if store.ActivationNode() != a.header.Node {
		return zero, errors.Join(ErrActivationPending, ErrActivationConflict)
	}
	actual, err := readRegular(e.path("active.conf"))
	if err != nil || (!bytes.Equal(actual, a.prior) && !bytes.Equal(actual, a.next)) {
		return zero, errors.Join(ErrActivationPending, ErrActivationConflict)
	}
	rollback, err := readRegular(e.path("rollback.conf"))
	if (err == nil && !bytes.Equal(rollback, a.prior)) || (err != nil && !os.IsNotExist(err)) {
		return zero, errors.Join(ErrActivationPending, ErrActivationConflict)
	}
	dbCtx, cancel := context.WithTimeout(ctx, e.Timeout)
	dbRev, payload, dbErr := store.ReadActivation(dbCtx)
	cancel()
	digest := sha256.Sum256(payload)
	selected := a.prior
	decided := dbErr == nil && dbRev == a.header.PriorRevision && digest == a.header.PriorPayload
	if dbErr == nil && dbRev == a.header.PriorRevision+1 && digest == a.header.NextPayload {
		selected = a.next
		decided = true
	}
	// On unknown outcome keep known-good prior traffic, but never clear intent.
	rev, err := revision(selected)
	if err != nil {
		return zero, errors.Join(ErrActivationPending, err)
	}
	// A recovered generation must retire all previously accepting workers;
	// three matching probes alone do not prove that an interrupted reload drained.
	if !bytes.Equal(actual, selected) || (decided && !activatedHere) || e.verify(ctx, rev) != nil {
		if err = e.validateActivationCandidate(ctx, selected); err != nil {
			return zero, errors.Join(ErrActivationPending, err)
		}
		if err = replace(e.path("rollback.conf"), a.prior); err != nil {
			return zero, errors.Join(ErrActivationPending, err)
		}
		if err = e.activate(ctx, selected); err != nil {
			if re := e.restore(a.prior); re != nil {
				return zero, errors.Join(ErrActivationPending, err, re)
			}
			return zero, errors.Join(ErrActivationPending, err)
		}
	}
	if !decided {
		if dbErr != nil {
			return zero, errors.Join(ErrActivationPending, ErrActivationDatabase)
		}
		return zero, errors.Join(ErrActivationPending, ErrActivationConflict)
	}
	if _, err = os.Lstat(e.path("rollback.conf")); err == nil {
		if err = e.clearJournal(); err != nil {
			return zero, errors.Join(ErrActivationPending, err)
		}
	} else if !os.IsNotExist(err) {
		return zero, errors.Join(ErrActivationPending, err)
	}
	if err = e.clearActivationIntent(a); err != nil {
		return zero, errors.Join(ErrActivationPending, err)
	}
	return ActivationResult{DatabaseRevision: dbRev, EffectiveRevision: rev}, nil
}
