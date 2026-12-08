package app

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"github.com/victorx98/sa2-cli/internal/platform/session"
)

// Confirmation is mandatory for every executable path. Direct also covers
// existing actions such as login and server-side previews that run immediately.
type Confirmation uint8

const (
	Direct Confirmation = iota + 1
	FlagConfirmation
	PlanConfirmation
)

type writeRequest struct {
	confirmed bool
	plan      string
	submit    Handler
}

// Decision is selected by the registry, never by inspecting raw argument strings.
type Decision bool

func (d Decision) Apply(preview any, submit func() (any, error)) (any, error) {
	if !d {
		return preview, nil
	}
	return submit()
}

func BindWrite(confirmed bool, plan string, run func(context.Context, Env, Decision) (any, error)) Invocation {
	return Invocation{
		Run: func(ctx context.Context, e Env) (any, error) { return run(ctx, e, false) },
		write: &writeRequest{
			confirmed: confirmed,
			plan:      plan,
			submit:    func(ctx context.Context, e Env) (any, error) { return run(ctx, e, true) },
		},
	}
}

func (i Invocation) bind(policy Confirmation) (Invocation, error) {
	if i.Run == nil {
		return Invocation{}, clierr.New("INTERNAL_ERROR", "Missing command handler.", 1)
	}
	if policy == Direct {
		return i, nil
	}
	if i.write == nil {
		return Invocation{}, clierr.New("INTERNAL_ERROR", "Missing confirmation handler.", 1)
	}
	if policy == PlanConfirmation && i.write.confirmed != (i.write.plan != "") {
		return Invocation{}, clierr.Argument
	}
	if i.write.confirmed {
		i.Run = i.write.submit
	}
	return i, nil
}

var ErrStalePlan = errors.New("write plan expired or belongs to another session")

type Plan struct {
	Version   int             `json:"version"`
	Kind      string          `json:"kind"`
	Origin    string          `json:"origin"`
	Actor     string          `json:"actor"`
	ExpiresAt time.Time       `json:"expiresAt"`
	Payload   json.RawMessage `json:"payload"`
}

func PreviewPlan(path, kind, origin, actor string, ttl time.Duration, payload any) (Plan, error) {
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

func ConfirmPlan(path, kind, origin, actor string, payload any) error {
	raw, err := session.ReadPlan(path)
	if err != nil {
		return err
	}
	var p Plan
	if json.Unmarshal(raw, &p) != nil || p.Version != 1 || p.Kind != kind || p.Origin != origin || p.Actor != actor || !time.Now().Before(p.ExpiresAt) {
		return ErrStalePlan
	}
	if err := json.Unmarshal(p.Payload, payload); err != nil {
		return session.ErrPlanFile
	}
	return nil
}

// ExecutePlan enforces the common write sequence. validate must inspect current
// state before submit; verify must independently check the committed result.
// Callers should map an uncertain submit or failed verification to a domain
// error that tells the operator to inspect state before retrying.
func ExecutePlan[P any, R any](path, kind, origin, actor string, validate func(P) error, submit func(P) (R, error), verify func(R) error) (R, error) {
	var zero R
	var payload P
	if err := ConfirmPlan(path, kind, origin, actor, &payload); err != nil {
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
