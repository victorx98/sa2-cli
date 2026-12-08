package mockinterviews

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/victorx98/sa2-cli/internal/platform/api"
	cliargs "github.com/victorx98/sa2-cli/internal/platform/args"
)

func (a client) resolveInterviewResume(ctx context.Context, origin string, token []byte, roles []string, o interviewOptions) (string, error) {
	var content string
	switch {
	case o.resumeText != "":
		content = o.resumeText
	case o.resumeTextFile != "":
		raw, err := os.ReadFile(o.resumeTextFile)
		if err != nil || len(raw) > 200000 || !utf8.Valid(raw) {
			return "", fmt.Errorf("%w: --resume-text-file must be readable UTF-8 text under 200 KB", errInterview)
		}
		content = string(raw)
	case o.resumeID != "":
		var result struct {
			Code int `json:"code"`
			Data struct {
				ResumeID string `json:"resumeId"`
				Text     string `json:"text"`
			} `json:"data"`
		}
		if err := a.API.Call(ctx, origin, token, api.Call{Method: http.MethodGet, Path: "/api/services/resumes/" + o.resumeID + "/text"}, &result); err != nil {
			return "", err
		}
		if result.Code != 200 || result.Data.ResumeID != o.resumeID {
			return "", api.ErrInvalidResponse
		}
		content = result.Data.Text
	case o.resume != "":
		info, err := os.Stat(o.resume)
		if err != nil || !info.Mode().IsRegular() || info.Size() == 0 || info.Size() > 10*1024*1024 {
			return "", fmt.Errorf("%w: --resume must be an existing file under 10 MiB", errInterview)
		}
		ext := strings.ToLower(filepath.Ext(o.resume))
		if ext != ".pdf" && ext != ".doc" && ext != ".docx" && ext != ".txt" {
			return "", fmt.Errorf("%w: --resume supports PDF, DOC, DOCX or TXT", errInterview)
		}
		if ext == ".doc" && hasRole(roles, "student") && !hasCounselorRole(roles) {
			return "", fmt.Errorf("%w: the student resume parser does not support legacy DOC; convert it to DOCX or PDF", errInterview)
		}
		path, field := "/api/intelligence/resume-job-optimizations/parse-resume", "resumeFile"
		if ext == ".doc" || (!hasRole(roles, "student") && !hasRole(roles, "counselor") && !hasRole(roles, "admin")) {
			path, field = "/api/placement/bd-jobs/parse-jd", "file"
		}
		raw, err := a.interviewMultipart(ctx, origin, token, path, field, o.resume, nil)
		if err != nil {
			return "", err
		}
		var parsed struct {
			Text   string `json:"text"`
			JDText string `json:"jdText"`
		}
		if json.Unmarshal(raw.(json.RawMessage), &parsed) != nil {
			return "", api.ErrInvalidResponse
		}
		content = parsed.Text
		if content == "" {
			content = parsed.JDText
		}
	}
	content = strings.TrimSpace(content)
	if content == "" && (o.resume != "" || o.resumeID != "" || o.resumeTextFile != "" || o.resumeText != "") {
		return "", fmt.Errorf("%w: resume text is empty", errInterview)
	}
	if len(content) > 200000 {
		return "", fmt.Errorf("%w: resume text exceeds 200 KB", errInterview)
	}
	return content, nil
}

func (a client) listInterviewResumes(ctx context.Context, origin string, token []byte, actor string, roles []string, o interviewOptions) (any, error) {
	studentID := o.studentID
	if hasRole(roles, "student") && !hasCounselorRole(roles) {
		if studentID != "" && studentID != actor {
			return nil, errInterviewRole
		}
		studentID = actor
	}
	if studentID == "" {
		return nil, fmt.Errorf("%w: missing --student-id", errInterview)
	}
	if !cliargs.UUID(studentID) {
		return nil, errInterview
	}
	var result struct {
		Code int `json:"code"`
		Data map[string][]struct {
			ID       string `json:"id"`
			FileName string `json:"fileName"`
			Status   string `json:"status"`
			HasText  bool   `json:"hasText"`
		} `json:"data"`
	}
	if err := a.API.Call(ctx, origin, token, api.Call{Method: http.MethodGet, Path: "/api/services/resumes/student/" + studentID}, &result); err != nil {
		return nil, err
	}
	if result.Code != 200 || result.Data == nil {
		return nil, api.ErrInvalidResponse
	}
	return result.Data, nil
}
