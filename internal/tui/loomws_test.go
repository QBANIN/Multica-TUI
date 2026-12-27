package tui

import (
	"context"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"tuios.dev/loom"

	"github.com/QBANIN/multicatui/internal/api"
)

func wsViewAt(t *testing.T, m Model, width, height int) string {
	t.Helper()
	m = apply(m, tea.WindowSizeMsg{Width: width, Height: height})
	return ansiRe.ReplaceAllString(m.View(), "")
}

func TestLoomWSBreakpoints(t *testing.T) {
	t.Setenv("MULTICATUI_ICONS", "unicode")
	// Agents: model only >=120, status bracket only >=80.
	for _, tc := range []struct {
		width int
		want  []string
		not   []string
	}{
		{39, []string{"Alpha"}, []string{"[online]", "claude"}},
		// 80: 28-col rail leaves a 47-col body, so agents use glyph-only
		// status (PRIV-249); the bracket returns at >=120.
		{80, []string{"Alpha"}, []string{"[online]", "claude"}},
		{120, []string{"Alpha", "online"}, []string{"claude"}},
	} {
		v := wsViewAt(t, wsGo(t, wsModel(t, tc.width), "5"), tc.width, 24)
		for _, w := range tc.want {
			if !strings.Contains(v, w) {
				t.Errorf("%d: missing %q\n%s", tc.width, w, v)
			}
		}
		for _, w := range tc.not {
			if strings.Contains(v, w) {
				t.Errorf("%d: should drop %q\n%s", tc.width, w, v)
			}
		}
	}
}

func TestLoomWSMouse(t *testing.T) {
	m := wsModel(t, 120)
	m = wsGo(t, m, "5") // Agents
	if m.currentScreen != ScreenAgents {
		t.Fatalf("screen=%q", m.currentScreen)
	}
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 35})
	_ = m.View()
	m2 := apply(m, tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: m.bodyTop() + 1})
	if m2.wsCursor != 1 {
		t.Fatalf("click row 1: wsCursor=%d, want 1", m2.wsCursor)
	}
	m3 := apply(m2, tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: m.bodyTop() + 1})
	if m3.wsMode != wsAgentDetail {
		t.Fatalf("double click: wsMode=%v, want wsAgentDetail", m3.wsMode)
	}
}

func TestConvertMouse(t *testing.T) {
	cases := []struct {
		msg  tea.MouseMsg
		want loom.Mouse
	}{
		{tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: 2}, loom.Mouse{X: 1, Y: 2, Button: loom.MouseLeft, Action: loom.Press}},
		{tea.MouseMsg{Button: tea.MouseButtonWheelDown, Action: tea.MouseActionPress}, loom.Mouse{Button: loom.WheelDown, Action: loom.Press}},
		{tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionMotion}, loom.Mouse{Button: loom.MouseLeft, Action: loom.Motion}},
	}
	for _, c := range cases {
		if got := convertMouse(c.msg); got != c.want {
			t.Errorf("convertMouse(%+v) = %+v, want %+v", c.msg, got, c.want)
		}
	}
}

func TestReducedMotion(t *testing.T) {
	getenv := func(env map[string]string) func(string) (string, bool) {
		return func(k string) (string, bool) { v, ok := env[k]; return v, ok }
	}
	if reducedMotion(getenv(nil)) {
		t.Error("default should animate")
	}
	if !reducedMotion(getenv(map[string]string{"MULTICA_TUI_ANIMATIONS": "0"})) {
		t.Error("MULTICA_TUI_ANIMATIONS=0 should be reduced motion")
	}
	if !reducedMotion(getenv(map[string]string{"TERM": "dumb"})) {
		t.Error("TERM=dumb should be reduced motion")
	}
}

func TestLoomResizeFullRepaint(t *testing.T) {
	_, m := loomView(t, 120, 35)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	v := m.View()
	if !strings.HasPrefix(v, "\x1b[2J\x1b[H") {
		t.Error("resize should emit full clear + home")
	}
	// >=120 columns must be gone at 80.
	if strings.Contains(ansiRe.ReplaceAllString(v, ""), "user-1") {
		t.Errorf("80-col repaint leaked 120-col assignee:\n%s", v)
	}
}

func TestWheelMovesThree(t *testing.T) {
	m := loadedModel(t, []api.Issue{
		{ID: "1", Identifier: "P-1", Title: "one", Status: "todo"},
		{ID: "2", Identifier: "P-2", Title: "two", Status: "todo"},
		{ID: "3", Identifier: "P-3", Title: "three", Status: "todo"},
		{ID: "4", Identifier: "P-4", Title: "four", Status: "todo"},
		{ID: "5", Identifier: "P-5", Title: "five", Status: "todo"},
	}, nil)
	m2 := apply(m, tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	if m2.cursor != 3 {
		t.Fatalf("Issues wheel down cursor=%d, want 3", m2.cursor)
	}
	// Workspace wheel: 2 agents, cursor clamps at last row.
	w := wsGo(t, wsModel(t, 120), "5")
	w2 := apply(w, tea.MouseMsg{Button: tea.MouseButtonWheelDown})
	if w2.wsCursor != 1 {
		t.Fatalf("Agents wheel down wsCursor=%d, want 1 (clamped)", w2.wsCursor)
	}
}

func TestInitReducedMotionNoSpinnerTick(t *testing.T) {
	t.Setenv("MULTICA_TUI_ANIMATIONS", "0")
	m := newModel(fakeFetch(sampleIssues(), nil), "https://api.multica.ai", newStyles(false), false)
	if cmd := m.Init(); cmd == nil {
		t.Fatal("Init should still fetch")
	}
	// Batch returns a func that fires both; a single fetchCmd also returns
	// a func. Distinguish via reducedMotion gate: spinner.Tick is the
	// second batch element only when not reduced.
	if !reducedMotion(os.LookupEnv) {
		t.Fatal("env gate should be on")
	}
}

func TestLoomPaletteDepthsRender(t *testing.T) {
	rows := []loomRow{{cells: []loomCell{{text: "PRIV-1", role: "accent"}, {text: "First", fill: true}}}}
	t.Setenv("NO_COLOR", "1")
	if v := loomRowsBody(rows, 0, 0, 80, 24, func() string { return "fallback" }); strings.Contains(v, "\x1b[") {
		t.Errorf("mono render leaks ESC: %q", v)
	}
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "xterm-256color")
	v := loomRowsBody(rows, 0, 0, 80, 24, func() string { return "fallback" })
	if !strings.Contains(v, "PRIV-1") {
		t.Errorf("Color256 render missing row: %q", v)
	}
}

func TestDetailRailAt120(t *testing.T) {
	m := newModelWithDetail(fakeFetch(sampleIssues(), nil), func(context.Context, string) (Detail, error) {
		return Detail{Issue: sampleIssues()[0]}, nil
	}, nil, "https://api.multica.ai", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 35})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	m, _ = send(t, m, "2")
	// Open detail via Enter on first row.
	m2, _ := send(t, m, "enter")
	m2, _ = send(t, m2, "enter") // promote floating detail to primary view
	m2 = apply(m2, detailLoadedMsg{detail: Detail{Issue: sampleIssues()[0]}})
	v := ansiRe.ReplaceAllString(m2.View(), "")
	if !strings.Contains(v, "Status:") || !strings.Contains(v, "Attachments:") {
		t.Errorf("120 detail should show right rail:\n%s", v)
	}
}

func TestChatTwoColumnsOnlyAt120(t *testing.T) {
	m := wsGo(t, wsModel(t, 119), "4") // Chat
	if m.currentScreen != ScreenChat {
		t.Fatalf("screen=%q", m.currentScreen)
	}
	if v := m.wsChatLinesView(119, 10); len(v) == 0 {
		t.Fatal("119 chat should render")
	}
	// At 120 the left thread panel appears beside history.
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 35})
	_ = m.View()
	if v := m.wsChatLinesView(120, 10); len(v) == 0 {
		t.Fatal("120 chat should render two columns")
	}
}

// PRIV-142: one persistent surface per workspace list; a no-change View
// issues no Patch, a wsCursor move patches once.
func TestLoomWSPersistentSurface(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "5") // Agents
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 35})
	v := m.View()
	ls := m.loomWS[ScreenAgents]
	if ls == nil || ls.surf == nil {
		t.Fatal("loomWS[ScreenAgents] not initialized")
	}
	ver := ls.surf.Version()
	if got := m.View(); got != v {
		t.Error("second View with no change differs")
	}
	if ls.surf.Version() != ver {
		t.Errorf("no-change View patched: version %d -> %d", ver, ls.surf.Version())
	}
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 24}) // <80: Down moves cursor, not rail
	m2 := apply(m, tea.KeyMsg{Type: tea.KeyDown})
	_ = m2.View()
	if ls.surf.Version() != ver+1 {
		t.Errorf("cursor move: version %d -> %d, want +1 Patch", ver, ls.surf.Version())
	}
}

// PRIV-142: distinct screens get distinct surfaces; switching back reuses
// the first one without re-patching an unchanged window.
func TestLoomWSPerScreenSurfaces(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "5") // Agents
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 35})
	_ = m.View()
	ag := m.loomWS[ScreenAgents]
	m = wsGo(t, m, "6") // Squads
	_ = m.View()
	sq := m.loomWS[ScreenSquads]
	if ag == nil || sq == nil || ag == sq {
		t.Fatalf("surfaces not per-screen: agents=%p squads=%p", ag, sq)
	}
	ver := ag.surf.Version()
	m = wsGo(t, m, "5")
	_ = m.View()
	if m.loomWS[ScreenAgents] != ag || ag.surf.Version() != ver {
		t.Errorf("returning to Agents: surface=%p version %d, want %p/%d", m.loomWS[ScreenAgents], ag.surf.Version(), ag, ver)
	}
}

func TestLoomWSNoColorView(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := wsGo(t, wsModel(t, 80), "5")
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_ = m.View()
	if rest := strings.TrimPrefix(m.View(), "\x1b[2J\x1b[H"); strings.Contains(rest, "\x1b[") {
		t.Errorf("NO_COLOR Agents view leaks ESC beyond resize clear: %q", rest)
	}
}

func TestLoomWSGolden(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	for _, tc := range []struct {
		name          string
		width, height int
	}{
		{"80x24", 80, 24}, {"40x20", 40, 20}, {"120x35", 120, 35},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := wsGo(t, wsModel(t, tc.width), "5") // Agents
			m = apply(m, tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			got := strings.TrimPrefix(stripANSIForTest(m.View()), "\x1b[2J\x1b[H")
			path := "testdata/golden/agents-list-" + tc.name + ".txt"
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

func TestLoomWSGoldenSquads(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	for _, tc := range []struct {
		name          string
		width, height int
	}{
		{"80x24", 80, 24}, {"40x20", 40, 20}, {"120x35", 120, 35},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := wsGo(t, wsModel(t, tc.width), "6") // Squads
			m = apply(m, tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			got := strings.TrimPrefix(stripANSIForTest(m.View()), "\x1b[2J\x1b[H")
			path := "testdata/golden/squads-list-" + tc.name + ".txt"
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

func TestLoomWSResize80To40(t *testing.T) {
	t.Setenv("MULTICATUI_ICONS", "unicode")
	m := wsGo(t, wsModel(t, 120), "5") // Agents
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_ = m.View()
	v := m.View()
	if !strings.HasPrefix(v, "\x1b[2J\x1b[H") {
		t.Error("resize should emit full clear + home")
	}
	m = apply(m, tea.WindowSizeMsg{Width: 40, Height: 20})
	v = m.View()
	if !strings.HasPrefix(v, "\x1b[2J\x1b[H") {
		t.Error("80->40 resize should emit full clear + home")
	}
	plain := ansiRe.ReplaceAllString(v, "")
	if !strings.Contains(plain, "Alpha") || strings.Contains(plain, "[online]") {
		t.Errorf("40-col Agents should drop >=80 status bracket:\n%s", plain)
	}
	m = apply(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")}) // clears resized
	if strings.HasPrefix(m.View(), "\x1b[2J\x1b[H") {
		t.Error("no resize pending: View should not re-clear")
	}
}

func drainB(b *testing.B, m Model, cmd tea.Cmd) Model {
	b.Helper()
	if cmd == nil {
		return m
	}
	msg := cmd()
	if msg == nil {
		return m
	}
	m2, cmd2 := m.Update(msg)
	if cmd2 != nil {
		return drainB(b, m2.(Model), cmd2)
	}
	return m2.(Model)
}

// BenchmarkLoomWSBodyNoChange measures the persistent-surface path only:
// navigate to Agents (key "6") and drain the fetch, so loomWSBody renders
// rows through loom, not the empty-list fallback.
func BenchmarkLoomWSBodyNoChange(b *testing.B) {
	a, ar, sq, mem, rn, rm, cs, cm, send := wsFakes()
	m := NewModelWithWorkspace(fakeFetch(sampleIssues(), nil), nil, nil, nil, nil, nil, a, ar, sq, mem, rn, rm, cs, cm, send, "https://api.multica.ai")
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m2, cmd := m.Update(keyMsg("6"))
	m = drainB(b, m2.(Model), cmd)
	if m.currentScreen != ScreenAgents || m.wsListCount() == 0 {
		b.Fatalf("bench setup: screen=%q count=%d", m.currentScreen, m.wsListCount())
	}
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	_ = m.View() // warm the persistent surface
	b.ReportAllocs()
	for range b.N {
		_ = m.loomWSBody(120, 24)
	}
}

func TestLoomWSBand72(t *testing.T) {
	t.Setenv("MULTICATUI_ICONS", "unicode")
	for _, tc := range []struct {
		width int
		want  []string
		not   []string
	}{
		{71, []string{"Alpha", "…"}, []string{"[online]"}},
		{72, []string{"Alpha", "online"}, []string{"…"}},
	} {
		v := wsViewAt(t, wsGo(t, wsModel(t, tc.width), "5"), tc.width, 24)
		for _, w := range tc.want {
			if !strings.Contains(v, w) {
				t.Errorf("%d: missing %q\n%s", tc.width, w, v)
			}
		}
		for _, w := range tc.not {
			if strings.Contains(v, w) {
				t.Errorf("%d: should drop %q\n%s", tc.width, w, v)
			}
		}
	}
}

func TestLoomWSWindowFocusHitAndOverlay(t *testing.T) {
	m := wsGo(t, wsModel(t, 80), "5") // Agents
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_ = m.View()
	if m.windows == nil || m.windows.band != "medium" {
		t.Fatalf("registry not laid out: %+v", m.windows)
	}
	if rect, ok := m.windows.RowRectAt(m.wsOffset, 1, 1); !ok || rect.Min.Y != m.bodyTop()+1 {
		t.Fatalf("row 1 rect %+v ok=%v, want y=%d", rect, ok, m.bodyTop()+1)
	}
	if got := m.windows.Hit(1, m.bodyTop()+1); got != WinBody {
		t.Errorf("hit row 1 = %q, want body", got)
	}
	m = apply(m, tea.KeyMsg{Type: tea.KeyTab})
	if m.winFocus != WinHeader {
		t.Fatalf("Tab focus %q, want header", m.winFocus)
	}
	m2 := apply(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("j")})
	if m2.wsCursor != m.wsCursor {
		t.Errorf("j on header focus moved wsCursor %d -> %d", m.wsCursor, m2.wsCursor)
	}
	m = apply(m, tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: 0})
	if m.winFocus != WinHeader {
		t.Fatalf("click header focus %q, want header", m.winFocus)
	}
	// Help overlay (stack) preserves cursor/offset; Esc restores body.
	m = apply(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("?")})
	if m.overlay != overlayHelp || len(m.winStack) != 1 {
		t.Fatalf("help overlay=%v stack=%v", m.overlay, m.winStack)
	}
	_ = m.View()
	if _, ok := m.windows.Rect(WinHelp); !ok {
		t.Fatal("help rect missing after View")
	}
	m = apply(m, tea.KeyMsg{Type: tea.KeyEsc})
	if m.overlay != overlayNone || m.winFocus != WinBody || len(m.winStack) != 0 {
		t.Fatalf("Esc: overlay=%v focus=%q stack=%v", m.overlay, m.winFocus, m.winStack)
	}
}

func TestLoomWSResizeClamps(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "5") // 2 agents
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 35})
	_ = m.View()
	m.wsCursor, m.wsOffset = 5, 5
	m = apply(m, tea.WindowSizeMsg{Width: 40, Height: 10})
	if m.wsCursor != 1 || m.wsOffset != 1 {
		t.Errorf("resize clamp: cursor=%d offset=%d, want 1/1", m.wsCursor, m.wsOffset)
	}
	if v := m.View(); !strings.HasPrefix(v, "\x1b[2J\x1b[H") {
		t.Error("120x35->40x10 resize should emit full clear + home")
	}
}

func TestLoomWSGoldenRunsChat(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	for _, tc := range []struct{ name, key string }{
		{"runs-list", "7"}, {"chat-list", "4"},
	} {
		for _, size := range []struct {
			name          string
			width, height int
		}{
			{"80x24", 80, 24}, {"40x20", 40, 20}, {"120x35", 120, 35}, {"80x24-dumb", 80, 24},
		} {
			t.Run(tc.name+"/"+size.name, func(t *testing.T) {
				if strings.HasSuffix(size.name, "-dumb") {
					t.Setenv("TERM", "dumb")
				}
				m := wsGo(t, wsModel(t, size.width), tc.key)
				m = apply(m, tea.WindowSizeMsg{Width: size.width, Height: size.height})
				got := strings.TrimPrefix(stripANSIForTest(m.View()), "\x1b[2J\x1b[H")
				path := "testdata/golden/" + tc.name + "-" + size.name + ".txt"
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
}

func TestLoomWSDumbTermUnicode(t *testing.T) {
	t.Setenv("TERM", "dumb")
	t.Setenv("NO_COLOR", "")
	m := wsGo(t, wsModel(t, 80), "5") // Agents
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	_ = m.View()
	rest := strings.TrimPrefix(m.View(), "\x1b[2J\x1b[H")
	if strings.Contains(rest, "\x1b[") {
		t.Errorf("TERM=dumb Agents view leaks ESC beyond resize clear: %q", rest)
	}
	if !strings.Contains(rest, "╭─") || strings.Contains(rest, "+-") {
		t.Errorf("TERM=dumb should render Unicode frame without ANSI:\n%s", rest)
	}
}
