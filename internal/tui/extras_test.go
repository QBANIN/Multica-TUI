package tui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func exModel(t *testing.T) Model {
	t.Helper()
	m := wsModel(t, 120)
	var pinned []string
	m = m.WithExtras(
		func(context.Context, string) (string, []byte, error) { return "team.squad", []byte("BLOB"), nil },
		func(_ context.Context, req api.ImportSquadRequest) (api.Issue, error) {
			return api.Issue{ID: "imp-1", Title: "Import squad: " + req.SquadName}, nil
		},
		func(context.Context, string) (api.QoderConnection, error) {
			return api.QoderConnection{Configured: true, Available: true, Name: "Q", Enabled: true, MaxConcurrency: 3, RunTimeoutMinutes: 60}, nil
		},
		func(_ context.Context, _ string, in api.QoderInput) (api.QoderConnection, error) {
			return api.QoderConnection{Configured: true, Name: in.Name, Enabled: true}, nil
		},
		func(_ context.Context, _ string, in api.QoderInput) (api.QoderConnection, error) {
			return api.QoderConnection{Configured: true, Name: in.Name, Enabled: true}, nil
		},
		func(context.Context, string, api.QoderInput) error { return nil },
		func(context.Context, string) (api.QoderConnection, error) {
			return api.QoderConnection{Configured: true, Enabled: false}, nil
		},
		func(context.Context, string, []string) (api.QoderConnection, error) {
			return api.QoderConnection{}, nil
		},
		func(context.Context, string, string, string) ([]map[string]any, error) {
			return []map[string]any{{"id": "e1"}}, nil
		},
		func(context.Context, string) ([]api.RuntimeLocalSkillSummary, error) {
			return []api.RuntimeLocalSkillSummary{{Key: "k1", Name: "Go", Provider: "claude", SourcePath: "/s"}}, nil
		},
		func(context.Context, string, string) (string, error) { return "completed", nil },
		func(context.Context, string) ([]api.ChatWakeup, error) { return nil, nil },
		func(context.Context) ([]api.ChatWakeup, error) {
			return []api.ChatWakeup{{ID: "w1", ChatSessionID: "c1", Title: "Wake", Kind: "check", Status: "active", NextEvalAt: "2026-12-26T10:00:00Z"}}, nil
		},
		func(_ context.Context, _, _, action string) error {
			pinned = append(pinned, action)
			return nil
		},
		func(context.Context) ([]api.ChatPinnedAgent, error) {
			return []api.ChatPinnedAgent{{AgentID: "a1", Position: 0}}, nil
		},
		func(_ context.Context, id string) error { pinned = append(pinned, "pin:"+id); return nil },
		func(_ context.Context, id string) error { pinned = append(pinned, "unpin:"+id); return nil },
		func(context.Context) ([]api.PendingChatTaskItem, error) {
			return []api.PendingChatTaskItem{{TaskID: "t1", Status: "queued", ChatSessionID: "c1"}}, nil
		},
		func(context.Context, string) error { pinned = append(pinned, "clear"); return nil },
		"ws-1",
	)
	m.wsAgents = []api.Agent{{ID: "a1", Name: "Alpha", RuntimeID: "rt-1"}, {ID: "a2", Name: "Beta", RuntimeID: "rt-2"}}
	return m
}

func exKey(t *testing.T, m Model, key string) Model {
	t.Helper()
	m2, cmd := send(t, m, key)
	return drain(t, m2, cmd)
}

func TestExtrasQoder(t *testing.T) {
	m := exModel(t)
	m.currentScreen = ScreenRuntimes
	m = exKey(t, m, "q")
	if m.exView != "qoder" || !m.exQoder.Configured {
		t.Fatalf("qoder open: view=%q %+v", m.exView, m.exQoder)
	}
	if v := m.View(); !strings.Contains(v, "QODER") {
		t.Fatalf("qoder view:\n%s", v)
	}
	m = exKey(t, m, "s") // edit mode: typing, no save
	if m.exQForm[0].Value() != "Qs" {
		t.Fatalf("typing hijacked: %q", m.exQForm[0].Value())
	}
	m = exKey(t, m, "enter") // action mode
	m = exKey(t, m, "s")     // save
	if m.exQoder.Name != "Qs" || !m.exQoder.Enabled {
		t.Fatalf("qoder save: %+v", m.exQoder)
	}
}

func TestExtrasChatWakeupsPinnedPending(t *testing.T) {
	m := exModel(t)
	m.currentScreen = ScreenChat
	m = exKey(t, m, "w")
	if len(m.exWakeups) != 1 || len(m.exPinned) != 1 || len(m.exPending) != 1 {
		t.Fatalf("chat load: %+v %+v %+v", m.exWakeups, m.exPinned, m.exPending)
	}
	m = exKey(t, m, "c") // cancel wakeup
	if m.exNotice == "" || !strings.Contains(m.exNotice, "cancel wakeup w1") {
		t.Fatalf("cancel notice: %q", m.exNotice)
	}
	m = exKey(t, m, "a") // pinned tab
	m = exKey(t, m, "p") // unpin a1
	if !strings.Contains(m.exNotice, "unpinned") {
		t.Fatalf("unpin: %q", m.exNotice)
	}
	m = exKey(t, m, "a") // pending tab
	m = exKey(t, m, "x") // clear queue
	if !strings.Contains(m.exNotice, "cleared queue") {
		t.Fatalf("clear: %q", m.exNotice)
	}
}

func TestExtrasSkills(t *testing.T) {
	m := exModel(t)
	m.currentScreen = ScreenRuntimes
	m = exKey(t, m, "s")
	if len(m.exSkills) != 1 || m.exRuntimeID != "rt-1" {
		t.Fatalf("skills: %+v rt=%q", m.exSkills, m.exRuntimeID)
	}
	m = exKey(t, m, "enter")
	if !strings.Contains(m.exNotice, "Imported skill k1: completed") {
		t.Fatalf("import skill: %q", m.exNotice)
	}
}

func TestExtrasImportForm(t *testing.T) {
	m := exModel(t)
	m.currentScreen = ScreenSquads
	m2, cmd := m.wsOpenSquad("s1")
	m = drain(t, m2, cmd)
	m = exKey(t, m, "i")
	if m.exView != "import" {
		t.Fatalf("import view: %q", m.exView)
	}
	m = exKey(t, m, "enter")
	if !strings.Contains(m.exNotice, "imp-1") {
		t.Fatalf("import submit: %q err=%v", m.exNotice, m.exErr)
	}
}

func TestExtrasSquadExport(t *testing.T) {
	m := exModel(t)
	m.currentScreen = ScreenSquads
	m2, cmd := m.wsOpenSquad("s1")
	m = drain(t, m2, cmd)
	m = exKey(t, m, "E")
	if !strings.Contains(m.exNotice, "Exported to") {
		t.Fatalf("export: %q err=%v", m.exNotice, m.exErr)
	}
	_ = tea.KeyMsg{}
}
