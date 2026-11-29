package main

import (
	"context"
	"errors"
	"fmt"
	"time"
)

// The outgoing NPMi container is the recovery authority until the incoming
// application has passed qualification. Neither a helper image nor systemd
// is involved. State is durable before any action that can change service
// ownership, container naming, or persistent data.
type phase string

const (
	phasePreparing phase = "preparing"
	phaseQuiescing phase = "quiescing"
	phaseSnapshot phase = "snapshot"
	phaseCreating phase = "creating"
	phaseCandidate phase = "candidate"
	phaseRollback phase = "rollback"
	phaseCommitted phase = "committed"
)

type transaction struct {
	ID string `json:"id"`
	Phase phase `json:"phase"`
	Outgoing string `json:"outgoing"`
	Incoming string `json:"incoming,omitempty"`
	PreviousImage string `json:"previous_image"`
	TargetImage string `json:"target_image"`
	SourceVersion string `json:"source_version"`
	TargetVersion string `json:"target_version"`
	Action string `json:"action"`
	DatabaseEngine string `json:"database_engine,omitempty"`
	SnapshotReady bool `json:"snapshot_ready"`
	Restored bool `json:"restored,omitempty"`
	QuiesceStarted bool `json:"quiesce_started"`
	CandidateMayExist bool `json:"candidate_may_exist"`
	Failure string `json:"failure,omitempty"`
	TargetReference string `json:"target_reference,omitempty"`
	TargetDigest string `json:"target_digest,omitempty"`
	InitiatedBy string `json:"initiated_by,omitempty"`
	StartedAt string `json:"started_at,omitempty"`
}

// Methods that mutate external state are required to be idempotent where they
// are called during recovery. RemoveIncoming must identify the candidate by
// transaction label even if the Docker create response was lost. It must
// never remove the outgoing container.
type handoffOperations interface {
	Save(transaction) error
	Stage(context.Context, *transaction) error
	Quiesce(context.Context, transaction) error
	Snapshot(context.Context, transaction) error
	CreateIncoming(context.Context, transaction) (string, error)
	StartIncoming(context.Context, transaction) error
	VerifyIncoming(context.Context, transaction) error
	PrepareCommit(context.Context, transaction) error
	RemoveIncoming(context.Context, transaction) error
	RestoreSnapshot(context.Context, transaction) error
	ResumeOutgoing(context.Context, transaction) error
	VerifyOutgoing(context.Context, transaction) error
	FinishRollback(context.Context, transaction) error
	FinishCommitted(context.Context, transaction) error
}

func savePhase(ops handoffOperations, tx *transaction, next phase) error {
	tx.Phase = next
	return ops.Save(*tx)
}

func executeHandoff(ctx context.Context, ops handoffOperations, tx *transaction) error {
	if tx.ID == "" || tx.Outgoing == "" || tx.SourceVersion == "" ||
		tx.TargetVersion == "" || tx.TargetImage == "" {
		return errors.New("incomplete replacement transaction")
	}
	if tx.Phase != "" || tx.Incoming != "" || tx.QuiesceStarted || tx.SnapshotReady || tx.CandidateMayExist {
		return errors.New("replacement transaction is not new")
	}

	// A canceled download must not cancel rollback. Recovery gets its own
	// bounded execution context, even when the original request timed out.
	failed := func(cause error) error {
		tx.Failure = cause.Error()
		recovery, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		if err := rollbackHandoff(recovery, ops, tx); err != nil {
			return fmt.Errorf("replacement failed: %v; recovery incomplete: %w", cause, err)
		}
		return fmt.Errorf("replacement failed; previous deployment recovered: %w", cause)
	}

	if err := savePhase(ops, tx, phasePreparing); err != nil { return err }
	if err := ops.Stage(ctx, tx); err != nil { return failed(err) }
	tx.QuiesceStarted = true
	if err := savePhase(ops, tx, phaseQuiescing); err != nil { return failed(err) }
	if err := ops.Quiesce(ctx, *tx); err != nil { return failed(err) }
	if err := savePhase(ops, tx, phaseSnapshot); err != nil { return failed(err) }
	if err := ops.Snapshot(ctx, *tx); err != nil { return failed(err) }
	tx.SnapshotReady = true
	// Creating includes the rename. Persist intent first, so a lost Docker
	// response can be recovered using the replacement transaction label.
	tx.CandidateMayExist = true
	if err := savePhase(ops, tx, phaseCreating); err != nil { return failed(err) }
	id, err := ops.CreateIncoming(ctx, *tx)
	if err != nil { return failed(err) }
	if id == "" || id == tx.Outgoing { return failed(errors.New("invalid replacement identity")) }
	tx.Incoming = id
	if err := savePhase(ops, tx, phaseCandidate); err != nil { return failed(err) }
	if err := ops.StartIncoming(ctx, *tx); err != nil { return failed(err) }
	if err := ops.VerifyIncoming(ctx, *tx); err != nil { return failed(err) }
	if err := ops.PrepareCommit(ctx, *tx); err != nil { return failed(err) }

	// Only the incoming application finishes committed cleanup. The outgoing
	// process remains alive and quiesced until that happens. Do not attempt
	// rollback after the durable commit point.
	if err := savePhase(ops, tx, phaseCommitted); err != nil {
		// Save can fail after an atomic rename (e.g. directory fsync). A
		// caller must reread the durable journal before deciding recovery.
		return fmt.Errorf("commit durability uncertain; inspect persisted journal: %w", err)
	}
	return nil
}

func rollbackHandoff(ctx context.Context, ops handoffOperations, tx *transaction) error {
	if tx.Phase == phaseCommitted { return errors.New("cannot roll back a committed handoff") }
	if err := savePhase(ops, tx, phaseRollback); err != nil { return err }
	// Stop and remove only the incoming instance before touching live files.
	if tx.CandidateMayExist && !tx.Restored {
		if err := ops.RemoveIncoming(ctx, *tx); err != nil { return err }
		if !tx.SnapshotReady { return errors.New("candidate exists without a verified recovery snapshot") }
		if err := ops.RestoreSnapshot(ctx, *tx); err != nil { return err }
		tx.Restored = true
		if err := ops.Save(*tx); err != nil { return err }
	}
	if tx.QuiesceStarted {
		if err := ops.ResumeOutgoing(ctx, *tx); err != nil { return err }
	}
	if err := ops.VerifyOutgoing(ctx, *tx); err != nil { return err }
	return ops.FinishRollback(ctx, *tx)
}

// Recovery is intentionally asymmetric: only the outgoing instance may
// recover an uncommitted transaction; only the verified incoming instance
// may finalize a committed one. This prevents both instances from writing
// the same database or replacing each other during a daemon restart.
func recoverHandoff(ctx context.Context, ops handoffOperations, tx *transaction, self string) error {
	if tx.Phase == phaseCommitted {
		if tx.Incoming == "" || self != tx.Incoming {
			return errors.New("committed cleanup belongs to the incoming instance")
		}
		return ops.FinishCommitted(ctx, *tx)
	}
	if self != tx.Outgoing {
		return errors.New("uncommitted recovery belongs to the outgoing instance")
	}
	return rollbackHandoff(ctx, ops, tx)
}
