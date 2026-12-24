package tui

import (
	"fmt"
	"image/color"
	"os"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"tuios.dev/loom"
	"tuios.dev/swatch"
	"tuios.dev/swatch/termconfig"
	"tuios.dev/tml"
)

// loomListBody renders the Issues list through tuios loom/tml (PRIV-136
// Stage 2 spike): flex layout, view.width drop rules and semantic palette
// depths from loom; the host (Model) still owns cursor, filters, keys and
// mouse actions. Config/Plan/Preview keep the tcell cell-buffer.
// The surface is rebuilt on each View: retained-tree state is not needed
// while the host owns the cursor. Rects of visible rows are remembered
// for loomRowAt (hit-testing) until the next render.
func (m Model) loomListBody(width, height int) string {
	if m.loading && !m.fetched || m.err != nil && len(m.issues) == 0 || len(m.issues) == 0 {
		return joinLines(m.listBodyLines(width, height))
	}
	filtered := m.filtered()
	if len(filtered) == 0 {
		return joinLines(m.listBodyLines(width, height))
	}
	offset := m.offset
	if offset < 0 || offset > len(filtered) {
		offset = 0
	}
	end := min(offset+height, len(filtered))
	var b strings.Builder
	b.WriteString(`<tml version="1">`)
	b.WriteString(`<col gap="0">`)
	for i := offset; i < end; i++ {
		iss := filtered[i]
		sel := i == m.cursor
		fmt.Fprintf(&b, `<row id="row-%d" gap="2">`, i)
		if sel {
			b.WriteString(`<text role="accent">&gt;</text>`)
		} else {
			b.WriteString(`<text> </text>`)
		}
		b.WriteString(`<text role="accent">` + xmlEscape(iss.Identifier) + `</text>`)
		b.WriteString(`<text w="fill">` + xmlEscape(iss.Title) + `</text>`)
		if width >= 80 {
			b.WriteString(`<text role="info">` + xmlEscape(iss.Status) + `</text>`)
		}
		if width >= 120 {
			b.WriteString(`<text role="warning">` + xmlEscape(iss.Priority) + `</text>`)
			if iss.AssigneeID != nil {
				b.WriteString(`<text role="dim">` + xmlEscape(*iss.AssigneeID) + `</text>`)
			} else if iss.AssigneeType != "" {
				b.WriteString(`<text role="dim">` + xmlEscape(iss.AssigneeType) + `</text>`)
			}
		}
		b.WriteString(`</row>`)
	}
	b.WriteString(`</col></tml>`)
	doc, problems, err := tml.Check([]byte(b.String()), nil)
	if err != nil || len(problems) > 0 {
		return joinLines(m.listBodyLines(width, height)) // fall back, never blank
	}
	s, err := loom.New(doc, &loom.Options{Palette: loomListPalette()})
	if err != nil {
		return joinLines(m.listBodyLines(width, height))
	}
	buf := s.Render(width, height)
	m.loomFirst, m.loomCount = offset, end-offset // rows are one line each
	return buf.Render()
}

// loomListPalette picks a loom depth from the environment (first match
// wins), per the Stage 1 spec: NO_COLOR/TERM=dumb -> ASCII, COLORTERM
// truecolor/24bit -> TrueColor, TERM *256color* -> Color256, else Color16.
// A static swatch termconfig palette from $MULTICATUI_THEME, when set,
// feeds the roles; ErrNotFound falls back to loom.DefaultPalette.
func loomListPalette() *loom.Palette {
	depth := loomListDepth(os.Getenv)
	if path := os.Getenv("MULTICATUI_THEME"); path != "" {
		if p, _, err := termconfig.Load(path); err == nil {
			return loom.NewPalette(depth, loomRoles(p))
		}
	}
	return loom.DefaultPalette(depth)
}

func loomListDepth(getenv func(string) string) loom.Depth {
	if getenv("NO_COLOR") != "" || getenv("TERM") == "dumb" {
		return loom.ASCII
	}
	switch getenv("COLORTERM") {
	case "truecolor", "24bit":
		return loom.TrueColor
	}
	if strings.Contains(getenv("TERM"), "256color") {
		return loom.Color256
	}
	return loom.Color16
}

func loomRoles(p swatch.Palette) map[string]color.Color {
	return map[string]color.Color{
		"panel": p.Background, "text": p.Foreground, "accent": p.Accent,
		"mute": p.Muted, "dim": p.Muted, "border": p.Border,
		"success": p.Success, "error": p.Error, "warning": p.Warning, "info": p.Info,
	}
}

// loomRowAt hit-tests the last rendered loom surface: (x, y) in screen
// coordinates, y relative to the body top (same convention as handleMouse).
func (m Model) loomRowAt(x, y int) (int, bool) {
	// loom v0.2.2 has no Surface.Rect (main-only): rows are one line each,
	// starting at the first visible row, so y maps directly to an index.
	if y < 0 || y >= m.loomCount {
		return 0, false
	}
	return m.loomFirst + y, true
}

// loomHandleMouse routes a left press on the loom Issues list to a row.
func (m Model) loomHandleMouse(msg tea.MouseMsg) (Model, tea.Cmd, bool) {
	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft {
		return m, nil, false
	}
	idx, ok := m.loomRowAt(msg.X, msg.Y-m.bodyTop())
	if !ok {
		return m, nil, false
	}
	double := m.lastClick.screen == m.currentScreen && m.lastClick.row == idx &&
		m.now().Sub(m.lastClick.at) <= 500*time.Millisecond
	m.lastClick = clickMark{screen: m.currentScreen, row: idx, at: m.now()}
	if m.cursor != idx {
		m.cursor, m.notice = idx, ""
		m.ensureVisible()
	}
	if double && len(m.filtered()) > 0 {
		m2, cmd := m.openDetail(m.filtered()[idx])
		m2.backStack = append(m2.backStack, ScreenIssues)
		return m2, cmd, true
	}
	return m, nil, true
}

func xmlEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}
