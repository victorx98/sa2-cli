package mockinterviews

import (
	"archive/zip"
	"context"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	cliargs "github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"github.com/victorx98/sa2-cli/internal/platform/config"
)

const interviewsHelp = `sa2 interviews create --student-name NAME --start RFC3339 --timezone IANA --duration MINUTES --language en|zh (--resume FILE | --resume-text-file TEXT | --resume-text TEXT | --resume-id ID) [--title TITLE] [--confirm]
sa2 interviews resumes [--student-id ID]
sa2 interviews types
sa2 interviews ai-create --student-name NAME --type-id ID --title TITLE [--duration MINUTES] [--setup-json PATH] [--confirm]
sa2 interviews get --id ID
sa2 interviews questions --id ID
sa2 interviews wait --id ID [--until end|report] [--timeout SECONDS]
sa2 interviews regenerate-questions --id ID [--confirm]
sa2 interviews reevaluate --id ID [--confirm]
sa2 interviews op ACTION [--id ID] [--body-file JSON] [--query key=value] [--file PATH] [--confirm]
sa2 interviews op mock-cancel --id ID --reason TEXT [--confirm]
sa2 interviews recording-evaluate --student-id ID --file PATH --title TITLE [--confirm]
ACTION:
  mock-list mock-update mock-cancel mock-delete mock-reset mock-questions mock-retranscribe
  ai-links ai-interviews ai-link-update ai-invite ai-reset ai-revoke ai-attempts ai-material ai-student-bq
  types-admin-list types-generate types-update types-publish types-archive
  types-prompt-files types-prompt-upload types-prompt-replace types-preview-questions types-preview-evaluation types-preview-result
  admin-anomalies admin-exit-surveys admin-attempts
Preview by default. --confirm submits once. Duration is 5-30 minutes. One resume source is required; files can be PDF, DOC, DOCX or TXT, and the server extracts text before submission.
Student accounts create for themselves. Counselor accounts specify a student. If names collide, choose a listed email and use --student-email EMAIL.
`

const mockInterviewType = "tech_interview"

type interviewOptions struct {
	studentName, studentEmail, studentID, start, timezone, resume, title, language string
	resumeTextFile, resumeText, resumeID                                           string
	duration                                                                       int
	confirm                                                                        bool
	action                                                                         string
	ai                                                                             aiOptions
	id                                                                             string
	timeout                                                                        int
	waitUntil                                                                      string
	op                                                                             interviewOperationOptions
}

var errInterview = clierr.New("INVALID_INTERVIEW_INPUT", "invalid interview input", 2)
var errInterviewStudent = clierr.New("STUDENT_NOT_UNIQUE_OR_NOT_FOUND", "student not found or name is ambiguous", 1)

type studentListItem struct {
	ID     string  `json:"id"`
	NameZh *string `json:"nameZh"`
	NameEn *string `json:"nameEn"`
	Email  *string `json:"email,omitempty"`
}

type interviewStudentChoice struct {
	NameZh *string `json:"nameZh,omitempty"`
	NameEn *string `json:"nameEn,omitempty"`
	Email  *string `json:"email,omitempty"`
}
type ambiguousInterviewStudent struct{ Candidates []interviewStudentChoice }

func (e *ambiguousInterviewStudent) Error() string {
	return "Student identity needs confirmation. Choose a listed email and retry with --student-email."
}

func (e *ambiguousInterviewStudent) Unwrap() error {
	return &clierr.Error{Code: "STUDENT_NAME_AMBIGUOUS", Message: e.Error(), Exit: 1, Details: map[string]any{"candidates": e.Candidates}}
}

var errInterviewUnknown = clierr.New("INTERVIEW_CREATE_OUTCOME_UNKNOWN", "interview creation outcome unknown; check the student's interview list before retrying", 1)
var errInterviewRole = clierr.New("INTERVIEW_ROLE_FORBIDDEN", "This interview operation is not available to the signed-in role.", 1)

func parseInterviews(args []string) (interviewOptions, error) {
	var o interviewOptions
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		return o, flag.ErrHelp
	}
	if args[0] != "create" {
		if args[0] == "types" && len(args) == 1 {
			o.action = "types"
			return o, nil
		}
		if args[0] == "ai-create" {
			return parseAICreate(args)
		}
		if args[0] == "resumes" {
			o.action = "resumes"
			f := flag.NewFlagSet("interviews resumes", flag.ContinueOnError)
			f.SetOutput(io.Discard)
			f.StringVar(&o.studentID, "student-id", "", "")
			if err := f.Parse(args[1:]); err != nil {
				return o, err
			}
			if f.NArg() != 0 {
				return o, errInterview
			}
			return o, nil
		}
		if args[0] == "get" || args[0] == "questions" || args[0] == "wait" || args[0] == "regenerate-questions" || args[0] == "reevaluate" {
			return parseInterviewFollowup(args)
		}
		if args[0] == "op" || args[0] == "recording-evaluate" {
			return parseInterviewOperation(args)
		}
		return o, clierr.Argument
	}
	o.action = "create"
	f := flag.NewFlagSet("interviews create", flag.ContinueOnError)
	f.SetOutput(io.Discard)
	f.StringVar(&o.studentName, "student-name", "", "")
	f.StringVar(&o.studentEmail, "student-email", "", "")
	f.StringVar(&o.studentID, "student-id", "", "")
	f.StringVar(&o.start, "start", "", "")
	f.StringVar(&o.timezone, "timezone", "", "")
	f.IntVar(&o.duration, "duration", 0, "")
	f.StringVar(&o.language, "language", "", "")
	f.StringVar(&o.resume, "resume", "", "")
	f.StringVar(&o.resumeTextFile, "resume-text-file", "", "")
	f.StringVar(&o.resumeText, "resume-text", "", "")
	f.StringVar(&o.resumeID, "resume-id", "", "")
	f.StringVar(&o.title, "title", "模拟面试", "")
	f.BoolVar(&o.confirm, "confirm", false, "")
	if err := f.Parse(args[1:]); err != nil {
		return o, err
	}
	if f.NArg() != 0 {
		return o, errInterview
	}
	var missing []string
	if o.start == "" {
		missing = append(missing, "--start")
	}
	if o.timezone == "" {
		missing = append(missing, "--timezone")
	}
	if o.duration == 0 {
		missing = append(missing, "--duration")
	}
	if o.language == "" {
		missing = append(missing, "--language (en or zh)")
	}
	if len(missing) > 0 {
		return o, fmt.Errorf("%w: missing %s", errInterview, strings.Join(missing, ", "))
	}
	if countStudentSelectors(o) > 1 || o.duration < 5 || o.duration > 30 || (o.language != "en" && o.language != "zh") || strings.TrimSpace(o.title) == "" || !cliargs.Timezone(o.timezone) {
		return o, errInterview
	}
	resumeSources := 0
	for _, source := range []string{o.resume, o.resumeTextFile, o.resumeText, o.resumeID} {
		if source != "" {
			resumeSources++
		}
	}
	if resumeSources > 1 {
		return o, fmt.Errorf("%w: choose only one resume source", errInterview)
	}
	if resumeSources == 0 {
		return o, fmt.Errorf("%w: missing --resume, --resume-text-file, --resume-text or --resume-id", errInterview)
	}
	if o.resumeID != "" && !cliargs.UUID(o.resumeID) {
		return o, errInterview
	}
	if o.studentID != "" && !cliargs.UUID(o.studentID) {
		return o, errInterview
	}
	start, err := time.Parse(time.RFC3339, o.start)
	if err != nil {
		return o, errInterview
	}
	loc, err := time.LoadLocation(o.timezone)
	if err != nil || start.Format("-07:00") != start.In(loc).Format("-07:00") || !start.After(time.Now()) {
		return o, errInterview
	}
	return o, nil
}

func normalizeName(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(s), unicode.IsSpace), " ")
}

func countStudentSelectors(o interviewOptions) int {
	n := 0
	if o.studentName != "" {
		n++
	}
	if o.studentEmail != "" {
		n++
	}
	if o.studentID != "" {
		n++
	}
	return n
}

func (a client) findInterviewStudent(ctx context.Context, origin string, token []byte, name, email string) (string, error) {
	var exact, near []studentListItem
	query := normalizeName(name)
	for page := 1; page <= 1000; page++ {
		students, totalPages, err := a.interviewStudentPage(ctx, origin, token, page)
		if err != nil {
			return "", err
		}
		for _, s := range students {
			if email != "" {
				if s.Email != nil && strings.EqualFold(strings.TrimSpace(*s.Email), strings.TrimSpace(email)) {
					exact = append(exact, s)
				}
				continue
			}
			en := s.NameEn != nil && normalizeName(*s.NameEn) == query
			zh := s.NameZh != nil && normalizeName(*s.NameZh) == query
			if en || zh {
				exact = append(exact, s)
				continue
			}
			if query != "" && ((s.NameEn != nil && nearInterviewName(normalizeName(*s.NameEn), query)) || (s.NameZh != nil && nearInterviewName(normalizeName(*s.NameZh), query))) {
				near = append(near, s)
			}
		}
		if page >= totalPages {
			if len(exact) > 0 {
				return selectInterviewStudent(exact, false)
			}
			return selectInterviewStudent(near, true)
		}
	}
	return "", api.ErrInvalidResponse
}

func nearInterviewName(candidate, query string) bool {
	if strings.Contains(candidate, query) {
		return true
	}
	parts := strings.Fields(query)
	if len(parts) < 2 {
		return false
	}
	words := strings.Fields(candidate)
	for _, part := range parts {
		found := false
		for _, word := range words {
			if word == part {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func (a client) interviewStudentPage(ctx context.Context, origin string, token []byte, page int) ([]studentListItem, int, error) {
	query := url.Values{"scope": {"mine"}, "page": {strconv.Itoa(page)}, "pageSize": {"100"}}
	var result struct {
		Data       []studentListItem `json:"data"`
		Page       int               `json:"page"`
		PageSize   int               `json:"pageSize"`
		TotalPages int               `json:"totalPages"`
	}
	if err := a.API.Call(ctx, origin, token, api.Call{Method: http.MethodGet, Path: "/api/students/listOfCounselorView", Query: query}, &result); err != nil {
		return nil, 0, err
	}
	if result.Data == nil || result.Page != page || result.PageSize != 100 || result.TotalPages < 0 || len(result.Data) > 100 {
		return nil, 0, api.ErrInvalidResponse
	}
	return result.Data, result.TotalPages, nil
}

func selectInterviewStudent(matches []studentListItem, uncertain bool) (string, error) {
	unique := make([]studentListItem, 0, len(matches))
	seen := map[string]bool{}
	for _, s := range matches {
		if !seen[s.ID] {
			unique = append(unique, s)
			seen[s.ID] = true
		}
	}
	if len(unique) == 0 {
		return "", errInterviewStudent
	}
	if uncertain || len(unique) > 1 {
		choices := make([]interviewStudentChoice, 0, len(unique))
		for _, s := range unique {
			choices = append(choices, interviewStudentChoice{NameZh: s.NameZh, NameEn: s.NameEn, Email: s.Email})
		}
		return "", &ambiguousInterviewStudent{Candidates: choices}
	}
	return unique[0].ID, nil
}

func docxText(path string) (string, error) {
	f, err := zip.OpenReader(path)
	if err != nil {
		return "", errInterview
	}
	defer f.Close()
	var document *zip.File
	for _, part := range f.File {
		if part.Name == "word/document.xml" {
			document = part
			break
		}
	}
	if document == nil || document.UncompressedSize64 > 8<<20 {
		return "", errInterview
	}
	r, err := document.Open()
	if err != nil {
		return "", errInterview
	}
	defer r.Close()
	d := xml.NewDecoder(io.LimitReader(r, 8<<20))
	var b strings.Builder
	inText := false
	for {
		tok, err := d.Token()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return "", errInterview
		}
		switch x := tok.(type) {
		case xml.StartElement:
			if x.Name.Local == "t" {
				inText = true
			}
		case xml.EndElement:
			if x.Name.Local == "t" {
				inText = false
			}
			if x.Name.Local == "p" {
				b.WriteByte('\n')
			}
		case xml.CharData:
			if inText {
				b.Write(x)
			}
		}
	}
	text := strings.TrimSpace(b.String())
	if text == "" || len(text) > 200000 {
		return "", errInterview
	}
	return text, nil
}

func (a client) createInterview(ctx context.Context, origin string, token []byte, actor string, roles []string, o interviewOptions, decision app.Decision) (any, error) {
	if !hasRole(roles, "student") && !hasCounselorRole(roles) {
		return nil, errInterviewRole
	}
	var err error
	id := o.studentID
	if hasRole(roles, "student") && !hasCounselorRole(roles) {
		if countStudentSelectors(o) > 0 {
			return nil, fmt.Errorf("%w: student accounts can create only for themselves; omit student selector", errInterview)
		}
		id = actor
	} else if countStudentSelectors(o) == 0 {
		return nil, fmt.Errorf("%w: missing --student-name, --student-email or --student-id", errInterview)
	} else if id == "" {
		id, err = a.findInterviewStudent(ctx, origin, token, o.studentName, o.studentEmail)
		if err != nil {
			return nil, err
		}
	}
	resume, err := a.resolveInterviewResume(ctx, origin, token, roles, o)
	if err != nil {
		return nil, err
	}
	start, _ := time.Parse(time.RFC3339, o.start)
	body := struct {
		StudentID       string `json:"studentId"`
		Title           string `json:"title"`
		ScheduledAt     string `json:"scheduledAt"`
		BookingTimeZone string `json:"bookingTimeZone"`
		DurationMins    int    `json:"durationMins"`
		InterviewType   string `json:"interviewType"`
		Language        string `json:"language"`
		QuestionSource  string `json:"questionSourceMode"`
		ResumeText      string `json:"resumeText"`
	}{id, o.title, start.Format(time.RFC3339), o.timezone, o.duration, mockInterviewType, o.language, "jd_resume", resume}
	preview := map[string]any{"studentName": o.studentName, "studentEmail": o.studentEmail, "title": o.title, "scheduledAt": body.ScheduledAt, "bookingTimeZone": o.timezone, "durationMins": o.duration, "interviewType": body.InterviewType, "language": body.Language, "questionSourceMode": body.QuestionSource, "resumePath": o.resume, "resumeCharacters": len([]rune(resume)), "submitted": false}
	return decision.Apply(preview, func() (any, error) {
		var created struct {
			SessionID string `json:"sessionId"`
			Status    string `json:"status"`
		}
		err = a.API.Call(ctx, origin, token, api.Call{Method: http.MethodPost, Path: "/api/services/mock-interviews", Body: body}, &created)
		if errors.Is(err, api.ErrOutcomeUnknown) {
			return nil, errInterviewUnknown
		}
		if err != nil {
			return nil, err
		}
		if !cliargs.UUID(created.SessionID) {
			return nil, errInterviewUnknown
		}
		var detail struct {
			ID            string `json:"id"`
			StudentUserID string `json:"studentUserId"`
			Title         string `json:"title"`
			Status        string `json:"status"`
		}
		if err = a.API.Call(ctx, origin, token, api.Call{Method: http.MethodGet, Path: "/api/services/mock-interviews/" + created.SessionID}, &detail); err != nil || detail.ID != created.SessionID || detail.StudentUserID != id {
			return nil, errInterviewUnknown
		}
		preview["submitted"] = true
		preview["sessionId"] = created.SessionID
		preview["status"] = detail.Status
		if hasRole(roles, "student") && !hasCounselorRole(roles) {
			path := "/interviewSession/entry/" + created.SessionID
			preview["interviewPath"] = path
			if origin == config.DefaultOrigin {
				preview["interviewUrl"] = origin + path
			}
		}
		return preview, nil
	})
}
