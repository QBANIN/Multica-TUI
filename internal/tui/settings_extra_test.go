package tui

import (
	"context"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func extrasModel(t *testing.T, f SettingsExtraFuncs) Model {
	t.Helper()
	m := loadedModel(t, []api.Issue{{ID: "i1", Identifier: "PRIV-1", Title: "One"}}, nil)
	m = m.WithSettingsExtra(f)
	m2, _ := m.gotoScreen(ScreenSettingsExtras)
	return m2
}

func extrasKeyPress(m Model, s string) Model {
	var msg tea.KeyMsg
	switch s {
	case "\r":
		msg = tea.KeyMsg{Type: tea.KeyEnter}
	case "\t":
		msg = tea.KeyMsg{Type: tea.KeyTab}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
	m2i, cmd := m.Update(msg)
	m2 := m2i.(Model)
	if cmd != nil {
		if msg2 := cmd(); msg2 != nil {
			m3, _ := m2.Update(msg2)
			return m3.(Model)
		}
	}
	return m2
}

func TestExtrasChannelsLoadAndDelete(t *testing.T) {
	var deleted string
	m := extrasModel(t, SettingsExtraFuncs{
		WorkspaceID: "ws-1",
		Channels: func(ctx context.Context, ws, provider string) ([]api.ChannelInstallation, error) {
			if provider == "slack" {
				return []api.ChannelInstallation{{ID: "s1", Provider: "slack", Status: "active", BotUsername: "bot"}}, nil
			}
			return nil, nil
		},
		DeleteChannel: func(ctx context.Context, ws, provider, id string) error { deleted = provider + "/" + id; return nil },
	})
	if cmd := m.extrasLoadCmd(); cmd != nil {
		m = apply(m, cmd())
	}
	if !strings.Contains(m.View(), "slack") || m.extrasRows()[0].id != "s1" {
		t.Fatalf("channels not loaded: %+v view=%s", m.extras.channels, m.View())
	}
	m2, cmd := m.extrasKey("d")
	if cmd != nil {
		m2 = apply(m2, cmd())
	}
	if deleted != "slack/s1" {
		t.Fatalf("deleted = %q", deleted)
	}
}

func TestExtrasTabsQuickCreateAndVoice(t *testing.T) {
	var created api.CreateQuickActionRequest
	m := extrasModel(t, SettingsExtraFuncs{
		QuickActions: func(ctx context.Context) ([]api.QuickAction, error) {
			return []api.QuickAction{{ID: "q1", Name: "Ship", AssigneeType: "agent", AssigneeID: "a1"}}, nil
		},
		CreateQuick: func(ctx context.Context, req api.CreateQuickActionRequest) (api.QuickAction, error) {
			created = req
			return api.QuickAction{ID: "q2", Name: req.Name}, nil
		},
	})
	m = extrasKeyPress(m, "l") // Quick/Voice
	if m.extras.tab != 1 {
		t.Fatalf("tab = %d", m.extras.tab)
	}
	m = extrasKeyPress(m, "v")
	if !m.extras.voice {
		t.Fatal("voice not on")
	}
	m = extrasKeyPress(m, "h")
	m = extrasKeyPress(m, "i")
	if m.extras.voiceText != "hi" {
		t.Fatalf("voiceText = %q", m.extras.voiceText)
	}
	m = extrasKeyPress(m, "\r")
	if !strings.Contains(m.notice, "hi") {
		t.Fatalf("notice = %q", m.notice)
	}
	m = extrasKeyPress(m, "n")
	if m.extras.form == nil || m.extras.form.kind != "quick" {
		t.Fatalf("form = %+v", m.extras.form)
	}
	m = extrasKeyPress(m, "x")
	// form: name "x", next field
	m = extrasKeyPress(m, "\t")
	m = extrasKeyPress(m, "a")
	m = extrasKeyPress(m, "\r") // next field (prompt)
	m = extrasKeyPress(m, "\r") // submit
	if created.Name != "x" || created.AssigneeID != "a" {
		t.Fatalf("created = %+v", created)
	}
}

func TestExtrasTokensBillingEE(t *testing.T) {
	var revoked, redacted string
	m := extrasModel(t, SettingsExtraFuncs{
		Tokens: func(ctx context.Context) ([]api.PersonalAccessToken, error) {
			return []api.PersonalAccessToken{{ID: "t1", Name: "ci", Prefix: "mul_"}}, nil
		},
		RevokeToken: func(ctx context.Context, id string) error { revoked = id; return nil },
		CreateToken: func(ctx context.Context, req api.CreatePersonalAccessTokenRequest) (api.PersonalAccessToken, error) {
			return api.PersonalAccessToken{ID: "t2", Name: req.Name, Token: "mul_secret"}, nil
		},
		Summary: func(ctx context.Context) (*api.SubscriptionSummary, error) {
			s := &api.SubscriptionSummary{HumanMembers: 2}
			s.Entitlement.Plan = "pro"
			return s, nil
		},
		Balance: func(ctx context.Context) (api.BillingBalance, error) {
			return api.BillingBalance{Balance: 3, Currency: "usd"}, nil
		},
		ScanSettings: func(ctx context.Context) (api.SecretScanSettings, error) {
			return api.SecretScanSettings{Mode: "notify"}, nil
		},
		Findings: func(ctx context.Context, status string) (api.SecretFindings, error) {
			return api.SecretFindings{Findings: []api.SecretFinding{{ID: "f1", Rule: "ghp", Masked: "ghp_•••", Status: "open"}}}, nil
		},
		Redact: func(ctx context.Context, ids []string) error { redacted = ids[0]; return nil },
	})
	// Tokens tab
	m = extrasKeyPress(m, "l")
	m = extrasKeyPress(m, "l")
	m = extrasKeyPress(m, "l")
	if m.extras.tab != 3 {
		t.Fatalf("tab=%d", m.extras.tab)
	}
	m = apply(m, m.extrasLoadCmd()())
	m2, cmd := m.extrasKey("d")
	if cmd != nil {
		m2 = apply(m2, cmd())
	}
	if revoked != "t1" {
		t.Fatalf("revoked=%q", revoked)
	}
	// Billing
	m = extrasKeyPress(m, "l")
	m = apply(m, m.extrasLoadCmd()())
	if !strings.Contains(m.View(), "pro") || !strings.Contains(m.View(), "3.00 usd") {
		t.Fatalf("billing view missing: %s", m.View())
	}
	// EE findings
	m = extrasKeyPress(m, "l")
	m = apply(m, m.extrasLoadCmd()())
	m2, cmd = m.extrasKey("x")
	if cmd != nil {
		m2 = apply(m2, cmd())
	}
	if redacted != "f1" {
		t.Fatalf("redacted=%q", redacted)
	}
}

func TestExtrasEnterPluginKeepsLists(t *testing.T) {
	m := extrasModel(t, SettingsExtraFuncs{
		Channels: func(ctx context.Context, ws, provider string) ([]api.ChannelInstallation, error) { return nil, nil },
		Plugins: func(ctx context.Context, ws string) ([]api.PluginInstallation, error) {
			return []api.PluginInstallation{{ID: "p1", Name: "Plug"}}, nil
		},
		PluginInvocations: func(ctx context.Context, ws, id string) ([]api.PluginInvocation, error) {
			return []api.PluginInvocation{{ID: "inv1", Status: "ok"}}, nil
		},
	})
	m.extras.tab = 2
	m = apply(m, m.extrasLoadCmd()())
	if len(m.extras.plugins) != 1 {
		t.Fatalf("plugins=%v", m.extras.plugins)
	}
	m2, cmd := m.extrasKey("enter")
	if cmd != nil {
		m2 = apply(m2, cmd())
	}
	if len(m2.extras.plugins) != 1 || len(m2.extras.pluginInv) != 1 {
		t.Fatalf("after Enter plugins=%v inv=%v", m2.extras.plugins, m2.extras.pluginInv)
	}
}

func TestExtrasStaleEELoadDropped(t *testing.T) {
	m := extrasModel(t, SettingsExtraFuncs{
		ScanSettings: func(ctx context.Context) (api.SecretScanSettings, error) {
			return api.SecretScanSettings{Mode: "notify"}, nil
		},
		Findings: func(ctx context.Context, status string) (api.SecretFindings, error) { return api.SecretFindings{}, nil },
		Folders: func(ctx context.Context) (api.ProjectFolderList, error) {
			return api.ProjectFolderList{Folders: []api.ProjectFolder{{ID: "f1", Name: "Core"}}}, nil
		},
	})
	m.extras.tab, m.extras.eeSection, m.extras.scanStatus = 5, 1, "open"
	m = apply(m, extrasLoadedMsg{tab: 5, eeSection: 0, status: "open", findings: api.SecretFindings{Findings: []api.SecretFinding{{ID: "stale"}}}})
	if len(m.extras.folders.Folders) != 0 || len(m.extras.findings.Findings) != 0 {
		t.Fatalf("stale EE load applied: %+v %+v", m.extras.folders, m.extras.findings)
	}
}

func TestExtrasRunQuickAsksIssueID(t *testing.T) {
	m := extrasModel(t, SettingsExtraFuncs{
		QuickActions: func(ctx context.Context) ([]api.QuickAction, error) {
			return []api.QuickAction{{ID: "q1", Name: "Ship"}}, nil
		},
		RunQuick: func(ctx context.Context, issueID, qaID string) (api.Comment, error) {
			if issueID != "iss-9" {
				t.Errorf("issueID=%q", issueID)
			}
			return api.Comment{ID: "c1", Body: "ran"}, nil
		},
	})
	m.extras.tab = 1
	m = apply(m, m.extrasLoadCmd()())
	m2, _ := m.extrasKey("x")
	if m2.extras.form == nil || m2.extras.form.kind != "quick-run" {
		t.Fatalf("form=%+v", m2.extras.form)
	}
	for _, r := range "iss-9" {
		m2 = extrasKeyPress(m2, string(r))
	}
	m2, cmd := m2.extrasKey("enter")
	if cmd != nil {
		m2 = apply(m2, cmd())
	}
	if m2.notice != "Quick action ran: ran" {
		t.Fatalf("notice=%q", m2.notice)
	}
}
