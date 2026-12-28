package tui

import (
	"context"
	"fmt"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// execCommand is exec.Command, a var for tests.
var execCommand = exec.Command

// DownloadFunc fetches an attachment's bytes (thumbnail first when set).
type DownloadFunc func(ctx context.Context, att api.Attachment) ([]byte, error)

// OpenFunc opens a downloaded file at path externally.
type OpenFunc func(path string, att api.Attachment) error

// SaveFunc writes bytes to the downloads dir and returns the path.
type SaveFunc func(name string, data []byte) (string, error)

type previewLoadedMsg struct {
	index int
	data  []byte
	err   error
}

type previewOpenedMsg struct {
	path string
	err  error
}

type previewSavedMsg struct {
	path string
	err  error
}

type previewState struct {
	open      bool
	transient bool // o/d from the feed: close again on the result msg
	atts      []api.Attachment
	index     int
	origin    int // feed cursor to restore on close
	loading   bool
	err       error
	data      []byte
	img       image.Image
	decodeErr error
	proto     ImageProtocol
	zoom      int // percent, 50..150 step 25
	panX      int
	panY      int
	focusPane bool
	textLines []string
	textOff   int
	render    []string // pane lines, computed on load/resize/zoom/pan
	kittyID   int
}

func (m Model) currentAtt() api.Attachment {
	if !m.preview.open || m.preview.index < 0 || m.preview.index >= len(m.preview.atts) {
		return api.Attachment{}
	}
	return m.preview.atts[m.preview.index]
}

// openPreview opens the preview overlay for atts[index] and loads it.
func (m Model) openPreview(atts []api.Attachment, index int) (Model, tea.Cmd) {
	if len(atts) == 0 || index < 0 || index >= len(atts) {
		return m, nil
	}
	m.preview = previewState{
		open: true, atts: atts, index: index, origin: m.detailCursor,
		loading: true, proto: DetectImageProtocol(os.Getenv, m.width),
		zoom: 100, kittyID: 1,
	}
	m.previewClear = ""
	return m, m.previewLoadCmd()
}

func (m Model) previewLoadCmd() tea.Cmd {
	att, dl := m.currentAtt(), m.download
	if dl == nil {
		return func() tea.Msg {
			return previewLoadedMsg{index: m.preview.index, err: fmt.Errorf("no download function")}
		}
	}
	idx := m.preview.index
	return func() tea.Msg {
		data, err := dl(context.Background(), att)
		return previewLoadedMsg{index: idx, data: data, err: err}
	}
}

func (m Model) applyPreviewLoaded(msg previewLoadedMsg) (Model, tea.Cmd) {
	if !m.preview.open || msg.index != m.preview.index {
		return m, nil
	}
	m.preview.loading, m.preview.err, m.preview.data = false, msg.err, msg.data
	m.preview.img, m.preview.decodeErr, m.preview.textLines = nil, nil, nil
	if msg.err == nil {
		att := m.currentAtt()
		switch {
		case att.IsImage():
			m.preview.img, m.preview.decodeErr = DecodeImage(msg.data)
		case att.IsHTML() && int64(len(msg.data)) <= 64<<10:
			// Terminal fallback: strip markup, keep readable text.
			m.preview.textLines = strings.Split(htmlText(string(msg.data)), "\n")
		case att.IsText() && int64(len(msg.data)) <= 64<<10:
			m.preview.textLines = strings.Split(string(msg.data), "\n")
		}
	}
	m.preview.panX, m.preview.panY, m.preview.textOff = 0, 0, 0
	m.renderPreview()
	return m, nil
}

// renderPreview recomputes the bounded pane lines for the current
// protocol/zoom/pan. Called on load, resize, zoom and pan.
func (m *Model) renderPreview() {
	if !m.preview.open {
		return
	}
	pw, ph := PreviewPaneSize(m.width, m.height)
	att := m.currentAtt()
	switch {
	case m.preview.loading:
		m.preview.render = []string{"Loading… " + att.Filename}
	case m.preview.err != nil:
		m.preview.render = []string{"! " + m.preview.err.Error(), "r retry · o open · Esc back"}
	case m.preview.proto == ProtocolNone:
		m.preview.render = []string{AttachmentRow(att, pw, true), "o open externally · d download · Esc back"}
	case m.preview.textLines != nil:
		off := m.preview.textOff
		if off < 0 {
			off = 0
		}
		if off > len(m.preview.textLines) {
			off = len(m.preview.textLines)
		}
		m.preview.render = nil
		for _, l := range m.preview.textLines[off:min(off+ph, len(m.preview.textLines))] {
			m.preview.render = append(m.preview.render, truncateRunes(l, pw))
		}
	case m.preview.img != nil:
		zoomedW, zoomedH := pw*m.preview.zoom/100, ph*m.preview.zoom/100
		if zoomedW < 1 {
			zoomedW = 1
		}
		if zoomedH < 1 {
			zoomedH = 1
		}
		// Pan offsets are clamped against the zoomed (virtual) size.
		maxX := max(0, zoomedW-pw)
		maxY := max(0, zoomedH-ph)
		if m.preview.panX > maxX {
			m.preview.panX = maxX
		}
		if m.preview.panY > maxY {
			m.preview.panY = maxY
		}
		// Render at the zoomed size; pan crops the window (zoom > 100).
		rpW, rpH, src := pw, ph, m.preview.img
		switch m.preview.proto {
		case ProtocolKitty:
			src = ZoomPanImage(m.preview.img, pw, ph, m.preview.zoom, m.preview.panX, m.preview.panY, 8, 16)
		case ProtocolSixel:
			src = ZoomPanImage(m.preview.img, pw, ph, m.preview.zoom, m.preview.panX, m.preview.panY, 1, 6)
		default: // HalfBlock
			src = ZoomPanImage(m.preview.img, pw, ph, m.preview.zoom, m.preview.panX, m.preview.panY, 1, 2)
		}
		if m.preview.zoom < 100 {
			rpW, rpH = max(1, pw*m.preview.zoom/100), max(1, ph*m.preview.zoom/100)
		}
		switch m.preview.proto {
		case ProtocolKitty:
			m.preview.render = KittyRender(src, rpW, rpH, m.preview.kittyID)
		case ProtocolSixel:
			m.preview.render = SixelRender(src, rpW, rpH)
		default: // HalfBlock
			m.preview.render = HalfBlockLines(src, rpW, rpH)
		}
	default:
		msg := "No preview: " + att.ContentType
		if m.preview.decodeErr != nil {
			msg += " (" + m.preview.decodeErr.Error() + ")"
		}
		m.preview.render = []string{msg, "o open externally · d download · Esc back"}
	}
}

func (m Model) closePreview() (Model, tea.Cmd) {
	if m.preview.proto == ProtocolKitty {
		m.previewClear = KittyDelete(m.preview.kittyID)
	}
	m.preview.open = false
	m.detailCursor = m.preview.origin
	m.clampDetailCursor()
	return m, func() tea.Msg { return previewClearedMsg{} }
}

type previewClearedMsg struct{}

func (m Model) previewSelect(index int) (Model, tea.Cmd) {
	if index < 0 || index >= len(m.preview.atts) {
		return m, nil
	}
	m.preview.index, m.preview.loading, m.preview.err = index, true, nil
	m.preview.zoom, m.preview.panX, m.preview.panY, m.preview.focusPane = 100, 0, 0, false
	m.preview.data, m.preview.img, m.preview.textLines = nil, nil, nil
	return m, m.previewLoadCmd()
}

func (m Model) handlePreviewKey(msg tea.KeyMsg) (Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "esc":
		return m.closePreview()
	case "q":
		return m, tea.Quit
	case "o":
		return m, m.openExternalCmd()
	case "d":
		return m, m.downloadFileCmd()
	case "r":
		if m.preview.err != nil || m.preview.decodeErr != nil {
			return m.previewSelect(m.preview.index)
		}
	case "tab", "shift+tab":
		if m.preview.proto != ProtocolNone && m.preview.img != nil {
			m.preview.focusPane = !m.preview.focusPane
		}
	case "enter", "v":
		if !m.preview.focusPane {
			return m.previewSelect(m.preview.index)
		}
	}
	if m.preview.focusPane && m.preview.img != nil {
		switch key {
		case "left", "h":
			m.preview.panX--
		case "right", "l":
			m.preview.panX++
		case "up", "k":
			m.preview.panY--
		case "down", "j":
			m.preview.panY++
		case "+", "=":
			m.preview.zoom = min(150, m.preview.zoom+25)
		case "-":
			m.preview.zoom = max(50, m.preview.zoom-25)
		case "0":
			m.preview.zoom, m.preview.panX, m.preview.panY = 100, 0, 0
		default:
			return m, nil
		}
		m.renderPreview()
		return m, nil
	}
	switch key {
	case "left", "h":
		if m.preview.textLines == nil {
			return m.previewSelect(max(0, m.preview.index-1))
		}
	case "right", "l":
		if m.preview.textLines == nil {
			return m.previewSelect(min(len(m.preview.atts)-1, m.preview.index+1))
		}
	case "up", "k":
		if m.preview.textLines != nil {
			if m.preview.textOff > 0 {
				m.preview.textOff--
				m.renderPreview()
			}
		} else {
			return m.previewSelect(max(0, m.preview.index-1))
		}
	case "down", "j":
		if m.preview.textLines != nil {
			if m.preview.textOff < len(m.preview.textLines)-1 {
				m.preview.textOff++
				m.renderPreview()
			}
		} else {
			return m.previewSelect(min(len(m.preview.atts)-1, m.preview.index+1))
		}
	case "g", "home":
		return m.previewSelect(0)
	case "G", "end":
		return m.previewSelect(len(m.preview.atts) - 1)
	case "pgup", "ctrl+u":
		return m.previewSelect(max(0, m.preview.index-5))
	case "pgdn", "pgdown", "ctrl+d":
		return m.previewSelect(min(len(m.preview.atts)-1, m.preview.index+5))
	}
	return m, nil
}

func (m Model) openExternalCmd() tea.Cmd {
	att, dl, op := m.currentAtt(), m.download, m.openFn
	if dl == nil || op == nil {
		return func() tea.Msg { return previewOpenedMsg{err: fmt.Errorf("no download/open function")} }
	}
	return func() tea.Msg {
		data, err := dl(context.Background(), att)
		if err != nil {
			return previewOpenedMsg{err: err}
		}
		path, err := writeTempAttachment(att, data)
		if err != nil {
			return previewOpenedMsg{err: err}
		}
		return previewOpenedMsg{path: path, err: op(path, att)}
	}
}

func (m Model) downloadFileCmd() tea.Cmd {
	att, dl, save := m.currentAtt(), m.download, m.saveFn
	if dl == nil || save == nil {
		return func() tea.Msg { return previewSavedMsg{err: fmt.Errorf("no download/save function")} }
	}
	return func() tea.Msg {
		data, err := dl(context.Background(), att)
		if err != nil {
			return previewSavedMsg{err: err}
		}
		path, err := save(att.Filename, data)
		return previewSavedMsg{path: path, err: err}
	}
}

// htmlText renders an HTML document as plain terminal text: block
// elements become line breaks, tags and comments are dropped, a few
// entities unescaped. Good enough for a preview; o opens it externally.
func htmlText(s string) string {
	var b strings.Builder
	inTag := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '<':
			inTag = true
			if i+1 < len(s) && s[i+1] == '!' { // comment/doctype: skip to >
				for i++; i+1 < len(s) && !(s[i] == '-' && s[i+1] == '>'); i++ {
				}
				i++
				inTag = false
			}
		case c == '>' && inTag:
			inTag = false
			// Block-level closers/openers start a new line.
			if start := strings.LastIndexFunc(s[:i], func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' || r == '<' }); start >= 0 {
				tag := strings.ToLower(s[start+1 : i])
				if strings.HasPrefix(tag, "/p") || strings.HasPrefix(tag, "/div") || strings.HasPrefix(tag, "/h") || strings.HasPrefix(tag, "/li") || strings.HasPrefix(tag, "/tr") || tag == "br" || strings.HasPrefix(tag, "br ") {
					b.WriteByte('\n')
				}
			}
		case !inTag:
			switch {
			case strings.HasPrefix(s[i:], "&amp;"):
				b.WriteByte('&')
				i += 4
			case strings.HasPrefix(s[i:], "&lt;"):
				b.WriteByte('<')
				i += 3
			case strings.HasPrefix(s[i:], "&gt;"):
				b.WriteByte('>')
				i += 3
			case strings.HasPrefix(s[i:], "&quot;"):
				b.WriteByte('"')
				i += 5
			case strings.HasPrefix(s[i:], "&#39;"):
				b.WriteByte('\'')
				i += 4
			case strings.HasPrefix(s[i:], "&apos;"):
				b.WriteByte('\'')
				i += 5
			case strings.HasPrefix(s[i:], "&nbsp;"):
				b.WriteByte(' ')
				i += 5
			default:
				b.WriteByte(c)
			}
		}
	}
	// Collapse runs of blank lines.
	lines := strings.Split(b.String(), "\n")
	var out []string
	blank := false
	for _, l := range lines {
		l = strings.TrimRight(l, " \t")
		if l == "" {
			if blank {
				continue
			}
			blank = true
		} else {
			blank = false
		}
		out = append(out, l)
	}
	return strings.Trim(strings.Join(out, "\n"), "\n")
}

// writeTempAttachment writes bytes to $TMPDIR/multicatui-<id>-<name>
// with the name sanitised, overwriting only the same id.
func writeTempAttachment(att api.Attachment, data []byte) (string, error) {
	name := filepath.Base(att.Filename)
	if name == "" || name == "." || name == "/" {
		name = "attachment"
	}
	path := filepath.Join(os.TempDir(), "multicatui-"+att.ID+"-"+name)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return "", fmt.Errorf("write temp %s: %w", path, err)
	}
	return path, nil
}

// OpenExternal runs $MULTICATUI_OPEN, then $EDITOR for text, then
// xdg-open/open/start. Errors are returned, never fatal.
func OpenExternal(path string, att api.Attachment) error {
	if cmd := os.Getenv("MULTICATUI_OPEN"); cmd != "" {
		return runOpen(cmd, path)
	}
	if att.IsText() && os.Getenv("EDITOR") != "" {
		return runOpen(os.Getenv("EDITOR"), path)
	}
	switch runtime.GOOS {
	case "darwin":
		return runOpen("open", path)
	case "windows":
		return runOpen("start", path)
	default:
		return runOpen("xdg-open", path)
	}
}

func runOpen(cmd, path string) error {
	parts := strings.Fields(cmd)
	if len(parts) == 0 {
		return fmt.Errorf("empty open command")
	}
	c := execCommand(parts[0], append(parts[1:], path)...)
	return c.Run()
}

// SaveDownload writes data under ~/Downloads ($XDG_DOWNLOAD_DIR),
// suffixing -1, -2, … on collision.
func SaveDownload(name string, data []byte) (string, error) {
	dir := os.Getenv("XDG_DOWNLOAD_DIR")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, "Downloads")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create downloads dir: %w", err)
	}
	base := filepath.Base(name)
	if base == "" || base == "." || base == "/" {
		base = "attachment"
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 0; ; i++ {
		cand := base
		if i > 0 {
			cand = fmt.Sprintf("%s-%d%s", stem, i, ext)
		}
		path := filepath.Join(dir, cand)
		if _, err := os.Stat(path); err == nil {
			continue
		} else if !os.IsNotExist(err) {
			return "", fmt.Errorf("stat %s: %w", path, err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			return "", fmt.Errorf("write %s: %w", path, err)
		}
		return path, nil
	}
}

// previewLayout returns the body lines for the preview overlay and the
// hit-test rectangles for mouse handling.
type previewRect struct {
	x0, x1, y0, y1 int // inclusive y in body coords, x in runes
}

type previewLayout struct {
	list previewRect
	pane previewRect
}

func (m Model) previewBodyLines(width, height int) ([]string, previewLayout) {
	att := m.currentAtt()
	header := "← " + screenTitle(m.currentScreen)
	if att.Filename != "" {
		header += " · " + att.Filename
	}
	header += " · " + m.preview.proto.String()
	if m.preview.img != nil {
		header += fmt.Sprintf(" · %d%%", m.preview.zoom)
	}
	lines := []string{truncateRunes(header, width)}
	lay := previewLayout{}
	listLines := make([]string, 0, len(m.preview.atts))
	for i, a := range m.preview.atts {
		name := a.Filename
		if name == "" {
			name = a.ID
		}
		if i == m.preview.index {
			name = "> " + name
		}
		listLines = append(listLines, name)
	}
	// Body rows after the header, bounded by height.
	avail := height - 1
	if avail < 1 {
		avail = 1
	}
	if width >= 80 {
		// Side list (32 cols) right, pane left.
		listW := 32
		pw, _ := PreviewPaneSize(width, height)
		_ = pw
		lay.list = previewRect{x0: width - listW, x1: width - 1, y0: 1, y1: min(avail, 1+len(listLines))}
		lay.pane = previewRect{x0: 0, x1: width - listW - 2, y0: 1, y1: avail}
		for i := 0; i < avail && i < len(m.preview.render); i++ {
			left := m.preview.render[i]
			var right string
			if i < len(listLines) {
				right = listLines[i]
			}
			lines = append(lines, joinPreviewCols(left, right, width-listW-2, listW))
		}
		for i := len(m.preview.render); i < len(listLines) && len(lines)-1 < avail; i++ {
			lines = append(lines, strings.Repeat(" ", width-32-2)+truncateRunes(listLines[i], 32))
		}
	} else {
		// Stacked: up to 5 list rows, then the pane.
		shown := min(5, len(listLines))
		lay.list = previewRect{x0: 0, x1: width - 1, y0: 1, y1: min(avail, shown)}
		lay.pane = previewRect{x0: 0, x1: width - 1, y0: 1 + shown, y1: avail}
		for _, l := range listLines[:shown] {
			lines = append(lines, truncateRunes(l, width))
		}
		for _, l := range m.preview.render {
			if len(lines)-1 >= avail {
				break
			}
			lines = append(lines, l)
		}
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return lines, lay
}

func joinPreviewCols(left, right string, leftW, rightW int) string {
	// Pad by visible width only: escape sequences (half-block colours,
	// Kitty APC, Sixel) occupy no cells, so rune-counting would truncate
	// the graphic line mid-escape.
	pad := leftW - cellWidth(left)
	if pad < 0 {
		pad = 0
	}
	return left + strings.Repeat(" ", pad) + "  " + truncateRunes(right, rightW)
}

func (m Model) previewFooter(width int) string {
	if m.preview.loading {
		return "Loading… · Esc back"
	}
	if m.preview.focusPane {
		return "←/→/↑/↓ pan · +/− zoom · 0 fit · Tab list · o open · d download · Esc back"
	}
	return "↑/↓ j/k select · Enter preview · o open · d download · r retry · Tab pane · Esc back"
}

func (m Model) handlePreviewMouse(msg tea.MouseMsg) (Model, tea.Cmd) {
	if msg.Button == tea.MouseButtonWheelUp || msg.Button == tea.MouseButtonWheelDown {
		delta := 1
		if msg.Button == tea.MouseButtonWheelUp {
			delta = -1
		}
		if m.preview.focusPane && m.preview.img != nil {
			m.preview.panY += delta
			m.renderPreview()
		} else {
			return m.previewSelect(m.preview.index + delta)
		}
		return m, nil
	}
	if msg.Button != tea.MouseButtonLeft {
		return m, nil
	}
	_, lay := m.previewBodyLines(m.width, m.height)
	y := msg.Y - m.bodyTop()
	if y >= lay.pane.y0 && y <= lay.pane.y1 && msg.X >= lay.pane.x0 && msg.X <= lay.pane.x1 {
		if m.preview.proto != ProtocolNone && m.preview.img != nil {
			m.preview.focusPane = true
		}
		return m, nil
	}
	if y >= lay.list.y0 && y <= lay.list.y1 && msg.X >= lay.list.x0 && msg.X <= lay.list.x1 {
		idx := y - lay.list.y0
		if idx < 0 || idx >= len(m.preview.atts) {
			return m, nil
		}
		double := m.lastClick.screen == ScreenIssueDetail && m.lastClick.row == 10000+idx &&
			m.now().Sub(m.lastClick.at) <= 500*time.Millisecond
		m.lastClick = clickMark{screen: ScreenIssueDetail, row: 10000 + idx, at: m.now()}
		if double {
			return m, m.openExternalCmd()
		}
		return m.previewSelect(idx)
	}
	return m, nil
}
