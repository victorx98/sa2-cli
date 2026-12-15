package app

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"github.com/victorx98/sa2-cli/internal/platform/catalog"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

func schemaRegistry() Registry {
	run := func(context.Context, Env, Decision) (any, error) { return nil, nil }
	parse := ConfirmationParser(func([]string) (Invocation, error) { return BindWrite(false, "", run), nil })
	return NewRegistry(
		Module{[]Command{{Path: "login", Overview: "  login --email EMAIL                   Sign in\n  login --feishu                        Scan with Feishu",
			Operations: map[string]Confirmation{"": Direct}, Parser: parse}}},
		Module{[]Command{{Path: "records", Overview: "  records                               Keep service records",
			Help: `sa2 records list --student-id ID [--page N]
sa2 records get|delete --id ID
sa2 records plan create --student-id ID
                        --out FILE
Notes that are not usage lines.
sa2 records create --plan FILE --confirm
sa2 [--api-url ORIGIN] records KIND export --id ID
sa2 records notes export --id ID --format pdf
`,
			Operations: map[string]Confirmation{"list": Direct, "get": Direct, "delete": FlagConfirmation, "plan create": Direct,
				"create": PlanConfirmation, "notes export": Direct, "files export": Direct, "files get": Direct},
			Parser: parse}}},
	)
}

func TestSchemaListsPinnedAPIOperations(t *testing.T) {
	r := schemaRegistry()
	cmd, rest, ok := r.Lookup([]string{"schema", "list", "--service", "reports"})
	if !ok {
		t.Fatal("schema command missing")
	}
	inv, err := cmd.Parse(rest)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Access != Local {
		t.Fatal("API schema inspection must be offline")
	}
	result, err := inv.Run(t.Context(), Env{})
	if err != nil {
		t.Fatal(err)
	}
	operations := result.(map[string]any)["operations"].([]catalog.AccessOperation)
	if len(operations) == 0 {
		t.Fatal("expected pinned report operations")
	}
	for _, operation := range operations {
		if operation.Service != "reports" {
			t.Fatalf("unexpected service %q", operation.Service)
		}
	}
}

func TestSchemaShowsRoleViewForMonthlyReport(t *testing.T) {
	r := schemaRegistry()
	cmd, rest, ok := r.Lookup([]string{"schema", "reports.monthly.get", "--role", "student"})
	if !ok {
		t.Fatal("schema command missing")
	}
	inv, err := cmd.Parse(rest)
	if err != nil {
		t.Fatal(err)
	}
	result, err := inv.Run(t.Context(), Env{})
	if err != nil {
		t.Fatal(err)
	}
	view := result.(map[string]any)
	if view["role"] != "student" {
		t.Fatalf("unexpected role view: %#v", view)
	}
	operation := view["operation"].(catalog.AccessOperation)
	if operation.Key != "reports.monthly.get" {
		t.Fatalf("unexpected operation: %#v", operation)
	}
	if fields := view["fields"].(map[string]string); fields["/createdBy"] != "restricted" {
		t.Fatalf("student field view is wrong: %#v", fields)
	}
}

func TestSchemaShowsRoleViewForMentorProfile(t *testing.T) {
	r := schemaRegistry()
	for _, tc := range []struct {
		role    string
		visible map[string]bool
	}{
		{"Counselor", map[string]bool{"/email": true, "/counselorNote": true, "/serviceRatings": true}},
		{"Admin", map[string]bool{"/email": true, "/counselorNote": false, "/serviceRatings": true}},
		{"Mentor", map[string]bool{"/email": false, "/counselorNote": false, "/serviceRatings": false}},
	} {
		t.Run(tc.role, func(t *testing.T) {
			cmd, args, ok := r.Lookup([]string{"schema", "MentorProfileController_getProfile", "--role", tc.role})
			if !ok {
				t.Fatal("schema command missing")
			}
			inv, err := cmd.Parse(args)
			if err != nil {
				t.Fatal(err)
			}
			if inv.Access != Local {
				t.Fatal("mentor profile schema must run offline")
			}
			result, err := inv.Run(t.Context(), Env{})
			if err != nil {
				t.Fatal(err)
			}
			view := result.(map[string]any)
			if view["roleAllowed"] != true {
				t.Fatalf("role should be allowed to call the operation: %#v", view)
			}
			fields := view["fields"].(map[string]string)
			for field, visible := range tc.visible {
				want := "restricted"
				if visible {
					want = "visible"
				}
				if fields[field] != want {
					t.Errorf("%s = %q, want %q", field, fields[field], want)
				}
			}
		})
	}
}

func describeQuery(t *testing.T, r Registry, argv ...string) []groupSchema {
	t.Helper()
	cmd, rest, ok := r.Lookup(append([]string{"schema"}, argv...))
	if !ok {
		t.Fatal("schema is not registered")
	}
	inv, err := cmd.Parse(rest)
	if err != nil {
		t.Fatal(err)
	}
	if inv.Access != Local {
		t.Fatal("schema must run without credentials")
	}
	out, err := inv.Run(t.Context(), Env{})
	if err != nil {
		t.Fatal(err)
	}
	return out.(map[string]any)["groups"].([]groupSchema)
}

func TestSchemaDescribesEveryRegisteredCommand(t *testing.T) {
	groups := describeQuery(t, schemaRegistry())
	var paths []string
	usage := map[string][]string{}
	confirm := map[string]string{}
	for _, g := range groups {
		if g.Help != "" {
			t.Fatalf("%s: the full listing omits help", g.Group)
		}
		for _, c := range g.Commands {
			paths = append(paths, c.Command)
			usage[c.Command], confirm[c.Command] = c.Usage, c.Confirmation
		}
	}
	want := []string{"login", "records create", "records delete", "records files export", "records files get",
		"records get", "records list", "records notes export", "records plan create", "schema"}
	slices.Sort(paths)
	if !slices.Equal(paths, want) {
		t.Fatalf("paths %v", paths)
	}
	for path, mode := range map[string]string{"records list": "none", "records delete": "flag", "records create": "plan"} {
		if confirm[path] != mode {
			t.Errorf("%s confirmation %q", path, confirm[path])
		}
	}
	for path, lines := range map[string][]string{
		"login":                {"sa2 login --email EMAIL", "sa2 login --feishu"},
		"records delete":       {"sa2 records get|delete --id ID"},
		"records plan create":  {"sa2 records plan create --student-id ID --out FILE"},
		"records create":       {"sa2 records create --plan FILE --confirm"},
		"records files export": {"sa2 [--api-url ORIGIN] records KIND export --id ID"},
		// A command's own line replaces the generic placeholder line.
		"records notes export": {"sa2 records notes export --id ID --format pdf"},
		"records files get":    nil,
	} {
		if !slices.Equal(usage[path], lines) {
			t.Errorf("%s usage %q", path, usage[path])
		}
	}
	if summary := groups[0].Summary; summary != "Sign in; Scan with Feishu" {
		t.Fatalf("summary %q", summary)
	}
}

func TestSchemaIncludesCommandDescription(t *testing.T) {
	r := NewRegistry(Module{[]Command{{Path: "items", Overview: "  items  Manage items",
		Descriptions: map[string]string{"list": "List items"}, Operations: map[string]Confirmation{"list": Direct},
		Parser: ConfirmationParser(func([]string) (Invocation, error) { return Invocation{}, nil })}}})
	groups := describeQuery(t, r, "items")
	if got := groups[0].Commands[0].Description; got != "List items" {
		t.Fatalf("description %q", got)
	}
}

func TestSchemaSelectsAPathWithItsHelp(t *testing.T) {
	r := schemaRegistry()
	groups := describeQuery(t, r, "records", "plan")
	if len(groups) != 1 || groups[0].Help == "" || len(groups[0].Commands) != 1 || groups[0].Commands[0].Command != "records plan create" {
		raw, _ := json.Marshal(groups)
		t.Fatalf("selected %s", raw)
	}
	for _, argv := range [][]string{{"schema", "record"}, {"schema", "records", "--confirm"}, {"schema", "records plan"}} {
		err := r.Validate(argv)
		if public, ok := clierr.Public(err); !ok || public.Exit != 2 {
			t.Errorf("%q: %v", argv, err)
		}
	}
	if err := r.Validate([]string{"schema", "records", "--help"}); err != nil {
		t.Fatal(err)
	}
}
