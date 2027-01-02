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

func TestP2Endpoints(t *testing.T) {
	var paths []string
	var lastBody string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		if r.Body != nil {
			b := make([]byte, 512)
			n, _ := r.Body.Read(b)
			lastBody = string(b[:n])
		}
		switch r.URL.Path {
		case "/api/issues/i1/pull-requests":
			_, _ = w.Write([]byte(`{"pull_requests":[{"number":42,"title":"Fix","state":"open","url":"https://x/42"}]}`))
		case "/api/squads/s1/activity":
			_, _ = w.Write([]byte(`[{"id":"a1","type":"handoff","body":"handoff to lead"}]`))
		case "/api/agent-templates":
			_, _ = w.Write([]byte(`{"templates":[{"key":"t1","name":"T1","instructions":"do it"}]}`))
		case "/api/agent-builder/sessions/bs1/messages":
			if r.Method == "POST" {
				_, _ = w.Write([]byte(`{"id":"m1","role":"user","content":"hi"}`))
				return
			}
			_, _ = w.Write([]byte(`[{"id":"m1","role":"user","content":"hi"}]`))
		case "/api/chat/sessions/c1/messages":
			_, _ = w.Write([]byte(`{}`))
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})

	prs, err := c.IssuePullRequests(context.Background(), "i1")
	if err != nil || len(prs) != 1 || prs[0].Number != 42 {
		t.Fatalf("prs=%+v err=%v", prs, err)
	}
	act, err := c.ListSquadActivity(context.Background(), "s1")
	if err != nil || len(act) != 1 || act[0].Type != "handoff" {
		t.Fatalf("activity=%+v err=%v", act, err)
	}
	tmpls, err := c.ListAgentTemplates(context.Background())
	if err != nil || len(tmpls) != 1 || tmpls[0].Key != "t1" {
		t.Fatalf("templates=%+v err=%v", tmpls, err)
	}
	if _, err := c.AgentBuilderSend(context.Background(), "bs1", "hi"); err != nil {
		t.Fatalf("builder send: %v", err)
	}
	msgs, err := c.AgentBuilderMessages(context.Background(), "bs1")
	if err != nil || len(msgs) != 1 {
		t.Fatalf("builder msgs=%+v err=%v", msgs, err)
	}
	if err := c.SendChatMessageWithContext(context.Background(), "c1", "hello", "m9", "p1"); err != nil {
		t.Fatalf("chat ctx: %v", err)
	}
	if !strings.Contains(lastBody, `"quote_id":"m9"`) || !strings.Contains(lastBody, `"project_id":"p1"`) {
		t.Errorf("chat body = %s", lastBody)
	}
	if len(paths) != 6 {
		t.Errorf("paths = %v", paths)
	}
}
