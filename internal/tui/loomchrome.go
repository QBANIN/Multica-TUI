package tui

import (
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"tuios.dev/loom"
	"tuios.dev/tml"
)

// loomChromeDoc is the one static document for chrome (header /
// tabbar / footer) and the help overlay's host (PRIV-145). Header,
// tabs and footer live in <state>; a state change is a Patch, never
// a TML rebuild + tml.Check + loom.New per View(). Tab hit-testing
// stays host-owned via tabRects() (loom v0.2.2 has no Surface.Rect).
const loomChromeDoc = `<tml version="1"><state>{"header": "", "tabs": [], "footer": "", "showTabs": false}</state><col gap="0"><text w="fill">{state.header}</text><row if="state.showTabs" gap="0"><text each="state.tabs" as="t" role="{t.role}">{t.text}</text></row><text w="fill">{state.footer}</text></col></tml>`

type loomChromeTab struct {
	Text string `json:"text"`
	Role string `json:"role"` // "accent" for the active tab, "" otherwise
}

type loomChromeState struct {
	Header   string          `json:"header"`
	Tabs     []loomChromeTab `json:"tabs"`
	Footer   string          `json:"footer"`
	ShowTabs bool            `json:"showTabs"`
}

// loomChromeSurface is the one persistent *loom.Surface for chrome
// (Model is copied by Bubble Tea, so the holder is a pointer shared
// by every copy; View patches/renders through it).
type loomChromeSurface struct {
	surf        *loom.Surface
	key         string
	depth       loom.Depth
	depthLocked bool // dumb host: keep ASCII regardless of env
}

func newLoomChromeSurface() *loomChromeSurface {
	doc, problems, err := tml.Check([]byte(loomChromeDoc), nil)
	if err != nil || len(problems) > 0 {
		return nil
	}
	s, err := loom.New(doc, &loom.Options{Palette: loomPalette()})
	if err != nil {
		return nil
	}
	return &loomChromeSurface{surf: s, depth: loomDepth(os.LookupEnv)}
}

type loomChromeHolder struct{ ls *loomChromeSurface }

func (h *loomChromeHolder) get() *loomChromeSurface {
	if h == nil {
		return newLoomChromeSurface() // ephemeral, still correct
	}
	if h.ls == nil {
		h.ls = newLoomChromeSurface()
	}
	return h.ls
}

func (h *loomChromeHolder) flushMouse(msg tea.MouseMsg, bodyTop int) {
	if h == nil {
		return
	}
	if ls := h.get(); ls != nil {
		ls.flushMouse(msg, bodyTop)
	}
}

// sync patches only when the chrome state changed, then renders.
// With no change, no Patch is issued. ok=false on any error.
func (ls *loomChromeSurface) sync(st loomChromeState, width, height int) (*loom.Buffer, bool) {
	if ls == nil || ls.surf == nil || width <= 0 || height <= 0 {
		return nil, false
	}
	raw, _ := json.Marshal(st)
	if string(raw) != ls.key {
		if err := ls.surf.Patch([]tml.Op{
			{Op: "replace", Path: "/header", Value: json.RawMessage(mustJSON(st.Header))},
			{Op: "replace", Path: "/tabs", Value: json.RawMessage(mustJSON(st.Tabs))},
			{Op: "replace", Path: "/footer", Value: json.RawMessage(mustJSON(st.Footer))},
			{Op: "replace", Path: "/showTabs", Value: json.RawMessage(mustJSON(st.ShowTabs))},
		}); err != nil {
			return nil, false
		}
		ls.key = string(raw)
	}
	if !ls.depthLocked {
		if depth := loomDepth(os.LookupEnv); depth != ls.depth {
			ls.surf.SetPalette(loomPalette())
			ls.depth = depth
		}
	}
	buf := ls.surf.Render(width, height)
	if buf == nil || buf.Height() != height {
		return nil, false
	}
	return buf, true
}

// chromeRow reads one row of cells from the rendered buffer (no
// ANSI string split), rebuilding SGR from each cell's colours.
func chromeRow(buf *loom.Buffer, y int) string {
	var b strings.Builder
	styled := false
	var lastFg color.Color
	lastBold := false
	end := buf.Width()
	for end > 0 {
		c := buf.Cell(end-1, y)
		if c.Content != "" && c.Content != " " && c.Content != "\t" {
			break
		}
		end--
	}
	for x := 0; x < end; x++ {
		c := buf.Cell(x, y)
		if c.Content == "" {
			continue
		}
		if c.Fg != lastFg || c.Bold != lastBold {
			b.WriteString("\x1b[m") // reset first: bold-only must not keep Fg
			if c.Fg != nil {
				r, g, bl, _ := c.Fg.RGBA()
				fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm", r>>8, g>>8, bl>>8)
			}
			if c.Bold {
				b.WriteString("\x1b[1m")
			}
			lastFg, lastBold = c.Fg, c.Bold
			styled = true
		}
		b.WriteString(c.Content)
	}
	if styled {
		b.WriteString("\x1b[m")
	}
	return b.String()
}

func mustJSON(v any) []byte {
	b, _ := json.Marshal(v)
	return b
}

func (ls *loomChromeSurface) flushMouse(msg tea.MouseMsg, bodyTop int) {
	if ls == nil || ls.surf == nil {
		return
	}
	lm := convertMouse(msg)
	_, _ = ls.surf.Mouse(loom.Mouse{X: msg.X, Y: msg.Y - bodyTop, Button: lm.Button, Action: lm.Action})
}

// loomChrome renders header/tabbar/footer through the persistent
// chrome surface. Falls back to the lipgloss renderers on any loom
// error. Tab segments are built exactly as renderTabBar/tabRects,
// so host mouse hit-testing (tabRects) stays aligned.
func (m Model) loomChrome(width int) (header, tabbar, footer string, ok bool) {
	show := m.showTabBar()
	st := loomChromeState{
		Header:   stripANSI(m.renderHeader(width)),
		Footer:   stripANSI(m.renderFooter(width)),
		ShowTabs: show,
		Tabs:     []loomChromeTab{},
	}
	if show {
		for i, s := range m.visibleTabs() {
			seg := m.tabLabelAt(s, width)
			if width >= 120 {
				seg = " " + seg + " "
			}
			if i > 0 {
				seg = "│" + seg
			}
			role := ""
			if s.ID == m.currentScreen {
				role = "accent"
			}
			st.Tabs = append(st.Tabs, loomChromeTab{Text: seg, Role: role})
		}
	}
	ls := m.loomChromeSurf.get()
	if ls == nil {
		return "", "", "", false
	}
	if m.dumb && !ls.depthLocked {
		ls.depthLocked = true
		if ls.depth != loom.ASCII {
			ls.surf.SetPalette(loom.DefaultPalette(loom.ASCII))
			ls.depth = loom.ASCII
		}
	}
	want := 2
	if show {
		want = 3
	}
	buf, ok := ls.sync(st, width, want)
	if !ok {
		return "", "", "", false
	}
	if show {
		return chromeRow(buf, 0), chromeRow(buf, 1), chromeRow(buf, 2), true
	}
	return chromeRow(buf, 0), "", chromeRow(buf, 1), true
}

// loomHelpDoc is the help overlay's one static document (PRIV-152):
// a <stack> with an empty under-layer and a <modal open="{state.show}">
// card holding the visible lines. The host owns helpOffset/scroll;
// only /lines and /show are Patched.
const loomHelpDoc = `<tml version="1"><state>{"lines": [], "show": false}</state><stack><col gap="0"></col><modal open="{state.show}"><col gap="0"><row each="state.lines" as="l" gap="0"><text w="fill">{l}</text></row></col></modal></stack></tml>`

type loomHelpSurface struct {
	surf        *loom.Surface
	last        []string
	shown       bool
	depth       loom.Depth
	depthLocked bool
}

func newLoomHelpSurface() *loomHelpSurface {
	doc, problems, err := tml.Check([]byte(loomHelpDoc), nil)
	if err != nil || len(problems) > 0 {
		return nil
	}
	s, err := loom.New(doc, &loom.Options{Palette: loomPalette()})
	if err != nil {
		return nil
	}
	return &loomHelpSurface{surf: s, depth: loomDepth(os.LookupEnv)}
}

type loomHelpHolder struct{ ls *loomHelpSurface }

func (h *loomHelpHolder) get() *loomHelpSurface {
	if h == nil {
		return newLoomHelpSurface()
	}
	if h.ls == nil {
		h.ls = newLoomHelpSurface()
	}
	return h.ls
}

func (h *loomHelpHolder) flushMouse(msg tea.MouseMsg, bodyTop int) {
	if h == nil {
		return
	}
	if ls := h.get(); ls != nil {
		ls.flushMouse(msg, bodyTop)
	}
}

func (ls *loomHelpSurface) sync(lines []string, width, height int) (string, bool) {
	if ls == nil || ls.surf == nil || width <= 0 || height <= 0 {
		return "", false
	}
	if !ls.shown {
		if err := ls.surf.Patch([]tml.Op{{Op: "replace", Path: "/show", Value: json.RawMessage("true")}}); err != nil {
			return "", false
		}
		ls.shown = true
	}
	if !slices.Equal(ls.last, lines) {
		raw, _ := json.Marshal(lines)
		if err := ls.surf.Patch([]tml.Op{{Op: "replace", Path: "/lines", Value: raw}}); err != nil {
			return "", false
		}
		ls.last = append([]string(nil), lines...)
	}
	if !ls.depthLocked {
		if depth := loomDepth(os.LookupEnv); depth != ls.depth {
			ls.surf.SetPalette(loomPalette())
			ls.depth = depth
		}
	}
	return ls.surf.Render(width, height).Render(), true
}

func (ls *loomHelpSurface) flushMouse(msg tea.MouseMsg, bodyTop int) {
	if ls == nil || ls.surf == nil {
		return
	}
	lm := convertMouse(msg)
	_, _ = ls.surf.Mouse(loom.Mouse{X: msg.X, Y: msg.Y - bodyTop, Button: lm.Button, Action: lm.Action})
}

// loomHelpBody renders the help overlay through one persistent
// *loom.Surface. The host owns helpOffset/scroll; only the visible
// plain lines are Patched. Falls back to helpWindow.
func (m Model) loomHelpBody(width, height int) string {
	fallback := func() string { return joinLines(m.helpWindow(height)) }
	if width <= 0 || height < 3 {
		return fallback()
	}
	lines := m.helpWindow(height - 2) // modal border rows
	for i := range lines {
		lines[i] = truncateRunes(lines[i], width-4) // modal border + inset: no wrap
	}
	if len(lines) == 0 {
		return fallback()
	}
	ls := m.loomHelp.get()
	if ls == nil {
		return fallback()
	}
	lockDumbDepthHelp(ls, m.dumb)
	if v, ok := ls.sync(lines, width, height); ok {
		return v
	}
	return fallback()
}

func lockDumbDepthHelp(ls *loomHelpSurface, dumb bool) {
	if !dumb || ls == nil || ls.depthLocked {
		return
	}
	ls.depthLocked = true
	if ls.depth != loom.ASCII {
		ls.surf.SetPalette(loom.DefaultPalette(loom.ASCII))
		ls.depth = loom.ASCII
	}
}
