package tui

import (
	"encoding/json"
	"os"
	"slices"
	"strconv"

	tea "github.com/charmbracelet/bubbletea"
	"tuios.dev/loom"
	"tuios.dev/tml"
)

// loomBlockDoc is the one static document for multi-line loom bodies
// (issue detail feed, chat history, workspace details, PRIV-143/150).
// Lines and the >=120 rail live in <state>; a state change is a
// Patch/Set, never a TML rebuild + tml.Check + loom.New. The feed col
// takes the remaining width; the rail col (w=36, the rail cap) is
// dropped by loom when state.railW is 0 (rail only >=120).
const loomBlockDoc = `<tml version="1"><state>{"lines": [], "rail": [], "railW": 0}</state><row gap="0"><col gap="0"><row each="state.lines" as="l" gap="0"><text if="l.sel" role="accent" w="fill">{l.text}</text><text if="!l.sel" w="fill">{l.text}</text></row></col><col w="{state.railW}" gap="0"><row each="state.rail" as="r" gap="0"><text role="dim" w="fill">{r}</text></row></col></row></tml>`

// loomBlockLine is one rendered body line; sel marks lines of the
// selected feed block (accent role, host already prefixed "> ").
type loomBlockLine struct {
	Text string `json:"text"`
	Sel  bool   `json:"sel"`
}

// loomBlockSurface is the one persistent *loom.Surface per block
// screen (Model is copied by Bubble Tea, so the holder is a pointer
// shared by every copy; View patches/renders through it).
type loomBlockSurface struct {
	surf        *loom.Surface
	key         string          // JSON of the last patched lines
	last        []loomBlockLine // last patched lines, compared without marshaling
	lastRail    []string        // last patched rail lines (detail, >=120)
	lastRailW   int             // last patched rail width
	depth       loom.Depth
	depthLocked bool // dumb host: keep ASCII regardless of env (PRIV-144)
}

func newLoomBlockSurface() *loomBlockSurface {
	doc, problems, err := tml.Check([]byte(loomBlockDoc), nil)
	if err != nil || len(problems) > 0 {
		return nil
	}
	s, err := loom.New(doc, &loom.Options{Palette: loomPalette()})
	if err != nil {
		return nil
	}
	return &loomBlockSurface{surf: s, depth: loomDepth(os.LookupEnv)}
}

// loomBlockHolder is a pointer-shared holder for one block surface, so
// a surface created lazily from a value-receiver View survives copies.
type loomBlockHolder struct{ ls *loomBlockSurface }

func (h *loomBlockHolder) get() *loomBlockSurface {
	if h == nil {
		return newLoomBlockSurface() // ephemeral, still correct
	}
	if h.ls == nil {
		h.ls = newLoomBlockSurface()
	}
	return h.ls
}
func (h *loomBlockHolder) flushMouse(msg tea.MouseMsg, bodyTop int) {
	if h == nil {
		return
	}
	if ls := h.get(); ls != nil {
		ls.flushMouse(msg, bodyTop)
	}
}

// lockDumbDepth pins a form surface to ASCII when the host is dumb
// (TERM=dumb / NO_COLOR styles), regardless of process env (PRIV-144).
func lockDumbDepth(ls *loomBlockSurface, dumb bool) {
	if !dumb || ls == nil || ls.depthLocked {
		return
	}
	ls.depthLocked = true
	if ls.depth != loom.ASCII {
		ls.surf.SetPalette(loom.DefaultPalette(loom.ASCII))
		ls.depth = loom.ASCII
	}
}

// sync patches only when the visible lines changed, then renders.
// With no change, no Patch is issued. ok=false on any error -> fallback.
func (ls *loomBlockSurface) sync(lines []loomBlockLine, width, height int) (string, bool) {
	return ls.syncDetailRail(lines, nil, 0, width, height)
}

// syncDetail patches /lines and /rail separately, only when each
// changed, then renders. With no change, no Patch is issued.
func (ls *loomBlockSurface) syncDetailRail(lines []loomBlockLine, rail []string, railW, width, height int) (string, bool) {
	if ls == nil || ls.surf == nil || width <= 0 || height <= 0 {
		return "", false
	}
	if !slices.EqualFunc(ls.last, lines, func(a, b loomBlockLine) bool { return a == b }) {
		raw, _ := json.Marshal(lines)
		if err := ls.surf.Patch([]tml.Op{{Op: "replace", Path: "/lines", Value: raw}}); err != nil {
			return "", false
		}
		ls.key, ls.last = string(raw), append([]loomBlockLine(nil), lines...)
	}
	railChanged := !slices.Equal(ls.lastRail, rail)
	if railChanged {
		spaced := rail
		if len(rail) > 0 {
			spaced = make([]string, len(rail))
			for i, r := range rail {
				spaced[i] = " " + r
			}
		}
		if len(rail) == 0 {
			railW = 0
		}
		raw, _ := json.Marshal(spaced)
		if err := ls.surf.Patch([]tml.Op{{Op: "replace", Path: "/rail", Value: raw}}); err != nil {
			return "", false
		}
		ls.lastRail = append([]string(nil), rail...)
	}
	if railChanged || ls.lastRailW != railW { // resize 120->144: content same, width differs
		if err := ls.surf.Patch([]tml.Op{{Op: "replace", Path: "/railW", Value: json.RawMessage(strconv.Itoa(railW))}}); err != nil {
			return "", false
		}
		ls.lastRailW = railW
	}
	if !ls.depthLocked {
		if depth := loomDepth(os.LookupEnv); depth != ls.depth {
			ls.surf.SetPalette(loomPalette()) // no error return in loom v0.2.2
			ls.depth = depth
		}
	}
	return ls.surf.Render(width, height).Render(), true
}

// flushMouse forwards a tea.MouseMsg to the surface (body-relative
// coords); rows have no actions, so this only flushes pending state.
func (ls *loomBlockSurface) flushMouse(msg tea.MouseMsg, bodyTop int) {
	if ls == nil || ls.surf == nil {
		return
	}
	lm := convertMouse(msg)
	_, _ = ls.surf.Mouse(loom.Mouse{X: msg.X, Y: msg.Y - bodyTop, Button: lm.Button, Action: lm.Action})
}
