package tui

import (
	"encoding/json"
	"fmt"
	"image/color"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/charmbracelet/x/ansi"

	tea "charm.land/bubbletea/v2"
	"tuios.dev/loom"
	"tuios.dev/swatch"
	"tuios.dev/swatch/termconfig"
	"tuios.dev/tml"
)

// loomCell is one TML <text> in a loom row; fill makes it absorb slack.
type loomCell struct {
	text  string
	role  string
	fill  bool
	badge bool // render as <badge>: hue fg on role tint bg, bold
}

type loomRow struct{ cells []loomCell }

// loomRowsBody renders rows through tuios loom/tml at the spec's
// breakpoints (host-owned `view.width` drop rules, collapse is main-only).
// The host owns cursor/offset; rows are one line each starting at offset.
// Falls back to fallback() on any TML/loom error so View never blanks.
func loomRowsBody(rows []loomRow, cursor, offset, width, height int, fallback func() string) string {
	if len(rows) == 0 || width <= 0 || height <= 0 {
		return fallback()
	}
	end := min(offset+height, len(rows))
	if offset < 0 || offset >= len(rows) {
		offset, end = 0, min(height, len(rows))
	}
	var b strings.Builder
	b.WriteString(`<tml version="1"><col gap="0">`)
	for i := offset; i < end; i++ {
		fmt.Fprintf(&b, `<row id="row-%d" gap="2">`, i)
		if i == cursor {
			b.WriteString(`<text role="accent">&gt;</text>`)
		} else {
			b.WriteString(`<text> </text>`)
		}
		for _, c := range rows[i].cells {
			attr := ""
			if c.role != "" {
				attr += ` role="` + c.role + `"`
			}
			if c.fill {
				attr += ` w="fill"`
			}
			b.WriteString("<text" + attr + ">" + xmlEscape(c.text) + "</text>")
		}
		b.WriteString(`</row>`)
	}
	b.WriteString(`</col></tml>`)
	doc, problems, err := tml.Check([]byte(b.String()), nil)
	if err != nil || len(problems) > 0 {
		return fallback()
	}
	s, err := loom.New(doc, &loom.Options{Palette: loomPalette()})
	if err != nil {
		return fallback()
	}
	return s.Render(width, height).Render()
}

// loomListDoc is the one static document for the Issues list (PRIV-141).
// Rows/cursor live in <state>; each="state.rows" expands them, so a state
// change is a Patch/Set, never a TML rebuild + tml.Check + loom.New.
// loom v0.2.2 has no public Surface.Rect(id), so host hit-testing stays
// loomRowAt (see loomHandleMouse).
const loomListDoc = `<tml version="1"><state>{"rows": [], "cursor": -1}</state><col gap="0"><row each="state.rows" as="r" gap="2"><text if="r.idx == state.cursor" role="{r.bar}">▌</text><text if="r.idx != state.cursor"> </text><badge if="c.badge" each="r.cells" as="c" role="{c.role}">{c.text}</badge><text if="!c.badge" each="r.cells" as="c" role="{c.role}" w="{c.w}">{c.text}</text></row></col></tml>`

// loomIssuesDoc is the redesigned Issues-list document: a loom <modal>
// frame (Unicode at every depth; mono drops colour only) with a dim
// header line, then the same state.rows/cursor patch model as loomListDoc.
// loomIssuesDoc is the unframed Issues body (PRIV-168 round 2): header line
// + rows, no <modal> — the root Surface owns the only window frame.
const loomIssuesDoc = `<tml version="1"><state>{"rows": [], "cursor": -1, "header": ""}</state><col gap="0"><text role="dim">{state.header}</text><row each="state.rows" as="r" gap="2"><text if="r.idx == state.cursor" role="{r.bar}">▌</text><text if="r.idx != state.cursor"> </text><badge if="c.badge" each="r.cells" as="c" role="{c.role}">{c.text}</badge><text if="!c.badge" each="r.cells" as="c" role="{c.role}" w="{c.w}">{c.text}</text></row></col></tml>`

// loomStateCell / loomStateRow are the JSON shape of state.rows.
// Structs (not maps) keep the sync key deterministic.
type loomStateCell struct {
	Text  string `json:"text"`
	Role  string `json:"role"`
	W     string `json:"w"`
	Badge bool   `json:"badge"` // status chips: hue fg + role tint bg + bold
}
type loomStateRow struct {
	Idx   int             `json:"idx"`
	Bar   string          `json:"bar"` // selected-row bar hue (status role)
	Cells []loomStateCell `json:"cells"`
}

// loomSurface is the one persistent *loom.Surface per list screen
// (Issues, or one workspace list per ScreenID in Model.loomWS).
// Model is copied by Bubble Tea, so the holder is a pointer shared by
// every copy; View (value receiver) patches/renders through it.
type loomSurface struct {
	surf   *loom.Surface
	key    string // JSON of the last patched visible window
	cursor int
	header string
	depth  loom.Depth
	mono   bool // NO_COLOR/TERM=dumb: Unicode frame, no colour
	gen    int64
	framed bool // modal frame (never, embedded in root modal)
	hdr    bool // header line above rows (Issues only)
}

func newLoomSurface() *loomSurface { return newLoomSurfaceDoc(loomListDoc, false, false) }

func newLoomIssuesSurface() *loomSurface { return newLoomSurfaceDoc(loomIssuesDoc, false, true) }

func newLoomSurfaceDoc(src string, framed, hdr bool) *loomSurface {
	doc, problems, err := tml.Check([]byte(src), nil)
	if err != nil || len(problems) > 0 {
		return nil
	}
	s, err := loom.New(doc, &loom.Options{Palette: loomPalette()})
	if err != nil {
		return nil
	}
	return &loomSurface{surf: s, cursor: -1, depth: depthFor(os.LookupEnv), mono: monoFor(os.LookupEnv), framed: framed, hdr: hdr}
}

// sync patches only what changed (visible window / cursor / palette
// depth), then renders. With no change, no Patch is issued and
// Surface.Render repaints nothing. ok=false on any error -> fallback.
func (ls *loomSurface) sync(rows []loomRow, cursor, offset, width, height int, header string) (string, bool) {
	if ls == nil || ls.surf == nil || len(rows) == 0 || width <= 0 || height <= 0 {
		return "", false
	}
	// The modal frame (2) + header line (1) are not rows: only the row
	// window shrinks; Render keeps the full body height so View()
	// returns exactly the terminal height (footer not 3 lines early).
	rowHeight := height
	if ls.framed {
		if height < 4 { // frame (2) + header (1) + at least one row
			return "", false
		}
		rowHeight = height - 3
	}
	if offset < 0 || offset >= len(rows) {
		offset = 0
	}
	end := min(offset+rowHeight, len(rows))
	state := make([]loomStateRow, 0, end-offset)
	innerW := width
	if ls.framed {
		innerW = width - 4 // modal border + inset
	}
	for i := offset; i < end; i++ {
		sr := loomStateRow{Idx: i, Bar: "accent", Cells: make([]loomStateCell, len(rows[i].cells))}
		// One line per row (spec): truncate the fill cell, never wrap.
		reserved := 2 * len(rows[i].cells) // gaps after cursor and between cells
		for _, c := range rows[i].cells {
			if !c.fill {
				reserved += cellWidth(c.text)
			}
		}
		for j, c := range rows[i].cells {
			if c.fill && innerW-reserved-1 > 4 {
				c.text = truncateCells(c.text, innerW-reserved-1)
			}
			sr.Cells[j] = loomStateCell{Text: c.text, Role: c.role, Badge: c.badge && depthFor(os.LookupEnv) != loom.Color16 && !monoFor(os.LookupEnv)} // badge tint needs a grounded palette
			if c.badge && sr.Bar == "accent" {
				sr.Bar = c.role
			}
			if c.fill {
				sr.Cells[j].W = "fill"
			}
		}
		state = append(state, sr)
	}
	key, _ := json.Marshal(state)
	if string(key) != ls.key || cursor != ls.cursor || header != ls.header {
		raw, _ := json.Marshal(state)
		ops := []tml.Op{
			{Op: "replace", Path: "/rows", Value: raw},
			{Op: "replace", Path: "/cursor", Value: json.RawMessage(strconv.Itoa(cursor))},
		}
		if ls.hdr {
			ops = append(ops, tml.Op{Op: "replace", Path: "/header", Value: json.RawMessage(mustJSON(header))})
		}
		if err := ls.surf.Patch(ops); err != nil {
			return "", false
		}
		ls.key, ls.cursor, ls.header = string(key), cursor, header
	}
	if depth, mono := depthFor(os.LookupEnv), monoFor(os.LookupEnv); depth != ls.depth || mono != ls.mono || currentLoomThemeGen() != ls.gen {
		ls.surf.SetPalette(loomPalette())
		ls.depth, ls.mono, ls.gen = depth, mono, currentLoomThemeGen()
	}
	return ls.surf.Render(width, height).Render(), true
}

// depthFor: first match wins. Mono hosts (NO_COLOR/TERM=dumb) are
// always Color16 (monoFor); otherwise COLORTERM truecolor/24bit ->
// TrueColor, *256color* -> Color256, else Color16. loom.ASCII is never
// returned: the host never draws ASCII frames.
func depthFor(lookup func(string) (string, bool)) loom.Depth {
	if monoFor(lookup) {
		return loom.Color16
	}
	if ct, _ := lookup("COLORTERM"); strings.EqualFold(ct, "truecolor") || strings.EqualFold(ct, "24bit") {
		return loom.TrueColor
	}
	if term, _ := lookup("TERM"); strings.Contains(term, "256color") {
		return loom.Color256
	}
	return loom.Color16
}

// monoFor reports the no-colour host: NO_COLOR set and non-empty, or
// TERM=dumb, unless a --color/--no-color override wins. Mono drops
// colour only; loom keeps unicodeGlyphs because the palette depth is
// never loom.ASCII.
func monoFor(lookup func(string) (string, bool)) bool {
	if colorOverride != nil {
		return !*colorOverride
	}
	if v, ok := lookup("NO_COLOR"); ok && v != "" {
		return true
	}
	term, _ := lookup("TERM")
	return term == "dumb"
}

var (
	loomThemeCache = map[string]swatch.Palette{}
	loomThemeMu    sync.RWMutex
	loomThemeGen   int64 // bumped by invalidateLoomTheme
)

// invalidateLoomTheme drops the cached file palette and bumps the
// generation so every loom surface re-renders with the new theme.
func invalidateLoomTheme() {
	loomThemeMu.Lock()
	loomThemeCache = map[string]swatch.Palette{}
	loomThemeGen++
	loomThemeMu.Unlock()
}

func currentLoomThemeGen() int64 {
	loomThemeMu.RLock()
	defer loomThemeMu.RUnlock()
	return loomThemeGen
}

// loomPalette feeds roles from a static swatch termconfig palette at
// $MULTICATUI_THEME when set; ErrNotFound/other errors -> DefaultPalette.
// Mono (NO_COLOR/TERM=dumb) -> loomPaletteFor's nil-role palette.
func loomPalette() *loom.Palette {
	return loomPaletteFor(depthFor(os.LookupEnv), monoFor(os.LookupEnv))
}
func loomPaletteFor(depth loom.Depth, mono bool) *loom.Palette {
	if mono {
		// All roles nil: no colour is emitted and grounded()==false,
		// while Depth != ASCII keeps loom's Unicode frame glyphs.
		return loom.NewPalette(loom.Color16, nil)
	}
	if path := os.Getenv("MULTICATUI_THEME"); path != "" {
		loomThemeMu.RLock()
		p, ok := loomThemeCache[path]
		loomThemeMu.RUnlock()
		if !ok {
			if loaded, _, err := termconfig.Load(path); err == nil {
				loomThemeMu.Lock()
				loomThemeCache[path] = loaded
				loomThemeMu.Unlock()
				p, ok = loaded, true
			}
		}
		if ok {
			roles := loomRoles(p)
			// busy/attention already set in loomRoles (spec §1).
			return loom.NewPalette(depth, roles)
		}
	}
	return defaultPalette(depth)
}

// specRole is one palette entry: TrueColor hex, 256 index, 16 basic slot.
type specRole struct {
	hex    string
	idx    uint8
	basic  int
	ground bool // tint/surface ground: nil at Color16 (reverse video)
}

// De-purple palette (PRIV-180, spec PRIV-179 §1–§2): warm-neutral
// grounds, purple only as accent. loom v0.2.2 fixes the role set, so
// status hues ride success/busy/attention/info/error/series6 and type
// hues ride series1–5 + warning; tints are the *-tint roles (badge
// only paints success/warning/error/accent tints, others surface).
var specPalette = map[string]specRole{
	// Grounds: neutral warm grey, never hue (spec §1).
	"canvas":        {"#171512", 233, 0, true},
	"panel":         {"#1E1C19", 235, 0, true},
	"surface":       {"#272420", 236, 8, true},
	"card":          {"#322F2A", 237, 8, true},
	"fg":            {"#F5F1E8", 255, 15, false},
	"dim":           {"#C9C2B4", 251, 7, false},
	"mute":          {"#8A8478", 245, 7, false},
	"edge":          {"#4A463F", 238, 8, false},
	"accent":        {"#6B50FF", 99, 5, false},
	"accent-bright": {"#B8A6FF", 147, 13, false},
	"accent-tint":   {"#1E1C19", 235, 0, true}, // killed: neutral panel
	// Status hues (spec §2): done, in_progress, in_review, todo, blocked.
	"success":      {"#00E676", 46, 10, false},
	"success-tint": {"#0E3320", 22, 10, true},
	"busy":         {"#00C8C8", 44, 6, false},
	"attention":    {"#FFC400", 220, 3, false},
	"info":         {"#2E9BFF", 33, 12, false},
	"error":        {"#FF5252", 203, 9, false},
	"error-tint":   {"#3A1414", 52, 9, true},
	// Type hues (spec §2): run (warning), agent, squad, project, runtime,
	// autopilot; series6 is the backlog slate.
	"busy-tint":      {"#0E2E30", 23, 6, true},
	"attention-tint": {"#332A0B", 94, 3, true},
	"info-tint":      {"#10293D", 17, 12, true},
	"series1-tint":   {"#351A28", 88, 13, true},
	"series2-tint":   {"#16233E", 17, 12, true},
	"series3-tint":   {"#123226", 22, 10, true},
	"series4-tint":   {"#332F12", 94, 3, true},
	"series5-tint":   {"#232A33", 235, 7, true},
	"series6-tint":   {"#1F2730", 234, 12, true},
	"mute-tint":      {"#232323", 235, 7, true},

	"warning":      {"#FF9E4F", 208, 11, false},
	"warning-tint": {"#33200F", 94, 11, true},
	"series1":      {"#FF7BAC", 211, 13, false},
	"series2":      {"#5B8DEF", 68, 12, false},
	"series3":      {"#69F0AE", 121, 10, false},
	"series4":      {"#FFE082", 228, 3, false},
	"series5":      {"#A8B2C1", 145, 7, false},
	"series6":      {"#9AA7B8", 103, 12, false},
	// loom-only roles: track/cursor grounds are neutral surface.
	"track":  {"#272420", 236, 8, true},
	"cursor": {"#272420", 236, 8, true},
	"pill":   {"#F5F1E8", 255, 15, false},
	"heat1":  {"#0A0908", 232, 0, true}, // shadow
	"heat2":  {"#2E9BFF", 33, 12, false},
	"heat3":  {"#00E676", 46, 10, false},
	"heat4":  {"#FF9E4F", 208, 11, false},
	"heat5":  {"#FF5252", 203, 9, false},
}

// defaultPalette is the PRIV-175 expanded palette: every role distinct
// per depth (busy≠info, attention≠warning). At Color16 grounds stay
// nil so loom paints them in reverse video; shadow (canvas) is off.
func defaultPalette(depth loom.Depth) *loom.Palette {
	roles := make(map[string]color.Color, len(specPalette))
	for name, sr := range specPalette {
		if depth == loom.Color16 && sr.ground {
			continue
		}
		roles[name] = depthColor(depth, sr)
	}
	return loom.NewPalette(depth, roles)
}

func depthColor(depth loom.Depth, sr specRole) color.Color {
	switch depth {
	case loom.TrueColor:
		v, _ := strconv.ParseUint(strings.TrimPrefix(sr.hex, "#"), 16, 32)
		return color.RGBA{uint8(v >> 16), uint8(v >> 8), uint8(v), 255}
	case loom.Color256:
		return ansi.IndexedColor(sr.idx)
	default:
		return ansi.BasicColor(sr.basic)
	}
}

func loomRoles(p swatch.Palette) map[string]color.Color {
	return map[string]color.Color{
		"fg": p.Foreground, "canvas": p.Background, "panel": p.Background,
		"surface": p.Surface, "card": p.Surface, "edge": p.Border, "accent": p.Accent,
		"accent-bright": p.Accent, "mute": p.Muted, "dim": p.Muted,
		"success": p.Success, "error": p.Error, "warning": p.Warning, "info": p.Info,
		// swatch has no separate busy/attention fields (spec §1).
		"busy": p.Info, "attention": p.Warning,
		"track": p.Surface, "cursor": p.Surface,
		"series1": p.Accent, "series2": p.Info, "series3": p.Success,
		"series4": p.Warning, "series5": p.Error, "series6": p.Muted,
		"accent-tint": p.Accent, "success-tint": p.Success,
		"warning-tint": p.Warning, "error-tint": p.Error,
	}
}

// convertMouse is the single mouseMsg -> loom.Mouse mapping (spec §4).
func convertMouse(msg mouseMsg) loom.Mouse {
	m := loom.Mouse{X: msg.X, Y: msg.Y}
	switch msg.Button {
	case tea.MouseLeft:
		m.Button = loom.MouseLeft
	case tea.MouseRight:
		m.Button = loom.MouseRight
	case tea.MouseMiddle:
		m.Button = loom.MouseMiddle
	case tea.MouseWheelUp:
		m.Button = loom.WheelUp
	case tea.MouseWheelDown:
		m.Button = loom.WheelDown
	}
	switch msg.Action {
	case mousePress:
		m.Action = loom.Press
	case mouseRelease:
		m.Action = loom.Release
	case mouseMotion:
		m.Action = loom.Motion
	}
	return m
}

// loomRowAt maps a body-relative Y (rows are one line each from offset)
// to a row index in the full filtered list.
func loomRowAt(offset, y, n int) (int, bool) {
	if y < 0 || offset+y < 0 || offset+y >= n {
		return 0, false
	}
	return offset + y, true
}

func statusGlyph(status string) string { return statusIcon(status) }

// reducedMotion: forced when MULTICA_TUI_ANIMATIONS=0, NO_COLOR set, or
// TERM=dumb (spec §5). animations_enabled config defaults true and is
// not yet a config field, so the env gate is the switch.
func reducedMotion(lookup func(string) (string, bool)) bool {
	if v, _ := lookup("MULTICA_TUI_ANIMATIONS"); v == "0" {
		return true
	}
	if term, _ := lookup("TERM"); term == "dumb" {
		return true
	}
	_, ok := lookup("NO_COLOR")
	return ok
}

// loadingText is the static "…" spinner under reduced motion, else the
// animated spinner (spec §5).
func (m Model) loadingText(msg string) string {
	if reducedMotion(os.LookupEnv) {
		return "… " + msg
	}
	return m.spinner.View() + " " + msg
}
