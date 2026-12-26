package api

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestExtrasEndpoints(t *testing.T) {
	var got []string
	h := func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.URL.Path == "/api/issues/1/read":
			w.WriteHeader(204)
		case r.URL.Path == "/api/issues/1/subscribe":
			w.WriteHeader(204)
		case r.URL.Path == "/api/issues/1/reactions" && r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`[{"id":"r1","issue_id":"1","emoji":"👍","actor_id":"u1"}]`))
		case r.URL.Path == "/api/issues/1/reactions" && r.Method == http.MethodPost:
			_, _ = w.Write([]byte(`{"id":"r2","issue_id":"1","emoji":"👍"}`))
		case r.URL.Path == "/api/issue-views":
			_, _ = w.Write([]byte(`[{"id":"v1","name":"Mine","scope_type":"all"}]`))
		case r.URL.Path == "/api/issue-workflows":
			_, _ = w.Write([]byte(`{"workflows":[{"id":"w1","name":"Default","is_default":true,"steps":[{"status_key":"todo","handler":{"type":"none"}}]}]}`))
		default:
			w.WriteHeader(204)
		}
	}
	c := newTestClient(t, h, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()
	if err := c.MarkIssueRead(ctx, "1"); err != nil {
		t.Fatal(err)
	}
	if err := c.SubscribeToIssue(ctx, "1"); err != nil {
		t.Fatal(err)
	}
	reactions, err := c.ListIssueReactions(ctx, "1")
	if err != nil || len(reactions) != 1 || reactions[0].Emoji != "👍" {
		t.Fatalf("reactions=%v err=%v", reactions, err)
	}
	if _, err := c.AddIssueReaction(ctx, "1", "👍"); err != nil {
		t.Fatal(err)
	}
	views, err := c.ListIssueViews(ctx, "all")
	if err != nil || len(views) != 1 || views[0].Name != "Mine" {
		t.Fatalf("views=%v err=%v", views, err)
	}
	wfs, err := c.ListIssueWorkflows(ctx)
	if err != nil || len(wfs) != 1 || wfs[0].Name != "Default" || len(wfs[0].Steps) != 1 {
		t.Fatalf("workflows=%v err=%v", wfs, err)
	}
	if !strings.Contains(strings.Join(got, " "), "POST /api/issues/1/read") {
		t.Fatalf("calls=%v", got)
	}
}

func TestExportIssuesCSV(t *testing.T) {
	aid := "u1"
	csv := ExportIssuesCSV([]Issue{{ID: "1", Identifier: "PRIV-1", Title: `A, "B"`, Status: "todo", Priority: "high", AssigneeID: &aid}})
	if !strings.Contains(csv, `PRIV-1,"A, ""B"""`) {
		t.Fatalf("csv:\n%s", csv)
	}
	if strings.Count(csv, "\n") != 2 {
		t.Fatalf("csv lines:\n%s", csv)
	}
}

func TestImportSquadGitHub(t *testing.T) {
	var bodies []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/issues" {
			b, _ := readBody(r)
			bodies = append(bodies, string(b))
			_, _ = w.Write([]byte(`{"id":"i1","title":"Import squad: Team"}`))
			return
		}
		t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	iss, err := c.ImportSquad(context.Background(), ImportSquadRequest{GitHubURL: "https://github.com/x/y", SquadName: "Team", AssigneeID: "a1"})
	if err != nil || iss.ID != "i1" {
		t.Fatalf("import: %+v %v", iss, err)
	}
	if len(bodies) != 1 || !strings.Contains(bodies[0], `"attachment_ids"`) == false && !strings.Contains(bodies[0], "Import squad: Team") {
		t.Fatalf("body: %s", bodies)
	}
	if !strings.Contains(bodies[0], "Import squad: Team") || !strings.Contains(bodies[0], "github.com/x/y") {
		t.Fatalf("body: %s", bodies)
	}
}

func TestImportSquadLocal(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "team.squad")
	if err := os.WriteFile(f, []byte("zip"), 0o600); err != nil {
		t.Fatal(err)
	}
	var uploads, issues int
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/upload-file":
			uploads++
			_, _ = w.Write([]byte(`{"id":"att1","filename":"team.squad"}`))
		case "/api/issues":
			issues++
			b, _ := readBody(r)
			if !strings.Contains(string(b), "att1") {
				t.Errorf("issue missing attachment id: %s", b)
			}
			_, _ = w.Write([]byte(`{"id":"i2"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	if _, err := c.ImportSquad(context.Background(), ImportSquadRequest{FilePath: f, AssigneeID: "a1"}); err != nil {
		t.Fatalf("import local: %v", err)
	}
	if uploads != 1 || issues != 1 {
		t.Fatalf("uploads=%d issues=%d", uploads, issues)
	}
}
