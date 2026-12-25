package tui

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func detailViewAt(t *testing.T, width, height int) (string, Model) {
	t.Helper()
	m := detailModel(t, sampleDetail(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: width, Height: height})
	return m.renderString(), m
}

func chatModelAt(t *testing.T, width, height int) Model {
	t.Helper()
	m := wsGo(t, wsModel(t, width), "4")
	m = wsGo(t, m, "enter")
	if m.wsMode != wsChatHistory {
		t.Fatalf("chat mode=%v, want wsChatHistory", m.wsMode)
	}
	return apply(m, tea.WindowSizeMsg{Width: width, Height: height})
}

func TestLoomDetailBreakpoints(t *testing.T) {
	for _, tc := range []struct {
		width, height int
		want          []string
		notWant       []string
	}{
		{39, 20, []string{"PRIV-1 First issue", "first comment"}, []string{"[in_progress] · high"}},
		{80, 24, []string{"PRIV-1", "high", "user-1", "first comment", "second comment"}, nil},
		{120, 35, []string{"PRIV-1", "Status: in_progress", "Attachments: 0", "first comment"}, nil},
	} {
		v, _ := detailViewAt(t, tc.width, tc.height)
		plain := ansiRe.ReplaceAllString(v, "")
		for _, w := range tc.want {
			if !strings.Contains(plain, w) {
				t.Errorf("%dx%d: missing %q\n%s", tc.width, tc.height, w, plain)
			}
		}
		for _, w := range tc.notWant {
			if strings.Contains(plain, w) {
				t.Errorf("%dx%d: should drop %q\n%s", tc.width, tc.height, w, plain)
			}
		}
		for _, line := range strings.Split(plain, "\n") {
			if cellWidth(line) > tc.width {
				t.Errorf("%dx%d: line width %d > width: %q", tc.width, tc.height, cellWidth(line), line)
			}
		}
	}
}

func TestLoomDetailPersistentSurface(t *testing.T) {
	_, m := detailViewAt(t, 80, 24)
	if m.loomDetail == nil || m.loomDetail.ls == nil || m.loomDetail.ls.surf == nil {
		t.Fatal("loomDetail not initialized")
	}
	ver := m.loomDetail.ls.surf.Version()
	if got := m.renderString(); strings.TrimPrefix(got, "\x1b[2J\x1b[H") != strings.TrimPrefix(m.renderString(), "\x1b[2J\x1b[H") {
		t.Error("second View with no change differs")
	}
	if m.loomDetail.ls.surf.Version() != ver {
		t.Errorf("no-change View patched: version %d -> %d", ver, m.loomDetail.ls.surf.Version())
	}
	m2, _ := send(t, m, "j")
	_ = m2.renderString()
	if m.loomDetail.ls.surf.Version() != ver+1 {
		t.Errorf("cursor move: version %d -> %d, want +1 Patch", ver, m.loomDetail.ls.surf.Version())
	}
}

func TestLoomDetailMouse(t *testing.T) {
	_, m := detailViewAt(t, 120, 24)
	headerLen := len(m.detailHeaderLines(120 - min(36, 120/4) - 1))
	y := m.bodyTop() + headerLen + 2 // first feed block is 2 lines
	m2, _ := m.Update(mouseMsg{Button: tea.MouseLeft, Action: mousePress, X: 1, Y: y})
	if got := m2.(Model).detailCursor; got != 1 {
		t.Fatalf("click second feed block: detailCursor=%d, want 1", got)
	}
}

// Review major: at >=120 the header/feed wrap on effW (rail reserved),
// so the click handler must use effW too. Description fits on one line
// at 120 but wraps at effW=89, shifting every feed row by one.
func TestLoomDetailMouseWrapsAtEffW(t *testing.T) {
	d := sampleDetail()
	d.Issue.Description = strings.Repeat("word ", 24) // 120 runes: wraps at effW, not at 120
	if len(d.Issue.Description) > 120 {
		d.Issue.Description = d.Issue.Description[:120]
	}
	m := detailModel(t, d, nil)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	effW := 120 - min(36, 120/4) - 1
	if len(m.detailHeaderLines(120)) == len(m.detailHeaderLines(effW)) {
		t.Fatal("test setup: header must wrap differently at 120 vs effW")
	}
	_ = m.renderString()
	// Second feed block (c2) starts after header(effW) + first block (2 lines).
	y := m.bodyTop() + len(m.detailHeaderLines(effW)) + 2
	m2, _ := m.Update(mouseMsg{Button: tea.MouseLeft, Action: mousePress, X: 1, Y: y})
	if got := m2.(Model).detailCursor; got != 1 {
		t.Fatalf("click second block with effW wrap: detailCursor=%d, want 1", got)
	}
}

func TestLoomDetailNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	_, m := detailViewAt(t, 80, 24)
	if rest := strings.TrimPrefix(m.renderString(), "\x1b[2J\x1b[H"); strings.Contains(rest, "\x1b[") {
		t.Errorf("NO_COLOR detail view leaks ESC beyond resize clear: %q", rest)
	}
}

func TestLoomDetailResize80To40(t *testing.T) {
	m := detailModel(t, sampleDetail(), nil)
	_ = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24}).renderString()
	m40 := apply(m, tea.WindowSizeMsg{Width: 40, Height: 20})
	v := m40.renderString()
	if !strings.HasPrefix(v, "\x1b[2J\x1b[H") {
		t.Error("resize View should start with clear")
	}
	plain := ansiRe.ReplaceAllString(strings.TrimPrefix(v, "\x1b[2J\x1b[H"), "")
	if !strings.Contains(plain, "PRIV-1") || !strings.Contains(plain, "first comment") {
		t.Errorf("40-col detail missing content:\n%s", plain)
	}
	for _, line := range strings.Split(plain, "\n") {
		if cellWidth(line) > 40 {
			t.Errorf("40-col line width %d > 40: %q", cellWidth(line), line)
		}
	}
}

func TestLoomChatPersistentSurface(t *testing.T) {
	m := chatModelAt(t, 80, 24)
	_ = m.renderString()
	if m.loomChat == nil || m.loomChat.ls == nil || m.loomChat.ls.surf == nil {
		t.Fatal("loomChat not initialized")
	}
	ver := m.loomChat.ls.surf.Version()
	_ = m.renderString()
	if m.loomChat.ls.surf.Version() != ver {
		t.Errorf("no-change chat View patched: version %d -> %d", ver, m.loomChat.ls.surf.Version())
	}
}

func TestLoomWSDetailPersistentSurface(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "5")
	m = wsGo(t, m, "enter")
	if m.wsMode != wsAgentDetail {
		t.Fatalf("mode=%v, want wsAgentDetail", m.wsMode)
	}
	_ = m.renderString()
	ls := m.loomWSDetail[ScreenAgents]
	if ls == nil || ls.surf == nil {
		t.Fatal("loomWSDetail[Agents] not initialized")
	}
	ver := ls.surf.Version()
	_ = m.renderString()
	if ls.surf.Version() != ver {
		t.Errorf("no-change agent detail View patched: version %d -> %d", ver, ls.surf.Version())
	}
	if !strings.Contains(m.renderString(), "Alpha") {
		t.Errorf("agent detail missing content:\n%s", m.renderString())
	}
}

func TestLoomDetailGolden(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
	}{
		{"80x24", 80, 24}, {"40x20", 40, 20}, {"120x35", 120, 35}, {"80x24-dumb", 80, 24},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if strings.HasSuffix(tc.name, "-dumb") {
				t.Setenv("TERM", "dumb")
			}
			v, _ := detailViewAt(t, tc.width, tc.height)
			got := strings.TrimPrefix(stripANSIForTest(v), "\x1b[2J\x1b[H")
			path := "testdata/golden/detail-" + tc.name + ".txt"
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

func TestLoomChatGolden(t *testing.T) {
	for _, tc := range []struct {
		name          string
		width, height int
	}{
		{"80x24", 80, 24}, {"40x20", 40, 20}, {"120x35", 120, 35}, {"80x24-dumb", 80, 24},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if strings.HasSuffix(tc.name, "-dumb") {
				t.Setenv("TERM", "dumb")
			}
			m := chatModelAt(t, tc.width, tc.height)
			got := strings.TrimPrefix(stripANSIForTest(m.renderString()), "\x1b[2J\x1b[H")
			path := "testdata/golden/chat-" + tc.name + ".txt"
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

func BenchmarkLoomDetailBodyNoChange(b *testing.B) {
	m := detailModel(&testing.T{}, sampleDetail(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_ = m.renderString() // warm the persistent surface
	b.ReportAllocs()
	for range b.N {
		_ = m.loomDetailBody(80, 21)
	}
}

func BenchmarkLoomChatBodyNoChange(b *testing.B) {
	m := wsGo(&testing.T{}, wsModel(&testing.T{}, 80), "5")
	m = wsGo(&testing.T{}, m, "enter")
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_ = m.renderString() // warm the persistent surface
	b.ReportAllocs()
	for range b.N {
		_ = m.loomChatBody(80, 21)
	}
}

func TestWindowDetailFeedRail(t *testing.T) {
	_, m := detailViewAt(t, 120, 35)
	if m.windows == nil {
		t.Fatal("no window registry")
	}
	rail, ok := m.windows.Rect(WinRail)
	if !ok || rail.Min.X != 120-min(36, 120/4) || rail.Max.X != 120 {
		t.Fatalf("rail rect %+v ok=%v", rail, ok)
	}
	feed, ok := m.windows.Rect(WinFeed)
	if !ok || feed.Max.X != 120-min(36, 120/4) {
		t.Fatalf("feed rect %+v ok=%v", feed, ok)
	}
	if r, ok := m.windows.RowRectAt(m.detailOffset, m.detailOffset, len(m.detailHeaderLines(m.detailEffWidth(120)))); !ok || r.Min.Y != feed.Min.Y+len(m.detailHeaderLines(m.detailEffWidth(120))) {
		t.Fatalf("RowRectAt %+v ok=%v", r, ok)
	}
	_, m80 := detailViewAt(t, 80, 24)
	if _, ok := m80.windows.Rect(WinRail); ok {
		t.Error("rail rect should be absent at 80")
	}
	// Rail click is read-only: cursor unchanged.
	y := m.bodyTop() + len(m.detailHeaderLines(m.detailEffWidth(120)))
	m2, _ := m.Update(mouseMsg{Button: tea.MouseLeft, Action: mousePress, X: 110, Y: y})
	if got := m2.(Model).detailCursor; got != m.detailCursor {
		t.Errorf("rail click changed cursor to %d", got)
	}
}

func TestLoomDetailRailSeparatePatch(t *testing.T) {
	m := detailModel(t, sampleDetail(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	_ = m.renderString()
	if ver := m.loomDetail.ls.surf.Version(); ver != 3 {
		t.Fatalf("first 120 View version %d, want 3 (lines + rail + railW patches)", ver)
	}
	_ = m.renderString()
	if ver := m.loomDetail.ls.surf.Version(); ver != 3 {
		t.Fatalf("no-change View version %d, want 3", ver)
	}
}

func TestLoomDetailResizeClampsOffset(t *testing.T) {
	m := detailModel(t, sampleDetail(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_ = m.renderString()
	m.detailOffset = 100
	m40 := apply(m, tea.WindowSizeMsg{Width: 40, Height: 20})
	if m40.detailOffset > len(m40.feedBlocks(m40.detailEffWidth(40), false)) {
		t.Errorf("detailOffset %d not clamped at 40", m40.detailOffset)
	}
	_ = m40.renderString()
}

func TestLoomChatResizeClampsScroll(t *testing.T) {
	m := chatModelAt(t, 80, 24)
	m.wsScroll = 100
	m40 := apply(m, tea.WindowSizeMsg{Width: 40, Height: 20})
	if max := m40.wsMaxScroll(); m40.wsScroll > max {
		t.Errorf("wsScroll %d > max %d at 40", m40.wsScroll, max)
	}
	_ = m40.renderString()
}

func TestLoomDetailTabCyclesFocus(t *testing.T) {
	t.Setenv("MULTICATUI_ICONS", "unicode")
	_, m := detailViewAt(t, 80, 24)
	want := []WindowID{WinFeed, WinHeader, WinTabbar}
	for _, w := range want {
		m2, _ := send(t, m, "tab")
		m = m2
		if m.winFocus != w {
			t.Fatalf("Tab focus %q, want %q", m.winFocus, w)
		}
		if m.view != viewDetail {
			t.Fatalf("Tab changed view to %v", m.view)
		}
	}
	before := m.currentScreen
	m2, _ := send(t, m, "shift+tab")
	if m2.currentScreen == before {
		t.Fatalf("Shift+Tab on tabbar did not switch screen")
	}
	if v := ansiRe.ReplaceAllString(m.renderString(), ""); !strings.Contains(v, "▸ ") {
		t.Errorf("focused detail view missing ▸ marker:\n%s", v)
	}
}

func TestLoomChatTabCyclesFocus(t *testing.T) {
	m := chatModelAt(t, 80, 24)
	for _, w := range []WindowID{WinHeader, WinTabbar} {
		m2, _ := send(t, m, "tab")
		m = m2
		if m.winFocus != w {
			t.Fatalf("Tab focus %q, want %q", m.winFocus, w)
		}
		if m.wsMode != wsChatHistory {
			t.Fatalf("Tab changed wsMode to %v", m.wsMode)
		}
	}
	// Tab on the tabbar switches screens (same as lists/detail).
	before := m.currentScreen
	m2, _ := send(t, m, "tab")
	if m2.currentScreen == before {
		t.Fatalf("Tab on tabbar did not switch screen (still %v)", before)
	}
}

func TestLoomDetailRailWidthResize120To144(t *testing.T) {
	m := detailModel(t, sampleDetail(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	_ = m.renderString()
	ver := m.loomDetail.ls.surf.Version()
	m144 := apply(m, tea.WindowSizeMsg{Width: 144, Height: 24})
	v := ansiRe.ReplaceAllString(m144.renderString(), "")
	if m144.loomDetail.ls.surf.Version() <= ver {
		t.Errorf("resize 120->144 did not patch railW (version %d -> %d)", ver, m144.loomDetail.ls.surf.Version())
	}
	// railW at 144 is 36: "Status:" starts at column 144-36=108 (0-based).
	line := strings.Split(v, "\n")[3]
	if idx := strings.Index(line, "Status:"); idx != 110 { // root modal inset 2 + feed 108
		t.Errorf("Status: at column %d, want 109 (line %q)", idx, line)
	}
}
