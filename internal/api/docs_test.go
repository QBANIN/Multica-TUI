package api

import (
	"context"
	"net/http"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestListDocsEnvelopeAndBare(t *testing.T) {
	var gotPath, gotQuery string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotPath, gotQuery = r.URL.Path, r.URL.RawQuery
		_, _ = w.Write([]byte(`{"docs":[{"id":"d1","title":"Runbook","content":"# Hi","updated_at":"2026-12-01T00:00:00Z"}]}`))
	}, config.Config{Token: "tok", WorkspaceID: "ws-9"})
	docs, err := c.ListDocs(context.Background(), 5)
	if err != nil || len(docs) != 1 || docs[0].Title != "Runbook" {
		t.Fatalf("ListDocs() = %+v, err %v", docs, err)
	}
	if gotPath != "/api/docs" || gotQuery != "limit=5&workspace_id=ws-9" {
		t.Errorf("request = %s?%s", gotPath, gotQuery)
	}
	c2 := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`[{"id":"d2","title":"Bare"}]`))
	}, config.Config{Token: "tok"})
	docs, err = c2.ListDocs(context.Background(), 0)
	if err != nil || len(docs) != 1 || docs[0].ID != "d2" {
		t.Errorf("bare ListDocs() = %+v, err %v", docs, err)
	}
}

func TestGetDocEnvelopeAndBare(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/docs/d1" {
			t.Errorf("path = %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"doc":{"id":"d1","title":"Runbook","content":"body"}}`))
	}, config.Config{Token: "tok"})
	d, err := c.GetDoc(context.Background(), "d1")
	if err != nil || d.Content != "body" {
		t.Fatalf("GetDoc() = %+v, err %v", d, err)
	}
	c2 := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"d2","title":"Bare","content":"x"}`))
	}, config.Config{Token: "tok"})
	d, err = c2.GetDoc(context.Background(), "d2")
	if err != nil || d.Title != "Bare" {
		t.Errorf("bare GetDoc() = %+v, err %v", d, err)
	}
}

func TestListDocsError(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"unauthorized"}`))
	}, config.Config{Token: "tok"})
	if _, err := c.ListDocs(context.Background(), 0); !IsUnauthorized(err) {
		t.Errorf("err = %v, want 401", err)
	}
}
