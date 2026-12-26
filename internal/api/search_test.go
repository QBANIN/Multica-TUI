package api

import (
	"context"
	"net/http"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestSearchEndpoints(t *testing.T) {
	var got []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.URL.Path+"?"+r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/issues/search":
			_, _ = w.Write([]byte(`{"issues":[{"id":"i1","identifier":"PRIV-1","title":"Hit","status":"todo","match_source":"title","matched_snippet":"Hit"}]}`))
		case "/api/projects/search":
			_, _ = w.Write([]byte(`{"projects":[{"id":"p1","title":"Proj","status":"planned","match_source":"title"}]}`))
		case "/api/docs/search":
			_, _ = w.Write([]byte(`{"docs":[{"id":"d1","title":"Doc","match_source":"content","matched_snippet":"excerpt"}]}`))
		default:
			t.Errorf("unexpected %s", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()

	issues, projects, docs, err := c.SearchAll(ctx, "hit", 5)
	if err != nil {
		t.Fatalf("SearchAll err=%v", err)
	}
	if len(issues) != 1 || issues[0].Identifier != "PRIV-1" || issues[0].MatchSource != "title" {
		t.Fatalf("issues = %+v", issues)
	}
	if len(projects) != 1 || projects[0].Title != "Proj" {
		t.Fatalf("projects = %+v", projects)
	}
	if len(docs) != 1 || docs[0].Title != "Doc" || docs[0].MatchedSnippet == nil || *docs[0].MatchedSnippet != "excerpt" {
		t.Fatalf("docs = %+v", docs)
	}
	if len(got) != 3 || got[0] != "/api/issues/search?q=hit&limit=5" ||
		got[1] != "/api/projects/search?q=hit&limit=5&include_archived=true" ||
		got[2] != "/api/docs/search?q=hit&limit=5" {
		t.Fatalf("queries = %v", got)
	}
	// Empty envelope decodes to empty slices, not nil.
	if d, err := c.SearchDocs(ctx, "zzz", 0); err != nil || len(d) != 1 {
		t.Fatalf("SearchDocs = %v %v", d, err)
	}
}
