package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
	"github.com/QBANIN/multicatui/internal/config"
)

// runCLI executes a fresh root command against an httptest server and
// returns captured stdout and the Execute error (non-nil => exit 1 in main).
func runCLI(t *testing.T, handler http.HandlerFunc, args ...string) (string, error) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	factory := func(config.Flags) (*api.Client, error) {
		return api.New(config.Config{ServerURL: srv.URL, Token: "tok", WorkspaceID: "ws-9"})
	}
	cmd := newRootCmdWithFactory(factory)
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), err
}

func staticJSON(body string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}
}

func TestIssuesListTextAndJSON(t *testing.T) {
	body := `{"issues":[{"id":"1","identifier":"PRIV-1","title":"First","status":"in_progress","priority":"high"},{"id":"2","identifier":"PRIV-2","title":"Second","status":"todo","priority":"low"}]}`
	out, err := runCLI(t, staticJSON(body), "issues", "list")
	if err != nil || !strings.Contains(out, "PRIV-1") || !strings.Contains(out, "First") {
		t.Fatalf("text list out=%q err=%v", out, err)
	}
	out, err = runCLI(t, staticJSON(body), "issues", "list", "--status", "todo", "--output", "json")
	if err != nil {
		t.Fatalf("json list err=%v out=%s", err, out)
	}
	var got []api.Issue
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got) != 1 || got[0].Identifier != "PRIV-2" {
		t.Fatalf("json list = %+v err=%v out=%s", got, err, out)
	}
}

func TestIssuesGetAndError(t *testing.T) {
	out, err := runCLI(t, staticJSON(`{"id":"9","identifier":"PRIV-9","title":"Nine","status":"todo"}`), "issues", "get", "9")
	if err != nil || !strings.Contains(out, "PRIV-9") {
		t.Fatalf("get out=%q err=%v", out, err)
	}
	_, err = runCLI(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"error":"not found"}`))
	}, "issues", "get", "nope")
	if err == nil {
		t.Error("get on 404 should error (non-zero exit)")
	}
	if _, err := runCLI(t, staticJSON(`{}`), "issues", "list", "--output", "yaml"); err == nil {
		t.Error("invalid --output should error")
	}
}

func TestIssuesCreateSendsBody(t *testing.T) {
	var gotBody string
	out, err := runCLI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/issues" {
			t.Errorf("request = %s %s", r.Method, r.URL.Path)
		}
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		_, _ = w.Write([]byte(`{"issue":{"id":"9","identifier":"PRIV-9","title":"New","status":"todo","priority":"high"}}`))
	}, "issues", "create", "--title", "New", "--priority", "high", "--output", "json")
	if err != nil || !strings.Contains(out, `"identifier": "PRIV-9"`) {
		t.Fatalf("create out=%q err=%v", out, err)
	}
	if !strings.Contains(gotBody, `"title":"New"`) || !strings.Contains(gotBody, `"priority":"high"`) {
		t.Errorf("create body = %s", gotBody)
	}
	if _, err := runCLI(t, staticJSON(`{}`), "issues", "create"); err == nil {
		t.Error("create without --title should error")
	}
}

func TestIssuesUpdateStatusPreservesCurrentAndTitle(t *testing.T) {
	var methods, bodies []string
	h := func(w http.ResponseWriter, r *http.Request) {
		methods = append(methods, r.Method+" "+r.URL.Path)
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		switch r.Method {
		case http.MethodGet:
			_, _ = w.Write([]byte(`{"id":"9","identifier":"PRIV-9","title":"Old","status":"todo","priority":"low"}`))
		case http.MethodPut:
			_, _ = w.Write([]byte(`{"id":"9","identifier":"PRIV-9","title":"Old","status":"done","priority":"low"}`))
		}
	}
	out, err := runCLI(t, h, "issues", "update", "9", "--status", "done")
	if err != nil || !strings.Contains(out, "done") {
		t.Fatalf("update out=%q err=%v", out, err)
	}
	if len(methods) != 2 || methods[1] != "PUT /api/issues/9" || !strings.Contains(bodies[1], `"priority":"low"`) {
		t.Errorf("update calls = %v bodies=%v, want GET then PUT preserving priority", methods, bodies)
	}
	// Title-only update uses UpdateIssueFields (PUT with title only).
	methods, bodies = nil, nil
	if _, err := runCLI(t, h, "issues", "update", "9", "--title", "Renamed"); err != nil {
		t.Fatalf("title update err=%v", err)
	}
	if !strings.Contains(bodies[1], `"title":"Renamed"`) || strings.Contains(bodies[1], `"status"`) {
		t.Errorf("title-only body = %s", bodies[1])
	}
	if _, err := runCLI(t, h, "issues", "update", "9"); err == nil {
		t.Error("update with no fields should error")
	}
}

func TestProjectsListGetCreate(t *testing.T) {
	var gotBody string
	h := func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/projects":
			if !strings.Contains(r.URL.RawQuery, "include_archived=true") {
				t.Errorf("list query = %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`{"projects":[{"id":"p1","title":"Alpha","status":"planned","priority":"high","issue_count":2}]}`))
		case r.Method == http.MethodGet:
			_, _ = w.Write([]byte(`{"id":"p1","title":"Alpha","status":"planned"}`))
		case r.Method == http.MethodPost:
			b, _ := io.ReadAll(r.Body)
			gotBody = string(b)
			_, _ = w.Write([]byte(`{"id":"p2","title":"New","status":"planned"}`))
		}
	}
	out, err := runCLI(t, h, "projects", "list", "--include-archived")
	if err != nil || !strings.Contains(out, "Alpha") {
		t.Fatalf("projects list out=%q err=%v", out, err)
	}
	out, err = runCLI(t, h, "projects", "get", "p1", "--output", "json")
	if err != nil || !strings.Contains(out, `"title": "Alpha"`) {
		t.Fatalf("projects get out=%q err=%v", out, err)
	}
	out, err = runCLI(t, h, "projects", "create", "--title", "New")
	if err != nil || !strings.Contains(out, "p2") || !strings.Contains(gotBody, `"title":"New"`) {
		t.Fatalf("projects create out=%q body=%s err=%v", out, gotBody, err)
	}
}

func TestAgentsListAndGet(t *testing.T) {
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/agents" {
			_, _ = w.Write([]byte(`{"agents":[{"id":"a1","name":"Alpha","status":"idle","runtime_availability":"online","model":"claude"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"a1","name":"Alpha","status":"idle","runtime_availability":"online","model":"claude"}`))
	}
	out, err := runCLI(t, h, "agents", "list")
	if err != nil || !strings.Contains(out, "Alpha") || !strings.Contains(out, "online") {
		t.Fatalf("agents list out=%q err=%v", out, err)
	}
	out, err = runCLI(t, h, "agents", "get", "a1", "--output", "json")
	if err != nil || !strings.Contains(out, `"name": "Alpha"`) {
		t.Fatalf("agents get out=%q err=%v", out, err)
	}
}

func TestDocsListAndGet(t *testing.T) {
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/docs" {
			_, _ = w.Write([]byte(`{"folders":[],"docs":[{"id":"d1","title":"Runbook","updated_at":"2026-12-01T00:00:00Z"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"doc":{"id":"d1","title":"Runbook","content":"# Hi"}}`))
	}
	out, err := runCLI(t, h, "docs", "list")
	if err != nil || !strings.Contains(out, "Runbook") {
		t.Fatalf("docs list out=%q err=%v", out, err)
	}
	out, err = runCLI(t, h, "docs", "get", "d1")
	if err != nil || !strings.Contains(out, "# Hi") {
		t.Fatalf("docs get out=%q err=%v", out, err)
	}
}

func TestCRUDHelpListsSubcommands(t *testing.T) {
	out, err := runCLI(t, staticJSON(`{}`), "--help")
	if err != nil || !strings.Contains(out, "issues") || !strings.Contains(out, "projects") ||
		!strings.Contains(out, "agents") || !strings.Contains(out, "docs") || !strings.Contains(out, "version") {
		t.Fatalf("root --help missing CRUD subcommands:\n%s err=%v", out, err)
	}
	out, err = runCLI(t, staticJSON(`{}`), "issues", "--help")
	if err != nil || !strings.Contains(out, "create") || !strings.Contains(out, "update") {
		t.Fatalf("issues --help:\n%s err=%v", out, err)
	}
}

func TestIssuesUpdateAssigneeTypeOnlyAndUnassign(t *testing.T) {
	var bodies []string
	h := func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		if r.Method == http.MethodGet {
			_, _ = w.Write([]byte(`{"id":"9","identifier":"PRIV-9","title":"Old","status":"todo","priority":"low","assignee_id":"u-1","assignee_type":"member"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"9","identifier":"PRIV-9","title":"Old","status":"todo","priority":"low"}`))
	}
	if _, err := runCLI(t, h, "issues", "update", "9", "--assignee-type", "agent"); err != nil {
		t.Fatalf("assignee-type-only update err=%v", err)
	}
	if len(bodies) != 2 || !strings.Contains(bodies[1], `"assignee_id":"u-1"`) || !strings.Contains(bodies[1], `"assignee_type":"agent"`) {
		t.Errorf("assignee-type-only bodies = %v, want PUT keeping id, changing type", bodies)
	}
	bodies = nil
	if _, err := runCLI(t, h, "issues", "update", "9", "--unassign"); err != nil {
		t.Fatalf("unassign err=%v", err)
	}
	if len(bodies) != 2 || !strings.Contains(bodies[1], `"assignee_id":null`) {
		t.Errorf("unassign bodies = %v", bodies)
	}
	if _, err := runCLI(t, h, "issues", "update", "9", "--unassign", "--assignee-id", "u-2"); err == nil {
		t.Error("--unassign + --assignee-id should error")
	}
	// --project-id "" sends null, not "".
	bodies = nil
	if _, err := runCLI(t, h, "issues", "update", "9", "--project-id", ""); err != nil {
		t.Fatalf("project-id clear err=%v", err)
	}
	if len(bodies) != 2 || !strings.Contains(bodies[1], `"project_id":null`) {
		t.Errorf("project-id clear bodies = %v", bodies)
	}
}
