package studentfiles

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

// maxFileBytes is the largest limit any file type sets today; each type's own
// limit is checked against the server's list.
const maxFileBytes = 50 << 20

// mediaTypes are the extensions the web student file page accepts.
var mediaTypes = map[string]string{
	".pdf":  "application/pdf",
	".doc":  "application/msword",
	".docx": "application/vnd.openxmlformats-officedocument.wordprocessingml.document",
	".txt":  "text/plain",
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
}

type document struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

var errStudentFile = clierr.New("INVALID_STUDENT_FILE", "Choose a readable .pdf, .doc, .docx, .txt, .png, .jpg or .jpeg file of at most 50 MiB.", 2)

func inspectDocument(path string) (document, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return document{}, errStudentFile
	}
	if _, ok := mediaTypes[strings.ToLower(filepath.Ext(absolute))]; !ok {
		return document{}, errStudentFile
	}
	f, err := os.Open(absolute)
	if err != nil {
		return document{}, errStudentFile
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 || st.Size() > maxFileBytes {
		return document{}, errStudentFile
	}
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return document{}, errStudentFile
	}
	return document{Path: absolute, Name: filepath.Base(absolute), Size: st.Size(), SHA256: hex.EncodeToString(h.Sum(nil))}, nil
}

// upload stores the file, then registers its key for the student. A failed
// storage call registers nothing, so the same plan may be confirmed again.
// A lost registration response is resolved by finding the stored key.
func (c client) upload(ctx context.Context, r request, in inspection) (any, error) {
	content, err := os.ReadFile(r.File.Path)
	if err != nil {
		return nil, stalePlan()
	}
	defer clear(content)
	if sum := sha256.Sum256(content); hex.EncodeToString(sum[:]) != r.File.SHA256 {
		return nil, stalePlan()
	}
	contentType := mediaTypes[strings.ToLower(filepath.Ext(r.File.Name))]
	stored, err := c.env.API.StoreFile(ctx, c.env.Origin, c.env.Token, folder, r.File.Name, contentType, content)
	if err != nil {
		return nil, err
	}
	body := maps.Clone(in.body)
	body["name"], body["s3Key"] = stored.FileName, stored.S3Key
	var created struct {
		ID string `json:"id"`
	}
	err = c.slow(ctx, api.Call{Method: http.MethodPost, Path: base + "/upload", Body: body}, &created)
	if err != nil && !errors.Is(err, api.ErrOutcomeUnknown) {
		return nil, err
	}
	rows, readErr := c.files(ctx, r.StudentID)
	if readErr != nil {
		return nil, api.ErrOutcomeUnknown
	}
	for _, row := range rows {
		if row.S3Key == stored.S3Key && (created.ID == "" || strings.EqualFold(row.ID, created.ID)) {
			return map[string]any{"submitted": true, "action": r.Action, "file": row}, nil
		}
	}
	return nil, api.ErrOutcomeUnknown
}
