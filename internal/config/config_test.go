package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write config: %v", err)
	}
	return path
}

func envOf(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestResolvePriority(t *testing.T) {
	file := writeConfig(t, `{"server_url":"https://file.example","app_url":"https://app.file.example","workspace_id":"ws-file","token":"tok-file"}`)
	env := map[string]string{
		EnvServerURL:   "https://env.example",
		EnvToken:       "tok-env",
		EnvWorkspaceID: "ws-env",
	}

	tests := []struct {
		name        string
		flags       Flags
		getenv      func(string) string
		configPath  string
		wantServer  string
		wantToken   string
		wantWS      string
		wantAppURL  string
		wantErrPart string
	}{
		{
			name:       "file only",
			getenv:     envOf(nil),
			configPath: file,
			wantServer: "https://file.example", wantToken: "tok-file",
			wantWS: "ws-file", wantAppURL: "https://app.file.example",
		},
		{
			name:       "env beats file",
			getenv:     envOf(env),
			configPath: file,
			wantServer: "https://env.example", wantToken: "tok-env", wantWS: "ws-env",
			wantAppURL: "https://app.file.example", // env has no app_url; file wins for it
		},
		{
			name:       "flags beat env and file",
			flags:      Flags{ServerURL: "https://flag.example", Token: "tok-flag", WorkspaceID: "ws-flag"},
			getenv:     envOf(env),
			configPath: file,
			wantServer: "https://flag.example", wantToken: "tok-flag", wantWS: "ws-flag",
			wantAppURL: "https://app.file.example", // flags have no app_url either
		},
		{
			name:       "missing file falls through to defaults",
			getenv:     envOf(nil),
			configPath: filepath.Join(t.TempDir(), "absent.json"),
			wantServer: DefaultServerURL, wantToken: "", wantWS: "",
		},
		{
			name:       "no sources: default server, no token",
			getenv:     envOf(nil),
			wantServer: DefaultServerURL, wantToken: "",
		},
		{
			name:        "malformed file is an error",
			getenv:      envOf(nil),
			configPath:  writeConfig(t, `{not json`),
			wantErrPart: "parse config",
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Resolve(tc.flags, tc.getenv, tc.configPath)
			if tc.wantErrPart != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErrPart) {
					t.Fatalf("Resolve() err = %v, want containing %q", err, tc.wantErrPart)
				}
				return
			}
			if err != nil {
				t.Fatalf("Resolve() unexpected error: %v", err)
			}
			if cfg.ServerURL != tc.wantServer || cfg.Token != tc.wantToken ||
				cfg.WorkspaceID != tc.wantWS || cfg.AppURL != tc.wantAppURL {
				t.Errorf("Resolve() = %+v, want server=%q token=%q ws=%q app=%q",
					cfg, tc.wantServer, tc.wantToken, tc.wantWS, tc.wantAppURL)
			}
		})
	}
}

func TestValidate(t *testing.T) {
	if err := (Config{}).Validate(); err == nil || !strings.Contains(err.Error(), "server URL") {
		t.Errorf("empty config Validate() = %v, want server URL error", err)
	}
	if err := (Config{ServerURL: DefaultServerURL}).Validate(); err == nil || !strings.Contains(err.Error(), "token") {
		t.Errorf("tokenless config Validate() = %v, want token error", err)
	}
	if err := (Config{ServerURL: DefaultServerURL, Token: "tok"}).Validate(); err != nil {
		t.Errorf("complete config Validate() = %v, want nil", err)
	}
}

func TestValidateRejectsRelativeURL(t *testing.T) {
	for _, bad := range []string{"example.com", "ftp://example.com", "http://"} {
		if err := (Config{ServerURL: bad, Token: "tok"}).Validate(); err == nil {
			t.Errorf("Validate(%q) = nil, want absolute http(s) error", bad)
		}
	}
	if err := (Config{ServerURL: "http://localhost:8080", Token: "tok"}).Validate(); err != nil {
		t.Errorf("Validate(localhost) = %v, want nil", err)
	}
}
