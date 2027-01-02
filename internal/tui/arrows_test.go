package tui

import (
	"os"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

// Arrow keys must be aliases of j/k/h/l on every list, not just some.
func TestArrowsIssuesList(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 24}) // <80: arrows move cursor / switch screens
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
	if !m5.submenuOpen {
		t.Fatalf("right: submenu not open (screen=%q)", m5.currentScreen)
	}
	m5, _ = send(t, m5, "right") // select area first entry
	if m5.currentScreen != ScreenHome {
		t.Fatalf("submenu select: screen=%q, want home", m5.currentScreen)
	}
}

func TestArrowsHome(t *testing.T) {
	m := newModel(fakeFetch(sampleIssues(), nil), "https://api.multica.ai", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 24}) // <80: arrows move cursor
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
	m := wsGo(t, wsModel(t, 120), "5")                     // Agents
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 24}) // <80: arrows move cursor / switch screens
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
	if !m5.submenuOpen {
		t.Fatalf("right: submenu not open (screen=%q)", m5.currentScreen)
	}
	m5, _ = send(t, m5, "right") // select area first entry (Chat)
	if m5.currentScreen != ScreenChat {
		t.Fatalf("submenu select: screen=%q, want chat", m5.currentScreen)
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
	if m3.detailTab != 2 {
		t.Fatalf("l: detailTab=%d, want 2 (Right alias)", m3.detailTab)
	}
	m4, _ := send(t, m, "left")
	if m4.detailTab != (m.detailTab+4)%5 {
		t.Fatalf("left: detailTab=%d, want %d", m4.detailTab, (m.detailTab+4)%5)
	}
	m5, _ := send(t, m, "down")
	if m5.detailCursor != m.detailCursor+1 {
		t.Fatalf("down: detailCursor=%d, want %d", m5.detailCursor, m.detailCursor+1)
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
	m2, _ := m.handlePreviewKey(keyMsg{s: "right"})
	if m2.preview.index != 1 {
		t.Fatalf("right: index=%d, want 1", m2.preview.index)
	}
	m3, _ := m2.handlePreviewKey(keyMsg{s: "h"})
	if m3.preview.index != 0 {
		t.Fatalf("h: index=%d, want 0", m3.preview.index)
	}
}

func TestArrowsHomeLeftRight(t *testing.T) {
	m := newModel(fakeFetch(sampleIssues(), nil), "https://api.multica.ai", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 24}) // <80: arrows switch screens
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	m2, _ := send(t, m, "right")
	if !m2.submenuOpen {
		t.Fatal("right: submenu not open on narrow terminal")
	}
	m3, _ := send(t, m2, "left")
	if m3.submenuOpen || m3.currentScreen != ScreenHome {
		t.Fatalf("left: open=%v screen=%q, want closed/Home", m3.submenuOpen, m3.currentScreen)
	}
}

func TestArrowsWorkspaceFilter(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "5") // Agents
	m, _ = send(t, m, "f")
	if m.overlay != overlayFilter {
		t.Fatalf("overlay=%v, want overlayFilter", m.overlay)
	}
	m2, _ := send(t, m, "right")
	if m2.filterCursor != 1 {
		t.Fatalf("right: filterCursor=%d, want 1", m2.filterCursor)
	}
	m3, _ := send(t, m2, "left")
	if m3.filterCursor != 0 {
		t.Fatalf("left: filterCursor=%d, want 0", m3.filterCursor)
	}
}

func TestArrowsPickerEnterDir(t *testing.T) {
	dir := t.TempDir()
	sub := dir + "/sub"
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	m := Model{picker: true, pickerDir: dir, pickerEntries: []pickerEntry{{Name: "sub", Path: sub, IsDir: true}}}
	m2, _ := m.handlePickerKey("l")
	if m2.pickerDir != sub {
		t.Fatalf("l: pickerDir=%q, want %q", m2.pickerDir, sub)
	}
	m3, _ := m.handlePickerKey("right")
	if m3.pickerDir != sub {
		t.Fatalf("right: pickerDir=%q, want %q", m3.pickerDir, sub)
	}
}

func TestArrowsChipFocus(t *testing.T) {
	m := Model{view: viewDetail, detailMode: detailComposer, chipFocus: true,
		attach: ComposerState{Chips: []AttachmentChip{{Path: "a"}, {Path: "b"}}}}
	m2, _ := send(t, m, "l")
	if m2.attach.Chips[0].Path != "b" || m2.attach.Chips[1].Path != "a" {
		t.Fatalf("l: chips=%+v, want swapped", m2.attach.Chips)
	}
	m3, _ := send(t, m2, "h")
	if m3.attach.Chips[0].Path != "a" {
		t.Fatalf("h: chips=%+v, want swapped back", m3.attach.Chips)
	}
}

func TestArrowsPreviewPan(t *testing.T) {
	m := Model{preview: previewState{open: true, atts: []api.Attachment{{Filename: "a.png"}}, zoom: 100, kittyID: 1, focusPane: true, img: pngImg(t), proto: DetectImageProtocol(os.Getenv, 40)}, width: 80, height: 24}
	m2, _ := sendKey(m, "l")
	if m2.preview.panX != 1 {
		t.Fatalf("l: panX=%d, want 1", m2.preview.panX)
	}
	m3, _ := sendKey(m2, "h")
	if m3.preview.panX != 0 {
		t.Fatalf("h: panX=%d, want 0", m3.preview.panX)
	}
}

func TestArrowsProjectsAddIssueJK(t *testing.T) {
	m := projModel(t)
	m = wsGo(t, m, "enter")
	m = wsGo(t, m, "+")
	m2, _ := send(t, m, "j")
	if m2.wsCursor != 1 {
		t.Fatalf("j: wsCursor=%d, want 1", m2.wsCursor)
	}
	m3, _ := send(t, m2, "k")
	if m3.wsCursor != 0 {
		t.Fatalf("k: wsCursor=%d, want 0", m3.wsCursor)
	}
}

func TestArrowsSquadAddMemberJK(t *testing.T) {
	m := sqModel(t)
	m = wsGo(t, m, "enter") // squad detail
	m = wsGo(t, m, "+")
	if m.wsMode != wsSquadAddMember {
		t.Fatalf("wsMode=%v, want wsSquadAddMember", m.wsMode)
	}
	m2, _ := send(t, m, "j")
	if m2.sqPickCursor != 1 {
		t.Fatalf("j: sqPickCursor=%d, want 1", m2.sqPickCursor)
	}
	m3, _ := send(t, m2, "k")
	if m3.sqPickCursor != 0 {
		t.Fatalf("k: sqPickCursor=%d, want 0", m3.sqPickCursor)
	}
}
