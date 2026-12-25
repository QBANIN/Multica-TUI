package tui

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func pngBytes(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 20, 10))
	for y := 0; y < 10; y++ {
		for x := 0; x < 20; x++ {
			img.Set(x, y, color.RGBA{uint8(x * 12), uint8(y * 25), 0, 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestDecodeImagePNG(t *testing.T) {
	img, err := DecodeImage(pngBytes(t))
	if err != nil || img.Bounds().Dx() != 20 {
		t.Fatalf("DecodeImage = %v %v", img, err)
	}
	if _, err := DecodeImage([]byte("not an image")); err == nil {
		t.Error("expected decode error")
	}
}

func pngImg(t *testing.T) image.Image {
	t.Helper()
	img, err := DecodeImage(pngBytes(t))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestHalfBlockLines(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 2))
	img.Set(0, 0, color.RGBA{255, 0, 0, 255})
	img.Set(1, 0, color.RGBA{0, 255, 0, 255})
	img.Set(0, 1, color.RGBA{0, 0, 255, 255})
	img.Set(1, 1, color.RGBA{255, 255, 255, 255})
	rows := HalfBlockLines(img, 2, 1)
	if len(rows) != 1 || strings.Count(rows[0], "▀") != 2 {
		t.Fatalf("halfblock rows = %q", rows)
	}
}

func TestDetectImageProtocol(t *testing.T) {
	env := map[string]string{"TERM": "xterm-kitty"}
	get := func(k string) string { return env[k] }
	if DetectImageProtocol(get, 120) != ProtocolKitty {
		t.Error("kitty TERM should be ProtocolKitty")
	}
	env["TERM"] = "xterm"
	if DetectImageProtocol(get, 120) != ProtocolHalfBlock {
		t.Error("plain TERM should be halfblock")
	}
	env["MULTICA_IMAGE_PROTOCOL"] = "none"
	if DetectImageProtocol(get, 120) != ProtocolNone {
		t.Error("override none should win")
	}
	delete(env, "MULTICA_IMAGE_PROTOCOL")
	if DetectImageProtocol(get, 39) != ProtocolNone {
		t.Error("39 cols should be none")
	}
	if DetectImageProtocol(get, 40) != ProtocolNone {
		t.Error("40 cols should be none (M7.0 §2 preview placeholder)")
	}
	if DetectImageProtocol(get, 41) != ProtocolHalfBlock {
		t.Error("41 cols plain TERM should be halfblock")
	}
	env["TERM"] = "xterm-kitty"
	if DetectImageProtocol(get, 40) != ProtocolNone {
		t.Error("40 cols kitty TERM should be none")
	}
	if DetectImageProtocol(get, 41) != ProtocolKitty {
		t.Error("41 cols kitty TERM should be kitty")
	}
}

func TestPreviewAt40ColsShowsTextPlaceholder(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("MULTICA_IMAGE_PROTOCOL", "")
	t.Setenv("MULTICATUI_IMAGE", "")
	m := Model{preview: previewState{open: true, atts: []api.Attachment{{Filename: "pic.png", ContentType: "image/png", SizeBytes: 73, Width: intPtr(1), Height: intPtr(1)}}, zoom: 100, img: pngImg(t), proto: DetectImageProtocol(os.Getenv, 40)}, width: 40, height: 20}
	m.renderPreview()
	joined := strings.Join(m.preview.render, "\n")
	if !strings.Contains(joined, "pic.png") || !strings.Contains(joined, "73 B") || !strings.Contains(joined, "o open externally") {
		t.Fatalf("40 cols preview should be text placeholder: %q", joined)
	}
	if strings.Contains(joined, "▀") {
		t.Fatalf("40 cols preview must not render halfblocks: %q", joined)
	}
}

func TestAttachmentRow(t *testing.T) {
	att := api.Attachment{Filename: "shot.png", ContentType: "image/png", SizeBytes: 2048, Width: intPtr(800), Height: intPtr(600)}
	row := AttachmentRow(att, 80, true)
	if !strings.Contains(row, "shot.png") || !strings.Contains(row, "800x600") || !strings.Contains(row, "2.0 KiB") {
		t.Fatalf("row = %q", row)
	}
}

func TestAttachmentRowIcon(t *testing.T) {
	att := api.Attachment{Filename: "shot.png", ContentType: "image/png", SizeBytes: 2048, Width: intPtr(800), Height: intPtr(600)}
	t.Setenv("MULTICATUI_ICONS", "unicode")
	if row := AttachmentRow(att, 80, false); !strings.HasPrefix(row, "▸ ") || strings.Contains(row, "📎") {
		t.Errorf("unicode row = %q, want ▸ prefix, no emoji", row)
	}
	t.Setenv("MULTICATUI_ICONS", "ascii")
	if row := AttachmentRow(att, 80, false); !strings.HasPrefix(row, "> ") {
		t.Errorf("ascii row = %q, want > prefix", row)
	}
}

func TestFeedAttachmentRow(t *testing.T) {
	att := api.Attachment{Filename: "shot.png", ContentType: "image/png", SizeBytes: 2048, Width: intPtr(800), Height: intPtr(600)}
	d := sampleDetail()
	d.Issue.Attachments = []api.Attachment{att}
	m := detailModel(t, d, nil)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	if !strings.Contains(m.View(), "shot.png") {
		t.Fatalf("feed missing attachment row:\n%s", m.View())
	}
	// Cursor starts on last feed item (comment); move up past it.
	m, _ = send(t, m, "up")
	m, _ = send(t, m, "up")
	if item, ok := m.selectedFeedItem(); !ok || item.kind != feedAttachment {
		t.Fatalf("cursor not on attachment: %+v", item)
	}
}

func TestPreviewKeyZoomAndClose(t *testing.T) {
	m := Model{preview: previewState{open: true, atts: []api.Attachment{{Filename: "a.png"}}, zoom: 100, kittyID: 1, focusPane: true, img: pngImg(t)}, width: 80, height: 24}
	m2, _ := sendKey(m, "-")
	if m2.preview.zoom != 75 {
		t.Fatalf("zoom out = %d", m2.preview.zoom)
	}
	m3, _ := sendKey(m2, "+")
	if m3.preview.zoom != 100 {
		t.Fatalf("zoom in = %d", m3.preview.zoom)
	}
	m4, _ := sendKey(m3, "esc")
	if m4.preview.open {
		t.Error("esc should close preview")
	}
}

func sendKey(m Model, s string) (Model, tea.Cmd) {
	var msg tea.Msg
	switch s {
	case "left":
		msg = tea.KeyMsg{Type: tea.KeyLeft}
	case "right":
		msg = tea.KeyMsg{Type: tea.KeyRight}
	case "esc":
		msg = tea.KeyMsg{Type: tea.KeyEsc}
	default:
		msg = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}
	}
	m2, cmd := m.Update(msg)
	return m2.(Model), cmd
}

func intPtr(v int) *int { return &v }

func TestSaveDownloadNaming(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DOWNLOAD_DIR", dir)
	p, err := SaveDownload("shot.png", []byte("x"))
	if err != nil || p != dir+"/shot.png" {
		t.Fatalf("save = %q %v", p, err)
	}
	if _, err := os.ReadFile(p); err != nil {
		t.Fatal(err)
	}
	p2, err := SaveDownload("shot.png", []byte("y"))
	if err != nil || !strings.HasSuffix(p2, "shot-1.png") {
		t.Fatalf("collision save = %q %v", p2, err)
	}
}

func TestZoomPanChangesRender(t *testing.T) {
	base := Model{preview: previewState{open: true, atts: []api.Attachment{{Filename: "a.png", ContentType: "image/png"}}, zoom: 100, kittyID: 1, img: pngImg(t), proto: ProtocolHalfBlock}, width: 80, height: 24}
	m1 := base
	m1.renderPreview()
	zoomed := base
	zoomed.preview.zoom = 150
	zoomed.renderPreview()
	if len(zoomed.preview.render) == len(m1.preview.render) && zoomed.preview.render[0] == m1.preview.render[0] {
		t.Error("zoom 150 render identical to 100")
	}
	panned := base
	panned.preview.zoom = 150
	panned.preview.panX = 5
	panned.renderPreview()
	if len(panned.preview.render) == len(zoomed.preview.render) && panned.preview.render[0] == zoomed.preview.render[0] {
		t.Error("pan render identical to unpanned")
	}
	if got := joinPreviewCols("\x1b[38;2;255;0;0m▀\x1b[0m", "> a.png", 10, 32); got != "\x1b[38;2;255;0;0m▀\x1b[0m           > a.png" {
		t.Fatalf("joinPreviewCols = %q", got)
	}
}
