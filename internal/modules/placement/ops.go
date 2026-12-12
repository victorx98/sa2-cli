package placement

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/catalog"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

// The generated groups describe one API operation per command. Path and query
// options come from the bundled contract, so their names and checks follow it.

type inputKind uint8

const (
	noInput      inputKind = iota
	jsonInput              // --input FILE with a JSON object, checked against the contract
	optionalJSON           // like jsonInput; {} when --input is absent
	fileInput              // --file PATH sent as multipart field "file"
	fileOrJSON             // either --file or --input
)

const (
	maxUploadBytes   = 20 << 20
	maxDownloadBytes = 1 << 30
)

type spec struct {
	method, path string
	write        bool
	input        inputKind
	read         string   // GET path whose result the preview shows as "current"
	note         string   // impact shown in the preview
	redact       bool     // hide password fields in output
	forbid       []string // body fields the CLI never sends
	secret       string   // body field read from --password-stdin when committing
	ids          string   // body array filled from --user-ids
	download     bool     // write the response to --out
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

var pathParam = regexp.MustCompile(`\{([A-Za-z]+)\}`)
var segment = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.:-]{0,199}$`)
var secretKey = regexp.MustCompile(`(?i)password`)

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
		list, err := catalog.PlacementParameters(s.method, s.path)
		if err != nil {
			panic(fmt.Sprintf("placement contract is missing %s %s", s.method, s.path))
		}
		for _, p := range list {
			// Header parameters only carry client tracing, such as a PostHog correlation ID.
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
			s.params = append(s.params, param{flag: kebab(p.Name), name: p.Name, in: p.In,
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
	case fileInput:
		parts = append(parts, "--file FILE")
	case fileOrJSON:
		parts = append(parts, "(--file FILE | --input FILE)")
	}
	if s.ids != "" {
		parts = append(parts, "--user-ids ID[,ID...]", "--password-stdin")
	}
	if s.download {
		parts = append(parts, "--out FILE")
	}
	if s.write {
		parts = append(parts, "[--confirm]")
	}
	return strings.Join(parts, " ")
}

type request struct {
	group, name   string
	spec          *spec
	path, read    string
	query         url.Values
	body          map[string]any
	file, out     string
	userIDs       []string
	passwordStdin bool
	confirm       bool
}

func (g *group) parse(argv []string) (app.Invocation, error) {
	if len(argv) == 0 || isHelp(argv[0]) {
		return app.Invocation{}, flag.ErrHelp
	}
	if argv[0] == "schema" {
		return g.parseSchema(argv[1:])
	}
	for n := min(3, len(argv)); n > 0; n-- {
		name := strings.Join(argv[:n], " ")
		if s, ok := g.specs[name]; ok {
			r, err := s.parse(argv[n:])
			if err != nil {
				return app.Invocation{}, err
			}
			r.group, r.name = g.name, name
			return app.BindWrite(r.confirm, "", func(ctx context.Context, env app.Env, decision app.Decision) (any, error) {
				return r.run(ctx, client{env}, decision)
			}), nil
		}
	}
	return app.Invocation{}, clierr.Argument
}

func (g *group) parseSchema(argv []string) (app.Invocation, error) {
	flags := newFlags()
	name := flags.String("operation", "", "")
	if err := parseFlags(flags, argv); err != nil {
		return app.Invocation{}, err
	}
	s, ok := g.specs[*name]
	if !ok || s.input == noInput || s.input == fileInput {
		return app.Invocation{}, invalid("operation", "a command of this group that takes --input")
	}
	return local(func() (any, error) { return catalog.PlacementRequestBody(s.method, s.path) }), nil
}

func (s *spec) parse(argv []string) (request, error) {
	r := request{spec: s, path: s.path, read: s.read, query: url.Values{}}
	flags := newFlags()
	values := make([]*string, len(s.params))
	for i, p := range s.params {
		values[i] = flags.String(p.flag, "", "")
	}
	var input, ids string
	if s.input == jsonInput || s.input == optionalJSON || s.input == fileOrJSON {
		flags.StringVar(&input, "input", "", "")
	}
	if s.input == fileInput || s.input == fileOrJSON {
		flags.StringVar(&r.file, "file", "", "")
	}
	if s.download {
		flags.StringVar(&r.out, "out", "", "")
	}
	if s.ids != "" {
		flags.StringVar(&ids, "user-ids", "", "")
		flags.BoolVar(&r.passwordStdin, "password-stdin", false, "")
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
	case s.input == fileInput && r.file == "":
		return r, invalid("file", "the path of the file to upload")
	case s.input == fileOrJSON && (r.file == "") == (input == ""):
		return r, invalid("file", "a file path, or use --input instead")
	case s.input == jsonInput && input == "":
		return r, invalid("input", "a JSON file with the request body; see schema --operation")
	case s.download && r.out == "":
		return r, invalid("out", "a new file path")
	}
	if r.file != "" {
		if info, err := os.Stat(r.file); err != nil || !info.Mode().IsRegular() || info.Size() > maxUploadBytes {
			return r, invalid("file", "a readable file of at most 20 MiB")
		}
	}
	if r.out != "" {
		if _, err := os.Lstat(r.out); !errors.Is(err, os.ErrNotExist) {
			return r, invalid("out", "a path that does not exist yet")
		}
	}
	if s.ids != "" {
		var err error
		if r.userIDs, err = list("user-ids", ids, func(v string) bool { return segment.MatchString(v) }); err != nil || len(r.userIDs) == 0 {
			return r, invalid("user-ids", "comma-separated user IDs")
		}
		if !r.passwordStdin {
			return r, invalid("password-stdin", "the flag; the new password is read from standard input")
		}
		r.body = map[string]any{s.ids: r.userIDs}
	}
	if s.input == optionalJSON && input == "" {
		r.body = map[string]any{}
	}
	if input != "" {
		body, err := readInput(input)
		if err != nil {
			return r, err
		}
		if err := s.checkBody(body); err != nil {
			return r, err
		}
		r.body = body
	}
	return r, nil
}

func (s *spec) checkBody(body map[string]any) error {
	for _, key := range append(slices.Clone(s.forbid), s.secret) {
		if _, ok := body[key]; ok && key != "" {
			return clierr.New("INVALID_ARGUMENT", fmt.Sprintf("The CLI does not send %q. Change it in the SA2 web app.", key), 2)
		}
	}
	schema, err := catalog.PlacementRequestBody(s.method, s.path)
	if err != nil {
		return err
	}
	if err := checkFields(body, object(schema).fields("properties")); err != nil {
		return err
	}
	var required []string
	_ = json.Unmarshal(object(schema)["required"], &required)
	for _, key := range required {
		if _, ok := body[key]; !ok && key != s.secret {
			return clierr.New("INVALID_ARGUMENT", fmt.Sprintf("The request needs the field %q. Check schema --operation.", key), 2)
		}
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
		if items, err = list(p.flag, value, nil); err != nil {
			return err
		}
	}
	for _, item := range items {
		var err error
		switch {
		case len(p.enum) > 0:
			err = oneOf(p.flag, item, p.enum)
		case p.kind == "integer":
			if _, e := strconv.Atoi(item); e != nil {
				err = invalid(p.flag, "a whole number")
			}
		case p.kind == "number":
			if _, e := strconv.ParseFloat(item, 64); e != nil {
				err = invalid(p.flag, "a number")
			}
		case p.kind == "boolean":
			err = oneOf(p.flag, item, []string{"true", "false"})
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

func (r request) run(ctx context.Context, c client, decision app.Decision) (any, error) {
	s := r.spec
	if !s.write {
		result, err := r.send(ctx, c, "")
		return r.clean(result), err
	}
	preview := map[string]any{"action": r.group + " " + r.name, "submitted": false,
		"request": map[string]any{"method": s.method, "path": r.path, "query": r.query, "body": r.shownBody()}}
	if s.note != "" {
		preview["impact"] = s.note
	}
	if r.read != "" && !strings.Contains(r.read, "{") {
		current, err := c.send(ctx, api.Call{Method: http.MethodGet, Path: r.read, MissingRoute: notDeployed, Safety: api.ReadOnly})
		if err != nil {
			return nil, err
		}
		preview["current"] = r.clean(current)
	}
	return decision.Apply(preview, func() (any, error) {
		password := ""
		if s.secret != "" {
			var err error
			if password, err = readSecret(c.In); err != nil {
				return nil, err
			}
		}
		result, err := r.send(ctx, c, password)
		if err != nil {
			return nil, err
		}
		return map[string]any{"submitted": true, "result": r.clean(result)}, nil
	})
}

func (r request) shownBody() any {
	if r.body == nil {
		return nil
	}
	shown := make(map[string]any, len(r.body)+1)
	for k, v := range r.body {
		shown[k] = v
	}
	if r.spec.secret != "" {
		shown[r.spec.secret] = "[read from standard input when committing]"
	}
	return shown
}

func (r request) send(ctx context.Context, c client, password string) (any, error) {
	s := r.spec
	call := api.Call{Method: s.method, Path: r.path, Query: r.query, MissingRoute: notDeployed, Safety: api.ReadOnly}
	if s.write {
		call.Safety = api.UnsafeWrite
	}
	switch {
	case r.file != "":
		body, contentType, err := multipartFile(r.file)
		if err != nil {
			return nil, err
		}
		call.RawBody, call.Headers = body, map[string]string{"Content-Type": contentType}
	case r.body != nil:
		body := r.body
		if password != "" {
			body = make(map[string]any, len(r.body)+1)
			for k, v := range r.body {
				body[k] = v
			}
			body[s.secret] = password
		}
		call.Body = body
	}
	if s.download {
		return c.download(ctx, call, r.out)
	}
	return c.send(ctx, call)
}

// send accepts empty success bodies, which several write operations return.
func (c client) send(ctx context.Context, call api.Call) (any, error) {
	var result any
	err := c.API.Stream(ctx, c.Origin, c.Token, call, func(res *http.Response) error {
		raw, err := io.ReadAll(io.LimitReader(res.Body, maxPageBytes+1))
		if err != nil || len(raw) > maxPageBytes {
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

func (c client) download(ctx context.Context, call api.Call, out string) (any, error) {
	call.Headers = map[string]string{"Accept": "application/gzip, application/octet-stream"}
	var written int64
	err := c.API.Stream(ctx, c.Origin, c.Token, call, func(res *http.Response) error {
		file, err := os.OpenFile(out, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return clierr.New("INVALID_ARGUMENT", "Could not create the --out file. Use a new path.", 2)
		}
		written, err = io.Copy(file, io.LimitReader(res.Body, maxDownloadBytes+1))
		closeErr := file.Close()
		if err != nil || closeErr != nil || written > maxDownloadBytes {
			_ = os.Remove(out)
			return api.ErrInvalidResponse
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return map[string]any{"out": out, "bytes": written}, nil
}

func multipartFile(path string) (io.Reader, string, error) {
	content, err := os.ReadFile(path)
	if err != nil || len(content) > maxUploadBytes {
		return nil, "", invalid("file", "a readable file of at most 20 MiB")
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", filepath.Base(path))
	if err == nil {
		_, err = part.Write(content)
	}
	if err == nil {
		err = writer.Close()
	}
	if err != nil {
		return nil, "", err
	}
	return &body, writer.FormDataContentType(), nil
}

func readSecret(in *os.File) (string, error) {
	if in == nil {
		return "", invalid("password-stdin", "a password on standard input")
	}
	line, err := bufio.NewReader(io.LimitReader(in, 1024)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", invalid("password-stdin", "a password on standard input")
	}
	line = strings.TrimRight(line, "\r\n")
	if line == "" {
		return "", invalid("password-stdin", "a non-empty password on standard input")
	}
	return line, nil
}

// clean hides passwords in the output of operations that return them.
func (r request) clean(value any) any {
	if !r.spec.redact {
		return value
	}
	return redact(value)
}

func redact(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := make(map[string]any, len(v))
		for key, item := range v {
			if secretKey.MatchString(key) && item != nil && item != "" {
				out[key] = "[hidden]"
			} else {
				out[key] = redact(item)
			}
		}
		return out
	case []any:
		out := make([]any, len(v))
		for i, item := range v {
			out[i] = redact(item)
		}
		return out
	}
	return value
}
