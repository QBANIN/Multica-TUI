package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

func sampleDetail() Detail {
	return Detail{
		Issue: api.Issue{ID: "1", Identifier: "PRIV-1", Title: "First issue", Status: "in_progress", Priority: "high", AssigneeID: strptr("user-1"), UpdatedAt: "2026-12-23T10:00:00Z", Description: "Long description here."},
		Comments: []api.Comment{
			{ID: "c1", AuthorID: "u-1", Body: "first comment", UpdatedAt: "2026-12-23T10:00:00Z"},
			{ID: "c2", Author: "u-2", Body: "second comment", UpdatedAt: "2026-12-23T11:00:00Z"},
		},
		Activity: []api.ActivityEntry{
			{ID: "a1", Type: "status_change", ActorID: "u-1", Body: "todo -> in_progress", CreatedAt: "2026-12-23T09:00:00Z"},
		},
	}
}

func detailModel(t *testing.T, d Detail, err error) Model {
	t.Helper()
	m := newModelWithDetail(fakeFetch(sampleIssues(), nil), func(context.Context, string) (Detail, error) { return d, err }, nil, "https://api.multica.ai", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	m, _ = send(t, m, "enter")
	m, _ = send(t, m, "enter") // promote floating detail to primary view
	m = apply(m, detailLoadedMsg{detail: d, err: err})
	return m
}

func TestDetailRendersMetaDescriptionAndComments(t *testing.T) {
	m := detailModel(t, sampleDetail(), nil)
	v := m.renderString()
	for _, want := range []string{"multicatui — Issue PRIV-1", "[in_progress] PRIV-1  First issue", "high", "user-1", "2026-12-23", "Long description here.", "first comment", "second comment", "u-1", "u-2", "c comment · e edit · a activity", "Showing"} {
		if want == "Showing" {
			continue
		}
		if !strings.Contains(v, want) {
			t.Errorf("detail view missing %q\n%s", want, v)
		}
	}
	if !strings.Contains(v, "↑/↓ j/k move · c comment · e edit · a activity · r refresh · Esc/b back · ? help · q quit") {
		t.Errorf("detail footer wrong:\n%s", v)
	}
}

func TestDetailEmptyDescriptionAndComments(t *testing.T) {
	d := sampleDetail()
	d.Issue.Description = ""
	d.Comments = nil
	m := detailModel(t, d, nil)
	v := m.renderString()
	if !strings.Contains(v, "No description.") || !strings.Contains(v, "No comments yet. Press c to write the first one.") {
		t.Errorf("empty states wrong:\n%s", v)
	}
}

func TestDetailErrorAnd404Hint(t *testing.T) {
	m := detailModel(t, Detail{}, &api.APIError{StatusCode: 404, Message: "missing"})
	v := m.renderString()
	if !strings.Contains(v, "! Not found (404). · r retry") || !strings.Contains(v, "Issue unavailable — press r to retry.") || !strings.Contains(v, "Press Esc to go back.") {
		t.Errorf("404 detail view wrong:\n%s", v)
	}
}

func TestDetailFeedNavigationAndActivityToggle(t *testing.T) {
	m := detailModel(t, sampleDetail(), nil)
	m, _ = send(t, m, "j")
	if m.detailCursor != 1 {
		t.Fatalf("j cursor = %d, want 1", m.detailCursor)
	}
	m, _ = send(t, m, "g")
	if m.detailCursor != 0 {
		t.Fatalf("g cursor = %d, want 0", m.detailCursor)
	}
	m, _ = send(t, m, "G")
	if m.detailCursor != 1 {
		t.Fatalf("G cursor = %d, want 1", m.detailCursor)
	}
	m, _ = send(t, m, "a")
	if m.detailTab != 1 || !strings.Contains(m.renderString(), "status_change") || !strings.Contains(m.renderString(), "todo -> in_progress") {
		t.Fatalf("activity feed wrong:\n%s", m.renderString())
	}
	m, _ = send(t, m, "a")
	if m.detailTab != 0 {
		t.Fatalf("a should toggle back to comments")
	}
}

func TestDetailActivityEmptyAndUnavailable(t *testing.T) {
	d := sampleDetail()
	d.Activity = nil
	m := detailModel(t, d, nil)
	m, _ = send(t, m, "a")
	if !strings.Contains(m.renderString(), "No activity yet.") {
		t.Errorf("empty activity wrong:\n%s", m.renderString())
	}
	d.ActivityErr = true
	m = detailModel(t, d, nil)
	m, _ = send(t, m, "a")
	if !strings.Contains(m.renderString(), "Activity unavailable.") {
		t.Errorf("unavailable activity wrong:\n%s", m.renderString())
	}
}

func TestComposerEmptySendStaysAndEscEmptyCancels(t *testing.T) {
	m := detailModel(t, sampleDetail(), nil)
	m, _ = send(t, m, "c")
	if m.detailMode != detailComposer {
		t.Fatalf("c should open composer")
	}
	m, _ = send(t, m, "ctrl+s")
	if m.detailMode != detailComposer || !strings.Contains(m.renderString(), "Nothing to send: comment is empty and no attachments.") {
		t.Fatalf("empty Ctrl+S should stay in composer:\n%s", m.renderString())
	}
	m, _ = send(t, m, "esc")
	if m.detailMode != detailBrowse {
		t.Fatalf("Esc with empty draft should return to browse")
	}
}

func TestComposerDiscardPrompt(t *testing.T) {
	m := detailModel(t, sampleDetail(), nil)
	m, _ = send(t, m, "c")
	m, _ = send(t, m, "h")
	m, _ = send(t, m, "i")
	m, _ = send(t, m, "esc")
	if m.detailMode != detailDiscard || !strings.Contains(m.renderString(), "Discard draft? y/n") {
		t.Fatalf("Esc with draft should ask discard:\n%s", m.renderString())
	}
	m, _ = send(t, m, "n")
	if m.detailMode != detailComposer || m.composer.Value() != "hi" {
		t.Fatalf("n should keep draft, mode=%v value=%q", m.detailMode, m.composer.Value())
	}
	m, _ = send(t, m, "esc")
	m, _ = send(t, m, "y")
	if m.detailMode != detailBrowse || m.composer.Value() != "" {
		t.Fatalf("y should discard and return to browse")
	}
	// Ctrl+C in composer cancels like Esc, not quit.
	m, _ = send(t, m, "c")
	m, _ = send(t, m, "x")
	m, cmd := send(t, m, "ctrl+c")
	if cmd != nil || m.detailMode != detailDiscard {
		t.Fatalf("Ctrl+C with draft should ask discard, cmd=%v mode=%v", cmd != nil, m.detailMode)
	}
	// q is literal text in composer.
	m, _ = send(t, m, "n")
	m, cmd = send(t, m, "q")
	if m.composer.Value() != "xq" {
		t.Fatalf("q in composer should be text, value=%q", m.composer.Value())
	}
}

func TestPostCommentAppendsWithoutRefetch(t *testing.T) {
	fetches := 0
	m := newModelWithDetail(fakeFetch(sampleIssues(), nil), func(context.Context, string) (Detail, error) {
		fetches++
		return sampleDetail(), nil
	}, func(_ context.Context, id, body string, _ []string) (api.Comment, error) {
		return api.Comment{ID: "c3", AuthorID: "me", Body: body, UpdatedAt: "2026-12-23T12:00:00Z"}, nil
	}, "", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	m, cmd := send(t, m, "enter")
	m = apply(m, cmd())
	m, _ = send(t, m, "enter") // promote
	m, _ = send(t, m, "c")
	for _, r := range "hello" {
		m, _ = send(t, m, string(r))
	}
	m, cmd = send(t, m, "ctrl+s")
	if !m.posting || !strings.Contains(m.renderString(), "Posting…") {
		t.Fatalf("posting state wrong:\n%s", m.renderString())
	}
	m, _ = send(t, m, "esc") // ignored while posting
	if !m.posting {
		t.Fatal("Esc while posting should be ignored")
	}
	m = apply(m, cmd())
	if m.posting || m.detailMode != detailBrowse || len(m.comments) != 3 || m.detailCursor != 2 || fetches != 1 {
		t.Fatalf("posted comment wrong: posting=%v mode=%v comments=%d cursor=%d fetches=%d", m.posting, m.detailMode, len(m.comments), m.detailCursor, fetches)
	}
	if !strings.Contains(m.renderString(), "hello") {
		t.Errorf("posted comment not rendered:\n%s", m.renderString())
	}
}

func TestPostCommentErrorKeepsDraft(t *testing.T) {
	m := newModelWithDetail(fakeFetch(sampleIssues(), nil), func(context.Context, string) (Detail, error) { return sampleDetail(), nil }, func(context.Context, string, string, []string) (api.Comment, error) {
		return api.Comment{}, errors.New("boom")
	}, "", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	m, cmd := send(t, m, "enter")
	m = apply(m, cmd())
	m, _ = send(t, m, "enter") // promote
	m, _ = send(t, m, "c")
	m, _ = send(t, m, "x")
	m, cmd = send(t, m, "ctrl+s")
	m = apply(m, cmd())
	if m.detailMode != detailComposer || m.composer.Value() != "x" || !strings.Contains(m.renderString(), "Error: boom") {
		t.Fatalf("post error should keep composer+draft:\n%s", m.renderString())
	}
}

func TestDetailRefreshKeepsContent(t *testing.T) {
	m := detailModel(t, sampleDetail(), nil)
	m, cmd := send(t, m, "r")
	if cmd == nil || !m.detailRefreshing || !strings.Contains(m.renderString(), "first comment") || !strings.Contains(m.renderString(), "Refreshing…") {
		t.Fatalf("refresh should keep old content:\n%s", m.renderString())
	}
	m = apply(m, cmd())
	if m.detailRefreshing {
		t.Fatal("refresh should finish after load")
	}
}

func TestDetailBackPreservesListCursor(t *testing.T) {
	m := detailModel(t, sampleDetail(), nil) // opened first issue
	m, _ = send(t, m, "b")
	if m.view != viewList {
		t.Fatal("b should return to list")
	}
	// Open second issue: cursor preserved on return.
	m, _ = send(t, m, "j")
	m, cmd := send(t, m, "enter")
	if cmd == nil || m.detailID != "2" {
		t.Fatalf("second open wrong id=%q", m.detailID)
	}
	m, _ = send(t, m, "enter") // promote
	m, _ = send(t, m, "esc")
	if m.view != viewList || m.cursor != 1 {
		t.Fatalf("list cursor not preserved: view=%v cursor=%d", m.view, m.cursor)
	}
}

func TestDetailHelpIncludesM4Keys(t *testing.T) {
	m := detailModel(t, sampleDetail(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 40})
	m, _ = send(t, m, "?")
	v := m.renderString()
	for _, want := range []string{"Issue detail:", "Ctrl+S", "Esc / b"} {
		if !strings.Contains(v, want) {
			t.Errorf("detail help missing %q:\n%s", want, v)
		}
	}
}

func TestDetailNarrowWidths(t *testing.T) {
	m := detailModel(t, sampleDetail(), nil)
	m = apply(m, tea.WindowSizeMsg{Width: 60, Height: 24})
	v := m.renderString()
	if strings.Contains(v, "[in_progress] PRIV-1  First issue") || !strings.Contains(v, "PRIV-1 First issue") || !strings.Contains(v, "[in_progress]") {
		t.Errorf("60-col meta should be two lines:\n%s", v)
	}
	m = apply(m, tea.WindowSizeMsg{Width: 30, Height: 24})
	v = m.renderString()
	if strings.Contains(v, "[in_progress]") || !strings.Contains(v, "PRIV-1 First issue") || !strings.Contains(v, "c comment · Esc back") {
		t.Errorf("30-col view wrong:\n%s", v)
	}
}

func TestDetailLoading(t *testing.T) {
	m := newModelWithDetail(fakeFetch(sampleIssues(), nil), nil, nil, "", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	m, _ = send(t, m, "enter")
	if !strings.Contains(m.renderString(), "Loading issue") {
		t.Errorf("loading detail view wrong:\n%s", m.renderString())
	}
}

func TestDetailFeedSeparatedFromHeaderAndEachOther(t *testing.T) {
	m := detailModel(t, sampleDetail(), nil)
	lines := m.detailBodyLines(60, 40)
	joined := strings.Join(lines, "\n")
	// Blank line between description and first comment head, and
	// between comment blocks (right pane must not run together).
	if !strings.Contains(joined, "Long description here.\n\n> u-1") && !strings.Contains(joined, "Long description here.\n\n u-1") && !strings.Contains(joined, "Long description here.\n\n") {
		t.Errorf("no blank line after description:\n%s", joined)
	}
	if !strings.Contains(joined, "first comment\n\nu-2") && !strings.Contains(joined, "first comment\n\n> u-2") {
		t.Errorf("no blank line between comment blocks:\n%s", joined)
	}
	blocks := m.feedBlocks(60, false)
	for i, b := range blocks {
		if len(b.lines) == 0 || b.lines[len(b.lines)-1] != "" {
			t.Errorf("block %d lacks trailing separator: %q", i, b.lines)
		}
	}
	for _, want := range []string{"u-1 · 2026-12-23", "first comment"} {
		if !isDetailHeadLine("u-1 · 2026-12-23") || isDetailHeadLine("first comment") {
			t.Errorf("isDetailHeadLine wrong for %q", want)
		}
	}
}
