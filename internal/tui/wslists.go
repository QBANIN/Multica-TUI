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
