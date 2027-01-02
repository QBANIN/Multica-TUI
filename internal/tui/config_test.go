package tui

import (
	"context"
	"errors"
	"net"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
	"github.com/QBANIN/multicatui/internal/config"
)

func configModel(t *testing.T, cfg config.Config, origins []config.FieldOrigin, width, height int, dumb bool) Model {
	t.Helper()
	m := newModel(fakeFetch(sampleIssues(), nil), cfg.ServerURL, newStyles(!dumb), dumb)
	m = m.WithConfig(cfg, origins, "/tmp/cfg.json", nil,
		func(config.Config) error { return nil },
		func() (config.Config, []config.FieldOrigin, error) { return cfg, origins, nil },
		func(m Model, c config.Config) (Model, tea.Cmd) {
			m.view, m.currentScreen = viewList, ScreenIssues
			return m, nil
		}, true)
	m = apply(m, tea.WindowSizeMsg{Width: width, Height: height})
	if m.view != viewConfig {
		t.Fatalf("WithConfig view=%v", m.view)
	}
	return m
}

func TestConfigGateNoFetchAndView(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: config.DefaultServerURL}, []config.FieldOrigin{config.OriginDefault, "", ""}, 80, 24, false)
	if m.Init() != nil {
		t.Error("gate Init should not fetch")
	}
	v := m.renderString()
	for _, want := range []string{"Configuration", "Server URL", "Token", "Workspace ID", "Token is not set", "Ctrl+S save"} {
		if !strings.Contains(v, want) {
			t.Errorf("config view missing %q\n%s", want, v)
		}
	}
}

func TestConfigSaveValidationAndMask(t *testing.T) {
	var saved config.Config
	m := newModel(fakeFetch(nil, nil), "", newStyles(false), false)
	m = m.WithConfig(config.Config{ServerURL: "bad", Token: ""}, nil, "p.json", nil,
		func(c config.Config) error { saved = c; return nil },
		func() (config.Config, []config.FieldOrigin, error) {
			return config.Config{ServerURL: "https://x.example", Token: "tok"}, nil, nil
		},
		func(m Model, c config.Config) (Model, tea.Cmd) {
			m.view, m.currentScreen = viewList, ScreenIssues
			return m, nil
		}, true)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = send(t, m, "ctrl+s")
	if m.config.mode != configEditing || m.config.focus != configServer || !strings.Contains(m.renderString(), "Server URL must be an absolute") {
		t.Fatalf("bad URL save: mode=%v focus=%v\n%s", m.config.mode, m.config.focus, m.renderString())
	}
	m, _ = send(t, m, "ctrl+u")
	m, _ = send(t, m, "h")
	m, _ = send(t, m, "t")
	m, _ = send(t, m, "t")
	m, _ = send(t, m, "p")
	m, _ = send(t, m, "s")
	m, _ = send(t, m, ":")
	m, _ = send(t, m, "//")
	m, _ = send(t, m, "x")
	m, _ = send(t, m, ".")
	m, _ = send(t, m, "e")
	m, _ = send(t, m, "x")
	m, _ = send(t, m, "a")
	m, _ = send(t, m, "m")
	m, _ = send(t, m, "p")
	m, _ = send(t, m, "l")
	m, _ = send(t, m, "e")
	m, _ = send(t, m, "tab") // URL valid now; focus token
	m, _ = send(t, m, "t")
	m, _ = send(t, m, "o")
	m, _ = send(t, m, "k")
	m, _ = send(t, m, "-")
	m, _ = send(t, m, "1")
	m, _ = send(t, m, "2")
	m, _ = send(t, m, "3")
	m, _ = send(t, m, "tab") // token masked now
	if !strings.Contains(m.renderString(), "••••••••") || strings.Contains(m.renderString(), "tok-123") {
		t.Errorf("unfocused token should be masked:\n%s", m.renderString())
	}
	m, _ = send(t, m, "ctrl+s")
	if m.config.mode != configSaved || saved.ServerURL != "https://x.example" || saved.Token != "tok-123" {
		t.Fatalf("saved mode=%v saved=%+v\n%s", m.config.mode, saved, m.renderString())
	}
	if !strings.Contains(m.renderString(), "Config saved") {
		t.Errorf("saved view:\n%s", m.renderString())
	}
	m, _ = send(t, m, "enter")
	if m.view != viewList || m.currentScreen != ScreenIssues {
		t.Errorf("Enter from saved: view=%v screen=%q", m.view, m.currentScreen)
	}
}

func TestConfigEmptyTokenBlocks(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: "https://x.example"}, []config.FieldOrigin{config.OriginFile, "", ""}, 80, 24, false)
	m, _ = send(t, m, "tab")
	m, _ = send(t, m, "ctrl+s")
	if m.config.mode != configEditing || !strings.Contains(m.renderString(), "Token is required.") {
		t.Fatalf("empty token: mode=%v\n%s", m.config.mode, m.renderString())
	}
}

func TestConfigReentryCommaAndBack(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	m = m.WithConfig(config.Config{ServerURL: "https://x.example", Token: "tok"}, []config.FieldOrigin{config.OriginFile, config.OriginFile, ""}, "p", nil, nil,
		func() (config.Config, []config.FieldOrigin, error) {
			return config.Config{ServerURL: "https://x.example", Token: "tok"}, []config.FieldOrigin{config.OriginFile, config.OriginFile, ""}, nil
		}, func(m Model, c config.Config) (Model, tea.Cmd) { return m, nil }, false)
	// Back to main screen state, then ',' re-opens.
	m.view, m.currentScreen = viewList, ScreenIssues
	m, _ = send(t, m, ",")
	if m.view != viewConfig || m.config.gate {
		t.Fatalf("comma: view=%v gate=%v", m.view, m.config.gate)
	}
	m, _ = send(t, m, "esc") // clean -> back to Issues
	if m.view != viewList || m.currentScreen != ScreenIssues {
		t.Errorf("Esc back: view=%v screen=%q", m.view, m.currentScreen)
	}
}

func TestConfigDirtyDiscard(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: "https://x.example", Token: "tok"}, nil, 80, 24, false)
	m, _ = send(t, m, "X")
	m, _ = send(t, m, "esc")
	if m.config.mode != configDiscard {
		t.Fatalf("dirty Esc mode=%v", m.config.mode)
	}
	m, _ = send(t, m, "n")
	if m.config.mode != configEditing {
		t.Fatalf("n mode=%v", m.config.mode)
	}
	m, _ = send(t, m, "esc")
	_, cmd := send(t, m, "y") // gate -> quit cmd
	if cmd == nil {
		t.Error("y on gate discard should quit")
	}
}

func TestConfigNarrowAndDumb(t *testing.T) {
	m := configModel(t, config.Config{ServerURL: "https://x.example", Token: "secret"}, nil, 30, 12, true)
	v := m.renderString()
	for _, line := range strings.Split(v, "\n") {
		if len([]rune(stripANSIForTest(line))) > 30 {
			t.Errorf("narrow line %d runes: %q", len([]rune(line)), line)
		}
	}
	if !strings.Contains(v, "••••••••") || strings.Contains(v, "secret") {
		t.Errorf("mask:\n%s", v)
	}
	if !strings.Contains(v, "Server URL:") || !strings.Contains(v, "Token:") {
		t.Errorf("narrow compact lines:\n%s", v)
	}
}

func TestConfigSaveErrorShown(t *testing.T) {
	m := newModel(fakeFetch(nil, nil), "", newStyles(false), false)
	m = m.WithConfig(config.Config{ServerURL: "https://x.example", Token: "tok"}, nil, "ro.json", nil,
		func(config.Config) error { return errors.New("permission denied") }, nil, nil, true)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = send(t, m, "ctrl+s")
	if m.config.mode != configEditing || !strings.Contains(m.renderString(), "Could not save to ro.json: permission denied") {
		t.Fatalf("save error: mode=%v\n%s", m.config.mode, m.renderString())
	}
}

func TestConfigShadowMessage(t *testing.T) {
	m := newModel(fakeFetch(nil, nil), "", newStyles(false), false)
	m = m.WithConfig(config.Config{ServerURL: "https://x.example", Token: "tok"}, nil, "p", nil,
		func(config.Config) error { return nil },
		func() (config.Config, []config.FieldOrigin, error) {
			return config.Config{ServerURL: "https://flag.example", Token: "tok"}, []config.FieldOrigin{config.OriginFlag, config.OriginFile, ""}, nil
		}, nil, true)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m, _ = send(t, m, "ctrl+s")
	if !strings.Contains(m.renderString(), "--server-url still takes precedence.") {
		t.Errorf("shadow:\n%s", m.renderString())
	}
}

func typeRunes(t *testing.T, m Model, s string) Model {
	t.Helper()
	for _, r := range s {
		m, _ = send(t, m, string(r))
	}
	return m
}

func TestConfigEmailLoginFlow(t *testing.T) {
	var saved config.Config
	var sentEmail, verifiedCode string
	m := newModel(fakeFetch(nil, nil), "", newStyles(false), false)
	m = m.WithConfig(config.Config{ServerURL: "https://x.example", Token: ""}, nil, "p.json", nil,
		func(c config.Config) error { saved = c; return nil },
		func() (config.Config, []config.FieldOrigin, error) {
			return config.Config{ServerURL: "https://x.example", Token: saved.Token}, []config.FieldOrigin{config.OriginFile, config.OriginFile, ""}, nil
		},
		func(m Model, c config.Config) (Model, tea.Cmd) {
			m.view, m.currentScreen = viewList, ScreenIssues
			return m, nil
		}, true)
	m.config.sendCode = func(_ context.Context, _, email string) error { sentEmail = email; return nil }
	m.config.verifyCode = func(_ context.Context, _, _, code string) (string, error) { verifiedCode = code; return "tok-9", nil }
	m.config.verifyCodeCh = nil
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	for i := 0; i < 9; i++ {
		m, _ = send(t, m, "tab")
	}
	if m.config.focus != configLogin {
		t.Fatalf("focus=%v want login", m.config.focus)
	}
	m, _ = send(t, m, "enter")
	if m.config.loginPhase != loginMethod {
		t.Fatalf("phase=%v", m.config.loginPhase)
	}
	m, _ = send(t, m, "enter")
	if m.config.loginPhase != loginEmail {
		t.Fatalf("phase=%v", m.config.loginPhase)
	}
	m = typeRunes(t, m, "a@b.example")
	m, cmd := send(t, m, "ctrl+s")
	if cmd == nil {
		t.Fatal("send-code should return cmd")
	}
	m = apply(m, cmd())
	if m.config.loginPhase != loginCode || !strings.Contains(m.renderString(), "Code sent to a@b.example") {
		t.Fatalf("after send: phase=%v\n%s", m.config.loginPhase, m.renderString())
	}
	_ = sentEmail
	m = typeRunes(t, m, "000000")
	m, cmd = send(t, m, "ctrl+s")
	m = apply(m, cmd())
	if m.config.mode != configSaved || saved.Token != "tok-9" || verifiedCode != "000000" {
		t.Fatalf("saved mode=%v saved=%+v code=%q\n%s", m.config.mode, saved, verifiedCode, m.renderString())
	}
	if !strings.Contains(m.renderString(), "Config saved") || strings.Contains(m.renderString(), "tok-9") {
		t.Errorf("saved view should mask token:\n%s", m.renderString())
	}
}

func TestConfigEmailLoginBadCodeAndEmail(t *testing.T) {
	m := newModel(fakeFetch(nil, nil), "", newStyles(false), false)
	m = m.WithConfig(config.Config{ServerURL: "https://x.example"}, nil, "p", nil, nil, nil,
		func(m Model, c config.Config) (Model, tea.Cmd) { return m, nil }, true)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	for i := 0; i < 9; i++ {
		m, _ = send(t, m, "tab")
	}
	m, _ = send(t, m, "enter")
	m, _ = send(t, m, "enter")
	m = typeRunes(t, m, "nope")
	m, cmd := send(t, m, "ctrl+s")
	if cmd != nil || !strings.Contains(m.renderString(), "valid email") {
		t.Fatalf("bad email: cmd=%v\n%s", cmd, m.renderString())
	}
	m, _ = send(t, m, "ctrl+u")
	m.config.sendCode = func(context.Context, string, string) error { return nil }
	m.config.verifyCodeCh = nil
	m.config.verifyCode = func(context.Context, string, string, string) (string, error) {
		return "", errors.New("multica: 400: invalid or expired code")
	}
	m = typeRunes(t, m, "a@b.example")
	m, cmd = send(t, m, "ctrl+s")
	m = apply(m, cmd())
	if m.config.loginPhase != loginCode {
		t.Fatalf("phase=%v", m.config.loginPhase)
	}
	m = typeRunes(t, m, "000000")
	m, cmd = send(t, m, "ctrl+s")
	m = apply(m, cmd())
	if m.config.loginPhase != loginCode || !strings.Contains(m.renderString(), "invalid or expired code") {
		t.Fatalf("bad code: phase=%v\n%s", m.config.loginPhase, m.renderString())
	}
}

func TestConfigGoogleLoginFlow(t *testing.T) {
	var saved config.Config
	m := newModel(fakeFetch(nil, nil), "", newStyles(false), false)
	m = m.WithConfig(config.Config{ServerURL: "https://x.example"}, nil, "p", nil,
		func(c config.Config) error { saved = c; return nil }, nil,
		func(m Model, c config.Config) (Model, tea.Cmd) { return m, nil }, true)
	m.config.googleLogin = func(context.Context, string) (string, *api.TwoFactorChallenge, error) {
		return "", &api.TwoFactorChallenge{Challenge: "ch-1", Methods: []string{"totp", "recovery_code"}}, nil
	}
	m.config.twoFactorComplete = func(_ context.Context, _, chal, method, code, _, _ string) (string, error) {
		if chal != "ch-1" || method != "totp" || code != "123456" {
			return "", errGoogleNotConfigured
		}
		return "tok-2fa", nil
	}
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	for i := 0; i < 9; i++ {
		m, _ = send(t, m, "tab")
	}
	m, _ = send(t, m, "enter") // method menu
	m, _ = send(t, m, "down")  // Google
	m, cmd := send(t, m, "enter")
	if cmd == nil {
		t.Fatal("google should return cmd")
	}
	m = apply(m, cmd())
	if m.config.loginPhase != loginTwoFactor || !strings.Contains(m.renderString(), "Two-step verification") {
		t.Fatalf("phase=%v\n%s", m.config.loginPhase, m.renderString())
	}
	m = typeRunes(t, m, "123456")
	m, cmd = send(t, m, "ctrl+s")
	m = apply(m, cmd())
	if m.config.mode != configSaved || saved.Token != "tok-2fa" {
		t.Fatalf("mode=%v saved=%+v", m.config.mode, saved)
	}
}

func TestConfigPasskeyLoginFlow(t *testing.T) {
	var saved config.Config
	m := newModel(fakeFetch(nil, nil), "", newStyles(false), false)
	m = m.WithConfig(config.Config{ServerURL: "https://x.example"}, nil, "p", nil,
		func(c config.Config) error { saved = c; return nil }, nil,
		func(m Model, c config.Config) (Model, tea.Cmd) { return m, nil }, true)
	m.config.passkeyBegin = func(context.Context, string) (api.PasskeyCeremony, error) {
		return api.PasskeyCeremony{Ceremony: "pk-1"}, nil
	}
	m.config.passkeyFinish = func(_ context.Context, _, ceremony, credential string) (string, error) {
		if ceremony != "pk-1" || credential != `{"id":"x"}` {
			return "", errGoogleNotConfigured
		}
		return "tok-pk", nil
	}
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	for i := 0; i < 9; i++ {
		m, _ = send(t, m, "tab")
	}
	m, _ = send(t, m, "enter")
	m, _ = send(t, m, "down")
	m, _ = send(t, m, "down")     // Passkey
	m, cmd := send(t, m, "enter") // -> begin
	if cmd == nil {
		t.Fatal("passkey begin should return cmd")
	}
	m = apply(m, cmd())
	if m.config.loginPhase != loginPasskeyCredential {
		t.Fatalf("phase=%v", m.config.loginPhase)
	}
	m = typeRunes(t, m, `{"id":"x"}`)
	m, cmd = send(t, m, "ctrl+s")
	m = apply(m, cmd())
	if m.config.mode != configSaved || saved.Token != "tok-pk" {
		t.Fatalf("mode=%v saved=%+v", m.config.mode, saved)
	}
}

func TestConfigLoginBusyAndErrReturn(t *testing.T) {
	m := newModel(fakeFetch(nil, nil), "", newStyles(false), false)
	m = m.WithConfig(config.Config{ServerURL: "https://x.example"}, nil, "p", nil, nil, nil,
		func(m Model, c config.Config) (Model, tea.Cmd) { return m, nil }, true)
	m.config.googleLogin = func(context.Context, string) (string, *api.TwoFactorChallenge, error) { return "tok", nil, nil }
	m.config.passkeyBegin = func(context.Context, string) (api.PasskeyCeremony, error) {
		return api.PasskeyCeremony{Ceremony: "pk", Options: []byte(`{"challenge":"abc"}`)}, nil
	}
	m.config.passkeyFinish = func(context.Context, string, string, string) (string, error) { return "", errors.New("passkey_failed") }
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	for i := 0; i < 9; i++ {
		m, _ = send(t, m, "tab")
	}
	m, _ = send(t, m, "enter") // method menu
	m, _ = send(t, m, "down")  // Google
	m, cmd := send(t, m, "enter")
	if !m.config.loginBusy || cmd == nil {
		t.Fatalf("google busy=%v cmd=%v", m.config.loginBusy, cmd)
	}
	// Esc ignored while busy; double Enter ignored too.
	m2, _ := send(t, m, "esc")
	if m2.config.loginPhase != loginGoogle {
		t.Fatal("esc during busy should be ignored")
	}
	m = apply(m, cmd())
	if m.config.loginBusy || m.config.mode != configSaved {
		t.Fatalf("after google busy=%v mode=%v", m.config.loginBusy, m.config.mode)
	}
	// Passkey: begin sets busy, error returns to credential phase (not loginCode).
	m = newModel(fakeFetch(nil, nil), "", newStyles(false), false)
	m = m.WithConfig(config.Config{ServerURL: "https://x.example"}, nil, "p", nil, nil, nil,
		func(m Model, c config.Config) (Model, tea.Cmd) { return m, nil }, true)
	m.config.passkeyBegin = func(context.Context, string) (api.PasskeyCeremony, error) {
		return api.PasskeyCeremony{Ceremony: "pk", Options: []byte(`{"challenge":"abc"}`)}, nil
	}
	m.config.passkeyFinish = func(context.Context, string, string, string) (string, error) { return "", errors.New("passkey_failed") }
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	for i := 0; i < 9; i++ {
		m, _ = send(t, m, "tab")
	}
	m, _ = send(t, m, "enter")
	m, _ = send(t, m, "down")
	m, _ = send(t, m, "down")
	m, cmd = send(t, m, "enter")
	if !m.config.loginBusy {
		t.Fatal("passkey begin should set busy")
	}
	m = apply(m, cmd())
	if m.config.loginPhase != loginPasskeyCredential || !strings.Contains(m.renderString(), `"challenge":"abc"`) {
		t.Fatalf("phase=%v view missing options:\n%s", m.config.loginPhase, m.renderString())
	}
	m = typeRunes(t, m, `{"id":"x"}`)
	m, cmd = send(t, m, "ctrl+s")
	m = apply(m, cmd())
	if m.config.loginPhase != loginPasskeyCredential || !strings.Contains(m.renderString(), "passkey_failed") {
		t.Fatalf("err return phase=%v\n%s", m.config.loginPhase, m.renderString())
	}
}

// TestOpenConfigDeadBusDoesNotBlockUpdate: opening Config (menu 9)
// must return immediately even when the D-Bus daemon is dead;
// HasOwner runs in a tea.Cmd and is bounded by dbusTimeout.
func TestOpenConfigDeadBusDoesNotBlockUpdate(t *testing.T) {
	ln, err := net.Listen("unix", filepath.Join(t.TempDir(), "deadbus.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c
		}
	}()
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "unix:path="+ln.Addr().String())
	m := configModel(t, config.Config{ServerURL: "https://api.multica.ai", Token: "tok"}, nil, 120, 24, false)
	m.view, m.currentScreen = viewList, ScreenIssues
	start := time.Now()
	m2, cmd := m.openConfig()
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("openConfig() blocked %v", elapsed)
	}
	if cmd == nil {
		t.Fatal("openConfig() returned nil cmd; HasOwner must be async")
	}
	msg := cmd()
	if _, ok := msg.(notifStatusMsg); !ok {
		t.Fatalf("cmd msg = %T, want notifStatusMsg", msg)
	}
	m3, _ := m2.Update(msg)
	if m3.(Model).config.notifStatus == "" || m3.(Model).config.notifStatus == "checking D-Bus…" {
		t.Fatalf("notifStatus not applied: %q", m3.(Model).config.notifStatus)
	}
}
