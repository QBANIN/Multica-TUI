package tui

import (
	"encoding/json"
	"os"
	"slices"

	tea "github.com/charmbracelet/bubbletea"
	"tuios.dev/loom"
	"tuios.dev/tml"
)

// loomFormDoc is the one static document for config/plan forms
// (PRIV-151): a loom <modal> frame (Unicode at every depth; mono drops
// colour only) whose inner lines live in <state>.fields, so a state change is
// a Patch, never a TML rebuild + tml.Check + loom.New. sel comes from
// the host focus, not from matching a bar glyph in the text.
// loomFormDoc is the unframed form body (PRIV-168 round 2): the root
// Surface owns the only window frame.
const loomFormDoc = `<tml version="1"><state>{"fields": []}</state><col gap="0"><row each="state.fields" as="f" gap="0"><text if="f.sel" role="accent" w="fill">{f.text}</text><text if="!f.sel" w="fill">{f.text}</text></row></col></tml>`

// loomFormLine is one inner form line; sel marks the focused field.
type loomFormLine struct {
	Text string `json:"text"`
	Sel  bool   `json:"sel"`
}

// loomFormSurface is the one persistent *loom.Surface per form screen.
// Model is copied by Bubble Tea, so the holder is a pointer shared by
// every copy; View patches/renders through it.
type loomFormSurface struct {
	surf  *loom.Surface
	last  []loomFormLine
	depth loom.Depth
	mono  bool // NO_COLOR/TERM=dumb: Unicode, no colour
	gen   int64
}

func newLoomFormSurface() *loomFormSurface {
	doc, problems, err := tml.Check([]byte(loomFormDoc), nil)
	if err != nil || len(problems) > 0 {
		return nil
	}
	s, err := loom.New(doc, &loom.Options{Palette: loomPalette()})
	if err != nil {
		return nil
	}
	return &loomFormSurface{surf: s, depth: depthFor(os.LookupEnv), mono: monoFor(os.LookupEnv)}
}

// loomFormHolder is a pointer-shared holder for one form surface, so a
// surface created lazily from a value-receiver View survives copies.
type loomFormHolder struct{ ls *loomFormSurface }

func (h *loomFormHolder) get() *loomFormSurface {
	if h == nil {
		return newLoomFormSurface() // ephemeral, still correct
	}
	if h.ls == nil {
		h.ls = newLoomFormSurface()
	}
	return h.ls
}

func (h *loomFormHolder) flushMouse(msg tea.MouseMsg, bodyTop int) {
	if h == nil {
		return
	}
	if ls := h.get(); ls != nil {
		ls.flushMouse(msg, bodyTop)
	}
}

// sync patches /fields only when the visible lines changed, then
// renders. With no change, no Patch is issued. ok=false on any error
// -> fallback.
func (ls *loomFormSurface) sync(lines []loomFormLine, width, height int) (string, bool) {
	if ls == nil || ls.surf == nil || width <= 0 || height <= 0 {
		return "", false
	}
	if !slices.EqualFunc(ls.last, lines, func(a, b loomFormLine) bool { return a == b }) {
		raw, _ := json.Marshal(lines)
		if err := ls.surf.Patch([]tml.Op{{Op: "replace", Path: "/fields", Value: raw}}); err != nil {
			return "", false
		}
		ls.last = append([]loomFormLine(nil), lines...)
	}
	if depth, mono := depthFor(os.LookupEnv), monoFor(os.LookupEnv); depth != ls.depth || mono != ls.mono || currentLoomThemeGen() != ls.gen {
		ls.surf.SetPalette(loomPaletteFor(depth, mono))
		ls.depth, ls.mono, ls.gen = depth, mono, currentLoomThemeGen()
	}
	return ls.surf.Render(width, height).Render(), true
}

func (ls *loomFormSurface) flushMouse(msg tea.MouseMsg, bodyTop int) {
	if ls == nil || ls.surf == nil {
		return
	}
	lm := convertMouse(msg)
	_, _ = ls.surf.Mouse(loom.Mouse{X: msg.X, Y: msg.Y - bodyTop, Button: lm.Button, Action: lm.Action})
}

// formLines converts plain inner lines to loomFormLine with sel set on
// the given inner-line range (focused field), not on a text glyph.
func formLines(lines []string, selFrom, selTo int) []loomFormLine {
	out := make([]loomFormLine, len(lines))
	for i, l := range lines {
		out[i] = loomFormLine{Text: stripANSI(sanitizeLine(l)), Sel: i >= selFrom && i < selTo}
	}
	return out
}

func (m Model) registerForm(starts, ends []int) {
	if m.windows == nil || m.width <= 0 || m.height <= 0 {
		return
	}
	m.windows.layoutForm(m, m.width, m.height, starts, ends)
}

// loomConfigBody renders the config form through one persistent
// *loom.Surface (PRIV-151), same pattern as PRIV-141..150. The host
// builds plain inner lines (configInnerLines); the modal frame and
// focus highlight come from loom state. Falls back to
// configBodyLines on any loom error.
func (m Model) loomConfigBody(width, height int) string {
	fallback := func() string { return joinLines(m.configBodyLines(width, height)) }
	if width <= 0 || height <= 0 {
		return fallback()
	}
	var lines []string
	var starts, ends []int
	selFrom, selTo := -1, -1
	if m.config.mode == configEditing && m.config.loginPhase == loginIdle && (m.config.section == sectionServer || m.config.section == sectionNotifications) {
		lines, starts, ends = m.configInnerLines(width, height)
		m.registerForm(starts, ends)
		pos := -1
		for i, f := range m.config.section.fields() {
			if f == m.config.focus {
				pos = i
			}
		}
		if pos >= 0 && pos < len(starts) {
			selFrom, selTo = starts[pos], ends[pos]
			// Non-compact fields are label+value rows; highlight both.
			// Compact fields are one row; sel range already covers it.
			if width >= 40 && height >= 20 && selTo > selFrom+1 {
				selTo = selFrom + 2
			}
		}
	} else {
		lines = m.configBodyLines(width, height)
	}
	if len(lines) == 0 {
		return fallback()
	}
	ls := m.loomConfig.get()
	if ls == nil {
		return fallback()
	}
	if v, ok := ls.sync(formLines(lines, selFrom, selTo), width, height); ok {
		return v
	}
	return fallback()
}

// loomPlanBody renders the new-plan form through one persistent
// *loom.Surface (PRIV-151). The host builds plain inner lines
// (planInnerLines) and owns the textarea/pickers; the focused field's
// lines are sel from focus. Falls back to planBodyLines on any loom
// error.
func (m Model) loomPlanBody(width, height int) string {
	fallback := func() string { return joinLines(m.planBodyLines(width, height)) }
	if width <= 0 || height <= 0 {
		return fallback()
	}
	lines, starts, ends := m.planInnerLines(width, height)
	if len(starts) > 0 {
		m.registerForm(starts, ends)
	}
	if len(lines) == 0 {
		return fallback()
	}
	selFrom, selTo := -1, -1
	if m.plan.mode == planEditing && int(m.plan.focus) < len(starts) {
		selFrom, selTo = starts[m.plan.focus], ends[m.plan.focus]
	}
	ls := m.loomPlan.get()
	if ls == nil {
		return fallback()
	}
	if v, ok := ls.sync(formLines(lines, selFrom, selTo), width, height); ok {
		return v
	}
	return fallback()
}
