package students

import (
	"context"
	"flag"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const studentsHelp = `sa2 students list [--page N] [--page-size 1-100]
Lists students assigned to the signed-in user. Defaults to page 1, with 20 students per page.

sa2 students mentors --help
sa2 students table --help        My-students table: columns, filtered rows and saved views
sa2 students profile --help      Profile: names, education, target job titles, job-seeking countries
sa2 students records --help      Service records: basic info, login email, passport, job preferences, stats
sa2 students offers --help       Internship and full-time offers
sa2 students incentives --help   Service incentive applications of one contract
sa2 students feishu --help       Student Feishu groups and the reports Mira posts there
sa2 students ai-profile --help   AI profile, radar chart and snapshots
sa2 students merge --help        Merge a duplicate student into another (administrators)
`

type studentListOptions struct {
	page     int
	pageSize int
}

func parseStudentList(args []string) (studentListOptions, error) {
	var opts studentListOptions
	if len(args) == 0 || args[0] == "--help" || args[0] == "-h" {
		return opts, flag.ErrHelp
	}
	if args[0] != "list" {
		return opts, clierr.Argument
	}
	flags := flag.NewFlagSet("students list", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.IntVar(&opts.page, "page", 1, "")
	flags.IntVar(&opts.pageSize, "page-size", 20, "")
	if err := flags.Parse(args[1:]); err != nil {
		return opts, err
	}
	if flags.NArg() != 0 || opts.page < 1 || opts.pageSize < 1 || opts.pageSize > 100 {
		return opts, clierr.Argument
	}
	return opts, nil
}

type studentListItem struct {
	ID     string  `json:"id"`
	NameZh *string `json:"nameZh"`
	NameEn *string `json:"nameEn"`
	Email  *string `json:"email,omitempty"`
}

func (a client) listStudents(ctx context.Context, origin string, token []byte, opts studentListOptions) (map[string]any, error) {
	query := url.Values{
		"scope":    {"mine"},
		"page":     {strconv.Itoa(opts.page)},
		"pageSize": {strconv.Itoa(opts.pageSize)},
	}
	var result struct {
		Data       []studentListItem `json:"data"`
		Total      int               `json:"total"`
		Page       int               `json:"page"`
		PageSize   int               `json:"pageSize"`
		TotalPages int               `json:"totalPages"`
	}
	if err := a.API.Call(ctx, origin, token, api.Call{Method: http.MethodGet, Path: "/api/students/listOfCounselorView", Query: query}, &result); err != nil {
		return nil, err
	}
	if result.Data == nil || result.Page != opts.page || result.PageSize != opts.pageSize ||
		result.Total < 0 || result.TotalPages < 0 || len(result.Data) > result.PageSize {
		return nil, api.ErrInvalidResponse
	}
	for _, student := range result.Data {
		if strings.TrimSpace(student.ID) == "" {
			return nil, api.ErrInvalidResponse
		}
	}
	publicStudents := make([]struct {
		ID     string  `json:"id"`
		NameZh *string `json:"nameZh"`
		NameEn *string `json:"nameEn"`
	}, 0, len(result.Data))
	for _, student := range result.Data {
		publicStudents = append(publicStudents, struct {
			ID     string  `json:"id"`
			NameZh *string `json:"nameZh"`
			NameEn *string `json:"nameEn"`
		}{student.ID, student.NameZh, student.NameEn})
	}
	return map[string]any{
		"students":   publicStudents,
		"total":      result.Total,
		"page":       result.Page,
		"pageSize":   result.PageSize,
		"totalPages": result.TotalPages,
	}, nil
}
