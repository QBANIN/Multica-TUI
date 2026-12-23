package tui

import (
	"sort"
	"strings"

	"github.com/QBANIN/multicatui/internal/api"
)

// Filters is the M7.2 filter set for the issue list. Within a dimension
// values are ORed, between dimensions ANDed (spec §6). All matching is
// client-side on the fetched page. Empty dimensions match everything.
type Filters struct {
	Status   map[string]bool
	Assignee map[string]bool
	Priority map[string]bool
}

func (f Filters) clone() Filters {
	return Filters{
		Status:   cloneBoolSet(f.Status),
		Assignee: cloneBoolSet(f.Assignee),
		Priority: cloneBoolSet(f.Priority),
	}
}

func cloneBoolSet(in map[string]bool) map[string]bool {
	if in == nil {
		return nil
	}
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (f Filters) empty() bool {
	return len(f.Status) == 0 && len(f.Assignee) == 0 && len(f.Priority) == 0
}

func (f Filters) setFor(dim int) map[string]bool {
	switch dim {
	case 0:
		return f.Status
	case 1:
		return f.Assignee
	default:
		return f.Priority
	}
}

func (f *Filters) setDim(dim int, set map[string]bool) {
	switch dim {
	case 0:
		f.Status = set
	case 1:
		f.Assignee = set
	default:
		f.Priority = set
	}
}

// toggle flips value in dim; value "" clears the dimension.
func (f *Filters) toggle(dim int, value string) {
	if value == "" {
		f.setDim(dim, nil)
		return
	}
	set := f.setFor(dim)
	if set == nil {
		set = map[string]bool{}
		f.setDim(dim, set)
	}
	set[value] = !set[value]
	if !set[value] {
		delete(set, value)
	}
}

// setSingle replaces dim with only value ("" clears it).
func (f *Filters) setSingle(dim int, value string) {
	if value == "" {
		f.setDim(dim, nil)
		return
	}
	f.setDim(dim, map[string]bool{value: true})
}

// matches reports whether iss passes all non-empty dimensions.
func (f Filters) matches(iss api.Issue, meID string) bool {
	if len(f.Status) > 0 && !f.Status[iss.Status] {
		return false
	}
	if len(f.Priority) > 0 && !f.Priority[iss.Priority] {
		return false
	}
	if len(f.Assignee) > 0 && !assigneeMatches(iss, meID, f.Assignee) {
		return false
	}
	return true
}

func assigneeMatches(iss api.Issue, meID string, set map[string]bool) bool {
	if set["none"] && (iss.AssigneeID == nil || *iss.AssigneeID == "") {
		return true
	}
	if iss.AssigneeID == nil || *iss.AssigneeID == "" {
		return false
	}
	if set["me"] && meID != "" && *iss.AssigneeID == meID {
		return true
	}
	return set[*iss.AssigneeID]
}

// describe renders active dimensions, e.g. status:in_progress,priority:high.
func (f Filters) describe() string {
	var parts []string
	for _, d := range []struct {
		name string
		set  map[string]bool
	}{
		{"status", f.Status}, {"assignee", f.Assignee}, {"priority", f.Priority},
	} {
		if len(d.set) == 0 {
			continue
		}
		vals := make([]string, 0, len(d.set))
		for v := range d.set {
			vals = append(vals, v)
		}
		sort.Strings(vals)
		parts = append(parts, d.name+":"+strings.Join(vals, ","))
	}
	return strings.Join(parts, ",")
}

// searchMatches is the incremental `/` query: case-insensitive substring
// of identifier or title (spec §6; comment text needs no extra fetch).
func searchMatches(iss api.Issue, query string) bool {
	if query == "" {
		return true
	}
	q := strings.ToLower(query)
	return strings.Contains(strings.ToLower(iss.Identifier), q) ||
		strings.Contains(strings.ToLower(iss.Title), q)
}

// filterValues returns the selectable values for a dimension, "" (All)
// first. Assignee/priority values are derived from the fetched page so
// every offered value demonstrably narrows it. shortcut: "me" needs the
// current-user identity (no /api/me wired yet) and matches only when
// Model.meID is set.
func (m Model) filterValues(dim int) []string {
	switch dim {
	case 0:
		return append([]string{""}, Statuses...)
	case 1:
		vals := []string{"", "me", "none"}
		seen := map[string]bool{}
		for _, iss := range m.issues {
			if iss.AssigneeID != nil && *iss.AssigneeID != "" && !seen[*iss.AssigneeID] {
				seen[*iss.AssigneeID] = true
				vals = append(vals, *iss.AssigneeID)
			}
		}
		sort.Strings(vals[3:])
		return vals
	default:
		order := []string{"urgent", "high", "medium", "low"}
		seen := map[string]bool{}
		for _, iss := range m.issues {
			if iss.Priority != "" && !seen[iss.Priority] {
				seen[iss.Priority] = true
			}
		}
		vals := []string{""}
		for _, p := range order {
			if seen[p] {
				vals = append(vals, p)
			}
		}
		rest := make([]string, 0, len(seen))
		for p := range seen {
			if !contains(order, p) {
				rest = append(rest, p)
			}
		}
		sort.Strings(rest)
		return append(vals, rest...)
	}
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}

func filterDimName(dim int) string {
	switch dim {
	case 0:
		return "Status"
	case 1:
		return "Assignee"
	default:
		return "Priority"
	}
}

func filterValueLabel(dim int, value string) string {
	if value == "" {
		return "All"
	}
	switch dim {
	case 1:
		switch value {
		case "me":
			return "Mine (me)"
		case "none":
			return "Unassigned"
		}
	}
	return value
}

// filterTarget maps a body Y offset (relative to bodyTop) to a dimension
// option, shared by rendering and mouse clicks.
type filterTarget struct {
	y   int
	dim int
	idx int
}

func (m Model) filterOverlayLayout() (lines []string, targets []filterTarget) {
	lines = append(lines, "Filter", "Tab dimension · Space toggle · c clear · Enter apply · Esc discard")
	y := 2
	for dim := 0; dim < 3; dim++ {
		marker := "  "
		if dim == m.filterDim {
			marker = "> "
		}
		lines = append(lines, marker+filterDimName(dim)+":")
		y++
		for idx, value := range m.filterValues(dim) {
			label := "  " + filterValueLabel(dim, value)
			if dim == m.filterDim && idx == m.filterCursor {
				label = "> " + filterValueLabel(dim, value)
			}
			if m.draftFilters.setFor(dim)[value] {
				label += " (x)"
			} else {
				label += " ( )"
			}
			if m.filters.setFor(dim)[value] {
				label += " *"
			}
			lines = append(lines, label)
			targets = append(targets, filterTarget{y: y, dim: dim, idx: idx})
			y++
		}
	}
	return lines, targets
}

func (m Model) filterOverlayLines() []string {
	lines, targets := m.filterOverlayLayout()
	for _, t := range targets {
		if t.dim == m.filterDim && t.idx == m.filterCursor && t.y < len(lines) {
			lines[t.y] = m.st.selected.Render(lines[t.y])
		}
	}
	return lines
}

// filterCursorForDim places the cursor on the dimension's first draft
// selection, or on All when none is selected.
func (m Model) filterCursorForDim(dim int) int {
	for i, v := range m.filterValues(dim) {
		if v != "" && m.draftFilters.setFor(dim)[v] {
			return i
		}
	}
	return 0
}
