package tui

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{"Acme Corp!": "acme-corp", "  Team 2 ": "team-2", "---": ""} {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCreateWorkspaceFormFlow(t *testing.T) {
	var gotReq api.CreateWorkspaceRequest
	m := NewModel(nil, "srv").WithWorkspaceCreate(
		func(ctx context.Context, req api.CreateWorkspaceRequest) (api.Workspace, error) {
			gotReq = req
			return api.Workspace{ID: "w1", Name: req.Name, Slug: req.Slug, IssuePrefix: "ACME"}, nil
		},
		func(m Model, id string) (Model, tea.Cmd) { return m, nil },
	)
	tm, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}})
	m2 := tm.(Model)
	if !m2.wsFormOpen {
		t.Fatal("w did not open form")
	}
	// Type name; slug left empty -> derived on submit.
	for _, r := range "Acme Corp" {
		tm, _ := m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m2 = tm.(Model)
	}
	tm, cmd := m2.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m3 := tm.(Model)
	if cmd == nil {
		t.Fatal("enter returned no cmd")
	}
	msg := cmd().(wsCreatedMsg)
	tm, _ = m3.Update(msg)
	m4 := Model{}
	m4 = tm.(Model)
	if m4.wsFormOpen || m4.wsNotice != "Workspace created: Acme Corp (acme-corp)" {
		t.Fatalf("after create: open=%v notice=%q", m4.wsFormOpen, m4.wsNotice)
	}
	if gotReq.Name != "Acme Corp" || gotReq.Slug != "acme-corp" {
		t.Fatalf("req: %+v", gotReq)
	}
}

func TestCreateWorkspaceValidationAndError(t *testing.T) {
	m := NewModel(nil, "srv").WithWorkspaceCreate(
		func(ctx context.Context, req api.CreateWorkspaceRequest) (api.Workspace, error) {
			return api.Workspace{}, errors.New("slug taken")
		}, nil)
	m2 := m.wsCreateFormCmd()
	// Empty name -> validation error, no cmd.
	if mm, cmd := m2.wsCreateSubmit(); cmd != nil || mm.wsCreateErr == nil {
		t.Fatalf("empty name: cmd=%v err=%v", cmd, mm.wsCreateErr)
	}
	m2.wsFormName.SetValue("Acme")
	m2.wsFormSlug.SetValue("Bad Slug!")
	if mm, cmd := m2.wsCreateSubmit(); cmd != nil || mm.wsCreateErr == nil {
		t.Fatalf("bad slug: cmd=%v err=%v", cmd, mm.wsCreateErr)
	}
	m2.wsFormSlug.SetValue("acme")
	_, cmd := m2.wsCreateSubmit()
	tm, _ := m2.Update(cmd().(wsCreatedMsg))
	m3 := tm.(Model)
	if !m3.wsFormOpen || m3.wsCreateErr == nil || m3.wsCreateErr.Error() != "slug taken" {
		t.Fatalf("error should reopen form: open=%v err=%v", m3.wsFormOpen, m3.wsCreateErr)
	}
}

func wsListModel(t *testing.T) Model {
	t.Helper()
	ws := []api.Workspace{
		{ID: "ws-1", Name: "Acme", Slug: "acme", IssuePrefix: "ACME"},
		{ID: "ws-2", Name: "Beta", Slug: "beta", IssuePrefix: "BETA"},
	}
	var deleted, left []string
	m := wsModel(t, 120)
	m.currentWorkspaceID = "ws-1"
	m = m.WithWorkspaces(
		func(context.Context) ([]api.Workspace, error) { return ws, nil },
		func(_ context.Context, id string, req api.UpdateWorkspaceRequest) (api.Workspace, error) {
			return api.Workspace{ID: id, Name: *req.Name}, nil
		},
		func(_ context.Context, id string) error { deleted = append(deleted, id); return nil },
		func(_ context.Context, id string) error { left = append(left, id); return nil },
		func(m Model, id string) (Model, tea.Cmd) {
			m.currentWorkspaceID = id
			return m, nil
		},
	)
	_ = deleted
	_ = left
	m = wsGo(t, m, "W")
	if m.currentScreen != ScreenWorkspaces {
		t.Fatalf("screen = %q err=%v", m.currentScreen, m.wsErr)
	}
	if len(m.wsWorkspaces) != 2 {
		t.Fatalf("workspaces = %v err=%v", m.wsWorkspaces, m.wsErr)
	}
	if v := m.View(); !strings.Contains(v, "Acme") || !strings.Contains(v, "current") {
		t.Errorf("view missing workspace/current:\n%s", v)
	}
	return m
}

func TestWorkspacesEditAndSwitch(t *testing.T) {
	m := wsListModel(t)
	// Edit ws-1, rename, save.
	m = wsGo(t, m, "e")
	if m.wsMode != wsWSForm {
		t.Fatalf("mode = %v", m.wsMode)
	}
	// Clear name field: select-all via ctrl+a is textarea-specific; use backspace loop.
	for range m.wsName.Value() {
		m = wsGo(t, m, "backspace")
	}
	for _, r := range "Acme Renamed" {
		m = wsGo(t, m, string(r))
	}
	m = wsGo(t, m, "ctrl+s")
	if m.wsMode != wsList || m.wsEditErr != nil {
		t.Fatalf("after save mode=%v err=%v notice=%q", m.wsMode, m.wsEditErr, m.wsNotice)
	}
	// Switch to ws-2.
	m = wsGo(t, m, "down")
	m = wsGo(t, m, "enter")
	if m.currentWorkspaceID != "ws-2" {
		t.Fatalf("current = %q", m.currentWorkspaceID)
	}
}

func TestWorkspacesDeleteAndLeaveConfirm(t *testing.T) {
	m := wsListModel(t)
	m = wsGo(t, m, "down") // ws-2
	m = wsGo(t, m, "d")
	if m.wsMode != wsWSConfirm || m.wsEditConfirm != "delete" {
		t.Fatalf("mode=%v confirm=%q", m.wsMode, m.wsEditConfirm)
	}
	m = wsGo(t, m, "n")
	if m.wsMode != wsList {
		t.Fatalf("after cancel mode=%v", m.wsMode)
	}
	m = wsGo(t, m, "l")
	if m.wsMode != wsWSConfirm || m.wsEditConfirm != "leave" {
		t.Fatalf("mode=%v confirm=%q", m.wsMode, m.wsEditConfirm)
	}
	m = wsGo(t, m, "y")
	if m.wsMode != wsList || m.wsNotice != "Workspace left" {
		t.Fatalf("after leave mode=%v notice=%q", m.wsMode, m.wsNotice)
	}
}

func wsSwitchModel(t *testing.T, list []api.Workspace, current string, delErr error) (Model, *[]string) {
	t.Helper()
	var switched []string
	remaining := append([]api.Workspace(nil), list...)
	m := wsModel(t, 120)
	m.currentWorkspaceID = current
	m = m.WithWorkspaces(
		func(context.Context) ([]api.Workspace, error) { return remaining, nil },
		func(_ context.Context, id string, _ api.UpdateWorkspaceRequest) (api.Workspace, error) {
			return api.Workspace{}, nil
		},
		func(_ context.Context, id string) error {
			if delErr != nil {
				return delErr
			}
			for i, w := range remaining {
				if w.ID == id {
					remaining = append(remaining[:i], remaining[i+1:]...)
				}
			}
			return nil
		},
		func(_ context.Context, _ string) error { return nil },
		func(m Model, id string) (Model, tea.Cmd) {
			switched = append(switched, id)
			m.currentWorkspaceID = id
			return m, nil
		},
	)
	m = wsGo(t, m, "W")
	if m.currentScreen != ScreenWorkspaces {
		t.Fatalf("screen = %q err=%v", m.currentScreen, m.wsErr)
	}
	return m, &switched
}

func TestWorkspacesDeleteCurrentFallsBack(t *testing.T) {
	ws := []api.Workspace{{ID: "ws-1", Name: "Acme"}, {ID: "ws-2", Name: "Beta"}}
	m, switched := wsSwitchModel(t, ws, "ws-1", nil)
	m = wsGo(t, m, "d")
	m = wsGo(t, m, "y")
	if len(*switched) != 1 || (*switched)[0] != "ws-2" {
		t.Fatalf("switched = %v want [ws-2]", *switched)
	}
	if m.notice != "Workspace deleted" {
		t.Fatalf("notice = %q", m.notice)
	}
}

func TestWorkspacesDeleteLastSwitchesToEmpty(t *testing.T) {
	m, switched := wsSwitchModel(t, []api.Workspace{{ID: "ws-1", Name: "Acme"}}, "ws-1", nil)
	m = wsGo(t, m, "d")
	m = wsGo(t, m, "y")
	if len(*switched) != 1 || (*switched)[0] != "" {
		t.Fatalf("switched = %v want [\"\"]", *switched)
	}
}

func TestWorkspacesConfirmErrorStays(t *testing.T) {
	ws := []api.Workspace{{ID: "ws-1", Name: "Acme"}}
	m, _ := wsSwitchModel(t, ws, "ws-1", errors.New("403 forbidden"))
	m = wsGo(t, m, "d")
	m = wsGo(t, m, "y")
	if m.wsMode != wsWSConfirm {
		t.Fatalf("mode = %v want wsWSConfirm", m.wsMode)
	}
	if v := m.View(); !strings.Contains(v, "403 forbidden") {
		t.Errorf("confirm view missing error:\n%s", v)
	}
}

func TestWorkspacesGolden(t *testing.T) {
	ws := []api.Workspace{{ID: "ws-1", Name: "Acme", Slug: "acme", IssuePrefix: "ACME"}, {ID: "ws-2", Name: "Beta", Slug: "beta", IssuePrefix: "BETA"}}
	for _, tc := range []struct {
		name          string
		width, height int
		dumb          bool
	}{
		{"120x35", 120, 35, false}, {"80x24", 80, 24, false}, {"40x20", 40, 20, false}, {"80x24-dumb", 80, 24, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.dumb {
				t.Setenv("TERM", "dumb")
			} else {
				t.Setenv("NO_COLOR", "1")
			}
			m, _ := wsSwitchModel(t, ws, "ws-1", nil)
			m = apply(m, tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			got := strings.TrimPrefix(stripANSIForTest(m.View()), "\x1b[2J\x1b[H")
			path := "testdata/golden/workspaces-" + tc.name + ".txt"
			if *updateGolden {
				if err := os.WriteFile(path, []byte(got+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing golden %s: %v", path, err)
			}
			if got+"\n" != string(want) {
				t.Errorf("golden %s mismatch\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
			}
		})
	}
}
