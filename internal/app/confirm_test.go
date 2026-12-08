package app

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestExecuteOrderAndBinding(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plan")
	if _, err := PreviewPlan(path, "create", "https://api.example", "actor", time.Minute, struct {
		Value int `json:"value"`
	}{7}); err != nil {
		t.Fatal(err)
	}
	steps := []string{}
	run := func(actor string) (int, error) {
		return ExecutePlan(path, "create", "https://api.example", actor,
			func(p struct {
				Value int `json:"value"`
			}) error {
				steps = append(steps, "validate")
				if p.Value != 7 {
					t.Fatal("wrong payload")
				}
				return nil
			},
			func(p struct {
				Value int `json:"value"`
			}) (int, error) {
				steps = append(steps, "submit")
				return p.Value, nil
			},
			func(v int) error {
				steps = append(steps, "verify")
				if v != 7 {
					t.Fatal("wrong result")
				}
				return nil
			})
	}
	if _, err := run("other"); !errors.Is(err, ErrStalePlan) {
		t.Fatalf("wrong actor accepted: %v", err)
	}
	if len(steps) != 0 {
		t.Fatal("submitted stale plan")
	}
	v, err := run("actor")
	if err != nil || v != 7 || !reflect.DeepEqual(steps, []string{"validate", "submit", "verify"}) {
		t.Fatalf("bad sequence: %v %v %v", v, err, steps)
	}
}
