package app

import (
	"context"
	"encoding/json"
	"flag"
	"regexp"
	"slices"
	"strings"

	"github.com/victorx98/sa2-cli/internal/platform/catalog"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const schemaHelp = `sa2 schema [COMMAND...]
sa2 schema list [--service NAME]
sa2 schema OPERATION_ID [--role ROLE]
Describes the executable commands of this build as JSON, without signing in.
Each command lists its usage lines and its confirmation mode:
  none  runs directly (this does not mean read-only)
  flag  previews without --confirm and submits with --confirm
  plan  previews with --out FILE and submits with --plan FILE --confirm
Pass a command or group path, such as sessions or sessions plan create, to
select those commands and include the full help of their group.
`

// The schema command is built into every registry so that its description of
// the command tree always comes from the same registrations the parser uses.
func schemaCommand(r *Registry) Command {
	return Command{
		Path:       "schema",
		Overview:   "  schema [COMMAND...]                   Describe commands, usage and confirmation as JSON",
		Help:       schemaHelp,
		Operations: map[string]Confirmation{"": Direct},
		Parser: Parser{Parse: func(argv []string) (Invocation, error) {
			if len(argv) > 0 && (argv[0] == "list" || strings.Contains(argv[0], "_") || strings.Contains(argv[0], ".")) {
				service := ""
				role := ""
				if argv[0] == "list" {
					if len(argv) == 3 && argv[1] == "--service" && argv[2] != "" {
						service = argv[2]
					} else if len(argv) != 1 {
						return Invocation{}, clierr.Argument
					}
				} else if len(argv) == 3 && argv[1] == "--role" && argv[2] != "" {
					role = argv[2]
				} else if len(argv) != 1 {
					return Invocation{}, clierr.Argument
				}
				return Invocation{Access: Local, Run: func(context.Context, Env) (any, error) {
					operations, err := catalog.AccessOperations(service)
					if err != nil {
						return nil, err
					}
					if argv[0] == "list" {
						return map[string]any{"operations": operations}, nil
					}
					for _, operation := range operations {
						if operation.ID == argv[0] || operation.Key == argv[0] {
							if role == "" {
								return operation, nil
							}
							var access struct {
								RolesAnyOf []string `json:"rolesAnyOf"`
							}
							_ = json.Unmarshal(operation.Access, &access)
							allowed := len(access.RolesAnyOf) == 0 || slices.ContainsFunc(access.RolesAnyOf, func(item string) bool { return strings.EqualFold(item, role) })
							fields := make(map[string]string)
							for path, rule := range operation.Fields {
								state := "visible"
								if len(rule.VisibleRoles) > 0 && !slices.ContainsFunc(rule.VisibleRoles, func(item string) bool { return strings.EqualFold(item, role) }) {
									state = "restricted"
									if slices.ContainsFunc(rule.MaskedRoles, func(item string) bool { return strings.EqualFold(item, role) }) {
										state = "masked"
									}
								}
								if len(rule.WritableRoles) > 0 && !slices.ContainsFunc(rule.WritableRoles, func(item string) bool { return strings.EqualFold(item, role) }) {
									state += ",notWritable"
								}
								fields[path] = state
							}
							return map[string]any{"operation": operation, "role": role, "roleAllowed": allowed, "fields": fields}, nil
						}
					}
					return nil, clierr.New("INVALID_ARGUMENT", "No API operation matches this ID.", 2)
				}}, nil
			}
			for _, arg := range argv {
				if arg == "--help" || arg == "-h" {
					return Invocation{}, flag.ErrHelp
				}
				if strings.HasPrefix(arg, "-") || len(strings.Fields(arg)) != 1 {
					return Invocation{}, clierr.Argument
				}
			}
			query := strings.Join(argv, " ")
			groups := r.describe(query)
			if len(groups) == 0 {
				return Invocation{}, clierr.New("INVALID_ARGUMENT", "No command matches this path. Run sa2 schema to list every command.", 2)
			}
			return Invocation{Access: Local, Run: func(context.Context, Env) (any, error) {
				return map[string]any{"groups": groups}, nil
			}}, nil
		}},
	}
}

type groupSchema struct {
	Group    string          `json:"group"`
	Summary  string          `json:"summary,omitempty"`
	Help     string          `json:"help,omitempty"`
	Commands []commandSchema `json:"commands"`
}

type commandSchema struct {
	Command      string   `json:"command"`
	Description  string   `json:"description,omitempty"`
	Confirmation string   `json:"confirmation"`
	Usage        []string `json:"usage,omitempty"`
	genericUsage bool
}

var confirmationNames = map[Confirmation]string{Direct: "none", FlagConfirmation: "flag", PlanConfirmation: "plan"}

// describe lists the executable paths equal to or below query. An empty query
// selects every command and leaves out the full help text to keep it short.
func (r Registry) describe(query string) []groupSchema {
	var groups []groupSchema
	for _, group := range r.ordered {
		g := groupSchema{Group: group.Path, Summary: overviewSummary(group.Overview)}
		index := map[string]int{}
		for suffix, policy := range group.Operations {
			path := strings.TrimSpace(group.Path + " " + suffix)
			if query != "" && path != query && !strings.HasPrefix(path, query+" ") {
				continue
			}
			index[path] = len(g.Commands)
			g.Commands = append(g.Commands, commandSchema{Command: path, Description: group.Descriptions[suffix], Confirmation: confirmationNames[policy]})
		}
		if len(g.Commands) == 0 {
			continue
		}
		// Lines with a placeholder such as RESOURCE only describe the
		// commands that have no line of their own.
		lines := usageLines(group)
		for _, generic := range []bool{false, true} {
			for _, line := range lines {
				paths, placeholder := matchUsage(line, index)
				if placeholder != generic {
					continue
				}
				for _, path := range paths {
					c := &g.Commands[index[path]]
					if !generic || len(c.Usage) == 0 || c.genericUsage {
						c.Usage = append(c.Usage, line)
						c.genericUsage = generic
					}
				}
			}
		}
		slices.SortFunc(g.Commands, func(a, b commandSchema) int { return strings.Compare(a.Command, b.Command) })
		if query != "" {
			g.Help = group.Help
		}
		groups = append(groups, g)
	}
	return groups
}

var columns = regexp.MustCompile(`\s{2,}`)

// The root help aligns a usage column and a summary column on each line.
func overviewSummary(overview string) string {
	var parts []string
	for _, line := range strings.Split(overview, "\n") {
		if cols := columns.Split(strings.TrimSpace(line), 2); len(cols) == 2 {
			parts = append(parts, cols[1])
		}
	}
	return strings.Join(parts, "; ")
}

// usageLines joins indented continuation lines onto the "sa2 ..." line before
// them. Groups without their own help fall back to the root help entry.
func usageLines(group Command) []string {
	var lines []string
	if group.Help == "" {
		for _, line := range strings.Split(group.Overview, "\n") {
			if cols := columns.Split(strings.TrimSpace(line), 2); cols[0] != "" {
				lines = append(lines, "sa2 "+cols[0])
			}
		}
		return lines
	}
	continuing := false
	for _, line := range strings.Split(group.Help, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "sa2 "):
			lines = append(lines, trimmed)
			continuing = true
		case continuing && trimmed != "" && line != trimmed:
			lines[len(lines)-1] += " " + trimmed
		default:
			continuing = false
		}
	}
	return lines
}

var (
	commandWord = regexp.MustCompile(`^[a-z][a-z0-9-]*(\|[a-z][a-z0-9-]*)*$`)
	placeholder = regexp.MustCompile(`^[A-Z][A-Z0-9_]*$`)
)

// matchUsage returns the registered paths named by the longest command prefix
// of a usage line. Alternatives such as "get|delete" expand to each word, and
// a placeholder such as RESOURCE stands for any single word.
func matchUsage(line string, known map[string]int) ([]string, bool) {
	fields := strings.Fields(line)[1:]
	for len(fields) > 0 && strings.HasPrefix(fields[0], "[-") {
		end := slices.IndexFunc(fields, func(f string) bool { return strings.HasSuffix(f, "]") })
		if end < 0 {
			return nil, false
		}
		fields = fields[end+1:]
	}
	var words [][]string // nil stands for a placeholder
	for _, f := range fields {
		if commandWord.MatchString(f) {
			words = append(words, strings.Split(f, "|"))
		} else if placeholder.MatchString(f) && len(words) > 0 {
			words = append(words, nil)
		} else {
			break
		}
	}
	for n := len(words); n > 0; n-- {
		generic := slices.ContainsFunc(words[:n], func(choices []string) bool { return choices == nil })
		var found []string
		for path := range known {
			parts := strings.Fields(path)
			if len(parts) == n && matchesWords(parts, words) {
				found = append(found, path)
			}
		}
		if len(found) > 0 {
			slices.Sort(found)
			return found, generic
		}
	}
	return nil, false
}

func matchesWords(parts []string, words [][]string) bool {
	for i, part := range parts {
		if words[i] != nil && !slices.Contains(words[i], part) {
			return false
		}
	}
	return true
}
