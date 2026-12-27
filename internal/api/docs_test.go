package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestDocsEndpoints(t *testing.T) {
	var got []string
	str := func(s string) *string { return &s }
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/docs":
			_, _ = w.Write([]byte(`{"folders":[{"id":"f1","title":"Guides","parent_id":null}],"docs":[{"id":"d1","folder_id":"f1","title":"Runbook","revision":3,"version_count":2}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/docs/d1":
			_, _ = w.Write([]byte(`{"id":"d1","title":"Runbook","revision":3,"content":"# Hi"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/docs":
			_, _ = w.Write([]byte(`{"id":"d2","title":"New","content":"x"}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/docs/d1":
			_, _ = w.Write([]byte(`{"id":"d1","title":"Edited","revision":4,"content":"y"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/docs/d1/move":
			_, _ = w.Write([]byte(`{"id":"d1","title":"Runbook","folder_id":null}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/docs/d1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/api/docs/d1/comments":
			_, _ = w.Write([]byte(`{"comments":[{"id":"c1","doc_id":"d1","content":"nice","resolved_at":null}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/docs/d1/comments":
			_, _ = w.Write([]byte(`{"id":"c2","doc_id":"d1","content":"added"}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/c1/resolve"):
			_, _ = w.Write([]byte(`{"id":"c1","doc_id":"d1","content":"nice","resolved_at":"2026-12-26T00:00:00Z"}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/c1/reopen"):
			_, _ = w.Write([]byte(`{"id":"c1","doc_id":"d1","content":"nice","resolved_at":null}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/docs/d1/comments/c1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/api/docs/d1/versions":
			_, _ = w.Write([]byte(`{"versions":[{"doc_id":"d1","number":1,"title":"Runbook","action":"create"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/docs/d1/versions/1":
			_, _ = w.Write([]byte(`{"doc_id":"d1","number":1,"title":"Runbook","action":"create","content":"old"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/doc-folders":
			_, _ = w.Write([]byte(`{"id":"f2","title":"New folder"}`))
		case r.Method == http.MethodPatch && r.URL.Path == "/api/doc-folders/f1":
			_, _ = w.Write([]byte(`{"id":"f1","title":"Renamed"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/doc-folders/f1/move":
			_, _ = w.Write([]byte(`{"id":"f1","title":"Guides","parent_id":"f2"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/doc-folders/f1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/api/docs/reorder":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()

	tree, err := c.ListDocTree(ctx)
	if err != nil || len(tree.Folders) != 1 || len(tree.Docs) != 1 || tree.Docs[0].Revision != 3 {
		t.Fatalf("ListDocTree = %+v err=%v", tree, err)
	}
	d, err := c.GetDoc(ctx, "d1")
	if err != nil || d.Content != "# Hi" {
		t.Fatalf("GetDoc = %+v err=%v", d, err)
	}
	if _, err := c.CreateDoc(ctx, CreateDocRequest{Title: "New", FolderID: str("f1")}); err != nil {
		t.Fatal(err)
	}
	d, err = c.UpdateDoc(ctx, "d1", UpdateDocRequest{BaseRevision: 3, Title: str("Edited")})
	if err != nil || d.Revision != 4 {
		t.Fatalf("UpdateDoc = %+v err=%v", d, err)
	}
	if _, err := c.MoveDoc(ctx, "d1", nil); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteDoc(ctx, "d1"); err != nil {
		t.Fatal(err)
	}
	cs, err := c.ListDocComments(ctx, "d1")
	if err != nil || len(cs) != 1 || cs[0].Resolved() {
		t.Fatalf("ListDocComments = %+v err=%v", cs, err)
	}
	if _, err := c.CreateDocComment(ctx, "d1", CreateDocCommentRequest{Content: "added"}); err != nil {
		t.Fatal(err)
	}
	if cm, err := c.SetDocCommentResolved(ctx, "d1", "c1", true); err != nil || !cm.Resolved() {
		t.Fatalf("resolve = %+v err=%v", cm, err)
	}
	if cm, err := c.SetDocCommentResolved(ctx, "d1", "c1", false); err != nil || cm.Resolved() {
		t.Fatalf("reopen = %+v err=%v", cm, err)
	}
	if err := c.DeleteDocComment(ctx, "d1", "c1"); err != nil {
		t.Fatal(err)
	}
	vs, err := c.ListDocVersions(ctx, "d1")
	if err != nil || len(vs) != 1 || vs[0].Number != 1 {
		t.Fatalf("ListDocVersions = %+v err=%v", vs, err)
	}
	if v, err := c.GetDocVersion(ctx, "d1", 1); err != nil || v.Content != "old" {
		t.Fatalf("GetDocVersion = %+v err=%v", v, err)
	}
	if _, err := c.CreateDocFolder(ctx, CreateDocFolderRequest{Title: "New folder", ParentID: str("f1")}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.RenameDocFolder(ctx, "f1", "Renamed"); err != nil {
		t.Fatal(err)
	}
	if _, err := c.MoveDocFolder(ctx, "f1", str("f2")); err != nil {
		t.Fatal(err)
	}
	if err := c.DeleteDocFolder(ctx, "f1"); err != nil {
		t.Fatal(err)
	}
	if err := c.ReorderDocTree(ctx, ReorderDocTreeRequest{Kind: "doc", ParentID: nil, OrderedIDs: []string{"d1", "d2"}}); err != nil {
		t.Fatal(err)
	}
	// Collection-scoped calls carry workspace_id (ws-1); by-id calls must not.
	for _, want := range []string{"GET /api/docs?workspace_id=ws-1", "POST /api/docs?workspace_id=ws-1", "POST /api/doc-folders?workspace_id=ws-1", "POST /api/docs/reorder?workspace_id=ws-1", "POST /api/docs/d1/move", "POST /api/docs/d1/comments/c1/resolve", "POST /api/doc-folders/f1/move"} {
		found := false
		for _, g := range got {
			if g == want {
				found = true
			}
		}
		if !found {
			t.Errorf("missing call %q in %v", want, got)
		}
	}
	// Assert no by-id call gained the param.
	for _, g := range got {
		if strings.Contains(g, "/d1") || strings.Contains(g, "/f1") {
			if strings.Contains(g, "workspace_id") {
				t.Errorf("by-id call %q unexpectedly carries workspace_id", g)
			}
		}
	}
}

func TestDocsCollectionNoWorkspace(t *testing.T) {
	var queries []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		queries = append(queries, r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/docs":
			_, _ = w.Write([]byte(`{"folders":[],"docs":[]}`))
		case "/api/doc-folders":
			_, _ = w.Write([]byte(`{"id":"f1","title":"F"}`))
		case "/api/docs/reorder":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok"})
	ctx := context.Background()
	if _, err := c.ListDocTree(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateDoc(ctx, CreateDocRequest{Title: "New"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.CreateDocFolder(ctx, CreateDocFolderRequest{Title: "F"}); err != nil {
		t.Fatal(err)
	}
	if err := c.ReorderDocTree(ctx, ReorderDocTreeRequest{Kind: "doc", OrderedIDs: []string{"d1"}}); err != nil {
		t.Fatal(err)
	}
	for _, q := range queries {
		if strings.Contains(q, "workspace_id") {
			t.Errorf("query %q unexpectedly carries workspace_id with no workspace configured", q)
		}
	}
}

func TestDocsWorkspaceIDEscaped(t *testing.T) {
	var got string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = r.URL.RawQuery
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"folders":[],"docs":[]}`))
	}, config.Config{Token: "tok", WorkspaceID: "ws 1&2"})
	if _, err := c.ListDocTree(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got != "workspace_id=ws+1%262" {
		t.Errorf("RawQuery = %q, want workspace_id=ws+1%%262", got)
	}
}
