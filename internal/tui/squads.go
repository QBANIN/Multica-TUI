package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Squads CRUD + members (PRIV-216, matrix rows 58-59). Mirrors
// projects.go: injected funcs, sqActionMsg/sqPickMsg, and dedicated
// wsSquad* modes. Without this file the baseline model.go hooks
// (sqCreateFn, applySqAction, ...) did not compile, so `go build`
// failed and the TUI never started — hence "configured but not
// connecting".

type SquadCreateFunc func(ctx context.Context, req api.CreateSquadRequest) (api.Squad, error)
type SquadUpdateFunc func(ctx context.Context, id string, req api.UpdateSquadRequest) (api.Squad, error)
type SquadDeleteFunc func(ctx context.Context, id string) error
type SquadAddMemberFunc func(ctx context.Context, squadID string, req api.AddSquadMemberRequest) (api.SquadMember, error)
type SquadRemoveMemberFunc func(ctx context.Context, squadID string, req api.RemoveSquadMemberRequest) error
type SquadMemberRoleFunc func(ctx context.Context, squadID string, req api.UpdateSquadMemberRoleRequest) (api.SquadMember, error)

func (m Model) WithSquads(create SquadCreateFunc, update SquadUpdateFunc, del SquadDeleteFunc, add SquadAddMemberFunc, remove SquadRemoveMemberFunc, role SquadMemberRoleFunc) Model {
	m.sqCreateFn, m.sqUpdateFn, m.sqDeleteFn = create, update, del
	m.sqAddMemFn, m.sqRemMemFn, m.sqRoleFn = add, remove, role
	return m
}

type sqActionMsg struct {
	err     error
	notice  string
	toList  bool
	refresh bool // reload squad detail
}
type sqPickMsg struct {
	assignees []api.Assignee
	err       error
}
type sqAgentsMsg struct {
	agents []api.Agent
	err    error
}

func (m Model) applySqAction(msg sqActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.sqFormErr, m.sqSaving = msg.err, false
		return m, nil
	}
	m.wsNotice, m.sqSaving = msg.notice, false
	if msg.toList {
		m.wsMode, m.wsDetailErr = wsList, nil
		return m, m.wsListCmd(ScreenSquads)
	}
	if msg.refresh {
		return m.wsOpenSquad(m.wsDetailID)
	}
	return m, m.wsListCmd(ScreenSquads)
}

func (m Model) sqAgentsCmd() tea.Cmd {
	f := m.wsAgentsFn
	return func() tea.Msg {
		if f == nil {
			return sqAgentsMsg{err: fmt.Errorf("no agents function")}
		}
		a, err := f(context.Background())
		return sqAgentsMsg{agents: a, err: err}
	}
}

func (m Model) sqFormCmd(edit bool, s api.Squad) (Model, tea.Cmd) {
	m.wsMode, m.sqFormEdit, m.sqFormID, m.sqFormFocus, m.sqFormErr = wsSquadForm, edit, s.ID, 0, nil
	m.sqHandoff, m.sqLeaderIdx = "leader", -1
	if edit {
		if s.HandoffMode != "" {
			m.sqHandoff = s.HandoffMode
		}
	}
	m.sqAgents = m.wsAgents
	for i, a := range m.sqAgents {
		if a.ID == s.LeaderID {
			m.sqLeaderIdx = i
		}
	}
	nt, nd, ni := textarea.New(), textarea.New(), textarea.New()
	nt.Placeholder, nd.Placeholder, ni.Placeholder = "Squad name", "Description (optional)", "Instructions (optional)"
	nt.SetValue(s.Name)
	nd.SetValue(s.Description)
	ni.SetValue(s.Instructions)
	m.sqName, m.sqDesc, m.sqInstr = nt, nd, ni
	m.sqName.Focus()
	return m, m.sqAgentsCmd()
}

func (m Model) sqLeaderID() string {
	if m.sqLeaderIdx >= 0 && m.sqLeaderIdx < len(m.sqAgents) {
		return m.sqAgents[m.sqLeaderIdx].ID
	}
	return ""
}

func (m Model) sqSubmit() (Model, tea.Cmd) {
	name := strings.TrimSpace(m.sqName.Value())
	if name == "" {
		m.sqFormErr = fmt.Errorf("name is required")
		return m, nil
	}
	m.sqSaving = true
	create, update, edit, id := m.sqCreateFn, m.sqUpdateFn, m.sqFormEdit, m.sqFormID
	desc, instr, handoff, leader := strings.TrimSpace(m.sqDesc.Value()), strings.TrimSpace(m.sqInstr.Value()), m.sqHandoff, m.sqLeaderID()
	return m, func() tea.Msg {
		if edit {
			if update == nil {
				return sqActionMsg{err: fmt.Errorf("no update function")}
			}
			if _, err := update(context.Background(), id, api.UpdateSquadRequest{
				Name: api.StrPtr(name), Description: api.StrPtr(desc), Instructions: api.StrPtr(instr),
				HandoffMode: api.StrPtr(handoff), LeaderID: api.StrPtr(leader),
			}); err != nil {
				return sqActionMsg{err: err}
			}
			return sqActionMsg{notice: "Squad updated", refresh: true}
		}
		if create == nil {
			return sqActionMsg{err: fmt.Errorf("no create function")}
		}
		if _, err := create(context.Background(), api.CreateSquadRequest{
			Name: name, Description: desc, Instructions: instr, HandoffMode: handoff, LeaderID: leader,
		}); err != nil {
			return sqActionMsg{err: err}
		}
		return sqActionMsg{notice: "Squad created", toList: true}
	}
}

func (m Model) sqConfirmCmd(action string) (Model, tea.Cmd) {
	m.wsMode, m.sqConfirm = wsSquadConfirm, action
	return m, nil
}

func (m Model) sqDoConfirm() (Model, tea.Cmd) {
	action, id := m.sqConfirm, m.wsDetailID
	del, rem, mem := m.sqDeleteFn, m.sqRemMemFn, m.sqPendingMem
	return m, func() tea.Msg {
		var err error
		switch action {
		case "delete":
			if del != nil {
				err = del(context.Background(), id)
			}
		case "remove-member":
			if rem != nil {
				err = rem(context.Background(), id, api.RemoveSquadMemberRequest{MemberType: mem.MemberType, MemberID: mem.MemberID})
			}
		}
		if err != nil {
			return sqActionMsg{err: err}
		}
		if action == "delete" {
			return sqActionMsg{notice: "Squad deleted", toList: true}
		}
		return sqActionMsg{notice: "Member removed", refresh: true}
	}
}

func (m Model) sqOpenAddMember() (Model, tea.Cmd) {
	m.wsMode, m.sqPick, m.sqPickCursor, m.sqPickLoad, m.sqFormErr = wsSquadAddMember, nil, 0, true, nil
	f := m.assigneesFn
	return m, func() tea.Msg {
		if f == nil {
			return sqPickMsg{err: fmt.Errorf("no assignees function")}
		}
		a, err := f(context.Background())
		return sqPickMsg{assignees: a, err: err}
	}
}

func (m Model) sqSubmitRole() (Model, tea.Cmd) {
	m.sqSaving = true
	add, role, isAdd := m.sqAddMemFn, m.sqRoleFn, m.sqRoleIsAdd
	id, pend, mem := m.wsDetailID, m.sqPending, m.sqPendingMem
	roleText := strings.TrimSpace(m.sqRole.Value())
	return m, func() tea.Msg {
		if isAdd {
			if add == nil {
				return sqActionMsg{err: fmt.Errorf("no add-member function")}
			}
			if _, err := add(context.Background(), id, api.AddSquadMemberRequest{MemberType: pend.Type, MemberID: pend.ID, Role: roleText}); err != nil {
				return sqActionMsg{err: err}
			}
			return sqActionMsg{notice: "Member added", refresh: true}
		}
		if role == nil {
			return sqActionMsg{err: fmt.Errorf("no role function")}
		}
		if _, err := role(context.Background(), id, api.UpdateSquadMemberRoleRequest{MemberType: mem.MemberType, MemberID: mem.MemberID, Role: roleText}); err != nil {
			return sqActionMsg{err: err}
		}
		return sqActionMsg{notice: "Member role updated", refresh: true}
	}
}

func (m Model) sqCursor() (api.Squad, bool) {
	if m.wsMode == wsSquadDetail {
		return m.wsSquad, m.wsSquad.ID != ""
	}
	f := m.wsFilteredSquads()
	if m.wsCursor < len(f) {
		return f[m.wsCursor], true
	}
	return api.Squad{}, false
}

func (m Model) handleSquadKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	switch m.wsMode {
	case wsSquadForm:
		if m.sqSaving {
			return m, nil, true
		}
		switch key {
		case "tab", "shift+tab":
			dir := 1
			if key == "shift+tab" {
				dir = -1
			}
			m.sqFormFocus = (m.sqFormFocus + dir + 3) % 3
			for _, ta := range []*textarea.Model{&m.sqName, &m.sqDesc, &m.sqInstr} {
				ta.Blur()
			}
			[]*textarea.Model{&m.sqName, &m.sqDesc, &m.sqInstr}[m.sqFormFocus].Focus()
			return m, nil, true
		case "ctrl+s":
			m2, c := m.sqSubmit()
			return m2, c, true
		case "esc":
			if m.sqFormEdit {
				m2, c := m.wsOpenSquad(m.sqFormID)
				return m2, c, true
			}
			m.wsMode = wsList
			return m, nil, true
		case "H":
			m.sqHandoff = cycle(api.SquadHandoffModes, m.sqHandoff, 1)
			return m, nil, true
		case "L":
			if len(m.sqAgents) > 0 {
				m.sqLeaderIdx = (m.sqLeaderIdx + 1) % len(m.sqAgents)
			}
			return m, nil, true
		}
		var cmd tea.Cmd
		switch m.sqFormFocus {
		case 0:
			m.sqName, cmd = m.sqName.Update(msg)
		case 1:
			m.sqDesc, cmd = m.sqDesc.Update(msg)
		default:
			m.sqInstr, cmd = m.sqInstr.Update(msg)
		}
		return m, cmd, true
	case wsSquadConfirm:
		switch key {
		case "y":
			m2, c := m.sqDoConfirm()
			return m2, c, true
		case "n", "esc":
			m2, c := m.wsOpenSquad(m.wsDetailID)
			return m2, c, true
		}
		return m, nil, true
	case wsSquadAddMember:
		if m.sqPickLoad {
			return m, nil, true
		}
		switch key {
		case "esc":
			m2, c := m.wsOpenSquad(m.wsDetailID)
			return m2, c, true
		case "up", "k":
			if m.sqPickCursor > 0 {
				m.sqPickCursor--
			}
			return m, nil, true
		case "down", "j":
			if m.sqPickCursor < len(m.sqPick)-1 {
				m.sqPickCursor++
			}
			return m, nil, true
		case "enter":
			if m.sqPickCursor >= len(m.sqPick) {
				return m, nil, true
			}
			m.sqPending, m.sqRoleIsAdd = m.sqPick[m.sqPickCursor], true
			m.wsMode, m.sqRole = wsSquadRoleForm, textarea.New()
			m.sqRole.Placeholder = "Role (optional)"
			m.sqRole.Focus()
			return m, nil, true
		}
		return m, nil, true
	case wsSquadRoleForm:
		if m.sqSaving {
			return m, nil, true
		}
		switch key {
		case "ctrl+s":
			m2, c := m.sqSubmitRole()
			return m2, c, true
		case "esc":
			if m.sqRoleIsAdd {
				m.wsMode = wsSquadAddMember
				return m, nil, true
			}
			m2, c := m.wsOpenSquad(m.wsDetailID)
			return m2, c, true
		}
		var cmd tea.Cmd
		m.sqRole, cmd = m.sqRole.Update(msg)
		return m, cmd, true
	}
	// List / detail actions.
	switch key {
	case "n":
		if m.wsMode == wsList {
			m2, c := m.sqFormCmd(false, api.Squad{})
			return m2, c, true
		}
	case "e":
		if s, ok := m.sqCursor(); ok {
			m2, c := m.sqFormCmd(true, s)
			return m2, c, true
		}
	case "d":
		if s, ok := m.sqCursor(); ok {
			m.wsDetailID = s.ID
			m2, c := m.sqConfirmCmd("delete")
			return m2, c, true
		}
	case "+":
		if m.wsMode == wsSquadDetail {
			m2, c := m.sqOpenAddMember()
			return m2, c, true
		}
	case "m":
		if m.wsMode == wsSquadDetail && m.wsTab == 0 && m.wsCursor < len(m.wsMembers) {
			m.sqPendingMem, m.sqRoleIsAdd = m.wsMembers[m.wsCursor], false
			m.wsMode, m.sqRole = wsSquadRoleForm, textarea.New()
			m.sqRole.Placeholder = "Role"
			m.sqRole.SetValue(m.wsMembers[m.wsCursor].Role)
			m.sqRole.Focus()
			return m, nil, true
		}
	case "x":
		if m.wsMode == wsSquadDetail && m.wsTab == 0 && m.wsCursor < len(m.wsMembers) {
			m.sqPendingMem = m.wsMembers[m.wsCursor]
			m2, c := m.sqConfirmCmd("remove-member")
			return m2, c, true
		}
	}
	return m, nil, false
}

func (m Model) wsSquadFormLines() []string {
	verb := "New squad"
	if m.sqFormEdit {
		verb = "Edit squad"
	}
	leader := "(none — press L)"
	if m.sqLeaderIdx >= 0 && m.sqLeaderIdx < len(m.sqAgents) {
		leader = m.sqAgents[m.sqLeaderIdx].Name + " (" + m.sqAgents[m.sqLeaderIdx].ID + ")"
	}
	lines := []string{verb}
	for i, ta := range []*textarea.Model{&m.sqName, &m.sqDesc, &m.sqInstr} {
		mark := "  "
		if i == m.sqFormFocus {
			mark = "> "
		}
		lines = append(lines, fmt.Sprintf("%s%s: %s", mark, []string{"name", "description", "instructions"}[i], ta.Value()))
	}
	lines = append(lines,
		fmt.Sprintf("  handoff: %s (H to cycle) · leader: %s (L to cycle)", m.sqHandoff, leader),
		"  tab: switch field · ctrl+s: save · esc: back")
	if m.sqFormErr != nil {
		lines = append(lines, "  "+m.sqFormErr.Error())
	}
	return lines
}

func (m Model) wsSquadConfirmLines() []string {
	if m.sqConfirm == "remove-member" {
		return []string{fmt.Sprintf("Confirm remove member %q from squad %q? (y/n)", m.sqPendingMem.MemberID, m.wsDetailID), "y: yes · n/esc: cancel"}
	}
	return []string{fmt.Sprintf("Confirm delete squad %q? (y/n)", m.wsDetailID), "y: yes · n/esc: cancel"}
}

func (m Model) wsSquadPickLines() []string {
	if m.sqPickLoad {
		return []string{"Loading…"}
	}
	if len(m.sqPick) == 0 {
		return []string{"No members or agents to add."}
	}
	lines := []string{"Add member:"}
	for i, a := range m.sqPick {
		mark := "  "
		if i == m.sqPickCursor {
			mark = "> "
		}
		lines = append(lines, fmt.Sprintf("%s%s (%s)", mark, a.Label, a.Type))
	}
	return append(lines, "enter: choose · esc: back")
}

func (m Model) wsSquadRoleLines() []string {
	verb := "Add member"
	if !m.sqRoleIsAdd {
		verb = "Edit member role"
	}
	return []string{verb, "  role: " + m.sqRole.Value(), "  ctrl+s: save · esc: back"}
}
