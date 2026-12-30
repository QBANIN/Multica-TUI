package tui

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

func commentActionModel(t *testing.T) (Model, *[]string) {
	t.Helper()
	var actions []string
	m := newModelWithDetail(fakeFetch(sampleIssues(), nil), func(context.Context, string) (Detail, error) {
		return sampleDetail(), nil
	}, nil, "https://api.multica.ai", newStyles(false), false)
	m.commentAction = func(_ context.Context, id, action string) (api.Comment, error) {
		actions = append(actions, id+":"+action)
		cm := api.Comment{ID: id, AuthorID: "u-1", Body: "first comment", UpdatedAt: "2026-12-23T10:00:00Z"}
		switch action {
		case "resolve", "restore":
			if action == "resolve" {
				ts := "2026-12-23T12:00:00Z"
				cm.ResolvedAt = &ts
			}
		case "pin":
			ts := "2026-12-23T12:00:00Z"
			cm.PinnedAt = &ts
		}
		if action == "restore" {
			cm.ResolvedAt, cm.PinnedAt = nil, nil
		}
		return cm, nil
	}
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	m, _ = send(t, m, "2")
	m, _ = send(t, m, "enter")
	m, _ = send(t, m, "enter")
	m = apply(m, detailLoadedMsg{detail: sampleDetail(), err: nil})
	return m, &actions
}

func runCommentAction(t *testing.T, m Model, key string) Model {
	t.Helper()
	m2, cmd := send(t, m, key)
	if cmd == nil {
		t.Fatalf("%s: expected a command", key)
	}
	return apply(m2, cmd())
}

func TestCommentResolvePinRestoreKeys(t *testing.T) {
	m, actions := commentActionModel(t)
	m = runCommentAction(t, m, "R")
	if !m.comments[0].Resolved() || !strings.Contains(m.renderString(), "[resolved]") {
		t.Fatalf("R should resolve: %+v\n%s", m.comments[0], m.renderString())
	}
	m = runCommentAction(t, m, "R") // toggle back
	if m.comments[0].Resolved() {
		t.Fatal("R should unresolve")
	}
	m = runCommentAction(t, m, "P")
	if !m.comments[0].Pinned() || !strings.Contains(m.renderString(), "[pinned]") {
		t.Fatalf("P should pin: %+v", m.comments[0])
	}
	m = runCommentAction(t, m, "U") // restore = unresolve + unpin
	if m.comments[0].Pinned() || m.comments[0].Resolved() {
		t.Fatalf("U should restore: %+v", m.comments[0])
	}
	want := "c1:resolve c1:unresolve c1:pin c1:restore"
	if got := strings.Join(*actions, " "); got != want {
		t.Errorf("actions = %q, want %q", got, want)
	}
}

func TestCommentActionNoopRestoreAndNonComment(t *testing.T) {
	m, actions := commentActionModel(t)
	m, _ = send(t, m, "U") // already open/unpinned: no API call
	if len(*actions) != 0 || !strings.Contains(m.notice, "already") {
		t.Fatalf("U on open comment: actions=%v notice=%q", *actions, m.notice)
	}
	m, _ = send(t, m, "a") // activity tab: R does nothing
	m, cmd := send(t, m, "R")
	if cmd != nil || len(*actions) != 0 {
		t.Fatalf("R on activity: cmd=%v actions=%v", cmd, *actions)
	}
}

func TestPinnedCommentFirst(t *testing.T) {
	d := sampleDetail()
	ts := "2026-12-23T12:00:00Z"
	d.Comments[1].PinnedAt = &ts
	m := detailModel(t, d, nil)
	if first := m.feedItems()[0]; first.kind != feedComment || first.comment != 1 {
		t.Fatalf("pinned comment should be first, got %+v", first)
	}
}

// Regression (reviewer major 2): pinning the second comment reorders the
// feed; the cursor must follow it, and a following R must hit it.
func TestPinFollowsCursor(t *testing.T) {
	m, _ := commentActionModel(t)
	m, _ = send(t, m, "j") // select c2
	m = runCommentAction(t, m, "P")
	if item, ok := m.selectedFeedItem(); !ok || item.kind != feedComment || item.comment != 1 {
		t.Fatalf("cursor should follow pinned c2, selected=%+v ok=%v", item, ok)
	}
	m = runCommentAction(t, m, "P") // unpin toggle
	if m.comments[1].Pinned() {
		t.Fatal("second P should unpin")
	}
}

func TestFloatingWindowCommentKeys(t *testing.T) {
	m := multiModel(t, 120, 24)
	m.commentAction = func(_ context.Context, id, action string) (api.Comment, error) {
		return api.Comment{ID: id, AuthorID: "u-1", Body: "first comment"}, nil
	}
	m, cmd := send(t, m, "enter") // floating detail, view stays list
	if cmd == nil || !m.multiActive() {
		t.Fatalf("want floating detail, cmd=%v multi=%v", cmd, m.multiActive())
	}
	m = apply(m, detailLoadedMsg{detail: sampleDetail()})
	if _, cmd := send(t, m, "P"); cmd == nil {
		t.Fatal("P in floating detail should return an action cmd")
	}
}

func TestCommentActionErrorAndBusy(t *testing.T) {
	m, _ := commentActionModel(t)
	m.commentAction = func(_ context.Context, id, _ string) (api.Comment, error) {
		return api.Comment{}, context.Canceled
	}
	m, cmd := send(t, m, "R")
	m = apply(m, cmd())
	if !strings.Contains(m.notice, "failed") || m.commentBusy {
		t.Fatalf("error notice/busy = %q %v", m.notice, m.commentBusy)
	}
	// busy blocks a second action
	m.commentBusy = true
	if _, cmd := send(t, m, "R"); cmd != nil {
		t.Fatal("busy should block R")
	}
}

func TestRestoreOnlyResolved(t *testing.T) {
	m, actions := commentActionModel(t)
	m.comments[0].ResolvedAt = strptr("2026-12-23T12:00:00Z")
	m = runCommentAction(t, m, "U")
	if len(*actions) != 1 || (*actions)[0] != "c1:restore" {
		t.Fatalf("actions = %v", *actions)
	}
}
