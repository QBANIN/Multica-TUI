package tui

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Arrow keys must be aliases of j/k/h/l on every list, not just some.
func TestArrowsIssuesList(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m2, _ := send(t, m, "down")
	if m2.cursor != 1 {
		t.Fatalf("down: cursor=%d, want 1", m2.cursor)
	}
	m3, _ := send(t, m2, "up")
	if m3.cursor != 0 {
		t.Fatalf("up: cursor=%d, want 0", m3.cursor)
	}
	// h/l switch screens, same as Shift+Tab/Tab.
	m4, _ := send(t, m, "left")
	if m4.currentScreen == m.currentScreen {
		t.Fatalf("left: still on %q", m4.currentScreen)
	}
	m5, _ := send(t, m4, "right")
	if m5.currentScreen != m.currentScreen {
		t.Fatalf("right: screen=%q, want %q", m5.currentScreen, m.currentScreen)
	}
}

func TestArrowsHome(t *testing.T) {
	m := newModel(fakeFetch(sampleIssues(), nil), "https://api.multica.ai", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	m2, _ := send(t, m, "down")
	if m2.homeCursor != 1 {
		t.Fatalf("down: homeCursor=%d, want 1", m2.homeCursor)
	}
	m3, _ := send(t, m2, "up")
	if m3.homeCursor != 0 {
		t.Fatalf("up: homeCursor=%d, want 0", m3.homeCursor)
	}
}

func TestArrowsWorkspaceListAndDetailTab(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "5") // Agents
	if m.currentScreen != ScreenAgents {
		t.Fatalf("screen=%q", m.currentScreen)
	}
	m2, _ := send(t, m, "down")
	if m2.wsCursor != 1 {
		t.Fatalf("down: wsCursor=%d, want 1", m2.wsCursor)
	}
	m3, _ := send(t, m2, "up")
	if m3.wsCursor != 0 {
		t.Fatalf("up: wsCursor=%d, want 0", m3.wsCursor)
	}
	m4, _ := send(t, m, "left")
	if m4.currentScreen == ScreenAgents {
		t.Fatalf("left: still on Agents")
	}
	m5, _ := send(t, m4, "right")
	if m5.currentScreen != m.currentScreen {
		t.Fatalf("right: screen=%q, want %q", m5.currentScreen, m.currentScreen)
	}
	// Detail: left/right toggle the tab, like 'a'.
	d := wsGo(t, m, "enter")
	if d.wsMode != wsAgentDetail {
		t.Fatalf("wsMode=%v, want wsAgentDetail", d.wsMode)
	}
	tab := d.wsTab
	d2, _ := send(t, d, "right")
	if d2.wsTab == tab {
		t.Fatalf("right: wsTab=%d, want toggle from %d", d2.wsTab, tab)
	}
	d3, _ := send(t, d2, "h")
	if d3.wsTab != tab {
		t.Fatalf("h: wsTab=%d, want %d", d3.wsTab, tab)
	}
}

func TestArrowsDetailTab(t *testing.T) {
	m := detailModel(t, sampleDetail(), nil)
	m2, _ := send(t, m, "right")
	if m2.detailTab == m.detailTab {
		t.Fatalf("right: detailTab=%d, want toggle", m2.detailTab)
	}
	m3, _ := send(t, m2, "l")
	if m3.detailTab != m.detailTab {
		t.Fatalf("l: detailTab=%d, want %d", m3.detailTab, m.detailTab)
	}
	m4, _ := send(t, m, "down")
	if m4.detailCursor != m.detailCursor+1 {
		t.Fatalf("down: detailCursor=%d, want %d", m4.detailCursor, m.detailCursor+1)
	}
}

func TestArrowsFilterDim(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m, _ = send(t, m, "f")
	if m.overlay != overlayFilter {
		t.Fatalf("overlay=%v, want overlayFilter", m.overlay)
	}
	dim := m.filterDim
	m2, _ := send(t, m, "right")
	if m2.filterDim == dim {
		t.Fatalf("right: filterDim=%d, want change", m2.filterDim)
	}
	m3, _ := send(t, m2, "left")
	if m3.filterDim != dim {
		t.Fatalf("left: filterDim=%d, want %d", m3.filterDim, dim)
	}
}

func TestArrowsPreviewSelect(t *testing.T) {
	m := Model{preview: previewState{open: true, atts: []api.Attachment{{Filename: "a.png"}, {Filename: "b.png"}}, index: 0}, width: 80, height: 24}
	m2, _ := m.handlePreviewKey(keyMsg("right"))
	if m2.preview.index != 1 {
		t.Fatalf("right: index=%d, want 1", m2.preview.index)
	}
	m3, _ := m2.handlePreviewKey(keyMsg("h"))
	if m3.preview.index != 0 {
		t.Fatalf("h: index=%d, want 0", m3.preview.index)
	}
}
