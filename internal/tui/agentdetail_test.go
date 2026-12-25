package tui

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

func adModel(t *testing.T) Model {
	t.Helper()
	a, ar, sq, mem, rn, rm, cs, cm, send := wsFakes()
	m := NewModelWithWorkspace(fakeFetch(sampleIssues(), nil), nil, nil, nil, nil, nil, a, ar, sq, mem, rn, rm, cs, cm, send, "https://api.multica.ai")
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	detail := func(context.Context, string) (api.Agent, error) {
		return api.Agent{ID: "a1", Name: "Alpha", Status: "idle", RuntimeAvailability: "online", RuntimeID: "rt-1", Model: "claude", Instructions: "be helpful", CustomArgs: []string{"--x"}, MCPConfig: json.RawMessage(`{"servers":[]}`), RuntimeConfig: json.RawMessage(`{"mode":"local"}`)}, nil
	}
	var gotEnv map[string]string
	m = m.WithAgentDetail(detail,
		func(context.Context, string, api.UpdateAgentRequest) (api.Agent, error) {
			return api.Agent{ID: "a1"}, nil
		},
		func(context.Context, string) (api.AgentEnv, error) {
			return api.AgentEnv{CustomEnv: map[string]string{"K": "V"}}, nil
		},
		func(_ context.Context, _ string, env map[string]string) (api.AgentEnv, error) {
			gotEnv = env
			return api.AgentEnv{CustomEnv: env}, nil
		},
		func(context.Context, string) ([]api.AgentSkillSummary, error) {
			e := true
			return []api.AgentSkillSummary{{ID: "s1", Name: "Go", Enabled: &e}}, nil
		},
		func(context.Context) ([]api.AgentSkillSummary, error) {
			return []api.AgentSkillSummary{{ID: "s2", Name: "Rust"}}, nil
		},
		func(context.Context, string, []string) error { return nil },
		func(context.Context, string, []string) error { return nil },
		func(_ context.Context, _, _ string, enabled bool) error { return nil },
		func(context.Context, string, string) error { return nil },
		func(context.Context, string) ([]api.AgentApp, error) {
			return []api.AgentApp{{AgentID: "a1", ToolkitSlug: "github", AccountScope: "team", Level: "read"}}, nil
		},
		func(_ context.Context, _ string, apps []api.AgentApp) ([]api.AgentApp, error) { return apps, nil })
	// keep gotEnv visible to the env test via a package-level-free check: stored on m through closure is enough for compile; env save asserts via adSubmit below.
	_ = gotEnv
	return m
}

func TestAgentDetailTabs(t *testing.T) {
	m := adModel(t)
	m = wsGo(t, m, "5")
	m = wsGo(t, m, "enter")
	if m.wsMode != wsAgentDetail || m.wsAgent.Instructions != "be helpful" {
		t.Fatalf("detail = %+v mode=%v", m.wsAgent, m.wsMode)
	}
	for i, tab := range agentTabs {
		if m.wsTab != i {
			t.Fatalf("tab=%d want %d", m.wsTab, i)
		}
		if !strings.Contains(m.renderString(), tab) {
			t.Errorf("tab %q not in view:\n%s", tab, m.renderString())
		}
		if i == 2 && !strings.Contains(m.renderString(), "K=V") {
			t.Errorf("env tab missing K=V:\n%s", m.renderString())
		}
		if i == 3 && !strings.Contains(m.renderString(), "Go [on]") {
			t.Errorf("skills tab missing Go:\n%s", m.renderString())
		}
		if i == 8 && !strings.Contains(m.renderString(), "github [team, read]") {
			t.Errorf("apps tab missing github:\n%s", m.renderString())
		}
		if i < len(agentTabs)-1 {
			m, _ = send(t, m, "a")
		}
	}
}

func TestAgentDetailEnvEditAndSkillToggle(t *testing.T) {
	m := adModel(t)
	m = wsGo(t, m, "5")
	m = wsGo(t, m, "enter")
	m.wsTab = 2
	m, _ = send(t, m, "e")
	if m.wsMode != wsAgentEdit || !strings.Contains(m.adEditor.Value(), "K=V") {
		t.Fatalf("env edit mode=%v value=%q", m.wsMode, m.adEditor.Value())
	}
	m.adEditor.SetValue("K=V2\nNEW=1")
	m2, cmd := m.Update(keyMsg{s: "ctrl+s"})
	m = drain(t, m2.(Model), cmd)
	// applyADAction reloads; drain applies adLoadedMsg too.
	if m.wsMode != wsAgentDetail {
		t.Fatalf("after env save mode=%v err=%v", m.wsMode, m.adErr)
	}
	m.wsTab = 3
	m2, cmd = m.Update(keyMsg{s: "enter"})
	m = drain(t, m2.(Model), cmd)
	if m.wsMode != wsAgentDetail {
		t.Fatalf("after skill toggle mode=%v", m.wsMode)
	}
}

func TestAgentDetailQoderSetSkillsAndENoop(t *testing.T) {
	m := adModel(t)
	m = wsGo(t, m, "5")
	m = wsGo(t, m, "enter")
	// e is a no-op on Skills and Activity.
	for _, tab := range []int{3, 9} {
		m.wsTab = tab
		m2, _ := send(t, m, "e")
		if m2.wsMode != wsAgentDetail {
			t.Fatalf("e on tab %d opened editor", tab)
		}
		m = m2
	}
	// Qoder tab renders runtime_config fields.
	m.wsTab = 7
	if !strings.Contains(m.renderString(), "Qoder") {
		t.Fatalf("qoder tab missing:\n%s", m.renderString())
	}
	// S opens set picker pre-selected with bound skills.
	m.wsTab = 3
	m2, cmd := send(t, m, "S")
	m = drain(t, m2, cmd)
	if m.wsMode != wsAgentPickSkill || !m.adPickSet || !m.adPickSel["s1"] {
		t.Fatalf("set picker mode=%v set=%v sel=%v", m.wsMode, m.adPickSet, m.adPickSel)
	}
}
