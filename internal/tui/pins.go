package tui

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// PRIV-236 (#20, #23): sidebar pins + feedback / what's new.
// Pins list reuses workspace machinery; add form, feedback and
// what's-new are dedicated wsModes rendered by pinsBodyLines.

type PinsFunc func(ctx context.Context) ([]api.Pin, error)
type CreatePinFunc func(ctx context.Context, req api.CreatePinRequest) (api.Pin, error)
type DeletePinFunc func(ctx context.Context, itemType, itemID string) error
type ReorderPinsFunc func(ctx context.Context, req api.ReorderPinsRequest) error
type FeedbackFunc func(ctx context.Context, req api.CreateFeedbackRequest) (api.Feedback, error)
type WhatsNewSeenFunc func(ctx context.Context, version string) error

func (m Model) WithPins(list PinsFunc, create CreatePinFunc, del DeletePinFunc, reorder ReorderPinsFunc, feedback FeedbackFunc, seen WhatsNewSeenFunc) Model {
	m.pinListFn, m.pinCreateFn, m.pinDeleteFn, m.pinReorderFn, m.feedbackFn, m.whatsNewSeenFn = list, create, del, reorder, feedback, seen
	return m
}

const (
	wsPinsForm wsMode = 900 + iota
	wsFeedback
	wsWhatsNew
)

type pinActionMsg struct {
	pins   []api.Pin
	err    error
	notice string
}

// what's-new releases, newest first (upstream releases.ts shape).
var whatsNewReleases = []struct{ version, date, note string }{
	{"0.3.0", "2026-12-20", "Pins, feedback and what's new in the TUI"},
	{"0.2.0", "2026-11-15", "Projects, squads and chat history"},
	{"0.1.0", "2026-10-01", "Initial TUI release"},
}

func (m Model) pinsFilteredFull() []api.Pin {
	out := append([]api.Pin(nil), m.wsPins...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Position < out[j].Position })
	return out
}

func (m Model) pinsFiltered() []api.Pin {
	out := m.pinsFilteredFull()
	if m.wsSearch == "" {
		return out
	}
	q := strings.ToLower(m.wsSearch)
	var f []api.Pin
	for _, p := range out {
		if strings.Contains(strings.ToLower(p.ItemType), q) || strings.Contains(strings.ToLower(p.ItemID), q) {
			f = append(f, p)
		}
	}
	return f
}

func (m Model) pinRow(p api.Pin, width int) string {
	return fmt.Sprintf("%s %s · pos %d", p.ItemType, truncateRunes(p.ItemID, max(8, width-20)), p.Position)
}

func (m *Model) pinLoad() tea.Cmd {
	f := m.pinListFn
	return func() tea.Msg {
		pins, err := callPins(f)
		return wsLoadedMsg{screen: ScreenPins, pins: pins, err: err}
	}
}

func callPins(f PinsFunc) ([]api.Pin, error) {
	if f == nil {
		return nil, fmt.Errorf("no pins function")
	}
	return f(context.Background())
}

func (m Model) pinDeleteCmd(p api.Pin) tea.Cmd {
	f := m.pinDeleteFn
	return func() tea.Msg {
		if f == nil {
			return pinActionMsg{err: fmt.Errorf("no delete-pin function")}
		}
		return pinActionMsg{err: f(context.Background(), p.ItemType, p.ItemID), notice: "Pin removed"}
	}
}

func (m Model) pinReorderCmd(pins []api.Pin) tea.Cmd {
	f := m.pinReorderFn
	return func() tea.Msg {
		if f == nil {
			return pinActionMsg{err: fmt.Errorf("no reorder-pins function")}
		}
		items := make([]api.ReorderItem, len(pins))
		for i, p := range pins {
			items[i] = api.ReorderItem{ID: p.ID, Position: i + 1}
		}
		return pinActionMsg{err: f(context.Background(), api.ReorderPinsRequest{Items: items})}
	}
}

func (m Model) pinCreateCmd() tea.Cmd {
	typ, id := m.pinForm[0], strings.TrimSpace(m.pinForm[1])
	f := m.pinCreateFn
	return func() tea.Msg {
		if f == nil {
			return pinActionMsg{err: fmt.Errorf("no create-pin function")}
		}
		p, err := f(context.Background(), api.CreatePinRequest{ItemType: typ, ItemID: id})
		if err != nil {
			return pinActionMsg{err: err}
		}
		_ = p
		return pinActionMsg{notice: "Pin added"}
	}
}

func (m Model) feedbackCmd() tea.Cmd {
	msg, kind := strings.TrimSpace(m.wsComposer.Value()), m.feedbackKind
	f := m.feedbackFn
	return func() tea.Msg {
		if f == nil {
			return pinActionMsg{err: fmt.Errorf("no feedback function")}
		}
		_, err := f(context.Background(), api.CreateFeedbackRequest{Message: msg, Kind: kind})
		return pinActionMsg{err: err, notice: "Feedback sent"}
	}
}

func (m Model) whatsNewSeenCmd() tea.Cmd {
	v := whatsNewReleases[0].version
	f := m.whatsNewSeenFn
	return func() tea.Msg {
		if f == nil {
			return pinActionMsg{err: fmt.Errorf("no what's-new function")}
		}
		return pinActionMsg{err: f(context.Background(), v), notice: "Marked " + v + " as seen"}
	}
}

func (m Model) handlePinsKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	switch m.wsMode {
	case wsPinsForm:
		switch key {
		case "esc", "ctrl+c":
			m.wsMode = wsList
		case "tab":
			m.pinFormFocus = 1 - m.pinFormFocus
		case "enter":
			if m.pinFormFocus == 0 {
				m.pinFormFocus = 1
			} else if strings.TrimSpace(m.pinForm[1]) != "" {
				m.wsMode = wsList
				return m, m.pinCreateCmd(), true
			}
		default:
			if len([]rune(key)) == 1 && key != " " {
				m.pinForm[m.pinFormFocus] += key
			} else if key == "backspace" {
				if r := []rune(m.pinForm[m.pinFormFocus]); len(r) > 0 {
					m.pinForm[m.pinFormFocus] = string(r[:len(r)-1])
				}
			} else if key == " " {
				m.pinForm[m.pinFormFocus] += " "
			}
		}
		return m, nil, true
	case wsFeedback:
		switch {
		case key == "esc", key == "ctrl+c":
			m.wsMode, m.wsComposer = wsList, textarea.New()
		case key == "ctrl+enter":
			m.wsMode = wsList
			return m, m.feedbackCmd(), true
		case key == "tab":
			kinds := []string{"general", "bug", "feature", "praise"}
			for i, k := range kinds {
				if k == m.feedbackKind {
					m.feedbackKind = kinds[(i+1)%len(kinds)]
					break
				}
			}
		default:
			var cmd tea.Cmd
			m.wsComposer, cmd = m.wsComposer.Update(msg)
			return m, cmd, true
		}
		return m, nil, true
	case wsWhatsNew:
		switch key {
		case "esc", "ctrl+c":
			m.wsMode = wsList
		case "s", "enter":
			return m, m.whatsNewSeenCmd(), true
		}
		return m, nil, true
	}
	// wsList actions (before generic switch).
	switch key {
	case "a":
		m.pinForm, m.pinFormFocus = [2]string{"issue", ""}, 0
		m.wsMode = wsPinsForm
	case "d":
		if f := m.pinsFiltered(); len(f) > 0 && m.wsCursor < len(f) {
			return m, m.pinDeleteCmd(f[m.wsCursor]), true
		}
	case "J", "K":
		f := m.pinsFiltered()
		if len(f) < 2 || m.wsCursor >= len(f) {
			return m, nil, true
		}
		// Reorder the FULL sorted list, mapping the filtered cursor
		// back to its full-list index, so hidden pins keep positions.
		full := m.pinsFilteredFull()
		cur := -1
		for i, p := range full {
			if p.ID == f[m.wsCursor].ID {
				cur = i
				break
			}
		}
		j := cur + 1
		if key == "K" {
			if cur <= 0 {
				return m, nil, true
			}
			j = cur - 1
		}
		if cur < 0 || j < 0 || j >= len(full) {
			return m, nil, true
		}
		full[cur], full[j] = full[j], full[cur]
		m.wsPins = full
		return m, m.pinReorderCmd(full), true
	case "f":
		m.wsComposer = textarea.New()
		m.wsComposer.Focus()
		m.feedbackKind = "general"
		m.wsMode = wsFeedback
	case "w":
		m.wsMode = wsWhatsNew
	default:
		return m, nil, false
	}
	return m, nil, true
}

func (m Model) pinsBodyLines(width, height int) []string {
	switch m.wsMode {
	case wsPinsForm:
		return []string{
			"> Add pin",
			"Type (issue|project|view): " + m.pinForm[0],
			"Item ID: " + m.pinForm[1],
			"Tab switches field · Enter creates · Esc back",
		}
	case wsFeedback:
		return []string{"> Feedback · kind: " + m.feedbackKind, "Tab changes kind · Ctrl+Enter sends · Esc back", m.wsComposer.View()}
	case wsWhatsNew:
		lines := []string{"> What's new"}
		for _, r := range whatsNewReleases {
			lines = append(lines, fmt.Sprintf("%s (%s) — %s", r.version, r.date, r.note))
		}
		lines = append(lines, "s / Enter marks newest seen · Esc back")
		return lines
	}
	if m.wsLoading && !m.wsFetched {
		return []string{m.loadingText("Loading pins…")}
	}
	if m.wsErr != nil && !m.wsFetched {
		return []string{"Pins unavailable — press r to retry."}
	}
	f := m.pinsFiltered()
	if len(f) == 0 {
		return []string{"No pins yet. Press a to add one.", "Press f for feedback, w for what's new."}
	}
	var lines []string
	for i, p := range f {
		mark := "  "
		if i == m.wsCursor {
			mark = "> "
		}
		lines = append(lines, mark+m.pinRow(p, width))
	}
	return lines
}
