package tui

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
	"github.com/QBANIN/multicatui/internal/config"
)

// resizeSeqSizes is the audit sequence from PRIV-190: wide -> narrow ->
// sub-40 -> just above 40 -> wide again. Every step must fit, keep state
// and restore the breakpoint layout of the new size.
var resizeSeqSizes = [][2]int{{120, 40}, {80, 24}, {40, 20}, {39, 24}, {41, 24}, {120, 35}, {120, 40}}

// assertResizeFit fails when View() has a line wider than w or more
// lines than h (after stripping the resize clear prefix).
func assertResizeFit(t *testing.T, label string, m Model, w, h int) {
	t.Helper()
	v := strings.TrimPrefix(m.renderString(), "\x1b[2J\x1b[H")
	lines := strings.Split(v, "\n")
	if len(lines) > h {
		t.Errorf("%s %dx%d: %d lines > height %d:\n%s", label, w, h, len(lines), h, v)
	}
	for i, l := range lines {
		if cw := cellWidth(l); cw > w {
			t.Errorf("%s %dx%d: line %d width %d > %d: %q", label, w, h, i, cw, w, stripANSI(l))
		}
	}
}

func resizeManyIssues(n int) []api.Issue {
	out := make([]api.Issue, n)
	for i := range out {
		out[i] = api.Issue{ID: fmt.Sprint(i + 1), Identifier: fmt.Sprintf("PRIV-%d", i+1), Title: fmt.Sprintf("Issue number %d with a fairly long title", i+1), Status: "todo", Priority: "high", UpdatedAt: "2026-12-23T10:00:00Z"}
	}
	return out
}

func TestResizeSequenceList(t *testing.T) {
	m := loadedModel(t, resizeManyIssues(30), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 24}) // <80: j moves cursor
	for range 25 {
		m, _ = send(t, m, "j")
	}
	for _, sz := range resizeSeqSizes {
		m = apply(m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		assertResizeFit(t, "list", m, sz[0], sz[1])
		if m.cursor != 25 {
			t.Errorf("%dx%d: cursor=%d, want preserved 25", sz[0], sz[1], m.cursor)
		}
		if m.offset < 0 || m.offset > m.cursor {
			t.Errorf("%dx%d: offset=%d out of range for cursor %d", sz[0], sz[1], m.offset, m.cursor)
		}
	}
}

func TestResizeSequenceDetailComposer(t *testing.T) {
	m := detailModel(t, sampleDetail(), nil)
	m, _ = send(t, m, "c")
	m, _ = send(t, m, "hello")
	for _, sz := range resizeSeqSizes {
		m = apply(m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		assertResizeFit(t, "detail-composer", m, sz[0], sz[1])
		if m.composer.Value() != "hello" {
			t.Errorf("%dx%d: composer text lost: %q", sz[0], sz[1], m.composer.Value())
		}
		if m.composer.Width() > sz[0]-2 || m.composer.Width() < sz[0]-6 {
			t.Errorf("%dx%d: composer width=%d, want within [%d,%d]", sz[0], sz[1], m.composer.Width(), sz[0]-6, sz[0]-2)
		}
	}
}

func TestResizeSequenceDetailManyComments(t *testing.T) {
	d := sampleDetail()
	for i := range 20 {
		d.Comments = append(d.Comments, api.Comment{ID: fmt.Sprintf("c%d", i), AuthorID: "u-1", Body: fmt.Sprintf("comment %d with some body text to wrap", i), UpdatedAt: "2026-12-23T10:00:00Z"})
	}
	m := detailModel(t, d, nil)
	for range 15 {
		m, _ = send(t, m, "j")
	}
	for _, sz := range resizeSeqSizes {
		m = apply(m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		assertResizeFit(t, "detail-many", m, sz[0], sz[1])
		for _, hl := range m.detailHeaderLines(sz[0]) {
			if cellWidth(hl) > sz[0] {
				t.Errorf("%dx%d: header line width %d > %d: %q", sz[0], sz[1], cellWidth(hl), sz[0], hl)
			}
		}
		if m.detailCursor != 15 {
			t.Errorf("%dx%d: detailCursor=%d, want preserved 15", sz[0], sz[1], m.detailCursor)
		}
		if m.detailOffset < 0 {
			t.Errorf("%dx%d: detailOffset=%d < 0", sz[0], sz[1], m.detailOffset)
		}
	}
}

func TestResizeSequencePlan(t *testing.T) {
	m := planModel(t, nil, 120, newStyles(false), false)
	m, _ = send(t, m, "MyTitle")
	for _, sz := range resizeSeqSizes {
		m = apply(m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		assertResizeFit(t, "plan", m, sz[0], sz[1])
		if m.plan.title != "MyTitle" {
			t.Errorf("%dx%d: plan title lost: %q", sz[0], sz[1], m.plan.title)
		}
		if want := max(1, sz[0]-4); m.plan.desc.Width() != want {
			t.Errorf("%dx%d: plan desc width=%d, want %d", sz[0], sz[1], m.plan.desc.Width(), want)
		}
	}
}

func TestResizeSequenceConfig(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: "https://api.multica.ai"}, []config.FieldOrigin{config.OriginDefault, "", ""}, 120, 40, false)
	for _, sz := range resizeSeqSizes {
		m = apply(m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		assertResizeFit(t, "config", m, sz[0], sz[1])
	}
}

func TestResizeSequenceWSAgents(t *testing.T) {
	m := wsGo(t, wsModel(t, 120), "5")
	for _, sz := range resizeSeqSizes {
		m = apply(m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		assertResizeFit(t, "ws-agents", m, sz[0], sz[1])
	}
}

func TestResizeSequenceSplitDegradesAndRestores(t *testing.T) {
	m := multiModel(t, 120, 40)
	m = apply(m, tea.WindowSizeMsg{Width: 79, Height: 40}) // <80: j moves cursor
	m, _ = send(t, m, "j")
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 40}) // split needs >=80
	m, _ = send(t, m, "\\")
	if !m.multi.split {
		t.Fatal("no split at 120")
	}
	for _, sz := range resizeSeqSizes {
		m = apply(m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		assertResizeFit(t, "split", m, sz[0], sz[1])
		if want := sz[0] >= 80; m.multi.split != want {
			t.Errorf("%dx%d: split=%v, want %v", sz[0], sz[1], m.multi.split, want)
		}
		if m.multi.wins[0].cursor != 1 {
			t.Errorf("%dx%d: list cursor=%d, want preserved 1", sz[0], sz[1], m.multi.wins[0].cursor)
		}
	}
}

func TestResizeFloatingWindowKeepsPosition(t *testing.T) {
	m := multiModel(t, 120, 40)
	first := true
	m, _ = send(t, m, "enter")
	if len(m.multi.wins) != 2 {
		t.Fatal("no floating window")
	}
	m.multi.wins[1].dx, m.multi.wins[1].dy, m.multi.wins[1].fw, m.multi.wins[1].fh = 10, 5, 60, 20
	for _, sz := range resizeSeqSizes {
		m = apply(m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		assertResizeFit(t, "floating", m, sz[0], sz[1])
		w := m.multi.wins[1]
		if w.dx < 0 || w.dy < 0 || w.fw < 0 || w.fh < 0 {
			t.Errorf("%dx%d: negative geometry %+v", sz[0], sz[1], w)
		}
		if first && w.dy != 5 {
			t.Errorf("first 120x40: dy=%d, want preserved 5 (not snapped to bottom)", w.dy)
		}
		first = false
	}
}

func TestResizePreviewKittyClearedBelow41(t *testing.T) {
	t.Setenv("TERM", "xterm-kitty")
	t.Setenv("MULTICA_IMAGE_PROTOCOL", "")
	t.Setenv("MULTICATUI_IMAGE", "")
	m := detailModel(t, sampleDetail(), nil)
	t.Setenv("NO_COLOR", "")
	m.preview = previewState{open: true, atts: []api.Attachment{{Filename: "pic.png", ContentType: "image/png", SizeBytes: 73, Width: intPtr(1), Height: intPtr(1)}}, zoom: 100, img: pngImg(t), proto: ProtocolKitty, kittyID: 7}
	for _, sz := range resizeSeqSizes {
		var cmd tea.Cmd
		m, cmd = func() (Model, tea.Cmd) {
			mm, c := m.Update(tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
			return mm.(Model), c
		}()
		if cmd != nil {
			m = apply(m, cmd())
		}
		if m.previewClear != "" {
			t.Errorf("%dx%d: previewClear=%q not cleared by previewClearedMsg", sz[0], sz[1], m.previewClear)
		}
		if sz[0] <= 40 && m.preview.proto == ProtocolKitty {
			t.Errorf("%dx%d: proto=%v, want non-Kitty", sz[0], sz[1], m.preview.proto)
		}
		if sz[0] >= 41 && m.preview.proto != ProtocolKitty {
			t.Errorf("%dx%d: proto=%v, want Kitty restored", sz[0], sz[1], m.preview.proto)
		}
	}
}

func TestResizeTinyAndZeroNoPanic(t *testing.T) {
	for _, sz := range [][2]int{{20, 10}, {12, 8}, {10, 6}, {5, 6}, {5, 24}, {39, 7}, {120, 5}, {80, 3}, {0, 0}, {0, 24}, {80, 0}} {
		m := loadedModel(t, sampleIssues(), nil)
		m = apply(m, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		if sz[0] > 0 && sz[1] > 0 {
			assertResizeFit(t, "tiny-list", m, sz[0], sz[1])
		} else {
			_ = m.renderString() // no panic
		}
		d := detailModel(t, sampleDetail(), nil)
		d, _ = send(t, d, "c")
		d, _ = send(t, d, "hi")
		d = apply(d, tea.WindowSizeMsg{Width: sz[0], Height: sz[1]})
		if sz[0] > 0 && sz[1] > 0 {
			assertResizeFit(t, "tiny-detail-composer", d, sz[0], sz[1])
		} else {
			_ = d.renderString()
		}
	}
}
