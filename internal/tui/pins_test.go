package tui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

type pinCapture struct {
	deleted   api.Pin
	created   api.CreatePinRequest
	reordered api.ReorderPinsRequest
	feedback  api.CreateFeedbackRequest
	seen      string
}

func pinsModel(t *testing.T) (Model, *pinCapture) {
	t.Helper()
	cap := &pinCapture{}
	pins := []api.Pin{
		{ID: "pin1", ItemType: "issue", ItemID: "i1", Position: 1},
		{ID: "pin2", ItemType: "project", ItemID: "p1", Position: 2},
		{ID: "pin3", ItemType: "issue", ItemID: "i2", Position: 3},
	}
	m := wsModel(t, 120)
	m = m.WithPins(
		func(context.Context) ([]api.Pin, error) { return pins, nil },
		func(_ context.Context, req api.CreatePinRequest) (api.Pin, error) {
			cap.created = req
			return api.Pin{ID: "pin4", ItemType: req.ItemType, ItemID: req.ItemID, Position: 4}, nil
		},
		func(_ context.Context, typ, id string) error {
			cap.deleted = api.Pin{ItemType: typ, ItemID: id}
			return nil
		},
		func(_ context.Context, req api.ReorderPinsRequest) error { cap.reordered = req; return nil },
		func(_ context.Context, req api.CreateFeedbackRequest) (api.Feedback, error) {
			cap.feedback = req
			return api.Feedback{ID: "fb1"}, nil
		},
		func(_ context.Context, v string) error { cap.seen = v; return nil },
	)
	m2, cmd := m.gotoScreen(ScreenPins)
	m = drain(t, m2, cmd)
	if m.currentScreen != ScreenPins || len(m.wsPins) != 3 {
		t.Fatalf("screen=%q pins=%v err=%v", m.currentScreen, m.wsPins, m.wsErr)
	}
	return m, cap
}

func TestPinsListDeleteReorder(t *testing.T) {
	m, cap := pinsModel(t)
	if v := m.renderString(); !strings.Contains(v, "issue") || !strings.Contains(v, "project") {
		t.Fatalf("pins view missing rows:\n%s", v)
	}
	m = wsGo(t, m, "d")
	if cap.deleted != (api.Pin{ItemType: "issue", ItemID: "i1"}) {
		t.Fatalf("deleted = %+v", cap.deleted)
	}
	if m.notice != "Pin removed" {
		t.Fatalf("notice = %q", m.notice)
	}
	m = wsGo(t, m, "J")
	if len(cap.reordered.Items) != 3 || cap.reordered.Items[0].ID != "pin2" || cap.reordered.Items[1].ID != "pin1" || cap.reordered.Items[2].ID != "pin3" {
		t.Fatalf("reorder = %+v", cap.reordered)
	}
}

func TestPinsReorderWithSearch(t *testing.T) {
	m, cap := pinsModel(t)
	// Search "issue" -> filtered [pin1, pin3]; J moves pin1 one step down in the full list
	// but must reorder ALL pins, not just the filtered subset.
	m, _ = send(t, m, "/")
	for _, k := range "issue" {
		m, _ = send(t, m, string(k))
	}
	m, _ = send(t, m, "enter")
	if got := m.pinsFiltered(); len(got) != 2 {
		t.Fatalf("filtered = %+v", got)
	}
	m = wsGo(t, m, "J")
	if len(cap.reordered.Items) != 3 {
		t.Fatalf("reorder must contain all pins: %+v", cap.reordered)
	}
	ids := []string{}
	for _, it := range cap.reordered.Items {
		ids = append(ids, it.ID)
	}
	if strings.Join(ids, ",") != "pin2,pin1,pin3" {
		t.Fatalf("reorder order = %v", ids)
	}
}

func TestPinsCreateAndFeedback(t *testing.T) {
	m, cap := pinsModel(t)
	m = wsGo(t, m, "a")
	if m.wsMode != wsPinsForm {
		t.Fatalf("mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "tab")
	for _, k := range "p9" {
		m, _ = send(t, m, string(k))
	}
	m = wsGo(t, m, "enter")
	if cap.created != (api.CreatePinRequest{ItemType: "issue", ItemID: "p9"}) {
		t.Fatalf("created = %+v", cap.created)
	}
	m = wsGo(t, m, "f")
	if m.wsMode != wsFeedback {
		t.Fatalf("mode = %v", m.wsMode)
	}
	for _, k := range "hello bug" {
		m, _ = send(t, m, string(k))
	}
	m = wsGo(t, m, "ctrl+enter")
	if cap.feedback.Message != "hello bug" || cap.feedback.Kind != "general" {
		t.Fatalf("feedback = %+v", cap.feedback)
	}
}

func TestPinsWhatsNew(t *testing.T) {
	m, cap := pinsModel(t)
	m = wsGo(t, m, "w")
	if m.wsMode != wsWhatsNew {
		t.Fatalf("mode = %v", m.wsMode)
	}
	if v := m.renderString(); !strings.Contains(v, "What's new") || !strings.Contains(v, "0.3.0") {
		t.Fatalf("whats-new view:\n%s", v)
	}
	m = wsGo(t, m, "s")
	if cap.seen != "0.3.0" || m.notice != "Marked 0.3.0 as seen" {
		t.Fatalf("seen=%q notice=%q", cap.seen, m.notice)
	}
}

func TestPinsGolden(t *testing.T) {
	t.Setenv("NO_COLOR", "1") // golden is mono; CI runs NO_COLOR=1
	for _, tc := range []struct{ w, h int }{{120, 35}, {80, 24}, {40, 20}} {
		t.Run(fmt.Sprint(tc.w), func(t *testing.T) {
			m, _ := pinsModel(t)
			m = apply(m, tea.WindowSizeMsg{Width: tc.w, Height: tc.h})
			got := m.renderString()
			path := filepath.Join("testdata", "golden", "pins-"+fmt.Sprint(tc.w)+"x"+fmt.Sprint(tc.h)+".txt")
			if *updateGolden {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing golden %s (run -update): %v", path, err)
			}
			if got != string(want) {
				t.Errorf("golden %s mismatch\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
			}
		})
	}
}
