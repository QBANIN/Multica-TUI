// Package config resolves how multicatui talks to a Multica server.
//
// Resolution order, mirroring the upstream `multica` CLI: command-line
// flags, then environment variables, then .multica/config.json, then
// built-in defaults. The server URL defaults to https://api.multica.ai;
// there is no default token.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// DefaultServerURL is used when no flag, env var, or config file sets one.
const DefaultServerURL = "https://api.multica.ai"

// MaxConfigSize caps a config file read (PRIV-356): a FIFO/device or a
// runaway file must not block or OOM startup. Larger files are an error.
const MaxConfigSize = 1 << 20

// Environment variable names.
const (
	EnvServerURL   = "MULTICA_SERVER_URL"
	EnvToken       = "MULTICA_TOKEN"
	EnvWorkspaceID = "MULTICA_WORKSPACE_ID"
	EnvHTTPTimeout = "MULTICA_HTTP_TIMEOUT"
)

// Notifications holds system-notification settings (PRIV-194).
type Notifications struct {
	Enabled     bool   `json:"enabled"`
	RunFinished bool   `json:"run_finished"`
	ChatMessage bool   `json:"chat_message"`
	APIError    bool   `json:"api_error"`
	Urgency     string `json:"urgency"` // low | normal | critical
}

// DefaultNotifications is used when no notifications key is present.
func DefaultNotifications() Notifications {
	return Notifications{Enabled: true, RunFinished: true, ChatMessage: false, APIError: true, Urgency: "normal"}
}

// NormalizeUrgency returns u if valid, else "normal".
func NormalizeUrgency(u string) string {
	switch u {
	case "low", "normal", "critical":
		return u
	}
	return "normal"
}

// Config is a resolved client configuration.
type Config struct {
	ServerURL     string
	AppURL        string
	WorkspaceID   string
	Token         string
	Theme         string
	VoiceEnabled  bool
	Animations    bool // animations_enabled, default true
	AnimationsSet bool // set explicitly in the config file
	Notifications Notifications
}

// Flags carries the values explicitly set on the command line. Empty
// strings mean "not set" and fall through to the next source.
type Flags struct {
	ServerURL   string
	Token       string
	WorkspaceID string
	Theme       string
	// Color, when non-nil, forces colour (true) or mono (false),
	// overriding NO_COLOR/TERM=dumb. nil means follow the environment.
	Color *bool
	// LoadConfig discovers .multica/config.json. Resolve itself treats an
	// empty path as "no file".
	ConfigPath string
}

// fileConfig mirrors the on-disk .multica/config.json shape.
type fileConfig struct {
	ServerURL     string         `json:"server_url"`
	AppURL        string         `json:"app_url"`
	WorkspaceID   string         `json:"workspace_id"`
	Token         string         `json:"token"`
	Theme         string         `json:"theme,omitempty"`
	VoiceEnabled  bool           `json:"voice_enabled,omitempty"`
	Animations    *bool          `json:"animations,omitempty"`
	Notifications *Notifications `json:"notifications"`
}

// FieldOrigin names which source supplied a resolved field, for the
// TUI config screen's per-field badges. "" means no source set it.
type FieldOrigin string

const (
	OriginFlag    FieldOrigin = "flag"
	OriginEnv     FieldOrigin = "env"
	OriginFile    FieldOrigin = "file"
	OriginDefault FieldOrigin = "default"
)

// ResolveWithOrigins is Resolve plus, in field order ServerURL, Token,
// WorkspaceID, the origin of each field.
func ResolveWithOrigins(flags Flags, getenv func(string) string, configPath string) (Config, []FieldOrigin, error) {
	cfg := Config{Animations: true}
	origins := make([]FieldOrigin, 3)

	if configPath != "" {
		data, err := readBoundedFile(configPath, MaxConfigSize)
		switch {
		case err == nil:
			var fc fileConfig
			if err := json.Unmarshal(data, &fc); err != nil {
				return Config{}, origins, fmt.Errorf("parse config %s: %w", configPath, err)
			}
			fc.ServerURL, fc.AppURL, fc.WorkspaceID, fc.Token = strings.TrimSpace(fc.ServerURL), strings.TrimSpace(fc.AppURL), strings.TrimSpace(fc.WorkspaceID), strings.TrimSpace(fc.Token)
			cfg = Config{ServerURL: fc.ServerURL, AppURL: fc.AppURL, WorkspaceID: fc.WorkspaceID, Token: fc.Token, Theme: fc.Theme, VoiceEnabled: fc.VoiceEnabled, Animations: true, Notifications: DefaultNotifications()}
			if fc.Animations != nil {
				cfg.Animations, cfg.AnimationsSet = *fc.Animations, true
			}
			if fc.Notifications != nil {
				// Merge onto defaults by raw key presence, so a
				// partial block (e.g. only "enabled") keeps defaults.
				n := DefaultNotifications()
				var raw map[string]json.RawMessage
				if err := json.Unmarshal(data, &raw); err == nil {
					if b, ok := raw["notifications"]; ok {
						var nm map[string]json.RawMessage
						if err := json.Unmarshal(b, &nm); err == nil {
							if _, ok := nm["enabled"]; ok {
								n.Enabled = fc.Notifications.Enabled
							}
							if _, ok := nm["run_finished"]; ok {
								n.RunFinished = fc.Notifications.RunFinished
							}
							if _, ok := nm["chat_message"]; ok {
								n.ChatMessage = fc.Notifications.ChatMessage
							}
							if _, ok := nm["api_error"]; ok {
								n.APIError = fc.Notifications.APIError
							}
							if _, ok := nm["urgency"]; ok {
								n.Urgency = NormalizeUrgency(fc.Notifications.Urgency)
							}
						}
					}
				}
				cfg.Notifications = n
			}
			if fc.ServerURL != "" {
				origins[0] = OriginFile
			}
			if fc.Token != "" {
				origins[1] = OriginFile
			}
			if fc.WorkspaceID != "" {
				origins[2] = OriginFile
			}
		case errors.Is(err, os.ErrNotExist):
			// No file: fall through to env/defaults.
		case errors.Is(err, errNotRegular):
			return Config{}, origins, fmt.Errorf("read config %s: %w", configPath, err)
		default:
			return Config{}, origins, fmt.Errorf("read config %s: %w", configPath, err)
		}
	}

	if v := strings.TrimSpace(getenv(EnvServerURL)); v != "" {
		cfg.ServerURL, origins[0] = v, OriginEnv
	}
	if v := strings.TrimSpace(getenv(EnvToken)); v != "" {
		cfg.Token, origins[1] = v, OriginEnv
	}
	if v := strings.TrimSpace(getenv(EnvWorkspaceID)); v != "" {
		cfg.WorkspaceID, origins[2] = v, OriginEnv
	}

	if v := strings.TrimSpace(flags.ServerURL); v != "" {
		cfg.ServerURL, origins[0] = v, OriginFlag
	}
	if v := strings.TrimSpace(flags.Token); v != "" {
		cfg.Token, origins[1] = v, OriginFlag
	}
	if v := strings.TrimSpace(flags.WorkspaceID); v != "" {
		cfg.WorkspaceID, origins[2] = v, OriginFlag
	}
	if v := strings.TrimSpace(flags.Theme); v != "" {
		cfg.Theme = v
	}

	if cfg.Notifications.Urgency == "" {
		cfg.Notifications = DefaultNotifications()
	}
	if cfg.ServerURL == "" {
		cfg.ServerURL, origins[0] = DefaultServerURL, OriginDefault
	}
	return cfg, origins, nil
}

// Resolve merges the three sources in priority order: flags > env > file >
// default. getenv is injected so tests do not depend on the process env.
// A configPath that does not exist is not an error; other read/parse errors
// are wrapped and returned.
func Resolve(flags Flags, getenv func(string) string, configPath string) (Config, error) {
	cfg, _, err := ResolveWithOrigins(flags, getenv, configPath)
	return cfg, err
}

// LoadConfig discovers a config file and resolves the configuration using
// the process environment. Discovery walks up from the current directory
// looking for .multica/config.json, then falls back to
// $HOME/.multica/config.json. Flags.ConfigPath overrides discovery.
func LoadConfig(flags Flags) (Config, error) {
	path := flags.ConfigPath
	if path == "" {
		path = discoverConfigFile()
	}
	return Resolve(flags, os.Getenv, path)
}

// SavePath is the file a TUI save writes to: Flags.ConfigPath if set, the
// discovered file if one exists, otherwise $HOME/.multica/config.json
// (never a fresh file in the current directory).
func SavePath(flags Flags) string {
	if flags.ConfigPath != "" {
		return flags.ConfigPath
	}
	if p := discoverConfigFile(); p != "" {
		return p
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".multica", "config.json")
	}
	return filepath.Join(".multica", "config.json")
}

// Save writes cfg's server_url/token/workspace_id to path, preserving
// every other existing key (app_url, unknown keys) and writing atomically
// (tmp file + rename) with dir 0700 and file 0600. An empty workspace_id
// removes the key. A malformed existing file is replaced.
func Save(path string, cfg Config) error {
	if path == "" {
		return errors.New("config path is empty")
	}
	raw := map[string]json.RawMessage{}
	if data, err := readBoundedFile(path, MaxConfigSize); err == nil {
		_ = json.Unmarshal(data, &raw)
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("read existing config %s: %w", path, err)
	}
	set := func(key, v string) {
		b, _ := json.Marshal(v)
		raw[key] = b
	}
	if cfg.ServerURL == "" {
		delete(raw, "server_url")
	} else {
		set("server_url", cfg.ServerURL)
	}
	if cfg.Token == "" {
		delete(raw, "token")
	} else {
		set("token", cfg.Token)
	}
	if cfg.WorkspaceID == "" {
		delete(raw, "workspace_id")
	} else {
		set("workspace_id", cfg.WorkspaceID)
	}
	if cfg.VoiceEnabled {
		raw["voice_enabled"] = json.RawMessage("true")
	} else {
		delete(raw, "voice_enabled")
	}
	if cfg.AnimationsSet {
		if b, err := json.Marshal(cfg.Animations); err == nil {
			raw["animations"] = b
		}
	} else {
		delete(raw, "animations")
	}
	n := cfg.Notifications
	if n.Urgency == "" {
		n = DefaultNotifications()
	}
	n.Urgency = NormalizeUrgency(n.Urgency)
	if b, err := json.Marshal(n); err == nil {
		raw["notifications"] = b
	}
	if cfg.Theme == "" {
		delete(raw, "theme")
	} else {
		set("theme", cfg.Theme)
	}
	data, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal config: %w", err)
	}
	data = append(data, '\n')
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create config dir %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".config-*.tmp")
	if err != nil {
		return fmt.Errorf("create config tmp: %w", err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("chmod config tmp: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return fmt.Errorf("write config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close config: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename config %s: %w", path, err)
	}
	return nil
}

var errNotRegular = errors.New("not a regular file")

// readBoundedFile stats path first (a FIFO/device must never block
// open/read), then reads at most max bytes; more is an error.
func readBoundedFile(path string, max int) ([]byte, error) {
	if info, err := os.Stat(path); err != nil {
		return nil, err
	} else if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s", errNotRegular, path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	// Stat the open fd, not the path: a FIFO swapped in between
	// Stat and Open would otherwise block the read.
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s", errNotRegular, path)
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(max)+1))
	if err != nil {
		return nil, err
	}
	if len(data) > max {
		return nil, fmt.Errorf("config %s exceeds %d bytes", path, max)
	}
	return data, nil
}

// discoverConfigFile returns the first .multica/config.json found walking
// up from the working directory, or $HOME/.multica/config.json, or "".
func discoverConfigFile() string {
	if dir, err := os.Getwd(); err == nil {
		for {
			candidate := filepath.Join(dir, ".multica", "config.json")
			if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
				return candidate
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	if home, err := os.UserHomeDir(); err == nil {
		candidate := filepath.Join(home, ".multica", "config.json")
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			return candidate
		}
	}
	return ""
}

// ValidServerURL reports whether s is an absolute http(s) URL with a host.
func ValidServerURL(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != ""
}

// Validate reports the first missing required value. The workspace is
// optional: the X-Workspace-ID header is only sent when it is set.
func (c Config) Validate() error {
	if strings.TrimSpace(c.ServerURL) == "" {
		return errors.New("server URL is not set (use --server-url or MULTICA_SERVER_URL)")
	}
	if strings.TrimSpace(c.Token) == "" {
		return errors.New("token is not set (use --token, MULTICA_TOKEN, or .multica/config.json)")
	}
	if c.WorkspaceID != "" && strings.TrimSpace(c.WorkspaceID) == "" {
		return errors.New("workspace_id is whitespace-only")
	}
	if !ValidServerURL(c.ServerURL) {
		return fmt.Errorf("server URL %q must be an absolute http(s) URL", c.ServerURL)
	}
	return nil
}
