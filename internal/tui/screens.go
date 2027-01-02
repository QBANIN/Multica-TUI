package tui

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

// AreaID identifies a rail area (PRIV-358 §2: rail → area → screen).
type AreaID string

const (
	AreaWork     AreaID = "work"
	AreaPeople   AreaID = "people"
	AreaActivity AreaID = "activity"
	AreaChat     AreaID = "chat"
	AreaPlan     AreaID = "plan"
	AreaSettings AreaID = "settings"
)

// area groups screens under one rail entry. Submenu depth is max 2:
// rail → area submenu → screen.
type area struct {
	ID      AreaID
	Title   string
	Screens []ScreenID
}

var areas = []area{
	{ID: AreaWork, Title: "Work", Screens: []ScreenID{ScreenHome, ScreenIssues, ScreenMyIssues, ScreenInbox, ScreenProjects}},
	{ID: AreaPeople, Title: "People", Screens: []ScreenID{ScreenAgents, ScreenSquads}},
	{ID: AreaActivity, Title: "Activity", Screens: []ScreenID{ScreenRuns, ScreenRuntimes, ScreenAutopilots}},
	{ID: AreaChat, Title: "Chat", Screens: []ScreenID{ScreenChat}},
	{ID: AreaPlan, Title: "Plan", Screens: []ScreenID{ScreenPlan}},
	{ID: AreaSettings, Title: "Settings", Screens: []ScreenID{ScreenConfig}},
}

func areaOf(id ScreenID) (area, bool) {
	for _, a := range areas {
		for _, s := range a.Screens {
			if s == id {
				return a, true
			}
		}
	}
	return area{}, false
}

// breadcrumbs returns "Area / Title" for the header.
func (m Model) breadcrumbs() string {
	if a, ok := areaOf(m.currentScreen); ok {
		return a.Title + " / " + screenTitle(m.currentScreen)
	}
	return screenTitle(m.currentScreen)
}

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
	case ScreenMyIssues:
		return "My"
	case ScreenIssueDetail:
		return "De"
	case ScreenRuntimes:
		return "Rt"
	case ScreenAutopilots:
		return "Au"
	case ScreenPlan:
		return "Pl"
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
