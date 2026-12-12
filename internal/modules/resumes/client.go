package resumes

import (
	"context"
	"encoding/json"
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
	base        = "/api/services/resumes"
	slowTimeout = 120 * time.Second
)

var markets = []string{"domestic", "overseas"}

// Resume managers in sa2-api; billing is narrower.
var (
	managerRoles = []string{"admin", "counselor", "placementcounselor", "partnercounselor"}
	billingRoles = []string{"admin", "counselor", "partnercounselor"}
)

type client struct{ env app.Env }

func authorized(e app.Env, action string) error {
	billing := action == "bill" || action == "cancel-bill"
	allowed := managerRoles
	if billing {
		allowed = billingRoles
	}
	if slices.ContainsFunc(e.Identity.Roles, func(role string) bool { return slices.Contains(allowed, strings.ToLower(role)) }) {
		return nil
	}
	if billing {
		return forbidden("Resume billing requires an SA2 counselor, partner counselor or administrator.")
	}
	return forbidden("Resume management requires an SA2 counselor or administrator.")
}

func forbidden(message string) error {
	return &api.BusinessError{Code: "FORBIDDEN", Status: http.StatusForbidden, Message: message}
}

func notFound(code, message string) error {
	return &api.BusinessError{Code: code, Status: http.StatusNotFound, Message: message}
}

func rejected(code, message string) error {
	return &api.BusinessError{Code: code, Status: http.StatusConflict, Message: message}
}

var errNeedsWeb = rejected("RESUME_NEEDS_WEB", "This resume group has legacy final files to review. Use the SA2 web page.")

func (c client) call(ctx context.Context, call api.Call, output any) error {
	call.MissingRoute = clierr.New("RESUMES_API_NOT_DEPLOYED", "The selected environment lacks this resume operation.", 1)
	return c.env.API.Call(ctx, c.env.Origin, c.env.Token, call, output)
}

// slow allows server work such as AI scoring or text extraction to exceed the default client timeout.
func (c client) slow(ctx context.Context, call api.Call, output any) error {
	ctx, cancel := context.WithTimeout(ctx, slowTimeout)
	defer cancel()
	slow := client{c.env}
	slow.env.API.HTTP = c.env.API.TransferHTTP()
	err := slow.call(ctx, call, output)
	if errors.Is(err, context.DeadlineExceeded) {
		if call.Safety == api.UnsafeWrite || call.Safety == api.ByMethod && call.Method != http.MethodGet {
			return api.ErrOutcomeUnknown
		}
		return api.ErrUnavailable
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
	ID              string   `json:"id"`
	FileName        string   `json:"fileName"`
	Status          string   `json:"status"`
	JobTitle        string   `json:"jobTitle,omitempty"`
	ContractID      *string  `json:"contractId"`
	S3Key           string   `json:"s3Key"`
	HasText         bool     `json:"hasText"`
	Purposes        []string `json:"purposes"`
	FinalPurposes   []string `json:"finalPurposes"`
	ReviewPurposes  []string `json:"reviewPurposes"`
	UploadedName    *names   `json:"uploadedName"`
	CreatedAt       string   `json:"createdAt"`
	FinalSetAt      *string  `json:"finalSetAt"`
	MentorUserID    *string  `json:"mentorUserId"`
	MentorName      *names   `json:"mentorName"`
	BilledAt        *string  `json:"billedAt"`
	CanChangeMarket bool     `json:"canChangeMarket"`
}

func (f file) billed() bool { return f.MentorUserID != nil || f.BilledAt != nil }

type group struct {
	JobTitleID     string   `json:"jobTitleId,omitempty"`
	NameEn         string   `json:"nameEn"`
	NameZh         string   `json:"nameZh"`
	JobTitleStatus string   `json:"jobTitleStatus,omitempty"`
	GroupVersion   string   `json:"groupVersion,omitempty"`
	AtsScore       *float64 `json:"atsScore"`
	NeedsWeb       bool     `json:"needsWeb,omitempty"`
	Resumes        []file   `json:"resumes"`
}

// legacy reports final files that only the web review flow can resolve.
func (g group) legacy() bool {
	return slices.ContainsFunc(g.Resumes, func(f file) bool {
		return len(f.ReviewPurposes) > 0 || f.Status == "final" && len(f.FinalPurposes) == 0
	})
}

func normalizeGroups(groups []group) ([]group, error) {
	if groups == nil {
		return nil, api.ErrInvalidResponse
	}
	for i := range groups {
		g := &groups[i]
		if g.JobTitleID != "" && !args.UUID(g.JobTitleID) || g.Resumes == nil {
			return nil, api.ErrInvalidResponse
		}
		for j := range g.Resumes {
			f := &g.Resumes[j]
			if !args.UUID(f.ID) || f.Status == "" {
				return nil, api.ErrInvalidResponse
			}
			for _, list := range []*[]string{&f.Purposes, &f.FinalPurposes, &f.ReviewPurposes} {
				if *list == nil {
					*list = []string{}
				}
				slices.Sort(*list)
			}
		}
		g.NeedsWeb = g.legacy()
	}
	return groups, nil
}

// groups lists one market as the counselor resume page does, or unclassified history.
func (c client) groups(ctx context.Context, studentID, market string) ([]group, error) {
	path := base + "/student/" + studentID + "/history"
	if market != "history" {
		path = base + "/student/" + studentID + "/markets/" + market + "/management"
	}
	var groups []group
	if err := c.get(ctx, path, nil, &groups); err != nil {
		return nil, err
	}
	return normalizeGroups(groups)
}

type located struct {
	Market string
	Group  group
	File   file
}

func (c client) locate(ctx context.Context, studentID, resumeID string) (located, error) {
	for _, market := range append(slices.Clone(markets), "history") {
		groups, err := c.groups(ctx, studentID, market)
		if err != nil {
			return located{}, err
		}
		for _, g := range groups {
			for _, f := range g.Resumes {
				if strings.EqualFold(f.ID, resumeID) {
					return located{Market: market, Group: g, File: f}, nil
				}
			}
		}
	}
	return located{}, notFound("RESUME_NOT_FOUND", "This student has no active resume with that ID.")
}

func (c client) read(ctx context.Context, r request) (any, error) {
	if err := authorized(c.env, r.Action); err != nil {
		return nil, err
	}
	switch r.Action {
	case "list":
		return c.list(ctx, r)
	case "text":
		var envelope struct {
			Data *struct {
				ResumeID string `json:"resumeId"`
				FileName string `json:"fileName"`
				Text     string `json:"text"`
			} `json:"data"`
		}
		if err := c.slow(ctx, api.Call{Method: http.MethodGet, Path: base + "/" + r.ResumeID + "/text"}, &envelope); err != nil {
			return nil, err
		}
		if envelope.Data == nil || !strings.EqualFold(envelope.Data.ResumeID, r.ResumeID) {
			return nil, api.ErrInvalidResponse
		}
		return envelope.Data, nil
	case "jobs hidden":
		return c.hiddenTabs(ctx, r.StudentID, r.Market)
	case "ats get":
		score, err := c.savedScore(ctx, r.ResumeID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"resumeId": r.ResumeID, "saved": score}, nil
	case "ats check":
		var envelope struct {
			Data json.RawMessage `json:"data"`
		}
		call := api.Call{Method: http.MethodPost, Path: base + "/" + r.ResumeID + "/ats-score", Safety: api.SafeWrite}
		if err := c.slow(ctx, call, &envelope); err != nil {
			return nil, err
		}
		if len(envelope.Data) == 0 || string(envelope.Data) == "null" {
			return nil, api.ErrInvalidResponse
		}
		return envelope.Data, nil
	case "proxy list":
		return c.proxyFiles(ctx, r.StudentID)
	}
	return nil, clierr.Argument
}

func (c client) list(ctx context.Context, r request) (any, error) {
	output := map[string]any{"studentId": r.StudentID}
	if r.Market != "history" {
		var capabilities map[string]bool
		if err := c.get(ctx, base+"/student/"+r.StudentID+"/capabilities", nil, &capabilities); err != nil {
			return nil, err
		}
		output["capabilities"] = capabilities
	}
	wanted := []string{r.Market}
	if r.Market == "" {
		wanted = append(slices.Clone(markets), "history")
	}
	for _, market := range wanted {
		groups, err := c.groups(ctx, r.StudentID, market)
		if err != nil {
			return nil, err
		}
		output[market] = groups
	}
	return output, nil
}

type jobTitle struct {
	ID     string `json:"id"`
	NameEn string `json:"nameEn"`
	NameZh string `json:"nameZh"`
	Status string `json:"status"`
}

// activeJobTitle resolves an ID from the job title library; resumes only accept active titles.
func (c client) activeJobTitle(ctx context.Context, id string) (jobTitle, error) {
	var title jobTitle
	err := c.get(ctx, "/api/reference/job-titles/"+id, nil, &title)
	var problem *api.BusinessError
	if errors.As(err, &problem) && problem.Status == http.StatusNotFound {
		return jobTitle{}, notFound("JOB_TITLE_NOT_FOUND", "The job title library has no active title with this ID.")
	}
	if err != nil {
		return jobTitle{}, err
	}
	if !strings.EqualFold(title.ID, id) || strings.TrimSpace(title.NameEn) == "" {
		return jobTitle{}, api.ErrInvalidResponse
	}
	if title.Status != "active" {
		return jobTitle{}, notFound("JOB_TITLE_NOT_FOUND", "The job title library has no active title with this ID.")
	}
	title.ID = strings.ToLower(title.ID)
	return title, nil
}

func (c client) hiddenTabs(ctx context.Context, studentID, market string) ([]jobTitle, error) {
	ids, err := c.hiddenIDs(ctx, studentID, market)
	if err != nil {
		return nil, err
	}
	titles := make([]jobTitle, 0, len(ids))
	for _, id := range ids {
		title := jobTitle{ID: id}
		err := c.get(ctx, "/api/reference/job-titles/"+id, nil, &title)
		var problem *api.BusinessError
		if err != nil && !(errors.As(err, &problem) && problem.Status == http.StatusNotFound) {
			return nil, err
		}
		// A title removed from the library still identifies the hidden tab by ID.
		titles = append(titles, title)
	}
	return titles, nil
}

type savedScore struct {
	ResumeID  string          `json:"resumeId"`
	FileName  string          `json:"fileName"`
	JobTitle  string          `json:"jobTitle"`
	CheckedAt string          `json:"checkedAt"`
	SavedAt   *string         `json:"savedAt"`
	Result    json.RawMessage `json:"result"`
}

func (c client) savedScore(ctx context.Context, resumeID string) (*savedScore, error) {
	var envelope struct {
		Data *savedScore `json:"data"`
	}
	if err := c.get(ctx, base+"/"+resumeID+"/ats-score", nil, &envelope); err != nil {
		return nil, err
	}
	if envelope.Data != nil && !strings.EqualFold(envelope.Data.ResumeID, resumeID) {
		return nil, api.ErrInvalidResponse
	}
	return envelope.Data, nil
}

type proxyFile struct {
	ID       string `json:"id"`
	FileName string `json:"fileName"`
}

func (c client) proxyFiles(ctx context.Context, studentID string) ([]proxyFile, error) {
	var files []proxyFile
	if err := c.get(ctx, base+"/student/"+studentID+"/proxy-materials", nil, &files); err != nil {
		return nil, err
	}
	if files == nil {
		return nil, api.ErrInvalidResponse
	}
	for _, f := range files {
		if !args.UUID(f.ID) {
			return nil, api.ErrInvalidResponse
		}
	}
	return files, nil
}

func (c client) proxyFile(ctx context.Context, studentID, fileID string) (proxyFile, error) {
	files, err := c.proxyFiles(ctx, studentID)
	if err != nil {
		return proxyFile{}, err
	}
	for _, f := range files {
		if strings.EqualFold(f.ID, fileID) {
			return f, nil
		}
	}
	return proxyFile{}, notFound("PROXY_FILE_UNAVAILABLE", "This proxy material is not waiting to be classified.")
}

type contract struct {
	ID             string `json:"id"`
	ContractNumber string `json:"contractNumber"`
	ProductName    string `json:"productName"`
	Status         string `json:"status"`
}

func (c client) contract(ctx context.Context, studentID, contractID string) (contract, error) {
	var envelope struct {
		Data []contract `json:"data"`
	}
	if err := c.get(ctx, "/api/contracts/students/"+studentID+"/with-stats", nil, &envelope); err != nil {
		return contract{}, err
	}
	if envelope.Data == nil {
		return contract{}, api.ErrInvalidResponse
	}
	for _, row := range envelope.Data {
		if strings.EqualFold(row.ID, contractID) {
			return row, nil
		}
	}
	return contract{}, notFound("RESUME_CONTRACT_MISMATCH", "This contract does not belong to the student.")
}

type balance struct {
	Exists    bool    `json:"exists"`
	Total     float64 `json:"totalQuantity"`
	Used      float64 `json:"consumedQuantity"`
	Held      float64 `json:"heldQuantity"`
	Available float64 `json:"availableQuantity"`
}

func (c client) resumeBalance(ctx context.Context, studentID, contractID string) (balance, error) {
	var rows []balance
	path := "/api/students/" + studentID + "/contracts/" + contractID + "/entitlements/Resume/balance"
	if err := c.get(ctx, path, nil, &rows); err != nil {
		return balance{}, err
	}
	switch {
	case rows == nil:
		return balance{}, api.ErrInvalidResponse
	case len(rows) == 0:
		return balance{}, nil
	case len(rows) == 1:
		rows[0].Exists = true
		return rows[0], nil
	}
	return balance{}, rejected("ENTITLEMENT_AMBIGUOUS", "Several Resume balances matched this contract.")
}

type mentor struct {
	ID     string `json:"id"`
	NameEn string `json:"nameEn"`
	NameZh string `json:"nameZh"`
	Status string `json:"status"`
}

func (c client) activeMentor(ctx context.Context, mentorID string) (mentor, error) {
	var rows []mentor
	query := url.Values{"mentorId": {mentorID}, "purpose": {"session-booking"}, "status": {"active"}}
	if err := c.get(ctx, "/api/mentors/find", query, &rows); err != nil {
		return mentor{}, err
	}
	for _, row := range rows {
		if strings.EqualFold(row.ID, mentorID) {
			return row, nil
		}
	}
	return mentor{}, notFound("MENTOR_NOT_FOUND", "No active mentor has this ID.")
}
