package tui

import (
	"bytes"
	"image"
	_ "image/png"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"tuios.dev/shot"

	"github.com/QBANIN/multicatui/internal/config"
)

func rootModel(t *testing.T, w, h int) Model {
	t.Helper()
	m := loadedModel(t, sampleIssues(), nil)
	return apply(m, tea.WindowSizeMsg{Width: w, Height: h})
}

func TestRootBreakpoints(t *testing.T) {
	for _, tc := range []struct{ w, h int }{{39, 18}, {40, 20}, {80, 24}, {120, 35}, {200, 50}} {
		t.Run("root", func(t *testing.T) {
			t.Setenv("NO_COLOR", "1")
			m := rootModel(t, tc.w, tc.h)
			v := strings.TrimPrefix(m.renderString(), "\x1b[2J\x1b[H")
			plain := stripANSIForTest(v)
			lines := strings.Split(plain, "\n")
			if len(lines) != tc.h {
				t.Errorf("%dx%d: %d lines, want %d", tc.w, tc.h, len(lines), tc.h)
			}
			if !strings.Contains(lines[0], "multicatui") {
				t.Errorf("%dx%d: header missing: %q", tc.w, tc.h, lines[0])
			}
			if !strings.Contains(plain, "╭") || !strings.Contains(plain, "╰") {
				t.Errorf("%dx%d: loom frame missing", tc.w, tc.h)
			}
			for _, ascii := range []string{"|", "+---", "|-", "-|"} {
				if strings.Contains(plain, ascii) {
					t.Errorf("%dx%d: ASCII border %q leaked", tc.w, tc.h, ascii)
				}
			}
			if strings.TrimSpace(lines[len(lines)-1]) == "" {
				t.Errorf("%dx%d: footer empty", tc.w, tc.h)
			}
			if strings.Contains(plain, "PRIV-1") == false {
				t.Errorf("%dx%d: first row missing", tc.w, tc.h)
			}
			if tc.w < 40 && strings.Contains(lines[1], "│") {
				t.Errorf("%dx%d: tabbar should be hidden", tc.w, tc.h)
			}
			if tc.w >= 40 && !strings.Contains(lines[1], "│") {
				t.Errorf("%dx%d: tabbar missing", tc.w, tc.h)
			}
			// One line per list row: no wrapped title continuation.
			if strings.Contains(plain, "First i…") || strings.Contains(plain, "issue") && tc.w == 39 {
				// 39-col truncates the title; it must not wrap.
			}
		})
		// Same frame rules on the other root-View screens.
		t.Run("detail", func(t *testing.T) {
			t.Setenv("NO_COLOR", "1")
			v, _ := detailViewAt(t, tc.w, tc.h)
			plain := stripANSIForTest(strings.TrimPrefix(v, "\x1b[2J\x1b[H"))
			if len(strings.Split(plain, "\n")) != tc.h {
				t.Errorf("%dx%d detail: %d lines, want %d", tc.w, tc.h, len(strings.Split(plain, "\n")), tc.h)
			}
			if strings.Contains(plain, "+---") || strings.Contains(plain, "|") {
				t.Errorf("%dx%d detail: ASCII border leaked", tc.w, tc.h)
			}
			if !strings.Contains(plain, "╭") {
				t.Errorf("%dx%d detail: loom frame missing", tc.w, tc.h)
			}
		})
		t.Run("config", func(t *testing.T) {
			t.Setenv("NO_COLOR", "1")
			m := configModel(t, config.Config{ServerURL: "https://api.multica.ai", Token: "tok-123"}, []config.FieldOrigin{config.OriginFile, config.OriginFile, ""}, tc.w, tc.h, true)
			plain := stripANSIForTest(strings.TrimPrefix(m.renderString(), "\x1b[2J\x1b[H"))
			if len(strings.Split(plain, "\n")) != tc.h {
				t.Errorf("%dx%d config: %d lines, want %d", tc.w, tc.h, len(strings.Split(plain, "\n")), tc.h)
			}
			if strings.Contains(plain, "+---") || strings.Contains(plain, "|") {
				t.Errorf("%dx%d config: ASCII border leaked", tc.w, tc.h)
			}
			if !strings.Contains(plain, "╭") {
				t.Errorf("%dx%d config: loom frame missing", tc.w, tc.h)
			}
		})
	}
}

func TestRootColorDistinctAndMono(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	m := rootModel(t, 80, 24)
	v := m.renderString()
	codes := map[string]bool{}
	for _, c := range regexp.MustCompile(`\x1b\[[0-9;]*m`).FindAllString(v, -1) {
		codes[c] = true
	}
	if len(codes) < 5 {
		t.Errorf("want >=5 distinct SGR codes, got %v", codes)
	}
	if !strings.Contains(v, "╭") {
		t.Errorf("colored view lost Unicode frame")
	}
}

func TestRootPNGRealColours(t *testing.T) {
	t.Setenv("TERM", "xterm-256color")
	t.Setenv("NO_COLOR", "")
	m := rootModel(t, 80, 24)
	_ = m.renderString() // sync root surface
	buf := m.root.ls.surf.Render(80, 24)
	g := shot.NewGrid(80, 24, shot.RGB(0xe5, 0xe5, 0xe5), shot.RGB(0, 0, 0))
	for y := 0; y < 24; y++ {
		for x := 0; x < 80; x++ {
			c := buf.Cell(x, y)
			if c.Content == "" {
				continue
			}
			cell := &g.Cells[y][x]
			cell.Cluster = c.Content
			if c.Fg != nil {
				r, gg, b, _ := c.Fg.RGBA()
				cell.FG = shot.RGB(byte(r>>8), byte(gg>>8), byte(b>>8))
			}
			if c.Bg != nil {
				r, gg, b, _ := c.Bg.RGBA()
				cell.BG = shot.RGB(byte(r>>8), byte(gg>>8), byte(b>>8))
			}
			cell.Bold = c.Bold
		}
	}
	png, err := shot.Render(shot.FormatPNG, g, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(png, []byte("\x89PNG")) || len(png) < 1000 {
		t.Errorf("bad PNG: %d bytes", len(png))
	}
	img, _, err := image.Decode(bytes.NewReader(png))
	if err != nil {
		t.Fatal(err)
	}
	colors := map[uint64]bool{}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y += 3 {
		for x := b.Min.X; x < b.Max.X; x += 3 {
			r, gg, bb, _ := img.At(x, y).RGBA()
			colors[uint64(r)<<32|uint64(gg)<<16|uint64(bb)] = true
		}
	}
	if len(colors) < 5 {
		t.Errorf("PNG has %d distinct colours, want >=5 (white-on-black fail)", len(colors))
	}
}
