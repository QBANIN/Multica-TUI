package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestProjectsEndpoints(t *testing.T) {
	var got []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/projects":
			_, _ = w.Write([]byte(`{"projects":[{"id":"p1","title":"Alpha","status":"planned","priority":"high","issue_count":2,"done_count":1}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/projects/p1":
			_, _ = w.Write([]byte(`{"id":"p1","title":"Alpha","status":"planned","priority":"high"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/projects":
			_, _ = w.Write([]byte(`{"id":"p2","title":"New","status":"planned"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/projects/p1":
			_, _ = w.Write([]byte(`{"id":"p1","title":"Renamed","status":"in_progress"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/projects/p1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/archive"):
			_, _ = w.Write([]byte(`{"id":"p1","title":"Alpha","archived_at":"2026-12-25T00:00:00Z"}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/restore"):
			_, _ = w.Write([]byte(`{"id":"p1","title":"Alpha"}`))
		case r.URL.Path == "/api/issues/p1" || strings.Contains(r.URL.Path, "/api/issues/"):
			_, _ = w.Write([]byte(`{"id":"i1","identifier":"PRIV-1","title":"T","project_id":"p1"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()

	ps, err := c.ListProjects(ctx, true)
	if err != nil || len(ps) != 1 || ps[0].Title != "Alpha" || ps[0].IssueCount != 2 {
		t.Fatalf("ListProjects = %+v err=%v", ps, err)
	}
	p, err := c.GetProject(ctx, "p1")
	if err != nil || p.Title != "Alpha" {
		t.Fatalf("GetProject = %+v err=%v", p, err)
	}
	p, err = c.CreateProject(ctx, CreateProjectRequest{Title: "New", Status: "planned"})
	if err != nil || p.ID != "p2" {
		t.Fatalf("CreateProject = %+v err=%v", p, err)
	}
	p, err = c.UpdateProject(ctx, "p1", UpdateProjectRequest{Title: StrPtr("Renamed"), Status: StrPtr("in_progress")})
	if err != nil || p.Status != "in_progress" {
		t.Fatalf("UpdateProject = %+v err=%v", p, err)
	}
	if err := c.DeleteProject(ctx, "p1"); err != nil {
		t.Fatalf("DeleteProject err=%v", err)
	}
	p, err = c.ArchiveProject(ctx, "p1")
	if err != nil || !p.Archived() {
		t.Fatalf("ArchiveProject = %+v err=%v", p, err)
	}
	p, err = c.RestoreProject(ctx, "p1")
	if err != nil || p.Archived() {
		t.Fatalf("RestoreProject = %+v err=%v", p, err)
	}
	iss, err := c.SetIssueProject(ctx, "i1", "p1")
	if err != nil || iss.ProjectID == nil || *iss.ProjectID != "p1" {
		t.Fatalf("SetIssueProject = %+v err=%v", iss, err)
	}
	if !strings.Contains(got[0], "include_archived=true") {
		t.Errorf("ListProjects query missing include_archived: %v", got)
	}
}

func TestProjectMembersAndResourcesEndpoints(t *testing.T) {
	var bodies []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(b))
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/projects/p1/members":
			_, _ = w.Write([]byte(`{"members":[{"project_id":"p1","user_id":"u1","name":"Ann","email":"ann@example.com"}],"total":1}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/projects/p1/members":
			_, _ = w.Write([]byte(`{"members":[{"project_id":"p1","user_id":"u2","name":"Bob","email":"bob@example.com"}],"total":2}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/projects/p1/members/u1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/api/workspaces/ws-1/members":
			_, _ = w.Write([]byte(`[{"user_id":"u1","name":"Ann","email":"ann@example.com"}]`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/projects/p1/resources":
			_, _ = w.Write([]byte(`{"resources":[{"id":"r1","project_id":"p1","resource_type":"github_repo","resource_ref":{"url":"https://github.com/x/y"},"label":"Repo"}],"total":1}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/projects/p1/resources":
			_, _ = w.Write([]byte(`{"id":"r2","project_id":"p1","resource_type":"github_repo","resource_ref":{"url":"https://github.com/x/z"}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/projects/p1/resources/r1":
			_, _ = w.Write([]byte(`{"id":"r1","project_id":"p1","resource_type":"github_repo","resource_ref":{"url":"https://github.com/x/y","ref":"main"}}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/projects/p1/resources/r1":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()
	ms, err := c.ListProjectMembers(ctx, "p1")
	if err != nil || len(ms) != 1 || ms[0].Name != "Ann" {
		t.Fatalf("ListProjectMembers = %+v err=%v", ms, err)
	}
	ms, err = c.AddProjectMembers(ctx, "p1", []string{"u2"})
	if err != nil || len(ms) != 1 || ms[0].UserID != "u2" {
		t.Fatalf("AddProjectMembers = %+v err=%v", ms, err)
	}
	if !strings.Contains(bodies[1], `"user_ids":["u2"]`) {
		t.Errorf("add body = %s", bodies[1])
	}
	if err := c.RemoveProjectMember(ctx, "p1", "u1"); err != nil {
		t.Fatalf("RemoveProjectMember err=%v", err)
	}
	wms, err := c.ListWorkspaceMembers(ctx)
	if err != nil || len(wms) != 1 || wms[0].UserID != "u1" {
		t.Fatalf("ListWorkspaceMembers = %+v err=%v", wms, err)
	}
	rs, err := c.ListProjectResources(ctx, "p1")
	if err != nil || len(rs) != 1 || rs[0].ResourceRef["url"] != "https://github.com/x/y" {
		t.Fatalf("ListProjectResources = %+v err=%v", rs, err)
	}
	r, err := c.CreateProjectResource(ctx, "p1", CreateProjectResourceRequest{ResourceType: "github_repo", ResourceRef: map[string]any{"url": "https://github.com/x/z"}})
	if err != nil || r.ID != "r2" {
		t.Fatalf("CreateProjectResource = %+v err=%v", r, err)
	}
	r, err = c.UpdateProjectResource(ctx, "p1", "r1", UpdateProjectResourceRequest{ResourceRef: map[string]any{"url": "https://github.com/x/y", "ref": "main"}})
	if err != nil || r.ResourceRef["ref"] != "main" {
		t.Fatalf("UpdateProjectResource = %+v err=%v", r, err)
	}
	if err := c.DeleteProjectResource(ctx, "p1", "r1"); err != nil {
		t.Fatalf("DeleteProjectResource err=%v", err)
	}
}

func TestPriv287ProjectLeadCheckin(t *testing.T) {
	var bodies []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPut && r.URL.Path == "/api/projects/p1":
			b, _ := io.ReadAll(r.Body)
			bodies = append(bodies, string(b))
			_, _ = w.Write([]byte(`{"id":"p1","title":"Alpha","lead_type":"agent","lead_id":"a1","checkin_enabled":true,"checkin_interval_seconds":3600}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/projects/p1/checkin":
			_, _ = w.Write([]byte(`{"status":"idle","manual":false,"next_at":"2026-12-28T10:00:00Z"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/projects/p1/checkin/run":
			_, _ = w.Write([]byte(`{"status":"reported","manual":true}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()
	p, err := c.UpdateProject(ctx, "p1", UpdateProjectRequest{LeadType: StrPtr("agent"), LeadID: StrPtr("a1"), CheckinEnabled: BoolPtr(true), CheckinIntervalSeconds: IntPtr(3600)})
	if err != nil || p.LeadType == nil || *p.LeadType != "agent" || p.CheckinEnabled == nil || !*p.CheckinEnabled {
		t.Fatalf("UpdateProject lead/checkin = %+v err=%v", p, err)
	}
	if _, err := c.UpdateProject(ctx, "p1", UpdateProjectRequest{ClearLead: true}); err != nil {
		t.Fatalf("clear lead: %v", err)
	}
	if !strings.Contains(bodies[1], `"lead_type":null`) || !strings.Contains(bodies[1], `"lead_id":null`) {
		t.Fatalf("clear body = %s", bodies[1])
	}
	st, err := c.GetProjectCheckin(ctx, "p1")
	if err != nil || st.Status != "idle" || st.NextAt == "" {
		t.Fatalf("GetProjectCheckin = %+v err=%v", st, err)
	}
	st, err = c.RunProjectCheckin(ctx, "p1")
	if err != nil || st.Status != "reported" || !st.Manual {
		t.Fatalf("RunProjectCheckin = %+v err=%v", st, err)
	}
	if CheckinIntervalLabel(3600) != "1h" || CheckinIntervalLabel(86400) != "daily" {
		t.Fatalf("labels")
	}
}

func TestListProjectsNoWorkspace(t *testing.T) {
	calls := 0
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		calls++
	}, config.Config{Token: "tok"})
	got, err := c.ListProjects(context.Background(), true)
	if err != nil || len(got) != 0 || calls != 0 {
		t.Fatalf("ListProjects() = %v, %v, calls=%d; want empty, nil, 0", got, err, calls)
	}
}
