package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestAgentDetailEndpoints(t *testing.T) {
	var bodies []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/agents/a1":
			_, _ = w.Write([]byte(`{"id":"a1","name":"Alpha","instructions":"do things","custom_args":["--x"],"skills":[{"id":"s1","name":"Go","enabled":true}]}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/agents/a1":
			_, _ = w.Write([]byte(`{"id":"a1","name":"Alpha2"}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/agents/a1/env":
			_, _ = w.Write([]byte(`{"agent_id":"a1","custom_env":{"K":"V"}}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/agents/a1/env":
			_, _ = w.Write([]byte(`{"agent_id":"a1","custom_env":{"K":"V2"}}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/agents/a1/skills":
			_, _ = w.Write([]byte(`{"skills":[{"id":"s1","name":"Go","enabled":false}]}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/skills":
			_, _ = w.Write([]byte(`{"skills":[{"id":"s2","name":"Rust"}]}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/agents/a1/skills":
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/agents/a1/skills/add":
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodPut && strings.HasSuffix(r.URL.Path, "/enabled"):
			_, _ = w.Write([]byte(`{}`))
		case r.Method == http.MethodDelete && r.URL.Path == "/api/agents/a1/skills/s1":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodGet && r.URL.Path == "/api/agents/a1/apps":
			_, _ = w.Write([]byte(`{"apps":[{"agent_id":"a1","toolkit_slug":"github","account_scope":"team","level":"read"}]}`))
		case r.Method == http.MethodPut && r.URL.Path == "/api/agents/a1/apps":
			_, _ = w.Write([]byte(`{"apps":[{"agent_id":"a1","toolkit_slug":"github","account_scope":"team","level":"write"}]}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
		if r.Body != nil {
			var b []byte
			buf := make([]byte, 4096)
			for {
				n, err := r.Body.Read(buf)
				b = append(b, buf[:n]...)
				if err != nil {
					break
				}
			}
			bodies = append(bodies, string(b))
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()

	a, err := c.GetAgentDetail(ctx, "a1")
	if err != nil || a.Instructions != "do things" || len(a.CustomArgs) != 1 || len(a.Skills) != 1 || !a.Skills[0].IsEnabled() {
		t.Fatalf("GetAgentDetail = %+v err=%v", a, err)
	}
	upd, err := c.UpdateAgent(ctx, "a1", UpdateAgentRequest{Name: StrPtr("Alpha2"), CustomArgs: []string{"--y"}})
	if err != nil || upd.Name != "Alpha2" {
		t.Fatalf("UpdateAgent = %+v err=%v", upd, err)
	}
	env, err := c.GetAgentEnv(ctx, "a1")
	if err != nil || env.CustomEnv["K"] != "V" {
		t.Fatalf("GetAgentEnv = %+v err=%v", env, err)
	}
	env, err = c.UpdateAgentEnv(ctx, "a1", map[string]string{"K": "V2"})
	if err != nil || env.CustomEnv["K"] != "V2" {
		t.Fatalf("UpdateAgentEnv = %+v err=%v", env, err)
	}
	sk, err := c.ListAgentSkills(ctx, "a1")
	if err != nil || len(sk) != 1 || sk[0].IsEnabled() {
		t.Fatalf("ListAgentSkills = %+v err=%v", sk, err)
	}
	cat, err := c.ListSkills(ctx)
	if err != nil || len(cat) != 1 || cat[0].ID != "s2" || !cat[0].IsEnabled() {
		t.Fatalf("ListSkills = %+v err=%v", cat, err)
	}
	if err := c.SetAgentSkills(ctx, "a1", []string{"s1"}); err != nil {
		t.Fatalf("SetAgentSkills err=%v", err)
	}
	if err := c.AddAgentSkills(ctx, "a1", []string{"s2"}); err != nil {
		t.Fatalf("AddAgentSkills err=%v", err)
	}
	if err := c.SetAgentSkillEnabled(ctx, "a1", "s1", true); err != nil {
		t.Fatalf("SetAgentSkillEnabled err=%v", err)
	}
	if err := c.RemoveAgentSkill(ctx, "a1", "s1"); err != nil {
		t.Fatalf("RemoveAgentSkill err=%v", err)
	}
	apps, err := c.ListAgentApps(ctx, "a1")
	if err != nil || len(apps) != 1 || apps[0].ToolkitSlug != "github" {
		t.Fatalf("ListAgentApps = %+v err=%v", apps, err)
	}
	apps, err = c.UpdateAgentApps(ctx, "a1", []AgentApp{{AgentID: "a1", ToolkitSlug: "github", AccountScope: "team", Level: "write"}})
	if err != nil || len(apps) != 1 || apps[0].Level != "write" {
		t.Fatalf("UpdateAgentApps = %+v err=%v", apps, err)
	}
	// PUT env body must be {"custom_env": {...}}, not a bare map.
	var sawEnv bool
	for _, b := range bodies {
		var m map[string]any
		if json.Unmarshal([]byte(b), &m) == nil {
			if _, ok := m["custom_env"]; ok {
				sawEnv = true
			}
		}
	}
	if !sawEnv {
		t.Fatalf("no custom_env body in %v", bodies)
	}
}
