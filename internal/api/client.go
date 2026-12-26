// Package api is a lightweight HTTP client for the Multica server API,
// built on the standard library only. It mirrors the request contract of
// the upstream `multica` CLI: Bearer auth, workspace header, and
// client-identifying headers on every request.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/QBANIN/multicatui/internal/config"
	"github.com/QBANIN/multicatui/internal/version"
)

// DefaultTimeout is the per-request timeout when MULTICA_HTTP_TIMEOUT is
// unset.
const DefaultTimeout = 30 * time.Second

// TaskTokenPrefix marks agent task-scoped tokens (mat_…); a 401 on one
// means the task ended, not that the member's login expired.
const TaskTokenPrefix = "mat_"

// HTTPClient is the subset of *http.Client the Client needs, so tests can
// inject a stub instead of an httptest server.
type HTTPClient interface {
	Do(*http.Request) (*http.Response, error)
}

// Client talks to one Multica server. Construct with New; it is safe for
// concurrent use (each request builds its own http.Request).
type Client struct {
	BaseURL     string
	WorkspaceID string
	Token       string
	HTTPClient  HTTPClient
}

// Option customizes a Client built by New.
type Option func(*Client)

// WithHTTPClient overrides the underlying HTTP client (default *http.Client).
func WithHTTPClient(h HTTPClient) Option {
	return func(c *Client) {
		if h != nil {
			c.HTTPClient = h
		}
	}
}

// WithTimeout sets the per-request timeout on a *http.Client. It is ignored
// when WithHTTPClient supplies a non-*http.Client.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) {
		if hc, ok := c.HTTPClient.(*http.Client); ok && d > 0 {
			cp := *hc // copy so a shared *http.Client is not mutated in place
			cp.Timeout = d
			c.HTTPClient = &cp
		}
	}
}

// TimeoutFromEnv reads MULTICA_HTTP_TIMEOUT via getenv. Unset or empty
// returns DefaultTimeout. A duration string ("30s", "500ms") is preferred;
// a bare number is read as seconds, matching upstream behaviour.
func TimeoutFromEnv(getenv func(string) string) (time.Duration, error) {
	raw := strings.TrimSpace(getenv(config.EnvHTTPTimeout))
	if raw == "" {
		return DefaultTimeout, nil
	}
	if d, err := time.ParseDuration(raw); err == nil {
		if d <= 0 {
			return 0, fmt.Errorf("%s: timeout must be positive, got %q", config.EnvHTTPTimeout, raw)
		}
		return d, nil
	}
	if secs, err := strconv.Atoi(raw); err == nil {
		if secs <= 0 {
			return 0, fmt.Errorf("%s: timeout must be positive, got %q", config.EnvHTTPTimeout, raw)
		}
		return time.Duration(secs) * time.Second, nil
	}
	return 0, fmt.Errorf("%s: invalid duration %q (want e.g. 30s)", config.EnvHTTPTimeout, raw)
}

// New validates cfg and builds a Client. The timeout comes from
// MULTICA_HTTP_TIMEOUT; options are applied afterwards and win.
func New(cfg config.Config, opts ...Option) (*Client, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	timeout, err := TimeoutFromEnv(os.Getenv)
	if err != nil {
		return nil, err
	}
	c := &Client{
		BaseURL:     strings.TrimRight(cfg.ServerURL, "/"),
		WorkspaceID: cfg.WorkspaceID,
		Token:       cfg.Token,
		HTTPClient:  &http.Client{Timeout: timeout},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c, nil
}

// APIError is a decoded non-2xx response. Use errors.As to extract it and
// the Is* helpers to test for the common statuses.
type APIError struct {
	StatusCode int
	Message    string
	Body       string
	// IsTaskToken reports whether the request used a mat_ task token.
	IsTaskToken bool
}

func (e *APIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("multica: %d: %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("multica: %d", e.StatusCode)
}

// IsUnauthorized reports whether err is a 401 APIError.
func IsUnauthorized(err error) bool { return statusIs(err, http.StatusUnauthorized) }

// IsNotFound reports whether err is a 404 APIError.
func IsNotFound(err error) bool { return statusIs(err, http.StatusNotFound) }

// IsConflict reports whether err is a 409 APIError.
func IsConflict(err error) bool { return statusIs(err, http.StatusConflict) }

func statusIs(err error, code int) bool {
	var ae *APIError
	return errors.As(err, &ae) && ae.StatusCode == code
}

// GetJSON issues GET path and decodes a 2xx JSON body into out (nil out
// discards the body). A non-2xx response decodes into an *APIError.
func (c *Client) GetJSON(ctx context.Context, path string, out any) error {
	return c.do(ctx, http.MethodGet, path, nil, out)
}

// GetJSONWithHeader is GetJSON plus extra request headers (upstream
// listMembers sends X-Client-Capabilities: workspace-guests-v1).
func (c *Client) GetJSONWithHeader(ctx context.Context, path string, header map[string]string, out any) error {
	return c.doH(ctx, http.MethodGet, path, nil, out, header)
}

// PostJSON issues POST path with body encoded as JSON and decodes the 2xx
// response into out.
func (c *Client) PostJSON(ctx context.Context, path string, body, out any) error {
	return c.do(ctx, http.MethodPost, path, body, out)
}

// PostJSONHeader is PostJSON plus extra request headers (e.g. Idempotency-Key).
func (c *Client) PostJSONHeader(ctx context.Context, path string, body, out any, headers map[string]string) error {
	return c.doH(ctx, http.MethodPost, path, body, out, headers)
}

// PatchJSON issues PATCH path with body encoded as JSON and decodes the 2xx
// response into out.
func (c *Client) PatchJSON(ctx context.Context, path string, body, out any) error {
	return c.do(ctx, http.MethodPatch, path, body, out)
}

// PutJSON issues PUT path (upstream issue update) and decodes the 2xx
// response into out.
func (c *Client) PutJSON(ctx context.Context, path string, body, out any) error {
	return c.do(ctx, http.MethodPut, path, body, out)
}

// DeleteJSON issues DELETE path and decodes a 2xx JSON body into out.
// DeleteJSON issues DELETE path and decodes a 2xx JSON body into out.
func (c *Client) DeleteJSON(ctx context.Context, path string, out any) error {
	return c.do(ctx, http.MethodDelete, path, nil, out)
}

// DeleteWithBodyJSON issues DELETE path with a JSON body (upstream
// removeSquadMember) and decodes a 2xx JSON body into out.
func (c *Client) DeleteWithBodyJSON(ctx context.Context, path string, body, out any) error {
	return c.do(ctx, http.MethodDelete, path, body, out)
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	return c.doH(ctx, method, path, body, out, nil)
}

func (c *Client) doH(ctx context.Context, method, path string, body, out any, header map[string]string) error {
	if !strings.HasPrefix(path, "/") {
		return fmt.Errorf("api path %q must start with /", path)
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode request body: %w", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, reader)
	if err != nil {
		return fmt.Errorf("build request %s %s: %w", method, path, err)
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	}
	if c.WorkspaceID != "" {
		req.Header.Set("X-Workspace-ID", c.WorkspaceID)
	}
	for k, v := range header {
		req.Header.Set(k, v)
	}
	req.Header.Set("X-Client-Version", version.Version)
	req.Header.Set("X-Client-Platform", "cli")
	req.Header.Set("X-Client-OS", runtime.GOOS)

	resp, err := c.HTTPClient.Do(req)
	if err != nil {
		return fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response %s %s: %w", method, path, err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &APIError{
			StatusCode:  resp.StatusCode,
			Message:     decodeErrorMessage(raw),
			Body:        string(raw),
			IsTaskToken: strings.HasPrefix(c.Token, TaskTokenPrefix),
		}
	}
	if out == nil || len(bytes.TrimSpace(raw)) == 0 || resp.StatusCode == http.StatusNoContent {
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode %s %s response: %w", method, path, err)
	}
	return nil
}

// decodeErrorMessage extracts a human message from a JSON error body,
// trying {"error": …} then {"message": …}, falling back to the raw text.
func decodeErrorMessage(raw []byte) string {
	var payload struct {
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	if err := json.Unmarshal(raw, &payload); err == nil {
		if payload.Error != "" {
			return payload.Error
		}
		if payload.Message != "" {
			return payload.Message
		}
	}
	return strings.TrimSpace(string(raw))
}
