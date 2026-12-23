package tui

// ScreenID identifies a registered screen. M3 registers only the issue
// list; M4–M6 append their screens here without changing the shell.
type ScreenID string

const (
	ScreenIssues      ScreenID = "issues"
	ScreenIssueDetail ScreenID = "issue-detail"
)

// screen is one entry in the screens registry.
type screen struct {
	ID    ScreenID
	Title string
}

var registry = []screen{
	{ID: ScreenIssues, Title: "Issues"},
	{ID: ScreenIssueDetail, Title: "Issue detail"},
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
