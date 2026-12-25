package tui

import (
	"encoding/json"
	"os"
	"regexp"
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
func (ls *loomChromeSurface) sync(st loomChromeState, width, height int) (string, bool) {
	if ls == nil || ls.surf == nil || width <= 0 || height <= 0 {
		return "", false
	}
	raw, _ := json.Marshal(st)
	if string(raw) != ls.key {
		if err := ls.surf.Patch([]tml.Op{
			{Op: "replace", Path: "/header", Value: json.RawMessage(mustJSON(st.Header))},
			{Op: "replace", Path: "/tabs", Value: json.RawMessage(mustJSON(st.Tabs))},
			{Op: "replace", Path: "/footer", Value: json.RawMessage(mustJSON(st.Footer))},
			{Op: "replace", Path: "/showTabs", Value: json.RawMessage(mustJSON(st.ShowTabs))},
		}); err != nil {
			return "", false
		}
		ls.key = string(raw)
	}
	if !ls.depthLocked {
		if depth := loomDepth(os.LookupEnv); depth != ls.depth {
			ls.surf.SetPalette(loomPalette())
			ls.depth = depth
		}
	}
	return ls.surf.Render(width, height).Render(), true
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

var chromeTrailANSI = regexp.MustCompile(`\s+(\x1b\[[0-9;]*m)*$`)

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
	v, ok := ls.sync(st, width, want)
	if !ok {
		return "", "", "", false
	}
	lines := strings.Split(v, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(chromeTrailANSI.ReplaceAllString(lines[i], "$1"), " \t")
	}
	if len(lines) != want {
		return "", "", "", false
	}
	if show {
		return lines[0], lines[1], lines[2], true
	}
	return lines[0], "", lines[1], true
}

// loomHelpBody renders the help overlay through one persistent
// *loom.Surface (PRIV-145). The host owns helpOffset/scroll; only
// the visible plain lines are Patched. Falls back to helpWindow.
func (m Model) loomHelpBody(width, height int) string {
	fallback := func() string { return joinLines(m.helpWindow(height)) }
	if width <= 0 || height <= 0 {
		return fallback()
	}
	lines := m.helpWindow(height)
	if len(lines) == 0 {
		return fallback()
	}
	bl := make([]loomBlockLine, len(lines))
	for i, l := range lines {
		bl[i] = loomBlockLine{Text: l}
	}
	ls := m.loomHelp.get()
	if ls == nil {
		return fallback()
	}
	lockDumbDepth(ls, m.dumb)
	if v, ok := ls.sync(bl, width, height); ok {
		return v
	}
	return fallback()
}
