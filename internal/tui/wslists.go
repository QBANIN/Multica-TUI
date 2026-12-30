package tui

import "github.com/QBANIN/multicatui/internal/api"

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
