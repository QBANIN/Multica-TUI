package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/QBANIN/multicatui/internal/config"
)

type fakeResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func readBody(r *http.Request) ([]byte, error) { return io.ReadAll(r.Body) }

func newTestClient(t *testing.T, handler http.HandlerFunc, cfg config.Config) *Client {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	cfg.ServerURL = srv.URL
	c, err := New(cfg)
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	return c
}

func TestGetJSONHeadersAndDecode(t *testing.T) {
	var gotHeader http.Header
	var gotMethod, gotPath string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotHeader, gotMethod, gotPath = r.Header.Clone(), r.Method, r.URL.Path
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"iss-1","name":"Fix login"}`))
	}, config.Config{Token: "tok-123", WorkspaceID: "ws-1"})

	var out fakeResponse
	if err := c.GetJSON(context.Background(), "/api/issues/iss-1", &out); err != nil {
		t.Fatalf("GetJSON() error: %v", err)
	}
	if out.ID != "iss-1" || out.Name != "Fix login" {
		t.Errorf("decoded = %+v, want id iss-1", out)
	}
	if gotMethod != http.MethodGet || gotPath != "/api/issues/iss-1" {
		t.Errorf("request = %s %s, want GET /api/issues/iss-1", gotMethod, gotPath)
	}
	wantHeaders := map[string]string{
		"Authorization":     "Bearer tok-123",
		"X-Workspace-ID":    "ws-1",
		"X-Client-Platform": "cli",
		"Accept":            "application/json",
	}
	for k, want := range wantHeaders {
		if got := gotHeader.Get(k); got != want {
			t.Errorf("header %s = %q, want %q", k, got, want)
		}
	}
	if gotHeader.Get("X-Client-Version") == "" || gotHeader.Get("X-Client-OS") == "" {
		t.Errorf("client headers missing: version=%q os=%q", gotHeader.Get("X-Client-Version"), gotHeader.Get("X-Client-OS"))
	}
}

func TestWorkspaceHeaderOmittedWhenUnset(t *testing.T) {
	var gotHeader http.Header
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		gotHeader = r.Header.Clone()
		w.WriteHeader(http.StatusNoContent)
	}, config.Config{Token: "tok"})
	if err := c.DeleteJSON(context.Background(), "/api/issues/iss-1", nil); err != nil {
		t.Fatalf("DeleteJSON() error: %v", err)
	}
	if _, present := gotHeader["X-Workspace-Id"]; present {
		t.Errorf("X-Workspace-ID should be omitted when workspace unset, got %v", gotHeader)
	}
}

func TestPostJSONSendsBodyAndDecodes(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/json" {
			t.Errorf("request = %s ct=%q, want POST application/json", r.Method, r.Header.Get("Content-Type"))
		}
		raw, _ := io.ReadAll(r.Body)
		var in map[string]any
		if err := json.Unmarshal(raw, &in); err != nil || in["title"] != "New issue" {
			t.Errorf("body = %s, want title New issue", raw)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"iss-2","name":"New issue"}`))
	}, config.Config{Token: "tok"})
	var out fakeResponse
	if err := c.PostJSON(context.Background(), "/api/issues", map[string]any{"title": "New issue"}, &out); err != nil {
		t.Fatalf("PostJSON() error: %v", err)
	}
	if out.ID != "iss-2" {
		t.Errorf("decoded = %+v, want id iss-2", out)
	}
}

func TestErrorStatuses(t *testing.T) {
	tests := []struct {
		name       string
		status     int
		body       string
		isHelper   func(error) bool
		wantHelper bool
		wantMsg    string
		wantTask   bool
		token      string
	}{
		{name: "401 member token", status: 401, body: `{"error":"login expired"}`, isHelper: IsUnauthorized, wantHelper: true, wantMsg: "login expired", token: "member-tok"},
		{name: "401 task token", status: 401, body: `{"message":"task ended"}`, isHelper: IsUnauthorized, wantHelper: true, wantMsg: "task ended", wantTask: true, token: "mat_abc123"},
		{name: "404", status: 404, body: `{"error":"issue not found"}`, isHelper: IsNotFound, wantHelper: true, wantMsg: "issue not found", token: "tok"},
		{name: "409", status: 409, body: `{"error":"already exists"}`, isHelper: IsConflict, wantHelper: true, wantMsg: "already exists", token: "tok"},
		{name: "500 plain text", status: 500, body: `boom`, isHelper: func(error) bool { return false }, wantMsg: "boom", token: "tok"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			c := newTestClient(t, func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			}, config.Config{Token: tc.token})
			var out fakeResponse
			err := c.GetJSON(context.Background(), "/api/issues/x", &out)
			if err == nil {
				t.Fatal("GetJSON() = nil error, want APIError")
			}
			var ae *APIError
			if !errors.As(err, &ae) {
				t.Fatalf("err = %T %v, want *APIError", err, err)
			}
			if ae.StatusCode != tc.status || ae.Message != tc.wantMsg || ae.IsTaskToken != tc.wantTask {
				t.Errorf("APIError = %+v, want status=%d msg=%q task=%v", ae, tc.status, tc.wantMsg, tc.wantTask)
			}
			if tc.isHelper(err) != tc.wantHelper {
				t.Errorf("helper(%v) = %v, want %v", err, tc.isHelper(err), tc.wantHelper)
			}
			if !strings.Contains(err.Error(), tc.wantMsg) {
				t.Errorf("Error() = %q, want it to contain %q", err.Error(), tc.wantMsg)
			}
		})
	}
}

func TestTimeoutFromEnv(t *testing.T) {
	tests := []struct {
		name    string
		value   string
		want    time.Duration
		wantErr bool
	}{
		{name: "unset", value: "", want: DefaultTimeout},
		{name: "duration", value: "2s", want: 2 * time.Second},
		{name: "bare seconds", value: "45", want: 45 * time.Second},
		{name: "invalid", value: "soon", wantErr: true},
		{name: "zero", value: "0s", wantErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := TimeoutFromEnv(func(k string) string { return tc.value })
			if tc.wantErr {
				if err == nil {
					t.Fatalf("TimeoutFromEnv(%q) = %v, want error", tc.value, got)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Errorf("TimeoutFromEnv(%q) = %v, %v; want %v, nil", tc.value, got, err, tc.want)
			}
		})
	}
}

func TestRequestTimeoutViaEnv(t *testing.T) {
	t.Setenv(config.EnvHTTPTimeout, "50ms")
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
		w.WriteHeader(http.StatusOK)
	}, config.Config{Token: "tok"})
	var out fakeResponse
	err := c.GetJSON(context.Background(), "/api/slow", &out)
	if err == nil {
		t.Fatal("GetJSON() = nil, want timeout error")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want it to wrap context.DeadlineExceeded", err)
	}
}

func TestNewValidationAndTrailingSlash(t *testing.T) {
	if _, err := New(config.Config{}); err == nil || !strings.Contains(err.Error(), "server URL") {
		t.Errorf("New(empty) err = %v, want server URL error", err)
	}
	c, err := New(config.Config{ServerURL: "https://example.com/", Token: "tok"})
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	if c.BaseURL != "https://example.com" {
		t.Errorf("BaseURL = %q, want trailing slash trimmed", c.BaseURL)
	}
	if err := c.GetJSON(context.Background(), "api/no-slash", nil); err == nil {
		t.Error("GetJSON without leading slash = nil, want error")
	}
}

func TestPatchJSONMethod(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPatch {
			t.Errorf("method = %s, want PATCH", r.Method)
		}
		w.WriteHeader(http.StatusNoContent)
	}, config.Config{Token: "tok"})
	if err := c.PatchJSON(context.Background(), "/api/issues/x", map[string]any{"status": "done"}, nil); err != nil {
		t.Fatalf("PatchJSON() error: %v", err)
	}
}

func TestNewRejectsBadServerURL(t *testing.T) {
	if _, err := New(config.Config{ServerURL: "example.com", Token: "tok"}); err == nil {
		t.Error("New(example.com) = nil, want absolute URL error")
	}
}

func TestPatchJSONSendsBodyAndWithHTTPClient(t *testing.T) {
	var gotBody string
	stub := roundTripperFunc(func(r *http.Request) (*http.Response, error) {
		raw, _ := io.ReadAll(r.Body)
		gotBody = string(raw)
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       io.NopCloser(strings.NewReader(`{"id":"iss-9","name":"Patched"}`)),
			Request:    r,
		}, nil
	})
	c, err := New(config.Config{ServerURL: "https://example.com", Token: "tok"},
		WithHTTPClient(&http.Client{Transport: stub}))
	if err != nil {
		t.Fatalf("New() error: %v", err)
	}
	var out fakeResponse
	if err := c.PatchJSON(context.Background(), "/api/issues/iss-9", map[string]any{"status": "done"}, &out); err != nil {
		t.Fatalf("PatchJSON() error: %v", err)
	}
	if !strings.Contains(gotBody, `"status":"done"`) {
		t.Errorf("PATCH body = %s, want status done", gotBody)
	}
	if out.ID != "iss-9" {
		t.Errorf("decoded = %+v, want id iss-9", out)
	}
}

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
