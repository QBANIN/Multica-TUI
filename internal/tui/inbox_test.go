package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

func inboxModel(t *testing.T, width int) (Model, *[]string, *time.Time) {
	t.Helper()
	var calls []string
	var snoozedUntil time.Time
	items := []api.InboxItem{
		{ID: "n1", Type: "new_comment", IssueID: strptr("i1"), IssueIdentifier: strptr("PRIV-1"), IssueTitle: strptr("Fix thing"), Title: "snapshot", Read: false, CreatedAt: "2026-12-27T10:00:00Z"},
		{ID: "n2", Type: "mentioned", Title: "Mentioned you", Read: true, CreatedAt: "2026-12-26T10:00:00Z"},
	}
	m := wsModel(t, width)
	m = m.WithInbox(
		func(context.Context) ([]api.InboxItem, error) { calls = append(calls, "list"); return items, nil },
		func(_ context.Context, id string) error {
			calls = append(calls, "read:"+id)
			for i := range items {
				if items[i].ID == id {
					items[i].Read = true
				}
			}
			return nil
		},
		func(_ context.Context, id string) error {
			calls = append(calls, "unread:"+id)
			for i := range items {
				if items[i].ID == id {
					items[i].Read = false
				}
			}
			return nil
		},
		func(_ context.Context, id string) error { calls = append(calls, "archive:"+id); return nil },
		func(_ context.Context, id string, until time.Time) error {
			calls = append(calls, "snooze:"+id)
			snoozedUntil = until
			return nil
		},
		func(context.Context) error { calls = append(calls, "mark-all"); return nil },
	)
	// Rail: Inbox is key "3".
	m = wsGo(t, m, "3")
	if m.currentScreen != ScreenInbox {
		t.Fatalf("screen = %q", m.currentScreen)
	}
	if len(m.inboxItems) != 2 {
		t.Fatalf("inboxItems = %v err=%v", m.inboxItems, m.inboxErr)
	}
	return m, &calls, &snoozedUntil
}

func TestInboxListAndToggle(t *testing.T) {
	m, calls, _ := inboxModel(t, 120)
	if v := m.renderString(); !strings.Contains(v, "Fix thing") || !strings.Contains(v, "1 unread") {
		t.Errorf("view missing inbox rows:\n%s", v)
	}
	m = wsGo(t, m, "x") // unread -> read
	if len(*calls) == 0 || (*calls)[len(*calls)-2] != "read:n1" {
		t.Errorf("calls = %v", *calls)
	}
	m = wsGo(t, m, "x") // now read -> unread
	if (*calls)[len(*calls)-2] != "unread:n1" {
		t.Errorf("calls = %v", *calls)
	}
	// At >=80 cols ↑/↓ cycles the rail (main behaviour); narrow moves the cursor.
	m = apply(m, tea.WindowSizeMsg{Width: 39, Height: 24})
	m = apply(m, tea.WindowSizeMsg{Width: 39, Height: 24})
	m = wsGo(t, m, "down")
	if m.inboxCursor != 1 {
		t.Errorf("cursor = %d", m.inboxCursor)
	}
	m = wsGo(t, m, "a")
	if (*calls)[len(*calls)-2] != "archive:n2" {
		t.Errorf("calls = %v", *calls)
	}
}

func TestInboxSnoozeAndMarkAll(t *testing.T) {
	m, calls, until := inboxModel(t, 120)
	before := time.Now()
	m = wsGo(t, m, "s")
	if (*calls)[len(*calls)-2] != "snooze:n1" {
		t.Fatalf("calls = %v", *calls)
	}
	if d := *until; d.Before(before.Add(59*time.Minute)) || d.After(before.Add(61*time.Minute)) {
		t.Errorf("snooze until = %v, want ~+1h from %v", d, before)
	}
	m = wsGo(t, m, "M")
	if (*calls)[len(*calls)-2] != "mark-all" {
		t.Errorf("calls = %v", *calls)
	}
}

func TestInboxErrorAndEmpty(t *testing.T) {
	m := wsModel(t, 120)
	m = m.WithInbox(func(context.Context) ([]api.InboxItem, error) { return nil, errors.New("boom") },
		nil, nil, nil, nil, nil)
	m = wsGo(t, m, "3")
	if m.inboxErr == nil || !strings.Contains(m.renderString(), "retry") {
		t.Fatalf("err view: err=%v\n%s", m.inboxErr, m.renderString())
	}
	m2 := wsModel(t, 40)
	m2 = m2.WithInbox(func(context.Context) ([]api.InboxItem, error) { return []api.InboxItem{}, nil },
		nil, nil, nil, nil, nil)
	m2 = wsGo(t, m2, "3")
	if v := m2.renderString(); !strings.Contains(v, "Inbox is empty") {
		t.Errorf("narrow empty view:\n%s", v)
	}
	_, cmd := send(t, m2, "x") // no-op on empty list
	if cmd != nil {
		t.Error("x on empty inbox should be a no-op")
	}
}

func TestInboxNarrowView(t *testing.T) {
	m, _, _ := inboxModel(t, 39)
	v := m.renderString()
	if !strings.Contains(v, "Fix thing") || !strings.Contains(v, "? help") {
		t.Errorf("narrow view:\n%s", v)
	}
	for _, line := range strings.Split(v, "\n") {
		plain := stripANSIForTest(line)
		if len([]rune(plain)) > 39 {
			t.Errorf("line wider than 40: %q", plain)
		}
	}
	_ = keyMsg{}
}

func TestInboxEnterRefetchesAfterError(t *testing.T) {
	m := wsModel(t, 120)
	calls := 0
	m = m.WithInbox(
		func(context.Context) ([]api.InboxItem, error) {
			calls++
			if calls == 1 {
				return nil, errors.New("boom")
			}
			return []api.InboxItem{{ID: "n1", Type: "mentioned", Title: "hi"}}, nil
		}, nil, nil, nil, nil, nil)
	m, cmd := m.inboxEnter()
	m, _ = applyCmd(m, cmd())
	if m.inboxErr == nil {
		t.Fatal("first load should error")
	}
	m, cmd = m.inboxEnter()
	if cmd == nil {
		t.Fatal("re-enter after error should refetch")
	}
	m, _ = applyCmd(m, cmd())
	if m.inboxErr != nil || len(m.inboxItems) != 1 {
		t.Fatalf("second load: err=%v items=%v", m.inboxErr, m.inboxItems)
	}
}
