package api

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/QBANIN/multicatui/internal/config"
)

func TestInboxEndpoints(t *testing.T) {
	var got []string
	var snoozeBody string
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/inbox":
			_, _ = w.Write([]byte(`[{"id":"n1","type":"new_comment","severity":"attention","issue_id":"i1","issue_identifier":"PRIV-1","issue_title":"Fix thing","title":"snapshot","read":false,"archived":false,"created_at":"2026-12-27T10:00:00Z"},{"id":"n2","type":"mentioned","severity":"info","title":"Mentioned you","read":true,"created_at":"2026-12-26T10:00:00Z"}]`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/inbox/n1/read":
			_, _ = w.Write([]byte(`{"count":2}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/inbox/n1/unread":
			_, _ = w.Write([]byte(`{"id":"n1","type":"new_comment","read":false,"title":"Fix thing"}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/inbox/n1/archive":
			_, _ = w.Write([]byte(`{"item":{"id":"n1","title":"Fix thing","read":true,"archived":true}}`))
		case r.Method == http.MethodPost && r.URL.Path == "/api/inbox/n1/snooze":
			buf := make([]byte, 256)
			n, _ := r.Body.Read(buf)
			snoozeBody = string(buf[:n])
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/api/inbox/n1/unsnooze":
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodPost && r.URL.Path == "/api/inbox/mark-all-read":
			_, _ = w.Write([]byte(`{"count":3}`))
		default:
			t.Errorf("unexpected %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	ctx := context.Background()

	items, err := c.ListInbox(ctx)
	if err != nil || len(items) != 2 {
		t.Fatalf("ListInbox = %+v err=%v", items, err)
	}
	if !items[0].Unread() || items[0].DisplayTitle() != "Fix thing" || items[0].IssueRef() != "PRIV-1" {
		t.Errorf("first item: %+v", items[0])
	}
	if items[1].Unread() || items[1].DisplayTitle() != "Mentioned you" {
		t.Errorf("second item: %+v", items[1])
	}
	if items, err := c.ListNotifications(ctx); err != nil || len(items) != 2 {
		t.Errorf("ListNotifications = %+v err=%v", items, err)
	}
	if _, err := c.MarkInboxRead(ctx, "n1"); err != nil {
		t.Errorf("MarkInboxRead err=%v", err)
	}
	if it, err := c.MarkInboxUnread(ctx, "n1"); err != nil || it.Read {
		t.Errorf("MarkInboxUnread = %+v err=%v", it, err)
	}
	if it, err := c.ArchiveInbox(ctx, "n1"); err != nil || !it.Archived {
		t.Errorf("ArchiveInbox = %+v err=%v", it, err)
	}
	until := time.Date(2026, 12, 28, 11, 0, 0, 0, time.UTC)
	if err := c.SnoozeInbox(ctx, "n1", until); err != nil {
		t.Errorf("SnoozeInbox err=%v", err)
	}
	if !strings.Contains(snoozeBody, `"until":"2026-12-28T11:00:00Z"`) {
		t.Errorf("snooze body = %s", snoozeBody)
	}
	if err := c.UnsnoozeInbox(ctx, "n1"); err != nil {
		t.Errorf("UnsnoozeInbox err=%v", err)
	}
	if err := c.MarkAllInboxRead(ctx); err != nil {
		t.Errorf("MarkAllInboxRead err=%v", err)
	}
	for _, want := range []string{"GET /api/inbox", "POST /api/inbox/n1/read", "POST /api/inbox/n1/unread", "POST /api/inbox/n1/archive", "POST /api/inbox/n1/snooze", "POST /api/inbox/n1/unsnooze", "POST /api/inbox/mark-all-read"} {
		if !contains(got, want) {
			t.Errorf("missing request %q in %v", want, got)
		}
	}
}

func TestInboxListError(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"error":"boom"}`))
	}, config.Config{Token: "tok", WorkspaceID: "ws-1"})
	if _, err := c.ListInbox(context.Background()); err == nil {
		t.Fatal("ListInbox should error on 500")
	}
}

func contains(ss []string, want string) bool {
	for _, s := range ss {
		if s == want {
			return true
		}
	}
	return false
}

func TestInboxReadEmptyBody(t *testing.T) {
	c := newTestClient(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}, config.Config{Token: "t"})
	if _, err := c.MarkInboxRead(context.Background(), "n1"); err != nil {
		t.Fatalf("empty body: %v", err)
	}
}
