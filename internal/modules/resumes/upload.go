package resumes

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"strings"

	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/args"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

const maxResumeBytes = 10 << 20

var resumeTypes = map[string]string{
	".pdf":  "application/pdf",
	".doc":  "application/msword",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
}

type document struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

var errResumeFile = clierr.New("INVALID_RESUME_FILE", "Choose a readable .pdf, .doc or .docx file of at most 10 MiB.", 2)

func inspectDocument(path string) (document, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return document{}, errResumeFile
	}
	if _, ok := resumeTypes[strings.ToLower(filepath.Ext(absolute))]; !ok {
		return document{}, errResumeFile
	}
	f, err := os.Open(absolute)
	if err != nil {
		return document{}, errResumeFile
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 || st.Size() > maxResumeBytes {
		return document{}, errResumeFile
	}
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return document{}, errResumeFile
	}
	return document{Path: absolute, Name: filepath.Base(absolute), Size: st.Size(), SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

func (c client) inspectUpload(ctx context.Context, r *request) (inspection, error) {
	if r.File == nil {
		return inspection{}, clierr.Argument
	}
	k, err := c.contract(ctx, r.StudentID, r.ContractID)
	if err != nil {
		return inspection{}, err
	}
	title, err := c.activeJobTitle(ctx, r.JobTitleID)
	if err != nil {
		return inspection{}, err
	}
	groups, err := c.groups(ctx, r.StudentID, r.Market)
	if err != nil {
		return inspection{}, err
	}
	// Decided at preview and kept in the plan: sa2-api fingerprints this flag,
	// so a confirmation retry must send the value of the first attempt.
	r.AddsTab = r.AddsTab || findTab(groups, title.ID) == nil
	return inspection{
		state: map[string]any{"contractId": strings.ToLower(k.ID), "jobTitle": title, "file": *r.File},
		view: map[string]any{
			"studentId": r.StudentID, "market": r.Market, "jobTitle": title, "contract": k, "purposes": r.Purposes,
			"file": map[string]any{"name": r.File.Name, "size": r.File.Size}, "addsTab": r.AddsTab,
		},
		title: title,
	}, nil
}

// upload stages the file and registers it under one idempotency key, so
// confirming the same plan again cannot create a second resume.
func (c client) upload(ctx context.Context, p writePlan, in inspection) (any, error) {
	r := p.Request
	if p.Key == "" || len(p.Key) > 180 {
		return nil, clierr.New("INVALID_PLAN_FILE", "Use an unexpired plan for this account, origin and command.", 2)
	}
	content, err := os.ReadFile(r.File.Path)
	if err != nil {
		return nil, stalePlan()
	}
	defer clear(content)
	if sum := sha256.Sum256(content); hex.EncodeToString(sum[:]) != r.File.SHA256 {
		return nil, stalePlan()
	}
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	header := textproto.MIMEHeader{}
	escape := strings.NewReplacer("\\", "\\\\", `"`, "\\\"")
	header.Set("Content-Disposition", `form-data; name="file"; filename="`+escape.Replace(r.File.Name)+`"`)
	header.Set("Content-Type", resumeTypes[strings.ToLower(filepath.Ext(r.File.Name))])
	part, err := writer.CreatePart(header)
	if err == nil {
		_, err = part.Write(content)
	}
	if err == nil {
		err = writer.Close()
	}
	if err != nil {
		return nil, api.ErrInvalidRequest
	}
	var staged struct {
		S3Key    string `json:"s3Key"`
		FileName string `json:"fileName"`
	}
	stage := api.Call{
		Method: http.MethodPost, Path: base + "/student/" + r.StudentID + "/stage-upload", RawBody: &form,
		Headers: map[string]string{"Content-Type": writer.FormDataContentType(), "X-Idempotency-Key": p.Key},
	}
	if err := c.slow(ctx, stage, &staged); err != nil {
		return nil, err
	}
	if !strings.HasPrefix(staged.S3Key, "resumes/staged/") || strings.TrimSpace(staged.FileName) == "" {
		return nil, api.ErrOutcomeUnknown
	}
	body := map[string]any{
		"studentUserId": r.StudentID, "contractId": r.ContractID, "marketCode": r.Market,
		"jobTitleId": in.title.ID, "jobTitle": in.title.NameEn, "fileName": staged.FileName, "s3Key": staged.S3Key,
		"purposes": r.Purposes, "addMarketJob": r.AddsTab,
	}
	var created struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	register := api.Call{Method: http.MethodPost, Path: base + "/upload", Body: body, Headers: map[string]string{"X-Idempotency-Key": p.Key}}
	if err := c.slow(ctx, register, &created); err != nil {
		return nil, err
	}
	if !args.UUID(created.Data.ID) {
		return nil, api.ErrOutcomeUnknown
	}
	loc, err := c.locate(ctx, r.StudentID, created.Data.ID)
	if err != nil || loc.Market != r.Market || !strings.EqualFold(loc.Group.JobTitleID, in.title.ID) {
		return nil, api.ErrOutcomeUnknown
	}
	return map[string]any{"submitted": true, "action": r.Action, "market": loc.Market, "jobTitle": titleView(loc.Group), "resume": loc.File}, nil
}
