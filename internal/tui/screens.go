package tui

import "strings"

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
	{ID: ScreenMyIssues, Title: "My issues", Short: "My issues"},
	{ID: ScreenInbox, Title: "Inbox", Short: "Inbox"},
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
	case ScreenDocs:
		return "Do"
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
