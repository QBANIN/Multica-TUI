package tui

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
	"github.com/QBANIN/multicatui/internal/config"
)

func frameLines(t *testing.T, v string) []string {
	t.Helper()
	var out []string
	for _, l := range strings.Split(stripANSIForTest(v), "\n") {
		if strings.Contains(l, "┌") || strings.Contains(l, "╭") || strings.Contains(l, "└") || strings.Contains(l, "╰") || strings.Contains(l, "│") ||
			strings.HasPrefix(strings.TrimLeft(l, " "), "+") {
			out = append(out, l)
		}
	}
	if len(out) < 3 {
		t.Fatalf("no frame found in:\n%s", v)
	}
	return out
}

func TestConfigFrameTrueCornersUniformWidth(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	m := configModel(t, config.Config{ServerURL: config.DefaultServerURL, Token: "tok"}, nil, 80, 24, false)
	v := m.renderString()
	for _, want := range []string{"╭", "╮", "╰", "╯"} {
		if !strings.Contains(v, want) {
			t.Errorf("missing corner %q\n%s", want, v)
		}
	}
	// The loom <modal> fills the body width (PRIV-151, like Issues).
	lines := frameLines(t, v)
	for _, l := range lines {
		if len([]rune(l)) != 80 {
			t.Errorf("modal row width %d != 80: %q", len([]rune(l)), l)
		}
	}
}

func TestConfigLongWarningNoANSILeak(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	m := configModel(t, config.Config{ServerURL: config.DefaultServerURL}, nil, 80, 24, false)
	m.config.warning = "parse config /home/qba/.multica/config.json: unexpected end of JSON input: " + strings.Repeat("x", 200)
	v := m.renderString()
	if rest := stripANSIForTest(v); strings.Contains(rest, "38;5;") || strings.Contains(rest, "ESC") {
		t.Errorf("raw ANSI leaked after stripping:\n%s", rest)
	}
	found := false
	for _, l := range strings.Split(stripANSIForTest(v), "\n") {
		if strings.Contains(l, "parse config") {
			found = true
			if !strings.Contains(l, "…") || !strings.HasSuffix(strings.TrimRight(l, " "), "│") {
				t.Errorf("warning should end with ellipsis at frame edge: %q", l)
			}
		}
	}
	if !found {
		t.Errorf("warning missing:\n%s", v)
	}
}

func TestConfigLoginModalLikeEditing(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	m := configModel(t, config.Config{ServerURL: "https://x.example", Token: "tok"}, nil, 120, 35, false)
	if got := frameLines(t, m.renderString())[0]; !strings.HasPrefix(got, "╭") {
		t.Errorf("editing frame should start at col 0 (full-width modal): %q", got)
	}
	for i := 0; i < 3; i++ { // server section: Server, Token, Workspace -> Login
		m, _ = send(t, m, "tab")
	}
	m, _ = send(t, m, "enter")
	if m.config.loginPhase == loginIdle {
		t.Fatalf("login not opened")
	}
	if got := frameLines(t, m.renderString())[0]; !strings.HasPrefix(got, "╭") {
		t.Errorf("login frame should start at col 0 like editing: %q", got)
	}
}

func TestConfigResizeFullRepaintBottomWins(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	m := configModel(t, config.Config{ServerURL: config.DefaultServerURL, Token: "tok"}, nil, 120, 35, false)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	v := m.renderString()
	if !strings.HasPrefix(v, "\x1b[2J\x1b[H") {
		t.Errorf("resize View should clear first:\n%q", v[:min(20, len(v))])
	}
	for _, l := range strings.Split(stripANSIForTest(v), "\n") {
		if len([]rune(l)) > 80 {
			t.Errorf("line wider than 80 after resize: %q", l)
		}
	}
	if !strings.Contains(v, "╰") || !strings.Contains(v, "╯") {
		t.Errorf("bottom border lost after resize:\n%s", v)
	}
	m, _ = send(t, m, "tab") // next Update clears the repaint flag
	if strings.Contains(m.renderString(), "\x1b[2J") {
		t.Errorf("clear should be emitted once")
	}
}

func TestConfigMonoFrameAndMask(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	m := configModel(t, config.Config{ServerURL: "https://x.example", Token: "tok-1"}, nil, 80, 24, true)
	m, _ = send(t, m, "tab")
	m, _ = send(t, m, "tab") // unfocus token
	v := m.renderString()
	if strings.Contains(v, "\x1b") {
		t.Errorf("dumb view must have no ANSI:\n%s", v)
	}
	if !strings.Contains(v, "╭─") || !strings.Contains(v, "••••••••") {
		t.Errorf("mono frame/mask:\n%s", v)
	}
}

func TestConfigNarrowSingleLineFields(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	m := configModel(t, config.Config{ServerURL: "https://x.example", Token: "tok"}, nil, 39, 18, false)
	v := m.renderString()
	if !strings.Contains(v, "Server URL: ") {
		t.Errorf("narrow should be single-line fields:\n%s", v)
	}
	if strings.Contains(v, " Configuration") {
		t.Errorf("narrow frame should have no header:\n%s", v)
	}
	if !strings.Contains(v, "Tab next") {
		t.Errorf("narrow footer should be short:\n%s", v)
	}
}

func TestPlanFrameTrueCorners(t *testing.T) {
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	m := planModel(t, nil, 80, newStyles(false), false)
	v := m.renderString()
	for _, want := range []string{"╭", "╮", "╰", "╯"} {
		if !strings.Contains(v, want) {
			t.Errorf("plan missing corner %q\n%s", want, v)
		}
	}
}

// Golden renders: Update/View only, no pty/tmux. Regenerate with
// go test ./internal/tui/ -run TestConfigGolden -update.
var updateGolden = flag.Bool("update", false, "update golden files")

func TestConfigGolden(t *testing.T) {
	cases := []struct {
		name   string
		width  int
		height int
		dumb   bool
		login  bool
	}{
		{"120x35", 120, 35, false, false},
		{"80x24", 80, 24, false, false},
		{"40x20", 40, 20, false, false},
		{"39x18", 39, 18, false, false},
		{"80x24-dumb", 80, 24, true, false},
		{"120x35-login", 120, 35, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			// Hermetic: modal glyphs follow loom depth, not the shell env.
			t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
			if tc.dumb {
				t.Setenv("NO_COLOR", "1")
			} else {
				t.Setenv("COLORTERM", "truecolor")
				t.Setenv("NO_COLOR", "")
			}
			m := configModel(t, config.Config{ServerURL: "https://api.multica.ai", Token: "tok-123"}, []config.FieldOrigin{config.OriginFile, config.OriginFile, ""}, tc.width, tc.height, tc.dumb)
			if tc.login {
				for i := 0; i < 3; i++ { // server section: Server, Token, Workspace -> Login
					m, _ = send(t, m, "tab")
				}
				m, _ = send(t, m, "enter")
			}
			got := strings.TrimPrefix(stripANSIForTest(m.renderString()), "\x1b[2J\x1b[H")
			path := filepath.Join("testdata", "golden", "config-"+tc.name+".txt")
			if *updateGolden {
				if err := os.WriteFile(path, []byte(got+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing golden %s (run with -update): %v", path, err)
			}
			if got+"\n" != string(want) {
				t.Errorf("golden %s mismatch\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
			}
		})
	}
}

// Login phase goldens (PRIV-220): options shown, 2FA, Google, credential.
func TestConfigLoginPhaseGoldens(t *testing.T) {
	t.Setenv("DBUS_SESSION_BUS_ADDRESS", "")
	t.Setenv("COLORTERM", "truecolor")
	t.Setenv("NO_COLOR", "")
	cases := []struct {
		name  string
		setup func(*Model)
	}{
		{"google", func(m *Model) { m.config.loginPhase = loginGoogle }},
		{"passkey", func(m *Model) { m.config.loginPhase = loginPasskey }},
		{"passkey-credential", func(m *Model) {
			m.config.loginPhase = loginPasskeyCredential
			m.config.loginCeremony = api.PasskeyCeremony{Ceremony: "pk-1", Options: []byte(`{"challenge":"abc","allowCredentials":[]}`)}
		}},
		{"two-factor", func(m *Model) {
			m.config.loginPhase = loginTwoFactor
			m.config.loginChallenge = &api.TwoFactorChallenge{Challenge: "ch", Methods: []string{"totp", "recovery_code"}}
			m.config.loginTFMethod = "totp"
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := configModel(t, config.Config{ServerURL: "https://api.multica.ai", Token: "tok-123"}, []config.FieldOrigin{config.OriginFile, config.OriginFile, ""}, 80, 24, false)
			tc.setup(&m)
			got := strings.TrimPrefix(stripANSIForTest(m.renderString()), "\x1b[2J\x1b[H")
			path := filepath.Join("testdata", "golden", "config-login-"+tc.name+".txt")
			if *updateGolden {
				if err := os.WriteFile(path, []byte(got+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing golden %s (run with -update): %v", path, err)
			}
			if got+"\n" != string(want) {
				t.Errorf("golden %s mismatch\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
			}
		})
	}
}
