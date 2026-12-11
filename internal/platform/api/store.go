package api

import (
	"bytes"
	"context"
	"errors"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"time"
)

// StoredFile is the object that POST /api/files/upload created.
type StoredFile struct {
	S3Key    string `json:"s3Key"`
	FileName string `json:"fileName"`
}

const storeTimeout = 2 * time.Minute

// StoreFile puts one file in storage under folder through the generic upload
// route. Nothing refers to the object until a business route registers its
// key, so a failed or repeated call leaves at most an unused object and the
// caller may retry.
func (c Client) StoreFile(ctx context.Context, origin string, access []byte, folder, name, contentType string, content []byte) (StoredFile, error) {
	if folder == "" || strings.ContainsAny(folder, "\\?#") || name == "" || len(content) == 0 {
		return StoredFile{}, ErrInvalidRequest
	}
	var form bytes.Buffer
	writer := multipart.NewWriter(&form)
	err := writer.WriteField("folder", folder)
	if err == nil {
		header := textproto.MIMEHeader{}
		escape := strings.NewReplacer("\\", "\\\\", `"`, "\\\"", "\r", "", "\n", "")
		header.Set("Content-Disposition", `form-data; name="file"; filename="`+escape.Replace(name)+`"`)
		header.Set("Content-Type", contentType)
		var part interface{ Write([]byte) (int, error) }
		if part, err = writer.CreatePart(header); err == nil {
			_, err = part.Write(content)
		}
	}
	if err == nil {
		err = writer.Close()
	}
	if err != nil {
		return StoredFile{}, ErrInvalidRequest
	}
	ctx, cancel := context.WithTimeout(ctx, storeTimeout)
	defer cancel()
	var result struct {
		Data StoredFile `json:"data"`
	}
	transfer := Client{HTTP: c.TransferHTTP()}
	err = transfer.Call(ctx, origin, access, Call{
		Method: http.MethodPost, Path: "/api/files/upload", RawBody: &form, Safety: SafeWrite,
		Headers: map[string]string{"Content-Type": writer.FormDataContentType()},
	}, &result)
	if errors.Is(err, context.DeadlineExceeded) {
		return StoredFile{}, ErrUnavailable
	}
	if err != nil {
		return StoredFile{}, err
	}
	key := result.Data.S3Key
	if !strings.HasPrefix(key, strings.TrimSuffix(folder, "/")+"/") || strings.Contains(key, "..") {
		return StoredFile{}, ErrInvalidResponse
	}
	if strings.TrimSpace(result.Data.FileName) == "" {
		result.Data.FileName = name
	}
	return result.Data, nil
}
