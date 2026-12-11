package gap

import (
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/catalog"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const maxInputSize = 10 << 20

var recordStatuses = []string{"pending", "in_progress", "done", "deleted"}
var templateTypes = []string{"technical_skills", "behavioral_skills", "job_hunting", "resume"}

type options struct {
	operation
	name, recordID, templateID, batchID string
	input, file, out                    string
	s3Key, fileName, resumeID           string
	locale, idempotencyKey              string
	categoryIDs                         []string
	step                                int
	draftVersion                        int64
	confirm                             bool
	query                               url.Values
}

func newFlags(name string) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	return flags
}

func parseOptions(name string, op operation, argv []string) (options, error) {
	o := options{operation: op, name: name}
	flags := newFlags(name)
	id := ""
	if strings.Contains(op.path, "{id}") {
		id = "record-id"
		if strings.HasPrefix(name, "templates ") {
			id = "template-id"
			flags.StringVar(&o.templateID, id, "", "")
		} else {
			flags.StringVar(&o.recordID, id, "", "")
		}
	}
	if op.draft {
		flags.Int64Var(&o.draftVersion, "draft-version", -1, "")
	}
	if op.input {
		flags.StringVar(&o.input, "input", "", "")
	}
	if op.write {
		flags.BoolVar(&o.confirm, "confirm", false, "")
	}

	var status, studentID, mentorID, keyword, types, sortBy, sortOrder, categoryIDs string
	var all bool
	var page, pageSize int
	switch name {
	case "records list":
		flags.StringVar(&studentID, "student-id", "", "")
		flags.StringVar(&mentorID, "mentor-id", "", "")
		flags.StringVar(&status, "status", "", "")
	case "templates list":
		flags.StringVar(&types, "types", "", "")
		flags.StringVar(&keyword, "keyword", "", "")
		flags.StringVar(&status, "status", "", "")
		flags.StringVar(&sortBy, "sort-by", "", "")
		flags.StringVar(&sortOrder, "sort-order", "", "")
	case "eval set-step":
		flags.IntVar(&o.step, "step", 0, "")
	case "source-report download", "reports download":
		flags.StringVar(&o.out, "out", "", "")
	case "source-report upload":
		flags.StringVar(&o.file, "file", "", "")
	case "source-report prefill-preview":
		flags.StringVar(&o.locale, "locale", "zh", "")
	case "reports resume-ai-upload":
		flags.StringVar(&o.s3Key, "s3-key", "", "")
		flags.StringVar(&o.fileName, "file-name", "", "")
	case "reports resume-ai-regenerate":
		flags.StringVar(&o.resumeID, "resume-id", "", "")
	case "templates generate start":
		flags.StringVar(&categoryIDs, "job-category-ids", "", "")
		flags.StringVar(&o.idempotencyKey, "idempotency-key", "", "")
		flags.BoolVar(&all, "all", false, "")
	case "templates generate status":
		flags.StringVar(&o.batchID, "batch-id", "", "")
	}
	list := name == "records list" || name == "templates list"
	if list {
		flags.IntVar(&page, "page", 1, "")
		flags.IntVar(&pageSize, "page-size", 20, "")
	}
	if err := flags.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return o, flag.ErrHelp
		}
		return o, clierr.Argument
	}
	if flags.NArg() != 0 || id == "record-id" && !args.UUID(o.recordID) || id == "template-id" && !args.UUID(o.templateID) ||
		op.draft && (o.draftVersion < 0 || o.draftVersion > 9007199254740991) || op.input && strings.TrimSpace(o.input) == "" {
		return o, clierr.Argument
	}

	switch name {
	case "records list":
		if studentID != "" && !args.UUID(studentID) || mentorID != "" && !args.UUID(mentorID) || !optionalChoice(status, recordStatuses...) {
			return o, clierr.Argument
		}
	case "templates list":
		if !optionalChoice(status, "active", "inactive", "all") ||
			!optionalChoice(sortBy, "jobTitle", "type", "modifiedAt") || !optionalChoice(sortOrder, "asc", "desc") {
			return o, clierr.Argument
		}
		if types != "" {
			for _, value := range strings.Split(types, ",") {
				if !slices.Contains(templateTypes, value) {
					return o, clierr.Argument
				}
			}
		}
	case "eval set-step":
		if o.step < 1 || o.step > 3 {
			return o, clierr.Argument
		}
	case "source-report download", "reports download":
		if strings.TrimSpace(o.out) == "" {
			return o, clierr.Argument
		}
	case "source-report upload":
		if strings.TrimSpace(o.file) == "" {
			return o, clierr.Argument
		}
	case "source-report prefill-preview":
		if o.locale != "zh" && o.locale != "en" {
			return o, clierr.Argument
		}
	case "reports resume-ai-upload":
		if !strings.HasPrefix(o.s3Key, "resumes/gap-analysis/") || o.s3Key == "resumes/gap-analysis/" ||
			strings.TrimSpace(o.fileName) == "" || strings.ContainsAny(o.fileName, "/\\") {
			return o, clierr.Argument
		}
	case "reports resume-ai-regenerate":
		if !args.UUID(o.resumeID) {
			return o, clierr.Argument
		}
	case "templates generate start":
		o.idempotencyKey = strings.TrimSpace(o.idempotencyKey)
		if all == (categoryIDs != "") || o.idempotencyKey == "" || utf8.RuneCountInString(o.idempotencyKey) > 255 ||
			strings.ContainsFunc(o.idempotencyKey, unicode.IsControl) {
			return o, clierr.Argument
		}
		if !all {
			seen := make(map[string]bool)
			for _, value := range strings.Split(categoryIDs, ",") {
				key := strings.ToLower(strings.TrimSpace(value))
				if !args.UUID(key) {
					return o, clierr.Argument
				}
				if !seen[key] {
					seen[key] = true
					o.categoryIDs = append(o.categoryIDs, key)
				}
			}
		}
	case "templates generate status":
		if !args.UUID(o.batchID) {
			return o, clierr.Argument
		}
	}
	if list {
		if page < 1 || pageSize < 1 || pageSize > 100 {
			return o, clierr.Argument
		}
		o.query = url.Values{"page": {strconv.Itoa(page)}, "pageSize": {strconv.Itoa(pageSize)}}
		for key, value := range map[string]string{
			"studentId": studentID, "mentorId": mentorID, "status": status,
			"keyword": keyword, "types": types, "sortBy": sortBy, "sortOrder": sortOrder,
		} {
			if value != "" {
				o.query.Set(key, value)
			}
		}
	}
	return o, nil
}

func optionalChoice(value string, choices ...string) bool {
	return value == "" || slices.Contains(choices, value)
}

type object map[string]json.RawMessage

func (o object) text(key string) string {
	var value string
	_ = json.Unmarshal(o[key], &value)
	return value
}

func (o object) child(key string) object {
	var value object
	_ = json.Unmarshal(o[key], &value)
	return value
}

func (o options) body() (any, error) {
	if o.input != "" {
		return o.readInput()
	}
	switch o.name {
	case "eval set-step":
		return map[string]int{"step": o.step - 1}, nil
	case "source-report prefill-preview":
		return map[string]string{"locale": o.locale}, nil
	case "reports resume-ai-upload":
		return map[string]string{"s3Key": o.s3Key, "fileName": o.fileName}, nil
	case "reports resume-ai-regenerate":
		return map[string]string{"resumeId": o.resumeID}, nil
	case "templates generate start":
		return struct {
			IDs []string `json:"jobCategoryIds,omitempty"`
		}{o.categoryIDs}, nil
	default:
		return nil, nil
	}
}

func (o options) readInput() (object, error) {
	const invalid = "Supply a nonempty JSON object matching the command schema."
	info, err := os.Stat(o.input)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxInputSize {
		return nil, clierr.New("INVALID_ARGUMENT", "Use a readable JSON input file up to 10 MiB.", 2)
	}
	file, err := os.Open(o.input)
	if err != nil {
		return nil, clierr.New("INVALID_ARGUMENT", "Could not open the JSON input file.", 2)
	}
	defer file.Close()
	raw, err := io.ReadAll(io.LimitReader(file, maxInputSize+1))
	var body object
	if err != nil || len(raw) > maxInputSize || json.Unmarshal(raw, &body) != nil || len(body) == 0 {
		return nil, clierr.New("INVALID_ARGUMENT", invalid, 2)
	}
	schema, err := requestSchema(o.name, o.operation)
	if err != nil {
		return nil, err
	}
	fields := object(schema).child("properties")
	for key := range body {
		if _, exists := fields[key]; !exists {
			return nil, clierr.New("INVALID_ARGUMENT", invalid, 2)
		}
	}
	var required []string
	_ = json.Unmarshal(schema["required"], &required)
	for _, key := range required {
		if len(body[key]) == 0 || string(body[key]) == "null" {
			return nil, clierr.New("INVALID_ARGUMENT", invalid, 2)
		}
	}
	switch o.name {
	case "eval patch-section":
		if !slices.Contains([]string{"technical", "job_hunting", "behavioral"}, body.text("section")) ||
			len(body["patch"]) == 0 && len(body["comprehensiveEval"]) == 0 {
			return nil, clierr.New("INVALID_ARGUMENT", "Specify a valid section and a patch or comprehensiveEval.", 2)
		}
	case "source-report prefill-apply":
		if !args.UUID(body.text("sourceReportId")) || body.text("baseRevision") == "" ||
			body.text("contextRevision") == "" || body.child("draft") == nil {
			return nil, clierr.New("INVALID_ARGUMENT", "Use the source report ID, both revisions and the reviewed draft from prefill preview.", 2)
		}
	}
	return body, nil
}

func requestSchema(name string, op operation) (map[string]json.RawMessage, error) {
	schema, err := catalog.GapRequestBody(op.method, op.path)
	if err != nil || name != "eval translate" || len(object(schema).child("properties")) > 0 {
		return schema, err
	}
	// The pinned OpenAPI omits the validator-decorated translation DTO fields.
	schema = nil
	err = json.Unmarshal([]byte(`{
  "type":"object",
  "required":["items","sourceLang","targetLang"],
  "properties":{
    "sourceLang":{"enum":["zh","en"]},
    "targetLang":{"enum":["zh","en"]},
    "items":{"type":"array","maxItems":100,"items":{
      "type":"object","required":["templateKey","title"],"properties":{
        "templateKey":{"type":"string","format":"uuid"},
        "title":{"type":"string"},"cnTitle":{"type":"string"},
        "description":{"type":"string"},"cnDescription":{"type":"string"}
      }
    }}
  }
}`), &schema)
	return schema, err
}
