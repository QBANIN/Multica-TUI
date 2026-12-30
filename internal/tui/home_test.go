package tui

import (
	"context"

	"github.com/QBANIN/multicatui/internal/api"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestHomeInitialAndDigits(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	// loadedModel navigates to Issues; Home is digit 1.
	m, _ = send(t, m, "1")
	if m.currentScreen != ScreenHome {
		t.Fatalf("digit 1 = %q, want home", m.currentScreen)
	}
	if v := m.renderString(); !strings.Contains(v, "Home") || !strings.Contains(v, "My issues") {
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
	if m.overlay != overlayWorkspace || !strings.Contains(m.renderString(), "Workspaces") {
		t.Fatalf("ctrl+w overlay=%v view:\n%s", m.overlay, m.renderString())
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
		{"80x24", 80, 24}, {"120x35", 120, 35},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := wsModel(t, tc.width)
			m = apply(m, tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
			got := strings.TrimPrefix(stripANSIForTest(m.renderString()), "\x1b[2J\x1b[H")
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
	got := strings.TrimPrefix(stripANSIForTest(m.renderString()), "\x1b[2J\x1b[H")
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

func TestHomeGolden40x20(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := wsModel(t, 40)
	m = apply(m, tea.WindowSizeMsg{Width: 40, Height: 20})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	got := strings.TrimPrefix(stripANSIForTest(m.renderString()), "\x1b[2J\x1b[H")
	path := "testdata/golden/home-40x20.txt"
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

func TestRailGroupsMatchRailScreens(t *testing.T) {
	var got []ScreenID
	for _, g := range railGroups {
		if g.title == "" || len(g.entries) == 0 {
			t.Errorf("empty rail group %+v", g)
		}
		for _, e := range g.entries {
			if e.desc == "" || e.short == "" || len([]rune(e.short)) > 28 {
				t.Errorf("entry %v desc=%q short=%q", e.id, e.desc, e.short)
			}
			got = append(got, e.id)
		}
	}
	if len(got) != len(railScreens) {
		t.Fatalf("railGroups has %d entries, railScreens %d", len(got), len(railScreens))
	}
	for i := range got {
		if got[i] != railScreens[i] {
			t.Fatalf("railGroups order %v != railScreens %v", got, railScreens)
		}
	}
	if railWidth(120) != 36 || railWidth(80) != 28 || railWidth(79) != 0 {
		t.Errorf("railWidth = %d/%d/%d, want 36/28/0", railWidth(120), railWidth(80), railWidth(79))
	}
	// Selected marker without colour: ▸ on the current screen only.
	m := wsModel(t, 120)
	lines := railLines(m, 120, 0)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "PRACA") || !strings.Contains(joined, "EKIPA I PRACE") {
		t.Errorf("rail missing group headers:\n%s", joined)
	}
	if !strings.Contains(joined, "▸ 1") {
		t.Errorf("rail missing selected marker:\n%s", joined)
	}
}

func TestHomeSectionErrorStates(t *testing.T) {
	m := wsModel(t, 80)
	lines := m.homeBodyLines(47, 24)
	if !strings.Contains(strings.Join(lines, "\n"), "Agents: loading…") {
		t.Errorf("loading agents state missing:\n%s", strings.Join(lines, "\n"))
	}
	m2 := m
	m2.loading, m2.fetched = false, true
	m2.err = context.DeadlineExceeded
	m2.wsErr, m2.wsAgentsErr = context.DeadlineExceeded, true
	lines = m2.homeBodyLines(47, 24)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "! Błąd wczytywania issue · r retry") || !strings.Contains(joined, "! Błąd wczytywania agentów · r retry") {
		t.Errorf("section error states missing:\n%s", joined)
	}
}

func TestHomeStaleDataWithErrors(t *testing.T) {
	m := wsModel(t, 80)
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	m.issues[0].UpdatedAt = "2026-12-26T10:00:00Z"
	m.err, m.wsErr, m.wsAgentsErr = context.DeadlineExceeded, context.DeadlineExceeded, true
	m.wsAgents = []api.Agent{{ID: "a1", Name: "Muse", RuntimeAvailability: "online"}}
	joined := strings.Join(m.homeBodyLines(79, 35), "\n")
	if !strings.Contains(joined, "· stare dane z 2026-12-26") || !strings.Contains(joined, "· stale") {
		t.Errorf("stale markers missing:\n%s", joined)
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
