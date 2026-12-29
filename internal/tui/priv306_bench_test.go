package tui

import (
	"github.com/QBANIN/multicatui/internal/api"
	"fmt"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

func BenchmarkPriv306ViewIssues(b *testing.B) {
	a, ar, sq, mem, rn, rm, cs, cm, send := wsFakes()
	m := NewModelWithWorkspace(fakeFetch(makeIssues(100), nil), nil, nil, nil, nil, nil, a, ar, sq, mem, rn, rm, cs, cm, send, "https://api.multica.ai")
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m2, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("2")})
	m2 = m2.(Model)
	if cmd := m2.Init(); cmd != nil {
		if msg := cmd(); msg != nil {
			if batch, ok := msg.(tea.BatchMsg); ok && len(batch) > 0 && batch[0] != nil {
				if im := batch[0](); im != nil {
					m2, _ = m2.Update(im)
					m2 = m2.(Model)
				}
			}
		}
	}
	for i := 0; i < 40; i++ {
		m2, _ = m2.Update(tea.KeyMsg{Type: tea.KeyDown})
		m2 = m2.(Model)
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = m2.View()
	}
}

func makeIssues(n int) []api.Issue {
	out := make([]api.Issue, n)
	for i := range out {
		out[i] = api.Issue{ID: fmt.Sprint(i+1), Identifier: fmt.Sprintf("PRIV-%d", i+1), Title: "Issue title that is reasonably long", Status: "todo", Priority: "high", UpdatedAt: "2026-12-23T10:00:00Z"}
	}
	return out
}
