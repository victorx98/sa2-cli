package recommletters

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

// maxLetterBytes matches the default limit of the storage upload route.
const maxLetterBytes = 10 << 20

var letterTypes = map[string]string{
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

var errLetterFile = clierr.New("INVALID_RECOMM_LETTER_FILE", "Choose a readable .pdf, .doc or .docx file of at most 10 MiB.", 2)

func inspectDocument(path string) (document, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return document{}, errLetterFile
	}
	if _, ok := letterTypes[strings.ToLower(filepath.Ext(absolute))]; !ok {
		return document{}, errLetterFile
	}
	f, err := os.Open(absolute)
	if err != nil {
		return document{}, errLetterFile
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() || st.Size() == 0 || st.Size() > maxLetterBytes {
		return document{}, errLetterFile
	}
	h := sha256.New()
	if _, err = io.Copy(h, f); err != nil {
		return document{}, errLetterFile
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
	contentType := letterTypes[strings.ToLower(filepath.Ext(r.File.Name))]
	stored, err := c.env.API.StoreFile(ctx, c.env.Origin, c.env.Token, folder, r.File.Name, contentType, content)
	if err != nil {
		return nil, err
	}
	body := maps.Clone(in.body)
	body["fileName"], body["s3Key"] = stored.FileName, stored.S3Key
	var created struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	err = c.call(ctx, api.Call{Method: http.MethodPost, Path: base + "/upload", Body: body}, &created)
	if err != nil && !errors.Is(err, api.ErrOutcomeUnknown) {
		return nil, err
	}
	rows, readErr := c.letters(ctx, r.StudentID)
	if readErr != nil {
		return nil, api.ErrOutcomeUnknown
	}
	for _, row := range rows {
		if row.S3Key == stored.S3Key && (created.Data.ID == "" || strings.EqualFold(row.ID, created.Data.ID)) {
			return map[string]any{"submitted": true, "action": r.Action, "letter": row}, nil
		}
	}
	return nil, api.ErrOutcomeUnknown
}
