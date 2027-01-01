package api

import "context"

// UserPreferences is GET/PATCH /api/me/preferences (PRIV-286).
// Upstream appearance (font/size/density) lives in a device-local
// store; the TUI mirrors it server-side so it survives across
// terminals. Empty values mean "server default".
type UserPreferences struct {
	Font       string            `json:"font,omitempty"`        // inter|system|serif|mono
	FontSize   string            `json:"font_size,omitempty"`   // small|default|large
	Density    string            `json:"density,omitempty"`     // compact|default|comfortable
	Region     string            `json:"region,omitempty"`      // ""|eu|us|ap
	Layout     string            `json:"layout,omitempty"`      // list|board|rail
	ChatAgents []string          `json:"chat_agents,omitempty"` // pinned chat agent IDs
	Shortcuts  map[string]string `json:"shortcuts,omitempty"`   // action -> key, e.g. "up":"w"
}

// Preference option lists, in UI order (first = default).
var (
	PreferenceFonts     = []string{"inter", "system", "serif", "mono"}
	PreferenceFontSizes = []string{"small", "default", "large"}
	PreferenceDensities = []string{"compact", "default", "comfortable"}
	PreferenceRegions   = []string{"", "eu", "us", "ap"}
	PreferenceLayouts   = []string{"list", "board", "rail"}
)

// GetUserPreferences fetches the current user's preferences.
func (c *Client) GetUserPreferences(ctx context.Context) (UserPreferences, error) {
	var p UserPreferences
	err := c.GetJSON(ctx, "/api/me/preferences", &p)
	return p, err
}

// UpdateUserPreferences patches the current user's preferences.
func (c *Client) UpdateUserPreferences(ctx context.Context, p UserPreferences) (UserPreferences, error) {
	var out UserPreferences
	err := c.PatchJSON(ctx, "/api/me/preferences", p, &out)
	return out, err
}
