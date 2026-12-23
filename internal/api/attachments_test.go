package api

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestUploadFileHappyPath(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "shot.png")
	if err := os.WriteFile(path, []byte("PNGDATA"), 0o644); err != nil {
		t.Fatal(err)
	}
	var gotMethod, gotPath, gotAuth string
	var fields map[string][]string
	var fileName, fileContent string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath, gotAuth = r.Method, r.URL.Path, r.Header.Get("Authorization")
		ct, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
		if ct != "multipart/form-data" {
			t.Errorf("Content-Type = %q", ct)
		}
		mr, err := r.MultipartReader()
		if err != nil {
			t.Fatal(err)
		}
		fields = map[string][]string{}
		for {
			p, err := mr.NextPart()
			if err != nil {
				break
			}
			if p.FormName() == "file" {
				_, params, _ := mime.ParseMediaType(p.Header.Get("Content-Disposition"))
				fileName = params["filename"]
				b, _ := io.ReadAll(p)
				fileContent = string(b)
			} else {
				b, _ := io.ReadAll(p)
				fields[p.FormName()] = append(fields[p.FormName()], string(b))
			}
		}
		_, _ = w.Write([]byte(`{"id":"a1","filename":"shot.png","content_type":"image/png","size_bytes":7,"markdown_url":"![shot](x)","width":10,"height":5}`))
	}, config.Config{Token: "tok", WorkspaceID: "ws-9"})

	att, err := c.UploadFile(context.Background(), path, UploadOptions{IssueID: "iss-1"})
	if err != nil {
		t.Fatalf("UploadFile() error: %v", err)
	}
	if att.ID != "a1" || att.Filename != "shot.png" || att.SizeBytes != 7 || att.Width == nil || *att.Width != 10 {
		t.Errorf("attachment = %+v", att)
	}
	if gotMethod != http.MethodPost || gotPath != "/api/upload-file" || gotAuth != "Bearer tok" {
		t.Errorf("request = %s %s auth %q", gotMethod, gotPath, gotAuth)
	}
	if fileName != "shot.png" || fileContent != "PNGDATA" || fields["issue_id"][0] != "iss-1" || len(fields) != 1 {
		t.Errorf("form file=%q content=%q fields=%v", fileName, fileContent, fields)
	}
}

func TestUploadFileNon2xx(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "big.bin")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusRequestEntityTooLarge)
		_, _ = w.Write([]byte(`{"error":"file too large"}`))
	}, config.Config{Token: "tok"})
	if _, err := c.UploadFile(context.Background(), path, UploadOptions{}); err == nil {
		t.Fatal("want error")
	} else if ae, ok := err.(*APIError); !ok || ae.StatusCode != 413 {
		t.Errorf("err = %T %v, want 413 APIError", err, err)
	}
}

func TestUploadFileOversizePrecheckNoRequest(t *testing.T) {
	called := false
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) { called = true }, config.Config{Token: "tok"})
	// A sparse file just over the limit: cheap, no 100 MiB of real I/O.
	path := filepath.Join(t.TempDir(), "huge.bin")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(MaxUploadSize + 1); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if _, err := c.UploadFile(context.Background(), path, UploadOptions{}); err == nil || !strings.Contains(err.Error(), "exceeds") {
		t.Fatalf("err = %v, want oversize", err)
	}
	if called {
		t.Error("oversize file must be rejected before any HTTP request")
	}
}

func TestDeleteAttachmentAndPostWithAttachments(t *testing.T) {
	var gotMethod, gotPath string
	var body map[string]any
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.EscapedPath()
		if r.Method == http.MethodPost {
			b, _ := readBody(r)
			_ = json.Unmarshal(b, &body)
			_, _ = w.Write([]byte(`{"id":"c9","body":"hi"}`))
		} else {
			w.WriteHeader(http.StatusNoContent)
		}
	}, config.Config{Token: "tok"})
	if err := c.DeleteAttachment(context.Background(), "a 1"); err != nil {
		t.Fatalf("DeleteAttachment: %v", err)
	}
	if gotMethod != http.MethodDelete || gotPath != "/api/attachments/a%201" {
		t.Errorf("delete = %s %s", gotMethod, gotPath)
	}
	cm, err := c.PostCommentWithAttachments(context.Background(), "1", "hi", []string{"a1", "a2"})
	if err != nil || cm.ID != "c9" {
		t.Fatalf("PostCommentWithAttachments = %+v %v", cm, err)
	}
	if gotPath != "/api/issues/1/comments" || body["content"] != "hi" || body["body"] != "hi" {
		t.Errorf("post path=%s body=%v", gotPath, body)
	}
	ids, ok := body["attachment_ids"].([]any)
	if !ok || len(ids) != 2 || ids[0] != "a1" || ids[1] != "a2" {
		t.Errorf("attachment_ids = %v", body["attachment_ids"])
	}
}

func TestAttachmentEndpoints(t *testing.T) {
	var gotPath string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		switch {
		case gotPath == "/api/attachments/a1":
			_, _ = w.Write([]byte(`{"id":"a1","filename":"a.png","content_type":"image/png","size_bytes":3}`))
		case gotPath == "/api/issues/iss-1/attachments":
			_, _ = w.Write([]byte(`{"attachments":[{"id":"a1","filename":"a.png"}]}`))
		case gotPath == "/api/attachments/a1/download":
			_, _ = w.Write([]byte("IMG"))
		case gotPath == "/api/attachments/a1/thumbnail":
			_, _ = w.Write([]byte("THUMB"))
		default:
			w.WriteHeader(404)
		}
	}, config.Config{Token: "tok"})
	if att, err := c.GetAttachment(context.Background(), "a1"); err != nil || att.Filename != "a.png" {
		t.Fatalf("GetAttachment = %+v %v", att, err)
	}
	if atts, err := c.ListAttachments(context.Background(), "iss-1"); err != nil || len(atts) != 1 {
		t.Fatalf("ListAttachments = %+v %v", atts, err)
	}
	if b, err := c.DownloadAttachment(context.Background(), Attachment{ID: "a1"}); err != nil || string(b) != "IMG" {
		t.Fatalf("DownloadAttachment = %q %v", b, err)
	}
	if b, err := c.DownloadThumbnail(context.Background(), Attachment{ID: "a1"}); err != nil || string(b) != "THUMB" {
		t.Fatalf("DownloadThumbnail = %q %v", b, err)
	}
}
