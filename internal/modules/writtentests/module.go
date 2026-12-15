// Package writtentests exposes the written test library (笔试题库): a shared
// folder tree of PDF files that counselors, placement counselors and
// administrators maintain.
package writtentests

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const (
	base = "/api/written-test-library"
	// The library page and the API both accept PDF files of at most 50 MB.
	maxPDFBytes      = 50 << 20
	maxResultBytes   = 16 << 20
	uploadTimeout    = 5 * time.Minute
	maxFolderNameLen = 255
	maxFileNameLen   = 500
	maxKeywordLen    = 200
)

var (
	uuid = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

	outcomeUnknown = clierr.New("WRITTEN_TEST_OUTCOME_UNKNOWN",
		"The change may have been saved. List the folder before retrying.", 1)
	notDeployed = &api.BusinessError{Status: http.StatusNotFound, Code: "WRITTEN_TESTS_API_NOT_DEPLOYED",
		Message: "The selected SA2 environment does not provide the written test library API."}
)

// An option sends its value as a path ID, a query parameter or a body field.
type option struct {
	flag, field string
	in          string // "path", "query" or "body"
	required    bool
	kind        string // "id", "folder name", "file name" or "keyword"
}

// A target is a body field naming a parent folder; --to-root sends null instead.
type target struct{ flag, field string }

type spec struct {
	method, path string
	write        bool
	options      []option
	target       *target
	upload       bool
	// current names the option whose folder the preview lists; "" lists the
	// root, and "-" shows no current state.
	current string
	note    string
}

type group struct {
	name, overview string
	specs          map[string]*spec
}

var (
	folderID = option{flag: "folder-id", in: "path", required: true, kind: "id"}
	fileID   = option{flag: "file-id", in: "path", required: true, kind: "id"}
)

var libraryGroup = &group{
	name:     "written-tests",
	overview: "  written-tests                         Written test library: folders and PDF files",
	specs: map[string]*spec{
		"contents": {method: http.MethodGet, path: base + "/contents",
			options: []option{{flag: "folder-id", field: "folderId", in: "query", kind: "id"}}},
		"tree": {method: http.MethodGet, path: base + "/folders/tree"},
		"search": {method: http.MethodGet, path: base + "/search",
			options: []option{{flag: "keyword", field: "q", in: "query", required: true, kind: "keyword"}}},
	},
}

var foldersGroup = &group{
	name: "written-tests folders",
	specs: map[string]*spec{
		"create": {method: http.MethodPost, path: base + "/folders", write: true,
			options: []option{{flag: "name", field: "name", in: "body", required: true, kind: "folder name"},
				{flag: "parent-id", field: "parentId", in: "body", kind: "id"}},
			current: "parent-id"},
		"rename": {method: http.MethodPatch, path: base + "/folders/{id}", write: true,
			options: []option{folderID, {flag: "name", field: "name", in: "body", required: true, kind: "folder name"}},
			current: "folder-id"},
		"move": {method: http.MethodPatch, path: base + "/folders/{id}/move", write: true,
			options: []option{folderID}, target: &target{flag: "parent-id", field: "parentId"},
			current: "folder-id", note: "Moves the folder with everything in it."},
		"delete": {method: http.MethodDelete, path: base + "/folders/{id}", write: true,
			options: []option{folderID}, current: "folder-id",
			note: "Deletes the folder. Only an empty folder can be deleted."},
	},
}

var filesGroup = &group{
	name: "written-tests files",
	specs: map[string]*spec{
		"upload": {method: http.MethodPost, path: base + "/files", write: true, upload: true,
			options: []option{{flag: "folder-id", field: "folderId", in: "body", kind: "id"}},
			current: "folder-id", note: "Adds the PDF to the library, where every counselor can open it."},
		"rename": {method: http.MethodPatch, path: base + "/files/{id}", write: true,
			options: []option{fileID, {flag: "name", field: "fileName", in: "body", required: true, kind: "file name"}},
			current: "-"},
		"move": {method: http.MethodPatch, path: base + "/files/{id}/move", write: true,
			options: []option{fileID}, target: &target{flag: "folder-id", field: "folderId"}, current: "-"},
		"delete": {method: http.MethodDelete, path: base + "/files/{id}", write: true,
			options: []option{fileID}, current: "-",
			note: "Deletes the file and its stored PDF. It cannot be restored."},
		"download-url": {method: http.MethodGet, path: base + "/files/{id}/download-url",
			options: []option{fileID}},
	},
}

var Module = app.Module{Commands: []app.Command{libraryGroup.command(), foldersGroup.command(), filesGroup.command()}}

func (g *group) command() app.Command {
	operations := map[string]app.Confirmation{}
	names := make([]string, 0, len(g.specs))
	for name, s := range g.specs {
		names = append(names, name)
		operations[name] = app.Direct
		if s.write {
			operations[name] = app.FlagConfirmation
		}
	}
	slices.Sort(names)
	var help strings.Builder
	for _, name := range names {
		help.WriteString(g.usage(name) + "\n")
	}
	help.WriteString("\nIDs are folder and file IDs from contents, tree or search. Without a folder ID, contents\n" +
		"lists the top level. Uploads take one PDF file of at most 50 MB. Writes preview by default;\n" +
		"repeat the command with --confirm to commit.\n")
	return app.Command{Path: g.name, Overview: g.overview, Help: help.String(), Operations: operations,
		Parser: app.ConfirmationParser(g.parse)}
}

func (g *group) usage(name string) string {
	s := g.specs[name]
	parts := []string{"sa2", g.name, name}
	if s.upload {
		parts = append(parts, "--file FILE")
	}
	for _, o := range s.options {
		value := "TEXT"
		if o.kind == "id" {
			value = "ID"
		}
		part := "--" + o.flag + " " + value
		if !o.required {
			part = "[" + part + "]"
		}
		parts = append(parts, part)
	}
	if s.target != nil {
		parts = append(parts, "(--"+s.target.flag+" ID | --to-root)")
	}
	if s.write {
		parts = append(parts, "[--confirm]")
	}
	return strings.Join(parts, " ")
}

type request struct {
	action  string
	spec    *spec
	path    string
	query   url.Values
	body    map[string]any
	values  map[string]string
	file    string
	size    int64
	confirm bool
}

func (g *group) parse(argv []string) (app.Invocation, error) {
	if len(argv) == 0 || argv[0] == "--help" || argv[0] == "-h" {
		return app.Invocation{}, flag.ErrHelp
	}
	s, ok := g.specs[argv[0]]
	if !ok {
		return app.Invocation{}, clierr.Argument
	}
	r, err := s.parse(argv[1:])
	if err != nil {
		return app.Invocation{}, err
	}
	r.action = g.name + " " + argv[0]
	return app.BindWrite(r.confirm, "", func(ctx context.Context, env app.Env, decision app.Decision) (any, error) {
		return r.run(ctx, client{env}, decision)
	}), nil
}

func (s *spec) parse(argv []string) (request, error) {
	r := request{spec: s, path: s.path, query: url.Values{}, values: map[string]string{}}
	flags := flag.NewFlagSet("written-tests", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	values := make([]*string, len(s.options))
	for i, o := range s.options {
		values[i] = flags.String(o.flag, "", "")
	}
	var parent string
	var toRoot bool
	if s.target != nil {
		flags.StringVar(&parent, s.target.flag, "", "")
		flags.BoolVar(&toRoot, "to-root", false, "")
	}
	if s.upload {
		flags.StringVar(&r.file, "file", "", "")
	}
	if s.write {
		flags.BoolVar(&r.confirm, "confirm", false, "")
	}
	if err := flags.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return r, flag.ErrHelp
		}
		return r, clierr.Argument
	}
	if flags.NArg() != 0 {
		return r, clierr.Argument
	}
	for i, o := range s.options {
		if err := r.set(o, strings.TrimSpace(*values[i])); err != nil {
			return r, err
		}
	}
	if s.target != nil {
		switch {
		case toRoot == (parent != ""):
			return r, invalid(s.target.flag, "a folder ID, or use --to-root to move to the top level")
		case toRoot:
			r.body = map[string]any{s.target.field: nil}
		default:
			if err := r.set(option{flag: s.target.flag, field: s.target.field, in: "body", kind: "id"}, parent); err != nil {
				return r, err
			}
		}
	}
	if s.upload {
		size, err := checkPDF(r.file)
		if err != nil {
			return r, err
		}
		r.size = size
	}
	return r, nil
}

func (r *request) set(o option, value string) error {
	if value == "" {
		if o.required {
			return invalid(o.flag, "a value")
		}
		return nil
	}
	var err error
	switch o.kind {
	case "id":
		if !uuid.MatchString(value) {
			err = invalid(o.flag, "a folder or file ID from contents, tree or search")
		}
	case "folder name":
		err = name(o.flag, value, maxFolderNameLen)
	case "file name":
		err = name(o.flag, value, maxFileNameLen)
	default:
		if len([]rune(value)) > maxKeywordLen || strings.ContainsAny(value, "\x00\r\n") {
			err = invalid(o.flag, fmt.Sprintf("a single line of at most %d characters", maxKeywordLen))
		}
	}
	if err != nil {
		return err
	}
	r.values[o.flag] = value
	switch o.in {
	case "path":
		r.path = strings.ReplaceAll(r.path, "{id}", url.PathEscape(value))
	case "query":
		r.query.Set(o.field, value)
	default:
		if r.body == nil {
			r.body = map[string]any{}
		}
		r.body[o.field] = value
	}
	return nil
}

func name(option, value string, max int) error {
	if len([]rune(value)) > max || strings.ContainsAny(value, "/\\\x00\r\n") {
		return invalid(option, fmt.Sprintf("a single-line name of at most %d characters without slashes", max))
	}
	return nil
}

// checkPDF applies the library page's rules: one .pdf file of at most 50 MB.
func checkPDF(path string) (int64, error) {
	if path == "" {
		return 0, invalid("file", "the path of a PDF file")
	}
	base := filepath.Base(path)
	if !strings.EqualFold(filepath.Ext(base), ".pdf") {
		return 0, clierr.New("INVALID_ARGUMENT", "Only PDF files can be uploaded to the written test library.", 2)
	}
	if err := name("file", base, maxFileNameLen); err != nil {
		return 0, err
	}
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() || info.Size() == 0 {
		return 0, invalid("file", "a readable, non-empty PDF file")
	}
	if info.Size() > maxPDFBytes {
		return 0, clierr.New("INVALID_ARGUMENT", "The PDF is larger than 50 MB, the library's limit.", 2)
	}
	return info.Size(), nil
}

type client struct{ app.Env }

func (r request) run(ctx context.Context, c client, decision app.Decision) (any, error) {
	s := r.spec
	if !s.write {
		return c.send(ctx, api.Call{Method: s.method, Path: r.path, Query: r.query, MissingRoute: notDeployed, Safety: api.ReadOnly})
	}
	shown := map[string]any{"method": s.method, "path": r.path}
	if r.body != nil {
		shown["body"] = r.body
	}
	if s.upload {
		shown["file"] = map[string]any{"name": filepath.Base(r.file), "bytes": r.size}
		if folder := r.values["folder-id"]; folder != "" {
			shown["folderId"] = folder
		}
	}
	preview := map[string]any{"action": r.action, "submitted": false, "request": shown}
	if s.note != "" {
		preview["impact"] = s.note
	}
	if s.current != "-" {
		query := url.Values{}
		if folder := r.values[s.current]; folder != "" {
			query.Set("folderId", folder)
		}
		current, err := c.send(ctx, api.Call{Method: http.MethodGet, Path: base + "/contents", Query: query,
			MissingRoute: notDeployed, Safety: api.ReadOnly})
		if err != nil {
			return nil, err
		}
		preview["current"] = current
	}
	return decision.Apply(preview, func() (any, error) {
		var result any
		var err error
		if s.upload {
			result, err = r.upload(ctx, c)
		} else {
			call := api.Call{Method: s.method, Path: r.path, MissingRoute: notDeployed, Safety: api.UnsafeWrite}
			if r.body != nil {
				call.Body = r.body
			}
			result, err = c.send(ctx, call)
		}
		if err != nil {
			return nil, err
		}
		return map[string]any{"submitted": true, "result": result}, nil
	})
}

// upload sends the PDF as the page does: a "file" part typed application/pdf
// and an optional "folderId" field.
func (r request) upload(ctx context.Context, c client) (any, error) {
	content, err := os.ReadFile(r.file)
	if err != nil || len(content) == 0 || len(content) > maxPDFBytes {
		return nil, invalid("file", "a readable, non-empty PDF file of at most 50 MB")
	}
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	if folder := r.values["folder-id"]; folder != "" {
		err = writer.WriteField("folderId", folder)
	}
	if err == nil {
		escape := strings.NewReplacer("\\", "\\\\", `"`, "\\\"")
		header := textproto.MIMEHeader{}
		header.Set("Content-Disposition", `form-data; name="file"; filename="`+escape.Replace(filepath.Base(r.file))+`"`)
		header.Set("Content-Type", "application/pdf")
		var part io.Writer
		if part, err = writer.CreatePart(header); err == nil {
			_, err = part.Write(content)
		}
	}
	if err == nil {
		err = writer.Close()
	}
	if err != nil {
		return nil, clierr.New("INTERNAL_ERROR", "The upload could not be prepared.", 1)
	}
	ctx, cancel := context.WithTimeout(ctx, uploadTimeout)
	defer cancel()
	transfer := c
	transfer.API = api.Client{HTTP: c.API.TransferHTTP()}
	return transfer.send(ctx, api.Call{Method: http.MethodPost, Path: r.path, RawBody: &form,
		Headers:      map[string]string{"Content-Type": writer.FormDataContentType()},
		MissingRoute: notDeployed, Safety: api.UnsafeWrite})
}

// send accepts empty success bodies, which the delete operations return.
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
	if call.Safety == api.UnsafeWrite && (errors.Is(err, api.ErrOutcomeUnknown) || errors.Is(err, api.ErrInvalidResponse)) {
		return nil, outcomeUnknown
	}
	return result, err
}

func invalid(option, expected string) error {
	return clierr.New("INVALID_ARGUMENT", fmt.Sprintf("Use %s for --%s.", expected, option), 2)
}
