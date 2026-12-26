package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestSkillsEndpoints(t *testing.T) {
	var got []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/skills":
			_, _ = w.Write([]byte(`{"skills":[{"id":"s1","name":"Deploy","description":"Ship it","visibility":"workspace","updated_at":"2026-12-25T00:00:00Z"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/skills/s1":
			_, _ = w.Write([]byte(`{"id":"s1","name":"Deploy","description":"Ship it","content":"# Deploy","files":[{"path":"x.md","content":"x"}]}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/skills":
			_, _ = w.Write([]byte(`{"id":"s2","name":"New","content":"hi"}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/skills/s1":
			_, _ = w.Write([]byte(`{"id":"s1","name":"Renamed"}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/skills/s1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/api/skills/import":
			_, _ = w.Write([]byte(`{"status":"created","skill":{"id":"s3","name":"Imported"}}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/refresh"):
			_, _ = w.Write([]byte(`{"id":"s1","name":"Deploy","content":"fresh"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/skills/s1/versions":
			_, _ = w.Write([]byte(`{"versions":[{"id":"v2","skill_id":"s1","version":2,"name":"Deploy","source":"update"}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/skills/s1/versions/2":
			_, _ = w.Write([]byte(`{"id":"v2","skill_id":"s1","version":2,"name":"Deploy","source":"update","description":"Ship it","content":"body"}`))
		case r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/restore"):
			_, _ = w.Write([]byte(`{"id":"s1","name":"Deploy","content":"body"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()

	ss, err := c.ListSkillSummaries(ctx)
	if err != nil || len(ss) != 1 || ss[0].Name != "Deploy" {
		t.Fatalf("ListSkills = %+v err=%v", ss, err)
	}
	s, err := c.GetSkill(ctx, "s1")
	if err != nil || s.Content != "# Deploy" || len(s.Files) != 1 {
		t.Fatalf("GetSkill = %+v err=%v", s, err)
	}
	s, err = c.CreateSkill(ctx, CreateSkillRequest{Name: "New"})
	if err != nil || s.ID != "s2" {
		t.Fatalf("CreateSkill = %+v err=%v", s, err)
	}
	s, err = c.UpdateSkill(ctx, "s1", UpdateSkillRequest{Name: StrPtr("Renamed")})
	if err != nil || s.Name != "Renamed" {
		t.Fatalf("UpdateSkill = %+v err=%v", s, err)
	}
	if err := c.DeleteSkill(ctx, "s1"); err != nil {
		t.Fatalf("DeleteSkill err=%v", err)
	}
	res, err := c.ImportSkill(ctx, ImportSkillRequest{URL: "https://example.com/s"})
	if err != nil || res.Status != "created" || res.Skill == nil || res.Skill.ID != "s3" {
		t.Fatalf("ImportSkill = %+v err=%v", res, err)
	}
	s, err = c.RefreshSkill(ctx, "s1")
	if err != nil || s.Content != "fresh" {
		t.Fatalf("RefreshSkill = %+v err=%v", s, err)
	}
	vs, err := c.ListSkillVersions(ctx, "s1")
	if err != nil || len(vs) != 1 || vs[0].Version != 2 {
		t.Fatalf("ListSkillVersions = %+v err=%v", vs, err)
	}
	v, err := c.GetSkillVersion(ctx, "s1", 2)
	if err != nil || v.Content != "body" {
		t.Fatalf("GetSkillVersion = %+v err=%v", v, err)
	}
	s, err = c.RestoreSkillVersion(ctx, "s1", 2)
	if err != nil || s.Content != "body" {
		t.Fatalf("RestoreSkillVersion = %+v err=%v", s, err)
	}
}
