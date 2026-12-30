package tui

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

func boardIssues() []api.Issue {
	return []api.Issue{
		{ID: "1", Identifier: "PRIV-1", Title: "First issue", Status: "todo", Priority: "high", AssigneeID: strptr("user-1"), UpdatedAt: "2026-12-23T10:00:00Z"},
		{ID: "2", Identifier: "PRIV-2", Title: "Second issue", Status: "todo", Priority: "low"},
		{ID: "3", Identifier: "PRIV-3", Title: "Third issue", Status: "in_progress"},
		{ID: "4", Identifier: "PRIV-4", Title: "Fourth issue", Status: "done"},
		{ID: "5", Identifier: "PRIV-5", Title: "Fifth issue", Status: "custom_status"},
	}
}

func boardModel(t *testing.T, update UpdateIssueFunc) Model {
	t.Helper()
	m := newModelWithWrite(fakeFetch(boardIssues(), nil), nil, nil, nil, update, nil, "https://api.multica.ai", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: boardIssues()})
	m, _ = send(t, m, "2") // Home is initial; go to Issues
	return m
}

func TestBoardColumnsPresentStatusesOnly(t *testing.T) {
	m := boardModel(t, nil)
	m, _ = send(t, m, "v")
	if !m.board {
		t.Fatal("v should enter board")
	}
	cols := m.boardColumns()
	var got []string
	for _, c := range cols {
		got = append(got, c.status)
	}
	// Canonical order first, unknown status last; statuses with no
	// issues (in_review, blocked, ...) must not appear.
	if want := []string{"todo", "in_progress", "done", "custom_status"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("columns = %v, want %v", got, want)
	}
	if len(cols[0].cards) != 2 || len(cols[1].cards) != 1 {
		t.Fatalf("card counts wrong: %+v", cols)
	}
}

func TestBoardToggleBackToListKeepsSelection(t *testing.T) {
	m := boardModel(t, nil)
	m, _ = send(t, m, "v") // cursor 0 -> todo/PRIV-1
	m, _ = send(t, m, "j") // second card in todo
	if iss, ok := m.boardSelected(); !ok || iss.ID != "2" {
		t.Fatalf("board selection = %v, want PRIV-2", iss)
	}
	m, _ = send(t, m, "v")
	if m.board || m.cursor != 1 {
		t.Fatalf("exit board: board=%v cursor=%d, want false/1", m.board, m.cursor)
	}
}

func TestBoardColumnNavigationClampsRow(t *testing.T) {
	m := boardModel(t, nil)
	m, _ = send(t, m, "v")
	m, _ = send(t, m, "j") // row 1 (todo has 2)
	m, _ = send(t, m, "l") // in_progress has 1 card: row clamps to 0
	if m.boardCol != 1 || m.boardRow != 0 {
		t.Fatalf("after l: col=%d row=%d, want 1/0", m.boardCol, m.boardRow)
	}
	m, _ = send(t, m, "right") // done
	m, _ = send(t, m, "right") // custom_status
	m, _ = send(t, m, "h")
	m, _ = send(t, m, "h")
	m, _ = send(t, m, "h") // clamp at first column
	if m.boardCol != 0 {
		t.Fatalf("after h,h: col=%d, want 0", m.boardCol)
	}
	m, _ = send(t, m, "G")
	if m.boardRow != 1 {
		t.Fatalf("G row=%d, want 1", m.boardRow)
	}
	m, _ = send(t, m, "g")
	if m.boardRow != 0 {
		t.Fatalf("g row=%d, want 0", m.boardRow)
	}
}

func TestBoardMovePersistsViaUpdateIssue(t *testing.T) {
	var gotID, gotStatus, gotPriority string
	var gotAid *string
	m := boardModel(t, func(_ context.Context, id, status, priority string, aid *string, typ string, _ *string, _ *string, _ *int) (api.Issue, error) {
		gotID, gotStatus, gotPriority = id, status, priority
		gotAid = aid
		return api.Issue{ID: id, Identifier: "PRIV-1", Title: "First issue", Status: status, Priority: priority, AssigneeID: aid, AssigneeType: typ}, nil
	})
	m, _ = send(t, m, "v")
	m, cmd := send(t, m, ">")
	if cmd == nil {
		t.Fatal("'>' should return an update cmd")
	}
	if m.boardCol != 0 || !m.boardMoving {
		t.Fatalf("before msg: col=%d moving=%v", m.boardCol, m.boardMoving)
	}
	m = apply(m, cmd())
	if gotID != "1" || gotStatus != "in_progress" || gotPriority != "high" || gotAid == nil || *gotAid != "user-1" {
		t.Fatalf("update = %s %s %s aid=%v, want 1 in_progress high user-1", gotID, gotStatus, gotPriority, gotAid)
	}
	if m.boardCol != 1 || m.boardRow != 0 || m.boardMoving || !strings.Contains(m.notice, "Moved PRIV-1 to in_progress") {
		t.Fatalf("after move: col=%d row=%d moving=%v notice=%q", m.boardCol, m.boardRow, m.boardMoving, m.notice)
	}
	if m.issues[0].Status != "in_progress" {
		t.Fatalf("local issue status = %q", m.issues[0].Status)
	}
	// '<' back, then '<' at first column is a no-op with a notice.
	m, cmd = send(t, m, "<")
	m = apply(m, cmd())
	if m.boardCol != 0 {
		t.Fatalf("after '<': col=%d, want 0", m.boardCol)
	}
	m, cmd = send(t, m, "<")
	if cmd != nil || !strings.Contains(m.notice, "first column") {
		t.Fatalf("edge '<': cmd=%v notice=%q", cmd, m.notice)
	}
}

func TestBoardMoveNoUpdateFunction(t *testing.T) {
	m := boardModel(t, nil)
	m, _ = send(t, m, "v")
	m, cmd := send(t, m, ">")
	if cmd != nil || !strings.Contains(m.notice, "No update function") || m.boardCol != 0 {
		t.Fatalf("nil update: cmd=%v notice=%q col=%d", cmd, m.notice, m.boardCol)
	}
}

func TestBoardMoveErrorKeepsColumn(t *testing.T) {
	m := boardModel(t, func(context.Context, string, string, string, *string, string, *string, *string, *int) (api.Issue, error) {
		return api.Issue{}, errors.New("boom")
	})
	m, _ = send(t, m, "v")
	m, cmd := send(t, m, ">")
	m = apply(m, cmd())
	if m.boardCol != 0 || !strings.Contains(m.notice, "Move failed: boom") {
		t.Fatalf("after error: col=%d notice=%q", m.boardCol, m.notice)
	}
}

func TestBoardRendersColumnsAndSelection(t *testing.T) {
	m := boardModel(t, nil)
	m, _ = send(t, m, "v")
	v := ansiRe.ReplaceAllString(m.renderString(), "")
	for _, want := range []string{"BOARD · 5 issues", "todo (2)", "in_progress (1)", "done (1)", "> PRIV-1", "PRIV-2"} {
		if !strings.Contains(v, want) {
			t.Errorf("board view missing %q\n%s", want, v)
		}
	}
	// The 4th column scrolls in at the wider main rail; l thrice reveals it.
	m, _ = send(t, m, "l")
	m, _ = send(t, m, "l")
	m, _ = send(t, m, "l")
	if v := ansiRe.ReplaceAllString(m.renderString(), ""); !strings.Contains(v, "custom_status (1)") {
		t.Errorf("board after l,l should show custom_status column\n%s", v)
	}
	if strings.Contains(v, "in_review") {
		t.Errorf("board should not render absent statuses\n%s", v)
	}
}

func TestBoardNarrowShowsOneColumn(t *testing.T) {
	m := boardModel(t, nil)
	m, _ = send(t, m, "v")
	m = apply(m, tea.WindowSizeMsg{Width: 40, Height: 20})
	v := ansiRe.ReplaceAllString(m.renderString(), "")
	if !strings.Contains(v, "PRIV-1") || strings.Contains(v, "in_progress (1)") {
		t.Errorf("40-col board should show one column only\n%s", v)
	}
	for _, line := range strings.Split(v, "\n") {
		if cellWidth(line) > 40 {
			t.Errorf("line wider than 40: %q", line)
		}
	}
	m, _ = send(t, m, "l")
	if m.boardCol != 1 || m.boardOffset != 1 {
		t.Fatalf("narrow l: col=%d offset=%d, want 1/1", m.boardCol, m.boardOffset)
	}
	if v := ansiRe.ReplaceAllString(m.renderString(), ""); !strings.Contains(v, "PRIV-3") {
		t.Errorf("narrow board after l should show in_progress card\n%s", v)
	}
}

func TestBoardMouseClickSelectsAndDoubleOpens(t *testing.T) {
	m := boardModel(t, nil)
	m, _ = send(t, m, "v")
	_ = m.renderString() // lay out
	colW, _ := boardGeom(rootBodyWidth(m.width, railWidth(m.width)), len(m.boardColumns()))
	x0 := railWidth(m.width) + 2
	click := func(mm Model, x, y int) Model {
		m2, _ := mm.Update(mouseMsg{Button: tea.MouseLeft, Action: mousePress, X: x, Y: y})
		return m2.(Model)
	}
	y := m.bodyTop() + 2 // first card row
	if m2 := click(m, x0+2, y); m2.boardCol != 0 || m2.boardRow != 0 {
		t.Fatalf("click col0 row0: col=%d row=%d", m2.boardCol, m2.boardRow)
	}
	m2 := click(m, x0+colW+3, y)
	if m2.boardCol != 1 || m2.boardRow != 0 {
		t.Fatalf("click col1: col=%d row=%d, want 1/0", m2.boardCol, m2.boardRow)
	}
	m3 := click(m2, x0+colW+3, y) // double click
	if m3.view != viewList || !m3.multiActive() || m3.detailID != "3" {
		t.Fatalf("double click: view=%v multi=%v id=%q", m3.view, m3.multiActive(), m3.detailID)
	}
}

func TestBoardEmptyDoesNotPanic(t *testing.T) {
	m := newModelWithWrite(fakeFetch(nil, nil), nil, nil, nil, nil, nil, "https://api.multica.ai", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: nil})
	m, _ = send(t, m, "2")
	m, _ = send(t, m, "v")
	if !m.board {
		t.Fatal("empty board should still enter board mode")
	}
	for _, k := range []string{"j", "k", "l", "h", "G", "g", "pgdn", "pgup", ">", "<", "enter"} {
		m, _ = send(t, m, k) // must not panic
	}
	m, _ = send(t, m, "v")
	if m.board {
		t.Fatal("v should exit empty board")
	}
}

func TestBoardMoveBareResponseKeepsCard(t *testing.T) {
	m := boardModel(t, func(context.Context, string, string, string, *string, string, *string, *string, *int) (api.Issue, error) {
		return api.Issue{ID: "1"}, nil // bare: no title/status
	})
	m, _ = send(t, m, "v")
	m, cmd := send(t, m, ">")
	m = apply(m, cmd())
	if m.issues[0].Title != "First issue" || m.issues[0].Identifier != "PRIV-1" || m.issues[0].Status != "in_progress" {
		t.Fatalf("bare response wiped card: %+v", m.issues[0])
	}
	if !strings.Contains(m.notice, "Moved PRIV-1 to in_progress") {
		t.Fatalf("notice = %q", m.notice)
	}
}

func TestBoardEnterOpensFloatingWindow(t *testing.T) {
	m := boardModel(t, nil)
	m, _ = send(t, m, "v")
	m, _ = send(t, m, "l") // PRIV-3
	m, _ = send(t, m, "enter")
	if m.detailID != "3" || !m.multiActive() || m.view != viewList {
		t.Fatalf("enter: id=%q multi=%v view=%v, want 3/true/viewList", m.detailID, m.multiActive(), m.view)
	}
}

func TestBoardGolden(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	for _, tc := range []struct {
		name          string
		width, height int
	}{
		{"120x35", 120, 35}, {"80x24", 80, 24}, {"40x20", 40, 20},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := boardModel(t, nil)
			m, _ = send(t, m, "v")
			m = apply(m, tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			got := strings.TrimPrefix(stripANSIForTest(m.renderString()), "\x1b[2J\x1b[H")
			path := "testdata/golden/board-" + tc.name + ".txt"
			if *updateGolden {
				if err := os.WriteFile(path, []byte(got+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing golden %s (run with -update): %v", path, err)
			}
			if got+"\n" != string(want) {
				t.Errorf("golden %s mismatch\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
			}
		})
	}
}
