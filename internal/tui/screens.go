package tui

// ScreenID identifies a registered screen. M3 registers only the issue
// list; M4–M6 append their screens here without changing the shell.
type ScreenID string

const (
	ScreenHome           ScreenID = "home"
	ScreenIssues         ScreenID = "issues"
	ScreenIssueDetail    ScreenID = "issue-detail"
	ScreenMyIssues       ScreenID = "my-issues"
	ScreenInbox          ScreenID = "inbox"
	ScreenChat           ScreenID = "chat"
	ScreenAgents         ScreenID = "agents"
	ScreenSquads         ScreenID = "squads"
	ScreenRuns           ScreenID = "runs"
	ScreenProjects       ScreenID = "projects"
	ScreenDocs           ScreenID = "docs"
	ScreenSkills         ScreenID = "skills"
	ScreenCode           ScreenID = "code"
	ScreenRuntimes       ScreenID = "runtimes"
	ScreenAutopilots     ScreenID = "autopilots"
	ScreenUsage          ScreenID = "usage"
	ScreenMembers        ScreenID = "members"
	ScreenApps           ScreenID = "apps"
	ScreenWorkspaces     ScreenID = "workspaces"
	ScreenPlan           ScreenID = "plan"
	ScreenConfig         ScreenID = "config"
	ScreenPins           ScreenID = "pins"
	ScreenSettings       ScreenID = "settings"
	ScreenSettingsExtras ScreenID = "settings-extras"
	ScreenAuth           ScreenID = "auth"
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
	{ID: ScreenMyIssues, Title: "My issues", Short: "My issues"},
	{ID: ScreenInbox, Title: "Inbox", Short: "Inbox", Milestone: "PRIV-113 (M6)"},
	{ID: ScreenChat, Title: "Chat", Short: "Chat"},
	{ID: ScreenAgents, Title: "Agents", Short: "Agents"},
	{ID: ScreenSquads, Title: "Squads", Short: "Squads"},
	{ID: ScreenRuns, Title: "Runs", Short: "Runs"},
	{ID: ScreenProjects, Title: "Projects", Short: "Projects"},
	{ID: ScreenDocs, Title: "Docs", Short: "Docs"},
	{ID: ScreenSkills, Title: "Skills", Short: "Skills"},
	{ID: ScreenRuntimes, Title: "Runtimes", Short: "Runtimes"},
	{ID: ScreenAutopilots, Title: "Autopilots", Short: "Autopilots"},
	{ID: ScreenUsage, Title: "Usage", Short: "Usage"},

	{ID: ScreenCode, Title: "Code", Short: "Code"},

	{ID: ScreenMembers, Title: "Members", Short: "Members"},
	{ID: ScreenApps, Title: "Apps", Short: "Apps"},
	{ID: ScreenWorkspaces, Title: "Workspaces", Short: "Workspaces"},

	{ID: ScreenPlan, Title: "New plan", Short: "New plan"},
	{ID: ScreenSettingsExtras, Title: "Settings extras", Short: "Extras"},
	{ID: ScreenSettings, Title: "Settings", Short: "Settings"},
	{ID: ScreenPins, Title: "Pins", Short: "Pins"},
	{ID: ScreenAuth, Title: "Auth", Short: "Auth"},
	{ID: ScreenConfig, Title: "Config", Short: "Config"},
}

// railScreens is the spec §2 rail order: digits 1-9 and the rail.
var railScreens = []ScreenID{
	ScreenHome, ScreenIssues, ScreenInbox, ScreenChat,
	ScreenAgents, ScreenSquads, ScreenRuns, ScreenProjects, ScreenConfig,
}

// railEntry is one rail item: full description (>=120 cols) and a
// short one (80-119 cols), per the PRIV-249 stage 1 spec.
type railEntry struct {
	id    ScreenID
	desc  string
	short string
}

type railGroup struct {
	title   string
	entries []railEntry
}

// railGroups groups railScreens (same order, same digits) with
// one-sentence descriptions. Presentation only: no API or key changes.
var railGroups = []railGroup{
	{title: "PRACA", entries: []railEntry{
		{ScreenHome, "Start: statystyki, najnowsze issue i agenci w jednym miejscu.", "Start i statystyki"},
		{ScreenIssues, "Wszystkie issue workspace'u: lista, filtrowanie i szczegóły.", "Lista i szczegóły"},
	}},
	{title: "WSPÓŁPRACA", entries: []railEntry{
		{ScreenInbox, "Wiadomości i powiadomienia skierowane do Ciebie.", "Twoje powiadomienia"},
		{ScreenChat, "Rozmowy z agentami i zespołem w czasie rzeczywistym.", "Czat z agentami"},
	}},
	{title: "EKIPA I PRACE", entries: []railEntry{
		{ScreenAgents, "Agenci: kto jest online, status i aktywne przebiegi.", "Status agentów"},
		{ScreenSquads, "Zespoły agentów: skład i przydzielone zadania.", "Zespoły agentów"},
		{ScreenRuns, "Przebiegi agentów: trwające, w kolejce i historia.", "Przebiegi agentów"},
	}},
	{title: "ORGANIZACJA", entries: []railEntry{
		{ScreenProjects, "Projekty workspace'u i ich powiązane issue.", "Projekty"},
	}},
	{title: "USTAWIENIA", entries: []railEntry{
		{ScreenConfig, "Ustawienia klienta: token, workspace, powiadomienia.", "Token i ustawienia"},
	}},
}

func railIndex(list []ScreenID, id ScreenID) int {
	for i, s := range list {
		if s == id {
			return i
		}
	}
	return -1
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
	case ScreenDocs:
		return "Do"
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
