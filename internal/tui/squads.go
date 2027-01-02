package tui

import (
	"context"
	"fmt"
	"strings"

	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

// Squads screen (PRIV-216, matrix rows 58–59): CRUD + member
// list/add/remove/role change. Reuses the workspace list/detail machinery.

type SquadCreateFunc func(ctx context.Context, req api.CreateSquadRequest) (api.Squad, error)
type SquadUpdateFunc func(ctx context.Context, id string, req api.UpdateSquadRequest) (api.Squad, error)
type SquadDeleteFunc func(ctx context.Context, id string) error
type SquadAddMemberFunc func(ctx context.Context, squadID string, req api.AddSquadMemberRequest) (api.SquadMember, error)
type SquadRemoveMemberFunc func(ctx context.Context, squadID string, req api.RemoveSquadMemberRequest) error
type SquadMemberRoleFunc func(ctx context.Context, squadID string, req api.UpdateSquadMemberRoleRequest) (api.SquadMember, error)

func (m Model) WithSquads(create SquadCreateFunc, update SquadUpdateFunc, del SquadDeleteFunc, add SquadAddMemberFunc, rem SquadRemoveMemberFunc, role SquadMemberRoleFunc) Model {
	m.sqCreateFn, m.sqUpdateFn, m.sqDeleteFn, m.sqAddMemFn, m.sqRemMemFn, m.sqRoleFn = create, update, del, add, rem, role
	return m
}

type sqActionMsg struct {
	err     error
	notice  string
	toList  bool
	refresh bool // reload detail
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

func (m Model) sqLeaderID() string {
	if m.sqLeaderIdx >= 0 && m.sqLeaderIdx < len(m.sqAgents) {
		return m.sqAgents[m.sqLeaderIdx].ID
	}
	return ""
}

func (m Model) sqFormCmd(edit bool, s api.Squad) (Model, tea.Cmd) {
	m.wsMode, m.sqFormEdit, m.sqFormID, m.sqFormFocus, m.sqFormErr, m.sqSaving = wsSquadForm, edit, s.ID, 0, nil, false
	m.sqHandoff = s.HandoffMode
	if m.sqHandoff == "" {
		m.sqHandoff = "leader"
	}
	m.sqAgents = m.wsAgents
	m.sqLeaderIDTarget = s.LeaderID
	m.sqLeaderIdx = -1
	for i, a := range m.sqAgents {
		if a.ID == s.LeaderID {
			m.sqLeaderIdx = i
			break
		}
	}
	if m.sqLeaderIdx < 0 && !edit && len(m.sqAgents) > 0 {
		m.sqLeaderIdx = 0 // create: default to first agent
	}
	nt := textarea.New()
	nt.Placeholder = "Squad name"
	nt.SetValue(s.Name)
	nd := textarea.New()
	nd.Placeholder = "Description (optional)"
	nd.SetValue(s.Description)
	ni := textarea.New()
	ni.Placeholder = "Instructions (optional)"
	ni.SetValue(s.Instructions)
	m.sqName, m.sqDesc, m.sqInstr = &nt, &nd, &ni
	m.sqName.Focus()
	// Fetch agents when the target leader is not among the (possibly
	// stale/empty) cached ones, so edit never silently picks agent[0].
	if m.sqLeaderIdx >= 0 || m.wsAgentsFn == nil {
		return m, nil
	}
	f := m.wsAgentsFn
	return m, func() tea.Msg { a, err := f(context.Background()); return sqAgentsMsg{agents: a, err: err} }
}

func (m Model) sqSubmit() (Model, tea.Cmd) {
	name := strings.TrimSpace(m.sqName.Value())
	if name == "" {
		m.sqFormErr = fmt.Errorf("name is required")
		return m, nil
	}
	leader := m.sqLeaderID()
	if !m.sqFormEdit && leader == "" {
		m.sqFormErr = fmt.Errorf("choose a leader (tab to leader row, then L)")
		return m, nil
	}
	m.sqSaving = true
	create, update, edit, id := m.sqCreateFn, m.sqUpdateFn, m.sqFormEdit, m.sqFormID
	desc, instr, handoff := strings.TrimSpace(m.sqDesc.Value()), strings.TrimSpace(m.sqInstr.Value()), m.sqHandoff
	return m, func() tea.Msg {
		if edit {
			if update == nil {
				return sqActionMsg{err: fmt.Errorf("no update function")}
			}
			req := api.UpdateSquadRequest{Name: api.StrPtr(name), Description: api.StrPtr(desc), Instructions: api.StrPtr(instr), HandoffMode: api.StrPtr(handoff)}
			if leader != "" {
				req.LeaderID = api.StrPtr(leader)
			}
			if _, err := update(context.Background(), id, req); err != nil {
				return sqActionMsg{err: err}
			}
			return sqActionMsg{notice: "Squad updated", refresh: true}
		}
		if create == nil {
			return sqActionMsg{err: fmt.Errorf("no create function")}
		}
		if _, err := create(context.Background(), api.CreateSquadRequest{Name: name, Description: desc, Instructions: instr, HandoffMode: handoff, LeaderID: leader}); err != nil {
			return sqActionMsg{err: err}
		}
		return sqActionMsg{notice: "Squad created", toList: true}
	}
}

func (m Model) sqConfirmCmd(action string) (Model, tea.Cmd) {
	m.wsMode, m.sqConfirm, m.sqFormErr = wsSquadConfirm, action, nil
	return m, nil
}

func (m Model) sqDoConfirm() (Model, tea.Cmd) {
	action, id := m.sqConfirm, m.wsDetailID
	del, rem, mem := m.sqDeleteFn, m.sqRemMemFn, m.sqPendingMem
	return m, func() tea.Msg {
		var err error
		if action == "delete" {
			if del != nil {
				err = del(context.Background(), id)
			}
			return sqActionMsg{err: err, notice: "Squad deleted", toList: err == nil}
		}
		if rem != nil {
			err = rem(context.Background(), id, api.RemoveSquadMemberRequest{MemberType: mem.MemberType, MemberID: mem.MemberID})
		}
		return sqActionMsg{err: err, notice: "Member removed", refresh: err == nil}
	}
}

func (m Model) sqOpenAddMember() (Model, tea.Cmd) {
	m.wsMode, m.sqPickCursor, m.sqPickLoad, m.sqPick = wsSquadAddMember, 0, true, nil
	f := m.assigneesFn
	return m, func() tea.Msg {
		if f == nil {
			return sqPickMsg{err: fmt.Errorf("no assignees function")}
		}
		a, err := f(context.Background())
		return sqPickMsg{assignees: a, err: err}
	}
}

// sqPickFiltered drops people already in the squad.
func (m Model) sqPickFiltered() []api.Assignee {
	var out []api.Assignee
	for _, a := range m.sqPick {
		already := false
		for _, mb := range m.wsMembers {
			if mb.MemberType == a.Type && mb.MemberID == a.ID {
				already = true
				break
			}
		}
		if !already {
			out = append(out, a)
		}
	}
	return out
}

func (m Model) sqOpenRoleForm(isAdd bool, a api.Assignee, mb api.SquadMember) Model {
	m.wsMode, m.sqRoleIsAdd, m.sqPending, m.sqPendingMem, m.sqFormErr = wsSquadRoleForm, isAdd, a, mb, nil
	nt := textarea.New()
	nt.Placeholder = "Role (e.g. member, lead)"
	if isAdd {
		nt.SetValue("member")
	} else {
		nt.SetValue(mb.Role)
	}
	m.sqRole = &nt
	m.sqRole.Focus()
	return m
}

func (m Model) sqRoleSubmit() (Model, tea.Cmd) {
	role := strings.TrimSpace(m.sqRole.Value())
	if role == "" {
		m.sqFormErr = fmt.Errorf("role is required")
		return m, nil
	}
	id := m.wsDetailID
	if m.sqRoleIsAdd {
		a, add := m.sqPending, m.sqAddMemFn
		return m, func() tea.Msg {
			if add == nil {
				return sqActionMsg{err: fmt.Errorf("no add-member function")}
			}
			if _, err := add(context.Background(), id, api.AddSquadMemberRequest{MemberType: a.Type, MemberID: a.ID, Role: role}); err != nil {
				return sqActionMsg{err: err}
			}
			return sqActionMsg{notice: "Member added", refresh: true}
		}
	}
	mb, fn := m.sqPendingMem, m.sqRoleFn
	return m, func() tea.Msg {
		if fn == nil {
			return sqActionMsg{err: fmt.Errorf("no role function")}
		}
		if _, err := fn(context.Background(), id, api.UpdateSquadMemberRoleRequest{MemberType: mb.MemberType, MemberID: mb.MemberID, Role: role}); err != nil {
			return sqActionMsg{err: err}
		}
		return sqActionMsg{notice: "Role updated", refresh: true}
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

func (m Model) handleSquadKey(msg keyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	switch m.wsMode {
	case wsSquadForm:
		if m.sqSaving {
			return m, nil, true
		}
		switch key {
		case "tab", "shift+tab":
			// Focus 3 is the leader/handoff row (not a textarea):
			// only there do L/H cycle, so typing H/L in fields works.
			m.sqFormFocus = (m.sqFormFocus + 1) % 4
			if key == "shift+tab" {
				m.sqFormFocus = (m.sqFormFocus + 3) % 4
			}
			m.sqName.Blur()
			m.sqDesc.Blur()
			m.sqInstr.Blur()
			switch m.sqFormFocus {
			case 0:
				m.sqName.Focus()
			case 1:
				m.sqDesc.Focus()
			case 2:
				m.sqInstr.Focus()
			}
			return m, nil, true
		case "ctrl+s":
			m2, c := m.sqSubmit()
			return m2, c, true
		case "L":
			if m.sqFormFocus != 3 {
				break
			}
			if len(m.sqAgents) > 0 {
				if m.sqLeaderIdx < 0 {
					m.sqLeaderIdx = 0
				} else {
					m.sqLeaderIdx = (m.sqLeaderIdx + 1) % len(m.sqAgents)
				}
			}
			return m, nil, true
		case "H":
			if m.sqFormFocus != 3 {
				break
			}
			m.sqHandoff = cycle(api.SquadHandoffModes, m.sqHandoff, 1)
			return m, nil, true
		case "esc":
			if m.sqFormEdit {
				m2, c := m.wsOpenSquad(m.sqFormID)
				return m2, c, true
			}
			m.wsMode = wsList
		}
		var cmd tea.Cmd
		switch m.sqFormFocus {
		case 0:
			m.sqName, cmd = updTA(m.sqName, msg)
		case 1:
			m.sqDesc, cmd = updTA(m.sqDesc, msg)
		case 2:
			m.sqInstr, cmd = updTA(m.sqInstr, msg)
		}
		return m, cmd, true
	case wsSquadConfirm:
		switch key {
		case "y":
			m2, c := m.sqDoConfirm()
			return m2, c, true
		case "n", "esc":
			if m.wsDetailID != "" {
				m2, c := m.wsOpenSquad(m.wsDetailID)
				return m2, c, true
			}
			m.wsMode = wsList
		}
		return m, nil, true
	case wsSquadAddMember:
		if m.sqPickLoad {
			return m, nil, true
		}
		pick := m.sqPickFiltered()
		switch key {
		case "esc":
			m2, c := m.wsOpenSquad(m.wsDetailID)
			return m2, c, true
		case "up", "k":
			if m.sqPickCursor > 0 {
				m.sqPickCursor--
			}
		case "down", "j":
			if m.sqPickCursor < len(pick)-1 {
				m.sqPickCursor++
			}
		case "enter":
			if m.sqPickCursor < len(pick) {
				return m.sqOpenRoleForm(true, pick[m.sqPickCursor], api.SquadMember{}), nil, true
			}
		}
		return m, nil, true
	case wsSquadRoleForm:
		switch key {
		case "ctrl+s", "enter":
			m2, c := m.sqRoleSubmit()
			return m2, c, true
		case "esc":
			m2, c := m.wsOpenSquad(m.wsDetailID)
			return m2, c, true
		}
		var cmd tea.Cmd
		m.sqRole, cmd = updTA(m.sqRole, msg)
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
		if m.wsMode == wsSquadDetail && m.wsTab == 0 {
			m2, c := m.sqOpenAddMember()
			return m2, c, true
		}
	case "r":
		if m.wsMode == wsSquadDetail && m.wsTab == 0 && m.wsCursor < len(m.wsMembers) {
			mb := m.wsMembers[m.wsCursor]
			return m.sqOpenRoleForm(false, api.Assignee{}, mb), nil, true
		}
	case "L":
		if m.wsMode == wsSquadDetail {
			m2, c := m.sqCycleLeader()
			return m2, c, true
		}
	case "H":
		if m.wsMode == wsSquadDetail {
			m2, c := m.sqCycleHandoff()
			return m2, c, true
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

func (m Model) sqFormLines() []string {
	verb := "New squad"
	if m.sqFormEdit {
		verb = "Edit squad"
	}
	mark := func(focus int) string {
		if m.sqFormFocus == focus {
			return "> "
		}
		return "  "
	}
	leader := "(no agents)"
	if m.sqLeaderIdx >= 0 && m.sqLeaderIdx < len(m.sqAgents) {
		leader = m.sqAgents[m.sqLeaderIdx].Name
		if leader == "" {
			leader = m.sqAgents[m.sqLeaderIdx].ID
		}
	} else if len(m.sqAgents) > 0 {
		leader = "(loading leader…)"
	}
	lines := []string{
		verb,
		mark(0) + "name: " + m.sqName.Value(),
		mark(1) + "description: " + m.sqDesc.Value(),
		mark(2) + "instructions: " + m.sqInstr.Value(),
		mark(3) + fmt.Sprintf("leader: %s · handoff: %s (L/H to cycle on this row)", leader, m.sqHandoff),
		"  tab: switch field · ctrl+s: save · esc: back",
	}
	if m.sqFormErr != nil {
		lines = append(lines, "  "+m.sqFormErr.Error())
	}
	return lines
}

func (m Model) sqConfirmLines() []string {
	var lines []string
	if m.sqConfirm == "remove-member" {
		lines = []string{fmt.Sprintf("Remove member %s from squad %s? (y/n)", m.sqPendingMem.MemberID, m.wsDetailID)}
	} else {
		lines = []string{fmt.Sprintf("Delete squad %q? (y/n)", m.wsDetailID)}
	}
	lines = append(lines, "y: yes · n/esc: cancel")
	if m.sqFormErr != nil {
		lines = append(lines, "  "+m.sqFormErr.Error())
	}
	return lines
}

func (m Model) sqAddMemberLines() []string {
	if m.sqPickLoad {
		return []string{"Loading people…"}
	}
	pick := m.sqPickFiltered()
	if len(pick) == 0 {
		return []string{"No one to add."}
	}
	var lines []string
	for i, a := range pick {
		mark := "  "
		if i == m.sqPickCursor {
			mark = "> "
		}
		label := a.Label
		if label == "" {
			label = a.ID
		}
		lines = append(lines, fmt.Sprintf("%s%s (%s)", mark, label, a.Type))
	}
	lines = append(lines, "enter: set role · esc: back")
	return lines
}

func (m Model) sqRoleFormLines() []string {
	who := m.sqPendingMem.MemberID
	if m.sqRoleIsAdd {
		who = m.sqPending.Label
		if who == "" {
			who = m.sqPending.ID
		}
	}
	lines := []string{
		fmt.Sprintf("Role for %s:", who),
		"> role: " + m.sqRole.Value(),
		"  ctrl+s/enter: save · esc: back",
	}
	if m.sqFormErr != nil {
		lines = append(lines, "  "+m.sqFormErr.Error())
	}
	return lines
}
