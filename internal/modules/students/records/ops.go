// Package records holds the student record commands that map one API
// operation each: the my-students table, profiles, service records, offers,
// incentives, Feishu group chats, AI profiles and student merges.
package records

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/catalog"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

// Path and query options come from the bundled contract, so their names and
// checks follow it.

type inputKind uint8

const (
	noInput      inputKind = iota
	jsonInput              // --input FILE with a JSON object, checked against the contract
	optionalJSON           // like jsonInput; {} when --input is absent
)

const (
	maxInputBytes = 1 << 20
	// The my-students table and service records can return many wide rows.
	maxResultBytes = 16 << 20
)

type spec struct {
	method, path string
	write        bool
	input        inputKind
	read         string            // GET path whose result the preview shows as "current"
	readQuery    []string          // body fields the preview read sends as query parameters
	note         string            // impact shown in the preview
	flags        map[string]string // option names for parameters whose own name is unclear
	params       []param
}

type param struct {
	flag, name, in string
	required       bool
	kind           string
	enum           []string
}

type group struct {
	name, overview string
	specs          map[string]*spec
	help           string
}

var (
	segment = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,199}$`)

	outcomeUnknown = clierr.New("STUDENT_RECORD_OUTCOME_UNKNOWN",
		"The change may have been saved. Read the student's record before retrying.", 1)
	notDeployed = &api.BusinessError{Status: http.StatusNotFound, Code: "STUDENT_RECORDS_API_NOT_DEPLOYED",
		Message: "The selected SA2 environment does not provide this student record API."}
)

func kebab(name string) string {
	var b strings.Builder
	for i, r := range name {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('-')
			}
			r += 'a' - 'A'
		}
		b.WriteRune(r)
	}
	return b.String()
}

// prepare reads each operation's parameters from the contract and builds the help.
func (g *group) prepare() app.Command {
	names := make([]string, 0, len(g.specs))
	for name, s := range g.specs {
		names = append(names, name)
		s.params = nil
		list, err := catalog.StudentRecordsParameters(s.method, s.path)
		if err != nil {
			panic(fmt.Sprintf("student records contract is missing %s %s", s.method, s.path))
		}
		for _, p := range list {
			// Header parameters only carry client tracing.
			if p.In != "path" && p.In != "query" {
				continue
			}
			var schema struct {
				Type  string   `json:"type"`
				Enum  []string `json:"enum"`
				Items struct {
					Enum []string `json:"enum"`
				} `json:"items"`
			}
			_ = json.Unmarshal(p.Schema, &schema)
			enum := schema.Enum
			if schema.Type == "array" {
				enum = schema.Items.Enum
			}
			name := kebab(p.Name)
			if alias, ok := s.flags[p.Name]; ok {
				name = alias
			}
			s.params = append(s.params, param{flag: name, name: p.Name, in: p.In,
				required: p.Required || p.In == "path", kind: schema.Type, enum: enum})
		}
		slices.SortStableFunc(s.params, func(a, b param) int {
			if a.required != b.required {
				if a.required {
					return -1
				}
				return 1
			}
			return 0
		})
	}
	slices.Sort(names)
	var help strings.Builder
	for _, name := range names {
		help.WriteString(g.usage(name) + "\n")
	}
	help.WriteString("sa2 " + g.name + " schema --operation NAME\n\n")
	help.WriteString("Options follow the SA2 contract. Lists take comma-separated values. --input takes a JSON\n" +
		"file with the request body; schema --operation prints its fields. Writes preview by default;\n" +
		"repeat the command with --confirm to commit.\n")
	g.help = help.String()
	operations := map[string]app.Confirmation{"schema": app.Direct}
	for name, s := range g.specs {
		operations[name] = app.Direct
		if s.write {
			operations[name] = app.FlagConfirmation
		}
	}
	return app.Command{Path: g.name, Overview: g.overview, Help: g.help, Operations: operations,
		Parser: app.ConfirmationParser(g.parse)}
}

func (g *group) usage(name string) string {
	s := g.specs[name]
	parts := []string{"sa2", g.name, name}
	for _, p := range s.params {
		value := "TEXT"
		switch {
		case len(p.enum) > 0 && len(p.enum) <= 4:
			value = strings.Join(p.enum, "|")
		case p.kind == "integer" || p.kind == "number":
			value = "N"
		case p.kind == "boolean":
			value = "true|false"
		case p.kind == "array":
			value = "VALUE[,VALUE...]"
		case p.name == "id" || strings.HasSuffix(p.name, "Id"):
			value = "ID"
		}
		option := "--" + p.flag + " " + value
		if !p.required {
			option = "[" + option + "]"
		}
		parts = append(parts, option)
	}
	switch s.input {
	case jsonInput:
		parts = append(parts, "--input FILE")
	case optionalJSON:
		parts = append(parts, "[--input FILE]")
	}
	if s.write {
		parts = append(parts, "[--confirm]")
	}
	return strings.Join(parts, " ")
}

type request struct {
	group, name string
	spec        *spec
	path, read  string
	query       url.Values
	readQuery   url.Values
	body        map[string]any
	confirm     bool
}

func (g *group) parse(argv []string) (app.Invocation, error) {
	if len(argv) == 0 || isHelp(argv[0]) {
		return app.Invocation{}, flag.ErrHelp
	}
	if argv[0] == "schema" {
		return g.parseSchema(argv[1:])
	}
	s, ok := g.specs[argv[0]]
	if !ok {
		return app.Invocation{}, clierr.Argument
	}
	r, err := s.parse(argv[1:])
	if err != nil {
		return app.Invocation{}, err
	}
	r.group, r.name = g.name, argv[0]
	return app.BindWrite(r.confirm, "", func(ctx context.Context, env app.Env, decision app.Decision) (any, error) {
		return r.run(ctx, client{env}, decision)
	}), nil
}

func (g *group) parseSchema(argv []string) (app.Invocation, error) {
	flags := newFlags()
	name := flags.String("operation", "", "")
	if err := parseFlags(flags, argv); err != nil {
		return app.Invocation{}, err
	}
	s, ok := g.specs[*name]
	if !ok || s.input == noInput {
		return app.Invocation{}, invalid("operation", "a command of this group that takes --input")
	}
	return app.Invocation{Access: app.Local, Run: func(context.Context, app.Env) (any, error) {
		return catalog.StudentRecordsRequestBody(s.method, s.path)
	}}, nil
}

func (s *spec) parse(argv []string) (request, error) {
	r := request{spec: s, path: s.path, read: s.read, query: url.Values{}}
	flags := newFlags()
	values := make([]*string, len(s.params))
	for i, p := range s.params {
		values[i] = flags.String(p.flag, "", "")
	}
	var input string
	if s.input != noInput {
		flags.StringVar(&input, "input", "", "")
	}
	if s.write {
		flags.BoolVar(&r.confirm, "confirm", false, "")
	}
	if err := parseFlags(flags, argv); err != nil {
		return r, err
	}
	for i, p := range s.params {
		if err := r.set(p, *values[i]); err != nil {
			return r, err
		}
	}
	switch {
	case s.input == jsonInput && input == "":
		return r, invalid("input", "a JSON file with the request body; see schema --operation")
	case s.input == optionalJSON && input == "":
		r.body = map[string]any{}
	case input != "":
		body, err := readInput(input)
		if err != nil {
			return r, err
		}
		if err := s.checkBody(body); err != nil {
			return r, err
		}
		r.body = body
	}
	return r, r.setReadQuery()
}

func (s *spec) checkBody(body map[string]any) error {
	schema, err := catalog.StudentRecordsRequestBody(s.method, s.path)
	if err != nil {
		return err
	}
	var properties map[string]json.RawMessage
	_ = json.Unmarshal(schema["properties"], &properties)
	if len(properties) == 0 {
		return clierr.New("INTERNAL_ERROR", "The bundled request schema could not be read.", 1)
	}
	for key := range body {
		if _, ok := properties[key]; !ok {
			return clierr.New("INVALID_ARGUMENT", fmt.Sprintf("The request does not accept the field %q. Check schema --operation.", key), 2)
		}
	}
	var required []string
	_ = json.Unmarshal(schema["required"], &required)
	for _, key := range required {
		if _, ok := body[key]; !ok {
			return clierr.New("INVALID_ARGUMENT", fmt.Sprintf("The request needs the field %q. Check schema --operation.", key), 2)
		}
	}
	return nil
}

// setReadQuery copies body fields that the preview read takes as query
// parameters, such as the month of a monthly report.
func (r *request) setReadQuery() error {
	if len(r.spec.readQuery) == 0 {
		return nil
	}
	r.readQuery = url.Values{}
	for _, key := range r.spec.readQuery {
		value, ok := r.body[key].(string)
		if !ok || value == "" || text(key, value, 200) != nil {
			return invalid("input", fmt.Sprintf("a JSON file whose %q is a short text", key))
		}
		r.readQuery.Set(key, value)
	}
	return nil
}

// set validates one path or query option against its contract type.
func (r *request) set(p param, value string) error {
	if value == "" {
		if p.required {
			return invalid(p.flag, "a value")
		}
		return nil
	}
	if p.in == "path" {
		if len(p.enum) > 0 && !slices.Contains(p.enum, value) {
			return invalid(p.flag, strings.Join(p.enum, ", "))
		}
		if !segment.MatchString(value) {
			return invalid(p.flag, "an ID")
		}
		r.path = strings.ReplaceAll(r.path, "{"+p.name+"}", url.PathEscape(value))
		r.read = strings.ReplaceAll(r.read, "{"+p.name+"}", url.PathEscape(value))
		return nil
	}
	items := []string{value}
	if p.kind == "array" {
		var err error
		if items, err = split(p.flag, value); err != nil {
			return err
		}
	}
	for _, item := range items {
		var err error
		switch {
		case len(p.enum) > 0:
			if !slices.Contains(p.enum, item) {
				err = invalid(p.flag, strings.Join(p.enum, ", "))
			}
		case p.kind == "integer":
			if _, e := strconv.Atoi(item); e != nil {
				err = invalid(p.flag, "a whole number")
			}
		case p.kind == "number":
			if _, e := strconv.ParseFloat(item, 64); e != nil {
				err = invalid(p.flag, "a number")
			}
		case p.kind == "boolean":
			if item != "true" && item != "false" {
				err = invalid(p.flag, "true, false")
			}
		default:
			err = text(p.flag, item, 500)
		}
		if err != nil {
			return err
		}
		r.query.Add(p.name, item)
	}
	return nil
}

type client struct{ app.Env }

func (r request) run(ctx context.Context, c client, decision app.Decision) (any, error) {
	s := r.spec
	if !s.write {
		return r.send(ctx, c)
	}
	preview := map[string]any{"action": r.group + " " + r.name, "submitted": false,
		"request": map[string]any{"method": s.method, "path": r.path, "query": r.query, "body": r.body}}
	if s.note != "" {
		preview["impact"] = s.note
	}
	if r.read != "" && !strings.Contains(r.read, "{") {
		current, err := c.send(ctx, api.Call{Method: http.MethodGet, Path: r.read, Query: r.readQuery,
			MissingRoute: notDeployed, Safety: api.ReadOnly})
		if err != nil {
			return nil, err
		}
		preview["current"] = current
	}
	return decision.Apply(preview, func() (any, error) {
		result, err := r.send(ctx, c)
		if err != nil {
			return nil, err
		}
		return map[string]any{"submitted": true, "result": result}, nil
	})
}

func (r request) send(ctx context.Context, c client) (any, error) {
	call := api.Call{Method: r.spec.method, Path: r.path, Query: r.query, MissingRoute: notDeployed, Safety: api.ReadOnly}
	if r.spec.write {
		call.Safety = api.UnsafeWrite
	}
	if r.body != nil {
		call.Body = r.body
	}
	return c.send(ctx, call)
}

// send accepts empty success bodies, which several write operations return.
func (c client) send(ctx context.Context, call api.Call) (any, error) {
	var result any
	err := c.API.Stream(ctx, c.Origin, c.Token, call, func(res *http.Response) error {
		raw, err := io.ReadAll(io.LimitReader(res.Body, maxResultBytes+1))
		if err != nil || len(raw) > maxResultBytes {
			return api.ErrInvalidResponse
		}
		if len(bytes.TrimSpace(raw)) > 0 && json.Unmarshal(raw, &result) != nil {
			return api.ErrInvalidResponse
		}
		return nil
	})
	if errors.Is(err, api.ErrOutcomeUnknown) || call.Safety == api.UnsafeWrite && errors.Is(err, api.ErrInvalidResponse) {
		return nil, outcomeUnknown
	}
	return result, err
}

func newFlags() *flag.FlagSet {
	flags := flag.NewFlagSet("students", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	return flags
}

func parseFlags(flags *flag.FlagSet, argv []string) error {
	if err := flags.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return flag.ErrHelp
		}
		return clierr.Argument
	}
	if flags.NArg() != 0 {
		return clierr.Argument
	}
	return nil
}

func invalid(option, expected string) error {
	return clierr.New("INVALID_ARGUMENT", fmt.Sprintf("Use %s for --%s.", expected, option), 2)
}

// split reads a comma-separated option and rejects empty items.
func split(option, value string) ([]string, error) {
	var items []string
	for _, item := range strings.Split(value, ",") {
		item = strings.TrimSpace(item)
		if item == "" || len(item) > 200 {
			return nil, invalid(option, "comma-separated values")
		}
		items = append(items, item)
	}
	return items, nil
}

func text(option, value string, max int) error {
	if len([]rune(value)) > max || strings.ContainsAny(value, "\x00\r\n") {
		return invalid(option, fmt.Sprintf("a single line of at most %d characters", max))
	}
	return nil
}

// readInput reads a private JSON object, such as a request body draft.
func readInput(path string) (map[string]any, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, clierr.New("INVALID_ARGUMENT", "Could not read the --input file.", 2)
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxInputBytes+1))
	if err != nil || len(raw) > maxInputBytes {
		return nil, clierr.New("INVALID_ARGUMENT", "Use a readable --input file of at most 1 MiB.", 2)
	}
	var body map[string]any
	if json.Unmarshal(raw, &body) != nil || body == nil {
		return nil, clierr.New("INVALID_ARGUMENT", "The --input file must contain one JSON object.", 2)
	}
	return body, nil
}

func isHelp(arg string) bool { return arg == "--help" || arg == "-h" }
