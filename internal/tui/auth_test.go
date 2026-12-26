package tui

import (
	"context"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
	"github.com/QBANIN/multicatui/internal/config"
)

func authTestModel(t *testing.T, f authFuncs) Model {
	t.Helper()
	m := newModel(func(context.Context) ([]api.Issue, error) { return nil, nil }, "https://api.multica.ai", newStyles(false), false)
	m = m.WithAuth(f)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m2, _ := m.gotoScreen(ScreenAuth)
	return m2
}

func typeKeys(m Model, keys ...string) Model {
	for _, k := range keys {
		var msg tea.KeyMsg
		switch k {
		case "enter":
			msg = tea.KeyMsg{Type: tea.KeyEnter}
		case "down":
			msg = tea.KeyMsg{Type: tea.KeyDown}
		case "up":
			msg = tea.KeyMsg{Type: tea.KeyUp}
		case "tab":
			msg = tea.KeyMsg{Type: tea.KeyTab}
		case "esc":
			msg = tea.KeyMsg{Type: tea.KeyEscape}
		case "backspace":
			msg = tea.KeyMsg{Type: tea.KeyBackspace}
		default:
			msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(k)}
		}
		var cmd tea.Cmd
		m, cmd = applyCmd(m, msg)
		_ = cmd
	}
	return m
}

func runAuthCmd(t *testing.T, m Model) authDoneMsg {
	t.Helper()
	// Drive Enter on the selected action, then execute the returned cmd.
	m, cmd := applyCmd(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("Enter returned no cmd")
	}
	return cmd().(authDoneMsg)
}

func TestAuthRefreshSavesToken(t *testing.T) {
	var saved config.Config
	savedCount := 0
	m := authTestModel(t, authFuncs{
		Refresh: func(context.Context) (api.RefreshSessionResponse, error) {
			return api.RefreshSessionResponse{Token: "tok2", Renewed: true, ExpiresAt: "2027-01-01T00:00:00Z"}, nil
		},
		Current: func() config.Config { return config.Config{ServerURL: "https://api.multica.ai", Token: "tok1"} },
		Save:    func(c config.Config) error { saved, savedCount = c, savedCount+1; return nil },
	})
	msg := runAuthCmd(t, m)
	if msg.err != nil || !strings.Contains(msg.result, "renewed=true") {
		t.Fatalf("refresh = %+v", msg)
	}
	if savedCount != 1 || saved.Token != "tok2" {
		t.Fatalf("saved = %+v count=%d", saved, savedCount)
	}
	m2, _ := m.Update(msg)
	if m2.(Model).auth.result == "" {
		t.Error("authDoneMsg not applied")
	}
}

func TestAuthLogoutClearsToken(t *testing.T) {
	var saved config.Config
	m := authTestModel(t, authFuncs{
		Logout:  func(context.Context) error { return nil },
		Current: func() config.Config { return config.Config{Token: "tok1"} },
		Save:    func(c config.Config) error { saved = c; return nil },
	})
	m = typeKeys(m, "down") // logout is second
	msg := runAuthCmd(t, m)
	if msg.err != nil || saved.Token != "" {
		t.Fatalf("logout = %+v saved=%+v", msg, saved)
	}
}

func TestAuthBindFlow(t *testing.T) {
	var gotProvider, gotToken string
	m := authTestModel(t, authFuncs{
		Redeem: func(_ context.Context, p, tok string) (map[string]string, error) {
			gotProvider, gotToken = p, tok
			return map[string]string{"workspace_id": "ws-1", "slack_user_id": "U1"}, nil
		},
	})
	m = typeKeys(m, "down", "down", "down", "down", "down", "down", "down") // Bind
	m = typeKeys(m, "enter")                                                // providers
	m = typeKeys(m, "enter")                                                // slack
	for _, r := range "btok-1" {
		m = typeKeys(m, string(r))
	}
	msg := runAuthCmd(t, m)
	if msg.err != nil || gotProvider != "slack" || gotToken != "btok-1" || !strings.Contains(msg.result, "U1") {
		t.Fatalf("bind = %+v provider=%q token=%q", msg, gotProvider, gotToken)
	}
}

func TestAuthMCPAndBillingForms(t *testing.T) {
	var mcp api.AuthorizeMcpOAuthRequest
	var bill api.SubscriptionCheckoutRequest
	m := authTestModel(t, authFuncs{
		AuthorizeMCP: func(_ context.Context, r api.AuthorizeMcpOAuthRequest) (api.AuthorizeMcpOAuthResponse, error) {
			mcp = r
			return api.AuthorizeMcpOAuthResponse{RedirectTo: "https://mcp/x"}, nil
		},
		Checkout: func(_ context.Context, r api.SubscriptionCheckoutRequest) (api.SubscriptionCheckoutResponse, error) {
			bill = r
			return api.SubscriptionCheckoutResponse{URL: "https://checkout/x", SessionID: "s1"}, nil
		},
		Current: func() config.Config { return config.Config{WorkspaceID: "ws-1"} },
	})
	// MCP is 5th action.
	m = typeKeys(m, "down", "down", "down", "down", "enter")
	for _, r := range "c1" {
		m = typeKeys(m, string(r))
	}
	m = typeKeys(m, "enter")
	for _, r := range "https://x/cb" {
		m = typeKeys(m, string(r))
	}
	m = typeKeys(m, "enter") // access field
	m, cmd := applyCmd(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("MCP form did not submit")
	}
	if msg := cmd(); msg.(authDoneMsg).err != nil {
		t.Fatalf("MCP cmd %v", msg)
	}
	// Billing: reset to list via done msg, then go to billing (6th).
	m2, _ := m.Update(authDoneMsg{action: authMCP, result: "ok"})
	m = m2.(Model)
	m = typeKeys(m, "down", "enter") // cursor was on MCP -> billing
	for _, r := range "pro" {
		m = typeKeys(m, string(r))
	}
	m = typeKeys(m, "enter") // interval field
	m, cmd = applyCmd(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("billing form did not submit")
	}
	if msg := cmd(); msg.(authDoneMsg).err != nil {
		t.Fatalf("billing cmd %v", msg)
	}
	if bill.Plan != "pro" || bill.Interval != "monthly" {
		t.Fatalf("billing = %+v (submit may need cmd run)", bill)
	}
	if mcp.ClientID != "c1" || mcp.RedirectURI != "https://x/cb" || mcp.Access != "rw" || mcp.WorkspaceID != "ws-1" {
		t.Fatalf("mcp = %+v", mcp)
	}
}

func TestAuthCallbackSavesTokenAndCursorRestores(t *testing.T) {
	var saved config.Config
	var gotCode, gotURI string
	m := authTestModel(t, authFuncs{
		GoogleLogin: func(_ context.Context, code, uri string) (string, error) {
			gotCode, gotURI = code, uri
			return "cb-tok", nil
		},
		Current: func() config.Config { return config.Config{ServerURL: "https://api.multica.ai"} },
		Save:    func(c config.Config) error { saved = c; return nil },
		Redeem: func(_ context.Context, p, tok string) (map[string]string, error) {
			return map[string]string{"x": "y"}, nil
		},
	})
	// Callback is last action.
	for i := 0; i < 8; i++ {
		m = typeKeys(m, "down")
	}
	m = typeKeys(m, "enter")
	for _, r := range "https://api.multica.ai/auth/callback?code=abc&state=s1" {
		m = typeKeys(m, string(r))
	}
	m, cmd := applyCmd(m, tea.KeyMsg{Type: tea.KeyEnter})
	if cmd == nil {
		t.Fatal("callback form did not submit")
	}
	if msg := cmd(); msg.(authDoneMsg).err != nil {
		t.Fatalf("callback %v", msg)
	}
	if gotCode != "abc" || gotURI != "https://api.multica.ai/auth/callback" || saved.Token != "cb-tok" {
		t.Fatalf("code=%q uri=%q saved=%+v", gotCode, gotURI, saved)
	}
	m2, _ := m.Update(authDoneMsg{action: authCallback, result: "ok"})
	if m2.(Model).auth.cursor != 8 {
		t.Fatalf("cursor after done = %d, want 8 (callback)", m2.(Model).auth.cursor)
	}
}

func TestAuthBodyListsActions(t *testing.T) {
	m := authTestModel(t, authFuncs{})
	v := strings.Join(m.authBodyLines(80, 24), "\n")
	for _, want := range []string{"Refresh session", "Logout", "CLI token", "MCP OAuth", "Billing checkout", "Complete onboarding", "Bind Slack", "OAuth callback"} {
		if !strings.Contains(v, want) {
			t.Errorf("auth body missing %q:\n%s", want, v)
		}
	}
}

func TestAuthGolden(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := authTestModel(t, authFuncs{})
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	v, _ := m.View(), m
	_ = v
	got := strings.TrimPrefix(stripANSIForTest(m.View()), "\x1b[2J\x1b[H")
	path := "testdata/golden/auth-80x24.txt"
	if *updateGolden {
		if err := os.WriteFile(path, []byte(got+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("missing golden %s (run with -update): %v", path, err)
	}
	if got+"\n" != string(want) {
		t.Errorf("golden %s mismatch\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
	}
}
