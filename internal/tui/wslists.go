package tui

import (
	"fmt"

	"github.com/QBANIN/multicatui/internal/api"
)

func (m Model) wsProjectRow(pr api.Project, width int) string {
	line := pr.Title
	if pr.Status != "" {
		line += " \u00b7 [" + pr.Status + "]"
	}
	if pr.Priority != "" {
		line += " \u00b7 " + pr.Priority
	}
	return line
}

func (m Model) wsRuntimeRow(rt api.Runtime, width int) string {
	line := rt.DisplayName()
	if rt.Status != "" {
		line += " \u00b7 [" + rt.Status + "]"
	}
	if rt.Provider != "" {
		line += " \u00b7 " + rt.Provider
	}
	return line
}

func (m Model) wsAutopilotRow(ap api.Autopilot, width int) string {
	line := ap.Title
	if ap.Status != "" {
		line += " \u00b7 [" + ap.Status + "]"
	}
	if ap.AssigneeType != "" {
		line += " \u00b7 " + ap.AssigneeType
	}
	return line
}

func wsMyIssueRow(iss api.Issue, width int) string {
	line := iss.Identifier
	if line == "" {
		line = iss.ID
	}
	if iss.Title != "" {
		line += " · " + iss.Title
	}
	if iss.Status != "" {
		line += " · [" + iss.Status + "]"
	}
	return truncateRunes(line, width-2)
}

func wsInboxRow(it api.InboxItem, width int) string {
	prefix := "○ "
	if it.Read {
		prefix = "● "
	}
	line := prefix + it.Title
	if line == prefix {
		line = prefix + it.Type
	}
	if it.CreatedAt != "" {
		line += " · " + formatUpdated(it.CreatedAt)
	}
	return truncateRunes(line, width-2)
}

func inboxLoomRow(it api.InboxItem, width int) loomRow {
	title := it.Title
	if title == "" {
		title = it.Type
	}
	cells := []loomCell{{text: title, role: "fg", fill: true}}
	if width < 68 {
		return loomRow{cells: append(cells, loomCell{text: statusGlyph(ifRead(it.Read)), role: "dim", badge: true})}
	}
	if it.Type != "" {
		cells = append(cells, loomCell{text: it.Type, role: "dim"})
	}
	if it.CreatedAt != "" {
		cells = append(cells, loomCell{text: formatUpdated(it.CreatedAt), role: "mute"})
	}
	return loomRow{cells: cells}
}

func ifRead(read bool) string {
	if read {
		return "read"
	}
	return "unread"
}

func projectLoomRow(pr api.Project, width int) loomRow {
	cells := []loomCell{{text: typeIcon("project") + " " + pr.Title, role: typeRole("project")}}
	if width < 68 {
		return loomRow{cells: append(cells, loomCell{text: statusGlyph(pr.Status), role: wsStatusRole(pr.Status), badge: true})}
	}
	if pr.Priority != "" {
		cells = append(cells, loomCell{text: pr.Priority, role: "dim"})
	}
	cells = append(cells, loomCell{text: statusLabel(pr.Status, width), role: wsStatusRole(pr.Status), badge: true})
	if pr.DueDate != nil && *pr.DueDate != "" {
		cells = append(cells, loomCell{text: *pr.DueDate, role: "mute"})
	}
	return loomRow{cells: cells}
}

func runtimeLoomRow(rt api.Runtime, width int) loomRow {
	cells := []loomCell{{text: typeIcon("runtime") + " " + rt.DisplayName(), role: typeRole("runtime")}}
	if width < 68 {
		return loomRow{cells: append(cells, loomCell{text: statusGlyph(rt.Status), role: wsStatusRole(rt.Status), badge: true})}
	}
	if rt.Provider != "" {
		cells = append(cells, loomCell{text: rt.Provider, role: "dim"})
	}
	cells = append(cells, loomCell{text: statusLabel(rt.Status, width), role: wsStatusRole(rt.Status), badge: true})
	if rt.DeviceInfo != "" {
		cells = append(cells, loomCell{text: rt.DeviceInfo, role: "mute"})
	}
	return loomRow{cells: cells}
}

func autopilotLoomRow(ap api.Autopilot, width int) loomRow {
	cells := []loomCell{{text: typeIcon("autopilot") + " " + ap.Title, role: typeRole("autopilot")}}
	if width < 68 {
		return loomRow{cells: append(cells, loomCell{text: statusGlyph(ap.Status), role: wsStatusRole(ap.Status), badge: true})}
	}
	if ap.AssigneeType != "" {
		cells = append(cells, loomCell{text: ap.AssigneeType, role: "dim"})
	}
	cells = append(cells, loomCell{text: statusLabel(ap.Status, width), role: wsStatusRole(ap.Status), badge: true})
	if ap.ExecutionMode != "" {
		cells = append(cells, loomCell{text: ap.ExecutionMode, role: "mute"})
	}
	return loomRow{cells: cells}
}

func wsMemberRow(mb api.Member, width int) string {
	name := mb.Name
	if name == "" {
		name = mb.Email
	}
	if name == "" {
		name = mb.UserID
	}
	line := name
	if mb.Role != "" {
		line += " · [" + mb.Role + "]"
	}
	if mb.Email != "" && mb.Email != name {
		line += " · " + mb.Email
	}
	return truncateRunes(line, width-2)
}

func wsSkillRow(sk api.Skill, width int) string {
	line := sk.Name
	if sk.Description != "" {
		line += " · " + sk.Description
	}
	return truncateRunes(line, width-2)
}

func wsUsageRow(u api.UsageDaily, width int) string {
	line := u.Date
	if u.Provider != "" {
		line += " · " + u.Provider
	}
	if u.Model != "" {
		line += " · " + u.Model
	}
	line += fmt.Sprintf(" · %d tokens · $%.4f", u.TotalTokens(), u.CostUSD())
	return truncateRunes(line, width-2)
}

func memberLoomRow(mb api.Member, width int) loomRow {
	name := mb.Name
	if name == "" {
		name = mb.Email
	}
	if name == "" {
		name = mb.UserID
	}
	cells := []loomCell{{text: name, role: "fg", fill: true}}
	if width < 68 {
		return loomRow{cells: append(cells, loomCell{text: mb.Role, role: "dim", badge: true})}
	}
	if mb.Email != "" && mb.Email != name {
		cells = append(cells, loomCell{text: mb.Email, role: "dim"})
	}
	if mb.Role != "" {
		cells = append(cells, loomCell{text: mb.Role, role: "mute", badge: true})
	}
	return loomRow{cells: cells}
}

func skillLoomRow(sk api.Skill, width int) loomRow {
	cells := []loomCell{{text: sk.Name, role: "fg", fill: true}}
	if sk.Description != "" && width >= 68 {
		cells = append(cells, loomCell{text: sk.Description, role: "dim"})
	}
	return loomRow{cells: cells}
}

func usageLoomRow(u api.UsageDaily, width int) loomRow {
	cells := []loomCell{{text: u.Date, role: "fg"}}
	if u.Provider != "" {
		cells = append(cells, loomCell{text: u.Provider, role: "dim"})
	}
	if u.Model != "" && width >= 68 {
		cells = append(cells, loomCell{text: u.Model, role: "dim"})
	}
	cells = append(cells, loomCell{text: fmt.Sprintf("%d tokens · $%.4f", u.TotalTokens(), u.CostUSD()), role: "mute", badge: true})
	return loomRow{cells: cells}
}
