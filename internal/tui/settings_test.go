package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

func settingsModel(t *testing.T) Model {
	t.Helper()
	m := wsModel(t, 120)
	gh := "qba"
	m.stGetMe = func(context.Context) (api.User, error) {
		return api.User{ID: "u1", Name: "Qba", Email: "q@e", GitHubLogin: &gh}, nil
	}
	m.stUpdateMe = func(_ context.Context, req api.UpdateMeRequest) (api.User, error) {
		return api.User{ID: "u1", Name: req.Name, Email: "q@e"}, nil
	}
	m.stGHConnect = func(context.Context) (api.MeGitHubConnectResponse, error) {
		return api.MeGitHubConnectResponse{URL: "https://gh/cb", Configured: true}, nil
	}
	m.stGHDisc = func(context.Context) (api.User, error) { return api.User{ID: "u1", Name: "Qba"}, nil }
	m.stTFStatus = func(context.Context) (api.TwoFactorStatus, error) {
		return api.TwoFactorStatus{Available: true}, nil
	}
	m.stTFSetup = func(context.Context, string) (api.TotpSetup, error) {
		return api.TotpSetup{Secret: "SECRET", OtpAuthURL: "otpauth://x"}, nil
	}
	m.stTFConfirm = func(context.Context, string) ([]string, error) { return []string{"rc1"}, nil }
	m.stTFDisable = func(context.Context, string) (api.TwoFactorStatus, error) {
		return api.TwoFactorStatus{Available: true}, nil
	}
	m.stNotifGet = func(context.Context) (api.NotificationPreferences, error) {
		return api.NotificationPreferences{Preferences: map[string]string{"comments": "muted"}}, nil
	}
	m.stNotifSet = func(_ context.Context, prefs map[string]string) (api.NotificationPreferences, error) {
		return api.NotificationPreferences{Preferences: prefs}, nil
	}
	m.stPrefsGet = func(context.Context) (api.UserPreferences, error) {
		return api.UserPreferences{Font: "inter", FontSize: "default", Density: "default", Layout: "list"}, nil
	}
	m.stPrefsSet = func(_ context.Context, p api.UserPreferences) (api.UserPreferences, error) { return p, nil }
	m.stLabels = func(context.Context) ([]api.Label, error) {
		return []api.Label{{ID: "l1", Name: "Bug", Color: "#f00", UsageCount: 2}}, nil
	}
	m.stLabelCreate = func(_ context.Context, req api.CreateLabelRequest) (api.Label, error) {
		return api.Label{ID: "l2", Name: req.Name, Color: req.Color}, nil
	}
	m.stLabelUpdate = func(context.Context, string, api.UpdateLabelRequest) (api.Label, error) {
		return api.Label{ID: "l1"}, nil
	}
	m.stLabelDel = func(context.Context, string) error { return nil }
	m.stStatuses = func(context.Context) ([]api.IssueStatusEntry, error) {
		return []api.IssueStatusEntry{{ID: "s1", Name: "To do", Category: "unstarted", IsSystem: true}}, nil
	}
	m.stStatusCreate = func(context.Context, api.CreateIssueStatusRequest) (api.IssueStatusEntry, error) {
		return api.IssueStatusEntry{ID: "s2"}, nil
	}
	m.stStatusUpdate = func(context.Context, string, api.UpdateIssueStatusRequest) (api.IssueStatusEntry, error) {
		return api.IssueStatusEntry{ID: "s1"}, nil
	}
	m.stStatusArch = func(context.Context, string) (api.IssueStatusEntry, error) {
		return api.IssueStatusEntry{ID: "s1"}, nil
	}
	m.stProps = func(context.Context) ([]api.IssueProperty, error) {
		return []api.IssueProperty{{ID: "p1", Name: "Estimate", Type: "number"}}, nil
	}
	m.stPropCreate = func(context.Context, api.CreatePropertyRequest) (api.IssueProperty, error) {
		return api.IssueProperty{ID: "p2"}, nil
	}
	m.stPropUpdate = func(context.Context, string, api.UpdatePropertyRequest) (api.IssueProperty, error) {
		return api.IssueProperty{ID: "p1"}, nil
	}
	var m2 Model
	var cmd tea.Cmd
	m2, cmd = m.enterScreen(ScreenSettings)
	return drain(t, m2, cmd)
}

func TestSettingsAccountAndTabs(t *testing.T) {
	m := settingsModel(t)
	if !m.settingsFetched || m.settingsMe.Name != "Qba" {
		t.Fatalf("loaded %+v err=%v", m.settingsMe, m.settingsErr)
	}
	if v := m.renderString(); !strings.Contains(v, "Qba") || !strings.Contains(v, "GitHub: qba") {
		t.Errorf("account view:\n%s", v)
	}
	m = wsGo(t, m, "3")
	if m.settingsTab != settingsTabNotifications || !strings.Contains(m.renderString(), "comments: muted") {
		t.Errorf("notifications tab %d:\n%s", m.settingsTab, m.renderString())
	}
	m = wsGo(t, m, "down")
	m = wsGo(t, m, "down") // cursor on comments (index 2)
	m = wsGo(t, m, " ")
	if m.settingsNotifDraft["comments"] != "all" {
		t.Errorf("draft toggle = %v", m.settingsNotifDraft)
	}
	m = wsGo(t, m, "ctrl+s")
	if m.settingsNotif["comments"] != "all" {
		t.Errorf("saved notif = %v", m.settingsNotif)
	}
	m = wsGo(t, m, "4")
	if !strings.Contains(m.renderString(), "Bug") {
		t.Errorf("taxonomy view:\n%s", m.renderString())
	}
	m = wsGo(t, m, "s")
	if !strings.Contains(m.renderString(), "To do") {
		t.Errorf("statuses view:\n%s", m.renderString())
	}
	m = wsGo(t, m, "p")
	if !strings.Contains(m.renderString(), "Estimate") {
		t.Errorf("properties view:\n%s", m.renderString())
	}
}

func TestSettingsAccountEditAndTotp(t *testing.T) {
	m := settingsModel(t)
	m = wsGo(t, m, "e")
	if m.settingsMode != stAccountForm {
		t.Fatalf("mode=%v", m.settingsMode)
	}
	m = wsGo(t, m, "ctrl+s")
	if m.settingsNotice != "Profile saved" || m.settingsMe.Name != "Qba" {
		t.Errorf("notice=%q me=%+v err=%v", m.settingsNotice, m.settingsMe, m.settingsErr)
	}
	m = wsGo(t, m, "f")
	if m.settingsMode != stTotpSetup {
		t.Fatalf("mode=%v", m.settingsMode)
	}
	m = wsGo(t, m, "enter") // setup
	if m.settingsMode != stTotpSetup || m.settingsTotp.Secret != "SECRET" || !strings.Contains(m.renderString(), "Secret: SECRET") {
		t.Fatalf("after setup mode=%v setup=%+v view missing secret", m.settingsMode, m.settingsTotp)
	}
	m = wsGo(t, m, "enter") // -> confirm, code cleared
	if m.settingsMode != stTotpConfirm || m.settingsCode.Value() != "" {
		t.Fatalf("mode=%v code=%q", m.settingsMode, m.settingsCode.Value())
	}
	m = wsGo(t, m, "enter")
	if len(m.settingsRecovery) != 1 || m.settingsRecovery[0] != "rc1" {
		t.Errorf("recovery=%v", m.settingsRecovery)
	}
}

func TestSettingsTaxonomyCreate(t *testing.T) {
	m := settingsModel(t)
	m = wsGo(t, m, "4")
	m = wsGo(t, m, "n")
	if m.settingsMode != stTaxForm {
		t.Fatalf("mode=%v", m.settingsMode)
	}
	// type the name via textarea
	m.settingsTaxName.SetValue("Security") // c/y must type
	m = wsGo(t, m, "ctrl+s")
	if m.settingsNotice != "Label created" || !m.settingsFetched {
		t.Errorf("notice=%q fetched=%v err=%v", m.settingsNotice, m.settingsFetched, m.settingsErr)
	}
}

func TestSettingsPrefsEditableAndPersist(t *testing.T) {
	m := settingsModel(t)
	if m.settingsPrefs.Font != "inter" || m.settingsPrefsDraft.Layout != "list" {
		t.Fatalf("loaded prefs = %+v", m.settingsPrefs)
	}
	m = wsGo(t, m, "2") // Preferences tab
	if !strings.Contains(m.renderString(), "Font: inter") || !strings.Contains(m.renderString(), "up: (default)") {
		t.Fatalf("prefs view:\n%s", m.renderString())
	}
	m = wsGo(t, m, "right") // Font -> system
	if m.settingsPrefsDraft.Font != "system" {
		t.Fatalf("font after right = %q", m.settingsPrefsDraft.Font)
	}
	m = wsGo(t, m, "ctrl+s")
	if m.settingsPrefs.Font != "system" || m.settingsNotice != "Preferences saved" {
		t.Fatalf("saved prefs = %+v notice=%q", m.settingsPrefs, m.settingsNotice)
	}
	// Chat agents: e opens editor, type, Ctrl+S persists parsed list.
	m = wsGo(t, m, "2")
	for range 5 {
		m = wsGo(t, m, "down")
	}
	if m.settingsCursor != 5 {
		t.Fatalf("cursor = %d", m.settingsCursor)
	}
	m = wsGo(t, m, "e")
	if m.settingsMode != stPrefChat {
		t.Fatalf("mode = %v", m.settingsMode)
	}
	m.settingsPrefChat.SetValue("a1, a2")
	m = wsGo(t, m, "ctrl+s")
	if len(m.settingsPrefs.ChatAgents) != 2 || m.settingsPrefs.ChatAgents[1] != "a2" {
		t.Fatalf("chat agents = %v", m.settingsPrefs.ChatAgents)
	}
	// Shortcut: first shortcut row, e captures next key, Ctrl+S saves and applies.
	m = wsGo(t, m, "2")
	for range 6 {
		m = wsGo(t, m, "down")
	}
	if m.settingsCursor != 6 {
		t.Fatalf("cursor = %d", m.settingsCursor)
	}
	m = wsGo(t, m, "e")
	if m.settingsMode != stShortcutCapture || m.settingsPrefCapture != "up" {
		t.Fatalf("capture mode=%v action=%q", m.settingsMode, m.settingsPrefCapture)
	}
	m = wsGo(t, m, "ctrl+u")
	if m.settingsPrefsDraft.Shortcuts["up"] != "ctrl+u" || m.keyFor("up") != "ctrl+u" {
		t.Fatalf("shortcut = %v keyFor=%q", m.settingsPrefsDraft.Shortcuts, m.keyFor("up"))
	}
	m = wsGo(t, m, "ctrl+s")
	if m.settingsPrefs.Shortcuts["up"] != "ctrl+u" {
		t.Fatalf("saved shortcuts = %v", m.settingsPrefs.Shortcuts)
	}
}

func TestShortcutOverridesApplied(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m.keyOverrides = map[string]string{"help": "ctrl+h", "global_search": "ctrl+g", "refresh": "ctrl+r"}
	m, _ = send(t, m, "ctrl+h")
	if m.overlay != overlayHelp {
		t.Fatalf("rebound help: overlay=%v", m.overlay)
	}
	m, _ = send(t, m, "esc")
	m, _ = send(t, m, "ctrl+g")
	if m.overlay != overlayGlobalSearch {
		t.Fatalf("rebound global_search: overlay=%v", m.overlay)
	}
	m, _ = send(t, m, "esc")
	m, _ = send(t, m, "ctrl+r")
	if !m.refreshing {
		t.Fatalf("rebound refresh: refreshing=%v", m.refreshing)
	}
}

func TestSingleLetterUpDownOverrideDoesNotEatQuery(t *testing.T) {
	m := globalModel(t)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m.keyOverrides = map[string]string{"up": "w", "down": "h"}
	m, _ = send(t, m, "ctrl+k")
	m, _ = send(t, m, "w")
	if m.gsQuery != "w" || m.gsCursor != 0 {
		t.Fatalf("w should type into query: query=%q cursor=%d", m.gsQuery, m.gsCursor)
	}
	// Settings: up=e must not swallow the edit key on the chat-agents row.
	sm := settingsModel(t)
	sm.keyOverrides = map[string]string{"up": "e"}
	sm = wsGo(t, sm, "2")
	for range 5 {
		sm = wsGo(t, sm, "down")
	}
	sm = wsGo(t, sm, "e")
	if sm.settingsMode != stPrefChat {
		t.Fatalf("e should edit chat agents: mode=%v cursor=%d", sm.settingsMode, sm.settingsCursor)
	}
}

func TestSettingsBrowseUnhandledKeysAndDeleteConfirm(t *testing.T) {
	deleted := false
	m := settingsModel(t)
	m.stDeleteAcct = func(context.Context, string, string, []string) error { deleted = true; return nil }
	// q/?/, must fall through (ok=false) so global quit/help/config work.
	if _, _, ok := m.handleSettingsKey(keyMsg{s: "q"}); ok {
		t.Error("q handled locally")
	}
	if _, _, ok := m.handleSettingsKey(keyMsg{s: "?"}); ok {
		t.Error("? handled locally")
	}
	if _, _, ok := m.handleSettingsKey(keyMsg{s: ","}); ok {
		t.Error(", handled locally")
	}
	m.settingsMe.GitHubLogin = nil
	m = wsGo(t, m, "g")
	if m.settingsGHURL != "https://gh/cb" {
		t.Errorf("ghURL=%q", m.settingsGHURL)
	}
	m = wsGo(t, m, "d")
	m = wsGo(t, m, "enter")
	if deleted || m.settingsMode != stDeleteConfirm {
		t.Fatalf("deleted=%v mode=%v", deleted, m.settingsMode)
	}
	m = wsGo(t, m, "y")
	if !deleted {
		t.Error("delete not sent after y")
	}
}
