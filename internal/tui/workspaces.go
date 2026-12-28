package tui

import (
	"context"
	"fmt"
	"regexp"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Create workspace (PRIV-219, matrix row #8): WebUI /workspaces/new
// (createWorkspace, POST /api/workspaces). Form opens on Home with `w`;
// on success the switch hook persists the new workspace_id and rebuilds
// the client (run.go), so the TUI lands on the new workspace.

type CreateWorkspaceFunc func(ctx context.Context, req api.CreateWorkspaceRequest) (api.Workspace, error)
type SwitchWorkspaceFunc func(m Model, id string) (Model, tea.Cmd)

type wsCreatedMsg struct {
	ws  api.Workspace
	err error
}

var wsSlugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// slugify derives the default slug from a name (lowercase, runs of
// non-alphanumerics become single hyphens).
func slugify(name string) string {
	var b strings.Builder
	lastHyphen := true // also strips leading hyphens
	for _, r := range strings.ToLower(name) {
		switch {
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			lastHyphen = false
		case !lastHyphen:
			b.WriteByte('-')
			lastHyphen = true
		}
	}
	return strings.TrimSuffix(b.String(), "-")
}

func (m Model) WithWorkspaceCreate(create CreateWorkspaceFunc, switchFn SwitchWorkspaceFunc) Model {
	m.wsCreateFn, m.wsCreateSwitchFn = create, switchFn
	return m
}

func (m Model) wsCreateFormCmd() Model {
	m.wsFormOpen, m.wsCreateFocus, m.wsCreateErr, m.wsCreating = true, 0, nil, false
	nt, st, dt := textarea.New(), textarea.New(), textarea.New()
	nt.Placeholder, st.Placeholder, dt.Placeholder = "Workspace name", "Slug (e.g. acme)", "Description (optional)"
	m.wsFormName, m.wsFormSlug, m.wsFormDesc = &nt, &st, &dt
	m.wsFormName.Focus()
	return m
}

func (m Model) wsCreateSubmit() (Model, tea.Cmd) {
	name := strings.TrimSpace(m.wsFormName.Value())
	slug := strings.TrimSpace(strings.ToLower(m.wsFormSlug.Value()))
	if slug == "" {
		slug = slugify(name)
	}
	switch {
	case name == "":
		m.wsCreateErr = fmt.Errorf("name is required")
	case !wsSlugPattern.MatchString(slug):
		m.wsCreateErr = fmt.Errorf("slug must be lowercase letters, digits and hyphens")
	default:
		m.wsCreateErr = nil
	}
	if m.wsCreateErr != nil {
		return m, nil
	}
	m.wsCreating = true
	create := m.wsCreateFn
	var desc *string
	if d := strings.TrimSpace(m.wsFormDesc.Value()); d != "" {
		desc = &d
	}
	return m, func() tea.Msg {
		if create == nil {
			return wsCreatedMsg{err: fmt.Errorf("no create function")}
		}
		ws, err := create(context.Background(), api.CreateWorkspaceRequest{Name: name, Slug: slug, Description: desc})
		return wsCreatedMsg{ws: ws, err: err}
	}
}

func (m Model) applyWSCreated(msg wsCreatedMsg) (Model, tea.Cmd) {
	m.wsCreating, m.wsFormOpen = false, false
	if msg.err != nil {
		m.wsFormOpen, m.wsCreateErr = true, msg.err
		return m, nil
	}
	m.wsNotice = "Workspace created: " + msg.ws.Name + " (" + msg.ws.Slug + ")"
	if m.wsCreateSwitchFn != nil && msg.ws.ID != "" {
		return m.wsCreateSwitchFn(m, msg.ws.ID)
	}
	return m, nil
}

func (m Model) handleWSCreateKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	if m.wsCreating {
		return m, nil, true
	}
	key := msg.String()
	switch key {
	case "tab", "shift+tab":
		m.wsCreateFocus = (m.wsCreateFocus + 1) % 3
		if key == "shift+tab" {
			m.wsCreateFocus = (m.wsCreateFocus + 2) % 3
		}
		m.wsFormName.Blur()
		m.wsFormSlug.Blur()
		m.wsFormDesc.Blur()
		switch m.wsCreateFocus {
		case 0:
			m.wsFormName.Focus()
		case 1:
			m.wsFormSlug.Focus()
		default:
			m.wsFormDesc.Focus()
		}
		return m, nil, true
	case "ctrl+s", "enter":
		m2, c := m.wsCreateSubmit()
		return m2, c, true
	case "esc":
		m.wsFormOpen = false
		return m, nil, true
	}
	var cmd tea.Cmd
	switch m.wsCreateFocus {
	case 0:
		m.wsFormName, cmd = updTA(m.wsFormName, msg)
	case 1:
		m.wsFormSlug, cmd = updTA(m.wsFormSlug, msg)
	default:
		m.wsFormDesc, cmd = updTA(m.wsFormDesc, msg)
	}
	return m, cmd, true
}

func (m Model) wsCreateFormLines() []string {
	fields := []struct {
		label, value string
	}{{"name", m.wsFormName.Value()}, {"slug", m.wsFormSlug.Value()}, {"description", m.wsFormDesc.Value()}}
	lines := []string{"New workspace", ""}
	for i, f := range fields {
		mark := "  "
		if i == m.wsCreateFocus {
			mark = "> "
		}
		lines = append(lines, fmt.Sprintf("%s%s: %s", mark, f.label, f.value))
	}
	lines = append(lines,
		"  tab: switch field · ctrl+s / enter: create · esc: back",
		"  slug auto-derives from name when left empty")
	if m.wsEditErr != nil {
		lines = append(lines, "  "+m.wsEditErr.Error())
	}
	return lines
}

type WorkspacesFunc func(ctx context.Context) ([]api.Workspace, error)
type UpdateWorkspaceFunc func(ctx context.Context, id string, req api.UpdateWorkspaceRequest) (api.Workspace, error)
type DeleteWorkspaceFunc func(ctx context.Context, id string) error
type LeaveWorkspaceFunc func(ctx context.Context, id string) error

func (m Model) WithWorkspaces(list WorkspacesFunc, update UpdateWorkspaceFunc, del DeleteWorkspaceFunc, leave LeaveWorkspaceFunc, switchFn SwitchWorkspaceFunc) Model {
	m.wsListFn, m.wsUpdateFn, m.wsDeleteFn, m.wsLeaveFn, m.wsListSwitchFn = list, update, del, leave, switchFn
	return m
}

const (
	wsWSForm wsMode = 600 + iota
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
	m.wsMode, m.wsEditID, m.wsEditFocus, m.wsEditErr = wsWSForm, w.ID, 0, nil
	mk := func(ph, val string) *textarea.Model {
		t := textarea.New()
		t.Placeholder = ph
		t.SetValue(val)
		return &t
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
	switch m.wsEditFocus {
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
		m.wsEditErr = fmt.Errorf("name is required")
		return m, nil
	}
	m.wsEditSaving = true
	update, id := m.wsUpdateFn, m.wsEditID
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
	m.wsMode, m.wsEditConfirm, m.wsDetailID = wsWSConfirm, action, id
	return m
}

func (m Model) wsWSDoConfirm() (Model, tea.Cmd) {
	action, id := m.wsEditConfirm, m.wsDetailID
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
	m.wsEditSaving = false
	if msg.err != nil {
		// Stay in the confirm mode so wsWSConfirmLines can render it.
		m.wsEditErr = msg.err
		return m, nil
	}
	m.wsNotice, m.notice = msg.notice, msg.notice
	m.wsMode = wsList
	if msg.hasSw && m.wsListSwitchFn != nil {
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
		return m.wsListSwitchFn(m, msg.workspaces[0].ID)
	}
	return m.wsListSwitchFn(m, "")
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
		if m.wsEditSaving {
			return m, nil, true
		}
		switch key {
		case "tab", "shift+tab":
			if key == "tab" {
				m.wsEditFocus = (m.wsEditFocus + 1) % 4
			} else {
				m.wsEditFocus = (m.wsEditFocus + 3) % 4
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
		switch m.wsEditFocus {
		case 0:
			m.wsName, cmd = updTA(m.wsName, msg)
		case 1:
			m.wsDesc, cmd = updTA(m.wsDesc, msg)
		case 2:
			m.wsCtx, cmd = updTA(m.wsCtx, msg)
		default:
			m.wsPrefix, cmd = updTA(m.wsPrefix, msg)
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
		if m.wsListSwitchFn != nil {
			m2, c := m.wsListSwitchFn(m, cur.ID)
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
	lines := []string{"Edit workspace " + m.wsEditID, ""}
	for i, f := range fields {
		mark := "  "
		if i == m.wsEditFocus {
			mark = "> "
		}
		lines = append(lines, fmt.Sprintf("%s%s: %s", mark, f.label, f.val))
	}
	lines = append(lines, "  tab: switch field · ctrl+s: save · esc: back")
	if m.wsEditErr != nil {
		lines = append(lines, "  "+m.wsEditErr.Error())
	}
	return lines
}

func (m Model) wsWSConfirmLines() []string {
	verb := "delete"
	if m.wsEditConfirm == "leave" {
		verb = "leave"
	}
	lines := []string{
		fmt.Sprintf("Confirm %s workspace %q? (y/n)", verb, m.wsDetailID),
		"y: yes · n/esc: cancel",
	}
	if m.wsEditErr != nil {
		lines = append(lines, "  "+m.wsEditErr.Error())
	}
	return lines
}
