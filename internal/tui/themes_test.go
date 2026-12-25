package tui

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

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
	_ = tea.KeyMsg{}
}

func TestThemePickerSave(t *testing.T) {
	m := loadedModel(t, sampleIssues(), nil)
	var saved string
	m = m.WithTheme(config.Config{}, func(c config.Config) error { saved = c.Theme; return nil })
	m = apply(m, keyMsg("t"))
	if m.overlay != overlayTheme {
		t.Fatalf("overlay = %v, want theme picker", m.overlay)
	}
	m = apply(m, keyMsg("down"))
	if themePreview != "light" {
		t.Fatalf("preview = %q, want light", themePreview)
	}
	m = apply(m, keyMsg("enter"))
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
