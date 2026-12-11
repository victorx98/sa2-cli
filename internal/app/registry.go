package app

import (
	"fmt"
	"slices"
	"strings"

	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

type Registry struct {
	commands map[string]Command
	ordered  []Command
	depth    int
}

func NewRegistry(modules ...Module) Registry {
	r := &Registry{commands: make(map[string]Command)}
	for _, module := range modules {
		for _, group := range module.Commands {
			r.register(group)
		}
	}
	// Registered last so that its description covers every module above.
	r.register(schemaCommand(r))
	return *r
}

func (r *Registry) register(group Command) {
	if group.Parse == nil || len(group.Operations) == 0 {
		panic(fmt.Sprintf("missing parser or operation policy for %q", group.Path))
	}
	r.ordered = append(r.ordered, group)
	if _, executable := group.Operations[""]; !executable {
		r.add(group, "", 0)
	}
	for suffix, policy := range group.Operations {
		if policy < Direct || policy > PlanConfirmation {
			panic(fmt.Sprintf("invalid confirmation policy for %q %q", group.Path, suffix))
		}
		if policy != Direct && !group.canConfirm {
			panic(fmt.Sprintf("missing confirmation handler for %q %q", group.Path, suffix))
		}
		r.add(group, suffix, policy)
	}
}

func (r *Registry) add(group Command, suffix string, policy Confirmation) {
	cmd := group
	if suffix != "" {
		cmd.Path += " " + suffix
	}
	parts := strings.Fields(cmd.Path)
	if len(parts) == 0 || strings.Join(parts, " ") != cmd.Path {
		panic(fmt.Sprintf("invalid command registration %q", cmd.Path))
	}
	if _, exists := r.commands[cmd.Path]; exists {
		panic("duplicate command: " + cmd.Path)
	}
	prefix := strings.Fields(suffix)
	cmd.Parse = func(rest []string) (Invocation, error) {
		inv, err := group.Parse(append(slices.Clone(prefix), rest...))
		if err != nil {
			return inv, err
		}
		// A group still parses incomplete paths to preserve its help and errors.
		// Only an explicitly registered leaf can reach an executable handler.
		if policy == 0 {
			return Invocation{}, clierr.Argument
		}
		return inv.bind(policy)
	}
	r.depth = max(r.depth, len(parts))
	r.commands[cmd.Path] = cmd
}

func (r Registry) Lookup(argv []string) (Command, []string, bool) {
	for n := min(len(argv), r.depth); n > 0; n-- {
		cmd, ok := r.commands[strings.Join(argv[:n], " ")]
		if ok && len(strings.Fields(cmd.Path)) == n {
			return cmd, argv[n:], true
		}
	}
	return Command{}, nil, false
}
