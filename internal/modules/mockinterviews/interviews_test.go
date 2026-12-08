package mockinterviews

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInterviewCreateInputAndDocx(t *testing.T) {
	path := filepath.Join(t.TempDir(), "resume.docx")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	archive := zip.NewWriter(file)
	part, err := archive.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	_, err = part.Write([]byte(`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Dawei</w:t></w:r><w:r><w:t> Wang</w:t></w:r></w:p><w:p><w:r><w:t>Engineer</w:t></w:r></w:p></w:body></w:document>`))
	if err != nil {
		t.Fatal(err)
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	content, err := docxText(path)
	if err != nil || content != "Dawei Wang\nEngineer" {
		t.Fatalf("content=%q err=%v", content, err)
	}
	start := time.Now().In(time.FixedZone("Shanghai", 8*3600)).Add(2 * time.Hour).Format(time.RFC3339)
	args := []string{"create", "--student-name", "dawei wang", "--start", start, "--timezone", "Asia/Shanghai", "--duration", "30", "--language", "en", "--resume", path}
	got, err := parseInterviews(args)
	if err != nil || got.duration != 30 || got.confirm {
		t.Fatalf("options=%+v err=%v", got, err)
	}
	bad := append([]string(nil), args...)
	bad[4] = strings.Replace(start, "+08:00", "+00:00", 1)
	if _, err := parseInterviews(bad); err == nil {
		t.Fatal("mismatched timezone accepted")
	}
}

func TestInterviewMissingInformation(t *testing.T) {
	for _, args := range [][]string{{"interviews", "create"}, {"interviews", "ai-create"}} {
		_, parseErr := Module.Commands[0].Parse(args[1:])
		if !errors.Is(parseErr, errInterview) {
			t.Fatalf("CLI discarded missing-field error for %v: %v", args, parseErr)
		}
	}
	_, err := parseInterviews([]string{"create"})
	for _, field := range []string{"--start", "--timezone", "--duration", "--language"} {
		if err == nil || !strings.Contains(err.Error(), field) {
			t.Fatalf("missing %s: %v", field, err)
		}
	}
	for _, duration := range []string{"4", "31"} {
		invalid := []string{"create", "--start", "2099-01-01T21:00:00+08:00", "--timezone", "Asia/Shanghai", "--duration", duration, "--language", "en", "--resume-text", "test"}
		if _, err := parseInterviews(invalid); err == nil {
			t.Fatalf("out-of-range duration %s accepted", duration)
		}
	}
	_, err = parseInterviews([]string{"create", "--start", "2099-01-01T21:00:00+08:00", "--timezone", "Asia/Shanghai", "--duration", "30", "--language", "en"})
	if err == nil || !strings.Contains(err.Error(), "--resume") {
		t.Fatalf("missing resume source accepted: %v", err)
	}
	_, err = parseInterviews([]string{"ai-create"})
	for _, field := range []string{"--student-name", "--type-id", "--title"} {
		if err == nil || !strings.Contains(err.Error(), field) {
			t.Fatalf("missing %s: %v", field, err)
		}
	}
	kind := aiType{Name: "Behavioral"}
	kind.QuestionInputSchema.Fields = []aiField{{Key: "role", Label: "Target role", Required: true}}
	missing := missingAIFields(kind, map[string]any{})
	if len(missing) != 1 || !strings.Contains(missing[0], "Target role") {
		t.Fatalf("missing setup fields: %v", missing)
	}
}

func TestInterviewStudentChoiceUsesEmailWithoutID(t *testing.T) {
	if !nearInterviewName("wang dawei", "dawei wang") {
		t.Fatal("reordered name should be a candidate")
	}
	firstName, firstEmail := "Dawei Wang", "one@example.com"
	secondName, secondEmail := "Dawei Wang", "two@example.com"
	students := []studentListItem{{ID: "11111111-1111-1111-1111-111111111111", NameEn: &firstName, Email: &firstEmail}, {ID: "22222222-2222-2222-2222-222222222222", NameEn: &secondName, Email: &secondEmail}}
	_, err := selectInterviewStudent(students, false)
	var choice *ambiguousInterviewStudent
	if !errors.As(err, &choice) || len(choice.Candidates) != 2 {
		t.Fatalf("choice=%v err=%v", choice, err)
	}
	raw, _ := json.Marshal(choice.Candidates)
	if strings.Contains(string(raw), "11111111") || !strings.Contains(string(raw), "one@example.com") {
		t.Fatalf("candidate output: %s", raw)
	}
	_, err = selectInterviewStudent(students[:1], true)
	if !errors.As(err, &choice) {
		t.Fatalf("uncertain match must require selection: %v", err)
	}
}

func TestInterviewFollowupAndReportState(t *testing.T) {
	id := "11111111-1111-4111-8111-111111111111"
	o, err := parseInterviews([]string{"wait", "--id", id, "--timeout", "30"})
	if err != nil || o.action != "wait" || o.timeout != 30 || o.waitUntil != "end" {
		t.Fatalf("wait options=%+v err=%v", o, err)
	}
	_, err = parseInterviews([]string{"reevaluate"})
	if err == nil || !strings.Contains(err.Error(), "--id") {
		t.Fatalf("missing id: %v", err)
	}
	d := interviewDetail{ID: id, Status: "completed", EvaluationStatus: "evaluating", EvaluationID: id}
	d.InterviewQuestions = []any{nil}
	if interviewDetailSummary(d)["questionsGenerated"] != false {
		t.Fatal("null question treated as generated")
	}
	if interviewDetailSummary(d)["reportReady"] != false {
		t.Fatal("report shown ready during evaluation")
	}
	d.EvaluationStatus = "completed"
	if interviewDetailSummary(d)["reportReady"] != true {
		t.Fatal("completed report not shown ready")
	}
}
