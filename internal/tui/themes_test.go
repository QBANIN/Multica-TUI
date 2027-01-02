package tui

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/config"
	"tuios.dev/loom"
)

func lookupOf(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) { v, ok := m[k]; return v, ok }
}

func TestBuiltinThemesCompleteAllDepths(t *testing.T) {
	for _, name := range []string{"dark", "light", "amoled"} {
		pal, ok := builtinPalette(name)
		if !ok {
			t.Fatalf("no builtin %s", name)
		}
		if len(pal) != len(specPalette) {
			t.Errorf("%s: %d roles, want %d", name, len(pal), len(specPalette))
		}
		for role := range specPalette {
			if _, ok := pal[role]; !ok {
				t.Errorf("%s: missing role %s", name, role)
			}
		}
		for _, d := range []loom.Depth{loom.TrueColor, loom.Color256, loom.Color16} {
			p := paletteFor(d, pal)
			for role, sr := range pal {
				if d == loom.Color16 && sr.ground {
					continue
				}
				if p.Color(role) == nil {
					t.Errorf("%s depth %v: role %s nil", name, d, role)
				}
			}
		}
	}
}

func TestAmoledGroundsPureBlack(t *testing.T) {
	pal, _ := builtinPalette("amoled")
	for _, role := range []string{"canvas", "panel", "surface", "card", "accent-tint", "success-tint", "series1-tint", "mute-tint", "heat1"} {
		if pal[role].hex != "#000000" || pal[role].idx != 16 {
			t.Errorf("amoled %s = %v, want #000000/16", role, pal[role])
		}
	}
	p := paletteFor(loom.TrueColor, pal)
	r, g, b, _ := p.Color("canvas").RGBA()
	if r != 0 || g != 0 || b != 0 {
		t.Errorf("amoled canvas RGBA = %d,%d,%d", r, g, b)
	}
}

func TestLightContrast(t *testing.T) {
	lum := func(hex string) float64 {
		r, g, b, _ := parseHex(hex)
		f := func(c int) float64 {
			cf := float64(c) / 255
			if cf <= 0.03928 {
				return cf / 12.92
			}
			return math.Pow((cf+0.055)/1.055, 2.4)
		}
		return 0.2126*f(r) + 0.7152*f(g) + 0.0722*f(b)
	}
	ratio := func(a, b string) float64 {
		la, lb := lum(a), lum(b)
		if la < lb {
			la, lb = lb, la
		}
		return (la + 0.05) / (lb + 0.05)
	}
	pal, _ := builtinPalette("light")
	if ratio(pal["fg"].hex, pal["canvas"].hex) < 7 {
		t.Errorf("light fg/canvas contrast = %.2f, want >=7", ratio(pal["fg"].hex, pal["canvas"].hex))
	}
	if ratio(pal["dim"].hex, pal["canvas"].hex) < 4.5 {
		t.Errorf("light dim/canvas contrast = %.2f", ratio(pal["dim"].hex, pal["canvas"].hex))
	}
}

func TestThemePrecedence(t *testing.T) {
	lookup := lookupOf(map[string]string{"MULTICATUI_THEME": "env-theme"})
	if v, o := themeValue(lookup, "flag-theme", "file-theme"); v != "flag-theme" || o != "flag" {
		t.Errorf("flag precedence = %s/%s", v, o)
	}
	if v, o := themeValue(lookup, "", "file-theme"); v != "env-theme" || o != "env" {
		t.Errorf("env precedence = %s/%s", v, o)
	}
	if v, o := themeValue(lookupOf(nil), "", "file-theme"); v != "file-theme" || o != "file" {
		t.Errorf("file precedence = %s/%s", v, o)
	}
	if v, o := themeValue(lookupOf(nil), "", ""); v != "" || o != "default" {
		t.Errorf("default = %s/%s", v, o)
	}
}

func TestUnknownThemeFallsBackToDark(t *testing.T) {
	roles, warn := loadThemeByValue("no-such-theme", lookupOf(nil), "", "")
	if roles["canvas"].hex != "#171512" || warn == "" {
		t.Errorf("unknown: canvas=%s warn=%q", roles["canvas"].hex, warn)
	}
}

func TestCustomThemeBaseAndBadHex(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "paper.json")
	_ = os.WriteFile(p, []byte(`{"base":"light","roles":{"accent":"#7A3E9D","bogus":"#000000"}}`), 0o644)
	roles, warn, err := loadThemeFile(p, lookupOf(nil), "", "", map[string]bool{})
	if err != nil {
		t.Fatal(err)
	}
	if roles["accent"].hex != "#7A3E9D" || roles["canvas"].hex != "#FAF7F1" {
		t.Errorf("inherit: accent=%s canvas=%s", roles["accent"].hex, roles["canvas"].hex)
	}
	if !strings.Contains(warn, "bogus") {
		t.Errorf("warn = %q", warn)
	}
	_ = os.WriteFile(p, []byte(`{"roles":{"accent":"#GGGGGG"}}`), 0o644)
	if _, _, err := loadThemeFile(p, lookupOf(nil), "", "", map[string]bool{}); err == nil {
		t.Error("bad hex should error")
	}
}

func TestThemePaletteForInjectable(t *testing.T) {
	setThemeSources("", "")
	defer setThemeSources("", "")
	p := themePaletteFor(loom.TrueColor, false, lookupOf(map[string]string{"MULTICATUI_THEME": "light"}), "", "", "", "")
	r, _, _, _ := p.Color("fg").RGBA()
	if r>>8 != 0x21 {
		t.Errorf("light fg red = %d, want 0x21", r>>8)
	}
	p = themePaletteFor(loom.TrueColor, true, lookupOf(nil), "", "", "", "")
	if p.Color("fg") != nil {
		t.Error("mono fg should be nil")
	}
	_ = keyMsg{}
}

func TestThemePickerSave(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	var saved string
	m = m.WithTheme(config.Config{}, func(c config.Config) error { saved = c.Theme; return nil })
	m = apply(m, keyMsg{s: "t"})
	if m.overlay != overlayTheme {
		t.Fatalf("overlay = %v, want theme picker", m.overlay)
	}
	m = apply(m, keyMsg{s: "down"})
	if themePreview != "light" {
		t.Fatalf("preview = %q, want light", themePreview)
	}
	m = apply(m, keyMsg{s: "enter"})
	if saved != "light" {
		t.Errorf("saved theme = %q, want light", saved)
	}
}

func TestConfigThemeRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := config.Save(path, config.Config{ServerURL: "https://x.example", Token: "tok", Theme: "amoled"}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Resolve(config.Flags{}, func(string) string { return "" }, path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Theme != "amoled" || cfg.Token != "tok" {
		t.Errorf("round-trip = %+v", cfg)
	}
}

func TestThemePaletteFlagBeatsLegacyEnv(t *testing.T) {
	dir := t.TempDir()
	legacy := filepath.Join(dir, "theme.conf")
	_ = os.WriteFile(legacy, []byte("foreground #ebdbb2\nbackground #282828\ncolor1 #cc241d\n"), 0o644)
	p := themePaletteFor(loom.TrueColor, false, lookupOf(map[string]string{"MULTICATUI_THEME": legacy}), "light", "", "", "")
	r, _, _, _ := p.Color("fg").RGBA()
	if r>>8 != 0x21 { // light fg, not legacy #ebdbb2
		t.Errorf("flag vs legacy env: fg red = %d, want 0x21 (light)", r>>8)
	}
}

func TestThemePaletteMissingFileFallsBack(t *testing.T) {
	p := themePaletteFor(loom.TrueColor, false, lookupOf(nil), "/no/such/theme.json", "", "", "")
	if got := p.Color("canvas"); got == nil {
		t.Fatal("canvas nil")
	}
	// dark canvas #171512
	r, g, b, _ := p.Color("canvas").RGBA()
	if r>>8 != 0x17 || g>>8 != 0x15 || b>>8 != 0x12 {
		t.Errorf("missing file canvas = %02x%02x%02x, want 171512", r>>8, g>>8, b>>8)
	}
}

func TestParseHexRequiresHash(t *testing.T) {
	if _, _, _, err := parseHex("7A3E9D"); err == nil {
		t.Error("hex without # should error")
	}
}

func TestThemePickerEscRestores(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	setThemeSources("", "")
	defer setThemeSources("", "")
	m = m.WithTheme(config.Config{Theme: "dark"}, func(c config.Config) error { return nil })
	m = apply(m, keyMsg{s: "t"})
	m = apply(m, keyMsg{s: "down"})
	if themePreview != "light" {
		t.Fatalf("preview = %q, want light", themePreview)
	}
	m = apply(m, keyMsg{s: "esc"})
	if m.overlay != overlayNone || themePreview != "" {
		t.Errorf("esc: overlay=%v preview=%q", m.overlay, themePreview)
	}
}

func TestThemePickerEnterReloadsFreshConfig(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	setThemeSources("", "")
	defer setThemeSources("", "")
	var saved config.Config
	fresh := config.Config{ServerURL: "https://fresh.example", Token: "fresh-tok", WorkspaceID: "ws1"}
	m = m.WithTheme(config.Config{ServerURL: "https://stale.example", Token: "stale"}, func(c config.Config) error { saved = c; return nil })
	m.config.reload = func() (config.Config, []config.FieldOrigin, error) { return fresh, nil, nil }
	m = apply(m, keyMsg{s: "t"})
	m = apply(m, keyMsg{s: "down"})
	m = apply(m, keyMsg{s: "enter"})
	if saved != (config.Config{ServerURL: "https://fresh.example", Token: "fresh-tok", WorkspaceID: "ws1", Theme: "light"}) {
		t.Errorf("picker saved = %+v, want fresh fields + light", saved)
	}
}

func TestConfigSavePreservesTheme(t *testing.T) {
	var saved config.Config
	m := newModel(fakeFetch(nil, nil), "", newStyles(false), false)
	m = m.WithConfig(config.Config{ServerURL: "https://x.example", Token: "tok", Theme: "amoled"}, nil, "p.json", nil,
		func(c config.Config) error { saved = c; return nil },
		func() (config.Config, []config.FieldOrigin, error) {
			return config.Config{ServerURL: "https://x.example", Token: "tok", Theme: "amoled"}, nil, nil
		},
		func(m Model, c config.Config) (Model, tea.Cmd) { return m, nil }, true)
	m = apply(m, tea.WindowSizeMsg{Width: 80, Height: 24})
	m = saveConfig(t, m)
	if saved.Theme != "amoled" {
		t.Errorf("configSave saved = %+v, want Theme amoled", saved)
	}
}

func TestThemePickerThenConfigSaveKeepsTheme(t *testing.T) {
	setThemeSources("", "")
	defer setThemeSources("", "")
	m := loadedModel(t, sampleIssues(), nil)
	fresh := config.Config{ServerURL: "https://fresh.example", Token: "fresh-tok", WorkspaceID: "ws1"}
	m = m.WithTheme(config.Config{ServerURL: "https://stale.example", Token: "stale"}, func(c config.Config) error { return nil })
	m.config.reload = func() (config.Config, []config.FieldOrigin, error) { return fresh, nil, nil }
	m = apply(m, keyMsg{s: "t"})
	m = apply(m, keyMsg{s: "down"})
	m = apply(m, keyMsg{s: "enter"})
	if m.config.effective.Theme != "light" {
		t.Fatalf("after picker Enter: effective.Theme = %q, want light", m.config.effective.Theme)
	}
	// Now save from the config screen: must not erase the picked theme.
	var saved config.Config
	m.config.save = func(c config.Config) error { saved = c; return nil }
	m.config.values = [3]string{fresh.ServerURL, fresh.Token, fresh.WorkspaceID}
	m.config.fieldErr = map[configField]string{}
	m = drainConfigSave(m)
	if saved.Theme != "light" {
		t.Errorf("configSave after picker saved = %+v, want Theme light", saved)
	}
}

func TestThemeFIFODoesNotBlock(t *testing.T) {
	p := filepath.Join(t.TempDir(), "fifo.json")
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		t.Skipf("mkfifo: %v", err)
	}
	done := make(chan error, 1)
	go func() { _, _, err := loadThemeFile(p, lookupOf(nil), "", "", map[string]bool{}); done <- err }()
	select {
	case err := <-done:
		if err == nil {
			t.Error("FIFO theme: want error")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("FIFO theme blocked loadThemeFile")
	}
}

func TestThemeBaseChangeInvalidatesLeafCache(t *testing.T) {
	dir := t.TempDir()
	base := filepath.Join(dir, "base.json")
	writeTheme := func(p, fg string) {
		if err := os.WriteFile(p, []byte(`{"roles":{"fg":"`+fg+`"}}`), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	writeTheme(base, "#111111")
	leaf := filepath.Join(dir, "leaf.json")
	if err := os.WriteFile(leaf, []byte(`{"base":"`+base+`","roles":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	r1, _, err := loadThemeFile(leaf, lookupOf(nil), "", "", map[string]bool{})
	if err != nil || r1["fg"].hex != "#111111" {
		t.Fatalf("first: %+v %v", r1, err)
	}
	writeTheme(base, "#222222")
	_ = os.Chtimes(base, time.Now().Add(time.Hour), time.Now().Add(time.Hour))
	r2, _, err := loadThemeFile(leaf, lookupOf(nil), "", "", map[string]bool{})
	if err != nil || r2["fg"].hex != "#222222" {
		t.Errorf("base change not seen: %+v %v", r2, err)
	}
}
