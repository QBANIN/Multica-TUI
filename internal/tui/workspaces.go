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
	m.wsCreateFn, m.wsSwitchFn = create, switchFn
	return m
}

func (m Model) wsCreateFormCmd() Model {
	m.wsFormOpen, m.wsFormFocus, m.wsFormErr, m.wsCreating = true, 0, nil, false
	nt, st, dt := textarea.New(), textarea.New(), textarea.New()
	nt.Placeholder, st.Placeholder, dt.Placeholder = "Workspace name", "Slug (e.g. acme)", "Description (optional)"
	m.wsFormName, m.wsFormSlug, m.wsFormDesc = nt, st, dt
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
		m.wsFormErr = fmt.Errorf("name is required")
	case !wsSlugPattern.MatchString(slug):
		m.wsFormErr = fmt.Errorf("slug must be lowercase letters, digits and hyphens")
	default:
		m.wsFormErr = nil
	}
	if m.wsFormErr != nil {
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
		m.wsFormOpen, m.wsFormErr = true, msg.err
		return m, nil
	}
	m.wsNotice = "Workspace created: " + msg.ws.Name + " (" + msg.ws.Slug + ")"
	if m.wsSwitchFn != nil && msg.ws.ID != "" {
		return m.wsSwitchFn(m, msg.ws.ID)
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
		m.wsFormFocus = (m.wsFormFocus + 1) % 3
		if key == "shift+tab" {
			m.wsFormFocus = (m.wsFormFocus + 2) % 3
		}
		m.wsFormName.Blur()
		m.wsFormSlug.Blur()
		m.wsFormDesc.Blur()
		switch m.wsFormFocus {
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
	switch m.wsFormFocus {
	case 0:
		m.wsFormName, cmd = m.wsFormName.Update(msg)
	case 1:
		m.wsFormSlug, cmd = m.wsFormSlug.Update(msg)
	default:
		m.wsFormDesc, cmd = m.wsFormDesc.Update(msg)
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
		if i == m.wsFormFocus {
			mark = "> "
		}
		lines = append(lines, fmt.Sprintf("%s%s: %s", mark, f.label, f.value))
	}
	lines = append(lines,
		"  tab: switch field · ctrl+s / enter: create · esc: back",
		"  slug auto-derives from name when left empty")
	if m.wsFormErr != nil {
		lines = append(lines, "  "+m.wsFormErr.Error())
	}
	return lines
}
