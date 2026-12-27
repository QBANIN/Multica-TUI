package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestPinsAndFeedbackEndpoints(t *testing.T) {
	var got []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.RequestURI())
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/pins":
			_, _ = w.Write([]byte(`[{"id":"pin1","item_type":"issue","item_id":"i1","position":1}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/pins":
			_, _ = w.Write([]byte(`{"id":"pin2","item_type":"project","item_id":"p1","position":2}`))
		case r.Method == http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPut && r.URL.Path == "/api/pins/reorder":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/api/feedback":
			_, _ = w.Write([]byte(`{"id":"fb1","created_at":"2026-12-26T00:00:00Z"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/me/whats-new/seen":
			w.WriteHeader(http.StatusNoContent)
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()

	pins, err := c.ListPins(ctx)
	if err != nil || len(pins) != 1 || pins[0].ItemType != "issue" {
		t.Fatalf("ListPins = %+v err=%v", pins, err)
	}
	if _, err := c.CreatePin(ctx, CreatePinRequest{ItemType: "project", ItemID: "p1"}); err != nil {
		t.Fatalf("CreatePin err=%v", err)
	}
	if err := c.DeletePin(ctx, "issue", "i1"); err != nil {
		t.Fatalf("DeletePin err=%v", err)
	}
	if err := c.ReorderPins(ctx, ReorderPinsRequest{Items: []ReorderItem{{ID: "pin1", Position: 1}}}); err != nil {
		t.Fatalf("ReorderPins err=%v", err)
	}
	if _, err := c.CreateFeedback(ctx, CreateFeedbackRequest{Message: "hi", Kind: "bug"}); err != nil {
		t.Fatalf("CreateFeedback err=%v", err)
	}
	if err := c.MarkWhatsNewSeen(ctx, "0.3.0"); err != nil {
		t.Fatalf("MarkWhatsNewSeen err=%v", err)
	}
	if !strings.Contains(got[0], "include=view") || !strings.Contains(got[2], "/api/pins/issue/i1") {
		t.Errorf("requests = %v", got)
	}
}
