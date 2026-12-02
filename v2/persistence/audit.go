package persistence

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"regexp"
	"time"

	"github.com/gigabytegrove/npm-improved/v2/identity"
)

// A composite time key supports bounded chronological retention without
// adding an engine-specific index migration. Account deletion does not erase
// attribution; no foreign key to the account or session tables is intended.
func auditDDL(num, suffix string) string {
	return "CREATE TABLE npmi_audit (recorded_at " + num + " NOT NULL CHECK (recorded_at > 0), event_id CHAR(32) NOT NULL UNIQUE, node_id VARCHAR(64) NOT NULL, actor_id VARCHAR(64) NOT NULL, actor_role VARCHAR(16) NOT NULL CHECK (actor_role IN ('administrator','operator','viewer')), action VARCHAR(48) NOT NULL, resource_kind VARCHAR(32) NOT NULL, resource_id VARCHAR(64) NOT NULL, config_revision " + num + " NOT NULL CHECK (config_revision >= 0), outcome VARCHAR(16) NOT NULL CHECK (outcome IN ('committed','rejected','failed')), PRIMARY KEY (recorded_at,event_id))" + suffix
}

const insertServiceAudit = `INSERT INTO npmi_audit (recorded_at,event_id,node_id,actor_id,actor_role,action,resource_kind,resource_id,config_revision,outcome) VALUES (?,?,?,?,?,?,?,?,?,'committed')`
const auditPruneSelect = `SELECT recorded_at,event_id FROM npmi_audit WHERE recorded_at<? ORDER BY recorded_at,event_id LIMIT ?`
const auditPruneDelete = `DELETE FROM npmi_audit WHERE recorded_at=? AND event_id=? AND recorded_at<?`

var auditResourceID = regexp.MustCompile(`^[a-f0-9]{32}$`)

// serviceAudit is constructed on the server, never decoded from a request.
// It carries no password, session token, URL, credential ref or payload.
type serviceAudit struct {
	id, kind, resource, action string
}

// AuthorizeRedirectActivation limits the audited service adapter to a
// resource-specific server operation. It does not make a generic snapshot
// from an HTTP body safe: callers must derive the candidate by changing just
// the named redirection record and enforce explicit deletion confirmation.
func (s *Store) AuthorizeRedirectActivation(a identity.Account, v identity.Session, action, resource string) (*ServiceActivation, error) {
	return s.AuthorizeRoutingActivation(a, v, "redirect", action, resource)
}

// AuthorizeRoutingActivation is limited to the implemented native routing
// categories; callers must derive a single-resource candidate and enforce
// explicit confirmation. No privileged system or secret action is granted.
func (s *Store) AuthorizeRoutingActivation(a identity.Account, v identity.Session, kind, action, resource string) (*ServiceActivation, error) {
	switch kind {
	case "redirect", "proxy", "stream", "dead_host":
	default:
		return nil, identity.ErrDenied
	}
	if !auditResourceID.MatchString(resource) || (action != "create" && action != "update" && action != "delete") {
		return nil, identity.ErrDenied
	}
	adapter, err := s.AuthorizeServiceActivation(a, v)
	if err != nil {
		return nil, err
	}
	var id [16]byte
	if _, err = rand.Read(id[:]); err != nil {
		return nil, err
	}
	adapter.audit = &serviceAudit{id: hex.EncodeToString(id[:]), kind: kind, resource: resource, action: kind + "." + action}
	return adapter, nil
}

func (s *ServiceActivation) recordAudit(ctx context.Context, tx *sql.Tx, revision int64) error {
	if s.audit == nil {
		return nil
	}
	a := s.audit
	res, err := tx.ExecContext(ctx, insertServiceAudit, time.Now().UnixNano(), a.id, s.store.node, s.account.ID, string(s.account.Role), a.action, a.kind, a.resource, revision)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("administrative audit write was not confirmed")
	}
	return nil
}

// PruneAudit removes at most limit events strictly older than an explicit
// retention cutoff. It is an internal maintenance operation, never tied to
// analytics clearing. The scheduler/retention UI is a separate boundary.
func (s *Store) PruneAudit(ctx context.Context, cutoff time.Time, limit int) (int, error) {
	if cutoff.IsZero() || cutoff.UnixNano() <= 0 || cutoff.After(time.Now()) || limit < 1 || limit > 1000 {
		return 0, errors.New("invalid audit retention batch")
	}
	tx, err := s.activationTx(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, auditPruneSelect, cutoff.UnixNano(), limit)
	if err != nil {
		return 0, err
	}
	type key struct {
		at int64
		id string
	}
	keys := make([]key, 0, limit)
	for rows.Next() {
		var k key
		if err = rows.Scan(&k.at, &k.id); err != nil {
			_ = rows.Close()
			return 0, err
		}
		keys = append(keys, k)
	}
	if err = rows.Err(); err != nil {
		_ = rows.Close()
		return 0, err
	}
	if err = rows.Close(); err != nil {
		return 0, err
	}
	count := 0
	for _, k := range keys {
		res, err := tx.ExecContext(ctx, auditPruneDelete, k.at, k.id, cutoff.UnixNano())
		if err != nil {
			return 0, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		count += int(n)
	}
	if err = tx.Commit(); err != nil {
		return 0, err
	}
	return count, nil
}
