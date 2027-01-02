package tui

import (
	"encoding/json"
	"fmt"
	"image/color"
	"io"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"tuios.dev/loom"
)

// Built-in themes (PRIV-183 spec §1). dark is specPalette (PRIV-180).
var builtinThemes = map[string]map[string]specRole{
	"light":  lightPalette,
	"amoled": amoledPalette,
}

var lightPalette = map[string]specRole{
	"canvas": {"#FAF7F1", 255, 7, true}, "panel": {"#F1ECE2", 255, 7, true},
	"surface": {"#E8E1D3", 254, 8, true}, "card": {"#DED5C4", 252, 8, true},
	"fg": {"#211D17", 16, 0, false}, "dim": {"#4A453B", 238, 0, false},
	"mute": {"#6F6759", 242, 7, false}, "edge": {"#B8AF9E", 250, 7, false},
	"accent": {"#4B3FD6", 63, 5, false}, "accent-bright": {"#8B6FFF", 141, 13, false},
	"accent-tint": {"#E9E4FC", 255, 5, true},
	"success":     {"#0B7A45", 34, 10, false}, "success-tint": {"#DDEEE2", 195, 10, true},
	"busy": {"#007A7A", 37, 6, false}, "attention": {"#8A6D00", 100, 3, false},
	"info": {"#0B63CE", 27, 12, false}, "error": {"#C92A2A", 160, 9, false},
	"error-tint": {"#FBE3E3", 218, 9, true}, "busy-tint": {"#D9EDEE", 195, 6, true},
	"attention-tint": {"#F7EBC2", 223, 3, true}, "info-tint": {"#DCEBFB", 153, 12, true},
	"series1-tint": {"#F9DEE8", 218, 13, true}, "series2-tint": {"#DCE6FB", 153, 12, true},
	"series3-tint": {"#DDEEE2", 195, 10, true}, "series4-tint": {"#F7EBC2", 223, 3, true},
	"series5-tint": {"#E2E6EA", 254, 7, true}, "series6-tint": {"#E4E8ED", 254, 7, true},
	"mute-tint": {"#E8E1D3", 254, 7, true},
	"warning":   {"#B25E09", 172, 11, false}, "warning-tint": {"#FBE9D5", 223, 11, true},
	"series1": {"#C2185B", 161, 13, false}, "series2": {"#2456C8", 33, 12, false},
	"series3": {"#0E7A3E", 34, 10, false}, "series4": {"#8A6D00", 100, 3, false},
	"series5": {"#5A6472", 243, 7, false}, "series6": {"#6F7A8A", 244, 7, false},
	"track": {"#E8E1D3", 254, 8, true}, "cursor": {"#E8E1D3", 254, 8, true},
	"pill": {"#211D17", 16, 0, false}, "heat1": {"#EFEAE0", 255, 7, true},
	"heat2": {"#0B63CE", 27, 12, false}, "heat3": {"#0B7A45", 34, 10, false},
	"heat4": {"#B25E09", 172, 11, false}, "heat5": {"#C92A2A", 160, 9, false},
}

var amoledPalette = map[string]specRole{
	"canvas": {"#000000", 16, 0, true}, "panel": {"#000000", 16, 0, true},
	"surface": {"#000000", 16, 0, true}, "card": {"#000000", 16, 0, true},
	"fg": {"#FFFFFF", 231, 15, false}, "dim": {"#D8D8D8", 252, 7, false},
	"mute": {"#9A9A9A", 246, 7, false}, "edge": {"#3A3A3A", 236, 8, false},
	"accent": {"#8B7CFF", 141, 13, false}, "accent-bright": {"#C9BEFF", 189, 13, false},
	"accent-tint": {"#000000", 16, 0, true},
	"success":     {"#00E676", 46, 10, false}, "success-tint": {"#000000", 16, 0, true},
	"busy": {"#00E5E5", 50, 6, false}, "attention": {"#FFD54F", 221, 3, false},
	"info": {"#5EB2FF", 75, 12, false}, "error": {"#FF6B6B", 203, 9, false},
	"error-tint": {"#000000", 16, 0, true}, "busy-tint": {"#000000", 16, 0, true},
	"attention-tint": {"#000000", 16, 0, true}, "info-tint": {"#000000", 16, 0, true},
	"series1-tint": {"#000000", 16, 0, true}, "series2-tint": {"#000000", 16, 0, true},
	"series3-tint": {"#000000", 16, 0, true}, "series4-tint": {"#000000", 16, 0, true},
	"series5-tint": {"#000000", 16, 0, true}, "series6-tint": {"#000000", 16, 0, true},
	"mute-tint": {"#000000", 16, 0, true},
	"warning":   {"#FFB74D", 215, 11, false}, "warning-tint": {"#000000", 16, 0, true},
	"series1": {"#FF7BAC", 211, 13, false}, "series2": {"#7AA2FF", 111, 12, false},
	"series3": {"#69F0AE", 121, 10, false}, "series4": {"#FFE082", 228, 3, false},
	"series5": {"#C7D0DC", 189, 7, false}, "series6": {"#A9B7C9", 152, 12, false},
	"track": {"#141414", 233, 8, true}, "cursor": {"#141414", 233, 8, true},
	"pill": {"#FFFFFF", 231, 15, false}, "heat1": {"#000000", 16, 0, true},
	"heat2": {"#5EB2FF", 75, 12, false}, "heat3": {"#00E676", 46, 10, false},
	"heat4": {"#FFB74D", 215, 11, false}, "heat5": {"#FF6B6B", 203, 9, false},
}

func builtinPalette(name string) (map[string]specRole, bool) {
	if name == "dark" {
		return specPalette, true
	}
	p, ok := builtinThemes[name]
	return p, ok
}

func groundRole(name string) bool {
	switch name {
	case "canvas", "panel", "surface", "card", "track", "cursor", "heat1":
		return true
	}
	return strings.HasSuffix(name, "-tint")
}

func paletteFor(depth loom.Depth, roles map[string]specRole) *loom.Palette {
	out := make(map[string]color.Color, len(roles))
	for name, sr := range roles {
		if depth == loom.Color16 && sr.ground {
			continue
		}
		out[name] = depthColor(depth, sr)
	}
	return loom.NewPalette(depth, out)
}

func defaultPalette(depth loom.Depth) *loom.Palette { return paletteFor(depth, specPalette) }

var (
	themeLookupFn = os.LookupEnv
	themeFlag     string
	themeFileCfg  string
	themePreview  string
	themeWarn     string
	themeWarnSeen bool
)

func setThemeSources(flag, file string) {
	themeFlag, themeFileCfg, themePreview, themeWarn, themeWarnSeen = flag, file, "", "", false
	invalidateLoomTheme()
}

func setThemePreview(name string) { themePreview = name; invalidateLoomTheme() }

func themeValue(lookup func(string) (string, bool), flag, file string) (value, origin string) {
	if flag != "" {
		return flag, "flag"
	}
	if v, ok := lookup("MULTICATUI_THEME"); ok && v != "" {
		return v, "env"
	}
	if file != "" {
		return file, "file"
	}
	return "", "default"
}

func isThemePath(v string) bool { return strings.HasSuffix(v, ".json") || strings.Contains(v, "/") }

func themeDirs(lookup func(string) (string, bool), home, cwd string) []string {
	var dirs []string
	if v, ok := lookup("MULTICATUI_THEMES_DIR"); ok && v != "" {
		dirs = append(dirs, v)
	}
	base, _ := lookup("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(home, ".config")
	}
	dirs = append(dirs, filepath.Join(base, "multicatui", "themes"))
	if cwd != "" {
		dirs = append(dirs, filepath.Join(cwd, ".multica", "themes"))
	}
	if home != "" {
		dirs = append(dirs, filepath.Join(home, ".multica", "themes"))
	}
	return dirs
}

func findThemeFile(name string, lookup func(string) (string, bool), home, cwd string) (string, bool) {
	for _, d := range themeDirs(lookup, home, cwd) {
		p := filepath.Join(d, name+".json")
		if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
			return p, true
		}
	}
	return "", false
}

func loadThemeByValue(value string, lookup func(string) (string, bool), home, cwd string) (map[string]specRole, string) {
	if value == "" {
		return specPalette, ""
	}
	if isThemePath(value) {
		roles, warn, err := loadThemeFile(value, lookup, home, cwd, map[string]bool{})
		if err != nil {
			return specPalette, fmt.Sprintf("theme %q: %v → dark", value, err)
		}
		return roles, warn
	}
	if p, ok := builtinPalette(value); ok {
		if _, found := findThemeFile(value, lookup, home, cwd); found {
			return p, fmt.Sprintf("theme %q: file shadowed by built-in", value)
		}
		return p, ""
	}
	if path, found := findThemeFile(value, lookup, home, cwd); found {
		roles, warn, err := loadThemeFile(path, lookup, home, cwd, map[string]bool{})
		if err != nil {
			return specPalette, fmt.Sprintf("theme %q: %v → dark", value, err)
		}
		return roles, warn
	}
	return specPalette, fmt.Sprintf("theme %q: unknown theme → dark", value)
}

type themeFile struct {
	Name  string            `json:"name"`
	Base  string            `json:"base"`
	Roles map[string]string `json:"roles"`
}

// maxThemeSize bounds a theme file read (PRIV-356): View must not
// block on a FIFO/device theme or OOM on a runaway file.
const maxThemeSize = 1 << 20

type cachedTheme struct {
	mod, size int64
	roles     map[string]specRole
	warn      string
	err       error
}

var (
	themeFileCache   = map[string]cachedTheme{}
	themeFileCacheMu sync.Mutex
)

func loadThemeFile(path string, lookup func(string) (string, bool), home, cwd string, seen map[string]bool) (map[string]specRole, string, error) {
	abs := path
	if !filepath.IsAbs(abs) && cwd != "" {
		abs = filepath.Join(cwd, path)
	}
	if seen[abs] {
		return nil, "", fmt.Errorf("base cycle at %s", path)
	}
	seen[abs] = true
	if info, err := os.Stat(abs); err != nil {
		return nil, "", err
	} else if !info.Mode().IsRegular() {
		return nil, "", fmt.Errorf("theme %s: not a regular file", abs)
	}
	f, err := os.Open(abs)
	if err != nil {
		return nil, "", err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, "", err
	}
	if !info.Mode().IsRegular() {
		return nil, "", fmt.Errorf("theme %s: not a regular file", abs)
	}
	themeFileCacheMu.Lock()
	if c, ok := themeFileCache[abs]; ok && c.mod == info.ModTime().UnixNano() && c.size == info.Size() {
		themeFileCacheMu.Unlock()
		return c.roles, c.warn, c.err
	}
	themeFileCacheMu.Unlock()
	data, err := io.ReadAll(io.LimitReader(f, maxThemeSize+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxThemeSize {
		return nil, "", fmt.Errorf("theme %s exceeds %d bytes", abs, maxThemeSize)
	}
	roles, warn, err := parseThemeFile(data, lookup, home, cwd, seen, abs)
	// Only cache base-less files: a cached leaf would keep showing
	// the old base palette after the base file changes.
	var probe struct {
		Base string `json:"base"`
	}
	if json.Unmarshal(data, &probe) == nil && probe.Base == "" {
		themeFileCacheMu.Lock()
		themeFileCache[abs] = cachedTheme{mod: info.ModTime().UnixNano(), size: info.Size(), roles: roles, warn: warn, err: err}
		themeFileCacheMu.Unlock()
	}
	return roles, warn, err
}

func parseThemeFile(data []byte, lookup func(string) (string, bool), home, cwd string, seen map[string]bool, abs string) (map[string]specRole, string, error) {
	_ = abs
	var tf themeFile
	if err := json.Unmarshal(data, &tf); err != nil {
		return nil, "", err
	}
	baseName := tf.Base
	if baseName == "" {
		baseName = "dark"
	}
	var base map[string]specRole
	var warn string
	var err error
	if p, ok := builtinPalette(baseName); ok {
		base = p
	} else if isThemePath(baseName) {
		base, warn, err = loadThemeFile(baseName, lookup, home, cwd, seen)
		if err != nil {
			return nil, "", fmt.Errorf("base %q: %w", baseName, err)
		}
	} else if bp, found := findThemeFile(baseName, lookup, home, cwd); found {
		base, warn, err = loadThemeFile(bp, lookup, home, cwd, seen)
		if err != nil {
			return nil, "", fmt.Errorf("base %q: %w", baseName, err)
		}
	} else {
		return nil, "", fmt.Errorf("unknown base %q", baseName)
	}
	roles := make(map[string]specRole, len(base))
	for k, v := range base {
		roles[k] = v
	}
	for name, hex := range tf.Roles {
		if _, ok := specPalette[name]; !ok {
			if warn != "" {
				warn += "; "
			}
			warn += fmt.Sprintf("unknown role %q", name)
			continue
		}
		r, g, b, err := parseHex(hex)
		if err != nil {
			return nil, "", fmt.Errorf("role %q: %w", name, err)
		}
		roles[name] = specRole{hex: strings.ToUpper(hex), idx: nearest256(r, g, b), basic: nearestBasic(r, g, b), ground: groundRole(name)}
	}
	return roles, warn, nil
}

func parseHex(s string) (int, int, int, error) {
	if !strings.HasPrefix(s, "#") || len(s) != 7 {
		return 0, 0, 0, fmt.Errorf("bad hex %q", s)
	}
	s = strings.TrimPrefix(s, "#")
	v, err := strconv.ParseUint(s, 16, 32)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("bad hex %q", "#"+s)
	}
	return int(v >> 16), int(v>>8) & 0xff, int(v) & 0xff, nil
}

func nearest256(r, g, b int) uint8 {
	best, bestD := uint8(16), math.MaxFloat64
	for i := 0; i < 256; i++ {
		cr, cg, cb := ansi256RGB(i)
		d := float64((r-cr)*(r-cr) + (g-cg)*(g-cg) + (b-cb)*(b-cb))
		if d < bestD {
			best, bestD = uint8(i), d
		}
	}
	return best
}

func ansi256RGB(i int) (int, int, int) {
	if i < 16 {
		basic := [16][3]int{{0, 0, 0}, {205, 0, 0}, {0, 205, 0}, {205, 205, 0}, {0, 0, 238}, {205, 0, 205}, {0, 205, 205}, {229, 229, 229}, {127, 127, 127}, {255, 0, 0}, {0, 255, 0}, {255, 255, 0}, {92, 92, 255}, {255, 0, 255}, {0, 255, 255}, {255, 255, 255}}
		return basic[i][0], basic[i][1], basic[i][2]
	}
	if i < 232 {
		j := i - 16
		levels := []int{0, 95, 135, 175, 215, 255}
		return levels[j/36], levels[(j%36)/6], levels[j%6]
	}
	v := 8 + (i-232)*10
	return v, v, v
}

func nearestBasic(r, g, b int) int {
	best, bestD := 0, math.MaxFloat64
	for i := 0; i < 16; i++ {
		cr, cg, cb := ansi256RGB(i)
		d := float64((r-cr)*(r-cr) + (g-cg)*(g-cg) + (b-cb)*(b-cb))
		if d < bestD {
			best, bestD = i, d
		}
	}
	return best
}

func themePaletteFor(depth loom.Depth, mono bool, lookup func(string) (string, bool), flag, file, home, cwd string) *loom.Palette {
	if mono {
		return loom.NewPalette(loom.Color16, nil)
	}
	if flag == "" {
		if v, ok := lookup("MULTICATUI_THEME"); ok && v != "" && !strings.HasSuffix(v, ".json") {
			if _, err := os.Stat(v); err == nil {
				if loaded, _, err := loadLegacy(v); err == nil {
					return loom.NewPalette(depth, loomRoles(loaded))
				}
			}
		}
	}
	value := flag
	if value == "" {
		if v, ok := lookup("MULTICATUI_THEME"); ok && v != "" {
			value = v
		} else if file != "" {
			value = file
		}
	}
	roles, warn := loadThemeByValue(value, lookup, home, cwd)
	if warn != "" && themeWarn == "" {
		themeWarn, themeWarnSeen = warn, false
	}
	return paletteFor(depth, roles)
}

func customThemeNames(lookup func(string) (string, bool), home, cwd string) []string {
	seen := map[string]bool{"dark": true, "light": true, "amoled": true}
	var names []string
	for _, d := range themeDirs(lookup, home, cwd) {
		entries, err := os.ReadDir(d)
		if err != nil {
			continue
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
				continue
			}
			name := strings.TrimSuffix(e.Name(), ".json")
			if !seen[name] {
				seen[name] = true
				names = append(names, name)
			}
		}
	}
	sort.Strings(names)
	return names
}

type themeItem struct {
	name   string
	source string
}

func themeItems(lookup func(string) (string, bool), home, cwd string) []themeItem {
	items := []themeItem{{"dark", "built-in"}, {"light", "built-in"}, {"amoled", "built-in"}}
	for _, n := range customThemeNames(lookup, home, cwd) {
		src := "~"
		if p, ok := findThemeFile(n, lookup, home, cwd); ok {
			src = "~ " + filepath.Dir(p)
		}
		items = append(items, themeItem{n, src})
	}
	return items
}
