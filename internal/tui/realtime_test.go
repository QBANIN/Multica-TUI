package tui

import (
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestRTEventRefreshesCurrentList(t *testing.T) {
	m := NewModel(fakeFetch(sampleIssues(), nil), "https://api.multica.ai")
	m.currentScreen = ScreenAgents
	_, cmd := m.Update(rtEventMsg{ev: api.Event{Type: "issue_updated"}})
	if cmd == nil {
		t.Fatal("expected refresh cmd")
	}
}
