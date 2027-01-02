package tui

import (
	"context"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

func agentsModel(t *testing.T) Model {
	t.Helper()
	m := wsModel(t, 120)
	m = m.WithAgents(
		func(_ context.Context, req api.CreateAgentRequest) (api.Agent, error) {
			return api.Agent{ID: "a3", Name: req.Name, RuntimeID: req.RuntimeID}, nil
		},
		func(_ context.Context, id string, req api.UpdateAgentRequest) (api.Agent, error) {
			return api.Agent{ID: id, Name: *req.Name}, nil
		},
		func(context.Context, string) (api.Agent, error) { return api.Agent{}, nil },
		func(context.Context, string) (api.Agent, error) { return api.Agent{}, nil },
		func(context.Context, string) (api.CancelTasksResponse, error) {
			return api.CancelTasksResponse{Cancelled: 2}, nil
		},
		func(context.Context) ([]api.Runtime, error) {
			return []api.Runtime{{ID: "rt-1", Name: "Local", Provider: "claude", Status: "online"}}, nil
		},
		func(_ context.Context, runtimeID, _ string) (api.AgentBuilderSession, error) {
			return api.AgentBuilderSession{SessionID: "s1", BuilderAgentID: "b1", RuntimeID: runtimeID}, nil
		},
	)
	m = wsGo(t, m, "5") // Agents rail entry
	if m.currentScreen != ScreenAgents {
		t.Fatalf("screen = %q", m.currentScreen)
	}
	return m
}

func typeText(t *testing.T, m Model, s string) Model {
	t.Helper()
	for _, r := range s {
		// send, not wsGo: textarea Update returns a blink cmd whose
		// drain would block ~500ms per rune.
		var cmd tea.Cmd
		m, cmd = send(t, m, string(r))
		_ = cmd
	}
	return m
}

func TestAgentsCreateManual(t *testing.T) {
	m := agentsModel(t)
	m = wsGo(t, m, "n")
	if m.wsMode != wsAgentNew {
		t.Fatalf("mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "enter") // Manual
	if m.wsMode != wsAgentForm {
		t.Fatalf("mode = %v", m.wsMode)
	}
	m = typeText(t, m, "NewBot")
	m = wsGo(t, m, "ctrl+s")
	if m.wsMode != wsList || m.wsNotice != "Agent created" {
		t.Fatalf("after create mode=%v notice=%q err=%v", m.wsMode, m.wsNotice, m.agFormErr)
	}
}

func TestAgentsCreateTemplate(t *testing.T) {
	m := agentsModel(t)
	m = wsGo(t, m, "n")
	m = wsGo(t, m, "down")
	m = wsGo(t, m, "down")  // Ready-made template
	m = wsGo(t, m, "enter") // prefilled with first template
	if m.agTemplate != "code-reviewer" || m.agName.Value() != "Code Reviewer" {
		t.Fatalf("prefill template=%q name=%q", m.agTemplate, m.agName.Value())
	}
	m = wsGo(t, m, "T") // cycles to next template
	if m.agTemplate != "issue-triage" || m.agName.Value() != "Issue Triage" {
		t.Fatalf("template=%q name=%q", m.agTemplate, m.agName.Value())
	}
	m = wsGo(t, m, "ctrl+s")
	if m.wsNotice != "Agent created" {
		t.Fatalf("notice=%q err=%v", m.wsNotice, m.agFormErr)
	}
}

func TestAgentsBuilderSession(t *testing.T) {
	m := agentsModel(t)
	m = wsGo(t, m, "n")
	m = wsGo(t, m, "down") // AI session
	m = wsGo(t, m, "enter")
	if m.wsMode != wsAgentBuilder || m.agBuilderSession.SessionID != "s1" {
		t.Fatalf("mode=%v session=%+v", m.wsMode, m.agBuilderSession)
	}
	if !strings.Contains(m.renderString(), "s1") {
		t.Errorf("builder view:\n%s", m.renderString())
	}
}

func TestAgentsEditArchiveCancel(t *testing.T) {
	m := agentsModel(t)
	m = wsGo(t, m, "e") // edit from list
	if m.wsMode != wsAgentForm || m.agName.Value() != "Alpha" {
		t.Fatalf("edit mode=%v name=%q", m.wsMode, m.agName.Value())
	}
	m = wsGo(t, m, "ctrl+s")
	if m.wsNotice != "Agent updated" {
		t.Fatalf("notice=%q err=%v", m.wsNotice, m.agFormErr)
	}
	m = wsGo(t, m, "A") // archive confirm (detail)
	if m.wsMode != wsAgentConfirm {
		t.Fatalf("mode=%v", m.wsMode)
	}
	m = wsGo(t, m, "y")
	if m.wsNotice != "Agent archived" {
		t.Fatalf("notice=%q", m.wsNotice)
	}
	m = wsGo(t, m, "x") // cancel tasks confirm
	m = wsGo(t, m, "y")
	if m.wsNotice != "2 tasks cancelled" {
		t.Fatalf("notice=%q", m.wsNotice)
	}
	_ = keyMsg{}
}

func TestAgentsEmptyName(t *testing.T) {
	m := agentsModel(t)
	m = wsGo(t, m, "n")
	m = wsGo(t, m, "enter")
	m = wsGo(t, m, "ctrl+s")
	if m.agFormErr == nil {
		t.Fatal("empty name should error")
	}
}

func TestAgentsGoldenNewAndForm(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	for _, tc := range []struct {
		name string
		keys []string
	}{
		{"agents-new", []string{"n"}},
		{"agents-form", []string{"n", "enter"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := agentsModel(t)
			for _, k := range tc.keys {
				m = wsGo(t, m, k)
			}
			m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
			got := strings.TrimPrefix(stripANSIForTest(m.renderString()), "\x1b[2J\x1b[H")
			path := "testdata/golden/" + tc.name + "-80x24.txt"
			if *updateGolden {
				if err := os.WriteFile(path, []byte(got+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing golden %s (run with -update): %v", path, err)
			}
			if got+"\n" != string(want) {
				t.Errorf("golden %s mismatch\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
			}
		})
	}
}

func TestAgentsGoldenConfirmAndBuilder(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	for _, tc := range []struct {
		name string
		keys []string
	}{
		{"agents-confirm", []string{"a"}},
		{"agents-builder", []string{"n", "down", "enter"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := agentsModel(t)
			for _, k := range tc.keys {
				m = wsGo(t, m, k)
			}
			m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
			got := strings.TrimPrefix(stripANSIForTest(m.renderString()), "\x1b[2J\x1b[H")
			path := "testdata/golden/" + tc.name + "-80x24.txt"
			if *updateGolden {
				if err := os.WriteFile(path, []byte(got+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing golden %s (run with -update): %v", path, err)
			}
			if got+"\n" != string(want) {
				t.Errorf("golden %s mismatch\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
			}
		})
	}
}
