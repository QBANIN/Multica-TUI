package tui

import tea "github.com/charmbracelet/bubbletea"

// planInnerLines renders the plan form as plain inner lines for the
// loom <modal> (PRIV-151); the frame and focus highlight come from
// loom state. starts/ends give each field (incl. disabled Assignee,
// index 4) its inner-line range, for FieldRect hit-testing. Lines are
// truncated to the modal body width (width-4) and to bodyHeight-2.
func (m Model) planInnerLines(width, bodyHeight int) (lines []string, starts, ends []int) {
	innerW := max(0, width-4)
	if m.plan.mode == planSuccess {
		iss := m.plan.created
		ident := iss.Identifier
		if ident == "" {
			ident = iss.ID
		}
		return []string{
			statusIcon("done") + " Created " + ident + " — " + iss.Title,
			"",
			iss.Status + " · " + iss.Priority,
			"",
			"Enter open detail · Esc back to list",
		}, nil, nil
	}
	if m.plan.errMsg != "" {
		lines = append(lines, truncateRunes(errIcon()+" "+m.plan.errMsg, innerW))
	}
	inner, fStarts, fEnds := m.planFrameInner(width, bodyHeight)
	lines = append(lines, inner...)
	for i, s := range fStarts {
		starts = append(starts, s+len(lines)-len(inner))
		ends = append(ends, fEnds[i]+len(lines)-len(inner))
	}
	if maxLines := bodyHeight - 2; maxLines < 0 {
		maxLines = 0
	} else if len(lines) > maxLines {
		lines = lines[:maxLines]
		for i := range ends {
			if ends[i] > maxLines {
				ends[i] = maxLines
			}
		}
		for i := range starts {
			if starts[i] > maxLines {
				starts[i] = maxLines
			}
		}
	}
	return lines, starts, ends
}

// planFrameInner builds the inner lines of the form (no frame).
func (m Model) planFrameInner(width, bodyHeight int) (lines []string, starts, ends []int) {
	inner := max(0, width-4)
	if bodyHeight < 18 {
		return m.planCompactInner(inner)
	}
	lines = append(lines, headingIcon()+" New plan", "")
	for _, f := range []planField{planTitle, planDesc, planStatus, planPriority, planAssignee} {
		starts = append(starts, len(lines))
		for _, l := range m.planFieldLines(f, inner) {
			lines = append(lines, truncateRunes(stripANSI(l), inner))
		}
		ends = append(ends, len(lines))
		if f != planAssignee {
			lines = append(lines, "")
		}
	}
	return lines, starts, ends
}

// planCompactInner: height <= 20 — one line per field, no blank
// separators, no hint line. All fields stay visible and Tab-reachable.
func (m Model) planCompactInner(inner int) (lines []string, starts, ends []int) {
	for _, f := range []planField{planTitle, planDesc, planStatus, planPriority} {
		starts = append(starts, len(lines))
		lines = append(lines, truncateRunes(stripANSI(m.planCompactLine(f, inner)), inner))
		ends = append(ends, len(lines))
	}
	starts = append(starts, len(lines))
	lines = append(lines, truncateRunes("Assignee: Unassigned —", inner))
	ends = append(ends, len(lines))
	return lines, starts, ends
}

// handlePlanMouse focuses the field under the cursor via FieldRect
// (fallback: recompute planInnerLines). Assignee is disabled. The
// loom surface flush happens before the hit-test.
func (m Model) handlePlanMouse(msg tea.MouseMsg) (Model, tea.Cmd) {
	m.loomPlan.flushMouse(msg, m.bodyTop())
	if msg.Action != tea.MouseActionPress || msg.Button != tea.MouseButtonLeft || msg.Y < m.bodyTop() {
		return m, nil
	}
	if m.plan.mode != planEditing {
		return m, nil
	}
	hit := -1
	if m.windows != nil {
		for f := range planField(4) { // Assignee (4) is disabled
			if rect, ok := m.windows.FieldRect(int(f)); ok && inRect(rect, msg.X, msg.Y) {
				hit = int(f)
				break
			}
		}
	}
	if hit < 0 {
		_, starts, ends := m.planInnerLines(m.width, max(1, m.height-3))
		top := m.bodyTop() // first inner line is at the root modal interior top
		for f := range starts {
			if f >= 4 {
				break
			}
			if msg.Y >= top+starts[f] && msg.Y < top+ends[f] {
				hit = int(f)
				break
			}
		}
	}
	if hit < 0 {
		return m, nil
	}
	m.plan.focus = planField(hit)
	if m.plan.focus == planDesc {
		m.plan.desc.Focus()
	} else {
		m.plan.desc.Blur()
	}
	return m, nil
}
