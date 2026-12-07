// Package writeflow provides a reusable preview, confirmation, submission and
// verification boundary for CLI mutations. A plan is private and bound to the
// API origin and actor; callers supply domain-specific freshness checks.
package writeflow

import (
	"encoding/json"
	"errors"
	"time"

	"github.com/victorx98/sa2-cli/internal/session"
)

var ErrStale = errors.New("write plan expired or belongs to another session")

type Plan struct {
	Version   int             `json:"version"`
	Kind      string          `json:"kind"`
	Origin    string          `json:"origin"`
	Actor     string          `json:"actor"`
	ExpiresAt time.Time       `json:"expiresAt"`
	Payload   json.RawMessage `json:"payload"`
}

func Preview(path, kind, origin, actor string, ttl time.Duration, payload any) (Plan, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return Plan{}, err
	}
	p := Plan{Version: 1, Kind: kind, Origin: origin, Actor: actor, ExpiresAt: time.Now().Add(ttl), Payload: raw}
	encoded, err := json.Marshal(p)
	if err != nil {
		return Plan{}, err
	}
	if err = session.WritePlan(path, encoded); err != nil {
		return Plan{}, err
	}
	return p, nil
}

func Confirm(path, kind, origin, actor string, payload any) error {
	raw, err := session.ReadPlan(path)
	if err != nil {
		return err
	}
	var p Plan
	if json.Unmarshal(raw, &p) != nil || p.Version != 1 || p.Kind != kind || p.Origin != origin || p.Actor != actor || !time.Now().Before(p.ExpiresAt) {
		return ErrStale
	}
	if err := json.Unmarshal(p.Payload, payload); err != nil {
		return session.ErrPlanFile
	}
	return nil
}

// Execute enforces the common write sequence. validate must inspect current
// state before submit; verify must independently check the committed result.
// Callers should map an uncertain submit or failed verification to a domain
// error that tells the operator to inspect state before retrying.
func Execute[P any, R any](path, kind, origin, actor string, validate func(P) error, submit func(P) (R, error), verify func(R) error) (R, error) {
	var zero R
	var payload P
	if err := Confirm(path, kind, origin, actor, &payload); err != nil {
		return zero, err
	}
	if err := validate(payload); err != nil {
		return zero, err
	}
	result, err := submit(payload)
	if err != nil {
		return zero, err
	}
	if err := verify(result); err != nil {
		return zero, err
	}
	return result, nil
}
