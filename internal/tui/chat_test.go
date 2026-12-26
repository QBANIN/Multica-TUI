package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func chatModel(t *testing.T) (Model, *[]string) {
	t.Helper()
	var calls []string
	m := NewModelWithWorkspace(fakeFetch(sampleIssues(), nil), nil, nil, nil, nil, nil,
		func(ctx context.Context) ([]api.Agent, error) {
			return []api.Agent{{ID: "a1", Name: "Ada"}}, nil
		},
		nil, nil, nil, nil, nil,
		func(ctx context.Context) ([]api.ChatSession, error) {
			return []api.ChatSession{{ID: "s1", AgentID: "a1", Title: "Old", Status: "active"}}, nil
		},
		nil, nil, "https://api.multica.ai")
	m = m.WithChat(
		func(ctx context.Context, agentID, title string) (api.ChatSession, error) {
			calls = append(calls, "create:"+agentID+":"+title)
			return api.ChatSession{ID: "s2", AgentID: agentID, Title: title, Status: "active"}, nil
		},
		func(ctx context.Context, id string) error { calls = append(calls, "delete:"+id); return nil },
		func(ctx context.Context, id, title string) (api.ChatSession, error) {
			calls = append(calls, "update:"+id+":"+title)
			return api.ChatSession{ID: id, Title: title}, nil
		},
		func(ctx context.Context, id string, pinned bool) (api.ChatSession, error) {
			calls = append(calls, "pin:"+id)
			return api.ChatSession{ID: id, Pinned: pinned}, nil
		},
		func(ctx context.Context, id string, archived bool) (api.ChatSession, error) {
			calls = append(calls, "archive:"+id)
			return api.ChatSession{ID: id, Status: "archived"}, nil
		})
	m.currentScreen, m.view = ScreenChat, viewList
	m.wsSessions = []api.ChatSession{{ID: "s1", AgentID: "a1", Title: "Old", Status: "active"}}
	m.wsFetched = true
	return m, &calls
}

func key(m Model, s string) (Model, tea.Cmd) {
	m2, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)})
	return m2.(Model), cmd
}
func update(m Model, msg tea.Msg) (Model, tea.Cmd) {
	m2, cmd := m.Update(msg)
	return m2.(Model), cmd
}

func TestChatCreatePickForm(t *testing.T) {
	m, calls := chatModel(t)
	m2, cmd := key(m, "n")
	if m2.wsMode != wsChatPickAgent {
		t.Fatalf("mode = %v", m2.wsMode)
	}
	if cmd != nil {
		if msg := cmd(); msg != nil {
			m2, _ = update(m2, msg)
		}
	}
	m3, _ := update(m2, tea.KeyMsg{Type: tea.KeyEnter}) // pick agent -> form
	if m3.wsMode != wsChatForm {
		t.Fatalf("mode = %v", m3.wsMode)
	}
	m3.chatForm.SetValue("Hello")
	_, cmd2 := update(m3, tea.KeyMsg{Type: tea.KeyCtrlS})
	msg := cmd2()
	am, ok := msg.(chatActionMsg)
	if !ok || am.session.ID != "s2" || am.err != nil {
		t.Fatalf("msg = %+v", msg)
	}
	if got := (*calls)[len(*calls)-1]; got != "create:a1:Hello" {
		t.Fatalf("calls = %v", *calls)
	}
}

func TestChatRenamePinArchiveDelete(t *testing.T) {
	m, calls := chatModel(t)
	// rename
	m2, _ := key(m, "e")
	if m2.wsMode != wsChatForm || !m2.chatFormEdit {
		t.Fatalf("mode = %v edit=%v", m2.wsMode, m2.chatFormEdit)
	}
	m2.chatForm.SetValue("New")
	_, cmd := update(m2, tea.KeyMsg{Type: tea.KeyCtrlS})
	if msg := cmd(); msg.(chatActionMsg).err != nil {
		t.Fatalf("rename msg = %+v", msg)
	}
	// pin
	_, cmd = key(m, "p")
	if msg := cmd(); msg.(chatActionMsg).err != nil {
		t.Fatalf("pin msg = %+v", msg)
	}
	// archive
	_, cmd = key(m, "a")
	if msg := cmd(); msg.(chatActionMsg).err != nil {
		t.Fatalf("archive msg = %+v", msg)
	}
	// delete: confirm first
	m3, _ := key(m, "d")
	if m3.wsMode != wsChatDelete {
		t.Fatalf("mode = %v", m3.wsMode)
	}
	_, cmd = key(m3, "y")
	if msg := cmd(); msg.(chatActionMsg).err != nil {
		t.Fatalf("delete msg = %+v", msg)
	}
	want := []string{"update:s1:New", "pin:s1", "archive:s1", "delete:s1"}
	if len(*calls) != len(want) {
		t.Fatalf("calls = %v", *calls)
	}
	for i := range want {
		if (*calls)[i] != want[i] {
			t.Fatalf("call %d = %s want %s", i, (*calls)[i], want[i])
		}
	}
}

func TestChatDeleteCancel(t *testing.T) {
	m, calls := chatModel(t)
	m2, _ := key(m, "d")
	m3, cmd := key(m2, "n")
	if m3.wsMode != wsList || cmd != nil || len(*calls) != 0 {
		t.Fatalf("mode=%v cmd=%v calls=%v", m3.wsMode, cmd, *calls)
	}
}

func TestChatCreateError(t *testing.T) {
	m, _ := chatModel(t)
	m.chatCreateFn = func(ctx context.Context, agentID, title string) (api.ChatSession, error) {
		return api.ChatSession{}, errors.New("boom")
	}
	m2, cmd := key(m, "n")
	m2, _ = update(m2, cmd())
	m2, _ = update(m2, tea.KeyMsg{Type: tea.KeyEnter})
	m2.chatForm.SetValue("X")
	_, cmd2 := update(m2, tea.KeyMsg{Type: tea.KeyCtrlS})
	m3, _ := update(m2, cmd2())
	if m3.chatErr == nil || m3.wsMode != wsChatForm {
		t.Fatalf("err=%v mode=%v", m3.chatErr, m3.wsMode)
	}
}

func TestChatRowMarkers(t *testing.T) {
	m, _ := chatModel(t)
	row := m.wsSessionRow(api.ChatSession{ID: "s", Title: "Pinned", Pinned: true, Status: "archived"}, 80)
	if !strings.HasPrefix(row, "★ ") || !strings.Contains(row, "(archived)") {
		t.Fatalf("row = %q", row)
	}
}
