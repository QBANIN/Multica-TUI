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
	"net/url"
	"os"
	"path/filepath"
)

// DefaultServerURL is used when no flag, env var, or config file sets one.
const DefaultServerURL = "https://api.multica.ai"

// Environment variable names.
const (
	EnvServerURL   = "MULTICA_SERVER_URL"
	EnvToken       = "MULTICA_TOKEN"
	EnvWorkspaceID = "MULTICA_WORKSPACE_ID"
	EnvHTTPTimeout = "MULTICA_HTTP_TIMEOUT"
)

// Config is a resolved client configuration.
type Config struct {
	ServerURL   string
	AppURL      string
	WorkspaceID string
	Token       string
}

// Flags carries the values explicitly set on the command line. Empty
// strings mean "not set" and fall through to the next source.
type Flags struct {
	ServerURL   string
	Token       string
	WorkspaceID string
	// ConfigPath, when set, is the only config file consulted; otherwise
	// LoadConfig discovers .multica/config.json. Resolve itself treats an
	// empty path as "no file".
	ConfigPath string
}

// fileConfig mirrors the on-disk .multica/config.json shape.
type fileConfig struct {
	ServerURL   string `json:"server_url"`
	AppURL      string `json:"app_url"`
	WorkspaceID string `json:"workspace_id"`
	Token       string `json:"token"`
}

// Resolve merges the three sources in priority order: flags > env > file >
// default. getenv is injected so tests do not depend on the process env.
// A configPath that does not exist is not an error; other read/parse errors
// are wrapped and returned.
func Resolve(flags Flags, getenv func(string) string, configPath string) (Config, error) {
	cfg := Config{}

	if configPath != "" {
		data, err := os.ReadFile(configPath)
		switch {
		case err == nil:
			var fc fileConfig
			if err := json.Unmarshal(data, &fc); err != nil {
				return Config{}, fmt.Errorf("parse config %s: %w", configPath, err)
			}
			cfg = Config{
				ServerURL:   fc.ServerURL,
				AppURL:      fc.AppURL,
				WorkspaceID: fc.WorkspaceID,
				Token:       fc.Token,
			}
		case errors.Is(err, os.ErrNotExist):
			// No file: fall through to env/defaults.
		default:
			return Config{}, fmt.Errorf("read config %s: %w", configPath, err)
		}
	}

	// Env overlays the file.
	if v := getenv(EnvServerURL); v != "" {
		cfg.ServerURL = v
	}
	if v := getenv(EnvToken); v != "" {
		cfg.Token = v
	}
	if v := getenv(EnvWorkspaceID); v != "" {
		cfg.WorkspaceID = v
	}

	// Flags overlay env.
	if flags.ServerURL != "" {
		cfg.ServerURL = flags.ServerURL
	}
	if flags.Token != "" {
		cfg.Token = flags.Token
	}
	if flags.WorkspaceID != "" {
		cfg.WorkspaceID = flags.WorkspaceID
	}

	if cfg.ServerURL == "" {
		cfg.ServerURL = DefaultServerURL
	}
	return cfg, nil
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

// discoverConfigFile returns the first .multica/config.json found walking
// up from the working directory, or $HOME/.multica/config.json, or "".
func discoverConfigFile() string {
	if dir, err := os.Getwd(); err == nil {
		for {
			candidate := filepath.Join(dir, ".multica", "config.json")
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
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
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
	}
	return ""
}

// Validate reports the first missing required value. The workspace is
// optional: the X-Workspace-ID header is only sent when it is set.
func (c Config) Validate() error {
	if c.ServerURL == "" {
		return errors.New("server URL is not set (use --server-url or MULTICA_SERVER_URL)")
	}
	if c.Token == "" {
		return errors.New("token is not set (use --token, MULTICA_TOKEN, or .multica/config.json)")
	}
	u, err := url.Parse(c.ServerURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("server URL %q must be an absolute http(s) URL", c.ServerURL)
	}
	return nil
}
