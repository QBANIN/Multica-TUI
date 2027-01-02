package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"tuios.dev/loom"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestStatusRolesDistinct(t *testing.T) {
	seen := map[string]string{}
	for _, st := range []string{"todo", "in_progress", "in_review", "done", "blocked", "backlog", "cancelled"} {
		if r, dup := seen[statusRole(st)]; dup {
			t.Errorf("statuses %s and %s share role %q", r, st, statusRole(st))
		}
		seen[statusRole(st)] = st
	}
	seenP := map[string]string{}
	for _, p := range []string{"urgent", "high", "medium", "low", "none"} {
		if r, dup := seenP[priorityRole(p)]; dup {
			t.Errorf("priorities %s and %s share role %q", r, p, priorityRole(p))
		}
		seenP[priorityRole(p)] = p
	}
	for _, st := range []string{"running", "failed", "completed", "online", "idle", "queued"} {
		if wsStatusRole(st) == "dim" {
			t.Errorf("wsStatusRole(%q) = dim, want a distinct role", st)
		}
	}
}

func TestDefaultPaletteBusyAttentionDistinct(t *testing.T) {
	for _, d := range []loom.Depth{loom.TrueColor, loom.Color256, loom.Color16} {
		p := loomPaletteFor(d, false)
		rgb := func(role string) [3]uint32 {
			r, g, b, _ := p.Color(role).RGBA()
			return [3]uint32{r, g, b}
		}
		if rgb("busy") == rgb("info") || rgb("busy") == rgb("attention") {
			t.Errorf("depth %v: busy %v == info/attention", d, rgb("busy"))
		}
		if rgb("attention") == rgb("warning") {
			t.Errorf("depth %v: attention == warning", d)
		}
		if rgb("busy") == rgb("attention") {
			t.Errorf("depth %v: busy == attention", d)
		}
	}
	p := loomPaletteFor(loom.Color256, true)
	for _, role := range []string{"fg", "accent", "success", "error", "info", "busy", "attention"} {
		if p.Color(role) != nil {
			t.Errorf("mono palette role %q = %v, want nil", role, p.Color(role))
		}
	}
}

func colorIssuesModel(t *testing.T, width int, term string) Model {
	t.Helper()
	t.Setenv("NO_COLOR", "")
	t.Setenv("COLORTERM", "")
	t.Setenv("TERM", term)
	issues := []api.Issue{
		{ID: "1", Identifier: "PRIV-1", Title: "Todo", Status: "todo", Priority: "high"},
		{ID: "2", Identifier: "PRIV-2", Title: "Doing", Status: "in_progress", Priority: "medium"},
		{ID: "3", Identifier: "PRIV-3", Title: "Review", Status: "in_review", Priority: "low"},
		{ID: "4", Identifier: "PRIV-4", Title: "Shipped", Status: "done", Priority: "urgent"},
		{ID: "5", Identifier: "PRIV-5", Title: "Stuck", Status: "blocked"},
		{ID: "6", Identifier: "PRIV-6", Title: "Later", Status: "backlog"},
		{ID: "7", Identifier: "PRIV-7", Title: "Dropped", Status: "cancelled"},
	}
	m := newModel(fakeFetch(issues, nil), "https://api.multica.ai", newStyles(true), false)
	m = apply(m, tea.WindowSizeMsg{Width: width, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: issues})
	m, _ = send(t, m, "2")
	return m
}

func sgrBefore(v, sub string) string {
	i := strings.Index(v, sub)
	if i < 0 {
		return ""
	}
	j := strings.LastIndex(v[:i], "\x1b[")
	if j < 0 {
		return ""
	}
	end := strings.Index(v[j:], "m")
	if end < 0 {
		return ""
	}
	return v[j : j+end+1]
}

func TestIssuesViewDistinctColors(t *testing.T) {
	t.Setenv("MULTICATUI_ICONS", "text")
	v := colorIssuesModel(t, 80, "xterm-256color").renderString()
	codes := map[string]bool{}
	for _, st := range []string{"todo", "in_progress", "in_review", "done", "blocked", "backlog", "cancelled"} {
		c := ""
		for _, ln := range strings.Split(v, "\n") {
			if idx := strings.Index(ln, statusLabel(st, 80)); idx >= 0 {
				c = ""
				for i := strings.LastIndex(ln[:idx], "\x1b["); i >= 0; i = strings.LastIndex(ln[:i], "\x1b[") {
					if end := strings.Index(ln[i:], "m"); end >= 0 {
						c = ln[i : i+end+1]
						break
					}
				}
				break
			}
		}
		if c == "" {
			t.Fatalf("no SGR before status %q", st)
		}
		if codes[c] {
			t.Errorf("status %q shares SGR %s with another status", st, c)
		}
		codes[c] = true
	}
	lines := strings.Split(strings.TrimPrefix(v, "\x1b[2J\x1b[H"), "\n")
	if len(lines) < 3 {
		t.Fatalf("view too short: %q", v)
	}
	header, footer := sgrBefore(lines[0], "multicatui"), sgrBefore(lines[len(lines)-1], "rail")
	if header == "" || footer == "" || header == footer {
		t.Errorf("header/footer SGR not distinct: header=%q footer=%q", header, footer)
	}
	rail := ""
	for _, l := range lines {
		if strings.Contains(l, "▸") {
			rail = sgrBefore(l, "▸")
			break
		}
	}
	if rail == "" || rail == header || rail == footer {
		t.Errorf("active rail SGR not distinct: rail=%q header=%q footer=%q", rail, header, footer)
	}
	if !strings.Contains(v, "╭") || !strings.Contains(v, "╮") {
		t.Errorf("colored view lost Unicode frame: %q", v)
	}
}

func TestIssuesViewColor16HasColors(t *testing.T) {
	v := colorIssuesModel(t, 80, "xterm").renderString() // no 256color: Color16, still colored
	// BasicColor SGR (3x/9x) or indexed, never the 38;2 truecolor path.
	if !strings.Contains(v, "\x1b[3") && !strings.Contains(v, "\x1b[9") && !strings.Contains(v, "\x1b[38;5;") {
		t.Errorf("Color16 view has no color SGR: %q", v)
	}
}

func TestIssuesViewMonoZeroSGR(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"NO_COLOR":  {"NO_COLOR": "1", "TERM": "xterm-256color"},
		"TERM=dumb": {"TERM": "dumb"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("NO_COLOR", "")
			t.Setenv("COLORTERM", "")
			for k, val := range env {
				t.Setenv(k, val)
			}
			m := colorIssuesModel(t, 80, "xterm-256color") // env restored below before View
			for k, val := range env {
				t.Setenv(k, val)
			}
			m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
			rest := strings.TrimPrefix(m.renderString(), "\x1b[2J\x1b[H")
			if strings.Contains(rest, "\x1b[") {
				t.Errorf("%s view leaks ESC beyond resize clear: %q", name, rest)
			}
			if !strings.Contains(rest, "╭") || !strings.Contains(rest, "╮") {
				t.Errorf("%s view lost Unicode frame: %q", name, rest)
			}
		})
	}
}

// TestDePurplePalette asserts PRIV-179 §1–§2: neutral warm grounds,
// purple only in accent roles, distinct status/type hues + tints at
// all three depths.
func TestDePurplePalette(t *testing.T) {
	for _, d := range []loom.Depth{loom.TrueColor, loom.Color256, loom.Color16} {
		p := loomPaletteFor(d, false)
		rgb := func(role string) [3]uint32 {
			c := p.Color(role)
			if c == nil {
				return [3]uint32{}
			}
			r, g, b, _ := c.RGBA()
			return [3]uint32{r >> 8, g >> 8, b >> 8}
		}
		for _, ground := range []string{"canvas", "panel", "surface", "card", "edge", "track", "cursor"} {
			v := rgb(ground)
			if v == ([3]uint32{}) {
				continue // Color16: grounds are reverse video
			}
			if v[2] > v[0]+8 { // blue/purple tint
				t.Errorf("depth %v: ground %s %v has blue/purple tint", d, ground, v)
			}
		}
		if d == loom.TrueColor {
			for _, role := range []string{"canvas", "panel", "surface", "card"} {
				v := rgb(role)
				if v[0] < v[1] || v[1] < v[2] { // warm: R>=G>=B
					t.Errorf("ground %s %v not warm-neutral", role, v)
				}
			}
			if rgb("accent") != [3]uint32{0x6B, 0x50, 0xFF} {
				t.Errorf("accent = %v, want #6B50FF", rgb("accent"))
			}
		}
		statuses := map[string]string{
			"todo": "info", "in_progress": "busy", "in_review": "attention",
			"done": "success", "blocked": "error", "backlog": "series6",
		}
		seen := map[[3]uint32]string{}
		for st, role := range statuses {
			if v := rgb(role); v == ([3]uint32{}) {
				t.Errorf("depth %v: status %s role %s nil", d, st, role)
			} else if prev, dup := seen[v]; dup && d != loom.Color16 {
				// Color16: glyph + word distinguish (spec §4).
				t.Errorf("depth %v: statuses %s and %s share hue %v", d, prev, st, v)
			} else {
				seen[v] = st
			}
		}
		types := []string{"series1", "series2", "warning", "series3", "series5", "series4"}
		seen = map[[3]uint32]string{}
		for _, role := range types {
			if v := rgb(role); v == ([3]uint32{}) {
				t.Errorf("depth %v: type role %s nil", d, role)
			} else if prev, dup := seen[v]; dup {
				t.Errorf("depth %v: type roles %s and %s share hue %v", d, prev, role, v)
			} else {
				seen[v] = role
			}
		}
		if statusRole("cancelled") != "mute" {
			t.Errorf("cancelled role = %q, want mute", statusRole("cancelled"))
		}
		// Every status/type role has a distinct tint value (spec §2).
		tintNames := []string{"success-tint", "busy-tint", "attention-tint", "info-tint", "error-tint", "series6-tint", "mute-tint", "warning-tint", "series1-tint", "series2-tint", "series3-tint", "series4-tint", "series5-tint"}
		seenT := map[string]string{}
		for _, tn := range tintNames {
			if sr, ok := specPalette[tn]; !ok {
				t.Errorf("specPalette missing tint %s", tn)
			} else if prev, dup := seenT[sr.hex]; dup {
				t.Errorf("tints %s and %s share %s", prev, tn, sr.hex)
			} else {
				seenT[sr.hex] = tn
			}
		}
		if d != loom.Color16 { // Color16 tints are reverse video
			for _, tint := range []string{"success-tint", "error-tint", "warning-tint"} {
				if rgb(tint) == ([3]uint32{}) {
					t.Errorf("depth %v: tint %s nil", d, tint)
				}
			}
		}
	}
}
