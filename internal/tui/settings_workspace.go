package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Workspace settings tab (PRIV-289): the WebUI workspace-tab fields
// (name/description/context/issue prefix) edited through
// PATCH /api/workspaces/{id}, the same API the workspaces list uses.

func (m Model) settingsWorkspaceKey(key string) (Model, tea.Cmd, bool) {
	if key != "e" {
		return m, nil, false
	}
	if m.stGetWorkspace == nil || m.stUpdateWorkspace == nil {
		m.settingsNotice = "Workspace settings not wired"
		return m, nil, true
	}
	if m.settingsWorkspace.ID == "" {
		m.settingsNotice = "Workspace not loaded — r reload"
		return m, nil, true
	}
	m.settingsMode = stWorkspaceForm
	m.settingsFormFocus = 0
	m.settingsWSName.SetValue(m.settingsWorkspace.Name)
	m.settingsWSDesc.SetValue(strOrEmpty(m.settingsWorkspace.Description))
	m.settingsWSContext.SetValue(strOrEmpty(m.settingsWorkspace.Context))
	m.settingsWSPrefix.SetValue(m.settingsWorkspace.IssuePrefix)
	m.settingsWSName.Focus()
	return m, nil, true
}

func (m Model) settingsWorkspaceFormKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	if m.settingsLoading {
		return m, nil, true
	}
	fields := []*textarea.Model{m.settingsWSName, m.settingsWSDesc, m.settingsWSContext, m.settingsWSPrefix}
	switch key {
	case "tab", "shift+tab":
		for _, f := range fields {
			f.Blur()
		}
		if key == "tab" {
			m.settingsFormFocus = (m.settingsFormFocus + 1) % len(fields)
		} else {
			m.settingsFormFocus = (m.settingsFormFocus + len(fields) - 1) % len(fields)
		}
		fields[m.settingsFormFocus].Focus()
		return m, nil, true
	case "ctrl+s":
		req := api.UpdateWorkspaceRequest{
			Name:        ptrStr(m.settingsWSName.Value()),
			Description: ptrStr(m.settingsWSDesc.Value()),
			Context:     ptrStr(m.settingsWSContext.Value()),
			IssuePrefix: ptrStr(strings.TrimSpace(m.settingsWSPrefix.Value())),
		}
		id := m.settingsWorkspace.ID
		m.settingsLoading = true
		m.settingsMode = stBrowse
		return m, m.settingsActionCmd(func() (settingsActionMsg, error) {
			ws, err := m.stUpdateWorkspace(context.Background(), id, req)
			return settingsActionMsg{workspace: ws, notice: "Workspace saved"}, err
		}), true
	case "esc":
		m.settingsMode = stBrowse
		return m, nil, true
	}
	var cmd tea.Cmd
	fields[m.settingsFormFocus], cmd = updTA(fields[m.settingsFormFocus], msg)
	return m, cmd, true
}

func (m Model) settingsWorkspaceLines() []string {
	ws := m.settingsWorkspace
	if ws.ID == "" {
		return []string{"> Settings · Workspace", "No workspace loaded (r reload)."}
	}
	lines := []string{
		"> Settings · Workspace (PATCH /api/workspaces/{id})",
		"Name: " + ws.Name + " · slug: " + ws.Slug,
		"Description: " + strOrEmpty(ws.Description),
		"Context: " + strOrEmpty(ws.Context),
		"Issue prefix: " + ws.IssuePrefix,
	}
	if len(ws.Settings) > 0 {
		lines = append(lines, fmt.Sprintf("Server settings: %d key(s) (kept as-is)", len(ws.Settings)))
	}
	return append(lines, "e edit · Tab next field · Ctrl+S save · Esc cancel")
}

func ptrStr(s string) *string { return &s }
