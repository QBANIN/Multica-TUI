package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/QBANIN/multicatui/internal/api"
	"github.com/QBANIN/multicatui/internal/config"
	"github.com/QBANIN/multicatui/internal/notify"
)

func TestNotifSectionToggleAndPriority(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	m := configModel(t, config.Config{ServerURL: "https://api.multica.ai", Token: "tok"}, nil, 80, 24, false)
	m.config.notifBackend = &notify.FakeBackend{}
	m.config.section = sectionNotifications
	m.config.focus = configNotifMaster
	m2, _ := m.Update(m.Init()()) // drain async D-Bus status probe
	m = m2.(Model)
	if m.config.focus != configNotifMaster {
		t.Fatalf("focus=%v", m.config.focus)
	}
	m, _ = send(t, m, " ")
	if m.config.notif.Enabled {
		t.Error("master toggle off")
	}
	m, _ = send(t, m, " ")
	m, _ = send(t, m, "tab") // run finished
	m, _ = send(t, m, " ")
	if m.config.notif.RunFinished {
		t.Error("trigger toggle")
	}
	m, _ = send(t, m, "tab")
	m, _ = send(t, m, "tab")
	m, _ = send(t, m, "tab") // priority
	if m.config.focus != configNotifPriority {
		t.Fatalf("focus=%v", m.config.focus)
	}
	m, _ = send(t, m, "right")
	if m.config.notif.Urgency != "critical" {
		t.Fatalf("priority cycle: %s", m.config.notif.Urgency)
	}
	mm, _ := m.Update(notifStatusMsg{status: "✗ no daemon (no D-Bus session)"})
	m = mm.(Model)
	if !strings.Contains(m.renderString(), "Notifications") || !strings.Contains(m.renderString(), "no daemon") {
		t.Errorf("view missing section\n%s", m.renderString())
	}
}

func TestNotifTestAndDisabledZeroCalls(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	m := configModel(t, config.Config{ServerURL: "https://api.multica.ai", Token: "tok"}, nil, 80, 24, false)
	fake := &notify.FakeBackend{Owner: true}
	m.config.notifBackend = fake
	m.config.section = sectionNotifications
	m.config.focus = configNotifTest
	m, cmd := send(t, m, "enter")
	if cmd == nil {
		t.Fatal("test cmd nil")
	}
	if msg := cmd(); msg.(notifyDoneMsg).err != nil {
		t.Fatal(msg)
	}
	if len(fake.Calls) != 1 {
		t.Fatalf("calls=%d", len(fake.Calls))
	}
	// Disabled: runFinishedCmd returns nil.
	m.notifCfg = config.DefaultNotifications()
	m.notifCfg.Enabled = false
	if m.runFinishedCmd([]api.Run{{ID: "1", Status: "running"}}, []api.Run{{ID: "1", Status: "completed"}}) != nil {
		t.Error("disabled should be nil")
	}
}

var fixedNow = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func TestAPITriggerThrottle(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: "https://api.multica.ai", Token: "tok"}, nil, 80, 24, false)
	fake := &notify.FakeBackend{}
	m.notifBackend = fake
	m.notifCfg = config.DefaultNotifications()
	m.now = func() time.Time { return fixedNow }
	if cmd := m.apiErrorCmd("issues", errors.New("boom")); cmd == nil {
		t.Fatal("first nil")
	}
	if cmd := m.apiErrorCmd("issues", errors.New("boom")); cmd != nil {
		t.Error("duplicate within 10s should be nil")
	}
}

func TestChatCmdFirstLoadNoNotify(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: "https://api.multica.ai", Token: "tok"}, nil, 80, 24, false)
	m.notifBackend = &notify.FakeBackend{}
	m.notifCfg = config.DefaultNotifications()
	m.notifCfg.ChatMessage = true
	m.currentScreen = ScreenIssues
	msgs := []api.ChatMessage{{ID: "1", Role: "agent", Content: "hi"}}
	if m.chatCmd(nil, msgs) != nil {
		t.Error("first load (prev empty) must be nil")
	}
	if m.chatCmd(msgs, append(msgs, api.ChatMessage{ID: "2", Role: "agent", Content: "new"})) == nil {
		t.Error("new message must fire")
	}
}
