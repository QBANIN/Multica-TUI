package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestAuthMiscEndpoints(t *testing.T) {
	var bodies []map[string]any
	var idemKey string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Idempotency-Key") != "" {
			idemKey = r.Header.Get("Idempotency-Key")
		}
		if r.Body != nil {
			var b map[string]any
			_ = json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&b)
			bodies = append(bodies, b)
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "POST /auth/logout":
		case "POST /api/auth/refresh":
			_, _ = w.Write([]byte(`{"token":"tok2","expires_at":"2027-01-01T00:00:00Z","renewed":true,"check_again_in_seconds":60}`))
		case "POST /api/cli-token":
			_, _ = w.Write([]byte(`{"token":"cli-1"}`))
		case "POST /api/cli-login-code":
			_, _ = w.Write([]byte(`{"code":"ABC123","expires_in":600}`))
		case "POST /auth/google":
			_, _ = w.Write([]byte(`{"token":"g-1","user":{"id":"u1"}}`))
		case "POST /api/me/onboarding/complete":
			_, _ = w.Write([]byte(`{"id":"u1","name":"A","email":"a@b.c","onboarded_at":"2026-12-26T00:00:00Z"}`))
		case "GET /api/me":
			_, _ = w.Write([]byte(`{"id":"u1","email":"a@b.c"}`))
		case "POST /api/oauth/mcp/authorize":
			_, _ = w.Write([]byte(`{"redirect_to":"https://mcp.example/authorize?code=mcp-1"}`))
		case "GET /api/oauth/mcp/grants":
			_, _ = w.Write([]byte(`[{"id":"g1","client_id":"c1","access":"rw"}]`))
		case "DELETE /api/oauth/mcp/grants/g1":
		case "POST /api/cloud-subscriptions/checkout-sessions":
			_, _ = w.Write([]byte(`{"request_id":"r1","session_id":"s1","url":"https://checkout/stripe"}`))
		case "POST /api/slack/binding/redeem", "POST /api/lark/binding/redeem", "POST /api/dingtalk/binding/redeem", "POST /api/wecom/binding/redeem", "POST /api/telegram/binding/redeem":
			_, _ = w.Write([]byte(`{"workspace_id":"ws-1","installation_id":"i1","slack_user_id":"U1"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()
	if err := c.Logout(ctx); err != nil {
		t.Fatal(err)
	}
	ref, err := c.RefreshSession(ctx)
	if err != nil || !ref.Renewed || ref.Token != "tok2" {
		t.Fatalf("RefreshSession = %+v %v", ref, err)
	}
	if tok, err := c.IssueCliToken(ctx); err != nil || tok != "cli-1" {
		t.Fatalf("IssueCliToken = %q %v", tok, err)
	}
	if _, ch, err := PKCEChallenge(); err != nil || ch == "" {
		t.Fatalf("PKCEChallenge %q %v", ch, err)
	} else if code, exp, err := c.CreateCliLoginCode(ctx, ch); err != nil || code != "ABC123" || exp != 600 {
		t.Fatalf("CreateCliLoginCode = %q %d %v", code, exp, err)
	}
	if tok, err := c.GoogleLogin(ctx, "code1", "https://api.multica.ai/auth/callback"); err != nil || tok != "g-1" {
		t.Fatalf("GoogleLogin = %q %v", tok, err)
	}
	if u, err := c.MarkOnboardingComplete(ctx, "ws-1"); err != nil || u.OnboardedAt == nil {
		t.Fatalf("MarkOnboardingComplete = %+v %v", u, err)
	}
	if _, err := c.GetMe(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := c.AuthorizeMcpOAuth(ctx, AuthorizeMcpOAuthRequest{ClientID: "c1", RedirectURI: "https://x/cb", CodeChallenge: "ch", WorkspaceID: "ws-1", Access: "rw"}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.AuthorizeMcpOAuth(ctx, AuthorizeMcpOAuthRequest{Access: "xx"}); err == nil {
		t.Error("bad access accepted")
	}
	grants, err := c.ListMcpOAuthGrants(ctx)
	if err != nil || len(grants) != 1 || grants[0].ID != "g1" {
		t.Fatalf("ListMcpOAuthGrants = %+v %v", grants, err)
	}
	if err := c.RevokeMcpOAuthGrant(ctx, "g1"); err != nil {
		t.Fatal(err)
	}
	co, err := c.CreateWorkspaceSubscriptionCheckoutRequest(ctx, SubscriptionCheckoutRequest{Plan: "pro", Interval: "monthly"})
	if err != nil || co.URL != "https://checkout/stripe" || co.SessionID != "s1" {
		t.Fatalf("checkout = %+v %v", co, err)
	}
	for _, p := range BindingProviders {
		if _, err := c.RedeemBinding(ctx, p, "btok"); err != nil {
			t.Fatalf("RedeemBinding(%s) %v", p, err)
		}
	}
	if _, err := c.RedeemBinding(ctx, "discord", "x"); err == nil {
		t.Error("unknown provider accepted")
	}
	if idemKey == "" {
		t.Error("checkout missing Idempotency-Key header")
	}
	// Bodies: cli-login-code carries challenge; google carries code+redirect_uri.
	if bodies[3]["code_challenge"] == "" || bodies[4]["code"] != "code1" || bodies[4]["redirect_uri"] == "" {
		t.Errorf("request bodies wrong: %+v", bodies)
	}
}

func TestParseOAuthCallback(t *testing.T) {
	cases := []struct {
		in      string
		wantErr bool
		code    string
	}{
		{"https://api.multica.ai/auth/callback?code=abc&state=s1", false, "abc"},
		{"code=abc&state=s1", false, "abc"},
		{"abc", false, "abc"},
		{"https://x/auth/callback?error=access_denied", true, ""},
		{"https://x/auth/callback?state=s1", true, ""},
		{"", true, ""},
	}
	for _, tc := range cases {
		got, err := ParseOAuthCallback(tc.in)
		if (err != nil) != tc.wantErr || got.Code != tc.code {
			t.Errorf("ParseOAuthCallback(%q) = %+v %v, want code=%q err=%v", tc.in, got, err, tc.code, tc.wantErr)
		}
	}
}
