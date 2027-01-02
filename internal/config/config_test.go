package config

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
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

func TestResolveWithOrigins(t *testing.T) {
	file := writeConfig(t, `{"server_url":"https://file.example","workspace_id":"ws-file","token":"tok-file"}`)
	cfg, origins, err := ResolveWithOrigins(Flags{Token: "tok-flag"}, envOf(map[string]string{EnvServerURL: "https://env.example"}), file)
	if err != nil {
		t.Fatalf("ResolveWithOrigins: %v", err)
	}
	if cfg.ServerURL != "https://env.example" || cfg.Token != "tok-flag" || cfg.WorkspaceID != "ws-file" {
		t.Errorf("cfg = %+v", cfg)
	}
	if len(origins) != 3 || origins[0] != OriginEnv || origins[1] != OriginFlag || origins[2] != OriginFile {
		t.Errorf("origins = %v", origins)
	}
	_, origins, _ = ResolveWithOrigins(Flags{}, envOf(nil), "")
	if origins[0] != OriginDefault || origins[1] != "" || origins[2] != "" {
		t.Errorf("default origins = %v", origins)
	}
}

func TestSavePreservesKeysAndPerms(t *testing.T) {
	path := writeConfig(t, `{"server_url":"https://old.example","app_url":"https://app.example","token":"old","custom":"keep"}`)
	if err := Save(path, Config{ServerURL: "https://new.example", Token: "new-tok", WorkspaceID: "ws-1"}); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := Resolve(Flags{ConfigPath: path}, envOf(nil), path) // LoadConfig would see the real MULTICA_* env
	if err != nil {
		t.Fatalf("LoadConfig after Save: %v", err)
	}
	if got.ServerURL != "https://new.example" || got.Token != "new-tok" || got.WorkspaceID != "ws-1" || got.AppURL != "https://app.example" {
		t.Errorf("reloaded = %+v", got)
	}
	data, _ := os.ReadFile(path)
	if !strings.Contains(string(data), `"custom": "keep"`) {
		t.Errorf("unknown key lost:\n%s", data)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("perm = %v, want 0600", info.Mode().Perm())
	}
	// Empty workspace removes the key; saving to a fresh path creates dirs.
	if err := Save(path, Config{ServerURL: "https://new.example", Token: "new-tok"}); err != nil {
		t.Fatalf("Save empty ws: %v", err)
	}
	if data, _ := os.ReadFile(path); strings.Contains(string(data), "workspace_id") {
		t.Errorf("empty workspace should drop key:\n%s", data)
	}
	fresh := filepath.Join(t.TempDir(), ".multica", "config.json")
	if err := Save(fresh, Config{ServerURL: DefaultServerURL, Token: "t"}); err != nil {
		t.Fatalf("Save fresh: %v", err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Errorf("fresh file missing: %v", err)
	}
}

func TestNotificationsDefaultsAndRoundTrip(t *testing.T) {
	cfg, err := Resolve(Flags{}, func(string) string { return "" }, "/nonexistent-xyz/config.json")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Notifications != DefaultNotifications() {
		t.Fatalf("defaults: %+v", cfg.Notifications)
	}
	dir := t.TempDir()
	path := dir + "/config.json"
	cfg.Notifications = Notifications{Enabled: false, RunFinished: false, ChatMessage: true, APIError: false, Urgency: "critical"}
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Resolve(Flags{}, func(string) string { return "" }, path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Notifications != cfg.Notifications {
		t.Fatalf("roundtrip: %+v != %+v", got.Notifications, cfg.Notifications)
	}
	// Bad urgency falls back to normal.
	if err := os.WriteFile(path, []byte(`{"notifications":{"enabled":true,"urgency":"bogus"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, _ = Resolve(Flags{}, func(string) string { return "" }, path)
	if got.Notifications.Urgency != "normal" {
		t.Fatalf("bad urgency: %+v", got.Notifications)
	}
}

func TestNotificationsPartialMergeKeepsDefaults(t *testing.T) {
	path := t.TempDir() + "/config.json"
	if err := os.WriteFile(path, []byte(`{"notifications":{"enabled":false}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := Resolve(Flags{}, func(string) string { return "" }, path)
	if err != nil {
		t.Fatal(err)
	}
	if got.Notifications.Enabled || !got.Notifications.RunFinished || !got.Notifications.APIError || got.Notifications.Urgency != "normal" {
		t.Fatalf("partial merge: %+v", got.Notifications)
	}
}

func TestResolveFIFOAndHugeConfig(t *testing.T) {
	dir := t.TempDir()
	fifo := filepath.Join(dir, "fifo.json")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	done := make(chan error, 1)
	go func() {
		_, err := Resolve(Flags{}, envOf(nil), fifo)
		done <- err
	}()
	select {
	case err := <-done:
		if err == nil {
			t.Error("FIFO config: want error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("FIFO config blocked Resolve")
	}
	big := filepath.Join(dir, "big.json")
	if err := os.WriteFile(big, []byte(strings.Repeat(" ", MaxConfigSize+1)), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(Flags{}, envOf(nil), big); err == nil {
		t.Error("oversize config: want error")
	}
	// Discovery skips a FIFO ancestor.
	t.Chdir(t.TempDir())
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, k := range []string{EnvServerURL, EnvToken, EnvWorkspaceID, EnvHTTPTimeout} {
		t.Setenv(k, "")
	}
	if err := os.MkdirAll(filepath.Join(home, ".multica"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(filepath.Join(home, ".multica", "config.json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadConfig(Flags{}); err != nil {
		t.Errorf("LoadConfig with FIFO home config: %v", err)
	}
}

func TestResolveTrimsAndValidateWhitespace(t *testing.T) {
	cfg, err := Resolve(Flags{}, envOf(map[string]string{EnvServerURL: "  https://x.example  ", EnvToken: " tok ", EnvWorkspaceID: " ws "}), "")
	if err != nil || cfg.ServerURL != "https://x.example" || cfg.Token != "tok" || cfg.WorkspaceID != "ws" {
		t.Fatalf("trim: %+v %v", cfg, err)
	}
	if err := (Config{ServerURL: "https://x.example", Token: "tok", WorkspaceID: "  "}).Validate(); err == nil {
		t.Error("whitespace workspace_id: want error")
	}
	if err := (Config{ServerURL: "https://x.example", Token: "  "}).Validate(); err == nil {
		t.Error("whitespace token: want error")
	}
}

func TestSaveEmptyTokenDropsKeyKeepsUnknown(t *testing.T) {
	path := writeConfig(t, `{"server_url":"https://old.example","token":"old","custom":"keep"}`)
	if err := Save(path, Config{ServerURL: "https://new.example"}); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), `"token"`) || !strings.Contains(string(data), `"custom": "keep"`) {
		t.Errorf("save empty token:\n%s", data)
	}
}

func TestLoadConfigExplicitPathSkipsDiscovery(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, k := range []string{EnvServerURL, EnvToken, EnvWorkspaceID, EnvHTTPTimeout} {
		t.Setenv(k, "")
	}
	_ = os.MkdirAll(filepath.Join(home, ".multica"), 0o700)
	if err := syscall.Mkfifo(filepath.Join(home, ".multica", "config.json"), 0o600); err != nil {
		t.Fatal(err)
	}
	good := writeConfig(t, `{"server_url":"https://good.example","token":"tok"}`)
	done := make(chan Config, 1)
	go func() { cfg, _ := LoadConfig(Flags{ConfigPath: good}); done <- cfg }()
	select {
	case cfg := <-done:
		if cfg.ServerURL != "https://good.example" {
			t.Errorf("ConfigPath bypass: %+v", cfg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("LoadConfig with --config blocked on FIFO ancestor")
	}
}
