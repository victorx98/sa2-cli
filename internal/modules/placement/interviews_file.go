package placement

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/victorx98/sa2-cli/internal/platform/api"
	"github.com/victorx98/sa2-cli/internal/platform/clierr"
)

// maxInterviewFile matches the default limit of the storage upload route.
const maxInterviewFile = 10 << 20

// interviewMedia maps an extension to its media type and SA2 attachment type.
var interviewMedia = map[string][2]string{
	".png":  {"image/png", "screenshot"},
	".jpg":  {"image/jpeg", "screenshot"},
	".jpeg": {"image/jpeg", "screenshot"},
	".gif":  {"image/gif", "screenshot"},
	".webp": {"image/webp", "screenshot"},
	".pdf":  {"application/pdf", "document"},
	".doc":  {"application/msword", "document"},
	".docx": {"application/vnd.openxmlformats-officedocument.wordprocessingml.document", "document"},
}

type interviewFile struct {
	Path   string `json:"path"`
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

var errInterviewFile = clierr.New("INVALID_INTERVIEW_ATTACHMENT",
	"Choose a readable .png, .jpg, .jpeg, .gif, .webp, .pdf, .doc or .docx file of at most 10 MiB.", 2)

func readInterviewFile(path string) (interviewFile, []byte, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return interviewFile{}, nil, errInterviewFile
	}
	name := filepath.Base(absolute)
	if _, ok := interviewMedia[strings.ToLower(filepath.Ext(name))]; !ok || len([]rune(name)) > 255 {
		return interviewFile{}, nil, errInterviewFile
	}
	file, err := os.Open(absolute)
	if err != nil {
		return interviewFile{}, nil, errInterviewFile
	}
	defer file.Close()
	if info, err := file.Stat(); err != nil || !info.Mode().IsRegular() {
		return interviewFile{}, nil, errInterviewFile
	}
	content, err := io.ReadAll(io.LimitReader(file, maxInterviewFile+1))
	if err != nil || len(content) == 0 || len(content) > maxInterviewFile {
		return interviewFile{}, nil, errInterviewFile
	}
	sum := sha256.Sum256(content)
	return interviewFile{Path: absolute, Name: name, Size: int64(len(content)), SHA256: hex.EncodeToString(sum[:])}, content, nil
}

func (r interviewRequest) hasAttachment() bool { return r.File != nil || r.AttachmentURL != "" }

func (r interviewRequest) attachmentView() any {
	switch {
	case r.File != nil:
		return map[string]any{"file": r.File.Name, "size": r.File.Size}
	case r.AttachmentURL != "":
		return map[string]any{"url": r.AttachmentURL}
	}
	return nil
}

// attach uploads the evidence under the application and adds it to the body.
// It returns the stored key so that a rejected write can remove the upload.
func (c client) attach(ctx context.Context, r interviewRequest, body map[string]any) (string, error) {
	if r.AttachmentURL != "" {
		body["attachmentUrl"], body["attachmentType"] = r.AttachmentURL, "external_url"
		return "", nil
	}
	if r.File == nil {
		return "", nil
	}
	current, content, err := readInterviewFile(r.File.Path)
	defer clear(content)
	if err != nil || current != *r.File {
		return "", staleInterview()
	}
	media := interviewMedia[strings.ToLower(filepath.Ext(current.Name))]
	stored, err := c.API.StoreFile(ctx, c.Origin, c.Token, "interview-registrations/"+r.id(), current.Name, media[0], content)
	if err != nil {
		return "", err
	}
	body["attachmentUrl"], body["attachmentType"], body["attachmentFileName"] = stored.S3Key, media[1], clip(stored.FileName, 255)
	return stored.S3Key, nil
}

// discard removes an upload that no registration refers to. A failure only
// leaves an unused object behind.
func (c client) discard(ctx context.Context, id, key string) {
	_ = c.API.Call(ctx, c.Origin, c.Token, api.Call{Method: http.MethodDelete, Path: interviewWrite + "/" + id + "/upload",
		Query: url.Values{"key": {key}}, Safety: api.SafeWrite, MissingRoute: notDeployed}, nil)
}
