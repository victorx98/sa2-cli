package studentfiles

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const (
	base        = "/api/services/file-management"
	folder      = "student-files"
	slowTimeout = 2 * time.Minute
)

// Staff who open the student detail page in sa2-api may read; uploads and
// deletion follow the web manager roles.
var (
	viewerRoles  = []string{"admin", "counselor", "placementcounselor", "partnercounselor", "sales", "salesadmin", "market", "bd", "talentadmin"}
	managerRoles = []string{"admin", "counselor", "placementcounselor", "partnercounselor"}
)

// perContract lists the service document types the web page files under a
// contract; every other type belongs to the student.
var perContract = []string{
	"gap_analysis", "cover_letter", "transcript", "ai_career_assessment", "bq_transcript", "onboarding_checklist",
	"contract", "internship_certificate", "h1b_lottery", "final_resume", "job_intent_confirmation", "recommendation_letter",
}

// archived types are Feishu archives: new final resumes and letters belong to
// the resume library and the letters tab.
var archived = map[string]string{
	"final_resume":          "Final resumes are archives here. Upload new ones with sa2 resumes.",
	"recommendation_letter": "Recommendation letters are archives here. Upload new ones with sa2 recomm-letters.",
}

type client struct{ env app.Env }

func authorized(e app.Env, action string) error {
	allowed, message := viewerRoles, "Student files require an SA2 staff account that can open student details."
	if slices.Contains(writes, action) {
		allowed, message = managerRoles, "Managing student files requires an SA2 counselor or administrator."
	}
	if slices.ContainsFunc(e.Identity.Roles, func(role string) bool { return slices.Contains(allowed, strings.ToLower(role)) }) {
		return nil
	}
	return &api.BusinessError{Code: "FORBIDDEN", Status: http.StatusForbidden, Message: message}
}

func notFound(code, message string) error {
	return &api.BusinessError{Code: code, Status: http.StatusNotFound, Message: message}
}

func invalid(code, message string) error {
	return &api.BusinessError{Code: code, Status: http.StatusBadRequest, Message: message}
}

func (c client) call(ctx context.Context, call api.Call, output any) error {
	call.MissingRoute = clierr.New("STUDENT_FILES_API_NOT_DEPLOYED", "The selected environment lacks this student file operation.", 1)
	return c.env.API.Call(ctx, c.env.Origin, c.env.Token, call, output)
}

// slow allows server work such as proxy resume parsing to exceed the default client timeout.
func (c client) slow(ctx context.Context, call api.Call, output any) error {
	ctx, cancel := context.WithTimeout(ctx, slowTimeout)
	defer cancel()
	slow := client{c.env}
	slow.env.API.HTTP = c.env.API.TransferHTTP()
	err := slow.call(ctx, call, output)
	if errors.Is(err, context.DeadlineExceeded) {
		return api.ErrOutcomeUnknown
	}
	return err
}

func (c client) get(ctx context.Context, path string, query url.Values, output any) error {
	return c.call(ctx, api.Call{Method: http.MethodGet, Path: path, Query: query}, output)
}

type names struct {
	En string `json:"en"`
	Zh string `json:"zh"`
}

type file struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	FileTypeCode string   `json:"fileTypeCode"`
	FileTypeName names    `json:"fileTypeName"`
	ContractID   *string  `json:"contractId"`
	Description  *string  `json:"description"`
	FileSize     *float64 `json:"fileSize"`
	UploadedName names    `json:"uploadedName"`
	CreatedAt    string   `json:"createdAt"`
	Status       string   `json:"status"`
	S3Key        string   `json:"s3Key"`
}

func (c client) files(ctx context.Context, studentID string) ([]file, error) {
	var rows []file
	if err := c.get(ctx, base, url.Values{"studentId": {studentID}, "status": {"active"}}, &rows); err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, api.ErrInvalidResponse
	}
	for _, row := range rows {
		if !args.UUID(row.ID) || row.ContractID != nil && !args.UUID(*row.ContractID) {
			return nil, api.ErrInvalidResponse
		}
	}
	return rows, nil
}

func (c client) file(ctx context.Context, studentID, fileID string) (file, []file, error) {
	rows, err := c.files(ctx, studentID)
	if err != nil {
		return file{}, nil, err
	}
	for _, row := range rows {
		if strings.EqualFold(row.ID, fileID) {
			return row, rows, nil
		}
	}
	return file{}, rows, notFound("STUDENT_FILE_NOT_FOUND", "The student has no active file with this ID.")
}

type fileType struct {
	Code             string  `json:"code"`
	NameZh           string  `json:"nameZh"`
	NameEn           string  `json:"nameEn"`
	MaxSizeMb        float64 `json:"maxSizeMb"`
	Active           bool    `json:"active"`
	VisibleToMentor  bool    `json:"visibleToMentor"`
	VisibleToStudent bool    `json:"visibleToStudent"`
	PerContract      bool    `json:"perContract"`
	Uploadable       bool    `json:"uploadable"`
}

func (c client) types(ctx context.Context) ([]fileType, error) {
	var rows []fileType
	if err := c.get(ctx, "/api/services/file-types", url.Values{"active": {"true"}}, &rows); err != nil {
		return nil, err
	}
	if rows == nil {
		return nil, api.ErrInvalidResponse
	}
	for i := range rows {
		if !typeCode.MatchString(rows[i].Code) {
			return nil, api.ErrInvalidResponse
		}
		rows[i].PerContract = slices.Contains(perContract, rows[i].Code)
		_, kept := archived[rows[i].Code]
		rows[i].Uploadable = rows[i].Active && !kept
	}
	return rows, nil
}

func (c client) read(ctx context.Context, r request) (any, error) {
	if err := authorized(c.env, r.Action); err != nil {
		return nil, err
	}
	if r.Action == "types" {
		rows, err := c.types(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"types": rows}, nil
	}
	rows, err := c.files(ctx, r.StudentID)
	if err != nil {
		return nil, err
	}
	kept := make([]file, 0, len(rows))
	for _, row := range rows {
		ofContract := r.ContractID == "" || row.ContractID == nil || strings.EqualFold(*row.ContractID, r.ContractID)
		if ofContract && (r.Type == "" || row.FileTypeCode == r.Type) {
			kept = append(kept, row)
		}
	}
	return map[string]any{"studentId": r.StudentID, "files": kept}, nil
}

type contract struct {
	ID             string `json:"id"`
	ContractNumber string `json:"contractNumber"`
	ProductName    string `json:"productName"`
	Status         string `json:"status"`
}

func (c client) contracts(ctx context.Context, studentID string) ([]contract, error) {
	var envelope struct {
		Data []contract `json:"data"`
	}
	if err := c.get(ctx, "/api/contracts/students/"+studentID+"/with-stats", nil, &envelope); err != nil {
		return nil, err
	}
	if envelope.Data == nil {
		return nil, api.ErrInvalidResponse
	}
	return envelope.Data, nil
}
