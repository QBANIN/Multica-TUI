package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestAuthCliTokenAndLogout(t *testing.T) {
	home := t.TempDir()
	t.Chdir(home)
	t.Setenv("HOME", home)
	t.Setenv("MULTICA_TOKEN", "")
	t.Setenv("MULTICA_SERVER_URL", "")
	t.Setenv("MULTICA_WORKSPACE_ID", "")
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/cli-token":
			_, _ = w.Write([]byte(`{"token":"cli-9"}`))
		case "/auth/logout":
		case "/api/oauth/mcp/authorize":
			_, _ = w.Write([]byte(`{"redirect_to":"https://mcp.example/x"}`))
		case "/api/cli-login-code":
			_, _ = w.Write([]byte(`{"code":"LC1","expires_in":60}`))
		case "/api/auth/refresh":
			_, _ = w.Write([]byte(`{"token":"tok2","expires_at":"2027-01-01T00:00:00Z","renewed":true}`))
		default:
			t.Errorf("unexpected %s", r.URL.Path)
		}
	}))
	defer srv.Close()
	if err := os.MkdirAll(filepath.Join(home, ".multica"), 0o700); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(home, ".multica", "config.json")
	if err := os.WriteFile(cfgPath, []byte(`{"server_url":"`+srv.URL+`","token":"tok1","workspace_id":"ws-1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		cmd := newRootCmd()
		var out bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&bytes.Buffer{})
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatalf("Execute %v: %v", args, err)
		}
		return out.String()
	}
	if got := run("auth", "cli-token"); got != "cli-9\n" {
		t.Fatalf("cli-token = %q", got)
	}
	run("auth", "logout")
	data, _ := os.ReadFile(cfgPath)
	if bytes.Contains(data, []byte("tok1")) {
		t.Fatalf("logout did not clear token: %s", data)
	}
	if got := run("auth", "refresh", "--token", "tok1"); got != "renewed=true expires_at=2027-01-01T00:00:00Z\n" {
		t.Fatalf("refresh = %q", got)
	}
	if got := run("auth", "mcp", "authorize", "--client-id", "c1", "--redirect-uri", "https://x/cb", "--access", "ro"); got != "https://mcp.example/x\n" {
		t.Fatalf("mcp authorize = %q", got)
	}
	if got := run("auth", "cli-code"); got != "LC1\n" {
		t.Fatalf("cli-code = %q", got)
	}
	if len(paths) != 5 {
		t.Fatalf("paths = %v", paths)
	}
}
