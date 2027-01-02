package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

func strptr(s string) *string { return &s }

func sampleIssues() []api.Issue {
	return []api.Issue{
		{ID: "1", Identifier: "PRIV-1", Title: "First issue", Status: "todo", Priority: "high", AssigneeID: strptr("user-1"), UpdatedAt: "2026-12-23T10:00:00Z"},
		{ID: "2", Identifier: "PRIV-2", Title: "Second issue", Status: "in_progress", UpdatedAt: "2026-12-23T11:00:00Z"},
		{ID: "3", Identifier: "PRIV-3", Title: "Third issue", Status: "done"},
	}
}

func fakeFetch(issues []api.Issue, err error) FetchFunc {
	return func(context.Context) ([]api.Issue, error) { return issues, err }
}

func apply(m Model, msg tea.Msg) Model {
	m2, _ := m.Update(msg)
	return m2.(Model)
}

func loadedModel(t *testing.T, issues []api.Issue, err error) Model {
	t.Helper()
	m := newModel(fakeFetch(issues, err), "https://api.multica.ai", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: issues, err: err})
	m, _ = send(t, m, "2") // Home is initial; helpers work on Issues
	return m
}

// keyMsg builds a KeyMsg from its string form, handling special keys.
func makeKeyMsg(s string) keyMsg {
	switch s {
	case "up":
		return keyMsg{s: "up"}
	case "down":
		return keyMsg{s: "down"}
	case "enter":
		return keyMsg{s: "enter"}
	case "esc":
		return keyMsg{s: "esc"}
	case "ctrl+c":
		return keyMsg{s: "ctrl+c"}
	case "ctrl+j":
		return keyMsg{s: "ctrl+j"}
	case "ctrl+enter":
		return keyMsg{s: "ctrl+enter", text: "ctrl+enter"}
	case "ctrl+s":
		return keyMsg{s: "ctrl+s"}
	case "pgup":
		return keyMsg{s: "pgup"}
	case "pgdown":
		return keyMsg{s: "pgdown"}
	case "left":
		return keyMsg{s: "left"}
	case "right":
		return keyMsg{s: "right"}
	case "home":
		return keyMsg{s: "home"}
	case "end":
		return keyMsg{s: "end"}
	case "backspace":
		return keyMsg{s: "backspace"}
	case " ":
		return keyMsg{s: " ", text: " "}
	case "ctrl+a":
		return keyMsg{s: "ctrl+a"}
	case "ctrl+k":
		return keyMsg{s: "ctrl+k"}
	case "ctrl+n":
		return keyMsg{s: "ctrl+n"}
	case "ctrl+i":
		return keyMsg{s: "ctrl+i"}
	case "ctrl+v":
		return keyMsg{s: "ctrl+v"}
	case "delete":
		return keyMsg{s: "delete"}
	case "ctrl+u":
		return keyMsg{s: "ctrl+u"}
	case "ctrl+h":
		return keyMsg{s: "ctrl+h"}
	case "ctrl+g":
		return keyMsg{s: "ctrl+g"}
	case "ctrl+r":
		return keyMsg{s: "ctrl+r"}
	case "shift+tab":
		return keyMsg{s: "shift+tab"}
	default:
		return keyMsg{s: s, text: s}
	}
}

func send(t *testing.T, m Model, s string) (Model, tea.Cmd) {
	t.Helper()
	m2, cmd := m.Update(makeKeyMsg(s))
	return m2.(Model), cmd
}

func TestLoadingView(t *testing.T) {
	m := newModel(fakeFetch(nil, nil), "https://api.multica.ai", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m, _ = send(t, m, "2")
	if v := m.renderString(); !strings.Contains(v, "Loading issues…") {
		t.Errorf("loading view = %q", v)
	}
}

func TestDumbLoadingView(t *testing.T) {
	m := newModel(fakeFetch(nil, nil), "", newStyles(false), true)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m, _ = send(t, m, "2")
	if v := m.renderString(); v != "multicatui — Issues\nLoading…\n? help · q quit" && !strings.Contains(v, "Loading…") {
		t.Errorf("dumb loading view = %q", v)
	}
}

func TestLoadedListRendersRowsAndHeader(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	v := m.renderString()
	for _, want := range []string{
		"multicatui — Work / Issues", "host: https://api.multica.ai · status: online",
		"PRIV-1", "First issue", "high", "todo", // rail narrows body: assignee column drops
		"PRIV-2", "in_progress", "PRIV-3", "done",
		"↑/↓ rail · f filter · s sort", // footer trimmed to fit host/status (PRIV-261)
		"▌",
	} {
		if !strings.Contains(v, want) {
			t.Errorf("view missing %q\n%s", want, v)
		}
	}
}

func TestNavigationKeys(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 24}) // <80: j moves cursor
	m, _ = send(t, m, "j")
	if m.cursor != 1 {
		t.Fatalf("after j cursor = %d, want 1", m.cursor)
	}
	m, _ = send(t, m, "j")
	m, _ = send(t, m, "j") // clamp at last
	if m.cursor != 2 {
		t.Fatalf("clamped cursor = %d, want 2", m.cursor)
	}
	m, _ = send(t, m, "G")
	if m.cursor != 2 {
		t.Fatalf("after G cursor = %d, want 2", m.cursor)
	}
	m, _ = send(t, m, "g")
	if m.cursor != 0 {
		t.Fatalf("after g cursor = %d, want 0", m.cursor)
	}
	m, _ = send(t, m, "down")
	if m.cursor != 1 {
		t.Fatalf("after down cursor = %d, want 1", m.cursor)
	}
}

func TestPageNavigationUsesViewport(t *testing.T) {
	issues := make([]api.Issue, 30)
	for i := range issues {
		issues[i] = api.Issue{ID: string(rune('a' + i%26)), Identifier: "PRIV-X", Title: "issue", Status: "todo"}
	}
	m := loadedModel(t, issues, nil)
	// loadedModel sets 120x24: page = 21 (header, tab bar, footer).
	m, _ = send(t, m, "pgdown")
	if m.cursor != 21 {
		t.Fatalf("after PgDn cursor = %d, want 21", m.cursor)
	}
	if m.offset != 1 {
		t.Fatalf("after PgDn offset = %d, want 1 (cursor visible)", m.offset)
	}
	m, _ = send(t, m, "pgup")
	if m.cursor != 0 {
		t.Fatalf("after PgUp cursor = %d, want 0", m.cursor)
	}
}

func TestQuitKeys(t *testing.T) {
	for _, key := range []string{"q", "ctrl+c"} {
		m := loadedModel(t, sampleIssues(), nil)
		_, cmd := send(t, m, key)
		if cmd == nil {
			t.Errorf("key %q: expected quit cmd, got nil", key)
		}
	}
}

func TestEnterOpensDetail(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m, cmd := send(t, m, "enter")
	if m.view != viewList || !m.multiActive() || m.detailID != "1" {
		t.Fatalf("enter should open floating detail window, view=%v multi=%v id=%q", m.view, m.multiActive(), m.detailID)
	}
	if cmd == nil {
		t.Fatal("enter should return a detail fetch cmd")
	}
	m, _ = send(t, m, "enter") // promote floating detail to primary view
	if m.view != viewDetail {
		t.Fatalf("second enter should promote detail, view=%v", m.view)
	}
	m = apply(m, detailLoadedMsg{detail: Detail{Issue: sampleIssues()[0], Comments: []api.Comment{{ID: "c1", AuthorID: "u-1", Body: "hi"}}}})
	if !strings.Contains(m.renderString(), "hi") || !strings.Contains(m.renderString(), "PRIV-1") {
		t.Errorf("detail view missing issue/comment:\n%s", m.renderString())
	}
	m, _ = send(t, m, "esc")
	if m.view != viewList || m.cursor != 0 {
		t.Fatalf("esc should return to list with cursor restored, view=%v cursor=%d", m.view, m.cursor)
	}
}

func TestHelpOverlay(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m, _ = send(t, m, "?")
	if !strings.Contains(strings.Join(m.helpLines(), "\n"), "[in_progress]") {
		t.Errorf("help overlay missing legend")
	}
	// The footer must advertise help on the bare Issues list, and the
	// overlay must list real CLI subcommands and screens.
	if !strings.Contains(m.renderString(), "Esc / ? / q close") {
		t.Errorf("help overlay footer wrong:\n%s", m.renderString())
	}
	lines := m.helpLines()
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"CLI", "multicatui version", "multicatui help [command]", "multicatui completion <shell>", "Screens", "1 Home", "2 Issues", "0 Runtimes", "m My issues", "clear filters"} {
		if !strings.Contains(joined, want) {
			t.Errorf("help overlay missing %q:\n%s", want, joined)
		}
	}
	// The plain footer (before pressing ?) advertises help too.
	m2 := loadedModel(t, sampleIssues(), nil)
	if !strings.Contains(m2.renderString(), "? help") {
		t.Errorf("Issues footer missing '? help':\n%s", m2.renderString())
	}
	// Help fits 120x24 now: j does not scroll past the legend.
	m, _ = send(t, m, "j")
	if m.cursor != 0 || m.helpOffset != 0 {
		t.Fatalf("overlay j: cursor=%d helpOffset=%d, want 0/0", m.cursor, m.helpOffset)
	}
	if !strings.Contains(m.renderString(), "[in_progress]") {
		t.Errorf("help overlay missing legend:\n%s", m.renderString())
	}
	m, _ = send(t, m, "q") // closes, does not quit
	if m.overlay != overlayNone {
		t.Fatalf("q in help should close overlay, got %v", m.overlay)
	}
}

func TestFilterOverlayAppliesAndEmptyFilterState(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m, _ = send(t, m, "f")
	if m.overlay != overlayFilter {
		t.Fatalf("f should open filter overlay")
	}
	// filterCursor starts on All (0); move to in_progress (2).
	m, _ = send(t, m, "down")
	m, _ = send(t, m, "down")
	m, _ = send(t, m, " ") // toggle in_progress in draft
	m, _ = send(t, m, "enter")
	if !m.filters.Status["in_progress"] {
		t.Fatalf("filter = %v, want in_progress", m.filters.Status)
	}
	v := m.renderString()
	if !strings.Contains(v, "Filter: status:in_progress · 1 issues") || !strings.Contains(v, "PRIV-2") || strings.Contains(v, "PRIV-1") {
		t.Errorf("filtered view wrong:\n%s", v)
	}
	// Filter to done's complement: backlog matches nothing.
	m, _ = send(t, m, "f")
	m, _ = send(t, m, "c") // draft starts from applied; clear it first
	m, _ = send(t, m, "G") // last filter option
	m, _ = send(t, m, " ") // toggle cancelled in draft
	m, _ = send(t, m, "enter")
	if !m.filters.Status["cancelled"] {
		t.Fatalf("filter = %v, want cancelled", m.filters.Status)
	}
	v = m.renderString()
	if !strings.Contains(v, "No issues match filters.") || !strings.Contains(v, "Press c to clear.") {
		t.Errorf("empty-filter view wrong:\n%s", v)
	}
	if strings.Contains(v, "No issues yet.") {
		t.Errorf("empty-filter state must differ from global empty state")
	}
}

func TestFilterEscKeepsPrevious(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m, _ = send(t, m, "f")
	m, _ = send(t, m, "down")
	m, _ = send(t, m, "esc")
	if !m.filters.empty() {
		t.Fatalf("Esc changed filter to %v", m.filters)
	}
}

func TestEmptyState(t *testing.T) {
	m := loadedModel(t, []api.Issue{}, nil)
	v := m.renderString()
	if !strings.Contains(v, "No issues yet.") || !strings.Contains(v, "create a new plan") {
		t.Errorf("empty view wrong:\n%s", v)
	}
}

func TestErrorHints(t *testing.T) {
	cases := []struct {
		err  error
		hint string
	}{
		{&api.APIError{StatusCode: 401, Message: "nope"}, "Session expired"},
		{&api.APIError{StatusCode: 401, Message: "nope", IsTaskToken: true}, "Task token expired (mat_…"},
		{&api.APIError{StatusCode: 404, Message: "nope"}, "! Not found (404)."},
		{errors.New("boom"), "Offline — no data yet"},
	}
	for _, tc := range cases {
		m := loadedModel(t, nil, tc.err)
		v := m.renderString()
		if !strings.Contains(v, tc.hint) || !strings.Contains(v, "No issues yet — press r to retry.") {
			t.Errorf("err %v view missing hint %q:\n%s", tc.err, tc.hint, v)
		}
		if !strings.Contains(v, "status: offline") {
			t.Errorf("err %v view should be offline:\n%s", tc.err, v)
		}
	}
}

func TestRefreshKeepsOldList(t *testing.T) {
	calls := 0
	fetch := func(context.Context) ([]api.Issue, error) {
		calls++
		return sampleIssues(), nil
	}
	m := newModel(fetch, "", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	m, _ = send(t, m, "2")
	m, cmd := send(t, m, "r")
	if cmd == nil {
		t.Fatalf("r should trigger fetch cmd")
	}
	if msg := cmd(); msg == nil {
		t.Fatalf("fetch cmd returned nil msg")
	}
	if calls != 1 {
		t.Fatalf("r should call fetch once, calls=%d", calls)
	}
	if !m.refreshing || !strings.Contains(m.renderString(), "Refreshing…") || !strings.Contains(m.renderString(), "PRIV-1") {
		t.Errorf("refreshing view wrong:\n%s", m.renderString())
	}
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	if m.refreshing || strings.Contains(m.renderString(), "Refreshing…") {
		t.Errorf("refresh should finish:\n%s", m.renderString())
	}
}

func TestNarrowWidths(t *testing.T) {
	t.Setenv("MULTICATUI_ICONS", "unicode")
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 60, Height: 24})
	v := m.renderString()
	if !strings.Contains(v, "PRIV-1") || strings.Contains(v, "user-1") || strings.Contains(v, "high") {
		t.Errorf("60-col view should drop secondary columns:\n%s", v)
	}
	m = apply(m, tea.WindowSizeMsg{Width: 30, Height: 24})
	v = m.renderString()
	if strings.Contains(v, "todo") || !strings.Contains(v, "PRIV-1") || !strings.Contains(v, "First") {
		t.Errorf("30-col view should drop status:\n%s", v)
	}
	if !strings.Contains(v, "? help · q quit") {
		t.Errorf("30-col footer wrong:\n%s", v)
	}
}

func TestNoColorViewHasNoColorSequences(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := loadedModel(t, sampleIssues(), nil) // newStyles(false)
	v := m.renderString()
	if strings.Contains(v, "38;") || strings.Contains(v, "3m") {
		t.Errorf("NO_COLOR view should have no color codes:\n%q", v)
	}
	if !strings.Contains(v, "PRIV-1") || !strings.Contains(v, "▌") {
		t.Errorf("NO_COLOR view must keep text status and selection marker:\n%s", v)
	}
}

func TestColorEnabledDetection(t *testing.T) {
	if colorEnabled(func(string) string { return "" }) != true {
		t.Error("plain env should be color")
	}
	if colorEnabled(func(k string) string {
		if k == "NO_COLOR" {
			return "1"
		}
		return ""
	}) {
		t.Error("NO_COLOR should disable color")
	}
	if colorEnabled(func(k string) string {
		if k == "TERM" {
			return "dumb"
		}
		return ""
	}) {
		t.Error("TERM=dumb should disable color")
	}
}

func TestMouseWheelAndClick(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, mouseMsg{Button: tea.MouseWheelDown})
	if m.cursor != 2 {
		t.Fatalf("wheel down cursor = %d, want 2 (clamped, wheel is +-3)", m.cursor)
	}
	m = apply(m, mouseMsg{Button: tea.MouseLeft, Action: mousePress, X: 1, Y: 4})
	if m.cursor != 0 {
		t.Fatalf("click row 0 cursor = %d, want 0", m.cursor)
	}
}

func TestScreensRegistry(t *testing.T) {
	if InitialScreen() != ScreenHome {
		t.Fatalf("initial screen = %q", InitialScreen())
	}
	got := RegisteredScreens()
	if len(got) != 25 || got[0].ID != ScreenHome || got[1].ID != ScreenIssues || got[2].ID != ScreenIssueDetail || got[8].ID != ScreenRuns || got[len(got)-1].ID != ScreenConfig || got[len(got)-2].ID != ScreenAuth {
		t.Fatalf("registry = %v", got)
	}
	for _, s := range got[3 : len(got)-6] { // exclude implemented Home/Issues/Detail, Plan, Settings, Pins, Auth and Config
		if s.ID == ScreenMyIssues || s.ID == ScreenInbox || s.ID == ScreenChat || s.ID == ScreenAgents || s.ID == ScreenSquads || s.ID == ScreenRuns || s.ID == ScreenProjects || s.ID == ScreenDocs || s.ID == ScreenSkills || s.ID == ScreenRuntimes || s.ID == ScreenAutopilots || s.ID == ScreenApps || s.ID == ScreenWorkspaces || s.ID == ScreenMembers || s.ID == ScreenCode || s.ID == ScreenUsage || s.ID == ScreenSettingsExtras {
			if s.Milestone != "" {
				t.Errorf("M6 screen %q should have no milestone", s.ID)
			}
			continue
		}
		if s.Milestone == "" {
			t.Errorf("slot %q should name its milestone", s.ID)
		}
	}
}

func TestHeaderShowsBuild(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	if v := stripANSIForTest(m.renderString()); !strings.Contains(v, "build: dev unknown") {
		t.Errorf("header missing build stamp:\n%s", v)
	}
}
