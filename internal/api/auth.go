package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
)

// Unauthenticated auth endpoints (upstream server/cmd/server/router.go):
// POST /auth/send-code {email} and POST /auth/verify-code {email, code}
// returning {token}. Codes expire after 10 minutes; accounts with
// two-step verification enabled get a challenge instead of a token
// (reported here as a token-less error).

func authClient(baseURL string) *Client {
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		HTTPClient: &http.Client{Timeout: DefaultTimeout},
	}
}

// SendCode asks the server to email a login code to email.
func SendCode(ctx context.Context, baseURL, email string) error {
	return authClient(baseURL).PostJSON(ctx, "/auth/send-code", map[string]string{"email": email}, nil)
}

// VerifyCode exchanges email+code for an API token. A 2xx response
// without a token means two-step verification is required.
func VerifyCode(ctx context.Context, baseURL, email, code string) (string, error) {
	var resp struct {
		Token string `json:"token"`
	}
	if err := authClient(baseURL).PostJSON(ctx, "/auth/verify-code", map[string]string{"email": email, "code": code}, &resp); err != nil {
		return "", err
	}
	if resp.Token == "" {
		return "", fmt.Errorf("multica: %s: two-step verification required (not yet supported)", strings.TrimRight(baseURL, "/"))
	}
	return resp.Token, nil
}
