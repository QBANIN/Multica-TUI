package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestSettingsHubAndSections(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = send(t, m, ",")
	if m.view != viewConfig || m.config.section != sectionHub {
		t.Fatalf("comma: view=%v section=%v", m.view, m.config.section)
	}
	if !strings.Contains(m.renderString(), "Server & access") || !strings.Contains(m.renderString(), "Connection wizard") {
		t.Fatalf("hub view missing sections:\n%s", m.renderString())
	}
	// g n jumps straight to Notifications.
	m, _ = send(t, m, "g")
	m, _ = send(t, m, "n")
	if m.config.section != sectionNotifications || m.config.focus != configNotifMaster {
		t.Fatalf("g n: section=%v focus=%v", m.config.section, m.config.focus)
	}
	// Tab cycles only within the section (3 -> ... -> 8 -> 3).
	for i := 0; i < 5; i++ {
		m, _ = send(t, m, "tab")
	}
	if m.config.focus != configNotifTest {
		t.Fatalf("notif tab cycle focus=%v", m.config.focus)
	}
	m, _ = send(t, m, "tab")
	if m.config.focus != configNotifMaster {
		t.Fatalf("notif tab wrap focus=%v", m.config.focus)
	}
	// Esc back to hub, Esc back to Issues.
	m, _ = send(t, m, "esc")
	if m.config.section != sectionHub {
		t.Fatalf("esc section=%v", m.config.section)
	}
	m, _ = send(t, m, "esc")
	if m.view != viewList || m.currentScreen != ScreenIssues {
		t.Fatalf("esc hub: view=%v screen=%q", m.view, m.currentScreen)
	}
}

func TestSettingsDirtyEscAsksAndServerSave(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: "https://x.example", Token: "tok"}, nil, 80, 24, false)
	m, _ = send(t, m, "X") // dirty
	m, _ = send(t, m, "esc")
	if m.config.mode != configDiscard {
		t.Fatalf("dirty esc mode=%v", m.config.mode)
	}
	m, _ = send(t, m, "n")
	if m.config.mode != configEditing {
		t.Fatalf("n mode=%v", m.config.mode)
	}
	m, _ = send(t, m, "ctrl+u")
	for _, r := range "https://x.example" {
		m, _ = send(t, m, string(r))
	}
	m, cmd := send(t, m, "ctrl+s")
	m = apply(m, cmd())
	if m.config.mode != configSaved {
		t.Fatalf("save mode=%v err=%q", m.config.mode, m.config.errMsg)
	}
}

func TestWizardStepsAndDiagnostics(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: "https://x.example", Token: "tok"}, nil, 80, 24, false)
	m.config.connTest = func(context.Context, string, string) error {
		return errors.New("dial tcp 10.0.0.1:443: connect: connection refused")
	}
	m = m.openSection(sectionWizard)
	m, _ = send(t, m, "enter") // valid address -> token
	if m.config.wizardStep != 1 {
		t.Fatalf("step=%d", m.config.wizardStep)
	}
	m, cmd := send(t, m, "enter") // token valid -> test
	if cmd == nil {
		t.Fatal("test cmd nil")
	}
	m = apply(m, cmd())
	if m.config.connStatus != "failed" || !strings.Contains(m.config.connErr, "connection refused") {
		t.Fatalf("diagnostic: status=%q err=%q", m.config.connStatus, m.config.connErr)
	}
	if !strings.Contains(m.renderString(), "Not connected") {
		t.Fatalf("wizard result view missing cause:\n%s", m.renderString())
	}
	// Success path.
	m.config.connTest = func(context.Context, string, string) error { return nil }
	m, cmd = send(t, m, "r")
	m = apply(m, cmd())
	if m.config.connStatus != "connected" || !strings.Contains(m.renderString(), "Connected") {
		t.Fatalf("connected: %q\n%s", m.config.connStatus, m.renderString())
	}
}

func TestDiagnoseConn(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{nil, "connected"},
		{errors.New("invalid address"), "invalid address"},
		{errors.New("dial tcp: i/o timeout"), "timeout"},
		{errors.New("token expired or invalid (HTTP 401/403)"), "token expired or invalid"},
	}
	for _, tc := range cases {
		if got := diagnoseConn(tc.err); !strings.Contains(got, tc.want) {
			t.Errorf("diagnose(%v)=%q want %q", tc.err, got, tc.want)
		}
	}
}

func TestSubmenuEscOneLevel(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m, _ = send(t, m, "right")
	if !m.submenuOpen {
		t.Fatal("submenu not open")
	}
	m, _ = send(t, m, "esc")
	if m.submenuOpen || m.currentScreen != ScreenIssues {
		t.Fatalf("esc: open=%v screen=%q", m.submenuOpen, m.currentScreen)
	}
	m, _ = send(t, m, "esc")
	if m.currentScreen == ScreenIssues {
		t.Fatal("second esc should go back")
	}
}

func TestDropdownKeepsCursor(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m, _ = send(t, m, "o")
	if !m.dropdownOpen {
		t.Fatal("dropdown not open")
	}
	m, _ = send(t, m, "down")
	m, _ = send(t, m, "down") // Archive
	m, _ = send(t, m, "enter")
	if m.dropdownOpen || m.cursor != 0 || m.view != viewList {
		t.Fatalf("dropdown: open=%v cursor=%d view=%v notice=%q", m.dropdownOpen, m.cursor, m.view, m.notice)
	}
}

func TestHelpInSubmenuAndDropdown(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m, _ = send(t, m, "right")
	m, _ = send(t, m, "?")
	if m.overlay != overlayHelp || !strings.Contains(m.renderString(), "Help") {
		t.Fatalf("help in submenu: overlay=%v\n%s", m.overlay, m.renderString())
	}
	m, _ = send(t, m, "esc")
	if m.overlay != overlayNone || !m.submenuOpen {
		t.Fatalf("esc help: overlay=%v submenu=%v", m.overlay, m.submenuOpen)
	}
	m, _ = send(t, m, "esc")
	if m.submenuOpen {
		t.Fatal("second esc should close submenu")
	}
	// q quits from dropdown.
	m, _ = send(t, m, "o")
	_, cmd := send(t, m, "q")
	if cmd == nil {
		t.Fatal("q in dropdown should quit")
	}
}

func TestWizardEscDirtyAsksDiscard(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: "https://x.example", Token: "tok"}, nil, 80, 24, false)
	m = m.openSection(sectionWizard)
	m, _ = send(t, m, "X") // dirty
	m, _ = send(t, m, "esc")
	if m.config.mode != configDiscard {
		t.Fatalf("dirty esc mode=%v section=%v", m.config.mode, m.config.section)
	}
	m, _ = send(t, m, "y")
	if m.config.section != sectionHub || m.config.mode != configEditing {
		t.Fatalf("y: section=%v mode=%v", m.config.section, m.config.mode)
	}
}

func TestNotifSaveKeepsServerSnapshot(t *testing.T) {
	var saved config.Config
	m := configModel(t, config.Config{ServerURL: "https://x.example", Token: "tok"}, nil, 80, 24, false)
	m.config.save = func(c config.Config) error { saved = c; return nil }
	m.config.section = sectionNotifications
	m.config.focus = configNotifMaster
	m.config.values[0] = "https://unsaved.example" // unsaved Server edit
	m, _ = send(t, m, "ctrl+s")
	if saved.ServerURL != "https://x.example" {
		t.Fatalf("notif save persisted unsaved server %q", saved.ServerURL)
	}
	if m.sectionDirty(sectionServer) == false {
		t.Fatal("hub should still show Server changed")
	}
}

func TestServerSaveEscAndEnterGoToHub(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: "https://x.example", Token: "tok"}, nil, 80, 24, false)
	m.config.gate = false
	m, cmd := send(t, m, "ctrl+s")
	m = apply(m, cmd())
	if m.config.mode != configSaved {
		t.Fatalf("mode=%v err=%q", m.config.mode, m.config.errMsg)
	}
	m, _ = send(t, m, "esc")
	if m.config.section != sectionHub || m.config.mode != configEditing {
		t.Fatalf("esc saved: section=%v mode=%v", m.config.section, m.config.mode)
	}
	m, _ = send(t, m, "enter") // reopen server, save again, Enter -> hub
	m, cmd = send(t, m, "ctrl+s")
	m = apply(m, cmd())
	m, _ = send(t, m, "enter")
	if m.config.section != sectionHub {
		t.Fatalf("enter saved: section=%v", m.config.section)
	}
}

func TestWizardSaveOnlyWhenConnected(t *testing.T) {
	saved := false
	m := configModel(t, config.Config{ServerURL: "https://x.example", Token: "tok"}, nil, 80, 24, false)
	m.config.save = func(config.Config) error { saved = true; return nil }
	m.config.connTest = func(context.Context, string, string) error { return errors.New("connection refused") }
	m = m.openSection(sectionWizard)
	m, _ = send(t, m, "enter")
	m, cmd := send(t, m, "enter")
	m = apply(m, cmd())
	m, cmd = send(t, m, "ctrl+s")
	if cmd != nil {
		m = apply(m, cmd())
	}
	if saved || m.config.section == sectionHub {
		t.Fatalf("ctrl+s on failed test saved=%v section=%v", saved, m.config.section)
	}
}

func TestServerFieldsCycleWithoutNotif(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: "https://x.example", Token: "tok"}, nil, 80, 24, false)
	m.config.section = sectionServer
	for i := 0; i < 4; i++ {
		m, _ = send(t, m, "tab")
	}
	if m.config.focus != configServer {
		t.Fatalf("4 tabs in Server: focus=%v, want configServer (no notif fields)", m.config.focus)
	}
}
