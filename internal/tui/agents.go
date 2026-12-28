package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Agents CRUD (PRIV-215, matrix rows 50/52): create manual / AI session /
// ready-made template, edit, archive/restore, cancel tasks. Reuses the
// workspace list/detail machinery with dedicated modes.

type CreateAgentFunc func(ctx context.Context, req api.CreateAgentRequest) (api.Agent, error)
type UpdateAgentFunc func(ctx context.Context, id string, req api.UpdateAgentRequest) (api.Agent, error)
type ArchiveAgentFunc func(ctx context.Context, id string) (api.Agent, error)
type RestoreAgentFunc func(ctx context.Context, id string) (api.Agent, error)
type CancelAgentTasksFunc func(ctx context.Context, id string) (api.CancelTasksResponse, error)
type BuilderSessionFunc func(ctx context.Context, runtimeID, model string) (api.AgentBuilderSession, error)

func (m Model) WithAgents(create CreateAgentFunc, update UpdateAgentFunc, archive ArchiveAgentFunc, restore RestoreAgentFunc, cancel CancelAgentTasksFunc, runtimes RuntimesFunc, builder BuilderSessionFunc) Model {
	m.agCreateFn, m.agUpdateFn, m.agArchiveFn, m.agRestoreFn = create, update, archive, restore
	m.agCancelFn, m.agRuntimesFn, m.agBuilderFn = cancel, runtimes, builder
	return m
}

const (
	wsAgentNew wsMode = 300 + iota
	wsAgentForm
	wsAgentConfirm
	wsAgentBuilder
)

type agRuntimesMsg struct {
	runtimes []api.Runtime
	err      error
}
type agActionMsg struct {
	err     error
	notice  string
	toList  bool
	refresh bool
}
type agBuilderMsg struct {
	session api.AgentBuilderSession
	err     error
}

// agentTemplates are ready-made presets (WebUI "template" attribution);
// there is no template catalog endpoint, so the preset prefills the form
// and its key is sent as `template` on create.
var agentTemplates = []struct{ key, name, desc, instr string }{
	{"code-reviewer", "Code Reviewer", "Reviews pull requests for bugs and style.", "Review diffs for correctness, security and idiomatic style. Report blocker, major and minor findings with file:line evidence."},
	{"issue-triage", "Issue Triage", "Classifies and prioritizes new issues.", "Read each new issue, suggest status, priority and assignee, and ask only questions that change the result."},
	{"release-notes", "Release Notes", "Writes release notes from merged PRs.", "Summarize merged PRs by feature, fix and breaking change. Keep the voice concise and English."},
}

var agentCreateModes = []string{"Manual", "AI session", "Ready-made template"}

func (m Model) agRuntimesCmd() tea.Cmd {
	f := m.agRuntimesFn
	return func() tea.Msg {
		if f == nil {
			return agRuntimesMsg{err: fmt.Errorf("no runtimes function")}
		}
		r, err := f(context.Background())
		return agRuntimesMsg{runtimes: r, err: err}
	}
}

func (m Model) agOpenNew() (Model, tea.Cmd) {
	m.wsMode, m.wsCursor, m.agNewErr = wsAgentNew, 0, nil
	if m.agRuntimesFn != nil {
		return m, tea.Batch(m.agRuntimesCmd(), m.agTemplatesCmd())
	}
	return m, m.agTemplatesCmd()
}

func (m Model) agFormCmd(edit bool, a api.Agent, template string) Model {
	m.wsMode, m.agFormEdit, m.agFormID, m.agFormFocus, m.agFormErr, m.agTemplate = wsAgentForm, edit, a.ID, 0, nil, template
	m.agVisibility, m.agPermission, m.agMaxConc = "workspace", "private", 5
	if edit {
		if a.Visibility != "" {
			m.agVisibility = a.Visibility
		}
		if a.PermissionMode != "" {
			m.agPermission = a.PermissionMode
		}
		m.agMaxConc = a.MaxConcurrentTasks
		m.agRuntime = a.RuntimeID
	} else if len(m.agRuntimes) > 0 {
		m.agRuntime = m.agRuntimes[0].ID
	}
	nk, dk, ik, mk := textarea.New(), textarea.New(), textarea.New(), textarea.New()
	nk.Placeholder, dk.Placeholder, ik.Placeholder, mk.Placeholder = "Name", "Description (optional)", "Instructions (optional)", "Model (optional)"
	nk.SetValue(a.Name)
	dk.SetValue(a.Description)
	ik.SetValue(a.Instructions)
	mk.SetValue(a.Model)
	m.agName, m.agDesc, m.agInstr, m.agModel = &nk, &dk, &ik, &mk
	_ = m.agName.Focus()
	// Runtimes are fetched when the picker opens; the selector uses
	// whatever is cached by then.
	return m
}

func (m Model) agFormTemplate(idx int) Model { return m.agFormTemplateByIdx(idx) }

func (m Model) agSubmit() (Model, tea.Cmd) {
	name := strings.TrimSpace(m.agName.Value())
	if name == "" {
		m.agFormErr = fmt.Errorf("name is required")
		return m, nil
	}
	if m.agRuntime == "" {
		m.agFormErr = fmt.Errorf("runtime is required (R to cycle, or load runtimes)")
		return m, nil
	}
	m.agSaving = true
	create, update, edit, id := m.agCreateFn, m.agUpdateFn, m.agFormEdit, m.agFormID
	desc, instr, model := strings.TrimSpace(m.agDesc.Value()), strings.TrimSpace(m.agInstr.Value()), strings.TrimSpace(m.agModel.Value())
	vis, perm, max, tmpl, rt := m.agVisibility, m.agPermission, m.agMaxConc, m.agTemplate, m.agRuntime
	return m, func() tea.Msg {
		if edit {
			if update == nil {
				return agActionMsg{err: fmt.Errorf("no update function")}
			}
			if _, err := update(context.Background(), id, api.UpdateAgentRequest{
				Name: api.StrPtr(name), Description: api.StrPtr(desc), Instructions: api.StrPtr(instr),
				RuntimeID: api.StrPtr(rt), Model: api.StrPtr(model), Visibility: api.StrPtr(vis),
				PermissionMode: api.StrPtr(perm), MaxConcurrentTasks: api.IntPtr(max),
			}); err != nil {
				return agActionMsg{err: err}
			}
			return agActionMsg{notice: "Agent updated", refresh: true}
		}
		if create == nil {
			return agActionMsg{err: fmt.Errorf("no create function")}
		}
		if _, err := create(context.Background(), api.CreateAgentRequest{
			Name: name, Description: desc, Instructions: instr, RuntimeID: rt, Model: model,
			Visibility: vis, PermissionMode: perm, MaxConcurrentTasks: max, Template: tmpl,
		}); err != nil {
			return agActionMsg{err: err}
		}
		return agActionMsg{notice: "Agent created", toList: true}
	}
}

func (m Model) agConfirmCmd(action string) (Model, tea.Cmd) {
	m.wsMode, m.agConfirm = wsAgentConfirm, action
	return m, nil
}

func (m Model) agDoConfirm() (Model, tea.Cmd) {
	action, id := m.agConfirm, m.wsDetailID
	arch, rest, canc := m.agArchiveFn, m.agRestoreFn, m.agCancelFn
	return m, func() tea.Msg {
		switch action {
		case "archive":
			if arch == nil {
				return agActionMsg{err: fmt.Errorf("no archive function")}
			}
			if _, err := arch(context.Background(), id); err != nil {
				return agActionMsg{err: err}
			}
			return agActionMsg{notice: "Agent archived", refresh: m.agFromDetail}
		case "restore":
			if rest == nil {
				return agActionMsg{err: fmt.Errorf("no restore function")}
			}
			if _, err := rest(context.Background(), id); err != nil {
				return agActionMsg{err: err}
			}
			return agActionMsg{notice: "Agent restored", refresh: m.agFromDetail}
		case "cancel-tasks":
			if canc == nil {
				return agActionMsg{err: fmt.Errorf("no cancel function")}
			}
			r, err := canc(context.Background(), id)
			if err != nil {
				return agActionMsg{err: err}
			}
			return agActionMsg{notice: fmt.Sprintf("%d tasks cancelled", r.Cancelled), refresh: m.agFromDetail}
		}
		return agActionMsg{notice: "Done", refresh: m.agFromDetail}
	}
}

func (m Model) agCursor() (api.Agent, bool) {
	if m.wsMode == wsAgentDetail {
		return m.wsAgent, m.wsAgent.ID != ""
	}
	f := m.wsFilteredAgents()
	if m.wsCursor < len(f) {
		return f[m.wsCursor], true
	}
	return api.Agent{}, false
}

func (m Model) handleAgentKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	switch m.wsMode {
	case wsAgentNew:
		switch key {
		case "up", "k":
			if m.wsCursor > 0 {
				m.wsCursor--
			}
		case "down", "j":
			if m.wsCursor < len(agentCreateModes)-1 {
				m.wsCursor++
			}
		case "enter":
			switch m.wsCursor {
			case 0:
				return m.agFormCmd(false, api.Agent{}, ""), nil, true
			case 1:
				if m.agRuntime == "" && len(m.agRuntimes) > 0 {
					m.agRuntime = m.agRuntimes[0].ID
				}
				if m.agRuntime == "" {
					if m.agRuntimesFn != nil {
						m.agNewErr = fmt.Errorf("runtimes loading — enter again")
						return m, m.agRuntimesCmd(), true
					}
					m.agNewErr = fmt.Errorf("no runtime available")
					return m, nil, true
				}
				rt, f := m.agRuntime, m.agBuilderFn
				return m, func() tea.Msg {
					if f == nil {
						return agBuilderMsg{err: fmt.Errorf("no builder function")}
					}
					s, err := f(context.Background(), rt, "")
					return agBuilderMsg{session: s, err: err}
				}, true
			case 2:
				fm := m.agFormCmd(false, api.Agent{}, "")
				return fm.agFormTemplate(0), nil, true
			}
		case "esc":
			m.wsMode = wsList
		}
		return m, nil, true
	case wsAgentForm:
		if m.agSaving {
			return m, nil, true
		}
		areas := []*textarea.Model{m.agName, m.agDesc, m.agInstr, m.agModel}
		switch key {
		case "tab":
			areas[m.agFormFocus].Blur()
			m.agFormFocus = (m.agFormFocus + 1) % len(areas)
			areas[m.agFormFocus].Focus()
			return m, nil, true
		case "shift+tab":
			areas[m.agFormFocus].Blur()
			m.agFormFocus = (m.agFormFocus + len(areas) - 1) % len(areas)
			areas[m.agFormFocus].Focus()
			return m, nil, true
		case "ctrl+s":
			m2, c := m.agSubmit()
			return m2, c, true
		case "esc":
			if m.agFormEdit {
				m2, c := m.wsOpenAgent(m.agFormID)
				return m2, c, true
			}
			m.wsMode = wsList
			return m, nil, true
		}
		if m.agFormFocus == 0 {
			switch key {
			case "R":
				if len(m.agRuntimes) > 0 {
					idx := 0
					for i, r := range m.agRuntimes {
						if r.ID == m.agRuntime {
							idx = i
						}
					}
					m.agRuntime = m.agRuntimes[(idx+1)%len(m.agRuntimes)].ID
				}
				return m, nil, true
			case "V":
				m.agVisibility = cycle(api.AgentVisibilities, m.agVisibility, 1)
				return m, nil, true
			case "P":
				m.agPermission = cycle(api.AgentPermissionModes, m.agPermission, 1)
				return m, nil, true
			case "+", "=":
				m.agMaxConc++
				return m, nil, true
			case "-":
				if m.agMaxConc > 1 {
					m.agMaxConc--
				}
				return m, nil, true
			case "T":
				// Ready-made templates (create only): cycle prefill.
				if !m.agFormEdit {
					idx := -1
					for i, t := range m.agTemplateList() {
						if t.Key == m.agTemplate {
							idx = i
						}
					}
					return m.agFormTemplate((idx + 1) % len(m.agTemplateList())), nil, true
				}
			}
		}
		var cmd tea.Cmd
		areas[m.agFormFocus], cmd = updTA(areas[m.agFormFocus], msg)
		return m, cmd, true
	case wsAgentConfirm:
		switch key {
		case "y":
			m2, c := m.agDoConfirm()
			return m2, c, true
		case "n", "esc":
			if m.agFromDetail && m.wsDetailID != "" {
				m2, c := m.wsOpenAgent(m.wsDetailID)
				return m2, c, true
			}
			m.wsMode = wsList
		}
		return m, nil, true
	case wsAgentBuilder:
		if m2, c, ok := m.handleAgentBuilderKey(msg); ok {
			return m2, c, true
		}
		switch key {
		case "e":
			m2, c := m.wsOpenAgent(m.agBuilderSession.BuilderAgentID)
			_ = m2
			return m2, c, true
		case "esc":
			m.wsMode = wsList
		}
		return m, nil, true
	}
	// List / detail actions.
	if m.wsMode != wsList && m.wsMode != wsAgentDetail {
		return m, nil, false
	}
	cur, ok := m.agCursor()
	switch key {
	case "n":
		if m.wsMode == wsList {
			m2, c := m.agOpenNew()
			return m2, c, true
		}
	case "e":
		if ok {
			m.wsDetailID = cur.ID
			m.agFromDetail = m.wsMode == wsAgentDetail
			return m.agFormCmd(true, cur, ""), nil, true
		}
	case "a":
		if m.wsMode == wsList && ok {
			m.wsDetailID, m.agFromDetail = cur.ID, false
			m2, c := m.agConfirmCmd(map[bool]string{true: "restore", false: "archive"}[cur.Archived()])
			return m2, c, true
		}
	case "A":
		if m.wsMode == wsAgentDetail && ok {
			m.wsDetailID, m.agFromDetail = cur.ID, true
			m2, c := m.agConfirmCmd(map[bool]string{true: "restore", false: "archive"}[cur.Archived()])
			return m2, c, true
		}
	case "x":
		if ok {
			m.wsDetailID, m.agFromDetail = cur.ID, m.wsMode == wsAgentDetail
			m2, c := m.agConfirmCmd("cancel-tasks")
			return m2, c, true
		}
	case "tab", "shift+tab":
		if m.wsMode == wsAgentDetail {
			m.wsTab, m.wsCursor, m.wsScroll = 1-m.wsTab, 0, 0
			return m, nil, true
		}
	}
	return m, nil, false
}

func (m Model) wsAgentNewLines() []string {
	lines := []string{"New agent"}
	for i, mode := range agentCreateModes {
		mark := "  "
		if i == m.wsCursor {
			mark = "> "
		}
		desc := ""
		switch mode {
		case "Manual":
			desc = " — name, runtime, instructions"
		case "AI session":
			desc = " — create an AI builder session"
		case "Ready-made template":
			desc = " — prefilled template (T cycles)"
		}
		lines = append(lines, fmt.Sprintf("%s%s%s", mark, mode, desc))
	}
	if len(m.agRuntimes) > 0 {
		lines = append(lines, fmt.Sprintf("  runtime: %s", m.agRuntRectLabel()))
	} else if m.agRuntimesFn != nil {
		lines = append(lines, "  runtimes: loading…")
	}
	if m.agNewErr != nil {
		lines = append(lines, "  "+m.agNewErr.Error())
	}
	lines = append(lines, "↑/↓ choose · enter select · esc back")
	return lines
}

func (m Model) agRuntRectLabel() string {
	for _, r := range m.agRuntimes {
		if r.ID == m.agRuntime {
			return r.Label() + " (" + r.ID + ")"
		}
	}
	return m.agRuntime
}

func (m Model) wsAgentFormLines() []string {
	verb := "New agent"
	if m.agFormEdit {
		verb = "Edit agent"
	}
	labels := []string{"name", "description", "instructions", "model"}
	areas := []*textarea.Model{m.agName, m.agDesc, m.agInstr, m.agModel}
	lines := []string{verb}
	for i, a := range areas {
		mark := "  "
		if i == m.agFormFocus {
			mark = "> "
		}
		lines = append(lines, fmt.Sprintf("%s%s: %s", mark, labels[i], a.Value()))
	}
	rt := m.agRuntime
	if rt == "" && len(m.agRuntimes) > 0 {
		rt = m.agRuntimes[0].ID
	}
	lines = append(lines, fmt.Sprintf("  runtime: %s (R) · visibility: %s (V) · permission: %s (P) · max concurrent: %d (+/-)", rt, m.agVisibility, m.agPermission, m.agMaxConc))
	if !m.agFormEdit {
		lines = append(lines, fmt.Sprintf("  template: %s (T cycles ready-made)", m.agTemplateOrNone()))
	}
	lines = append(lines, "  tab: switch field · ctrl+s: save · esc: back · R/V/P/+/- / T: name focus only")
	if m.agFormErr != nil {
		lines = append(lines, "  "+m.agFormErr.Error())
	}
	return lines
}

func (m Model) agTemplateOrNone() string {
	if m.agTemplate == "" {
		return "none"
	}
	return m.agTemplate
}

func (m Model) wsAgentConfirmLines() []string {
	return []string{
		fmt.Sprintf("Confirm %s agent %q? (y/n)", m.agConfirm, m.wsDetailID),
		"y: yes · n/esc: cancel",
	}
}

func (m Model) wsAgentBuilderLines() []string {
	s := m.agBuilderSession
	lines := []string{
		"AI builder session created",
		"session: " + s.SessionID,
		"builder agent: " + s.BuilderAgentID,
		"runtime: " + s.RuntimeID,
		"conversation:",
	}
	for _, msg := range m.agBuilderMsgs {
		lines = append(lines, "  "+msg.Role+": "+msg.Content)
	}
	if m.agBuilderEditing && m.agBuilderComposer != nil {
		lines = append(lines, "  > "+m.agBuilderComposer.Value())
	}
	lines = append(lines, "c: chat · r: reload · e: open builder agent · esc: back")
	return lines
}
