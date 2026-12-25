package tui

// ScreenID identifies a registered screen. M3 registers only the issue
// list; M4–M6 append their screens here without changing the shell.
type ScreenID string

const (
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
	ScreenMembers     ScreenID = "members"
	ScreenSkills      ScreenID = "skills"
	ScreenUsage       ScreenID = "usage"
	ScreenBilling     ScreenID = "billing"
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
	{ID: ScreenIssues, Title: "Issues", Short: "Issues"},
	{ID: ScreenIssueDetail, Title: "Issue detail", Short: "Detail"},
	{ID: ScreenMyIssues, Title: "My issues", Short: "My issues"},
	{ID: ScreenInbox, Title: "Inbox", Short: "Inbox"},
	{ID: ScreenChat, Title: "Chat", Short: "Chat"},
	{ID: ScreenAgents, Title: "Agents", Short: "Agents"},
	{ID: ScreenSquads, Title: "Squads", Short: "Squads"},
	{ID: ScreenRuns, Title: "Runs", Short: "Runs"},
	{ID: ScreenProjects, Title: "Projects", Short: "Projects"},
	{ID: ScreenRuntimes, Title: "Runtimes", Short: "Runtimes"},
	{ID: ScreenAutopilots, Title: "Autopilots", Short: "Autopilots"},
	{ID: ScreenMembers, Title: "Members", Short: "Members"},
	{ID: ScreenSkills, Title: "Skills", Short: "Skills"},
	{ID: ScreenUsage, Title: "Usage", Short: "Usage"},
	{ID: ScreenBilling, Title: "Billing", Short: "Billing"},
	{ID: ScreenPlan, Title: "New plan", Short: "New plan"},
	{ID: ScreenConfig, Title: "Config", Short: "Config"},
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
