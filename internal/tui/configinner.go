package tui

import tea "charm.land/bubbletea/v2"

// configInnerLines renders the editing form as plain inner lines for
// the loom <modal> (PRIV-151); the frame, colours and focus highlight
// come from loom state. starts/ends give each field (incl. the login
// button, index 3) its inner-line range, for FieldRect hit-testing.
// Lines are truncated to the modal body width (width-4) and to
// bodyHeight-2, so the modal always keeps its bottom border.
// notifRow renders one notifications section row (focusable fields 3..8).
func (m Model) notifRow(f configField) string {
	box := func(on bool) string {
		if iconMode() != "unicode" {
			if on {
				return "[x]"
			}
			return "[ ]"
		}
		if on {
			return "☑"
		}
		return "☐"
	}
	n := m.config.notif
	switch f {
	case configNotifMaster:
		if n.Enabled {
			return box(true) + " Notifications (on)"
		}
		return box(false) + " Notifications (off)"
	case configNotifPriority:
		if !n.Enabled {
			return "Priority: " + urgencyLabel(n.Urgency)
		}
		return "Priority: " + urgencyLabel(n.Urgency) + "  (←/→)"
	case configNotifTest:
		if !n.Enabled {
			return "Test notification — Enter"
		}
		return "Test notification — Enter"
	}
	labels := map[configField]string{configNotifRun: "Run finished", configNotifChat: "New chat message", configNotifAPI: "API error"}
	on := map[configField]bool{configNotifRun: n.RunFinished, configNotifChat: n.ChatMessage, configNotifAPI: n.APIError}[f]
	if !n.Enabled {
		return labels[f]
	}
	return box(on) + " " + labels[f]
}

func urgencyLabel(u string) string {
	switch u {
	case "low":
		return "Low"
	case "critical":
		return "Critical"
	}
	return "Normal"
}

func (m Model) configInnerLines(width, bodyHeight int) (lines []string, starts, ends []int) {
	innerW := max(0, width-4)
	add := func(s string) {
		lines = append(lines, truncateRunes(s, innerW))
	}
	if m.config.gate && bodyHeight >= 26 {
		add("Multica — work with coding agents")
		add("Sign in below to open your workspaces.")
	}
	compact := width < 40 || bodyHeight < 20
	if compact {
		if m.config.warning != "" {
			add("! " + m.config.warning)
		}
		if m.config.section != sectionNotifications {
			for f := configField(0); f < 3; f++ {
				starts = append(starts, len(lines))
				add(m.configPrefix(f) + configLabels[f] + ": " + m.configValueSegs(f))
				if errMsg, ok := m.config.fieldErr[f]; ok {
					lines[len(lines)-1] += "  ! " + errMsg
				}
				ends = append(ends, len(lines))
			}
		}
		if m.config.section == sectionServer {
			starts = append(starts, len(lines))
			add(m.configPrefix(configLogin) + "Sign in by email: Enter")
			ends = append(ends, len(lines))
		}
		if m.config.section == sectionNotifications {
			for f := configNotifMaster; f <= configNotifTest; f++ {
				starts = append(starts, len(lines))
				add(m.configPrefix(f) + m.notifRow(f))
				ends = append(ends, len(lines))
			}
			add(m.config.notifStatus)
		}
		if m.config.errMsg != "" {
			add(m.configErrRow("", m.config.errMsg))
		}
	} else {
		add(headingIcon() + " Configuration")
		add("Settings / " + m.config.section.title())
		if m.config.warning != "" {
			add("! " + m.config.warning)
		}
		for f := configField(0); f < 3 && m.config.section != sectionNotifications; f++ {
			starts = append(starts, len(lines))
			label := m.configPrefix(f) + configLabels[f]
			if badge := m.configBadge(f); badge != "" {
				label += badge
			}
			add(label)
			add("  " + m.configValueSegs(f))
			if errMsg, ok := m.config.fieldErr[f]; ok {
				add(m.configErrRow(m.configPrefix(f), errMsg))
			}
			ends = append(ends, len(lines))
		}
		if m.config.section == sectionNotifications {
			add("Notifications")
			for f := configNotifMaster; f <= configNotifTest; f++ {
				starts = append(starts, len(lines))
				add(m.configPrefix(f) + m.notifRow(f))
				ends = append(ends, len(lines))
			}
			add(m.config.notifStatus)
		}
		if m.config.section == sectionServer {
			starts = append(starts, len(lines))
			add(m.configPrefix(configLogin) + "Sign in by email — Enter")
			ends = append(ends, len(lines))
		}
		if m.config.errMsg != "" {
			add(m.configErrRow("", m.config.errMsg))
		}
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

// configLoginInnerLines renders the email/code form as plain inner
// lines for the loom <modal>, like configInnerLines.
func (m Model) configLoginInnerLines(width, bodyHeight int) []string {
	innerW := max(0, width-4)
	var lines []string
	add := func(s string) { lines = append(lines, truncateRunes(s, innerW)) }
	switch m.config.loginPhase {
	case loginMethod:
		add(headingIcon() + " Sign in")
		add("")
		for i, name := range m.loginMethodNames() {
			mark := "  "
			if i == m.config.loginMethodIdx {
				mark = "┃ "
			}
			add(mark + name)
		}
		add("")
		add("↑/↓ choose · Enter sign in · Esc back")
	case loginGoogle:
		add(headingIcon() + " Sign in with Google")
		add("")
		if m.config.loginBusy {
			add("Waiting for Google in your browser…")
		} else {
			add("Enter — open Google in your browser")
		}
	case loginPasskey:
		add(headingIcon() + " Sign in with passkey")
		add("")
		add("Enter — start a passkey ceremony, then paste the")
		add("credential JSON from the browser.")
	case loginPasskeyCredential, loginTwoFactorCredential:
		add(headingIcon() + " Passkey")
		add("")
		if len(m.config.loginCeremony.Options) > 0 {
			add("Ceremony options (navigator.credentials.get):")
			add("  " + string(m.config.loginCeremony.Options))
		}
		add("Paste the credential JSON (navigator.credentials.get):")
		add("  " + loginValueText(m.config.loginCredential, m.config.loginCursor))
		add("")
		add("Ctrl+S finish · Esc back")
	case loginTwoFactor:
		add(headingIcon() + " Two-step verification")
		add("")
		if m.config.loginChallenge != nil {
			add("Second factor: " + m.config.loginTFMethod + "  (Tab to switch)")
		}
		if m.config.loginTFMethod == "passkey" {
			add("Enter — start a passkey ceremony.")
		} else {
			add("  " + loginValueText(m.config.loginCode, m.config.loginCursor))
			add("Ctrl+S verify · Tab switch method")
		}
	default: // loginEmail / loginCode
		add(headingIcon() + " Sign in by email")
		if m.config.loginPhase == loginCode {
			add("Code sent to " + m.config.loginEmail + " — check your inbox (expires in 10 minutes).")
		}
		if m.config.loginErr != "" {
			add("! " + m.config.loginErr)
		}
		if m.config.loginBusy {
			add("Working…")
		}
		add("")
		add("┃ Email")
		add("  " + loginValueText(m.config.loginEmail, m.config.loginCursor))
		if m.config.loginPhase == loginCode {
			add("")
			add("┃ Code")
			add("  " + loginValueText(m.config.loginCode, m.config.loginCursor))
		}
	}
	if m.config.loginErr != "" && m.config.loginPhase != loginEmail && m.config.loginPhase != loginCode {
		add("! " + m.config.loginErr)
	}
	if maxLines := bodyHeight - 2; maxLines >= 0 && len(lines) > maxLines {
		lines = lines[:maxLines]
	}
	return lines
}

func loginValueText(v string, cur int) string {
	if v == "" {
		return cursorIcon()
	}
	runes := []rune(v)
	if cur > len(runes) {
		cur = len(runes)
	}
	return string(runes[:cur]) + cursorIcon() + string(runes[cur:])
}

// handleConfigMouse focuses the field under the cursor via the window
// registry FieldRect (fallback: recompute configInnerLines). The loom
// surface flush happens before the hit-test.
func (m Model) handleConfigMouse(msg mouseMsg) (Model, tea.Cmd) {
	m.loomConfig.flushMouse(msg, m.bodyTop())
	if msg.Action != mousePress || msg.Button != tea.MouseLeft || msg.Y <= 0 {
		return m, nil
	}
	if m.config.mode != configEditing || m.config.loginPhase != loginIdle {
		return m, nil
	}
	hit := -1
	if m.windows != nil {
		for i, f := range m.config.section.fields() {
			if rect, ok := m.windows.FieldRect(i); ok && inRect(rect, msg.X, msg.Y) {
				hit = int(f)
				break
			}
		}
	}
	if hit < 0 {
		_, starts, ends := m.configInnerLines(m.width, max(1, m.height-2))
		top := m.bodyTop() // first inner line is at the root modal interior top
		for i := range starts {
			if msg.Y >= top+starts[i] && msg.Y < top+ends[i] {
				if fields := m.config.section.fields(); i < len(fields) {
					hit = int(fields[i])
				}
				break
			}
		}
	}
	if hit < 0 {
		return m, nil
	}
	m.config.validateField(m.config.focus)
	m.config.focus = configField(hit)
	return m, nil
}
