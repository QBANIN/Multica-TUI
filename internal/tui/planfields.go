package tui

import "strings"

// stripANSI removes escape sequences for width math only.
func stripANSI(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) && s[i+1] == '[' {
			for i < len(s) && (s[i] < '@' || s[i] > '~') {
				i++
			}
			i++
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func (m Model) planFieldLines(f planField, inner int) []string {
	narrow := m.width < 40
	label, _ := m.planFieldLabelValue(f)
	disabled := f == planAssignee
	focused := m.plan.focus == f && m.plan.mode != planSubmitting
	prefix := "· "
	if focused {
		prefix = planBar(m.dumb) + " "
	}
	labelStyle := m.st.label
	if focused {
		labelStyle = m.st.accent
	}
	lab := labelStyle.Render(label)
	if disabled {
		lab = m.st.muted.Render(label)
	}
	if narrow {
		line := prefix + lab + ": " + m.planFieldValue(f, inner-len([]rune(prefix))-len([]rune(label))-2)
		return []string{m.finishField(f, line, focused)}
	}
	lines := []string{prefix + lab}
	lines = append(lines, m.planFieldBody(f, inner-len([]rune(prefix)))...)
	if errMsg, ok := m.plan.fieldErr[f]; ok {
		lines = append(lines, prefix+"! "+m.st.err.Render(errMsg))
	}
	return lines
}

func (m Model) finishField(f planField, line string, focused bool) string {
	if errMsg, ok := m.plan.fieldErr[f]; ok {
		return line + "  ! " + m.st.err.Render(errMsg)
	}
	return line
}

func (m Model) planFieldLabelValue(f planField) (string, string) {
	switch f {
	case planTitle:
		return "Title", m.plan.title
	case planDesc:
		return "Description", m.plan.desc.Value()
	case planStatus:
		return "Status", Statuses[m.plan.statusIdx]
	case planPriority:
		return "Priority", planPriorities[m.plan.prioIdx]
	}
	return "Assignee", "Unassigned"
}

func (m Model) planFieldValue(f planField, w int) string {
	if w < 4 {
		w = 4
	}
	switch f {
	case planTitle:
		if m.plan.title == "" {
			return m.st.muted.Render(truncateRunes("e.g. Fix login timeout…", w))
		}
		return truncateRunes(m.plan.title, w)
	case planDesc:
		if strings.TrimSpace(m.plan.desc.Value()) == "" {
			return m.st.muted.Render(truncateRunes("Add details…", w))
		}
		return truncateRunes(strings.Split(m.plan.desc.Value(), "\n")[0], w)
	case planStatus:
		return planMarker(m.dumb) + " " + Statuses[m.plan.statusIdx]
	case planPriority:
		return planMarker(m.dumb) + " " + planPriorities[m.plan.prioIdx]
	}
	return m.st.muted.Render("Unassigned —")
}

func (m Model) planFieldBody(f planField, w int) []string {
	if w < 4 {
		w = 4
	}
	switch f {
	case planTitle:
		if m.plan.title == "" {
			return []string{"  " + m.st.muted.Render(truncateRunes("e.g. Fix login timeout…", w-2))}
		}
		v := truncateRunes(m.plan.title, w-2)
		if m.plan.focus == planTitle {
			v = m.st.selected.Render(v)
		}
		return []string{"  " + v}
	case planDesc:
		if m.plan.focus == planDesc && m.plan.mode == planEditing {
			ta := m.plan.desc.View()
			ls := strings.Split(ta, "\n")
			if len(ls) > 3 {
				ls = ls[:3]
			}
			out := make([]string, len(ls))
			for i, l := range ls {
				out[i] = "  " + l
			}
			return out
		}
		if strings.TrimSpace(m.plan.desc.Value()) == "" {
			return []string{"  " + m.st.muted.Render(truncateRunes("Add details…", w-2))}
		}
		ls := wrapText(m.plan.desc.Value(), w-2)
		if len(ls) > 3 {
			ls = ls[:3]
		}
		for i := range ls {
			ls[i] = "  " + ls[i]
		}
		return ls
	case planStatus, planPriority:
		list := Statuses
		idx := m.plan.statusIdx
		if f == planPriority {
			list, idx = planPriorities, m.plan.prioIdx
		}
		if m.plan.focus != f || m.plan.mode != planEditing {
			return []string{"  " + planMarker(m.dumb) + " " + list[idx]}
		}
		// Focused picker: all options on one wrapped line, current marked + reversed.
		parts := make([]string, len(list))
		for i, v := range list {
			seg := v
			if i == idx {
				seg = planMarker(m.dumb) + " " + v
			}
			parts[i] = seg
		}
		var lines []string
		cur := ""
		for _, p := range parts {
			if cur == "" {
				cur = p
			} else if len([]rune(cur))+2+len([]rune(p)) <= w-2 {
				cur += " · " + p
			} else {
				lines = append(lines, "  "+cur)
				cur = p
			}
		}
		if cur != "" {
			lines = append(lines, "  "+cur)
		}
		// Reverse the current option only.
		for i, l := range lines {
			if strings.Contains(l, planMarker(m.dumb)+" "+list[idx]) {
				lines[i] = m.st.selected.Render(l)
			}
		}
		return lines
	}
	return []string{"  " + m.st.muted.Render("Unassigned —")}
}

// planCompactFrame: height <= 20 (spec §6) — one line per field, no blank
