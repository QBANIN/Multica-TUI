package tui

import (
	"strings"
)

// loomConfigBody renders the config form through one persistent
// *loom.Surface (PRIV-144), same pattern as PRIV-141..143. The host
// still builds the frame (configFrame/configBodyLines, cell kinds,
// focus glyphs) and owns editing; only the ANSI styling is stripped
// before the Patch, so a state change is a Patch, never a TML rebuild
// + tml.Check + loom.New. Falls back to configBodyLines on any loom
// error. Mouse hit-testing stays in handleConfigMouse (loom v0.2.2
// has no Surface.Rect(id)).
func (m Model) loomConfigBody(width, height int) string {
	fallback := func() string { return joinLines(m.configBodyLines(width, height)) }
	if width <= 0 || height <= 0 {
		return fallback()
	}
	var lines []string
	sel := map[int]bool{}
	if m.config.mode == configEditing && m.config.loginPhase == loginIdle {
		var fieldRows []int
		lines, fieldRows = m.configFrame(width, height)
		if m.config.focus < 3 && int(m.config.focus) < len(fieldRows) {
			compact := width < 40 || height < 20
			sel[fieldRows[m.config.focus]+1] = true // label row
			if !compact {
				sel[fieldRows[m.config.focus]+2] = true // value row
			}
		}
	} else {
		lines = m.configBodyLines(width, height)
	}
	if len(lines) == 0 {
		return fallback()
	}
	bl := make([]loomBlockLine, len(lines))
	for i, l := range lines {
		bl[i] = loomBlockLine{Text: stripANSI(l), Sel: sel[i]}
	}
	ls := m.loomConfig.get()
	if ls == nil {
		return fallback()
	}
	lockDumbDepth(ls, m.dumb)
	if v, ok := ls.sync(bl, width, height); ok {
		return v
	}
	return fallback()
}

// loomPlanBody renders the new-plan form through one persistent
// *loom.Surface (PRIV-144). The host still builds the frame
// (planBodyLines/planFrameH) and owns the textarea/pickers; the
// focused field's bar glyph marks its lines selected. Falls back to
// planBodyLines on any loom error.
func (m Model) loomPlanBody(width, height int) string {
	fallback := func() string { return joinLines(m.planBodyLines(width, height)) }
	if width <= 0 || height <= 0 {
		return fallback()
	}
	lines := m.planBodyLines(width, height)
	if len(lines) == 0 {
		return fallback()
	}
	bar := planBar(m.dumb)
	bl := make([]loomBlockLine, len(lines))
	for i, l := range lines {
		plain := stripANSI(l)
		bl[i] = loomBlockLine{Text: plain, Sel: m.plan.mode != planSuccess && strings.Contains(plain, bar)}
	}
	ls := m.loomPlan.get()
	if ls == nil {
		return fallback()
	}
	lockDumbDepth(ls, m.dumb)
	if v, ok := ls.sync(bl, width, height); ok {
		return v
	}
	return fallback()
}
