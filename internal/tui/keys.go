package tui

// KeyMap is the single source of truth for keybindings. The footer and the
// help overlay are generated from it, so they cannot drift from Update.
type KeyMap struct {
	Up         []string
	Down       []string
	Top        []string
	Bottom     []string
	PageUp     []string
	PageDown   []string
	Enter      []string
	Filter     []string
	Refresh    []string
	Help       []string
	Quit       []string
	Close      []string // overlay close (Esc); help/filter add their own keys
	Back       []string // history back (b; Esc also; detail: return to list)
	Forward    []string // history forward
	Next       []string // next registered screen
	Prev       []string // previous registered screen
	Comment    []string // detail: open composer (c)
	ToggleFeed []string // detail: comments <-> activity (a)
	Send       []string // composer: send (Ctrl+S)
	NewPlan    []string // list: open the plan (new issue) form (n)
}

var Keys = KeyMap{
	Up:         []string{"up", "k"},
	Down:       []string{"down", "j"},
	Top:        []string{"g", "home"},
	Bottom:     []string{"G", "end"},
	PageUp:     []string{"pgup", "ctrl+u"},
	PageDown:   []string{"pgdn", "pgdown", "ctrl+d"},
	Enter:      []string{"enter"},
	Filter:     []string{"f"},
	Refresh:    []string{"r"},
	Help:       []string{"?"},
	Quit:       []string{"q", "ctrl+c"},
	Close:      []string{"esc"},
	Back:       []string{"b"},
	Forward:    []string{"B"},
	Next:       []string{"tab"},
	Prev:       []string{"shift+tab"},
	Comment:    []string{"c"},
	ToggleFeed: []string{"a"},
	Send:       []string{"ctrl+s"},
	NewPlan:    []string{"n"},
}

func matches(keys []string, s string) bool {
	for _, k := range keys {
		if k == s {
			return true
		}
	}
	return false
}

// keyLabel renders a binding list as help text, e.g. "↑/↓ j/k".
func keyLabel(primary string, keys []string) string {
	rest := make([]string, 0, len(keys))
	for _, k := range keys {
		if k != primary {
			rest = append(rest, k)
		}
	}
	label := primary
	if len(rest) > 0 {
		label += " / " + joinStrings(rest, " ")
	}
	return label
}

func joinStrings(parts []string, sep string) string {
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += sep
		}
		out += p
	}
	return out
}

// footerText is the normal-mode footer. The key names mirror Keys above;
// footer and help both live in keys.go as the single keybinding source.
func footerText() string {
	return "↑/↓ j/k move · Enter open · f filter · r refresh · 1-9/Tab · b/B · ? help · q"
}

// placeholderFooterText is the footer for not-yet-available screens.
func placeholderFooterText() string {
	return "1-9/Tab switch · b/B back/fwd · ? help · q quit"
}

func detailFooterText() string {
	return "↑/↓ j/k move · c comment · a activity · r refresh · Esc/b back · ? help · q quit"
}

func composerFooterText() string {
	return "Ctrl+S send · Esc cancel · Enter newline"
}

func planFooterText(width int) string {
	if width < 40 {
		return "Ctrl+S create · Esc cancel"
	}
	return "Tab next field · Ctrl+S create · Esc cancel · ? help"
}

// helpLines returns the full help overlay body: every keybinding plus the
// status legend. Generated from Keys so it stays in sync with Update.
func (m Model) helpLines() []string {
	lines := []string{
		"Help",
		"",
		"Keys:",
		"  " + keyLabel("↑/↓", Keys.Up) + "              move one row",
		"  " + keyLabel("g", Keys.Top) + " / G / End      first / last row",
		"  " + keyLabel("PgUp", Keys.PageUp) + " / PgDn     page by viewport",
		"  Enter                          open issue detail",
		"  f                              filter by status",
		"  r                              refresh issue list",
		"  1-9 / Tab / Shift+Tab          switch screens",
		"  " + keyLabel("b", Keys.Back) + " / B                          back / forward in history",
		"  " + keyLabel("?", Keys.Help) + "                              toggle this help",
		"  " + keyLabel("q", Keys.Quit) + "                     quit",
		"  Esc                            back (or close overlay)",
		"  Mouse                          click tab / row, double-click opens, wheel scrolls",
		"",
	}
	if m.view == viewDetail {
		lines = append(lines,
			"Issue detail:",
			"  c                              write a comment",
			"  a                              toggle comments / activity",
			"  Ctrl+S                         send comment",
			"  Esc / b                        back to list",
			"",
		)
	}
	if m.view == viewPlan {
		lines = append(lines,
			"New plan:",
			"  n                              new plan (from the issue list)",
			"  Tab / Shift+Tab                next / previous field",
			"  ↑/↓ j/k                        previous / next option (choice fields)",
			"  Ctrl+S                         create plan",
			"  Esc                            cancel",
			"",
		)
	}
	lines = append(lines, "Status values (exactly as returned by the API):")
	for _, s := range Statuses {
		lines = append(lines, "  ["+s+"]")
	}
	return lines
}
