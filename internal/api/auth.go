package api

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"runtime"
	"strings"
)

// Unauthenticated auth endpoints (upstream server/cmd/server/router.go):
// POST /auth/send-code, POST /auth/verify-code, POST /auth/google,
// POST /auth/two-factor, POST /auth/passkey/{begin,finish} and
// POST /auth/two-factor/passkey. A first factor (email code or Google)
// answers 403 {"code":"two_factor_required","challenge":…,"methods":[…]}
// instead of a token when the account has two-step verification on; the
// challenge (5 min) then gates POST /auth/two-factor. Passkeys need a
// WebAuthn ceremony in a browser; the TUI drives begin/finish and pastes
// the browser's credential JSON, mirroring the upstream web client.

func authClient(baseURL string) *Client {
	timeout, err := TimeoutFromEnv(os.Getenv)
	if err != nil {
		timeout = DefaultTimeout
	}
	return &Client{
		BaseURL:    strings.TrimRight(baseURL, "/"),
		HTTPClient: &http.Client{Timeout: timeout},
	}
}

// LoginResponse is the session returned by every successful sign-in.
type LoginResponse struct {
	Token string `json:"token"`
	User  struct {
		ID string `json:"id"`
	} `json:"user"`
}

// TwoFactorChallenge is the 403 body a first factor returns when a
// second factor is required. Methods are "passkey", "totp" and/or
// "recovery_code" (upstream two_factor.go signInMethods).
type TwoFactorChallenge struct {
	Challenge string   `json:"challenge"`
	Methods   []string `json:"methods"`
	ExpiresIn int      `json:"expires_in"`
}

// ParseTwoFactorChallenge extracts the challenge from a 403
// two_factor_required APIError; nil for anything else.
func ParseTwoFactorChallenge(err error) *TwoFactorChallenge {
	var ae *APIError
	if !errors.As(err, &ae) || ae.StatusCode != http.StatusForbidden {
		return nil
	}
	var body struct {
		Code string `json:"code"`
		TwoFactorChallenge
	}
	if json.Unmarshal([]byte(ae.Body), &body) != nil || body.Code != "two_factor_required" || body.Challenge == "" {
		return nil
	}
	if len(body.Methods) == 0 {
		body.Methods = []string{"recovery_code"}
	}
	return &body.TwoFactorChallenge
}

// ServerConfig is the unauthenticated subset of GET /api/config
// (upstream handler/config.go) the sign-in screen needs.
type ServerConfig struct {
	GoogleClientID         string `json:"google_client_id,omitempty"`
	PasskeySignInAvailable bool   `json:"passkey_sign_in_available,omitempty"`
}

// ServerConfig fetches GET /api/config.
func FetchServerConfig(ctx context.Context, baseURL string) (ServerConfig, error) {
	var cfg ServerConfig
	err := authClient(baseURL).GetJSON(ctx, "/api/config", &cfg)
	return cfg, err
}

// SendCode asks the server to email a login code to email.
func SendCode(ctx context.Context, baseURL, email string) error {
	return authClient(baseURL).PostJSON(ctx, "/auth/send-code", map[string]string{"email": email}, nil)
}

func verifyCode(ctx context.Context, baseURL, email, code string) (string, *TwoFactorChallenge, error) {
	var resp LoginResponse
	if err := authClient(baseURL).PostJSON(ctx, "/auth/verify-code", map[string]string{"email": email, "code": code}, &resp); err != nil {
		if chal := ParseTwoFactorChallenge(err); chal != nil {
			return "", chal, nil
		}
		return "", nil, err
	}
	if resp.Token == "" {
		return "", nil, fmt.Errorf("multica: %s: two-step verification required", strings.TrimRight(baseURL, "/"))
	}
	return resp.Token, nil, nil
}

// VerifyCodeChallenge exchanges email+code for a token, or returns the
// two-factor challenge when one is required.
func VerifyCodeChallenge(ctx context.Context, baseURL, email, code string) (string, *TwoFactorChallenge, error) {
	return verifyCode(ctx, baseURL, email, code)
}

// VerifyCode exchanges email+code for an API token. A 2xx response
// without a token means two-step verification is required.
func VerifyCode(ctx context.Context, baseURL, email, code string) (string, error) {
	tok, chal, err := verifyCode(ctx, baseURL, email, code)
	if chal != nil {
		return "", fmt.Errorf("multica: %s: two-step verification required", strings.TrimRight(baseURL, "/"))
	}
	return tok, err
}

// GoogleLogin exchanges a Google authorization code for a token, or
// returns the two-factor challenge when one is required.
func GoogleLogin(ctx context.Context, baseURL, code, redirectURI string) (string, *TwoFactorChallenge, error) {
	var resp LoginResponse
	body := map[string]string{"code": code}
	if redirectURI != "" {
		body["redirect_uri"] = redirectURI
	}
	if err := authClient(baseURL).PostJSON(ctx, "/auth/google", body, &resp); err != nil {
		if chal := ParseTwoFactorChallenge(err); chal != nil {
			return "", chal, nil
		}
		return "", nil, err
	}
	if resp.Token == "" {
		return "", nil, fmt.Errorf("multica: %s: google login returned no token", strings.TrimRight(baseURL, "/"))
	}
	return resp.Token, nil, nil
}

// CompleteTwoFactor exchanges a challenge plus a second factor (TOTP or
// recovery code via code, passkey via ceremony+credential JSON) for a
// token. method is "totp", "recovery_code" or "passkey".
func CompleteTwoFactor(ctx context.Context, baseURL, challenge, method, code string, ceremony string, credential json.RawMessage) (string, error) {
	body := map[string]any{"challenge": challenge, "method": method}
	if code != "" {
		body["code"] = code
	}
	if ceremony != "" {
		body["ceremony"] = ceremony
	}
	if len(credential) > 0 {
		body["credential"] = json.RawMessage(credential)
	}
	var resp LoginResponse
	if err := authClient(baseURL).PostJSON(ctx, "/auth/two-factor", body, &resp); err != nil {
		return "", err
	}
	if resp.Token == "" {
		return "", fmt.Errorf("multica: %s: two-factor login returned no token", strings.TrimRight(baseURL, "/"))
	}
	return resp.Token, nil
}

// PasskeyCeremony is a WebAuthn ceremony start: Options goes to the
// browser's navigator.credentials call, Ceremony goes back with its answer.
type PasskeyCeremony struct {
	Ceremony  string          `json:"ceremony"`
	Options   json.RawMessage `json:"options"`
	ExpiresIn int             `json:"expires_in"`
}

// BeginPasskeySignIn starts a direct (no first factor) passkey sign-in.
func BeginPasskeySignIn(ctx context.Context, baseURL string) (PasskeyCeremony, error) {
	var c PasskeyCeremony
	err := authClient(baseURL).PostJSON(ctx, "/auth/passkey/begin", nil, &c)
	return c, err
}

// CompletePasskeySignIn finishes a direct passkey sign-in.
func CompletePasskeySignIn(ctx context.Context, baseURL, ceremony string, credential json.RawMessage) (string, error) {
	var resp LoginResponse
	if err := authClient(baseURL).PostJSON(ctx, "/auth/passkey/finish", map[string]any{"ceremony": ceremony, "credential": json.RawMessage(credential)}, &resp); err != nil {
		return "", err
	}
	if resp.Token == "" {
		return "", fmt.Errorf("multica: %s: passkey login returned no token", strings.TrimRight(baseURL, "/"))
	}
	return resp.Token, nil
}

// BeginTwoFactorPasskey starts a passkey ceremony for a pending
// two-factor challenge.
func BeginTwoFactorPasskey(ctx context.Context, baseURL, challenge string) (PasskeyCeremony, error) {
	var c PasskeyCeremony
	err := authClient(baseURL).PostJSON(ctx, "/auth/two-factor/passkey", map[string]string{"challenge": challenge}, &c)
	return c, err
}

// GoogleAuthURL builds the accounts.google.com authorization URL for a
// loopback redirect_uri (response_type=code, openid/email/profile).
func GoogleAuthURL(clientID, redirectURI, state string) string {
	q := url.Values{
		"client_id":     {clientID},
		"redirect_uri":  {redirectURI},
		"response_type": {"code"},
		"scope":         {"openid email profile"},
		"state":         {state},
		"access_type":   {"online"},
	}
	return "https://accounts.google.com/o/oauth2/v2/auth?" + q.Encode()
}

// OpenURLFunc opens a URL in the system browser.
type OpenURLFunc func(url string) error

// DefaultOpenURL opens url with the OS default browser opener.
func DefaultOpenURL(u string) error {
	var cmd string
	var args []string
	switch runtime.GOOS {
	case "darwin":
		cmd, args = "open", []string{u}
	case "windows":
		cmd, args = "rundll32", []string{"url.dll,FileProtocolHandler", u}
	default:
		cmd, args = "xdg-open", []string{u}
	}
	if err := exec.Command(cmd, args...).Start(); err != nil {
		return fmt.Errorf("open browser %q: %w", cmd, err)
	}
	return nil
}

func randomState() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf("%x", b[:]), nil
}

// GoogleLoginFlow listens on a loopback port, opens the Google consent
// page and exchanges the returned code for a token (or a two-factor
// challenge). open is injectable for tests; ctx bounds the wait.
func GoogleLoginFlow(ctx context.Context, baseURL, clientID string, open OpenURLFunc) (string, *TwoFactorChallenge, error) {
	if open == nil {
		open = DefaultOpenURL
	}
	state, err := randomState()
	if err != nil {
		return "", nil, err
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, fmt.Errorf("google login listener: %w", err)
	}
	defer ln.Close()
	redirectURI := "http://" + ln.Addr().String() + "/callback"
	type result struct{ code, err string }
	ch := make(chan result, 1)
	send := func(res result) { // browser refresh must not block the handler
		select {
		case ch <- res:
		default:
		}
	}
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("state") != state {
			http.Error(w, "bad state", http.StatusBadRequest)
			return
		}
		if q.Get("error") != "" {
			send(result{err: q.Get("error")})
		} else if q.Get("code") == "" {
			http.Error(w, "no code", http.StatusBadRequest)
			return
		} else {
			send(result{code: q.Get("code")})
		}
		w.Header().Set("Content-Type", "text/html")
		fmt.Fprint(w, "<h1>Signed in</h1><p>Return to the terminal.</p>")
	})}
	go srv.Serve(ln) //nolint:errcheck // closed by defer
	if err := open(GoogleAuthURL(clientID, redirectURI, state)); err != nil {
		_ = srv.Shutdown(ctx)
		return "", nil, err
	}
	select {
	case <-ctx.Done():
		_ = srv.Shutdown(context.Background())
		return "", nil, ctx.Err()
	case res := <-ch:
		_ = srv.Shutdown(context.Background())
		if res.err != "" {
			return "", nil, fmt.Errorf("google login: %s", res.err)
		}
		return GoogleLogin(ctx, baseURL, res.code, redirectURI)
	}
}
