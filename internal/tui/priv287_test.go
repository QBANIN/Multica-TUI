package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestPriv287LocaleIsSelectableList(t *testing.T) {
	var saved api.UpdateMeRequest
	m := settingsModel(t)
	m.stUpdateMe = func(_ context.Context, req api.UpdateMeRequest) (api.User, error) {
		saved = req
		return api.User{ID: "u1", Name: req.Name, Email: "q@e"}, nil
	}
	m = wsGo(t, m, "e")
	for i := 0; i < 3; i++ { // focus field 3 = Language
		m = wsGo(t, m, "tab")
	}
	if m.settingsFormFocus != 3 {
		t.Fatalf("focus=%d", m.settingsFormFocus)
	}
	m = wsGo(t, m, "x") // typing ignored on locale
	if m.settingsLanguage.Value() != "" {
		t.Fatalf("typing changed locale to %q", m.settingsLanguage.Value())
	}
	m = wsGo(t, m, "right")
	if m.settingsLanguage.Value() != "en" {
		t.Fatalf("right from empty = %q", m.settingsLanguage.Value())
	}
	m = wsGo(t, m, "right")
	if m.settingsLanguage.Value() != "zh-Hans" {
		t.Fatalf("right = %q", m.settingsLanguage.Value())
	}
	m = wsGo(t, m, "left")
	if m.settingsLanguage.Value() != "en" {
		t.Fatalf("left = %q", m.settingsLanguage.Value())
	}
	m = wsGo(t, m, "ctrl+s")
	if saved.Language != "en" {
		t.Fatalf("saved language = %q", saved.Language)
	}
}

func TestPriv287ApiKeysSeparateFromTokens(t *testing.T) {
	var created api.CreatePersonalAccessTokenRequest
	var revoked string
	m := seExtrasModel(t, SettingsExtraFuncs{
		Tokens: func(context.Context) ([]api.PersonalAccessToken, error) {
			return []api.PersonalAccessToken{
				{ID: "t1", Name: "Personal", Prefix: "mul_", Scopes: []string{"full"}},
				{ID: "k1", Name: "MCP key", Prefix: "mul_", Scopes: []string{"mcp:read"}},
			}, nil
		},
		ApiKeys: func(context.Context) ([]api.PersonalAccessToken, error) {
			return []api.PersonalAccessToken{{ID: "k1", Name: "MCP key", Prefix: "mul_", Scopes: []string{"mcp:read"}}}, nil
		},
		CreateApiKey: func(_ context.Context, req api.CreatePersonalAccessTokenRequest) (api.PersonalAccessToken, error) {
			created = req
			return api.PersonalAccessToken{ID: "k2", Name: req.Name, Token: "secret"}, nil
		},
		RevokeApiKey: func(_ context.Context, id string) error { revoked = id; return nil },
	})
	// Tokens tab (index 3): only the personal token.
	for i := 0; i < 3; i++ {
		m = extrasKeyPress(m, "l")
	}
	if m.extras.tab != 3 || len(m.extrasRows()) != 1 || m.extrasRows()[0].id != "t1" {
		t.Fatalf("tokens tab rows=%+v", m.extrasRows())
	}
	// API keys tab (index 6).
	for m.extras.tab < 6 {
		m = extrasKeyPress(m, "l")
	}
	if m.extras.tab != 6 || len(m.extrasRows()) != 1 || m.extrasRows()[0].id != "k1" {
		t.Fatalf("api keys tab rows=%+v", m.extrasRows())
	}
	m = extrasKeyPress(m, "d")
	if revoked != "k1" {
		t.Fatalf("revoked=%q", revoked)
	}
	// Create an API key via n (form: name, scopes).
	m = extrasKeyPress(m, "n")
	if m.extras.form == nil || m.extras.form.kind != "apikey" {
		t.Fatalf("form=%+v", m.extras.form)
	}
	for _, r := range "mykey" {
		m = extrasKeyPress(m, string(r))
	}
	m = extrasKeyPress(m, "\t")
	m = extrasKeyPress(m, "\t") // submit on last field
	if created.Name != "mykey" || len(created.Scopes) != 2 || created.Scopes[0] != "mcp:read" {
		t.Fatalf("created=%+v", created)
	}
}

func TestPriv287DeveloperAccessJumps(t *testing.T) {
	m := seExtrasModel(t, SettingsExtraFuncs{
		Grants: func(context.Context) ([]api.McpOAuthGrant, error) {
			return []api.McpOAuthGrant{{ID: "g1", ClientID: "c1"}}, nil
		},
		McpLogs: func(context.Context) ([]api.McpCallLog, error) {
			return []api.McpCallLog{{ID: "l1", ClientName: "cli", Action: "read", Status: "ok"}}, nil
		},
		Tokens: func(context.Context) ([]api.PersonalAccessToken, error) {
			return []api.PersonalAccessToken{{ID: "t1", Name: "P", Scopes: []string{"full"}}}, nil
		},
		ApiKeys: func(context.Context) ([]api.PersonalAccessToken, error) {
			return []api.PersonalAccessToken{{ID: "k1", Name: "K", Scopes: []string{"mcp:read"}}}, nil
		},
	})
	for i := 0; i < 7; i++ {
		m = extrasKeyPress(m, "l")
	}
	if m.extras.tab != 7 || len(m.extrasRows()) != 4 {
		t.Fatalf("developer tab=%d rows=%+v", m.extras.tab, m.extrasRows())
	}
	if !strings.Contains(m.renderString(), "Developer access") {
		t.Fatalf("view missing developer header:\n%s", m.renderString())
	}
	// Enter on "API keys" row (last) jumps to tab 6.
	m = extrasKeyPress(m, "G")
	m = extrasKeyPress(m, "\r")
	if m.extras.tab != 6 {
		t.Fatalf("jump tab=%d", m.extras.tab)
	}
}

func priv287ProjModel(t *testing.T, update func(context.Context, string, api.UpdateProjectRequest) (api.Project, error), run func(context.Context, string) (api.ProjectCheckinStatus, error)) Model {
	t.Helper()
	m := wsModel(t, 120)
	proj := api.Project{ID: "p1", Title: "Alpha", Status: "planned", Priority: "high"}
	m = m.WithProjects(
		func(context.Context) ([]api.Project, error) { return []api.Project{proj}, nil },
		func(context.Context, string) (api.Project, error) { return proj, nil },
		func(_ context.Context, req api.CreateProjectRequest) (api.Project, error) { return api.Project{}, nil },
		update,
		func(context.Context, string) error { return nil },
		func(context.Context, string) (api.Project, error) { return proj, nil },
		func(context.Context, string) (api.Project, error) { return proj, nil },
		func(context.Context, string) ([]api.Issue, error) { return nil, nil },
		func(context.Context, string, string) (api.Issue, error) { return api.Issue{}, nil },
		nil, nil, nil, nil, nil, nil, nil, nil,
	)
	m = m.WithProjectExtras(
		func(context.Context) ([]api.WorkspaceMember, []api.Agent, error) {
			return []api.WorkspaceMember{{UserID: "u1", Name: "Ann"}},
				[]api.Agent{{ID: "a1", Name: "Bot"}}, nil
		},
		func(context.Context, string) (api.ProjectCheckinStatus, error) {
			return api.ProjectCheckinStatus{Status: "idle", NextAt: "2026-12-28T10:00:00Z"}, nil
		},
		run,
	)
	m = wsGo(t, m, "8")
	m = wsGo(t, m, "enter")
	if m.wsMode != wsProjectDetail {
		t.Fatalf("mode=%v", m.wsMode)
	}
	return m
}

func TestPriv287ProjectLeadPicker(t *testing.T) {
	var got api.UpdateProjectRequest
	m := priv287ProjModel(t, func(_ context.Context, _ string, req api.UpdateProjectRequest) (api.Project, error) {
		got = req
		return api.Project{ID: "p1", Title: "Alpha"}, nil
	}, nil)
	m = wsGo(t, m, "L")
	if m.wsMode != wsProjectLead || len(m.projLeadCands) != 2 {
		t.Fatalf("lead mode=%v cands=%+v", m.wsMode, m.projLeadCands)
	}
	m = wsGo(t, m, "down") // Ann (member)
	m = wsGo(t, m, "enter")
	if got.LeadType == nil || *got.LeadType != "member" || got.LeadID == nil || *got.LeadID != "u1" {
		t.Fatalf("lead req=%+v", got)
	}
	if !strings.Contains(m.renderString(), "Lead set to Ann") && m.wsNotice != "Lead set to Ann" {
		t.Fatalf("notice=%q view:\n%s", m.wsNotice, m.renderString())
	}
	// Clear via first row.
	m = wsGo(t, m, "L")
	m = wsGo(t, m, "enter")
	if !got.ClearLead {
		t.Fatalf("expected ClearLead, got %+v", got)
	}
}

func TestPriv287ProjectCheckin(t *testing.T) {
	var got api.UpdateProjectRequest
	ran := ""
	m := priv287ProjModel(t, func(_ context.Context, _ string, req api.UpdateProjectRequest) (api.Project, error) {
		got = req
		return api.Project{ID: "p1", Title: "Alpha"}, nil
	}, func(_ context.Context, id string) (api.ProjectCheckinStatus, error) {
		ran = id
		return api.ProjectCheckinStatus{Status: "reported", Manual: true}, nil
	})
	m = wsGo(t, m, "w")
	if m.wsMode != wsProjectCheckin {
		t.Fatalf("mode=%v", m.wsMode)
	}
	if !strings.Contains(m.renderString(), "idle") {
		t.Fatalf("checkin view:\n%s", m.renderString())
	}
	m = wsGo(t, m, " ") // toggle enabled
	if got.CheckinEnabled == nil || !*got.CheckinEnabled {
		t.Fatalf("toggle req=%+v", got)
	}
	m = wsGo(t, m, "w") // reopen (refresh returned to detail)
	m = wsGo(t, m, "I") // cycle interval
	if got.CheckinIntervalSeconds == nil || *got.CheckinIntervalSeconds != 86400 {
		t.Fatalf("interval req=%+v", got)
	}
	m = wsGo(t, m, "w")
	m = wsGo(t, m, "enter") // run now
	if ran != "p1" || m.wsNotice != "Check-in: reported" {
		t.Fatalf("ran=%q notice=%q", ran, m.wsNotice)
	}
	if m.projCheckin.Status != "reported" || !m.projCheckin.Manual || m.wsMode != wsProjectCheckin {
		t.Fatalf("run status not applied: %+v mode=%v", m.projCheckin, m.wsMode)
	}
}

var _ = keyMsg{}

func TestPriv287DeveloperNewDoesNotPanic(t *testing.T) {
	m := seExtrasModel(t, SettingsExtraFuncs{})
	for m.extras.tab < 7 {
		m = extrasKeyPress(m, "l")
	}
	m = extrasKeyPress(m, "n")
	if m.extras.form != nil {
		t.Fatalf("Developer n opened form %+v", m.extras.form)
	}
	m = extrasKeyPress(m, "x") // must not panic
	if m.extras.form != nil {
		t.Fatalf("form after x: %+v", m.extras.form)
	}
}

func TestPriv287CycleUnknownLeftGivesLast(t *testing.T) {
	if got := cycle(api.SupportedLocales, "", -1); got != "pt-BR" {
		t.Fatalf("left from empty = %q", got)
	}
	if got := cycle(api.SupportedLocales, "", 1); got != "en" {
		t.Fatalf("right from empty = %q", got)
	}
}
