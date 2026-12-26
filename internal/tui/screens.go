package tui

import "strings"

// ScreenID identifies a registered screen. M3 registers only the issue
// list; M4–M6 append their screens here without changing the shell.
type ScreenID string

const (
	ScreenHome        ScreenID = "home"
	ScreenIssues      ScreenID = "issues"
	ScreenIssueDetail ScreenID = "issue-detail"
	ScreenMyIssues    ScreenID = "my-issues"
	ScreenInbox       ScreenID = "inbox"
	ScreenChat        ScreenID = "chat"
	ScreenAgents      ScreenID = "agents"
	ScreenSquads      ScreenID = "squads"
	ScreenRuns        ScreenID = "runs"
	ScreenProjects    ScreenID = "projects"
	ScreenRuntimes    ScreenID = "runtimes"
	ScreenAutopilots  ScreenID = "autopilots"
	ScreenPlan        ScreenID = "plan"
	ScreenConfig      ScreenID = "config"
)

// screen is one entry in the screens registry.
type screen struct {
	ID        ScreenID
	Title     string
	Short     string // tab-bar title at <120 cols
	Milestone string // where the real screen arrives; "" = implemented
}

// M7.1 registers the remaining GUI views as slots; until their milestone
// lands, a slot renders an explicit "not yet available" state.
var registry = []screen{
	{ID: ScreenHome, Title: "Home", Short: "Work"},
	{ID: ScreenIssues, Title: "Issues", Short: "Issues"},
	{ID: ScreenIssueDetail, Title: "Issue detail", Short: "Detail"},
	{ID: ScreenMyIssues, Title: "My issues", Short: "My issues", Milestone: "PRIV-113 (M6)"},
	{ID: ScreenInbox, Title: "Inbox", Short: "Inbox", Milestone: "PRIV-113 (M6)"},
	{ID: ScreenChat, Title: "Chat", Short: "Chat"},
	{ID: ScreenAgents, Title: "Agents", Short: "Agents"},
	{ID: ScreenSquads, Title: "Squads", Short: "Squads"},
	{ID: ScreenRuns, Title: "Runs", Short: "Runs"},
	{ID: ScreenProjects, Title: "Projects", Short: "Projects"},
	{ID: ScreenRuntimes, Title: "Runtimes", Short: "Runtimes"},
	{ID: ScreenAutopilots, Title: "Autopilots", Short: "Autopilots"},
	{ID: ScreenPlan, Title: "New plan", Short: "New plan"},
	{ID: ScreenConfig, Title: "Config", Short: "Config"},
}

// railScreens is the spec §2 rail order: digits 1-9 and the rail.
var railScreens = []ScreenID{
	ScreenHome, ScreenIssues, ScreenInbox, ScreenChat,
	ScreenAgents, ScreenSquads, ScreenRuns, ScreenProjects, ScreenConfig,
}

// railCode is the 2-letter rail icon at 80-119 cols (spec §3).
// gotoKey maps one key to a screen (PRIV-261): rail digits 1-9, 0 for
// Runtimes, letters for the rest. Every registered screen has a key;
// Tab/Shift+Tab cycle the whole registry (see switchRelative).
func gotoKey(key string) (ScreenID, bool) {
	switch key {
	case "1":
		return ScreenHome, true
	case "2":
		return ScreenIssues, true
	case "3":
		return ScreenInbox, true
	case "4":
		return ScreenChat, true
	case "5":
		return ScreenAgents, true
	case "6":
		return ScreenSquads, true
	case "7":
		return ScreenRuns, true
	case "8":
		return ScreenProjects, true
	case "9":
		return ScreenConfig, true
	case "0":
		return ScreenRuntimes, true
	case "m":
		return ScreenMyIssues, true
	case "i":
		return ScreenIssueDetail, true
	case "u":
		return ScreenAutopilots, true
	case "p":
		return ScreenPlan, true
	}
	return "", false
}

// formGotoKey maps Ctrl+digit/letter to a screen while a form (Plan,
// Config) owns Tab; letters in a text field must not jump screens.
func formGotoKey(key string) (ScreenID, bool) {
	if len(key) != 6 {
		return "", false
	}
	if !strings.HasPrefix(key, "ctrl+") {
		return "", false
	}
	switch key {
	case "ctrl+u", "ctrl+s", "ctrl+c": // clear / save / quit, not jumps
		return "", false
	}
	return gotoKey(key[len("ctrl+"):])
}

func railCode(id ScreenID) string {
	switch id {
	case ScreenHome:
		return "Ho"
	case ScreenIssues:
		return "Is"
	case ScreenInbox:
		return "In"
	case ScreenChat:
		return "Ch"
	case ScreenAgents:
		return "Ag"
	case ScreenSquads:
		return "Sq"
	case ScreenRuns:
		return "Ru"
	case ScreenProjects:
		return "Pr"
	case ScreenConfig:
		return "Cf"
	default:
		return "??"
	}
}

// RegisteredScreens returns the registered screens in registration order.
func RegisteredScreens() []screen {
	out := make([]screen, len(registry))
	copy(out, registry)
	return out
}

// InitialScreen is the screen the shell starts on.
func InitialScreen() ScreenID {
	if len(registry) == 0 {
		return ScreenIssues
	}
	return registry[0].ID
}

// screenByID looks up a registered screen; ok is false for unknown IDs.
func screenByID(id ScreenID) (s screen, ok bool) {
	for _, s := range registry {
		if s.ID == id {
			return s, true
		}
	}
	return screen{}, false
}

// screenTitle returns the display title, falling back to the raw ID for
// unknown screens so the header never goes blank.
func screenTitle(id ScreenID) string {
	if s, ok := screenByID(id); ok {
		return s.Title
	}
	return string(id)
}
