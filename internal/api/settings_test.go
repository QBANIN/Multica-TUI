package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestSettingsEndpoints(t *testing.T) {
	var got []string
	var lastBody string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		lastBody = string(b)
		got = append(got, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == "GET" && r.URL.Path == "/api/me":
			_, _ = w.Write([]byte(`{"id":"u1","name":"Qba","email":"q@e","github_login":"qba"}`))
		case r.Method == "PATCH" && r.URL.Path == "/api/me":
			_, _ = w.Write([]byte(`{"id":"u1","name":"Qba2","email":"q@e"}`))
		case r.URL.Path == "/api/me/github/connect":
			_, _ = w.Write([]byte(`{"url":"https://gh/cb","configured":true}`))
		case r.Method == "DELETE" && r.URL.Path == "/api/me/github":
			_, _ = w.Write([]byte(`{"id":"u1","name":"Qba"}`))
		case r.URL.Path == "/api/me/deletion":
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/me/two-factor" && r.Method == "GET":
			_, _ = w.Write([]byte(`{"available":true,"enabled":false,"totp_enabled":false}`))
		case r.URL.Path == "/api/me/two-factor/totp/setup":
			_, _ = w.Write([]byte(`{"secret":"ABC","otpauth_url":"otpauth://x","expires_in":900}`))
		case r.URL.Path == "/api/me/two-factor/totp/confirm":
			_, _ = w.Write([]byte(`{"recovery_codes":["r1","r2"]}`))
		case r.URL.Path == "/api/me/two-factor/disable":
			_, _ = w.Write([]byte(`{"available":true,"enabled":false,"totp_enabled":false}`))
		case r.URL.Path == "/api/notification-preferences" && r.Method == "GET":
			_, _ = w.Write([]byte(`{"workspace_id":"ws-1","preferences":{"comments":"muted"}}`))
		case r.URL.Path == "/api/notification-preferences" && r.Method == "PATCH":
			_, _ = w.Write([]byte(`{"workspace_id":"ws-1","preferences":{"comments":"all"}}`))
		case r.URL.Path == "/api/labels" && r.Method == "GET":
			_, _ = w.Write([]byte(`{"labels":[{"id":"l1","name":"Bug","color":"#f00","usage_count":3}],"total":1}`))
		case r.URL.Path == "/api/labels" && r.Method == "POST":
			_, _ = w.Write([]byte(`{"id":"l2","name":"New","color":"#0f0"}`))
		case r.URL.Path == "/api/labels/l1" && r.Method == "PUT":
			_, _ = w.Write([]byte(`{"id":"l1","name":"Renamed","color":"#0f0"}`))
		case r.URL.Path == "/api/labels/l1" && r.Method == "DELETE":
			w.WriteHeader(http.StatusNoContent)
		case r.URL.Path == "/api/issue-statuses" && r.Method == "GET":
			_, _ = w.Write([]byte(`{"statuses":[{"id":"s1","key":"todo","name":"To do","category":"unstarted","is_system":true}]}`))
		case r.URL.Path == "/api/issue-statuses" && r.Method == "POST":
			_, _ = w.Write([]byte(`{"id":"s2","name":"Review","category":"started"}`))
		case r.URL.Path == "/api/issue-statuses/s1" && r.Method == "PATCH":
			_, _ = w.Write([]byte(`{"id":"s1","name":"To do","category":"unstarted"}`))
		case r.URL.Path == "/api/issue-statuses/s1" && r.Method == "DELETE":
			_, _ = w.Write([]byte(`{"id":"s1","name":"To do","archived_at":"2026-01-01T00:00:00Z"}`))
		case r.URL.Path == "/api/properties" && r.Method == "GET":
			_, _ = w.Write([]byte(`{"properties":[{"id":"p1","name":"Estimate","type":"number"}]}`))
		case r.URL.Path == "/api/properties" && r.Method == "POST":
			_, _ = w.Write([]byte(`{"id":"p2","name":"Effort","type":"number"}`))
		case r.URL.Path == "/api/properties/p1" && r.Method == "PATCH":
			_, _ = w.Write([]byte(`{"id":"p1","name":"Estimate","type":"number"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()
	if u, err := c.GetMe(ctx); err != nil || u.Name != "Qba" || u.GitHubLogin == nil || *u.GitHubLogin != "qba" {
		t.Fatalf("GetMe %+v %v", u, err)
	}
	if u, err := c.UpdateMe(ctx, UpdateMeRequest{Name: "Qba2", Timezone: "Europe/Warsaw"}); err != nil || u.Name != "Qba2" {
		t.Fatalf("UpdateMe %+v %v", u, err)
	}
	if r, err := c.MeGitHubConnectURL(ctx); err != nil || r.URL != "https://gh/cb" {
		t.Fatalf("GitHubConnectURL %+v %v", r, err)
	}
	if _, err := c.DisconnectGitHub(ctx); err != nil {
		t.Fatalf("DisconnectGitHub %v", err)
	}
	if err := c.DeleteAccount(ctx, "q@e", "123456", []string{"ws-1"}); err != nil {
		t.Fatalf("DeleteAccount %v", err)
	}
	if strings.Contains(lastBody, "123456") == false {
		t.Errorf("deletion body = %s", lastBody)
	}
	if s, err := c.GetTwoFactorStatus(ctx); err != nil || !s.Available || s.TotpEnabled {
		t.Fatalf("GetTwoFactorStatus %+v %v", s, err)
	}
	if s, err := c.SetupTotp(ctx, "111111"); err != nil || s.Secret != "ABC" {
		t.Fatalf("SetupTotp %+v %v", s, err)
	}
	if rc, err := c.ConfirmTotp(ctx, "222222"); err != nil || len(rc) != 2 {
		t.Fatalf("ConfirmTotp %v %v", rc, err)
	}
	if _, err := c.DisableTotp(ctx, "333333"); err != nil {
		t.Fatalf("DisableTotp %v", err)
	}
	if p, err := c.GetNotificationPreferences(ctx); err != nil || p.Preferences["comments"] != "muted" {
		t.Fatalf("GetNotificationPreferences %+v %v", p, err)
	}
	if p, err := c.UpdateNotificationPreferences(ctx, map[string]string{"comments": "all"}); err != nil || p.Preferences["comments"] != "all" {
		t.Fatalf("UpdateNotificationPreferences %+v %v", p, err)
	}
	ls, err := c.ListLabels(ctx, "issue")
	if err != nil || len(ls) != 1 || ls[0].Name != "Bug" {
		t.Fatalf("ListLabels %v %v", ls, err)
	}
	if l, err := c.CreateLabel(ctx, CreateLabelRequest{Name: "New", Color: "#0f0"}); err != nil || l.ID != "l2" {
		t.Fatalf("CreateLabel %+v %v", l, err)
	}
	if l, err := c.UpdateLabel(ctx, "l1", UpdateLabelRequest{Name: "Renamed", Color: "#0f0"}); err != nil || l.Name != "Renamed" {
		t.Fatalf("UpdateLabel %+v %v", l, err)
	}
	if err := c.DeleteLabel(ctx, "l1"); err != nil {
		t.Fatalf("DeleteLabel %v", err)
	}
	if ss, err := c.ListIssueStatuses(ctx, true); err != nil || len(ss) != 1 || !ss[0].IsSystem {
		t.Fatalf("ListIssueStatuses %v %v", ss, err)
	}
	if s, err := c.CreateIssueStatus(ctx, CreateIssueStatusRequest{Name: "Review", Category: "started", Color: "#000"}); err != nil || s.ID != "s2" {
		t.Fatalf("CreateIssueStatus %+v %v", s, err)
	}
	if _, err := c.UpdateIssueStatus(ctx, "s1", UpdateIssueStatusRequest{Name: "To do"}); err != nil {
		t.Fatalf("UpdateIssueStatus %v", err)
	}
	if _, err := c.ArchiveIssueStatus(ctx, "s1"); err != nil {
		t.Fatalf("ArchiveIssueStatus %v", err)
	}
	if ps, err := c.ListProperties(ctx, false); err != nil || len(ps) != 1 || ps[0].Type != "number" {
		t.Fatalf("ListProperties %v %v", ps, err)
	}
	if p, err := c.CreateProperty(ctx, CreatePropertyRequest{Name: "Effort", Type: "number"}); err != nil || p.ID != "p2" {
		t.Fatalf("CreateProperty %+v %v", p, err)
	}
	if _, err := c.UpdateProperty(ctx, "p1", UpdatePropertyRequest{Name: "Estimate"}); err != nil {
		t.Fatalf("UpdateProperty %v", err)
	}
	joined := strings.Join(got, "\n")
	for _, want := range []string{"/api/me", "/api/labels?resource_type=issue", "/api/issue-statuses?include_archived=true", "/api/properties?include_usage=false"} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing request %q in %s", want, joined)
		}
	}
}
