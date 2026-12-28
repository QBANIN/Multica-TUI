package api

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/config"
)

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
	}, config.Config{Token: "tok"})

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
