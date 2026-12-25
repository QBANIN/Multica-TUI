package tui

import (
	"context"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestHomeInitialAndDigits(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	// loadedModel navigates to Issues; Home is digit 1.
	m, _ = send(t, m, "1")
	if m.currentScreen != ScreenHome {
		t.Fatalf("digit 1 = %q, want home", m.currentScreen)
	}
	if v := m.View(); !strings.Contains(v, "Home") || !strings.Contains(v, "Moje issue") {
		t.Errorf("home view:\n%s", v)
	}
	m, _ = send(t, m, "2")
	if m.currentScreen != ScreenIssues {
		t.Fatalf("digit 2 = %q, want issues", m.currentScreen)
	}
	m, _ = send(t, m, "enter")
	if m.currentScreen != ScreenHome && m.view != viewList {
		// Enter on Issues opens detail; from Home Enter goes to Issues.
	}
	m, _ = send(t, m, "1")
	m, _ = send(t, m, "enter")
	if m.view != viewDetail || m.detailID != "1" {
		t.Fatalf("home Enter = view %v id %q, want detail of first issue", m.view, m.detailID)
	}
}

func TestCtrlWWorkspaceOverlay(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m, _ = send(t, m, "ctrl+w")
	if m.overlay != overlayWorkspace || !strings.Contains(m.View(), "Workspaces") {
		t.Fatalf("ctrl+w overlay=%v view:\n%s", m.overlay, m.View())
	}
	m, _ = send(t, m, "esc")
	if m.overlay != overlayNone {
		t.Fatalf("esc overlay=%v", m.overlay)
	}
}

func TestDeleteNeedsY(t *testing.T) {
	deleted := ""
	m := loadedModel(t, sampleIssues(), nil).WithDeleteIssue(func(_ context.Context, id string) error {
		deleted = id
		return nil
	})
	m, _ = send(t, m, "d")
	if m.overlay != overlayConfirm {
		t.Fatalf("d overlay=%v", m.overlay)
	}
	m, _ = send(t, m, "enter") // Enter does not confirm
	if deleted != "" || m.overlay != overlayNone {
		t.Fatalf("enter deleted=%q overlay=%v", deleted, m.overlay)
	}
	m, _ = send(t, m, "d")
	m, _ = send(t, m, "n")
	if deleted != "" {
		t.Fatalf("n deleted %q", deleted)
	}
	m, _ = send(t, m, "d")
	m2, cmd := send(t, m, "y")
	if cmd != nil {
		_ = apply(m2, cmd())
	}
	if deleted != "1" {
		t.Fatalf("y deleted=%q", deleted)
	}
}

func TestHomeGolden(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	for _, tc := range []struct {
		name          string
		width, height int
	}{
		{"80x24", 80, 24}, {"120x35", 120, 35}, {"40x20", 40, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := wsModel(t, tc.width)
			m = apply(m, tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
			got := strings.TrimPrefix(stripANSIForTest(m.View()), "\x1b[2J\x1b[H")
			path := "testdata/golden/home-" + tc.name + ".txt"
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

func TestHomeGoldenDumb(t *testing.T) {
	t.Setenv("TERM", "dumb")
	m := wsModel(t, 80)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	got := strings.TrimPrefix(stripANSIForTest(m.View()), "\x1b[2J\x1b[H")
	path := "testdata/golden/home-80x24-dumb.txt"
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
		t.Errorf("golden mismatch\n--- got ---\n%s\n--- want ---\n%s", got, want)
	}
}

func TestRunsTickRefreshes(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "7")
	if m.currentScreen != ScreenRuns {
		t.Fatalf("screen=%q", m.currentScreen)
	}
	m, cmd := applyCmd(m, runsTickMsg{})
	if cmd == nil {
		t.Fatal("tick returned no cmd (next tick missing)")
	}
}

func applyCmd(m Model, msg tea.Msg) (Model, tea.Cmd) {
	m2, cmd := m.Update(msg)
	return m2.(Model), cmd
}

func TestHomeFocusRailContent(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m, _ = send(t, m, "1") // Home
	if m.homeRail {
		t.Fatal("Home should start in content focus")
	}
	m, _ = send(t, m, "down")
	if m.homeCursor != 1 {
		t.Fatalf("content down: homeCursor=%d, want 1", m.homeCursor)
	}
	m, _ = send(t, m, "tab")
	if !m.homeRail || m.homeRailCursor != 0 {
		t.Fatalf("tab: homeRail=%v cursor=%d", m.homeRail, m.homeRailCursor)
	}
	m, _ = send(t, m, "down")
	m, _ = send(t, m, "down")
	if m.homeRailCursor != 2 || m.homeCursor != 1 {
		t.Fatalf("rail down: railCursor=%d homeCursor=%d", m.homeRailCursor, m.homeCursor)
	}
	m, _ = send(t, m, "enter")
	if m.currentScreen != ScreenInbox {
		t.Fatalf("rail Enter = %q, want inbox", m.currentScreen)
	}
	m, _ = send(t, m, "1")
	m, _ = send(t, m, "tab")
	m, _ = send(t, m, "shift+tab")
	if m.homeRail {
		t.Fatal("shift+tab should return to content")
	}
	m, _ = send(t, m, "esc")
	if !m.homeRail {
		t.Fatal("Esc in content should focus rail")
	}
	m, _ = send(t, m, "3") // digits work from rail
	if m.currentScreen != ScreenInbox {
		t.Fatalf("digit 3 = %q, want inbox", m.currentScreen)
	}
}

func TestHomeStates(t *testing.T) {
	m := wsModel(t, 80)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: []api.Issue{}})
	if v := m.View(); !strings.Contains(v, "Brak issue") || !strings.Contains(v, "Ładowanie…") {
		t.Errorf("empty/loading state:\n%s", v)
	}
	m.wsFetched, m.wsAgents, m.wsRuns = true, nil, nil
	m.wsErr = errString("boom")
	if v := m.View(); !strings.Contains(v, "Brak agentów.") || !strings.Contains(v, "Błąd: boom") || !strings.Contains(v, "stare dane") {
		t.Errorf("error state:\n%s", v)
	}
}

type errString string

func (e errString) Error() string { return string(e) }

func TestHomeStatsLayoutByWidth(t *testing.T) {
	// Spec §2: >=120 three fields, 80-119 two rows (2+1), <80 one per row.
	m := wsModel(t, 80)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	lines := m.homeBodyLines(67, 20) // content width at 80 cols
	if strings.Contains(lines[1], "Aktywne runy") {
		t.Errorf("80: third field should wrap to second row:\n%v", lines[:4])
	}
	if !strings.Contains(lines[3], "Aktywne runy") {
		t.Errorf("80: expected wrapped field on row 3:\n%v", lines[:4])
	}
	lines = m.homeBodyLines(36, 20) // content width at 40 cols
	if strings.Contains(lines[1], "Agenci online") || strings.Contains(lines[2], "Agenci online") {
		t.Errorf("40: fields should be stacked one per row:\n%v", lines[:6])
	}
}
