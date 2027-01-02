package tui

import (
	"strings"
)

// KeyMap is the single source of truth for keybindings. The footer and the
// help overlay are generated from it, so they cannot drift from Update.
type KeyMap struct {
	Up             []string
	Down           []string
	Left           []string
	Right          []string
	Top            []string
	Bottom         []string
	PageUp         []string
	PageDown       []string
	Enter          []string
	Filter         []string
	Search         []string
	Refresh        []string
	Help           []string
	Quit           []string
	Close          []string // overlay close (Esc); help/filter add their own keys
	Back           []string // history back (b; Esc also; detail: return to list)
	Forward        []string // history forward
	Next           []string // next registered screen
	Prev           []string // previous registered screen
	Comment        []string // detail: open composer (c)
	ResolveComment []string // detail: resolve/unresolve selected comment (R)
	PinComment     []string // detail: pin/unpin selected comment (P)
	RestoreComment []string // detail: unresolve+unpin selected comment (U)
	ToggleFeed     []string // detail: comments <-> activity (a)
	Send           []string // composer/form: send (Ctrl+S)
	EditIssue      []string // detail: open edit bar (e)
	FormNext       []string // form/edit: next field (Tab)
	FormPrev       []string // form/edit: previous field (Shift+Tab)
	NewPlan        []string // list: open plan-setup screen (n)
	PlanSubmit     []string // plan: submit (reuse Send)
	PlanCancel     []string // plan: cancel (reuse Close)
	Preview        []string // detail: preview selected attachment (v; Enter too)
	Open           []string // detail/preview: open attachment externally (o)
	Download       []string // detail/preview: download attachment (d)
	OpenConfig     []string // any screen: open config editor (,)
	GlobalSearch   []string // any screen: global search (Ctrl+K)
	GlobalActions  []string // any screen: global actions menu (Ctrl+N)
}

var Keys = KeyMap{
	Up:             []string{"up", "k"},
	Down:           []string{"down", "j"},
	Left:           []string{"left", "h"},
	Right:          []string{"right", "l"},
	Top:            []string{"g", "home"},
	Bottom:         []string{"G", "end"},
	PageUp:         []string{"pgup", "ctrl+u"},
	PageDown:       []string{"pgdn", "pgdown", "ctrl+d"},
	Enter:          []string{"enter"},
	Filter:         []string{"f"},
	Search:         []string{"/"},
	Refresh:        []string{"r"},
	Help:           []string{"?"},
	Quit:           []string{"q", "ctrl+c"},
	Close:          []string{"esc"},
	Back:           []string{"b"},
	Forward:        []string{"B"},
	Next:           []string{"tab"},
	Prev:           []string{"shift+tab"},
	Comment:        []string{"c"},
	ResolveComment: []string{"R"},
	PinComment:     []string{"P"},
	RestoreComment: []string{"U"},
	ToggleFeed:     []string{"a"},
	Send:           []string{"ctrl+s", "ctrl+enter", "ctrl+j"}, // ctrl+j = LF, what real terminals send for Ctrl+Enter
	EditIssue:      []string{"e"},
	FormNext:       []string{"tab"},
	FormPrev:       []string{"shift+tab"},
	NewPlan:        []string{"n"},
	PlanSubmit:     []string{"ctrl+s", "ctrl+enter", "ctrl+j"},
	PlanCancel:     []string{"esc"},
	Preview:        []string{"v"},
	Open:           []string{"o"},
	Download:       []string{"d"},
	OpenConfig:     []string{","},
	GlobalSearch:   []string{"ctrl+k"},
	GlobalActions:  []string{"ctrl+n"},
}

// keyFor returns the effective key for an action: the user's
// override (Settings → Preferences, persisted via the API) or the
// first default binding. Single-rune overrides for up/down are
// ignored: in the search overlay and Settings they would eat typed
// characters (query letters, `e`) instead of moving the cursor, so
// up/down only take multi-rune bindings (arrows, ctrl+…).
func (m Model) keyFor(action string) string {
	if m.keyOverrides != nil {
		if k, ok := m.keyOverrides[action]; ok && k != "" {
			if action == "up" || action == "down" {
				if len([]rune(k)) <= 1 {
					return ""
				}
			}
			return k
		}
	}
	switch action {
	case "up":
		return "up"
	case "down":
		return "down"
	case "refresh":
		return "r"
	case "help":
		return "?"
	case "quit":
		return "q"
	case "filter":
		return "f"
	case "search":
		return "/"
	case "global_search":
		return "ctrl+k"
	case "global_actions":
		return "ctrl+n"
	}
	return ""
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

// sendLabel renders Keys.Send for footers/help, e.g. "Ctrl+S / Ctrl+Enter / Ctrl+J".
func sendLabel() string {
	names := make([]string, 0, len(Keys.Send))
	for _, k := range Keys.Send {
		k2 := k[len("ctrl+"):]
		if k2 != "" {
			k2 = strings.ToUpper(k2[:1]) + k2[1:]
		}
		names = append(names, "Ctrl+"+k2)
	}
	return joinStrings(names, "/")
}

// footerText is the normal-mode footer. The key names mirror Keys above;
// footer and help both live in keys.go as the single keybinding source.
func footerText(width int) string {
	if railWidth(width) > 0 {
		return "↑/↓ rail · f filter · s sort · ]/[ page · Space sel · D batch · ? help · q"
	}
	return "↑/↓ move · f filter · s sort · ]/[ page · Space sel · D batch · ? help · q"
}

// placeholderFooterText is the footer for not-yet-available screens.
func placeholderFooterText() string {
	return "1-9/Tab switch · b/B back/fwd · ? help · q quit"
}

func detailFooterText() string {
	return "↑/↓ j/k move · c comment · R resolve · P pin · U restore · u edit · x del · e edit · a tabs · r refresh · Esc/b back · ? help · q quit"
}

func configFooterText(width int, m Model) string {
	if m.overlay == overlayHelp {
		return "Esc / ? / q close"
	}
	if m.config.loginPhase != loginIdle {
		if m.config.loginPhase == loginCode {
			return "Ctrl+S verify code · Esc back to email · ? help"
		}
		return "Ctrl+S send code · Esc back · ? help"
	}
	switch m.config.mode {
	case configDiscard:
		return "Discard changes? y/n"
	case configSaved:
		return "Enter open main screen · Esc edit · q quit"
	}
	if m.config.focus >= configNotifMaster && m.config.focus <= configNotifTest {
		if width < 40 {
			return "Space toggle · Tab next · Ctrl+S save · Esc · ? help · q quit"
		}
		return "Space / Enter toggle · ←/→ priority · Tab next · Ctrl+S save · Esc back · ? help · q quit"
	}
	if width < 40 {
		return "Tab next · Ctrl+S save · Esc back · ? help · q quit"
	}
	return "Tab / Shift+Tab field · Enter next · Ctrl+S save · Esc back · ? help · q quit"
}

func composerFooterText() string {
	return "Ctrl+S/Ctrl+Enter send · Esc cancel · Enter newline · Ctrl+A attach · Ctrl+I/V clipboard img · Up to chips, then x/Del"
}

// helpLines returns the full help overlay body: every keybinding plus the
// status legend. Generated from Keys so it stays in sync with Update.
func (m Model) helpLines() []string {
	// Compact on purpose (PRIV-261): the whole help must fit the
	// 80x24 viewport (and 120x35) with header/footer, no scrolling.
	// One binding group per line, separated by " · ".
	return []string{
		"Help",
		"Keys: ↑/↓ j/k move (row <80 / rail screens ≥80) · g/G first/last · PgUp/PgDn page · Enter open",
		"  f filter · / search · n new plan · r refresh · c clear filters (Issues)",
		"  1-9/0 screens · m My issues · i Detail · u Autopilots · p Plan",
		"  Tab / Shift+Tab cycle all 25 screens (<80 cols: ←/→ h/l too) · b/B back/forward · ? help · q quit",
		"  Esc back · , config · Ctrl+S save in forms · Ctrl+digit jump in forms",
		"  Tab on a form's last field leaves the form to the next screen",
		"",
		"Screens (↑/↓ cycle rail ≥80 cols): 1 Home · 2 Issues · 3 Inbox · 4 Chat · 5 Agents · 6 Squads",
		"  7 Runs · 8 Projects · 9 Config · 0 Runtimes · m My issues",
		"  i Issue detail · u Autopilots · p New plan (every screen has a key)",
		"",
		"Workspace: Enter open · / search · f filter · r refresh · a switch view",
		"  Squads detail: n new · e edit · d delete · + add member · r role · x remove",
		"Issue detail: c comment · e edit · a feed · v preview · o open · d download",
		"  Esc / b back to list · Ctrl+S send comment",
		"CLI: multicatui version · multicatui help [command] · multicatui completion <shell>",
		"",
		"Statuses: [todo] [in_progress] [in_review] [done]",
		"  [blocked] [backlog] [cancelled]",
	}
}
