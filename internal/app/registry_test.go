package app

import (
	"context"
	"flag"
	"io"
	"strings"
	"testing"
)

func TestRegistryOperationOwnership(t *testing.T) {
	parse := Parser{Parse: func([]string) (Invocation, error) {
		return Invocation{Run: func(context.Context, Env) (any, error) { return "ok", nil }}, nil
	}}
	group := Command{Path: "students", Operations: map[string]Confirmation{"list": Direct}, Parser: parse}
	nested := Command{Path: "students mentors", Operations: map[string]Confirmation{"get": Direct}, Parser: parse}
	r := NewRegistry(Module{[]Command{group, nested}})
	cmd, rest, ok := r.Lookup([]string{"students", "mentors", "get", "--help"})
	if !ok || cmd.Path != "students mentors get" || len(rest) != 1 || rest[0] != "--help" {
		t.Fatalf("selected %q with %v", cmd.Path, rest)
	}
	if _, _, ok := r.Lookup([]string{"students mentors"}); ok {
		t.Fatal("accepted a single argument as two words")
	}
	if err := r.Validate([]string{"students", "unregistered"}); err == nil {
		t.Fatal("group parser executed an undeclared leaf")
	}
	for _, tc := range []struct {
		name  string
		other Command
	}{
		{"duplicate group", group},
		{"shadowed leaf", Command{Path: "students list", Operations: map[string]Confirmation{"": Direct}, Parser: parse}},
		{"missing policy", Command{Path: "new", Parser: parse}},
		{"invalid policy", Command{Path: "new", Operations: map[string]Confirmation{"": 0}, Parser: parse}},
		{"write without handler", Command{Path: "new", Operations: map[string]Confirmation{"": FlagConfirmation}, Parser: parse}},
	} {
		for _, order := range [][]Command{{group, tc.other}, {tc.other, group}} {
			t.Run(tc.name, func(t *testing.T) {
				defer func() {
					if recover() == nil {
						t.Error("invalid registration accepted")
					}
				}()
				NewRegistry(Module{order})
			})
		}
	}
}

func TestDispatcherSelectsConfirmedHandler(t *testing.T) {
	type intent struct {
		confirmed bool
		plan      string
	}
	parse := func(argv []string) (intent, error) {
		var i intent
		f := flag.NewFlagSet(argv[0], flag.ContinueOnError)
		f.SetOutput(io.Discard)
		f.BoolVar(&i.confirmed, "confirm", false, "")
		f.StringVar(&i.plan, "plan", "", "")
		f.String("title", "", "")
		err := f.Parse(argv[1:])
		return i, err
	}
	for _, tc := range []struct {
		args       string
		want       any
		wantWrites int
	}{
		{"read --confirm", "preview", 0},
		{"edit", "preview", 0},
		{"edit --confirm=false", "preview", 0},
		{"edit --title --confirm", "preview", 0},
		{"edit --confirm --confirm=false", "preview", 0},
		{"edit --confirm=true", "submitted", 1},
		{"upload", "preview", 0},
		{"upload --plan sample", nil, 0},
		{"upload --confirm", nil, 0},
		{"upload --confirm=false --plan sample", nil, 0},
		{"upload --plan sample --confirm", "submitted", 1},
	} {
		t.Run(tc.args, func(t *testing.T) {
			writes := 0
			cmd := Command{
				Path:       "fixture",
				Operations: map[string]Confirmation{"read": Direct, "edit": FlagConfirmation, "upload": PlanConfirmation},
				Parser: WithConfirmation(parse, func(i intent) (bool, string) { return i.confirmed, i.plan }, func(_ context.Context, _ Env, _ intent, decision Decision) (any, error) {
					return decision.Apply("preview", func() (any, error) {
						writes++
						return "submitted", nil
					})
				}),
			}
			r := NewRegistry(Module{[]Command{cmd}})
			opts, err := r.parse(strings.Fields("fixture " + tc.args))
			if (err != nil) != (tc.want == nil) {
				t.Fatalf("unexpected parsing result: %v", err)
			}
			if err == nil {
				got, err := opts.invocation.Run(t.Context(), Env{})
				if err != nil || got != tc.want {
					t.Fatalf("got %v, %v; want %v", got, err, tc.want)
				}
			}
			if writes != tc.wantWrites {
				t.Errorf("submitted %d times, want %d", writes, tc.wantWrites)
			}
		})
	}
}

func TestWriteCannotRunWithoutBoundConfirmation(t *testing.T) {
	called := false
	r := NewRegistry(Module{[]Command{{
		Path:       "edit",
		Operations: map[string]Confirmation{"": FlagConfirmation},
		Parser: ConfirmationParser(func([]string) (Invocation, error) {
			return Invocation{Run: func(context.Context, Env) (any, error) {
				called = true
				return nil, nil
			}}, nil
		}),
	}}})
	if err := r.Validate([]string{"edit", "--confirm"}); err == nil || called {
		t.Fatal("write accepted without binding the validated confirmation flag")
	}
}
