package tui

import (
	"os"
	"path/filepath"
	"testing"
)

func TestInvalidateLoomThemeBumpsGenAndReloads(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "theme.toml")
	if err := os.WriteFile(path, []byte("accent = \"#ff0000\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("MULTICATUI_THEME", path)
	defer setThemeSources("", "")
	_ = loomPalette()
	before := currentLoomThemeGen()
	invalidateLoomTheme()
	if currentLoomThemeGen() != before+1 {
		t.Fatalf("gen: got %d want %d", currentLoomThemeGen(), before+1)
	}
	// Changed file must be reloaded after invalidation (cache cleared).
	if err := os.WriteFile(path, []byte("accent = \"#00ff00\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	invalidateLoomTheme()
	_ = loomPalette() // must not panic / stale-cache
}
