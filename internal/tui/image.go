package tui

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	_ "image/jpeg"
	"image/png"
	"math"
	"strings"

	"github.com/QBANIN/multicatui/internal/api"
)

// ImageProtocol is the inline rendering mechanism for one preview.
// Detection is env-only (M7.0 §5), never a terminal query.
type ImageProtocol int

const (
	ProtocolNone ImageProtocol = iota
	ProtocolHalfBlock
	ProtocolKitty
	ProtocolSixel
)

func (p ImageProtocol) String() string {
	switch p {
	case ProtocolKitty:
		return "kitty"
	case ProtocolSixel:
		return "sixel"
	case ProtocolHalfBlock:
		return "halfblock"
	default:
		return "none"
	}
}

// DetectImageProtocol picks the protocol for a terminal of width cols.
// Order (M7.0 §5): MULTICA_IMAGE_PROTOCOL (alias MULTICATUI_IMAGE)
// override > NO_COLOR/TERM=dumb/<=40 cols -> none > Kitty markers >
// TERM containing "sixel" > half-block. NO_COLOR/dumb/<=40 always win.
// The <=40 bound follows M7.0 §2's preview table ("Placeholder tekstowy
// (zawsze)" at 40 cols) over §5's "<40" wording, so 41 is the first
// width that can render blocks.
func DetectImageProtocol(getenv func(string) string, width int) ImageProtocol {
	override := strings.ToLower(strings.TrimSpace(getenv("MULTICA_IMAGE_PROTOCOL")))
	if override == "" {
		override = strings.ToLower(strings.TrimSpace(getenv("MULTICATUI_IMAGE")))
	}
	switch override {
	case "kitty":
		return ProtocolKitty
	case "sixel":
		return ProtocolSixel
	case "halfblock", "half-block", "half_block":
		return ProtocolHalfBlock
	case "none":
		return ProtocolNone
	}
	if getenv("NO_COLOR") != "" || getenv("TERM") == "dumb" || width <= 40 {
		return ProtocolNone
	}
	if getenv("KITTY_WINDOW_ID") != "" {
		return ProtocolKitty
	}
	switch getenv("TERM") {
	case "xterm-kitty", "foot", "wezterm":
		return ProtocolKitty
	}
	if strings.Contains(getenv("TERM"), "sixel") {
		return ProtocolSixel
	}
	return ProtocolHalfBlock
}

// MaxPreviewWidth/MaxPreviewHeight bound the image pane (M7.4 design).
const (
	MaxPreviewWidth  = 72
	MaxPreviewHeight = 24
)

// PreviewPaneSize bounds the image area to the pane caps, leaving room
// for header/footer and, at >=80 cols, the 32-col attachment list.
func PreviewPaneSize(termWidth, termHeight int) (int, int) {
	w := termWidth - 4
	if termWidth >= 80 {
		w -= 32
	}
	h := termHeight - 4
	if termWidth < 80 {
		h -= 5 // stacked attachment list
	}
	w = min(w, MaxPreviewWidth)
	h = min(h, MaxPreviewHeight)
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return w, h
}

// DecodeImage decodes PNG/JPEG/GIF bytes with the stdlib only.
// GIF keeps the first frame.
func DecodeImage(data []byte) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode image: %w", err)
	}
	return img, nil
}

// ScaleImage returns a nearest-neighbour copy fitted inside maxW x maxH
// preserving aspect (never upscales beyond the box, never crops).
func ScaleImage(src image.Image, maxW, maxH int) image.Image {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 || maxW <= 0 || maxH <= 0 {
		return src
	}
	scale := math.Min(float64(maxW)/float64(sw), float64(maxH)/float64(sh))
	dw := max(1, int(float64(sw)*scale+0.5))
	dh := max(1, int(float64(sh)*scale+0.5))
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < dh; y++ {
		sy := b.Min.Y + y*sh/dh
		for x := 0; x < dw; x++ {
			dst.Set(x, y, src.At(b.Min.X+x*sw/dw, sy))
		}
	}
	return dst
}

// ZoomPanImage scales img to the zoomed cell size and crops the pw x ph
// cell window at panX/panY (cell units; px/py are pixels per cell).
// Zoom below 100% is handled by ScaleImage fitting the pane instead.
func ZoomPanImage(img image.Image, pw, ph, zoom, panX, panY, px, py int) image.Image {
	if zoom <= 100 {
		return img
	}
	tw, th := pw*zoom/100*px, ph*zoom/100*py
	scaled := ScaleImage(img, tw, th)
	b := scaled.Bounds()
	x0, y0 := min(panX*px, max(0, b.Dx()-pw*px)), min(panY*py, max(0, b.Dy()-ph*py))
	dst := image.NewRGBA(image.Rect(0, 0, pw*px, ph*py))
	for y := 0; y < ph*py; y++ {
		for x := 0; x < pw*px; x++ {
			dst.Set(x, y, scaled.At(b.Min.X+x0+x, b.Min.Y+y0+y))
		}
	}
	return dst
}

// HalfBlockLines renders img as ▀ rows (fg = top pixel, bg = bottom
// pixel). Cells are assumed 2:1 (width:height), so each row covers
// two pixel rows. Bounded to width x heightCells.
func HalfBlockLines(img image.Image, width, heightCells int) []string {
	if width <= 0 || heightCells <= 0 {
		return nil
	}
	// shortcut: assume a 2:1 cell aspect; upgrade by querying the
	// terminal cell size if real terminals misalign.
	scaled := ScaleImage(img, width, heightCells*2)
	b := scaled.Bounds()
	lines := make([]string, 0, heightCells)
	for cy := 0; cy < heightCells; cy++ {
		var sb strings.Builder
		for cx := 0; cx < width; cx++ {
			topY := b.Min.Y + 2*cy
			botY := topY + 1
			if topY >= b.Max.Y {
				sb.WriteString("  ")
				continue
			}
			if cx >= b.Dx() {
				sb.WriteString("  ")
				continue
			}
			top := rgb(scaled.At(b.Min.X+cx, topY))
			bot := color.RGBA{0, 0, 0, 255}
			if botY < b.Max.Y {
				bot = rgb(scaled.At(b.Min.X+cx, botY))
			}
			fmt.Fprintf(&sb, "\x1b[38;2;%d;%d;%d;48;2;%d;%d;%dm▀\x1b[0m", top.R, top.G, top.B, bot.R, bot.G, bot.B)
		}
		lines = append(lines, sb.String())
	}
	return lines
}

// KittyRender returns the APC transmission for img in a pane of
// widthCells x heightCells, plus blank rows so the cursor lands below
// the image. The image is re-encoded as PNG and chunked at 4096 bytes.
func KittyRender(img image.Image, widthCells, heightCells int, id int) []string {
	scaled := ScaleImage(img, widthCells*8, heightCells*16)
	var buf bytes.Buffer
	if err := png.Encode(&buf, scaled); err != nil {
		return nil
	}
	enc := base64.StdEncoding.EncodeToString(buf.Bytes())
	var sb strings.Builder
	fmt.Fprintf(&sb, "\x1b_Ga=T,f=100,q=2,id=%d,c=%d,r=%d,m=1;", id, widthCells, heightCells)
	for i := 0; i < len(enc); i += 4096 {
		chunk := enc[i:min(i+4096, len(enc))]
		last := i+4096 >= len(enc)
		if last {
			fmt.Fprintf(&sb, "\x1b_Gm=0;%s\x1b\\", chunk)
		} else {
			fmt.Fprintf(&sb, "%s\x1b\\", chunk)
			fmt.Fprintf(&sb, "\x1b_Gm=1;")
		}
	}
	lines := []string{sb.String()}
	for i := 1; i < heightCells; i++ {
		lines = append(lines, "")
	}
	return lines
}

// KittyDelete returns the APC delete sequence for a Kitty image id.
func KittyDelete(id int) string {
	return fmt.Sprintf("\x1b_Ga=d,id=%d\x1b\\", id)
}

// SixelRender encodes img as sixel (6 pixel rows per band, 6-bit RGB
// palette, 1 pixel per cell column). Bounded to width x heightCells.
func SixelRender(img image.Image, width, heightCells int) []string {
	if width <= 0 || heightCells <= 0 {
		return nil
	}
	scaled := ScaleImage(img, width, heightCells*6)
	b := scaled.Bounds()
	// Palette: dedup 6-bit RGB colours.
	index := map[color.RGBA]int{}
	var palette []color.RGBA
	pix := func(x, y int) color.RGBA {
		c := rgb(scaled.At(b.Min.X+x, b.Min.Y+y))
		key := color.RGBA{uint8(c.R >> 2), uint8(c.G >> 2), uint8(c.B >> 2), 255}
		if _, ok := index[key]; !ok && len(palette) < 255 {
			index[key] = len(palette)
			palette = append(palette, key)
		} else if _, ok := index[key]; !ok {
			key = palette[0] // palette full: quantise to first colour
		}
		return key
	}
	for y := 0; y < b.Dy(); y++ {
		for x := 0; x < b.Dx(); x++ {
			pix(x, y)
		}
	}
	var sb strings.Builder
	sb.WriteString("\x1bPq\"1;1;")
	for i, c := range palette {
		fmt.Fprintf(&sb, "#%d;2;%d;%d;%d", i, int(c.R)<<2, int(c.G)<<2, int(c.B)<<2)
	}
	for band := 0; band < heightCells; band++ {
		if band > 0 {
			sb.WriteString("-")
		}
		// Compute per-colour rows on demand; palette was built lazily,
		// so first collect band pixels.
		bandPixels := make([][]color.RGBA, 6)
		for r := 0; r < 6; r++ {
			y := band*6 + r
			if y >= b.Dy() {
				continue
			}
			pixels := make([]color.RGBA, 0, b.Dx())
			for x := 0; x < b.Dx(); x++ {
				pixels = append(pixels, pix(x, y))
			}
			bandPixels[r] = pixels
		}
		for ci := range palette {
			if ci > 0 {
				sb.WriteString("-")
			}
			fmt.Fprintf(&sb, "#%d", ci)
			for x := 0; x < b.Dx(); x++ {
				v := 0
				for r := 0; r < 6; r++ {
					if r < len(bandPixels) && x < len(bandPixels[r]) && index[bandPixels[r][x]] == ci {
						v |= 1 << r
					}
				}
				sb.WriteByte(byte('?' + v))
			}
		}
	}
	sb.WriteString("\x1b\\")
	return []string{sb.String()}
}

// FormatSize renders a byte count human-readably.
func FormatSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	v := float64(n)
	for _, suffix := range []string{"KiB", "MiB", "GiB"} {
		v /= unit
		if v < unit || suffix == "GiB" {
			return fmt.Sprintf("%.1f %s", v, suffix)
		}
	}
	return fmt.Sprintf("%d B", n)
}

// AttachmentRow renders one attachment placeholder/inline row:
// attachIcon() + " name · size · type · WxH" (icon only when colour is on and
// the terminal is at least 40 cols wide).
func AttachmentRow(att api.Attachment, width int, plain bool) string {
	name := att.Filename
	if name == "" {
		name = att.ID
	}
	parts := []string{name, FormatSize(att.SizeBytes)}
	if att.ContentType != "" {
		parts = append(parts, att.ContentType)
	}
	if att.Width != nil && att.Height != nil {
		parts = append(parts, fmt.Sprintf("%dx%d", *att.Width, *att.Height))
	}
	line := strings.Join(parts, " · ")
	if !plain && width >= 40 {
		line = attachIcon() + " " + line
	}
	return truncateRunes(line, width)
}

func rgb(c color.Color) color.RGBA {
	r, g, b, _ := c.RGBA()
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), 255}
}
