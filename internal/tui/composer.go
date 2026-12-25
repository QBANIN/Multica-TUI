package tui

import (
	"bytes"
	"fmt"
	"mime"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/QBANIN/multicatui/internal/api"
)

// Chip status mirrors the spec: pending, uploading (↑), failed (!),
// uploaded. Removed chips never reach the API.
type chipStatus int

const (
	chipPending chipStatus = iota
	chipUploading
	chipUploaded
	chipFailed
)

// AttachmentChip is one attachment in the composer: the local file plus,
// after upload, the server Attachment. Name/Size/ContentType describe
// the local file so a chip renders before (and without) upload.
type AttachmentChip struct {
	Path        string
	Name        string
	Size        int64
	ContentType string
	Status      chipStatus
	Attachment  api.Attachment
}

func (c AttachmentChip) IsImage() bool { return strings.HasPrefix(c.ContentType, "image/") }

// Label renders the chip exactly as the spec shows it, plain text so
// NO_COLOR and narrow terminals read it the same way.
func (c AttachmentChip) Label() string {
	kind := "file"
	if c.IsImage() {
		kind = "img"
	}
	mark := ""
	switch c.Status {
	case chipUploading:
		mark = " " + (func() string {
			if iconMode() == "unicode" {
				return "↑"
			}
			return "^"
		})()
	case chipFailed:
		mark = " !"
	}
	typ := c.ContentType
	if c.Attachment.ContentType != "" {
		typ = c.Attachment.ContentType
	}
	return fmt.Sprintf("[%s] %s · %s · %s%s", kind, c.Name, formatSize(c.Size), typ, mark)
}

// formatSize renders bytes as B / KiB / MiB, one decimal above B.
func formatSize(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1<<20:
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	default:
		return fmt.Sprintf("%.1f MiB", float64(n)/(1<<20))
	}
}

// ComposerState is the attachment half of the one composer component
// shared by issue comments and (PRIV-113) chat. The text half stays a
// textarea.Model on Model; this state is pure apart from stat'ing files.
type ComposerState struct {
	Chips      []AttachmentChip
	ChipCursor int // selected chip for x/Del, Alt+←/→ and mouse
}

// Empty reports whether sending is blocked: no text and no chips.
func (c *ComposerState) Empty(body string) bool {
	return strings.TrimSpace(body) == "" && len(c.Chips) == 0
}

func (c *ComposerState) AttachmentIDs() []string {
	ids := make([]string, 0, len(c.Chips))
	for _, ch := range c.Chips {
		if ch.Status == chipUploaded && ch.Attachment.ID != "" {
			ids = append(ids, ch.Attachment.ID)
		}
	}
	return ids
}

func (c *ComposerState) AllUploaded() bool {
	for _, ch := range c.Chips {
		if ch.Status != chipUploaded {
			return false
		}
	}
	return true
}

// NextPending returns the index of the first chip still to upload.
func (c *ComposerState) NextPending() int {
	for i, ch := range c.Chips {
		if ch.Status == chipPending || ch.Status == chipFailed {
			return i
		}
	}
	return -1
}

func (c *ComposerState) Reset() {
	c.Chips, c.ChipCursor = nil, 0
}

func (c *ComposerState) ClampCursor() {
	if c.ChipCursor < 0 {
		c.ChipCursor = 0
	}
	if c.ChipCursor >= len(c.Chips) {
		c.ChipCursor = len(c.Chips) - 1
	}
	if len(c.Chips) == 0 {
		c.ChipCursor = 0
	}
}

// ValidateAttachment stats path and builds a pending chip, rejecting
// missing files, directories and files over api.MaxUploadSize.
func ValidateAttachment(path string) (AttachmentChip, error) {
	info, err := os.Stat(path)
	if err != nil {
		return AttachmentChip{}, fmt.Errorf("attachment %q: %w", path, err)
	}
	if info.IsDir() {
		return AttachmentChip{}, fmt.Errorf("attachment %q is a directory", path)
	}
	if info.Size() > api.MaxUploadSize {
		return AttachmentChip{}, fmt.Errorf("attachment %q is %s, over the %s limit", path, formatSize(info.Size()), formatSize(api.MaxUploadSize))
	}
	ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(path)))
	if ct == "" {
		ct = "application/octet-stream"
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	return AttachmentChip{Path: abs, Name: filepath.Base(path), Size: info.Size(), ContentType: ct, Status: chipPending}, nil
}

// Add validates and appends path, rejecting duplicates by absolute path.
// The composer stays open on error; the caller surfaces the message.
func (c *ComposerState) Add(path string) error {
	chip, err := ValidateAttachment(path)
	if err != nil {
		return err
	}
	for _, ch := range c.Chips {
		if ch.Path == chip.Path {
			return fmt.Errorf("duplicate attachment %q", chip.Name)
		}
	}
	c.Chips = append(c.Chips, chip)
	return nil
}

// Remove drops the chip at idx and keeps the cursor in range.
func (c *ComposerState) Remove(idx int) bool {
	if idx < 0 || idx >= len(c.Chips) {
		return false
	}
	c.Chips = append(c.Chips[:idx], c.Chips[idx+1:]...)
	c.ClampCursor()
	return true
}

// Move swaps the chip at idx with its neighbour in delta direction.
func (c *ComposerState) Move(idx, delta int) bool {
	j := idx + delta
	if idx < 0 || j < 0 || j >= len(c.Chips) {
		return false
	}
	c.Chips[idx], c.Chips[j] = c.Chips[j], c.Chips[idx]
	c.ChipCursor = j
	return true
}

// ExpandPath resolves ~/… and file:// URLs to a filesystem path.
func ExpandPath(p string) string {
	p = strings.TrimSpace(p)
	if strings.HasPrefix(p, "file://") {
		p = strings.TrimPrefix(p, "file://")
	}
	if p == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			p = home
		}
	} else if strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, strings.TrimPrefix(p, "~/"))
		}
	}
	return p
}

// SingleFilePath reports whether s is one line naming an existing
// regular file. Multi-line pastes are always text, never attachments.
func SingleFilePath(s string) (string, bool) {
	if strings.ContainsAny(s, "\n\r") {
		return "", false
	}
	p := ExpandPath(s)
	if p == "" {
		return "", false
	}
	info, err := os.Stat(p)
	if err != nil || info.IsDir() {
		return "", false
	}
	return p, true
}

// pickerEntry is one row of the terminal file picker.
type pickerEntry struct {
	Name  string
	Path  string
	IsDir bool
}

// ListPicker lists dir: directories first, then files, both sorted,
// hidden entries skipped. A ".." row (parent) is included unless at root.
func ListPicker(dir string) ([]pickerEntry, error) {
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			dir = "."
		} else {
			dir = home
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []pickerEntry
	if parent := filepath.Dir(dir); parent != dir {
		out = append(out, pickerEntry{Name: "..", Path: parent, IsDir: true})
	}
	var dirs, files []pickerEntry
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		ent := pickerEntry{Name: e.Name(), Path: filepath.Join(dir, e.Name()), IsDir: e.IsDir()}
		if ent.IsDir {
			dirs = append(dirs, ent)
		} else {
			files = append(files, ent)
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return dirs[i].Name < dirs[j].Name })
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return append(out, append(dirs, files...)...), nil
}

// ClipboardImageCommand picks the clipboard helper for this platform:
// MULTICATUI_CLIPBOARD_IMAGE_CMD wins, then wl-paste / xclip / pbpaste
// (whichever is on PATH). It returns nil when none is available.
func ClipboardImageCommand() []string {
	if cmd := strings.TrimSpace(os.Getenv("MULTICATUI_CLIPBOARD_IMAGE_CMD")); cmd != "" {
		return strings.Fields(cmd)
	}
	candidates := [][]string{}
	switch runtime.GOOS {
	case "darwin":
		candidates = [][]string{{"pbpaste"}}
	default:
		candidates = [][]string{
			{"wl-paste", "--type", "image/png"},
			{"xclip", "-selection", "clipboard", "-t", "image/png", "-o"},
		}
	}
	for _, c := range candidates {
		if _, err := exec.LookPath(c[0]); err == nil {
			return c
		}
	}
	return nil
}

// ClipboardImagePath runs the clipboard helper and writes its bytes to a
// temp file, returning the path. No helper means an error the composer
// surfaces as a notice; the composer stays open.
func ClipboardImagePath() (string, error) {
	cmd := ClipboardImageCommand()
	if cmd == nil {
		return "", fmt.Errorf("clipboard image unavailable — use `a` or paste a path")
	}
	out, err := exec.Command(cmd[0], cmd[1:]...).Output()
	if err != nil || len(out) < 8 || !bytes.Equal(out[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}) {
		return "", fmt.Errorf("clipboard image unavailable — use `a` or paste a path")
	}
	f, err := os.CreateTemp("", "multicatui-clipboard-*.png")
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := f.Write(out); err != nil {
		return "", err
	}
	return f.Name(), nil
}
