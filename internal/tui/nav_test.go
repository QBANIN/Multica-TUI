package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestSwitchByNumberAndTab(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m, _ = m.gotoScreen(ScreenMyIssues) // My issues is Tab-only (not in rail)
	if m.currentScreen != ScreenMyIssues {
		t.Fatalf("gotoScreen My issues = %q", m.currentScreen)
	}
	if !strings.Contains(m.View(), "My issues") {
		t.Errorf("my-issues view missing:\n%s", m.View())
	}
	// Tab cycles window focus first; the tabbar Tab switches screens.
	for range 3 {
		m, _ = send(t, m, "tab")
	}
	if m.currentScreen != ScreenInbox {
		t.Fatalf("Tab screen = %q", m.currentScreen)
	}
	for range 3 {
		m, _ = send(t, m, "shift+tab")
	}
	if m.currentScreen != ScreenMyIssues {
		t.Fatalf("Shift+Tab screen = %q", m.currentScreen)
	}
	m, _ = send(t, m, "8")
	if m.currentScreen != ScreenProjects {
		t.Fatalf("key 8 screen = %q", m.currentScreen)
	}
	for range 3 { // focus cycle, then tabbar Tab switches
		m, _ = send(t, m, "tab")
	}
	if m.currentScreen != ScreenDocs {
		t.Fatalf("Tab to docs = %q", m.currentScreen)
	}
	for range 3 {
		m, _ = send(t, m, "tab")
	}
	if m.currentScreen != ScreenSkills {
		t.Fatalf("Tab to skills = %q", m.currentScreen)
	}
	for range 3 {
		m, _ = send(t, m, "tab")
	}
	if m.currentScreen != ScreenRuntimes {
		t.Fatalf("Tab to runtimes = %q", m.currentScreen)
	}
}

func TestSwitchToDetailOpensSelected(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m, _ = send(t, m, "j")
	m, _ = send(t, m, "enter")
	m, _ = send(t, m, "enter") // promote floating detail
	if m.view != viewDetail || m.detailID != "2" {
		t.Fatalf("enter: view=%v detailID=%q", m.view, m.detailID)
	}
	m, _ = send(t, m, "b")
	if m.currentScreen != ScreenIssues || m.cursor != 1 {
		t.Fatalf("b back: screen=%q cursor=%d", m.currentScreen, m.cursor)
	}
}

func TestBackForwardRestoresCursorScrollFilter(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m, _ = send(t, m, "j")
	m, _ = send(t, m, "f")
	m, _ = send(t, m, "down")
	m, _ = send(t, m, "down") // in_progress (index 2)
	m, _ = send(t, m, " ")    // toggle in draft
	m, _ = send(t, m, "enter")
	if !m.filters.Status["in_progress"] || m.cursor != 0 {
		t.Fatalf("setup filter=%v cursor=%d", m.filters.Status, m.cursor)
	}
	m, _ = send(t, m, "1")
	m, _ = send(t, m, "b")
	if m.currentScreen != ScreenIssues || !m.filters.Status["in_progress"] {
		t.Fatalf("back: screen=%q filter=%v", m.currentScreen, m.filters.Status)
	}
	m, _ = send(t, m, "B")
	if m.currentScreen != ScreenHome {
		t.Fatalf("forward screen = %q", m.currentScreen)
	}
	m, _ = send(t, m, "esc")
	if m.currentScreen != ScreenIssues || !m.filters.Status["in_progress"] {
		t.Fatalf("Esc back: screen=%q filter=%v", m.currentScreen, m.filters.Status)
	}
}

func TestBackForwardRestoresScroll(t *testing.T) {
	issues := make([]api.Issue, 30)
	for i := range issues {
		issues[i] = api.Issue{ID: string(rune('a' + i%26)), Identifier: "PRIV-X", Title: "issue", Status: "todo"}
	}
	m := loadedModel(t, issues, nil)
	m, _ = send(t, m, "pgdown") // cursor 21, offset 1
	m, _ = send(t, m, "1")
	m, _ = send(t, m, "b")
	if m.cursor != 21 || m.offset != 1 {
		t.Fatalf("back restored cursor=%d offset=%d, want 21/1", m.cursor, m.offset)
	}
}

func TestMouseTabClickAndDoubleClick(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	rects := m.tabRects()
	var agents tabRect
	for _, r := range rects {
		if r.id == ScreenAgents {
			agents = r
		}
	}
	m = apply(m, tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: agents.x0 + 1, Y: 1})
	if m.currentScreen != ScreenAgents {
		t.Fatalf("tab click screen = %q", m.currentScreen)
	}
	m, _ = send(t, m, "b") // back; at 120 cols the tab bar is anchored, Issues may be scrolled out
	if m.currentScreen != ScreenIssues {
		t.Fatalf("back screen = %q", m.currentScreen)
	}
	m = apply(m, tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: 5})
	if m.cursor != 1 || m.view != viewList {
		t.Fatalf("single click cursor=%d view=%v", m.cursor, m.view)
	}
	m = apply(m, tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 20, Y: 5})
	if m.view != viewDetail || m.detailID != "2" {
		t.Fatalf("double-click (different X, same row) view=%v detailID=%q", m.view, m.detailID)
	}
}

func TestMouseNonActionableNoOp(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	for _, msg := range []tea.MouseMsg{
		{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: 0},
		{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: 23},
		{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: 10},
		{Button: tea.MouseButtonRight, Action: tea.MouseActionPress, X: 1, Y: 2},
	} {
		m = apply(m, msg)
		if m.overlay == overlaySearch {
			m, _ = send(t, m, "esc") // footer click opens search; close it
		}
		if m.cursor != 0 || m.currentScreen != ScreenIssues {
			t.Fatalf("msg %+v changed state: cursor=%d screen=%q", msg, m.cursor, m.currentScreen)
		}
	}
	m, _ = send(t, m, "1")
	m = apply(m, tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	if m.cursor != 0 || m.currentScreen != ScreenHome {
		t.Fatalf("wheel on placeholder: cursor=%d screen=%q", m.cursor, m.currentScreen)
	}
}

func TestTabBarAbsentBelow80PresentAt80(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 39, Height: 24})
	if v := m.View(); strings.Contains(stripANSIForTest(v), "Issues│Detail") {
		t.Errorf("39-col view should have no tab bar:\n%s", v)
	}
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 24})
	if v := m.View(); strings.Contains(stripANSIForTest(v), "Issues│Detail") {
		t.Errorf("79-col view should have no tab bar:\n%s", v)
	}
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	if v := m.View(); !strings.Contains(stripANSIForTest(v), "▸") || strings.Contains(stripANSIForTest(v), "Issues│Detail") {
		t.Errorf("80-col view should have rail, not tab bar:\n%s", v)
	}
}

func TestEveryScreenClickableAt80(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	for _, s := range RegisteredScreens() {
		m2, _ := m.gotoScreen(s.ID)
		m = m2
		m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
		var rect *tabRect
		for i, r := range m.tabRects() {
			if r.id == s.ID {
				rect = &m.tabRects()[i]
			}
		}
		if rect == nil || rect.x1 > 80 {
			t.Fatalf("screen %q not clickable at 80: rect=%+v", s.ID, rect)
		}
		m = apply(m, tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: rect.x0, Y: 1})
		if m.currentScreen != s.ID {
			t.Fatalf("click %q -> %q", s.ID, m.currentScreen)
		}
	}
}

func TestTabWindowSlidesAtNarrowWidth(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	for _, want := range RegisteredScreens()[1:] {
		found := false
		for _, r := range m.tabRects() {
			if r.id == want.ID {
				m = apply(m, tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: r.x0, Y: 1})
				found = true
				break
			}
		}
		if !found {
			t.Fatalf("screen %q not in tab window from %q: %+v", want.ID, m.currentScreen, m.tabRects())
		}
		if m.currentScreen != want.ID {
			t.Fatalf("click %q -> %q", want.ID, m.currentScreen)
		}
	}
}

func TestSwitchByNumberBeyondRegistryAndForwardCleared(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m, _ = m.switchByNumber(99)
	if m.currentScreen != ScreenIssues || !strings.Contains(m.View(), "No screen 99") {
		t.Fatalf("switchByNumber(99): screen=%q", m.currentScreen)
	}
	m, _ = send(t, m, "3")
	m, _ = send(t, m, "b")
	m, _ = send(t, m, "1")
	m, _ = send(t, m, "B")
	if m.currentScreen != ScreenHome {
		t.Fatalf("B after fresh switch moved to %q", m.currentScreen)
	}
}

func TestNoColorEnvNoTabBarAt39(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := NewModel(fakeFetch(sampleIssues(), nil), "")
	m = apply(m, tea.WindowSizeMsg{Width: 39, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	v := m.View()
	if strings.Contains(v, "│Detail") || strings.Contains(v, "\x1b[") {
		t.Errorf("NO_COLOR 39-col view should be plain, no tab bar:\n%q", v)
	}
	if !strings.Contains(v, "PRIV-1") {
		t.Errorf("NO_COLOR view missing rows:\n%s", v)
	}
}
