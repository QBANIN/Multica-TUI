package tui

import (
	"image/color"
	"strings"
	"testing"

	"tuios.dev/shot"
)

// shotGrid converts a cell buffer to a tuios shot grid (test-only use of
// shot: render-to-text instead of pty). Palette colors are folded to
// RGB approximations; only the plain-text layout is asserted.
func shotGrid(b *cellBuf) *shot.Grid {
	g := shot.NewGrid(b.w, b.h, color.RGBA{220, 220, 220, 255}, color.RGBA{0, 0, 0, 255})
	for y := 0; y < b.h; y++ {
		for x := 0; x < b.w; x++ {
			c := b.cells[y*b.w+x]
			cell := shot.Cell{Width: 1, BGDefault: true, FG: g.FG, BG: g.BG}
			if c.r != ' ' {
				cell.Cluster = string(c.r)
			}
			switch c.kind {
			case kindAccent:
				cell.Bold = true
			case kindErr:
				cell.FG = color.RGBA{255, 85, 85, 255}
			case kindOK:
				cell.FG = color.RGBA{85, 255, 85, 255}
			case kindMuted:
				cell.Faint = true
			case kindSelected:
				cell.FG, cell.BG = g.BG, g.FG
			}
			g.Cells[y][x] = cell
		}
	}
	return g
}

func TestShotRendersCellBufFrame(t *testing.T) {
	b := newCellBuf(12, 4)
	b.drawBox(0, 0, 12, 4, false)
	b.write(1, 1, "Hi", kindAccent)
	got := string(shot.RenderText(shotGrid(b)))
	want := "┌──────────┐\n│Hi        │\n│          │\n└──────────┘\n"
	if got != want {
		t.Errorf("shot render:\n%q\nwant:\n%q", got, want)
	}
	if strings.Contains(string(shot.RenderANSI(shotGrid(b))), "\x1b[38;5;") {
		t.Error("shot ANSI should use RGB, not 256 palette")
	}
}
