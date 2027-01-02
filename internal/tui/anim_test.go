package tui

import (
	"os"

	"github.com/QBANIN/multicatui/internal/api"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func animTestModel(t *testing.T, width int) Model {
	t.Helper()
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("MULTICA_TUI_ANIMATIONS", "1")
	t.Setenv("NO_COLOR", "")
	// Unset NO_COLOR: t.Setenv with "" still sets it; use LookupEnv-free check via os.Unsetenv.
	os.Unsetenv("NO_COLOR")
	m := NewModel(nil, "https://api.multica.ai")
	m.width, m.height = width, 24
	return m
}

func TestAnimationsOffStaticLoading(t *testing.T) {
	m := animTestModel(t, 80)
	m.animationsEnabled = false
	if got := m.loadingText("Loading…"); got != "… Loading…" {
		t.Fatalf("animations off: got %q, want static …", got)
	}
	if m.animationsOn() {
		t.Fatal("animationsOn must be false when animations_enabled=false")
	}
}

func TestNarrowBelow40AllStatic(t *testing.T) {
	m := animTestModel(t, 39)
	if m.animationsOn() {
		t.Fatal("width <40 must be fully static")
	}
	if _, cmd := m.startAnim(animHeader, ""); cmd != nil {
		t.Fatal("startAnim must return no tick below 80 cols")
	}
	if m.anim.kind != animNone {
		t.Fatal("startAnim must not set state below 80 cols")
	}
}

func TestBelow80OnlyLoading(t *testing.T) {
	m := animTestModel(t, 60)
	if !m.animationsOn() || m.wideAnim() {
		t.Fatal("60 cols: loading allowed, transitions forbidden")
	}
	if got := m.loadingText("Loading…"); !strings.Contains(got, "Loading…") || got == "… Loading…" {
		t.Fatalf("60 cols loading should animate, got %q", got)
	}
}

func TestKeyCancelsAnim(t *testing.T) {
	m := animTestModel(t, 120)
	var cmd tea.Cmd
	m, cmd = m.startAnim(animHeader, "")
	if cmd == nil || m.anim.kind != animHeader {
		t.Fatal("startAnim did not start header anim")
	}
	// Advance one step via tick, then a key must cancel and stop ticks.
	nm, cmd2 := m.Update(animTickMsg{})
	m2 := nm.(Model)
	if cmd2 == nil || m2.anim.frame != 2 {
		t.Fatalf("tick: frame=%d cmd=%v", m2.anim.frame, cmd2)
	}
	nm3, cmd3 := m2.Update(makeKeyMsg("x"))
	m3 := nm3.(Model)
	if m3.anim.kind != animNone {
		t.Fatal("key must cancel anim")
	}
	_ = cmd3
}

func TestAnimFinishesWithoutTick(t *testing.T) {
	m := animTestModel(t, 120)
	m, _ = m.startAnim(animChat, "")
	for i := 0; i < 10 && m.anim.kind != animNone; i++ {
		var cmd tea.Cmd
		m, cmd = m.stepAnim()
		if m.anim.kind == animNone && cmd != nil {
			t.Fatal("finished anim must return nil cmd (no idle tick)")
		}
	}
	if m.anim.kind != animNone {
		t.Fatal("anim did not finish")
	}
}

func TestPulseOnlyActiveRuns(t *testing.T) {
	m := animTestModel(t, 80)
	if _, cmd := m.maybeStartPulse(); cmd != nil || m.pulseArmed {
		t.Fatal("no active run: pulse must not arm")
	}
	m.wsRuns = []api.Run{{ID: "r1", Status: "done"}}
	if _, cmd := m.maybeStartPulse(); cmd != nil || m.pulseArmed {
		t.Fatal("done run: pulse must not arm")
	}
	m.wsRuns = []api.Run{{ID: "r1", Status: "running"}}
	m, cmd := m.maybeStartPulse()
	if cmd == nil || !m.pulseArmed {
		t.Fatal("running run: pulse must arm with a 1s tick")
	}
	m2, _ := m.stepPulse()
	if !m2.pulse {
		t.Fatal("stepPulse must toggle phase")
	}
}

func TestRunRowPulseOnlyRunning(t *testing.T) {
	m := animTestModel(t, 80)
	r := api.Run{ID: "r1", Status: "running"}
	if got := m.wsRunRow(r, 80); !strings.Contains(got, "○") {
		t.Fatalf("running pulse off: got %q", got)
	}
	m.pulse = true
	if got := m.wsRunRow(r, 80); !strings.Contains(got, "●") {
		t.Fatalf("running pulse on: got %q", got)
	}
	m.animationsEnabled = false
	if got := m.wsRunRow(r, 80); !strings.Contains(got, "▶") {
		t.Fatalf("animations off must keep ▶, got %q", got)
	}
	if got := m.wsRunRow(api.Run{ID: "r2", Status: "done"}, 80); !strings.Contains(got, "✓") {
		t.Fatalf("done must stay static ✓, got %q", got)
	}
}

func TestBannerSweepOneShot(t *testing.T) {
	m := animTestModel(t, 120)
	m, _ = m.startAnim(animBanner, "")
	if got := sweepRunes("! Offline", 1, animFrames(animBanner)); got != "!"+strings.Repeat(" ", len("! Offline")-1) {
		t.Fatalf("frame=1 must reveal 1 rune + padding, got %q", got)
	}
	if got := sweepRunes("! Offline", m.anim.frame, animFrames(animBanner)); len([]rune(got)) != len("! Offline") {
		t.Fatalf("sweep must pad to full width, got %q", got)
	}
	for i := 0; i < animFrames(animBanner); i++ {
		m, _ = m.stepAnim()
	}
	if m.anim.kind != animNone {
		t.Fatal("banner sweep must end (one-shot, never loops)")
	}
	if sweepRunes("! Offline", 99, animFrames(animBanner)) != "! Offline" {
		t.Fatal("final frame must be the full static banner")
	}
}

func TestNewRowHighlight(t *testing.T) {
	m := animTestModel(t, 120)
	m.seenIssueIDs = map[string]bool{"a": true}
	nm, cmd := m.Update(issuesLoadedMsg{issues: []api.Issue{{ID: "a"}, {ID: "b", Title: "New"}}})
	m = nm.(Model)
	if cmd == nil || m.anim.kind != animHighlight || m.anim.id != "b" {
		t.Fatalf("new row must start highlight, got kind=%v id=%q cmd=%v", m.anim.kind, m.anim.id, cmd)
	}
	if got := m.renderRow(api.Issue{ID: "b", Title: "New"}, false, 120); !strings.HasPrefix(got, "✦") {
		t.Fatalf("highlighted row must have ✦ prefix, got %q", got)
	}
	if got := m.renderRow(api.Issue{ID: "a"}, false, 120); strings.HasPrefix(got, "✦") {
		t.Fatalf("old row must not highlight, got %q", got)
	}
}

func TestGotoScreenSlidesHeaderOnly(t *testing.T) {
	m := animTestModel(t, 120)
	m, cmd := m.gotoScreen(ScreenIssues)
	if cmd == nil {
		t.Fatal("gotoScreen should batch an anim tick")
	}
	m2 := m
	if m2.anim.kind != animHeader {
		t.Fatalf("expected header anim, got %v", m2.anim.kind)
	}
	if got := m2.renderRow(api.Issue{ID: "x", Title: "T"}, false, 120); !strings.HasPrefix(got, "  [") {
		t.Fatalf("list row must not be indented by header slide, got %q", got)
	}
	m3, cmd3 := m2.gotoScreen(ScreenIssues) // same screen: no-op
	if cmd3 != nil || m3.currentScreen != ScreenIssues {
		t.Fatal("same-screen gotoScreen must be a no-op")
	}
}

func TestChatSlideOnlyAtBottom(t *testing.T) {
	m := animTestModel(t, 120)
	m.wsWasAtBottom = false
	m.wsMessages = []api.ChatMessage{{ID: "1", Content: "hi"}}
	nm, _ := m.applyWSDetail(wsDetailLoadedMsg{kind: "chat", messages: []api.ChatMessage{{ID: "1", Content: "hi"}, {ID: "2", Content: "new"}}})
	if nm.anim.kind != animNone {
		t.Fatal("scrolled up: no chat slide")
	}
	m.wsWasAtBottom = true
	nm, cmd := m.applyWSDetail(wsDetailLoadedMsg{kind: "chat", messages: []api.ChatMessage{{ID: "1", Content: "hi"}, {ID: "2", Content: "new"}}})
	if cmd == nil || nm.anim.kind != animChat {
		t.Fatalf("at bottom with new message: want chat anim, got %v", nm.anim.kind)
	}
}
