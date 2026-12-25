package tui

import (
	"strings"
	"unicode/utf8"

	"github.com/mattn/go-runewidth"
)

// One cell-width helper for every width/hit-test/truncation decision
// (spec §0.2): CJK/wide = 2 cells, combining marks = 0, ANSI = 0.
// Never len([]rune(...)) for widths.

func cellWidth(s string) int {
	return runewidth.StringWidth(stripANSI(s))
}

func sanitizeLine(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '\t':
			b.WriteString("  ")
		case r == 0x7f:
			b.WriteString("^?")
		case r < 0x20:
			b.WriteString("^" + string(rune('@'+r)))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// truncateCells cuts s to at most width cells, adding … when cut.
// ANSI sequences pass through at zero width; a wide rune that would
// overflow is dropped so the result never exceeds width cells.
func truncateCells(s string, width int) string {
	if width <= 0 {
		return ""
	}
	if cellWidth(s) <= width {
		return s
	}
	if width == 1 {
		return "…"
	}
	var b strings.Builder
	w := 0
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			j := i + 2
			for j < len(s) && (s[j] < '@' || s[j] > '~') {
				j++
			}
			if j < len(s) {
				j++
			}
			b.WriteString(s[i:j])
			i = j
			continue
		}
		r, size := decodeRuneInString(s[i:])
		rw := runewidth.RuneWidth(r)
		if w+rw > width-1 {
			break
		}
		b.WriteString(s[i : i+size])
		w += rw
		i += size
	}
	return b.String() + "…"
}

// wrapCells sanitizes (tabs, control chars) and wraps on cell width,
// breaking long words on cell boundaries. Newlines split paragraphs.
func wrapCells(s string, width int) []string {
	if width <= 0 {
		width = 80
	}
	var out []string
	for _, para := range strings.Split(s, "\n") {
		if strings.TrimSpace(para) == "" {
			out = append(out, "")
			continue
		}
		line := ""
		for _, word := range strings.Fields(sanitizeLine(para)) {
			for cellWidth(word) > width {
				if line != "" {
					out = append(out, line)
					line = ""
				}
				take := ""
				for _, r := range word {
					if cellWidth(take)+runewidth.RuneWidth(r) > width {
						break
					}
					take += string(r)
				}
				if take == "" { // single wide rune wider than width: never exceed it
					_, sz := utf8.DecodeRuneInString(word)
					out = append(out, "…")
					word = word[sz:]
					continue
				}
				out = append(out, take)
				word = strings.TrimPrefix(word, take)
			}
			if line == "" {
				line = word
			} else if cellWidth(line)+1+cellWidth(word) <= width {
				line += " " + word
			} else {
				out = append(out, line)
				line = word
			}
		}
		if line != "" {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func decodeRuneInString(s string) (rune, int) {
	return utf8.DecodeRuneInString(s)
}
