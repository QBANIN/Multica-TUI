package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestListProjectsRuntimesAutopilots(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/projects":
			w.Write([]byte("[{\"id\":\"p1\",\"title\":\"Launch\",\"status\":\"active\",\"priority\":\"high\"}]"))
		case "/api/runtimes":
			w.Write([]byte("[{\"id\":\"r1\",\"name\":\"mac\",\"status\":\"online\",\"provider\":\"claude\"}]"))
		case "/api/autopilots":
			w.Write([]byte("[{\"id\":\"a1\",\"title\":\"Daily\",\"status\":\"active\",\"assignee_type\":\"agent\"}]"))
		case "/api/workspaces/ws1/members":
			w.Write([]byte("[{\"id\":\"m1\",\"user_id\":\"u1\",\"role\":\"admin\",\"name\":\"Qba\"}]"))
		case "/api/skills":
			w.Write([]byte("[{\"id\":\"s1\",\"name\":\"go\",\"description\":\"Go skills\"}]"))
		case "/api/dashboard/usage/daily":
			w.Write([]byte("[{\"date\":\"2026-12-25\",\"provider\":\"claude\",\"input_tokens\":100,\"output_tokens\":50,\"cost_usd_ticks\":10000000000}]"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	c, err := New(config.Config{ServerURL: srv.URL, Token: "tok", WorkspaceID: "ws1"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if ps, err := c.ListProjects(ctx); err != nil || len(ps) != 1 || ps[0].Title != "Launch" {
		t.Fatalf("projects: %+v %v", ps, err)
	}
	if rs, err := c.ListRuntimes(ctx); err != nil || len(rs) != 1 || rs[0].DisplayName() != "mac" {
		t.Fatalf("runtimes: %+v %v", rs, err)
	}
	if as, err := c.ListAutopilots(ctx); err != nil || len(as) != 1 || as[0].Title != "Daily" {
		t.Fatalf("autopilots: %+v %v", as, err)
	}
	if ms, err := c.ListMembers(ctx); err != nil || len(ms) != 1 || ms[0].Name != "Qba" {
		t.Fatalf("members: %+v %v", ms, err)
	}
	if ss, err := c.ListSkills(ctx); err != nil || len(ss) != 1 || ss[0].Name != "go" {
		t.Fatalf("skills: %+v %v", ss, err)
	}
	if us, err := c.GetUsageDaily(ctx, 30); err != nil || len(us) != 1 || us[0].TotalTokens() != 150 || us[0].CostUSD() != 1.0 {
		t.Fatalf("usage: %+v %v", us, err)
	}
}
