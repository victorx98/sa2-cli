package recommletters

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/victorx98/sa2-cli/internal/app"
	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const (
	base   = "/api/services/recomm-letters"
	types  = "/api/services/recomm-letter-types"
	folder = "recomm-letters"
)

// Staff who open the student detail page in sa2-api; uploads and deletion
// follow the web manager roles, and billing is narrower still.
var (
	viewerRoles  = []string{"admin", "counselor", "placementcounselor", "partnercounselor", "sales", "salesadmin", "market", "bd", "talentadmin"}
	managerRoles = []string{"admin", "counselor", "placementcounselor", "partnercounselor"}
	billingRoles = []string{"admin", "counselor", "partnercounselor"}
)

type client struct{ env app.Env }

func authorized(e app.Env, action string) error {
	allowed, message := viewerRoles, "Recommendation letters require an SA2 staff account that can open student details."
	switch action {
	case "upload", "delete":
		allowed, message = managerRoles, "Managing recommendation letters requires an SA2 counselor or administrator."
	case "bill", "cancel-bill":
		allowed, message = billingRoles, "Recommendation letter billing requires an SA2 counselor, partner counselor or administrator."
	}
	if slices.ContainsFunc(e.Identity.Roles, func(role string) bool { return slices.Contains(allowed, strings.ToLower(role)) }) {
		return nil
	}
	return &api.BusinessError{Code: "FORBIDDEN", Status: http.StatusForbidden, Message: message}
}

func notFound(code, message string) error {
	return &api.BusinessError{Code: code, Status: http.StatusNotFound, Message: message}
}

func rejected(code, message string) error {
	return &api.BusinessError{Code: code, Status: http.StatusConflict, Message: message}
}

func invalid(code, message string) error {
	return &api.BusinessError{Code: code, Status: http.StatusBadRequest, Message: message}
}

func (c client) call(ctx context.Context, call api.Call, output any) error {
	call.MissingRoute = clierr.New("RECOMM_LETTERS_API_NOT_DEPLOYED", "The selected environment lacks this recommendation letter operation.", 1)
	return c.env.API.Call(ctx, c.env.Origin, c.env.Token, call, output)
}

func (c client) get(ctx context.Context, path string, query url.Values, output any) error {
	return c.call(ctx, api.Call{Method: http.MethodGet, Path: path, Query: query}, output)
}

type names struct {
	En string `json:"en"`
	Zh string `json:"zh"`
}

type typeRef struct {
	ID   string `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
}

type letter struct {
	ID            string   `json:"id"`
	FileName      string   `json:"fileName"`
	LetterType    *typeRef `json:"letterType"`
	PackageType   *typeRef `json:"packageType"`
	ServiceType   string   `json:"serviceType"`
	Status        string   `json:"status"`
	ContractID    *string  `json:"contractId"`
	S3Key         string   `json:"s3Key"`
	UploadedName  *names   `json:"uploadedName"`
	CreatedAt     string   `json:"createdAt"`
	Description   *string  `json:"description"`
	MentorUserID  *string  `json:"mentorUserId"`
	MentorName    *names   `json:"mentorName"`
	BilledName    *names   `json:"billedName"`
	BilledAt      *string  `json:"billedAt"`
	StudentUserID string   `json:"studentUserId"`
	// BlockedBy names the billed letter of the same type and package that
	// keeps this one from being billed, as on the web page.
	BlockedBy string `json:"billingBlockedBy,omitempty"`
}

func (l letter) billed() bool { return l.BilledAt != nil || l.MentorUserID != nil }

// group is the web page's billing key: one billed letter per letter type and package.
func (l letter) group() string {
	key := func(t *typeRef) string {
		if t == nil {
			return ""
		}
		return strings.TrimSpace(t.Code)
	}
	return key(l.LetterType) + "::" + key(l.PackageType)
}

func (c client) letters(ctx context.Context, studentID string) ([]letter, error) {
	var envelope struct {
		Data []letter `json:"data"`
	}
	if err := c.get(ctx, base+"/student/"+studentID, nil, &envelope); err != nil {
		return nil, err
	}
	if envelope.Data == nil {
		return nil, api.ErrInvalidResponse
	}
	rows := envelope.Data
	for _, row := range rows {
		if !args.UUID(row.ID) || !strings.EqualFold(row.StudentUserID, studentID) {
			return nil, api.ErrInvalidResponse
		}
	}
	billed := map[string]string{}
	for _, row := range rows {
		if row.billed() {
			billed[row.group()] = row.ID
		}
	}
	for i := range rows {
		if !rows[i].billed() {
			// Cancelled billing can leave the old biller's name behind.
			rows[i].BilledName = nil
			rows[i].BlockedBy = billed[rows[i].group()]
		}
	}
	return rows, nil
}

func (c client) letter(ctx context.Context, studentID, letterID string) (letter, []letter, error) {
	rows, err := c.letters(ctx, studentID)
	if err != nil {
		return letter{}, nil, err
	}
	for _, row := range rows {
		if strings.EqualFold(row.ID, letterID) {
			return row, rows, nil
		}
	}
	return letter{}, rows, notFound("RECOMM_LETTER_NOT_FOUND", "The student has no current recommendation letter with this ID.")
}

type letterType struct {
	ID              string       `json:"id"`
	TypeCode        string       `json:"typeCode"`
	TypeName        string       `json:"typeName"`
	ServiceTypeCode string       `json:"serviceTypeCode"`
	ParentID        *string      `json:"parentId"`
	Active          bool         `json:"active"`
	Children        []letterType `json:"children"`
}

func validTree(tree []letterType) bool {
	for _, t := range tree {
		if !args.UUID(t.ID) || !validTree(t.Children) {
			return false
		}
	}
	return true
}

// available lists the letter types the student's contracts still cover. Its
// count summary is left out: it can report zero while letters remain.
func (c client) available(ctx context.Context, studentID string) ([]letterType, error) {
	var result struct {
		Data []letterType `json:"data"`
	}
	if err := c.get(ctx, types+"/"+studentID+"/available", nil, &result); err != nil {
		return nil, err
	}
	if result.Data == nil || !validTree(result.Data) {
		return nil, api.ErrInvalidResponse
	}
	return result.Data, nil
}

func (c client) read(ctx context.Context, r request) (any, error) {
	if err := authorized(c.env, r.Action); err != nil {
		return nil, err
	}
	if r.Action == "types" {
		if r.StudentID == "" {
			var tree []letterType
			if err := c.get(ctx, types, nil, &tree); err != nil {
				return nil, err
			}
			if tree == nil || !validTree(tree) {
				return nil, api.ErrInvalidResponse
			}
			return map[string]any{"types": tree}, nil
		}
		tree, err := c.available(ctx, r.StudentID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"studentId": r.StudentID, "types": tree}, nil
	}
	rows, err := c.letters(ctx, r.StudentID)
	if err != nil {
		return nil, err
	}
	return map[string]any{"studentId": r.StudentID, "letters": rows}, nil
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
	return contract{}, notFound("RECOMM_LETTER_CONTRACT_MISMATCH", "This contract does not belong to the student.")
}

type balance struct {
	Exists    bool    `json:"exists"`
	Total     float64 `json:"totalQuantity"`
	Used      float64 `json:"consumedQuantity"`
	Held      float64 `json:"heldQuantity"`
	Available float64 `json:"availableQuantity"`
}

func (c client) balance(ctx context.Context, studentID, contractID, serviceType string) (balance, error) {
	if serviceType == "" || strings.ContainsAny(serviceType, "/?#%\\") {
		return balance{}, api.ErrInvalidResponse
	}
	var rows []balance
	path := "/api/students/" + studentID + "/contracts/" + contractID + "/entitlements/" + serviceType + "/balance"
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
	return balance{}, rejected("ENTITLEMENT_AMBIGUOUS", "Several balances of this letter service matched the contract.")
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
