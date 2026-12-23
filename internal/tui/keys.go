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
	Back       []string // detail: return to list (b; Esc also)
	Comment    []string // detail: open composer (c)
	ToggleFeed []string // detail: comments <-> activity (a)
	Send       []string // composer/form: send (Ctrl+S)
	NewIssue   []string // list: open create form (n)
	EditIssue  []string // detail: open edit bar (e)
	FormNext   []string // form/edit: next field (Tab)
	FormPrev   []string // form/edit: previous field (Shift+Tab)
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
	Comment:    []string{"c"},
	ToggleFeed: []string{"a"},
	Send:       []string{"ctrl+s"},
	NewIssue:   []string{"n"},
	EditIssue:  []string{"e"},
	FormNext:   []string{"tab"},
	FormPrev:   []string{"shift+tab"},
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
	return "↑/↓ j/k move · Enter open · n new · f filter · r refresh · ? help · q quit"
}

func detailFooterText() string {
	return "↑/↓ j/k move · c comment · e edit · a activity · r refresh · Esc/b back · ? help · q quit"
}

func composerFooterText() string {
	return "Ctrl+S send · Esc cancel · Enter newline"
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
		"  n                              create issue",
		"  f                              filter by status",
		"  r                              refresh issue list",
		"  ?                              toggle this help",
		"  q / Ctrl+C                     quit",
		"  Esc                            close overlay",
		"",
	}
	if m.view == viewDetail {
		lines = append(lines,
			"Issue detail:",
			"  c                              write a comment",
			"  a                              toggle comments / activity",
			"  Ctrl+S                         send comment",
			"  e                              edit status / priority / assignee",
			"  Esc / b                        back to list",
			"",
		)
	}
	lines = append(lines, "Status values (exactly as returned by the API):")
	for _, s := range Statuses {
		lines = append(lines, "  ["+s+"]")
	}
	return lines
}
