package tui

import tea "charm.land/bubbletea/v2"

// Bubble Tea v2 shim: handlers keep v1-shaped keyMsg/mouseMsg; Update
// normalizes v2 messages (KeyPressMsg/PasteMsg/Mouse*Msg) at the boundary.

type keyMsg struct {
	s     string
	text  string
	paste bool
}

func (k keyMsg) Runes() []rune { return []rune(k.text) }

func (k keyMsg) String() string {
	if k.s != "" {
		return k.s
	}
	return k.text
}

type mouseAction int

const (
	mousePress mouseAction = iota
	mouseRelease
	mouseMotion
)

type mouseMsg struct {
	X      int
	Y      int
	Button tea.MouseButton
	Action mouseAction
}

// toTeaKey converts the internal keyMsg to a v2 KeyPressMsg for bubbles.
func toTeaKey(km keyMsg) tea.KeyPressMsg {
	s := km.String()
	switch {
	case s == "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case s == "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case s == "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case s == "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case s == "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case s == "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case s == "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case s == "delete":
		return tea.KeyPressMsg{Code: tea.KeyDelete}
	case s == "home":
		return tea.KeyPressMsg{Code: tea.KeyHome}
	case s == "end":
		return tea.KeyPressMsg{Code: tea.KeyEnd}
	case s == "pgup":
		return tea.KeyPressMsg{Code: tea.KeyPgUp}
	case s == "pgdown":
		return tea.KeyPressMsg{Code: tea.KeyPgDown}
	case s == "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case s == "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	case s == " ":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case len(s) == 6 && s[:5] == "ctrl+":
		return tea.KeyPressMsg{Code: rune(s[5]), Mod: tea.ModCtrl}
	case len(s) > 0:
		return tea.KeyPressMsg{Code: rune(s[0]), Text: s}
	}
	return tea.KeyPressMsg{}
}
