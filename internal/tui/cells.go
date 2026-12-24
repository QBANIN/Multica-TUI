package tui

import (
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/gdamore/tcell/v2"
)

// Cell-buffer rendering for boxed screens (spike result, spec PRIV-134 §2):
// Bubble Tea owns Model/Update/keys; the View is painted into a grid of
// cells first and only then turned into an ANSI string. Text is truncated
// while still plain and styled only as a contiguous run of cells, so a
// style escape can never be split and no orphan border cell survives a
// repaint. The same grid can be pushed to a real tcell.Screen
// (PutOnScreen), which is the differential-rendering path.

type cellKind int

const (
	kindPlain cellKind = iota
	kindAccent
	kindTitle
	kindLabel
	kindMuted
	kindErr
	kindOK
	kindWarn
	kindSelected
)

type cell struct {
	r    rune
	kind cellKind
}

type cellBuf struct {
	w, h  int
	cells []cell
}

func newCellBuf(w, h int) *cellBuf {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	b := &cellBuf{w: w, h: h, cells: make([]cell, w*h)}
	for i := range b.cells {
		b.cells[i] = cell{r: ' '}
	}
	return b
}

func (b *cellBuf) set(x, y int, r rune, k cellKind) {
	if x < 0 || y < 0 || x >= b.w || y >= b.h {
		return
	}
	b.cells[y*b.w+x] = cell{r: r, kind: k}
}

// write paints plain text at (x,y), truncating runes at the buffer edge.
// Returns the next free x. Callers must pass plain text only.
func (b *cellBuf) write(x, y int, plain string, k cellKind) int {
	for _, r := range plain {
		if x >= b.w {
			break
		}
		b.set(x, y, r, k)
		x++
	}
	return x
}

// drawBox paints a true-cornered frame. dumb selects + - |.
func (b *cellBuf) drawBox(x, y, w, h int, dumb bool) {
	if w < 2 || h < 2 {
		return
	}
	tl, tr, bl, br, horiz, vert := "┌", "┐", "└", "┘", "─", "│"
	if dumb {
		tl, tr, bl, br, horiz, vert = "+", "+", "+", "+", "-", "|"
	}
	b.write(x, y, tl, kindPlain)
	for i := 1; i < w-1; i++ {
		b.set(x+i, y, []rune(horiz)[0], kindPlain)
	}
	b.write(x+w-1, y, tr, kindPlain)
	for row := y + 1; row < y+h-1; row++ {
		b.set(x, row, []rune(vert)[0], kindPlain)
		b.set(x+w-1, row, []rune(vert)[0], kindPlain)
	}
	b.write(x, y+h-1, bl, kindPlain)
	for i := 1; i < w-1; i++ {
		b.set(x+i, y+h-1, []rune(horiz)[0], kindPlain)
	}
	b.write(x+w-1, y+h-1, br, kindPlain)
}

// seg is one plain, already-truncated run of a row.
type seg struct {
	text string
	kind cellKind
}

// boxRows builds a centred frame of w columns (w<=76, full width when
// w<12) whose body is rows of segments. The bottom border always wins:
// when the frame is taller than bodyHeight, body rows are dropped from
// the bottom, never the frame. Returns lines (with left pad) and, when
// rowOffsets is non-nil, the body-row offsets (from the top border)
// recorded by recordRow calls made while building rows.
func (m Model) boxRows(width, bodyHeight int, rows [][]seg, fieldRows *[]int) []string {
	w := m.planWidth(width)
	if w < 12 {
		w = width
	}
	if w < 2 {
		return nil
	}
	compact := width < 40 || bodyHeight < 20
	pad := 0
	if width >= 40 && !compact {
		pad = (width - w) / 2
	}
	// Drop body rows from the bottom so top+body+bottom fits.
	maxBody := bodyHeight - 2
	if maxBody < 0 {
		maxBody = 0
	}
	if len(rows) > maxBody {
		rows = rows[:maxBody]
	}
	// Recompute field rows against the kept rows: fieldRows are indices
	// into the original rows slice; keep only those still present.
	if fieldRows != nil {
		kept := (*fieldRows)[:0]
		for _, r := range *fieldRows {
			if r < len(rows) {
				kept = append(kept, r)
			}
		}
		*fieldRows = kept
	}
	buf := newCellBuf(w, len(rows)+2)
	buf.drawBox(0, 0, w, len(rows)+2, m.dumb)
	inner := w - 2
	for y, row := range rows {
		x := 1
		for _, s := range row {
			// Truncate plain, then style: never touch a styled string.
			text := truncateRunes(s.text, max(0, inner-(x-1)))
			if text == "" {
				continue
			}
			x = buf.write(x, y+1, text, s.kind)
			if x > w-1 {
				break
			}
		}
	}
	lines := buf.render(m.st)
	if pad > 0 {
		p := strings.Repeat(" ", pad)
		for i := range lines {
			lines[i] = p + lines[i]
		}
	}
	return lines
}

func (b *cellBuf) render(st styles) []string {
	if b.w == 0 || b.h == 0 {
		return nil
	}
	lines := make([]string, 0, b.h)
	for y := 0; y < b.h; y++ {
		var sb strings.Builder
		row := b.cells[y*b.w : (y+1)*b.w]
		for x := 0; x < len(row); {
			j := x
			for j < len(row) && row[j].kind == row[x].kind {
				j++
			}
			var plain strings.Builder
			for _, c := range row[x:j] {
				plain.WriteRune(c.r)
			}
			if row[x].kind == kindPlain {
				sb.WriteString(plain.String())
			} else {
				sb.WriteString(styleForKind(st, row[x].kind).Render(plain.String()))
			}
			x = j
		}
		lines = append(lines, sb.String())
	}
	return lines
}

func styleForKind(st styles, k cellKind) lipgloss.Style {
	switch k {
	case kindAccent:
		return st.accent
	case kindTitle:
		return st.title
	case kindLabel:
		return st.label
	case kindMuted:
		return st.muted
	case kindErr:
		return st.err
	case kindOK:
		return st.ok
	case kindWarn:
		return st.warn
	case kindSelected:
		return st.selected
	}
	return st.muted
}

// PutOnScreen pushes the buffer to a tcell screen (differential path:
// callers compare with Diff and only rewrite changed cells).
func PutOnScreen(screen tcell.Screen, b *cellBuf) {
	for y := 0; y < b.h; y++ {
		for x := 0; x < b.w; x++ {
			c := b.cells[y*b.w+x]
			screen.SetContent(x, y, c.r, nil, tcellStyle(c.kind))
		}
	}
}

func tcellStyle(k cellKind) tcell.Style {
	s := tcell.StyleDefault
	switch k {
	case kindAccent:
		s = s.Bold(true).Foreground(tcell.PaletteColor(75))
	case kindTitle:
		s = s.Bold(true).Foreground(tcell.PaletteColor(255))
	case kindLabel:
		s = s.Foreground(tcell.PaletteColor(250))
	case kindMuted:
		s = s.Dim(true).Foreground(tcell.PaletteColor(244))
	case kindErr:
		s = s.Foreground(tcell.PaletteColor(203))
	case kindOK:
		s = s.Foreground(tcell.PaletteColor(42))
	case kindWarn:
		s = s.Foreground(tcell.PaletteColor(214))
	case kindSelected:
		s = s.Reverse(true).Bold(true)
	}
	return s
}

// cellChange is one differing cell between two buffers.
type cellChange struct {
	x, y int
	c    cell
}

// Diff returns the cells of next that differ from prev (full repaint
// when sizes differ).
func Diff(prev, next *cellBuf) []cellChange {
	if prev == nil || prev.w != next.w || prev.h != next.h {
		var out []cellChange
		for y := 0; y < next.h; y++ {
			for x := 0; x < next.w; x++ {
				out = append(out, cellChange{x, y, next.cells[y*next.w+x]})
			}
		}
		return out
	}
	var out []cellChange
	for i := range next.cells {
		if prev.cells[i] != next.cells[i] {
			out = append(out, cellChange{i % next.w, i / next.w, next.cells[i]})
		}
	}
	return out
}

// frameCorners returns the glyph set for a string frame (plan screens).
func frameCorners(dumb bool) (tl, tr, bl, br, horiz, vert string) {
	if dumb {
		return "+", "+", "+", "+", "-", "|"
	}
	return "┌", "┐", "└", "┘", "─", "│"
}

// fitBox keeps the bottom border: if out (top, body..., bottom) is taller
// than bodyHeight, body rows are dropped from the bottom.
func fitBox(out []string, bodyHeight int) []string {
	if bodyHeight <= 0 || len(out) <= bodyHeight {
		return out
	}
	if bodyHeight < 2 {
		return out[:1]
	}
	return append(out[:1], append(append([]string{}, out[1 : len(out)-1][:bodyHeight-2]...), out[len(out)-1])...)
}
