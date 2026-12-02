package routing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
)

var ErrRedirectIdentity = errors.New("redirection host identity requires reconciliation")
var ErrRedirectNotFound = errors.New("redirection host not found")
var ErrRedirectInput = errors.New("invalid redirection host operation")
var ErrRedirectConfirmation = errors.New("explicit redirection host deletion confirmation required")

// RedirectFields is the ordinary operator-editable category, not a generic
// configuration snapshot. Stable ID and audit identity are server-managed.
type RedirectFields struct {
	Names        []string       `json:"names"`
	Disabled     bool           `json:"disabled"`
	Destination  string         `json:"destination"`
	Code         int            `json:"code"`
	PreservePath bool           `json:"preserve_path"`
	Certificate  CertificateRef `json:"certificate"`
	ForceSSL     bool           `json:"force_ssl"`
	ErrorPages   map[int]string `json:"error_pages"`
}

type RedirectRecord struct {
	ID string `json:"id"`
	RedirectFields
}

type RedirectMutation struct {
	Operation, ID, ConfirmID string
	Fields                   *RedirectFields
}

// DecodeConfig accepts the exact persisted canonical configuration format.
// Unknown fields, duplicate keys, noncanonical representations and unsupported
// future schemas are not silently discarded when preparing an operator edit.
func DecodeConfig(payload []byte) (Config, error) {
	var c Config
	if !activationSizeOK(len(payload)) || json.Unmarshal(payload, &c) != nil {
		return Config{}, ErrActivationConflict
	}
	canonical, err := EncodeConfig(c)
	if err != nil || !bytes.Equal(payload, canonical) {
		return Config{}, ErrActivationConflict
	}
	return c, nil
}

func (r Redirect) fields() RedirectFields {
	return RedirectFields{Names: slices.Clone(r.Names), Disabled: r.Disabled, Destination: r.Destination, Code: r.Code, PreservePath: r.PreservePath, Certificate: r.Certificate, ForceSSL: r.ForceSSL, ErrorPages: maps.Clone(r.ErrorPages)}
}

func RedirectRecords(c Config) ([]RedirectRecord, error) {
	out := make([]RedirectRecord, 0, len(c.Redirects))
	seen := make(map[string]bool, len(c.Redirects))
	for _, r := range c.Redirects {
		if !revisionPattern.MatchString(r.ID) || seen[r.ID] {
			return nil, ErrRedirectIdentity
		}
		fields := r.fields()
		if _, err := redirectFromFields(r.ID, &fields); err != nil {
			return nil, ErrRedirectIdentity
		}
		seen[r.ID] = true
		out = append(out, RedirectRecord{ID: r.ID, RedirectFields: fields})
	}
	return out, nil
}

func redirectFromFields(id string, fields *RedirectFields) (Redirect, error) {
	if fields == nil || len(fields.Names) < 1 || len(fields.Names) > 64 || len(fields.Destination) > 8192 || len(fields.ErrorPages) > 5 {
		return Redirect{}, ErrRedirectInput
	}
	r := Redirect{ID: id, Names: slices.Clone(fields.Names), Disabled: fields.Disabled, Destination: fields.Destination, Code: fields.Code, PreservePath: fields.PreservePath, Certificate: fields.Certificate, ForceSSL: fields.ForceSSL, ErrorPages: maps.Clone(fields.ErrorPages)}
	seen := map[string]bool{}
	for i, raw := range r.Names {
		n, err := name(raw, true)
		if err != nil || seen[n] {
			return Redirect{}, ErrRedirectInput
		}
		r.Names[i], seen[n] = n, true
	}
	if _, err := destination(r); err != nil || (r.ForceSSL && r.Certificate == "") || (r.Certificate != "" && !certificateID.MatchString(string(r.Certificate))) {
		return Redirect{}, ErrRedirectInput
	}
	for code, ref := range r.ErrorPages {
		if (code != 403 && code != 404 && code != 502 && code != 503 && code != 504) || !pageID.MatchString(ref) {
			return Redirect{}, ErrRedirectInput
		}
	}
	return r, nil
}

// ApplyRedirectMutation derives exactly one category-specific edit from an
// immutable authoritative snapshot. It never accepts a replacement Config
// from the client or edits another category. The full candidate still needs
// complete NGINX validation and coordinated authorized activation.
func ApplyRedirectMutation(previous Config, mutation RedirectMutation) (Config, string, error) {
	if _, err := RedirectRecords(previous); err != nil {
		return Config{}, "", err
	}
	candidate := cloneConfig(previous)
	if mutation.Operation == "create" {
		if mutation.ID != "" || mutation.ConfirmID != "" {
			return Config{}, "", ErrRedirectInput
		}
		id, err := newRevision()
		if err != nil {
			return Config{}, "", err
		}
		for _, r := range previous.Redirects {
			if r.ID == id {
				return Config{}, "", ErrRedirectIdentity
			}
		}
		r, err := redirectFromFields(id, mutation.Fields)
		if err != nil {
			return Config{}, "", err
		}
		candidate.Redirects = append(candidate.Redirects, r)
		return candidate, id, nil
	}
	if (mutation.Operation != "update" && mutation.Operation != "delete") || !revisionPattern.MatchString(mutation.ID) {
		return Config{}, "", ErrRedirectInput
	}
	for i, r := range previous.Redirects {
		if r.ID != mutation.ID {
			continue
		}
		switch mutation.Operation {
		case "update":
			if mutation.ConfirmID != "" {
				return Config{}, "", ErrRedirectInput
			}
			next, err := redirectFromFields(r.ID, mutation.Fields)
			if err != nil {
				return Config{}, "", err
			}
			candidate.Redirects[i] = next
		case "delete":
			if mutation.Fields != nil || mutation.ConfirmID != r.ID {
				return Config{}, "", ErrRedirectConfirmation
			}
			candidate.Redirects = slices.Delete(candidate.Redirects, i, i+1)
		}
		return candidate, r.ID, nil
	}
	return Config{}, "", ErrRedirectNotFound
}

// VerifiedOperatorRevision is conservative: the persisted desired snapshot
// must render to the exact active configuration. Derived health state may
// require the HealthSession handoff path instead; never silently re-enable it.
func (e Engine) VerifiedOperatorRevision(ctx context.Context, c Config) (string, error) {
	raw, err := readRegular(e.path("active.conf"))
	if err != nil {
		return "", fmt.Errorf("%w: active configuration unavailable", ErrActivationConflict)
	}
	rev, err := revision(raw)
	if err != nil {
		return "", ErrActivationConflict
	}
	if err = e.verifySnapshot(ctx, rev, c); err != nil {
		return "", errors.Join(ErrActivationConflict, err)
	}
	return rev, nil
}
