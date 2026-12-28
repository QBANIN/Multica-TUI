package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/QBANIN/multicatui/internal/version"
)

// MaxUploadSize is the server limit for one uploaded file (100 MiB, 413
// above it — upstream file_upload_limits.go). The client pre-checks it
// before sending so an oversize file never leaves the terminal.
const MaxUploadSize = 100 << 20

// Attachment is one upload as returned by POST /api/upload-file. Only the
// fields the composer and (M7.4) the preview need are decoded.
type Attachment struct {
	ID           string `json:"id"`
	Filename     string `json:"filename"`
	ContentType  string `json:"content_type"`
	SizeBytes    int64  `json:"size_bytes"`
	MarkdownURL  string `json:"markdown_url"`
	DownloadURL  string `json:"download_url"`
	ThumbnailURL string `json:"thumbnail_url"`
	Width        *int   `json:"width"`
	CreatedAt    string `json:"created_at"`
	Height       *int   `json:"height"`
}

// UploadOptions carries the server-side bindings known at upload time.
// Empty fields are omitted from the multipart form.
type UploadOptions struct {
	IssueID       string
	CommentID     string
	ChatSessionID string
	TaskID        string
}

// UploadFile uploads path with the multipart field "file" plus any set
// UploadOptions bindings, and decodes the AttachmentResponse (bare or
// wrapped in an "attachment" envelope). A file larger than MaxUploadSize
// is rejected before any request is made.
func (c *Client) UploadFile(ctx context.Context, path string, opts UploadOptions) (Attachment, error) {
	info, err := os.Stat(path)
	if err != nil {
		return Attachment{}, fmt.Errorf("stat upload %q: %w", path, err)
	}
	if info.IsDir() {
		return Attachment{}, fmt.Errorf("upload %q: is a directory", path)
	}
	if info.Size() > MaxUploadSize {
		return Attachment{}, fmt.Errorf("upload %q: %d bytes exceeds %d byte limit", path, info.Size(), MaxUploadSize)
	}
	f, err := os.Open(path)
	if err != nil {
		return Attachment{}, fmt.Errorf("open upload %q: %w", path, err)
	}
	defer f.Close()

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	for _, field := range [][2]string{
		{"issue_id", opts.IssueID}, {"comment_id", opts.CommentID},
		{"chat_session_id", opts.ChatSessionID}, {"task_id", opts.TaskID},
	} {
		if field[1] != "" {
			if err := mw.WriteField(field[0], field[1]); err != nil {
				return Attachment{}, fmt.Errorf("write field %s: %w", field[0], err)
			}
		}
	}
	part, err := mw.CreateFormFile("file", filepath.Base(path))
	if err != nil {
		return Attachment{}, fmt.Errorf("create file part: %w", err)
	}
	if _, err := io.Copy(part, f); err != nil {
		return Attachment{}, fmt.Errorf("copy upload %q: %w", path, err)
	}
	if err := mw.Close(); err != nil {
		return Attachment{}, fmt.Errorf("close multipart: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/upload-file", &body)
	if err != nil {
		return Attachment{}, fmt.Errorf("build upload request: %w", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	c.setHeaders(req)
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return Attachment{}, fmt.Errorf("POST /api/upload-file: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return Attachment{}, fmt.Errorf("read upload response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Attachment{}, &APIError{StatusCode: resp.StatusCode, Message: decodeErrorMessage(raw), Body: string(raw), IsTaskToken: strings.HasPrefix(c.Token, TaskTokenPrefix)}
	}
	var att Attachment
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		var env struct {
			Attachment *Attachment `json:"attachment"`
		}
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Attachment != nil {
			return *env.Attachment, nil
		}
	}
	if err := json.Unmarshal(raw, &att); err != nil {
		return Attachment{}, fmt.Errorf("decode /api/upload-file response: %w", err)
	}
	return att, nil
}

// DeleteAttachment removes an uploaded attachment (e.g. after cancelling
// a composer whose uploads already landed).
func (c *Client) DeleteAttachment(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/attachments/"+url.PathEscape(id), nil)
}

// setHeaders applies the same auth/workspace/client headers as do().
func (c *Client) setHeaders(req *http.Request) {
	req.Header.Set("Accept", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	if c.WorkspaceID != "" {
		req.Header.Set("X-Workspace-ID", c.WorkspaceID)
	}
	req.Header.Set("X-Client-Version", version.Version)
	req.Header.Set("X-Client-Platform", "cli")
	req.Header.Set("X-Client-OS", runtime.GOOS)
}

// PostCommentWithAttachments posts a comment carrying uploaded
// attachment IDs, in chip order. With no IDs it is exactly PostComment.
func (c *Client) PostCommentWithAttachments(ctx context.Context, issueID, body string, attachmentIDs []string) (Comment, error) {
	if len(attachmentIDs) == 0 {
		return c.PostComment(ctx, issueID, body)
	}
	path := "/api/issues/" + url.PathEscape(issueID) + "/comments"
	payload := map[string]any{"body": body, "content": body}
	payload["attachment_ids"] = attachmentIDs
	var raw json.RawMessage
	if err := c.PostJSON(ctx, path, payload, &raw); err != nil {
		return Comment{}, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) > 0 && trimmed[0] == '{' {
		var env struct {
			Comment *Comment `json:"comment"`
		}
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Comment != nil {
			return *env.Comment, nil
		}
	}
	var cm Comment
	if err := json.Unmarshal(raw, &cm); err != nil {
		return Comment{}, fmt.Errorf("decode post comment response: %w", err)
	}
	return cm, nil
}

// GetAttachment fetches metadata for one attachment (M7.4). Tolerates a
// bare Attachment or an {"attachment": …} envelope.
func (c *Client) GetAttachment(ctx context.Context, id string) (Attachment, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/attachments/"+url.PathEscape(id), &raw); err != nil {
		return Attachment{}, err
	}
	if trimmed := bytes.TrimSpace(raw); len(trimmed) > 0 && trimmed[0] == '{' {
		var env struct {
			Attachment *Attachment `json:"attachment"`
		}
		if err := json.Unmarshal(trimmed, &env); err == nil && env.Attachment != nil {
			return *env.Attachment, nil
		}
	}
	var att Attachment
	if err := json.Unmarshal(raw, &att); err != nil {
		return Attachment{}, fmt.Errorf("decode /api/attachments/%s response: %w", id, err)
	}
	return att, nil
}

// ListAttachments fetches the attachments bound to an issue (M7.4).
// Tolerates a bare array or an {"attachments": …} envelope.
func (c *Client) ListAttachments(ctx context.Context, issueID string) ([]Attachment, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/issues/"+url.PathEscape(issueID)+"/attachments", &raw); err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return []Attachment{}, nil
	}
	if trimmed[0] == '[' {
		var atts []Attachment
		if err := json.Unmarshal(trimmed, &atts); err != nil {
			return nil, fmt.Errorf("decode attachments response: %w", err)
		}
		if atts == nil {
			return []Attachment{}, nil
		}
		return atts, nil
	}
	var env struct {
		Attachments []Attachment `json:"attachments"`
	}
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return nil, fmt.Errorf("decode attachments response: %w", err)
	}
	if env.Attachments == nil {
		return []Attachment{}, nil
	}
	return env.Attachments, nil
}

// DownloadAttachment returns the raw bytes of att, via its DownloadURL
// when set (resolved against BaseURL) else /api/attachments/{id}/download.
func (c *Client) DownloadAttachment(ctx context.Context, att Attachment) ([]byte, error) {
	return c.downloadURL(ctx, att.DownloadURL, "/api/attachments/"+url.PathEscape(att.ID)+"/download", att.ID)
}

// DownloadThumbnail returns the raw bytes of att's thumbnail, via its
// ThumbnailURL when set else /api/attachments/{id}/thumbnail.
func (c *Client) DownloadThumbnail(ctx context.Context, att Attachment) ([]byte, error) {
	return c.downloadURL(ctx, att.ThumbnailURL, "/api/attachments/"+url.PathEscape(att.ID)+"/thumbnail", att.ID)
}

func (c *Client) downloadURL(ctx context.Context, rawURL, fallback, id string) ([]byte, error) {
	u := rawURL
	if u == "" {
		u = c.BaseURL + fallback
	} else if !strings.Contains(u, "://") {
		u = strings.TrimRight(c.BaseURL, "/") + "/" + strings.TrimLeft(u, "/")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, fmt.Errorf("build download request %s: %w", u, err)
	}
	c.setHeaders(req)
	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("GET %s: %w", u, err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read download %s: %w", u, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &APIError{StatusCode: resp.StatusCode, Message: decodeErrorMessage(raw), Body: string(raw), IsTaskToken: strings.HasPrefix(c.Token, TaskTokenPrefix)}
	}
	_ = id
	return raw, nil
}

// IsImage reports whether att's content type is a decodable image.
func (a Attachment) IsImage() bool {
	switch strings.ToLower(strings.SplitN(a.ContentType, ";", 2)[0]) {
	case "image/png", "image/jpeg", "image/gif":
		return true
	}
	return false
}

// IsHTML reports whether att is an HTML document (text/html or
// application/xhtml+xml), rendered as stripped text in preview.
func (a Attachment) IsHTML() bool {
	switch strings.ToLower(strings.SplitN(a.ContentType, ";", 2)[0]) {
	case "text/html", "application/xhtml+xml":
		return true
	}
	return false
}

// IsText reports whether att's content type is text.
func (a Attachment) IsText() bool {
	return strings.HasPrefix(strings.ToLower(strings.SplitN(a.ContentType, ";", 2)[0]), "text/")
}
