package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestP2BillingAndCollab(t *testing.T) {
	var bodies []string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		bodies = append(bodies, r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery+" "+string(b))
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api/cloud-subscriptions/plan-changes/preview":
			_, _ = w.Write([]byte(`{"plan":"business","proration_amount":12.5,"currency":"usd","expected_subscription_version":3,"quoted_at":"2026-12-28T00:00:00Z"}`))
		case "/api/cloud-subscriptions/plan-changes":
			_, _ = w.Write([]byte(`{"plan":"business","summary":{"entitlement":{"plan":"business"},"billing_interval":"monthly","human_members":2,"subscription_version":4}}`))
		case "/api/cloud-subscriptions/plan-changes/scheduled":
			w.WriteHeader(http.StatusNoContent)
		case "/api/cloud-subscriptions/trial":
			_, _ = w.Write([]byte(`{"summary":{"entitlement":{"plan":"business"},"trial":{"kind":"active","ends_at":"2027-01-28T00:00:00Z"}}}`))
		case "/api/docs/d1/collab-ticket":
			_, _ = w.Write([]byte(`{"enabled":true,"url":"wss://x/collab","ticket":"tk"}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()
	preview, err := c.PreviewPlanChange(ctx, "business")
	if err != nil || preview.Plan != "business" || preview.ExpectedVersion != 3 {
		t.Fatalf("preview = %+v, err %v", preview, err)
	}
	if _, err := c.ChangePlan(ctx, "business", "idem-1", preview); err != nil {
		t.Fatalf("ChangePlan: %v", err)
	}
	if err := c.CancelScheduledPlanChange(ctx); err != nil {
		t.Fatalf("CancelScheduledPlanChange: %v", err)
	}
	sum, err := c.StartTrial(ctx, "tui")
	if err != nil || sum == nil || sum.Trial == nil || sum.Trial.Kind != "active" {
		t.Fatalf("StartTrial = %+v, err %v", sum, err)
	}
	ticket, err := c.DocCollabTicket(ctx, "d1")
	if err != nil || !ticket.Enabled || ticket.Ticket != "tk" {
		t.Fatalf("ticket = %+v, err %v", ticket, err)
	}
	var change map[string]any
	if err := json.Unmarshal([]byte(bodies[1][len("POST /api/cloud-subscriptions/plan-changes "):]), &change); err != nil {
		t.Fatalf("change body %v: %v", bodies[1], err)
	}
	if change["idempotency_key"] != "idem-1" || change["accepted_proration_amount"] != 12.5 {
		t.Fatalf("change body = %v", change)
	}
	if !strings.Contains(bodies[3], "trigger_source=tui") {
		t.Fatalf("trial call = %q", bodies[3])
	}
}

func TestAttachmentIsHTML(t *testing.T) {
	for _, ct := range []string{"text/html", "text/html; charset=utf-8", "application/xhtml+xml"} {
		if !(Attachment{ContentType: ct}).IsHTML() {
			t.Errorf("%s not HTML", ct)
		}
	}
	if (Attachment{ContentType: "text/plain"}).IsHTML() {
		t.Error("text/plain is HTML")
	}
}
