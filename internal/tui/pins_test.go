package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

func pinsModel(t *testing.T) Model {
	t.Helper()
	pins := []api.Pin{
		{ID: "pin1", ItemType: "issue", ItemID: "i1", Position: 1},
		{ID: "pin2", ItemType: "project", ItemID: "p1", Position: 2},
	}
	var deleted, created api.Pin
	var reordered api.ReorderPinsRequest
	var feedback api.CreateFeedbackRequest
	var seen string
	m := wsModel(t, 120)
	m = m.WithPins(
		func(context.Context) ([]api.Pin, error) { return pins, nil },
		func(_ context.Context, req api.CreatePinRequest) (api.Pin, error) {
			created = api.Pin{ID: "pin3", ItemType: req.ItemType, ItemID: req.ItemID, Position: 3}
			return created, nil
		},
		func(_ context.Context, typ, id string) error {
			deleted = api.Pin{ItemType: typ, ItemID: id}
			return nil
		},
		func(_ context.Context, req api.ReorderPinsRequest) error { reordered = req; return nil },
		func(_ context.Context, req api.CreateFeedbackRequest) (api.Feedback, error) {
			feedback = req
			return api.Feedback{ID: "fb1"}, nil
		},
		func(_ context.Context, v string) error { seen = v; return nil },
	)
	m2, cmd := m.gotoScreen(ScreenPins)
	m = drain(t, m2, cmd)
	if m.currentScreen != ScreenPins {
		t.Fatalf("screen = %q", m.currentScreen)
	}
	if len(m.wsPins) != 2 {
		t.Fatalf("pins = %v err=%v", m.wsPins, m.wsErr)
	}
	_ = deleted
	_ = created
	_ = reordered
	_ = feedback
	_ = seen
	return m
}

func TestPinsListDeleteReorder(t *testing.T) {
	m := pinsModel(t)
	if v := m.View(); !strings.Contains(v, "issue") || !strings.Contains(v, "project") {
		t.Fatalf("pins view missing rows:\n%s", v)
	}
	m = wsGo(t, m, "d")
	if m.notice != "Pin removed" {
		t.Fatalf("notice = %q", m.notice)
	}
	m = wsGo(t, m, "J")
	if m.notice != "" {
		t.Fatalf("reorder notice = %q", m.notice)
	}
	if len(m.wsPins) != 2 {
		t.Fatalf("pins after reorder reload: %+v", m.wsPins)
	}
}

func TestPinsFeedbackAndWhatsNew(t *testing.T) {
	m := pinsModel(t)
	m = wsGo(t, m, "f")
	if m.wsMode != wsFeedback {
		t.Fatalf("mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "w")
	// 'w' inside textarea just types; Esc first.
	m = wsGo(t, m, "esc")
	m = wsGo(t, m, "w")
	if m.wsMode != wsWhatsNew {
		t.Fatalf("mode = %v", m.wsMode)
	}
	if v := m.View(); !strings.Contains(v, "What's new") || !strings.Contains(v, "0.3.0") {
		t.Fatalf("whats-new view:\n%s", v)
	}
	m = wsGo(t, m, "s")
	if m.notice != "Marked 0.3.0 as seen" {
		t.Fatalf("notice = %q", m.notice)
	}
}
