package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func filterIssues() []api.Issue {
	return []api.Issue{
		{ID: "1", Identifier: "PRIV-1", Title: "Alpha fix", Status: "todo", Priority: "high", AssigneeID: strptr("user-1")},
		{ID: "2", Identifier: "PRIV-2", Title: "Beta work", Status: "todo", Priority: "low", AssigneeID: strptr("user-2")},
		{ID: "3", Identifier: "PRIV-3", Title: "Alpha docs", Status: "done", Priority: "high"},
		{ID: "4", Identifier: "PRIV-4", Title: "Gamma", Status: "in_progress", Priority: "high", AssigneeID: strptr("user-1")},
	}
}

func ids(issues []api.Issue) []string {
	out := make([]string, len(issues))
	for i, iss := range issues {
		out[i] = iss.Identifier
	}
	return out
}

func TestFiltersIntersectAndOrWithinDimension(t *testing.T) {
	m := loadedModel(t, filterIssues(), nil)
	m.filters = Filters{
		Status:   map[string]bool{"todo": true, "done": true}, // OR
		Priority: map[string]bool{"high": true},               // AND
	}
	if got := ids(m.filtered()); len(got) != 2 || got[0] != "PRIV-1" || got[1] != "PRIV-3" {
		t.Fatalf("filtered = %v, want [PRIV-1 PRIV-3]", got)
	}
	m.filters.Assignee = map[string]bool{"none": true}
	if got := ids(m.filtered()); len(got) != 1 || got[0] != "PRIV-3" {
		t.Fatalf("unassigned filtered = %v, want [PRIV-3]", got)
	}
	m.filters = Filters{Assignee: map[string]bool{"me": true}}
	m.meID = "user-1"
	if got := ids(m.filtered()); len(got) != 2 || got[0] != "PRIV-1" || got[1] != "PRIV-4" {
		t.Fatalf("mine filtered = %v, want [PRIV-1 PRIV-4]", got)
	}
}

func TestFilterOverlayDimensionsAndSpaceToggle(t *testing.T) {
	m := loadedModel(t, filterIssues(), nil)
	m, _ = send(t, m, "f")
	// Status: down to todo, Space toggles it on in the draft.
	m, _ = send(t, m, "down")
	m, _ = send(t, m, " ")
	if !m.draftFilters.Status["todo"] || m.filters.Status["todo"] {
		t.Fatalf("Space should toggle draft only: draft=%v applied=%v", m.draftFilters, m.filters)
	}
	// Tab to Assignee, down to "none" (values: All, me, none, user-1, user-2).
	m, _ = send(t, m, "tab")
	if m.filterDim != 1 {
		t.Fatalf("Tab dimension = %d, want 1", m.filterDim)
	}
	m, _ = send(t, m, "down")
	m, _ = send(t, m, "down")
	m, _ = send(t, m, " ")
	m, _ = send(t, m, "enter")
	if got := ids(m.filtered()); len(got) != 0 {
		t.Fatalf("todo+unassigned filtered = %v, want none", got)
	}
	if v := m.View(); !strings.Contains(v, "No issues match filters.") || !strings.Contains(v, "Press c to clear.") {
		t.Errorf("empty-filtered view wrong:\n%s", v)
	}
	// c clears everything without a refetch.
	m, _ = send(t, m, "c")
	if !m.filters.empty() || len(m.filtered()) != 4 {
		t.Fatalf("c clear: filters=%v count=%d", m.filters, len(m.filtered()))
	}
}

func TestSearchIncrementalCancelAndEmptyState(t *testing.T) {
	m := loadedModel(t, filterIssues(), nil)
	m, _ = send(t, m, "/")
	if m.overlay != overlaySearch {
		t.Fatalf("/ should open search")
	}
	for _, k := range []string{"a", "l", "p", "h", "a"} {
		m, _ = send(t, m, k)
		if m.search != "alpha" && m.search != "a" && m.search != "al" && m.search != "alp" && m.search != "alph" {
			t.Fatalf("live search = %q", m.search)
		}
	}
	if got := ids(m.filtered()); len(got) != 2 || got[0] != "PRIV-1" || got[1] != "PRIV-3" {
		t.Fatalf("search alpha = %v", got)
	}
	if !strings.Contains(m.View(), "/ alpha") {
		t.Errorf("search field not rendered:\n%s", m.View())
	}
	// Backspace + Ctrl+U, then Esc restores the pre-search (empty) query.
	m, _ = send(t, m, "backspace")
	if m.search != "alph" {
		t.Fatalf("backspace search = %q", m.search)
	}
	m, _ = send(t, m, "ctrl+u")
	if m.search != "" || len(m.filtered()) != 4 {
		t.Fatalf("Ctrl+U: search=%q count=%d", m.search, len(m.filtered()))
	}
	m, _ = send(t, m, "z")
	m, _ = send(t, m, "z")
	if v := m.View(); !strings.Contains(v, `No issues match search: "zz".`) || strings.Contains(v, "No issues yet.") {
		t.Errorf("empty-search view must differ from global empty:\n%s", v)
	}
	m, _ = send(t, m, "esc")
	if m.overlay != overlayNone || m.search != "" || len(m.filtered()) != 4 {
		t.Fatalf("Esc restore: overlay=%v search=%q count=%d", m.overlay, m.search, len(m.filtered()))
	}
	// Enter accepts: search stays active after closing.
	m, _ = send(t, m, "/")
	m, _ = send(t, m, "z")
	m, _ = send(t, m, "z")
	m, _ = send(t, m, "enter")
	if m.overlay != overlayNone || m.search != "zz" || len(m.filtered()) != 0 {
		t.Fatalf("Enter accept: overlay=%v search=%q count=%d", m.overlay, m.search, len(m.filtered()))
	}
	// Ctrl+C cancels the edit (does not quit) and restores "zz".
	m, _ = send(t, m, "/")
	m, _ = send(t, m, "x")
	m, _ = send(t, m, "ctrl+c")
	if m.overlay != overlayNone || m.search != "zz" {
		t.Fatalf("Ctrl+C cancel: overlay=%v search=%q", m.overlay, m.search)
	}
}

func TestFilterAndSearchSurviveSwitchAndRefresh(t *testing.T) {
	m := loadedModel(t, filterIssues(), nil)
	m, _ = send(t, m, "f")
	m, _ = send(t, m, "down") // todo
	m, _ = send(t, m, " ")    // toggle in draft
	m, _ = send(t, m, "enter")
	m, _ = send(t, m, "/")
	m, _ = send(t, m, "b")
	m, _ = send(t, m, "e")
	m, _ = send(t, m, "enter")
	if m.search != "be" || !m.filters.Status["todo"] {
		t.Fatalf("setup: search=%q filters=%v", m.search, m.filters)
	}
	m, _ = send(t, m, "3") // leave Issues
	m, _ = send(t, m, "b") // back
	if m.search != "be" || !m.filters.Status["todo"] {
		t.Fatalf("switch lost state: search=%q filters=%v", m.search, m.filters)
	}
	_, cmd := send(t, m, "r")
	if cmd == nil {
		t.Fatal("r should fetch")
	}
	m = apply(m, issuesLoadedMsg{issues: filterIssues()})
	if m.search != "be" || !m.filters.Status["todo"] || len(m.filtered()) != 1 {
		t.Fatalf("refresh lost state: search=%q filters=%v filtered=%v", m.search, m.filters, ids(m.filtered()))
	}
}

func TestFilterOverlayMouse(t *testing.T) {
	m := loadedModel(t, filterIssues(), nil)
	m, _ = send(t, m, "f")
	_, targets := m.filterOverlayLayout()
	// First status option below All is at targets[1] (status dim).
	tgt := targets[1]
	if tgt.dim != 0 {
		t.Fatalf("target = %+v", tgt)
	}
	press := func() {
		m = apply(m, tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: m.bodyTop() + tgt.y})
	}
	press()
	if m.filterCursor != tgt.idx || m.overlay != overlayFilter {
		t.Fatalf("click: cursor=%d overlay=%v", m.filterCursor, m.overlay)
	}
	press() // double-click applies
	if m.overlay != overlayNone || !m.filters.Status["todo"] {
		t.Fatalf("double-click: overlay=%v filters=%v", m.overlay, m.filters)
	}
	// Click outside the overlay discards the draft.
	m, _ = send(t, m, "f")
	m = apply(m, tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: m.bodyTop() + 1})
	if m.overlay != overlayNone || !m.filters.Status["todo"] {
		t.Fatalf("outside click: overlay=%v filters=%v", m.overlay, m.filters)
	}
}

func TestSearchMouseFocus(t *testing.T) {
	m := loadedModel(t, filterIssues(), nil)
	m, _ = send(t, m, "/")
	m, _ = send(t, m, "a")
	m, _ = send(t, m, "enter")
	// Footer click re-focuses the search field.
	m = apply(m, tea.MouseMsg{Button: tea.MouseButtonLeft, Action: tea.MouseActionPress, X: 1, Y: m.height - 1})
	if m.overlay != overlaySearch {
		t.Fatalf("footer click overlay = %v, want overlaySearch", m.overlay)
	}
}

func TestActiveFilterVisibleInHeaderAndFooter(t *testing.T) {
	m := loadedModel(t, filterIssues(), nil)
	m.filters = Filters{Priority: map[string]bool{"high": true}}
	v := m.View()
	if !strings.Contains(v, "Filters: priority:high (3)") || !strings.Contains(v, "Filter: priority:high · 3 issues") {
		t.Errorf("active filter not shown in header+footer:\n%s", v)
	}
}

func TestFilterOverlayTwoTogglesEnterKeepsBoth(t *testing.T) {
	m := loadedModel(t, filterIssues(), nil)
	m, _ = send(t, m, "f")
	m, _ = send(t, m, "down") // todo
	m, _ = send(t, m, " ")
	m, _ = send(t, m, "down") // in_progress
	m, _ = send(t, m, " ")
	m, _ = send(t, m, "enter")
	if !m.filters.Status["todo"] || !m.filters.Status["in_progress"] {
		t.Fatalf("Enter must apply both toggles, got %v", m.filters.Status)
	}
	if got := ids(m.filtered()); len(got) != 3 || got[0] != "PRIV-1" || got[1] != "PRIV-2" || got[2] != "PRIV-4" {
		t.Fatalf("filtered = %v, want todo+in_progress", got)
	}
}

func TestSearchAcceptsMultibyteRunes(t *testing.T) {
	m := loadedModel(t, []api.Issue{
		{ID: "1", Identifier: "PRIV-1", Title: "Żaba", Status: "todo"},
		{ID: "2", Identifier: "PRIV-2", Title: "Kot", Status: "todo"},
	}, nil)
	m, _ = send(t, m, "/")
	m, _ = send(t, m, "ż")
	if m.search != "ż" || len(m.filtered()) != 1 {
		t.Fatalf("multibyte search = %q count=%d", m.search, len(m.filtered()))
	}
}
