package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
)

// Auth/misc endpoints verified against upstream packages/core/api/client.ts
// (multica-ai/multica): logout:1747, issueCliToken:1751, refreshSession:1781,
// createWorkspaceSubscriptionCheckout:3570, authorizeMcpOAuth:5399,
// redeem*BindingToken:7308/7596/7708/7817/7890, markOnboardingComplete:1836,
// googleLogin:1675.

// Logout ends the server session (POST /auth/logout, bearer).
func (c *Client) Logout(ctx context.Context) error {
	return c.PostJSON(ctx, "/auth/logout", nil, nil)
}

// RefreshSession asks the server to renew the session if due
// (POST /api/auth/refresh). Token is empty when nothing was renewed.
type RefreshSessionResponse struct {
	Token               string `json:"token"`
	ExpiresAt           string `json:"expires_at"`
	Renewed             bool   `json:"renewed"`
	CheckAgainInSeconds int    `json:"check_again_in_seconds"`
}

func (c *Client) RefreshSession(ctx context.Context) (RefreshSessionResponse, error) {
	var out RefreshSessionResponse
	err := c.PostJSON(ctx, "/api/auth/refresh", nil, &out)
	return out, err
}

// IssueCliToken mints a CLI token (POST /api/cli-token).
func (c *Client) IssueCliToken(ctx context.Context) (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	if err := c.PostJSON(ctx, "/api/cli-token", nil, &out); err != nil {
		return "", err
	}
	return out.Token, nil
}

// PKCEChallenge generates a verifier/challenge pair (S256) for CLI login.
func PKCEChallenge() (verifier, challenge string, err error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", "", fmt.Errorf("pkce verifier: %w", err)
	}
	verifier = base64.RawURLEncoding.EncodeToString(b[:])
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

// CreateCliLoginCode mints the one-time code `multica login --remote` asks
// the user to paste, bound to a PKCE challenge (POST /api/cli-login-code).
func (c *Client) CreateCliLoginCode(ctx context.Context, codeChallenge string) (code string, expiresIn int, err error) {
	var out struct {
		Code      string `json:"code"`
		ExpiresIn int    `json:"expires_in"`
	}
	err = c.PostJSON(ctx, "/api/cli-login-code", map[string]string{"code_challenge": codeChallenge}, &out)
	return out.Code, out.ExpiresIn, err
}

// GoogleLogin exchanges a Google OAuth code for a session token
// (POST /auth/google). redirectURI must be the /auth/callback URL.
func (c *Client) GoogleLogin(ctx context.Context, code, redirectURI string) (string, error) {
	var out struct {
		Token string `json:"token"`
	}
	err := c.PostJSON(ctx, "/auth/google", map[string]string{"code": code, "redirect_uri": redirectURI}, &out)
	return out.Token, err
}

// OAuthCallback is the parsed /auth/callback query.
type OAuthCallback struct {
	Code, State, Error string
}

// ParseOAuthCallback extracts code/state/error from a callback URL (or a
// bare query string). An error param wins; code is required otherwise.
func ParseOAuthCallback(raw string) (OAuthCallback, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return OAuthCallback{}, fmt.Errorf("callback URL is empty")
	}
	var q url.Values
	if strings.Contains(raw, "?") {
		u, err := url.Parse(raw)
		if err != nil {
			return OAuthCallback{}, fmt.Errorf("parse callback URL: %w", err)
		}
		q = u.Query()
	} else if strings.Contains(raw, "=") {
		v, err := url.ParseQuery(raw)
		if err != nil {
			return OAuthCallback{}, fmt.Errorf("parse callback query: %w", err)
		}
		q = v
	} else {
		return OAuthCallback{Code: raw}, nil // bare code pasted by hand
	}
	out := OAuthCallback{Code: q.Get("code"), State: q.Get("state"), Error: q.Get("error")}
	if out.Error != "" {
		return out, fmt.Errorf("OAuth callback error: %s", out.Error)
	}
	if out.Code == "" {
		return out, fmt.Errorf("OAuth callback has no code")
	}
	return out, nil
}

// MarkOnboardingComplete finishes onboarding (POST /api/me/onboarding/complete),
// returning the updated user (onboarded_at set).
type User struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Email       string  `json:"email"`
	AvatarURL   *string `json:"avatar_url"`
	OnboardedAt *string `json:"onboarded_at"`
}

func (c *Client) MarkOnboardingComplete(ctx context.Context, workspaceID string) (User, error) {
	var body map[string]string
	if workspaceID != "" {
		body = map[string]string{"workspace_id": workspaceID}
	}
	var out User
	err := c.PostJSON(ctx, "/api/me/onboarding/complete", body, &out)
	return out, err
}

// GetMe loads the current user (GET /api/me).
func (c *Client) GetMe(ctx context.Context) (User, error) {
	var out User
	err := c.GetJSON(ctx, "/api/me", &out)
	return out, err
}

// AuthorizeMcpOAuth authorizes an MCP OAuth client (POST /api/oauth/mcp/authorize).
type AuthorizeMcpOAuthRequest struct {
	ClientID            string `json:"client_id"`
	RedirectURI         string `json:"redirect_uri"`
	CodeChallenge       string `json:"code_challenge"`
	CodeChallengeMethod string `json:"code_challenge_method"`
	State               string `json:"state,omitempty"`
	WorkspaceID         string `json:"workspace_id"`
	Access              string `json:"access"` // "rw" | "ro"
	Resource            string `json:"resource,omitempty"`
}

type AuthorizeMcpOAuthResponse struct {
	RedirectTo string `json:"redirect_to"`
}

func (c *Client) AuthorizeMcpOAuth(ctx context.Context, req AuthorizeMcpOAuthRequest) (AuthorizeMcpOAuthResponse, error) {
	if req.Access != "rw" && req.Access != "ro" {
		return AuthorizeMcpOAuthResponse{}, fmt.Errorf("access must be \"rw\" or \"ro\", got %q", req.Access)
	}
	if req.CodeChallengeMethod == "" {
		req.CodeChallengeMethod = "S256"
	}
	var out AuthorizeMcpOAuthResponse
	err := c.PostJSON(ctx, "/api/oauth/mcp/authorize", req, &out)
	return out, err
}

// ListMcpOAuthGrants lists MCP OAuth grants (GET /api/oauth/mcp/grants).
type McpOAuthGrant struct {
	ID        string `json:"id"`
	ClientID  string `json:"client_id"`
	Access    string `json:"access"`
	CreatedAt string `json:"created_at"`
}

func (c *Client) ListMcpOAuthGrants(ctx context.Context) ([]McpOAuthGrant, error) {
	var out []McpOAuthGrant // upstream: bare JSON array
	return out, c.GetJSON(ctx, "/api/oauth/mcp/grants", &out)
}

// RevokeMcpOAuthGrant deletes a grant (DELETE /api/oauth/mcp/grants/{id}).
func (c *Client) RevokeMcpOAuthGrant(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/oauth/mcp/grants/"+url.PathEscape(id), nil)
}

// CreateWorkspaceSubscriptionCheckout starts a Stripe checkout
// (POST /api/cloud-subscriptions/checkout-sessions) and returns its URL.
type SubscriptionCheckoutRequest struct {
	Plan           string `json:"plan"`
	Interval       string `json:"interval"`
	IdempotencyKey string `json:"idempotency_key"`
	TriggerSource  string `json:"trigger_source,omitempty"`
}

type SubscriptionCheckoutResponse struct {
	RequestID string `json:"request_id"`
	SessionID string `json:"session_id"`
	URL       string `json:"url"`
}

func (c *Client) CreateWorkspaceSubscriptionCheckout(ctx context.Context, req SubscriptionCheckoutRequest) (SubscriptionCheckoutResponse, error) {
	if req.IdempotencyKey == "" {
		var b [16]byte
		if _, err := rand.Read(b[:]); err != nil {
			return SubscriptionCheckoutResponse{}, fmt.Errorf("idempotency key: %w", err)
		}
		req.IdempotencyKey = hex.EncodeToString(b[:])
	}
	var out SubscriptionCheckoutResponse
	err := c.PostJSONHeader(ctx, "/api/cloud-subscriptions/checkout-sessions", req, &out, map[string]string{"Idempotency-Key": req.IdempotencyKey})
	return out, err
}

// BindingProviders are the redeemable external bindings (row #13).
var BindingProviders = []string{"slack", "lark", "dingtalk", "wecom", "telegram"}

// RedeemBinding redeems a binding token (POST /api/{provider}/binding/redeem).
// Returns the provider-specific user id (e.g. slack_user_id) if present.
func (c *Client) RedeemBinding(ctx context.Context, provider, token string) (map[string]string, error) {
	ok := false
	for _, p := range BindingProviders {
		if p == provider {
			ok = true
		}
	}
	if !ok {
		return nil, fmt.Errorf("unknown binding provider %q (want one of %v)", provider, BindingProviders)
	}
	var out map[string]string
	err := c.PostJSON(ctx, "/api/"+provider+"/binding/redeem", map[string]string{"token": token}, &out)
	if err != nil {
		return nil, err
	}
	return out, nil
}
