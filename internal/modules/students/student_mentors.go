package students

import (
	"context"
	"errors"
	"flag"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	cliargs "github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
	"github.com/victorx98/sa2-cli/internal/platform/session"
)

const studentMentorsHelp = `sa2 students mentors list --student-id ID
sa2 students mentors recommend --student-id ID [--page N] [--page-size 1-100]
sa2 students mentors assign --student-id ID --mentor-id ID [--confirm]

Recommendations match the student's saved target job titles. Defaults to page 1, with 20 mentors per page.
Assign previews a long-term mentor relationship unless --confirm is provided.
`

func classifyAssignment(status int, message string) error {
	if status == http.StatusNotFound && message == "Student mentor relation created but not found" {
		return api.ErrOutcomeUnknown
	}
	return nil
}

var errMentorAssignmentUnknown = clierr.New("MENTOR_ASSIGNMENT_OUTCOME_UNKNOWN", "The assignment outcome is unknown. Check students mentors list for this student before any further submission.", 1)

type studentMentorOptions struct {
	action    string
	studentID string
	mentorID  string
	page      int
	pageSize  int
	confirm   bool
}

func parseStudentMentors(args []string) (studentMentorOptions, error) {
	var opts studentMentorOptions
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" {
		return opts, flag.ErrHelp
	}
	opts.action = args[0]
	flags := flag.NewFlagSet("students mentors "+opts.action, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.StringVar(&opts.studentID, "student-id", "", "")
	switch opts.action {
	case "list":
	case "recommend":
		flags.IntVar(&opts.page, "page", 1, "")
		flags.IntVar(&opts.pageSize, "page-size", 20, "")
	case "assign":
		flags.StringVar(&opts.mentorID, "mentor-id", "", "")
		flags.BoolVar(&opts.confirm, "confirm", false, "")
	default:
		return opts, clierr.Argument
	}
	if err := flags.Parse(args[1:]); err != nil {
		return opts, err
	}
	if flags.NArg() != 0 || !cliargs.UUID(opts.studentID) {
		return opts, clierr.Argument
	}
	if opts.action == "recommend" && (opts.page < 1 || opts.pageSize < 1 || opts.pageSize > 100) {
		return opts, clierr.Argument
	}
	if opts.action == "assign" && !cliargs.UUID(opts.mentorID) {
		return opts, clierr.Argument
	}
	opts.studentID = strings.ToLower(opts.studentID)
	opts.mentorID = strings.ToLower(opts.mentorID)
	return opts, nil
}

type studentMentorCompany struct {
	NameZh *string `json:"nameZh"`
	NameEn *string `json:"nameEn"`
}

type studentMentor struct {
	MentorID   string                `json:"mentorId"`
	NameZh     *string               `json:"nameZh"`
	NameEn     *string               `json:"nameEn"`
	Company    *studentMentorCompany `json:"company"`
	PriceLevel float64               `json:"priceLevel"`
}

type studentMentorRelation struct {
	studentMentor
	ID          string  `json:"id"`
	Type        *string `json:"type"`
	CreatedTime *string `json:"createdTime"`
}

func (r studentMentorRelation) valid() bool {
	return cliargs.UUID(r.ID) && cliargs.UUID(r.MentorID)
}

func (a client) studentMentors(ctx context.Context, origin string, token []byte, locks *session.Locker, opts studentMentorOptions, decision app.Decision) (any, error) {
	path := "/api/students/" + opts.studentID + "/mentors"
	if opts.action == "recommend" {
		return a.recommendStudentMentors(ctx, origin, token, path, opts)
	}
	if decision {
		// Serialize the existence check and POST for this pair across local CLI processes.
		unlock, err := locks.Acquire(ctx, session.Key(origin+path+"/"+opts.mentorID))
		if err != nil {
			return nil, err
		}
		defer unlock()
	}

	var relations []studentMentorRelation
	if err := a.API.Call(ctx, origin, token, api.Call{Method: http.MethodGet, Path: path}, &relations); err != nil {
		return nil, err
	}
	if relations == nil {
		return nil, api.ErrInvalidResponse
	}
	for _, relation := range relations {
		if !relation.valid() {
			return nil, api.ErrInvalidResponse
		}
	}
	if opts.action == "list" {
		return map[string]any{"studentId": opts.studentID, "mentors": relations}, nil
	}
	return a.assignStudentMentor(ctx, origin, token, path, opts, relations, decision)
}

func (a client) recommendStudentMentors(ctx context.Context, origin string, token []byte, path string, opts studentMentorOptions) (any, error) {
	query := url.Values{"page": {strconv.Itoa(opts.page)}, "pageSize": {strconv.Itoa(opts.pageSize)}}
	var result struct {
		Data []struct {
			studentMentor
			Title  *string  `json:"title"`
			Rating *float64 `json:"rating"`
		} `json:"data"`
		Total      int `json:"total"`
		Page       int `json:"page"`
		PageSize   int `json:"pageSize"`
		TotalPages int `json:"totalPages"`
	}
	if err := a.API.Call(ctx, origin, token, api.Call{Method: http.MethodGet, Path: path + "/recommended", Query: query}, &result); err != nil {
		return nil, err
	}
	if result.Data == nil || result.Page != opts.page || result.PageSize != opts.pageSize || result.Total < 0 ||
		result.TotalPages < 0 || len(result.Data) > result.PageSize {
		return nil, api.ErrInvalidResponse
	}
	for _, mentor := range result.Data {
		if !cliargs.UUID(mentor.MentorID) {
			return nil, api.ErrInvalidResponse
		}
	}
	return map[string]any{
		"studentId": opts.studentID, "mentors": result.Data, "total": result.Total,
		"page": result.Page, "pageSize": result.PageSize, "totalPages": result.TotalPages,
	}, nil
}

func (a client) assignStudentMentor(ctx context.Context, origin string, token []byte, path string, opts studentMentorOptions, relations []studentMentorRelation, decision app.Decision) (any, error) {
	result := map[string]any{
		"studentId": opts.studentID, "mentorId": opts.mentorID, "submitted": false, "alreadyAssigned": false,
	}
	for _, relation := range relations {
		if strings.EqualFold(relation.MentorID, opts.mentorID) {
			result["alreadyAssigned"] = true
			result["relation"] = relation
			return result, nil
		}
	}
	return decision.Apply(result, func() (any, error) {

		var relation studentMentorRelation
		body := map[string]string{"mentorId": opts.mentorID}
		err := a.API.Call(ctx, origin, token, api.Call{Method: http.MethodPost, Path: path, Body: body, Classify: classifyAssignment}, &relation)
		if errors.Is(err, api.ErrOutcomeUnknown) {
			return nil, errMentorAssignmentUnknown
		}
		if err != nil {
			return nil, err
		}
		if !relation.valid() || !strings.EqualFold(relation.MentorID, opts.mentorID) {
			return nil, errMentorAssignmentUnknown
		}
		result["submitted"] = true
		result["relation"] = relation
		return result, nil
	})
}
