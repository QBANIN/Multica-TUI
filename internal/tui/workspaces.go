package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Workspaces screen (PRIV-221, matrix rows #14–#17): list from the API
// for switching, edit, delete, leave. Mirrors the projects screen;
// switching persists workspace_id and rebuilds the client (run.go).

type WorkspacesFunc func(ctx context.Context) ([]api.Workspace, error)
type UpdateWorkspaceFunc func(ctx context.Context, id string, req api.UpdateWorkspaceRequest) (api.Workspace, error)
type DeleteWorkspaceFunc func(ctx context.Context, id string) error
type LeaveWorkspaceFunc func(ctx context.Context, id string) error
type SwitchWorkspaceFunc func(m Model, id string) (Model, tea.Cmd)

func (m Model) WithWorkspaces(list WorkspacesFunc, update UpdateWorkspaceFunc, del DeleteWorkspaceFunc, leave LeaveWorkspaceFunc, switchFn SwitchWorkspaceFunc) Model {
	m.wsListFn, m.wsUpdateFn, m.wsDeleteFn, m.wsLeaveFn, m.wsSwitchFn = list, update, del, leave, switchFn
	return m
}

const (
	wsWSForm wsMode = 200 + iota
	wsWSConfirm
)

type wsActionMsg struct {
	err      error
	notice   string
	reload   bool // reload the workspaces list
	switchTo string
	hasSw    bool // switchTo is set (may be "")
}

func (m Model) wsFilteredWorkspaces() []api.Workspace {
	if m.wsSearch == "" {
		return m.wsWorkspaces
	}
	var out []api.Workspace
	for _, w := range m.wsWorkspaces {
		if strings.Contains(strings.ToLower(w.Name), strings.ToLower(m.wsSearch)) ||
			strings.Contains(strings.ToLower(w.Slug), strings.ToLower(m.wsSearch)) {
			out = append(out, w)
		}
	}
	return out
}

func (m Model) wsWSListCmd() tea.Cmd {
	f := m.wsListFn
	return func() tea.Msg {
		if f == nil {
			return wsLoadedMsg{screen: ScreenWorkspaces, err: fmt.Errorf("no workspaces function")}
		}
		ws, err := f(context.Background())
		return wsLoadedMsg{screen: ScreenWorkspaces, workspaces: ws, err: err}
	}
}
func (m Model) wsWSFormCmd(w api.Workspace) Model {
	m.wsMode, m.wsFormID, m.wsFormFocus, m.wsFormErr = wsWSForm, w.ID, 0, nil
	mk := func(ph, val string) textarea.Model {
		t := textarea.New()
		t.Placeholder = ph
		t.SetValue(val)
		return t
	}
	desc, ctxv := "", ""
	if w.Description != nil {
		desc = *w.Description
	}
	if w.Context != nil {
		ctxv = *w.Context
	}
	m.wsName = mk("Workspace name", w.Name)
	m.wsDesc = mk("Description (optional)", desc)
	m.wsCtx = mk("Context (optional)", ctxv)
	m.wsPrefix = mk("Issue prefix (e.g. ACME)", w.IssuePrefix)
	m.wsName.Focus()
	return m
}

func (m *Model) wsWSFocus() {
	m.wsName.Blur()
	m.wsDesc.Blur()
	m.wsCtx.Blur()
	m.wsPrefix.Blur()
	switch m.wsFormFocus {
	case 0:
		m.wsName.Focus()
	case 1:
		m.wsDesc.Focus()
	case 2:
		m.wsCtx.Focus()
	default:
		m.wsPrefix.Focus()
	}
}

func (m Model) wsWSSubmit() (Model, tea.Cmd) {
	name := strings.TrimSpace(m.wsName.Value())
	if name == "" {
		m.wsFormErr = fmt.Errorf("name is required")
		return m, nil
	}
	m.wsSaving = true
	update, id := m.wsUpdateFn, m.wsFormID
	desc := strings.TrimSpace(m.wsDesc.Value())
	ctxv := strings.TrimSpace(m.wsCtx.Value())
	prefix := strings.TrimSpace(m.wsPrefix.Value())
	return m, func() tea.Msg {
		if update == nil {
			return wsActionMsg{err: fmt.Errorf("no update function")}
		}
		_, err := update(context.Background(), id, api.UpdateWorkspaceRequest{
			Name: api.StrPtr(name), Description: api.StrPtr(desc),
			Context: api.StrPtr(ctxv), IssuePrefix: api.StrPtr(prefix),
		})
		if err != nil {
			return wsActionMsg{err: err}
		}
		return wsActionMsg{notice: "Workspace updated", reload: true}
	}
}

func (m Model) wsWSConfirmCmd(action, id string) Model {
	m.wsMode, m.wsConfirm, m.wsDetailID = wsWSConfirm, action, id
	return m
}

func (m Model) wsWSDoConfirm() (Model, tea.Cmd) {
	action, id := m.wsConfirm, m.wsDetailID
	del, leave := m.wsDeleteFn, m.wsLeaveFn
	return m, func() tea.Msg {
		var err error
		notice := ""
		switch action {
		case "delete":
			if del != nil {
				err = del(context.Background(), id)
			}
			notice = "Workspace deleted"
		case "leave":
			if leave != nil {
				err = leave(context.Background(), id)
			}
			notice = "Workspace left"
		}
		if err != nil {
			return wsActionMsg{err: err}
		}
		if id == m.currentWorkspaceID {
			// Staying on a deleted/left workspace is useless: fall back
			// to the first remaining one, if any.
			return wsActionMsg{notice: notice, switchTo: "", hasSw: true, reload: true}
		}
		return wsActionMsg{notice: notice, reload: true}
	}
}

func (m Model) applyWSAction(msg wsActionMsg) (Model, tea.Cmd) {
	m.wsSaving = false
	if msg.err != nil {
		m.wsFormErr = msg.err
		return m, nil
	}
	m.wsNotice = msg.notice
	m.wsMode = wsList
	if msg.hasSw && m.wsSwitchFn != nil {
		m.wsNeedSwitch = true
		return m, m.wsWSListCmd()
	}
	if msg.reload {
		return m, m.wsWSListCmd()
	}
	return m, nil
}

func (m Model) applyWSSwitched(msg wsLoadedMsg) (Model, tea.Cmd) {
	// After delete/leave of the current workspace: switch to first left.
	if len(msg.workspaces) > 0 {
		return m.wsSwitchFn(m, msg.workspaces[0].ID)
	}
	return m.wsSwitchFn(m, "")
}

func (m Model) wsWSCursor() (api.Workspace, bool) {
	f := m.wsFilteredWorkspaces()
	if m.wsCursor < len(f) {
		return f[m.wsCursor], true
	}
	return api.Workspace{}, false
}

func (m Model) handleWorkspacesKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	switch m.wsMode {
	case wsWSForm:
		if m.wsSaving {
			return m, nil, true
		}
		switch key {
		case "tab", "shift+tab":
			if key == "tab" {
				m.wsFormFocus = (m.wsFormFocus + 1) % 4
			} else {
				m.wsFormFocus = (m.wsFormFocus + 3) % 4
			}
			m.wsWSFocus()
			return m, nil, true
		case "ctrl+s":
			m2, c := m.wsWSSubmit()
			return m2, c, true
		case "esc":
			m.wsMode = wsList
			return m, nil, true
		}
		var cmd tea.Cmd
		switch m.wsFormFocus {
		case 0:
			m.wsName, cmd = m.wsName.Update(msg)
		case 1:
			m.wsDesc, cmd = m.wsDesc.Update(msg)
		case 2:
			m.wsCtx, cmd = m.wsCtx.Update(msg)
		default:
			m.wsPrefix, cmd = m.wsPrefix.Update(msg)
		}
		return m, cmd, true
	case wsWSConfirm:
		switch key {
		case "y":
			m2, c := m.wsWSDoConfirm()
			return m2, c, true
		case "n", "esc":
			m.wsMode = wsList
		}
		return m, nil, true
	}
	cur, ok := m.wsWSCursor()
	if !ok {
		return m, nil, false
	}
	switch key {
	case "enter", "s":
		if cur.ID == m.currentWorkspaceID {
			m.wsNotice = "Already in " + cur.Name
			return m, nil, true
		}
		if m.wsSwitchFn != nil {
			m2, c := m.wsSwitchFn(m, cur.ID)
			return m2, c, true
		}
		m.wsNotice = "No switch function"
		return m, nil, true
	case "e":
		return m.wsWSFormCmd(cur), nil, true
	case "d":
		return m.wsWSConfirmCmd("delete", cur.ID), nil, true
	case "l":
		return m.wsWSConfirmCmd("leave", cur.ID), nil, true
	}
	return m, nil, false
}

func (m Model) wsWorkspaceRow(w api.Workspace, width int) string {
	line := w.Name
	if line == "" {
		line = w.ID
	}
	if w.Slug != "" {
		line += " · " + w.Slug
	}
	if w.IssuePrefix != "" {
		line += " · [" + w.IssuePrefix + "]"
	}
	if w.ID == m.currentWorkspaceID {
		line += " · ● current"
	}
	if w.Description != nil && *w.Description != "" {
		line += " · " + *w.Description
	}
	return truncateRunes(line, width-2)
}

func (m Model) wsWSFormLines() []string {
	fields := []struct{ label, val string }{
		{"name", m.wsName.Value()}, {"description", m.wsDesc.Value()},
		{"context", m.wsCtx.Value()}, {"issue_prefix", m.wsPrefix.Value()},
	}
	lines := []string{"Edit workspace " + m.wsFormID, ""}
	for i, f := range fields {
		mark := "  "
		if i == m.wsFormFocus {
			mark = "> "
		}
		lines = append(lines, fmt.Sprintf("%s%s: %s", mark, f.label, f.val))
	}
	lines = append(lines, "  tab: switch field · ctrl+s: save · esc: back")
	if m.wsFormErr != nil {
		lines = append(lines, "  "+m.wsFormErr.Error())
	}
	return lines
}

func (m Model) wsWSConfirmLines() []string {
	verb := "delete"
	if m.wsConfirm == "leave" {
		verb = "leave"
	}
	return []string{
		fmt.Sprintf("Confirm %s workspace %q? (y/n)", verb, m.wsDetailID),
		"y: yes · n/esc: cancel",
	}
}
