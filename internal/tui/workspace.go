package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

// M6 workspace screens: agents, squads, runs (upstream tasks) and chat.
// Data comes through injected funcs; run.go wires the real API client.
// Upstream has no /api/runs and no squad-runs endpoint: global runs are
// the task snapshot, squad runs are snapshot rows with squad_id set,
// and a run's log is GET /api/tasks/{id}/messages.

// Injected fetch funcs.
type AgentsFunc func(ctx context.Context) ([]api.Agent, error)
type AgentRunsFunc func(ctx context.Context, agentID string) ([]api.Run, error)
type SquadsFunc func(ctx context.Context) ([]api.Squad, error)
type SquadMembersFunc func(ctx context.Context, squadID string) ([]api.SquadMember, error)
type RunsFunc func(ctx context.Context) ([]api.Run, error)
type RunMessagesFunc func(ctx context.Context, runID string) ([]api.RunMessage, error)
type ChatSessionsFunc func(ctx context.Context) ([]api.ChatSession, error)
type ChatMessagesFunc func(ctx context.Context, sessionID string) ([]api.ChatMessage, error)
type SendChatFunc func(ctx context.Context, sessionID, body string) error

type wsMode int

const (
	wsList wsMode = iota
	wsAgentDetail
	wsSquadDetail
	wsRunDetail
	wsChatHistory
	wsChatComposer
	wsChatConfirm
	wsChatDiscard
	wsSquadForm
	wsSquadConfirm
	wsSquadAddMember
	wsSquadRoleForm
	wsCreate
	wsEdit
	wsDeleteConfirm
)

type wsLoadedMsg struct {
	docsTree   *api.DocTree
	screen     ScreenID
	agents     []api.Agent
	squads     []api.Squad
	runs       []api.Run
	sessions   []api.ChatSession
	projects   []api.Project
	pins       []api.Pin
	skills     []api.SkillSummary
	workspaces []api.Workspace
	apps       api.AppsOverview
	catalog    []api.AppCatalogEntry
	err        error
	autopilots []api.Autopilot
	runtimes   []api.Runtime
	myIssues   []api.Issue
	inbox      []api.InboxItem
}

type wsDetailLoadedMsg struct {
	squadActivity []api.ActivityEntry // PRIV-288
	kind          string              // agent, squad, run, chat
	id            string
	agent         api.Agent
	agents        []api.Agent
	squad         api.Squad
	members       []api.SquadMember
	runs          []api.Run
	run           api.Run
	msgs          []api.RunMessage
	messages      []api.ChatMessage
	err           error
}

type wsChatSentMsg struct{ err error }

func isWorkspaceScreen(id ScreenID) bool {
	switch id {
	case ScreenAgents, ScreenSquads, ScreenRuns, ScreenChat, ScreenProjects, ScreenCode, ScreenAutopilots, ScreenMembers, ScreenApps, ScreenWorkspaces, ScreenRuntimes, ScreenSkills, ScreenDocs, ScreenPins:
		return true
	}
	return false
}

func wsScreenName(id ScreenID) string {
	switch id {
	case ScreenMyIssues:
		return "my issues"
	case ScreenInbox:
		return "inbox"
	case ScreenAgents:
		return "agents"
	case ScreenSquads:
		return "squads"
	case ScreenRuns:
		return "runs"
	case ScreenChat:
		return "chat"
	case ScreenProjects:
		return "projects"
	case ScreenPins:
		return "pins"
	case ScreenDocs:
		return "docs"
	case ScreenSkills:
		return "skills"
	case ScreenCode:
		return "code"
	case ScreenApps:
		return "apps"

	case ScreenAutopilots:
		return "autopilots"
	case ScreenMembers:
		return "members"
	case ScreenWorkspaces:
		return "workspaces"
	case ScreenRuntimes:
		return "runtimes"
	}
	return string(id)
}

// NewModelWithWorkspace is NewModelWithWrite plus the M6 fetch funcs.
func NewModelWithWorkspace(fetch FetchFunc, detail DetailFetchFunc, post PostCommentFunc, create CreateIssueFunc, update UpdateIssueFunc, assignees AssigneesFunc, agents AgentsFunc, agentRuns AgentRunsFunc, squads SquadsFunc, members SquadMembersFunc, runs RunsFunc, runMsgs RunMessagesFunc, sessions ChatSessionsFunc, messages ChatMessagesFunc, send SendChatFunc, host string) Model {
	st, dumb := defaultStyles()
	m := newModelWithWrite(fetch, detail, post, create, update, assignees, host, st, dumb)
	m.wsAgentsFn, m.wsAgentRunsFn, m.wsSquadsFn, m.wsMembersFn, m.wsRunsFn, m.wsRunMsgsFn, m.wsSessionsFn, m.wsMessagesFn, m.wsSendFn = agents, agentRuns, squads, members, runs, runMsgs, sessions, messages, send
	return m
}

func (m Model) wsListCmd(screen ScreenID) tea.Cmd {
	agents, agentRuns, squads, members, runs, runMsgs, sessions, messages := m.wsAgentsFn, m.wsAgentRunsFn, m.wsSquadsFn, m.wsMembersFn, m.wsRunsFn, m.wsRunMsgsFn, m.wsSessionsFn, m.wsMessagesFn
	_ = agentRuns
	_ = members
	_ = runMsgs
	_ = messages
	return func() tea.Msg {
		msg := wsLoadedMsg{screen: screen}
		switch screen {
		case ScreenAgents:
			msg.agents, msg.err = callAgents(agents)
			if msg.err == nil {
				msg.runs, msg.err = callRuns(runs)
			}
		case ScreenSquads:
			msg.squads, msg.err = callSquads(squads)
			if msg.err == nil {
				msg.runs, msg.err = callRuns(runs)
				if msg.err == nil {
					msg.agents, _ = callAgents(agents)
				}
			}
		case ScreenRuns:
			msg.runs, msg.err = callRuns(runs)
		case ScreenChat:
			msg.sessions, msg.err = callSessions(sessions)
		case ScreenProjects:
			msg.projects, msg.err = callProjects(m.projListFn)
		case ScreenPins:
			msg.pins, msg.err = callPins(m.pinListFn)
		case ScreenDocs:
			if m.docTreeFn == nil {
				msg.err = fmt.Errorf("no doc tree function")
			} else {
				var tree api.DocTree
				tree, msg.err = m.docTreeFn(context.Background())
				if msg.err == nil {
					msg.docsTree = &tree
				}
			}
		case ScreenSkills:
			msg.skills, msg.err = callSkills(m.skillListFn)
		case ScreenApps:
			msg.apps, msg.err = callAppsOverview(m.appOverviewFn)
			if msg.err == nil && m.appCatalogFn != nil {
				msg.catalog, msg.err = m.appCatalogFn(context.Background(), msg.apps.CanManage)
			}
		case ScreenWorkspaces:
			msg.workspaces, msg.err = callWorkspaces(m.wsListFn)
		case ScreenAutopilots:
			if m.autoListFn == nil {
				msg.err = fmt.Errorf("no autopilots function")
			} else {
				msg.autopilots, msg.err = m.autoListFn(context.Background(), m.wsStatusFilter)
			}
		case ScreenMyIssues:
			if m.wsMyIssuesFn != nil {
				msg.myIssues, msg.err = m.wsMyIssuesFn(context.Background())
			} else {
				msg.err = fmt.Errorf("no my issues function")
			}
		case ScreenInbox:
			if m.wsInboxFn != nil {
				msg.inbox, msg.err = m.wsInboxFn(context.Background())
			} else {
				msg.err = fmt.Errorf("no inbox function")
			}
		case ScreenRuntimes:
			if f := m.rtListFn; f != nil {
				msg.runtimes, msg.err = f(context.Background())
			} else {
				msg.err = fmt.Errorf("no runtimes function")
			}
		}
		return msg
	}
}

func callSkills(f SkillsFunc) ([]api.SkillSummary, error) {
	if f == nil {
		return nil, fmt.Errorf("no skills function")
	}
	return f(context.Background())
}

func callAgents(f AgentsFunc) ([]api.Agent, error) {
	if f == nil {
		return nil, fmt.Errorf("no agents function")
	}
	return f(context.Background())
}
func callSquads(f SquadsFunc) ([]api.Squad, error) {
	if f == nil {
		return nil, fmt.Errorf("no squads function")
	}
	return f(context.Background())
}
func callRuns(f RunsFunc) ([]api.Run, error) {
	if f == nil {
		return nil, fmt.Errorf("no runs function")
	}
	return f(context.Background())
}
func callProjects(f ProjectsFunc) ([]api.Project, error) {
	if f == nil {
		return nil, fmt.Errorf("no projects function")
	}
	return f(context.Background())
}

func callWorkspaces(f WorkspacesFunc) ([]api.Workspace, error) {
	if f == nil {
		return nil, fmt.Errorf("no workspaces function")
	}
	return f(context.Background())
}

func callAppsOverview(f AppsOverviewFunc) (api.AppsOverview, error) {
	if f == nil {
		return api.AppsOverview{}, fmt.Errorf("no apps function")
	}
	return f(context.Background())
}

func callSessions(f ChatSessionsFunc) ([]api.ChatSession, error) {
	if f == nil {
		return nil, fmt.Errorf("no chat sessions function")
	}
	return f(context.Background())
}

// wsListOnce dispatches a list fetch unless one is already in flight
// or completed (success or error) for this screen (PRIV-350).
func (m Model) wsListOnce(screen ScreenID) (Model, tea.Cmd) {
	if m.wsAttempted[screen] || m.wsLoadingScreens[screen] {
		return m, nil
	}
	if m.wsLoadingScreens == nil {
		m.wsLoadingScreens = map[ScreenID]bool{}
	}
	m.wsLoadingScreens[screen] = true
	m.wsLoading, m.wsRefreshing, m.wsListScreen = true, false, screen
	return m, m.wsListCmd(screen)
}

// wsEnter resets to the list and fetches once per screen.
func (m Model) wsEnterScreen() (Model, tea.Cmd) {
	if m.currentScreen == ScreenCode {
		return m.codeEnter()
	}
	m.wsMode, m.wsTab, m.wsScroll = wsList, 0, 0
	m.wsDetailLoading = false
	if m.currentScreen == ScreenMembers {
		m.wsLoading = true
		return m, m.memListCmd()
	}
	m2, cmd := m.wsListOnce(m.currentScreen)
	if cmd == nil {
		m2.wsLoading = false
		return m2, nil
	}
	if m.currentScreen == ScreenRuns {
		return m2, tea.Batch(cmd, tea.Tick(5*time.Second, func(time.Time) tea.Msg { return runsTickMsg{} }))
	}
	return m2, cmd
}

func (m Model) applyWSLoaded(msg wsLoadedMsg) (Model, tea.Cmd) {
	m.wsLoading, m.wsRefreshing = false, false
	delete(m.wsLoadingScreens, msg.screen)
	if m.wsAttempted == nil {
		m.wsAttempted = map[ScreenID]bool{}
	}
	if m.currentScreen != ScreenHome {
		m.wsAttempted[msg.screen] = true // Home aggregates must not pin dedup (PRIV-304)
	}
	first := !m.wsFetched
	if msg.err != nil {
		hadErr := m.wsErr != nil && m.wsErrScreen == msg.screen
		m.wsErr, m.wsErrScreen = msg.err, msg.screen
		if !hadErr {
			if msg.screen == ScreenAgents {
				m.wsAgentsErr = true
			}
			m, ac := m.startAnim(animBanner, "")
			m.wsFetched = true
			return m, tea.Batch(m.apiErrorCmd(wsScreenName(msg.screen), msg.err), ac)
		}
		if msg.screen == ScreenAgents {
			m.wsAgentsErr = true
		}
		// A completed fetch is a completed fetch: mark fetched on the
		// error branch too, or Home/Agents views (which key off
		// wsFetched) stay on "loading…" forever (PRIV-304).
		m.wsFetched = true
		return m, m.apiErrorCmd(wsScreenName(msg.screen), msg.err)
	}
	oldRuns := m.wsRuns
	m.wsFetched = true
	switch msg.screen {
	case ScreenAgents:
		m.wsAgents, m.wsRuns = msg.agents, msg.runs
	case ScreenSquads:
		m.wsSquads, m.wsRuns = msg.squads, msg.runs
		if len(msg.agents) > 0 {
			m.wsAgents = msg.agents
		}
	case ScreenRuns:
		m.wsRuns = msg.runs
	case ScreenChat:
		m.wsSessions = msg.sessions
	case ScreenProjects:
		m.wsProjects = msg.projects
	case ScreenPins:
		m.wsPins = msg.pins
	case ScreenDocs:
		if msg.docsTree != nil {
			m.wsDocFolders, m.wsDocs = msg.docsTree.Folders, msg.docsTree.Docs
		}
	case ScreenSkills:
		m.wsSkills = msg.skills
	case ScreenApps:
		m.wsApps, m.wsAppCatalog = msg.apps, msg.catalog
	case ScreenWorkspaces:
		m.wsWorkspaces = msg.workspaces
		if m.wsNeedSwitch && m.wsListSwitchFn != nil {
			m.wsNeedSwitch = false
			return m.applyWSSwitched(msg)
		}
	case ScreenAutopilots:
		m.wsAutopilots = msg.autopilots
	case ScreenMyIssues:
		m.wsMyIssues = msg.myIssues
	case ScreenInbox:
		m.wsInbox = msg.inbox
	case ScreenRuntimes:
		m.wsRuntimes = msg.runtimes
		if m.wsRuntimes == nil {
			m.wsRuntimes = []api.Runtime{}
		}
	}
	m.rebuildRunAggregates()
	if m.wsErrScreen == msg.screen {
		m.wsErr = nil
	}
	if msg.screen == ScreenAgents {
		m.wsAgentsErr = false
	}
	if first {
		m.wsCursor, m.wsOffset = 0, 0
	}
	m, pc := m.maybeStartPulse()
	return m, tea.Batch(m.runFinishedCmd(oldRuns, m.wsRuns), pc)
}

func (m Model) wsRefresh() (Model, tea.Cmd) {
	if m.wsLoading || m.wsRefreshing {
		return m, nil
	}
	if m.currentScreen == ScreenMembers {
		switch m.wsMode {
		case wsList:
			return m, m.memListCmd()
		case wsMemberDetail:
			return m.memOpenMember(m.wsMemDetail.ID)
		case wsMyInvDetail:
			return m.memOpenInv(m.wsMemInv.ID, m.memInvMine)
		}
		return m, nil
	}
	switch m.wsMode {
	case wsProjectDetail:
		m.wsDetailLoading, m.wsNotice = true, ""
		return m.projOpen(m.wsDetailID)
	case wsSkillDetail:
		m.wsDetailLoading, m.wsNotice = true, ""
		return m.skillOpen(m.wsDetailID)
	case wsAutoDetail:
		m.wsDetailLoading, m.wsNotice = true, ""
		return m.autoOpen(m.wsDetailID)
	case wsAutoDeliveries:
		return m.autoOpenDeliveries()
	case wsAutoSubscribers:
		m.wsDetailLoading, m.wsNotice = true, ""
		return m.autoOpen(m.wsDetailID)
	case wsRuntimeDetail:
		return m.rtOpen(m.wsDetailID)
	case wsAgentDetail:
		m.wsDetailLoading, m.wsNotice = true, ""
		return m.adReload()
	case wsSquadDetail:
		m.wsDetailLoading, m.wsNotice = true, ""
		tab := m.wsTab
		m2, cmd := m.wsOpenSquad(m.wsDetailID)
		m2.wsTab = tab
		return m2, cmd
	case wsRunDetail:
		m.wsDetailLoading, m.wsNotice = true, ""
		return m.wsOpenRun(m.wsRunID)
	case wsChatHistory, wsChatComposer:
		m.wsDetailLoading, m.wsNotice = true, ""
		m.wsWasAtBottom = m.wsAtBottom
		return m.wsOpenChat(m.wsChatID)
	case wsCode, wsCodeForm, wsCodeConfirm, wsCodePicker:
		m.wsRefreshing, m.wsNotice = true, ""
		return m, m.codeLoadCmd()
	default:
		delete(m.wsAttempted, m.currentScreen)
		return m.wsListOnce(m.currentScreen)
	}
}

type runActionMsg struct {
	err    error
	notice string
}

func (m Model) applyRunAction(msg runActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.wsDetailErr = msg.err
		return m, nil
	}
	m.wsNotice = msg.notice
	return m.wsOpenRun(m.wsRunID)
}

func (m Model) wsOpenAgent(id string) (Model, tea.Cmd) {
	return m.adOpen(id)
}
func (m Model) wsOpenSquad(id string) (Model, tea.Cmd) {
	m.wsMode, m.wsDetailID, m.wsTab, m.wsCursor, m.wsScroll, m.wsDetailLoading = wsSquadDetail, id, 0, 0, 0, true
	squads, members, agents, runs := m.wsSquadsFn, m.wsMembersFn, m.wsAgentsFn, m.wsRunsFn
	return m, func() tea.Msg {
		msg := wsDetailLoadedMsg{kind: "squad", id: id}
		if squads != nil {
			var all []api.Squad
			all, msg.err = squads(context.Background())
			for _, s := range all {
				if s.ID == id {
					msg.squad = s
				}
			}
		}
		if msg.err == nil && members != nil {
			msg.members, msg.err = members(context.Background(), id)
		}
		if msg.err == nil && agents != nil {
			msg.agents, _ = agents(context.Background())
		}
		if msg.err == nil && runs != nil {
			msg.runs, msg.err = runs(context.Background())
		}
		if msg.err == nil && m.sqActivityFn != nil {
			msg.squadActivity, _ = m.sqActivityFn(context.Background(), id)
		}
		if msg.err == nil && msg.squad.ID == "" {
			msg.err = fmt.Errorf("squad not found")
		}
		return msg
	}
}

func (m Model) wsOpenRun(id string) (Model, tea.Cmd) {
	m.wsMode, m.wsRunID, m.wsCursor, m.wsScroll, m.wsDetailLoading = wsRunDetail, id, 0, 0, true
	m.wsRunTickAt = time.Now()
	runs, runMsgs := m.wsRunsFn, m.wsRunMsgsFn
	return m, tea.Batch(func() tea.Msg {
		msg := wsDetailLoadedMsg{kind: "run", id: id}
		if runs != nil {
			var all []api.Run
			all, msg.err = runs(context.Background())
			for _, r := range all {
				if r.ID == id {
					msg.run = r
				}
			}
		}
		if msg.err == nil && runMsgs != nil {
			msg.msgs, msg.err = runMsgs(context.Background(), id)
		}
		if msg.err == nil && msg.run.ID == "" {
			msg.err = fmt.Errorf("run not found")
		}
		return msg
	}, runDetailTickCmd())
}

func (m Model) wsOpenChat(id string) (Model, tea.Cmd) {
	// wsWasAtBottom is set by the caller (wsEnter / wsRefresh / applyWSSent);
	// opening must not overwrite it with the stale wsAtBottom.
	m.wsMode, m.wsChatID, m.wsScroll, m.wsDetailLoading = wsChatHistory, id, 0, true
	messages := m.wsMessagesFn
	return m, func() tea.Msg {
		msg := wsDetailLoadedMsg{kind: "chat", id: id}
		if messages == nil {
			msg.err = fmt.Errorf("no chat messages function")
			return msg
		}
		msg.messages, msg.err = messages(context.Background(), id)
		return msg
	}
}

func (m Model) applyWSDetail(msg wsDetailLoadedMsg) (Model, tea.Cmd) {
	m.wsDetailLoading = false
	if msg.err != nil {
		m.wsDetailErr = msg.err
		return m, nil
	}
	m.wsDetailErr = nil
	switch msg.kind {
	case "agent":
		m.wsAgent, m.wsAgents, m.wsAgentRuns = msg.agent, msg.agents, msg.runs
		if m.wsAgents != nil && len(m.wsAgents) > 0 {
			// keep list data; detail agent may differ only by freshness
		}
	case "squad":
		m.wsSquad, m.wsMembers, m.wsRuns = msg.squad, msg.members, msg.runs
		m.rebuildRunAggregates()
		m.sqActivity = msg.squadActivity
		if len(msg.agents) > 0 {
			m.wsAgents = msg.agents
		}
	case "run":
		m.wsRun, m.wsRunMsgs = msg.run, msg.msgs
	case "chat":
		if msg.messages == nil {
			msg.messages = []api.ChatMessage{}
		}
		oldLen := len(m.wsMessages)
		chatCmd := m.chatCmd(m.wsMessages, msg.messages)
		m.wsMessages = msg.messages
		if m.wsQuickPoll > 0 && m.wsQuickSignature() != m.wsQuickBase {
			m.wsQuickPoll = 0 // daemon pass landed; stop re-polling
		}
		if chatCmd != nil {
			return m, chatCmd
		}
		if m.wsWasAtBottom {
			m.wsScroll = max(0, len(m.wsChatLines(m.width))-m.wsChatAvail())
			if len(msg.messages) > oldLen {
				m, ac := m.startAnim(animChat, "")
				return m, ac
			}
		}
	}
	return m, nil
}

func (m Model) wsSendChat() (Model, tea.Cmd) {
	if strings.TrimSpace(m.wsComposer.Value()) == "" {
		m.wsSendErr = fmt.Errorf("message is empty")
		return m, nil
	}
	m.wsSending, m.wsSendErr, m.wsSentBody = true, nil, m.wsComposer.Value()
	send, id, body := m.wsSendFn, m.wsChatID, m.wsComposer.Value()
	return m, func() tea.Msg {
		if send == nil {
			return wsChatSentMsg{err: fmt.Errorf("no send function")}
		}
		if m.wsChatCtxFn != nil {
			return wsChatSentMsg{err: m.wsChatCtxFn(context.Background(), id, body, m.chatQuoteID, m.chatProjectID)}
		}
		return wsChatSentMsg{err: send(context.Background(), id, body)}
	}
}

func (m Model) applyWSSent(msg wsChatSentMsg) (Model, tea.Cmd) {
	m.wsSending = false
	if msg.err != nil {
		m.wsSendErr = msg.err
		return m, nil
	}
	m.wsSendErr = nil
	m.chatQuoteID, m.chatQuoteText, m.chatProjectID = "", "", ""
	if m.wsComposer.Value() == m.wsSentBody {
		m.wsComposer.SetValue("")
	}
	m.wsComposer.Blur()
	m.wsMode = wsChatHistory
	m.wsWasAtBottom = true
	return m.wsOpenChat(m.wsChatID)
}

// ---- filtering / helpers ----

func (m Model) wsFilteredAgents() []api.Agent {
	var out []api.Agent
	for _, a := range m.wsAgents {
		if m.wsStatusFilter != "" && a.StatusText() != m.wsStatusFilter {
			continue
		}
		if m.wsSearch != "" && !strings.Contains(strings.ToLower(a.Name), strings.ToLower(m.wsSearch)) {
			continue
		}
		out = append(out, a)
	}
	return out
}

func (m Model) wsFilteredSquads() []api.Squad {
	var out []api.Squad
	for _, s := range m.wsSquads {
		if m.wsSearch != "" && !strings.Contains(strings.ToLower(s.Name), strings.ToLower(m.wsSearch)) {
			continue
		}
		out = append(out, s)
	}
	return out
}

func (m Model) wsFilteredRuns() []api.Run {
	var out []api.Run
	for _, r := range m.wsRuns {
		if m.wsStatusFilter != "" && r.Status != m.wsStatusFilter {
			continue
		}
		if m.wsSearch != "" {
			q := strings.ToLower(m.wsSearch)
			if !strings.Contains(strings.ToLower(r.ID), q) && !strings.Contains(strings.ToLower(r.IssueID), q) && !strings.Contains(strings.ToLower(r.IssueIdentifier), q) && !strings.Contains(strings.ToLower(r.AgentID), q) {
				continue
			}
		}
		out = append(out, r)
	}
	return out
}

func (m Model) wsFilteredSessions() []api.ChatSession {
	var out []api.ChatSession
	for _, s := range m.wsSessions {
		if m.wsSearch != "" && !strings.Contains(strings.ToLower(s.Title), strings.ToLower(m.wsSearch)) {
			continue
		}
		out = append(out, s)
	}
	return out
}

func (m Model) wsListCount() int {
	switch m.currentScreen {
	case ScreenAgents:
		return len(m.wsFilteredAgents())
	case ScreenSquads:
		return len(m.wsFilteredSquads())
	case ScreenRuns:
		return len(m.wsFilteredRuns())
	case ScreenChat:
		return len(m.wsFilteredSessions())
	case ScreenProjects:
		return len(m.wsFilteredProjects())
	case ScreenPins:
		return len(m.pinsFiltered())
	case ScreenDocs:
		return len(m.docRows())
	case ScreenSkills:
		return len(m.wsFilteredSkills())
	case ScreenWorkspaces:
		return len(m.wsFilteredWorkspaces())
	case ScreenApps:
		return len(m.wsFilteredApps())
	case ScreenAutopilots:
		return len(m.wsFilteredAutopilots())
	case ScreenRuntimes:
		return len(m.wsFilteredRuntimes())
	case ScreenMembers:
		switch m.wsTab {
		case 1:
			return len(m.wsFilteredInvitations())
		case 2:
			return len(m.wsFilteredMyInvitations())
		case 3:
			return len(m.wsFilteredShareLinks())
		}
		return len(m.wsFilteredMembers())
	}
	return 0
}

func (m Model) wsDetailCount() int {
	switch m.wsMode {
	case wsAgentDetail:
		switch m.wsTab {
		case 3:
			return len(m.wsAgentSkills)
		case 8:
			return len(m.wsAgentApps)
		case 9:
			return len(m.wsAgentRuns)
		}
		return 0
	case wsSquadDetail:
		if m.wsTab == 0 {
			return len(m.wsMembers)
		}
		if m.wsTab == 1 {
			return len(m.wsSquadRuns())
		}
		return 0
	case wsRunDetail:
		return len(m.wsRunMsgs)
	case wsChatHistory:
		return len(m.wsChatLines(m.width))
	}
	return 0
}

func (m Model) wsSquadRuns() []api.Run {
	var out []api.Run
	for _, r := range m.wsRuns {
		if r.SquadID == m.wsDetailID {
			out = append(out, r)
		}
	}
	return out
}

func (m *Model) wsMove(delta int) {
	if m.wsMode == wsList {
		n := m.wsListCount()
		if n == 0 {
			return
		}
		m.wsCursor += delta
		if m.wsCursor < 0 {
			m.wsCursor = 0
		}
		if m.wsCursor >= n {
			m.wsCursor = n - 1
		}
		m.wsEnsureVisible()
		return
	}
	// Detail lists move the cursor; scroll panes move the scroll.
	switch m.wsMode {
	case wsAutoDetail:
		// wsCursor indexes runs, autoTriggerCursor indexes triggers;
		// advance both, clamp each to its own list.
		if n := len(m.wsAutoRuns); n > 0 {
			m.wsCursor = clampCursor(m.wsCursor+delta, n)
		}
		if n := len(m.wsAutoTriggers); n > 0 {
			m.autoTriggerCursor = clampCursor(m.autoTriggerCursor+delta, n)
		}
		m.wsEnsureVisible()
	case wsAgentDetail, wsSquadDetail:
		n := m.wsDetailCount()
		if n == 0 {
			return
		}
		m.wsCursor += delta
		if m.wsCursor < 0 {
			m.wsCursor = 0
		}
		if m.wsCursor >= n {
			m.wsCursor = n - 1
		}
		m.wsEnsureVisible()
	case wsRunDetail, wsChatHistory:
		m.wsScroll += delta
		if m.wsScroll < 0 {
			m.wsScroll = 0
		}
		if max := m.wsMaxScroll(); m.wsScroll > max {
			m.wsScroll = max
		}
		m.wsAtBottom = m.wsScroll >= m.wsMaxScroll()
	}
}

func (m Model) wsMaxScroll() int {
	avail := m.pageSize()
	if avail < 1 {
		avail = 1
	}
	if m.wsMode == wsChatHistory {
		if n := len(m.wsChatLines(m.width)); n > avail {
			return n - avail
		}
		return 0
	}
	if n := len(m.wsRunMsgs); n > avail {
		return n - avail
	}
	return 0
}

func (m Model) wsChatAvail() int {
	avail := m.pageSize()
	if avail < 1 {
		avail = 1
	}
	return avail
}

func (m *Model) wsEnsureVisible() {
	page := m.pageSize()
	if m.wsMode == wsList {
		// Framed loom list: frame (2) + header (1) shrink the row
		// window vs pageSize; banner shrinks it too.
		page = m.wsRowCapacity()
	}
	if page <= 0 {
		return
	}
	if m.wsCursor < m.wsOffset {
		m.wsOffset = m.wsCursor
	}
	if m.wsCursor >= m.wsOffset+page {
		m.wsOffset = m.wsCursor - page + 1
	}
	if m.wsOffset < 0 {
		m.wsOffset = 0
	}
}

// wsRowCapacity is the framed-list row window after resize.
func (m Model) wsRowCapacity() int {
	cap := m.pageSize() - 3 // frame (2) + header (1)
	if m.bannerLine(m.width) != "" {
		cap--
	}
	if cap < 1 {
		return 1
	}
	return cap
}

// clampWSList clamps cursor/offset/scroll after a resize (PRIV-149).
func (m *Model) clampWSList() {
	if m.wsMode == wsList {
		if n := m.wsListCount(); n > 0 {
			if m.wsCursor >= n {
				m.wsCursor = n - 1
			}
			if m.wsCursor < 0 {
				m.wsCursor = 0
			}
		}
		m.wsEnsureVisible()
		return
	}
	if max := m.wsMaxScroll(); m.wsScroll > max {
		m.wsScroll = max
	}
	if m.wsScroll < 0 {
		m.wsScroll = 0
	}
}

func (m Model) wsFilterValues() []string {
	switch m.currentScreen {
	case ScreenAgents:
		seen := map[string]bool{}
		var vals []string
		for _, a := range m.wsAgents {
			if s := a.StatusText(); s != "" && !seen[s] {
				seen[s] = true
				vals = append(vals, s)
			}
		}
		return append([]string{""}, vals...)
	case ScreenRuns:
		return append([]string{""}, api.RunStatuses...)
	case ScreenProjects:
		return append([]string{""}, api.ProjectStatuses...)
	case ScreenAutopilots:
		return append([]string{""}, api.AutopilotStatuses...)
	}
	return []string{""}
}

func (m Model) wsBack() (Model, tea.Cmd) {
	switch m.wsMode {
	case wsAppDetail, wsAppConfirm:
	case wsAutoRun:
		return m.autoOpen(m.wsDetailID)
	case wsAutoDeliveries, wsAutoSubscribers:
		return m.autoOpen(m.wsDetailID)
	case wsAutoTemplates:
		m.wsMode, m.wsDetailErr = wsList, nil
		m.wsCursor, m.wsOffset = m.wsSavedCursor, m.wsSavedOffset
		return m, nil
	case wsAutoDetail, wsAutoForm, wsAutoConfirm, wsAutoWebhook, wsAutoSchedule:
	case wsAgentNew, wsAgentForm, wsAgentConfirm, wsAgentBuilder:
		m.wsMode, m.wsDetailErr = wsList, nil
		m.wsCursor, m.wsOffset = m.wsSavedCursor, m.wsSavedOffset
		return m, nil
	case wsMemberDetail, wsMemberForm, wsMemberRole, wsMemberProjects, wsMemberConfirm, wsMyInvDetail, wsShareForm:
		m.wsMode, m.wsDetailErr = wsList, nil
		m.wsCursor, m.wsOffset = m.wsSavedCursor, m.wsSavedOffset
		return m, nil
	case wsProjectMembers, wsProjectAddMember, wsProjectResources, wsProjectResourceForm, wsProjectLead, wsProjectCheckin:
		return m.projOpen(m.wsDetailID)
	case wsSkillDetail, wsSkillForm, wsSkillConfirm, wsSkillImport:
		m.wsMode, m.wsDetailErr = wsList, nil
		m.wsCursor, m.wsOffset = m.wsSavedCursor, m.wsSavedOffset
		return m, nil
	case wsSkillVersions, wsSkillVersionDetail:
		m2, c := m.skillOpen(m.wsDetailID)
		return m2, c
	case wsDocDetail, wsDocForm, wsDocFolderForm, wsDocConfirm, wsDocPick:
		m.wsMode, m.wsDetailErr = wsList, nil
		m.wsCursor, m.wsOffset = m.wsSavedCursor, m.wsSavedOffset
		return m, nil
	case wsDocComments, wsDocCommentForm:
		return m.docOpen(m.wsDetailID)
	case wsDocHistory:
		return m.docOpen(m.wsDetailID)
	case wsDocVersion:
		return m.docOpenHistory()
	case wsPinsForm, wsFeedback, wsWhatsNew:
		m.wsMode = wsList
		return m, nil
	case wsProjectDetail, wsProjectForm, wsProjectConfirm, wsProjectAddIssue, wsRuntimeDetail, wsRuntimeForm, wsRuntimeConfirm, wsRuntimeConnect:
		m.wsMode, m.wsDetailErr = wsList, nil
		m.wsCursor, m.wsOffset = m.wsSavedCursor, m.wsSavedOffset
		return m, nil
	case wsAgentEdit, wsAgentPickSkill:
		m.wsMode, m.wsCursor = wsAgentDetail, 0
		return m, nil
	case wsAgentDetail, wsSquadDetail, wsRunDetail:
		m.wsMode, m.wsTab, m.wsScroll = wsList, 0, 0
		m.wsCursor, m.wsOffset = m.wsSavedCursor, m.wsSavedOffset
		m.wsDetailErr = nil
		if m.currentScreen == ScreenRuns {
			return m, tea.Tick(5*time.Second, func(time.Time) tea.Msg { return runsTickMsg{} })
		}
		return m, nil
	case wsChatHistory:
		m.wsMode = wsList
		return m, nil
	case wsChatPickAgent, wsChatDelete:
		m.wsMode = wsList
		return m, nil
	case wsChatForm:
		if m.chatFormEdit {
			m.wsMode = wsList
		} else {
			m.wsMode = wsChatPickAgent
		}
		return m, nil
	case wsChatComposer:
		if strings.TrimSpace(m.wsComposer.Value()) == "" {
			m.wsMode = wsChatHistory
			m.wsComposer.Blur()
			return m, nil
		}
		m.wsMode = wsChatDiscard
		return m, nil
	case wsChatConfirm:
		m.wsMode = wsChatComposer
		return m, nil
	case wsChatRestartConfirm:
		m.wsMode = wsChatHistory
		return m, nil
	case wsChatDiscard:
		m.wsMode = wsChatComposer
		return m, nil
	case wsCodeForm, wsCodeConfirm, wsCodePicker:
		m.wsMode = wsCode
		return m, nil
	}
	return m.goBack()
}

// ---- key handling ----

func (m Model) handleWorkspaceKey(msg keyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if m.wsSending {
		return m, nil
	}
	if m.wsMode == wsChatComposer {
		switch {
		case matches(Keys.Send, key) || key == "ctrl+enter":
			if strings.TrimSpace(m.wsComposer.Value()) == "" {
				m.wsSendErr = fmt.Errorf("message is empty")
				return m, nil
			}
			// Every chat send enqueues an agent run upstream
			// (EnqueueChatTask); there is no per-session marker.
			m.wsMode = wsChatConfirm
			return m, nil
		case matches(Keys.Close, key) || key == "ctrl+c":
			return m.wsBack()
		default:
			var cmd tea.Cmd
			u, c := m.wsComposer.Update(toTeaKey(msg))
			cmd = c
			m.wsComposer = &u
			return m, cmd
		}
	}
	if m.wsMode == wsChatConfirm {
		switch key {
		case "y":
			return m.wsSendChat()
		case "n", "esc":
			m.wsMode = wsChatComposer
		default:
			m.wsMode = wsChatComposer
		}
		return m, nil
	}
	if m.wsMode == wsChatRestartConfirm {
		switch key {
		case "y":
			return m.wsRestartChat()
		default: // n, esc and anything else: back to history
			m.wsMode = wsChatHistory
		}
		return m, nil
	}
	// PRIV-228 chat-history actions, before the generic digit/screen
	// switch below: 1-9 pick a quick action, g refreshes them,
	// v dictates into the composer, n restarts (new session, same agent).
	if m.wsMode == wsChatHistory {
		switch {
		case len(key) == 1 && key[0] >= '1' && key[0] <= '9':
			if len(m.wsQuickActions()) > 0 {
				return m.wsPickQuickAction(int(key[0] - '1'))
			}
			return m, nil // no actions: stay, don't switch screens
		case key == "q":
			m.chatSetQuote()
			return m, nil
		case key == "p":
			m.chatCycleProject()
			return m, nil
		case key == "g":
			return m.wsRegenerateQuickActions()
		case key == "v":
			return m.wsDictate()
		case key == "n":
			m.wsMode = wsChatRestartConfirm
			return m, nil
		}
	}
	if m.wsMode == wsChatDiscard {
		switch key {
		case "y":
			m.wsComposer.SetValue("")
			m.wsComposer.Blur()
			m.wsMode = wsChatHistory
		case "n", "esc":
			m.wsMode = wsChatComposer
			m.wsComposer.Focus()
		default:
			m.wsMode = wsChatComposer
			m.wsComposer.Focus()
		}
		return m, nil
	}

	if m.wsMode == wsRunDetail {
		switch key {
		case "c":
			if m.wsRun.IssueID != "" && m.relCancel != nil {
				issueID, runID, fn := m.wsRun.IssueID, m.wsRun.ID, m.relCancel
				return m, func() tea.Msg {
					_, err := fn(context.Background(), issueID, runID)
					return runActionMsg{err: err, notice: "Run cancelled"}
				}
			}
			return m, nil
		case "R":
			if m.wsRun.IssueID != "" && m.relRerun != nil {
				issueID, runID, fn := m.wsRun.IssueID, m.wsRun.ID, m.relRerun
				return m, func() tea.Msg {
					_, err := fn(context.Background(), issueID, runID)
					return runActionMsg{err: err, notice: "Run rerun"}
				}
			}
			return m, nil
		}
	}
	if m.currentScreen == ScreenCode {
		if m2, cmd, ok := m.handleCodeKey(msg); ok {
			return m2, cmd
		}
	}
	if m.currentScreen == ScreenApps {
		if m2, cmd, ok := m.handleAppKey(msg); ok {
			return m2, cmd
		}
	}
	if m.currentScreen == ScreenWorkspaces {
		if m2, cmd, ok := m.handleWorkspacesKey(msg); ok {
			return m2, cmd
		}
	}
	if m.wsMode == wsAgentEdit || m.wsMode == wsAgentPickSkill || m.wsMode == wsAgentDetail {
		if m2, cmd, ok := m.adKey(msg); ok {
			return m2, cmd
		}
		if key == "a" && m.wsMode == wsAgentDetail {
			m.wsTab, m.wsCursor, m.wsScroll = (m.wsTab+1)%len(agentTabs), 0, 0
			return m, nil
		}
	}
	if m.currentScreen == ScreenAgents {
		if m2, cmd, ok := m.handleAgentKey(msg); ok {
			return m2, cmd
		}
	}
	if m.currentScreen == ScreenPins && m.wsMode != wsList {
		m2, cmd, _ := m.handlePinsKey(msg)
		return m2, cmd
	}
	if m.currentScreen == ScreenPins {
		if m2, cmd, ok := m.handlePinsKey(msg); ok {
			return m2, cmd
		}
	}
	if m.currentScreen == ScreenProjects {
		if m2, cmd, ok := m.handleProjectKey(msg); ok {
			return m2, cmd
		}
	}
	if m.currentScreen == ScreenDocs {
		if m2, cmd, ok := m.handleDocKey(msg); ok {
			return m2, cmd
		}
	}
	if m.currentScreen == ScreenSkills {
		if m2, cmd, ok := m.handleSkillKey(msg); ok {
			return m2, cmd
		}
	}
	if m.currentScreen == ScreenMembers {
		if m2, cmd, ok := m.handleMemberKey(msg); ok {
			return m2, cmd
		}
	}
	if m.currentScreen == ScreenSquads {
		if m2, cmd, ok := m.handleSquadKey(msg); ok {
			return m2, cmd
		}
	}
	if m.currentScreen == ScreenChat {
		if m2, cmd, ok := m.handleChatKey(msg); ok {
			return m2, cmd
		}
	}
	if m.currentScreen == ScreenAutopilots {
		if m2, cmd, ok := m.handleAutoKey(msg); ok {
			return m2, cmd
		}
	}
	if m.currentScreen == ScreenRuntimes {
		if m2, cmd, ok := m.handleRuntimeKey(msg); ok {
			return m2, cmd
		}
	}
	if m.wsMode == wsChatHistory && (key == "tab" || key == "shift+tab") {
		dir := 1
		if key == "shift+tab" {
			dir = -1
		}
		if m.winFocus == WinTabbar {
			m2, cmd := m.switchRelative(dir)
			m2.winFocus = WinBody
			return m2, cmd
		}
		return m.cycleFocus(dir), nil
	}
	if m.wsMode == wsList && (key == "tab" || key == "shift+tab") {
		dir := 1
		if key == "shift+tab" {
			dir = -1
		}
		if m.winFocus == WinTabbar {
			m2, cmd := m.switchRelative(dir)
			m2.winFocus = WinBody
			return m2, cmd
		}
		return m.cycleFocus(dir), nil
	}
	if m.wsMode == wsList && m.winFocus != WinBody && m.winFocus != WinTabbar {
		// Body actions go to the focused window only (Issues parity).
		if key != "q" && key != "ctrl+c" && key != "?" && key != "esc" {
			return m, nil
		}
	}
	if m.wsMode == wsSquadDetail && key == "E" {
		m.exNotice, m.exErr = "", nil
		return m, m.exExportCmd(m.wsDetailID)
	}
	if m.wsMode == wsSquadDetail && key == "i" {
		return m.exOpen("import")
	}
	if m.currentScreen == ScreenChat && m.wsMode == wsList && key == "w" {
		return m.exOpen("chat")
	}
	if m.currentScreen == ScreenRuntimes && key == "q" {
		return m.exOpen("qoder")
	}
	if m.currentScreen == ScreenRuntimes && key == "s" {
		return m.exOpen("skills")
	}
	if m.overlay == overlayNone && m.wsMode == wsList {
		if m2, cmd, ok := m.gotoByKey(key); ok {
			return m2, cmd
		}
	}
	switch {
	case key == "ctrl+right":
		return m.switchRelative(1)
	case key == "ctrl+left":
		return m.switchRelative(-1)
	case key == "m":
		return m.gotoScreen(ScreenMyIssues)
	case key == "u":
		return m.gotoScreen(ScreenRuntimes)
	case key == "p":
		return m.gotoScreen(ScreenAutopilots)
	case matches(Keys.NewPlan, key):
		return m.openPlan()
	case matches(Keys.Quit, key) && key == "ctrl+c":
		return m, tea.Quit
	case matches(Keys.Quit, key):
		return m, tea.Quit
	case matches(Keys.Help, key):
		if m.wsMode == wsList {
			m.pushOverlay(overlayHelp)
		} else {
			m.overlay = overlayHelp
		}
	case matches(Keys.Next, key):
		return m.switchRelative(1)
	case matches(Keys.Prev, key):
		return m.switchRelative(-1)
	case m.railVisible() && m.wsMode == wsList && (matches(Keys.Left, key) || matches(Keys.Right, key)):
		return m, nil // rail takes Up/Down; Left/Right are no-ops here
	case matches(Keys.Left, key):
		if m.wsMode == wsSquadDetail {
			m.wsTab, m.wsCursor, m.wsScroll = (m.wsTab+2)%3, 0, 0
		} else if m.wsMode == wsAgentDetail {
			m.wsTab, m.wsCursor, m.wsScroll = 1-m.wsTab, 0, 0
		} else {
			return m.switchRelative(-1)
		}
	case matches(Keys.Right, key):
		if m.wsMode == wsSquadDetail {
			m.wsTab, m.wsCursor, m.wsScroll = (m.wsTab+1)%3, 0, 0
		} else if m.wsMode == wsAgentDetail {
			m.wsTab, m.wsCursor, m.wsScroll = 1-m.wsTab, 0, 0
		} else {
			return m.switchRelative(1)
		}
	case len(key) == 1 && key[0] >= '1' && key[0] <= '9':
		return m.switchByNumber(int(key[0] - '0'))
	case matches(Keys.Close, key) || matches(Keys.Back, key):
		return m.wsBack()
	case matches(Keys.OpenConfig, key):
		return m.openConfig()
	case matches(Keys.Forward, key):
		if m.wsMode == wsList {
			return m.goForward()
		}
	case matches(Keys.Refresh, key):
		return m.wsRefresh()
	case matches(Keys.Filter, key):
		if m.currentScreen == ScreenAgents || m.currentScreen == ScreenRuns || m.currentScreen == ScreenProjects || m.currentScreen == ScreenAutopilots {
			m.wsFilterDraft = m.wsStatusFilter
			m.filterCursor = m.wsFilterCursor()
			m.overlay = overlayFilter
		}
	case matches(Keys.Search, key):
		m.prevSearch = m.wsSearch
		m.overlay = overlaySearch
	case matches(Keys.Comment, key) && m.wsMode == wsChatHistory:
		m.wsComposer.SetValue("")
		m.wsSendErr = nil
		m.wsComposer.Focus()
		m.wsMode = wsChatComposer
	case matches(Keys.Enter, key):
		return m.wsEnter()
	case m.railVisible() && m.wsMode == wsList && matches(Keys.Up, key):
		return m.switchRail(-1)
	case m.railVisible() && m.wsMode == wsList && matches(Keys.Down, key):
		return m.switchRail(1)
	case matches(Keys.Up, key):
		m.wsMove(-1)
	case matches(Keys.Down, key):
		m.wsMove(1)
	case matches(Keys.Top, key):
		if m.wsMode == wsList || m.wsMode == wsAgentDetail || m.wsMode == wsSquadDetail {
			m.wsCursor, m.wsOffset = 0, 0
		} else {
			m.wsScroll = 0
			m.wsAtBottom = false
		}
	case matches(Keys.Bottom, key):
		if m.wsMode == wsList || m.wsMode == wsAgentDetail || m.wsMode == wsSquadDetail {
			if n := m.wsDetailCount(); m.wsMode == wsList {
				if n = m.wsListCount(); n > 0 {
					m.wsCursor = n - 1
					m.wsEnsureVisible()
				}
			} else if n > 0 {
				m.wsCursor = n - 1
				m.wsEnsureVisible()
			}
		} else {
			m.wsScroll = m.wsMaxScroll()
			m.wsAtBottom = true
		}
	case matches(Keys.PageUp, key):
		m.wsMove(-m.pageSize())
	case matches(Keys.PageDown, key):
		m.wsMove(m.pageSize())
	case matches(Keys.ToggleFeed, key):
		if m.wsMode == wsSquadDetail {
			m.wsTab, m.wsCursor, m.wsScroll = (m.wsTab+1)%3, 0, 0
		}
	}
	return m, nil
}

func (m Model) wsFilterCursor() int {
	for i, v := range m.wsFilterValues() {
		if v == m.wsFilterDraft {
			return i
		}
	}
	return 0
}

func (m Model) wsEnter() (Model, tea.Cmd) {
	switch m.wsMode {
	case wsList:
		m.wsSavedCursor, m.wsSavedOffset = m.wsCursor, m.wsOffset
		switch m.currentScreen {
		case ScreenAgents:
			if f := m.wsFilteredAgents(); len(f) > 0 && m.wsCursor < len(f) {
				return m.wsOpenAgent(f[m.wsCursor].ID)
			}
		case ScreenSquads:
			if f := m.wsFilteredSquads(); len(f) > 0 && m.wsCursor < len(f) {
				return m.wsOpenSquad(f[m.wsCursor].ID)
			}
		case ScreenRuns:
			if f := m.wsFilteredRuns(); len(f) > 0 && m.wsCursor < len(f) {
				return m.wsOpenRun(f[m.wsCursor].ID)
			}
		case ScreenMyIssues:
			if f := m.wsFilteredMyIssues(); len(f) > 0 && m.wsCursor < len(f) {
				return m.openDetail(f[m.wsCursor])
			}
		case ScreenInbox:
			if f := m.wsFilteredInbox(); len(f) > 0 && m.wsCursor < len(f) && f[m.wsCursor].IssueID != nil {
				return m.openDetail(api.Issue{ID: *f[m.wsCursor].IssueID})
			}
		case ScreenChat:
			if f := m.wsFilteredSessions(); len(f) > 0 && m.wsCursor < len(f) {
				m.wsWasAtBottom = true
				return m.wsOpenChat(f[m.wsCursor].ID)
			}
		case ScreenProjects:
			if f := m.wsFilteredProjects(); len(f) > 0 && m.wsCursor < len(f) {
				return m.projOpen(f[m.wsCursor].ID)
			}
		case ScreenDocs:
			if row, ok := m.docCursorRow(); ok {
				if row.kind == "folder" {
					return m.docToggle(row), nil
				}
				return m.docOpen(row.doc.ID)
			}
		case ScreenSkills:
			if f := m.wsFilteredSkills(); len(f) > 0 && m.wsCursor < len(f) {
				return m.skillOpen(f[m.wsCursor].ID)
			}
		case ScreenWorkspaces:
			if m2, cmd, ok := m.handleWorkspacesKey(keyMsg{s: "enter"}); ok {
				return m2, cmd
			}
		case ScreenApps:
			if f := m.wsFilteredApps(); len(f) > 0 && m.wsCursor < len(f) {
				return m.appOpen(f[m.wsCursor].Slug), nil
			}
		case ScreenAutopilots:
			if f := m.wsFilteredAutopilots(); len(f) > 0 && m.wsCursor < len(f) {
				return m.autoOpen(f[m.wsCursor].ID)
			}
		case ScreenRuntimes:
			if f := m.wsFilteredRuntimes(); len(f) > 0 && m.wsCursor < len(f) {
				return m.rtOpen(f[m.wsCursor].ID)
			}
		}
	case wsAutoDetail:
		if m.wsCursor < len(m.wsAutoRuns) {
			return m.autoOpenRun(m.wsAutoRuns[m.wsCursor].ID)
		}
	case wsAgentDetail:
		if m2, cmd, ok := m.adEnter(); ok {
			return m2, cmd
		}
		if m.wsTab == 9 && m.wsCursor < len(m.wsAgentRuns) {
			return m.wsOpenRun(m.wsAgentRuns[m.wsCursor].ID)
		}
	case wsSquadDetail:
		if m.wsTab == 0 {
			if m.wsCursor < len(m.wsMembers) {
				mb := m.wsMembers[m.wsCursor]
				if mb.MemberType == "agent" {
					return m.wsOpenAgent(mb.MemberID)
				}
			}
		} else if m.wsTab == 1 {
			if runs := m.wsSquadRuns(); m.wsCursor < len(runs) {
				return m.wsOpenRun(runs[m.wsCursor].ID)
			}
		}
	case wsRunDetail:
		if m.wsRun.IssueID != "" {
			return m.openDetail(api.Issue{ID: m.wsRun.IssueID, Identifier: m.wsRun.IssueIdentifier})
		}
	}
	return m, nil
}

func (m Model) wsSession() *api.ChatSession {
	for i := range m.wsSessions {
		if m.wsSessions[i].ID == m.wsChatID {
			return &m.wsSessions[i]
		}
	}
	return nil
}

// ---- rendering ----

func wsLoadingText(id ScreenID) string {
	switch id {
	case ScreenAgents:
		return "Loading agents…"
	case ScreenSquads:
		return "Loading squads…"
	case ScreenRuns:
		return "Loading runs…"
	case ScreenChat:
		return "Loading chat…"
	case ScreenProjects:
		return "Loading projects…"
	case ScreenPins:
		return "Loading pins…"
	case ScreenDocs:
		return "Loading docs…"
	case ScreenSkills:
		return "Loading skills…"
	case ScreenApps:
		return "Loading apps…"
	case ScreenWorkspaces:
		return "Loading workspaces…"
	case ScreenAutopilots:
		return "Loading autopilots…"
	case ScreenMembers:
		return "Loading members…"
	}
	return "Loading…"
}

func wsEmptyText(id ScreenID) string {
	switch id {
	case ScreenAgents:
		return "No agents yet."
	case ScreenSquads:
		return "No squads yet."
	case ScreenRuns:
		return "No runs yet."
	case ScreenChat:
		return "No chats yet."
	case ScreenProjects:
		return "No projects yet."
	case ScreenPins:
		return "No pins yet."
	case ScreenDocs:
		return "No docs yet."
	case ScreenSkills:
		return "No skills yet. Press n to create one."
	case ScreenApps:
		return "No apps yet."
	case ScreenWorkspaces:
		return "No workspaces yet."
	case ScreenAutopilots:
		return "No autopilots yet."
	case ScreenMembers:
		return "No members yet."
	}
	return "Nothing here yet."
}

func (m Model) workspaceBodyLines(width, height int) []string {
	if m.currentScreen == ScreenPins && m.wsMode != wsList {
		return m.pinsBodyLines(width, height)
	}
	if m.wsLoading && !m.wsFetched {
		if m.dumb {
			return []string{"Loading…"}
		}
		return []string{m.loadingText(wsLoadingText(m.currentScreen))}
	}
	if m.wsScreenErr() != nil && !m.wsFetched {
		return []string{fmt.Sprintf("%s unavailable — press r to retry.", wsScreenName(m.currentScreen))}
	}
	if m.wsDetailLoading && m.wsMode != wsList {
		if m.dumb {
			return []string{"Loading…"}
		}
		return []string{m.loadingText("Loading…")}
	}
	if m.wsDetailErr != nil && m.wsMode != wsList && m.wsMode != wsSkillConfirm {
		return []string{"Unavailable — press r to retry."}
	}
	switch m.wsMode {
	case wsWSForm:
		return m.wsWSFormLines()
	case wsWSConfirm:
		return m.wsWSConfirmLines()
	case wsAppDetail:
		return m.wsAppDetailLines(width, height)
	case wsAppConfirm:
		return m.wsAppConfirmLines()
	case wsAutoDetail:
		return m.wsAutoLines(width, height)
	case wsAutoForm:
		return m.wsAutoFormLines()
	case wsAutoConfirm:
		return m.wsAutoConfirmLines()
	case wsAutoWebhook:
		return m.wsAutoWebhookLines()
	case wsAutoSchedule:
		return m.wsAutoScheduleLines()
	case wsAutoRun:
		return m.wsAutoRunLines(width, height)
	case wsAutoTemplates:
		return m.wsAutoTemplateLines(width, height)
	case wsAutoDeliveries:
		return m.wsAutoDeliveryLines(width, height)
	case wsAutoSubscribers:
		return m.wsAutoSubscribersLines()
	case wsDocDetail:
		return m.wsDocLines()
	case wsDocForm:
		return m.docFormLines()
	case wsDocFolderForm:
		return m.docFolderFormLines()
	case wsDocConfirm:
		return m.docConfirmLines()
	case wsDocComments:
		return m.docCommentsLines()
	case wsDocCommentForm:
		return m.docCommentFormLines()
	case wsDocHistory:
		return m.docHistoryLines()
	case wsDocVersion:
		return m.docVersionLines()
	case wsDocPick:
		return m.docPickLines()
	case wsProjectDetail:
		return m.wsProjectLines(width, height)
	case wsProjectLead:
		return m.wsProjectLeadLines()
	case wsProjectCheckin:
		return m.wsProjectCheckinLines()
	case wsRuntimeDetail:
		return m.wsRuntimeDetailLines(width, height)
	case wsRuntimeForm:
		return m.wsRuntimeFormLines()
	case wsRuntimeConnect:
		return m.wsRuntimeConnectLines()
	case wsRuntimeProfiles:
		return m.wsRuntimeProfilesLines(width)
	case wsRuntimePricing:
		return m.wsRuntimePricingLines(width)
	case wsRuntimeGuide:
		return m.wsRuntimeGuideLines(width)
	case wsRuntimeConfirm:
		return m.wsRuntimeConfirmLines()
	case wsProjectForm:
		return m.wsProjectFormLines()
	case wsProjectConfirm:
		return m.wsProjectConfirmLines()
	case wsProjectAddIssue:
		return m.wsProjectAddLines()
	case wsSkillDetail:
		return m.wsSkillLines()
	case wsSkillForm:
		return m.wsSkillFormLines()
	case wsSkillConfirm:
		return m.wsSkillConfirmLines()
	case wsSkillVersions:
		return m.wsSkillVersionsLines()
	case wsSkillVersionDetail:
		return m.wsSkillVersionDetailLines()
	case wsSkillImport:
		return m.wsSkillImportLines()
	case wsMemberDetail:
		return m.wsMemberDetailLines(width, height)
	case wsMemberForm:
		return m.wsMemFormLines()
	case wsMemberRole:
		return m.wsMemRoleLines()
	case wsMemberProjects:
		return m.wsMemProjectsLines()
	case wsMemberConfirm:
		return m.wsMemConfirmLines()
	case wsMyInvDetail:
		return m.wsMyInvDetailLines(width, height)
	case wsShareForm:
		return m.wsShareFormLines()
	case wsProjectAddMember:
		return m.wsProjectAddMemberLines()
	case wsProjectResources:
		return m.wsProjectResourcesLines()
	case wsProjectResourceForm:
		return m.wsProjectResourceFormLines()
	case wsAgentNew:
		return m.wsAgentNewLines()
	case wsAgentForm:
		return m.wsAgentFormLines()
	case wsAgentConfirm:
		return m.wsAgentConfirmLines()
	case wsAgentBuilder:
		return m.wsAgentBuilderLines()
	case wsAgentDetail:
		return m.wsAgentDetailLines(width, height)
	case wsAgentEdit:
		return m.wsAgentEditLines()
	case wsAgentPickSkill:
		return m.wsAgentPickLines()
	case wsSquadForm:
		return m.sqFormLines()
	case wsSquadConfirm:
		return m.sqConfirmLines()
	case wsSquadAddMember:
		return m.sqAddMemberLines()
	case wsSquadRoleForm:
		return m.sqRoleFormLines()
	case wsSquadDetail:
		return m.wsSquadDetailLines(width, height)
	case wsRunDetail:
		return m.wsRunDetailLines(width, height)
	case wsCode, wsCodeForm, wsCodeConfirm, wsCodePicker:
		return m.codeBodyLines(width, height)
	case wsChatHistory, wsChatComposer, wsChatConfirm, wsChatDiscard:
		return m.wsChatLinesView(width, height)
	case wsChatPickAgent:
		return m.chatPickLines()
	case wsChatForm:
		return m.chatFormLines()
	case wsChatDelete:
		return m.chatDeleteLines()
	}
	return m.wsListLines(width, height)
}

func (m Model) wsListLines(width, height int) []string {
	m.ensureRunAggregates() // once per render, not per row copy (PRIV-306)
	if m.wsScreenErr() != nil && m.wsListCount() == 0 {
		return []string{fmt.Sprintf("%s unavailable — press r to retry.", wsScreenName(m.currentScreen))}
	}
	var rows []string
	switch m.currentScreen {
	case ScreenAgents:
		if len(m.wsAgents) == 0 {
			return []string{"No agents yet."}
		}
		for _, a := range m.wsFilteredAgents() {
			rows = append(rows, m.wsAgentRow(a, width))
		}
		if len(rows) == 0 {
			return []string{"No agents match.", "Press c to clear."}
		}
	case ScreenSquads:
		if len(m.wsSquads) == 0 {
			return []string{"No squads yet. Press n to create one."}
		}
		for _, s := range m.wsFilteredSquads() {
			rows = append(rows, m.wsSquadRow(s, width))
		}
		if len(rows) == 0 {
			return []string{"No squads match.", "Press c to clear."}
		}
	case ScreenRuns:
		if len(m.wsRuns) == 0 {
			return []string{"No runs yet."}
		}
		for _, r := range m.wsFilteredRuns() {
			rows = append(rows, m.wsRunRow(r, width))
		}
		if len(rows) == 0 {
			return []string{"No runs match.", "Press c to clear."}
		}
	case ScreenChat:
		if len(m.wsSessions) == 0 {
			return []string{"No chats yet."}
		}
		for _, s := range m.wsFilteredSessions() {
			rows = append(rows, m.wsSessionRow(s, width))
		}
		if len(rows) == 0 {
			return []string{"No chats match.", "Press c to clear."}
		}
	case ScreenAutopilots:
		if len(m.wsAutopilots) == 0 {
			return []string{"No autopilots yet. Press n to create one."}
		}
		for _, a := range m.wsFilteredAutopilots() {
			rows = append(rows, m.wsAutoRow(a, width))
		}
		if len(rows) == 0 {
			return []string{"No autopilots match.", "Press c to clear."}
		}
	case ScreenRuntimes:
		if len(m.wsRuntimes) == 0 {
			return []string{"No runtimes yet."}
		}
		for _, r := range m.wsFilteredRuntimes() {
			rows = append(rows, m.wsRuntimeRow(r, width))
		}
		if len(rows) == 0 {
			return []string{"No runtimes match.", "Press c to clear."}
		}
	case ScreenPins:
		for _, pn := range m.pinsFiltered() {
			rows = append(rows, m.pinRow(pn, width))
		}
		if len(rows) == 0 {
			return []string{"No pins yet. Press a to add one.", "Press f for feedback, w for what's new."}
		}
	case ScreenSkills:
		if len(m.wsSkills) == 0 {
			return []string{"No skills yet. Press n to create one."}
		}
		for _, s := range m.wsFilteredSkills() {
			rows = append(rows, m.wsSkillRow(s, width))
		}
		if len(rows) == 0 {
			return []string{"No skills match.", "Press c to clear."}
		}
	case ScreenDocs:
		return m.docListLines()
	case ScreenProjects:
		if len(m.wsProjects) == 0 {
			return []string{"No projects yet. Press n to create one."}
		}
		for _, p := range m.wsFilteredProjects() {
			rows = append(rows, m.wsProjectRow(p, width))
		}
		if len(rows) == 0 {
			return []string{"No projects match.", "Press c to clear."}
		}
	case ScreenMembers:
		switch m.wsTab {
		case 1:
			if len(m.wsInvitations) == 0 {
				return []string{"No invitations yet."}
			}
			for _, inv := range m.wsFilteredInvitations() {
				rows = append(rows, wsInvitationRow(inv, width))
			}
		case 2:
			if len(m.wsMyInvitations) == 0 {
				return []string{"No invitations for you."}
			}
			for _, inv := range m.wsFilteredMyInvitations() {
				rows = append(rows, wsInvitationRow(inv, width))
			}
		case 3:
			if len(m.wsShareLinks) == 0 {
				return []string{"No share links yet. Press n to create one."}
			}
			for _, l := range m.wsFilteredShareLinks() {
				rows = append(rows, wsShareLinkRow(l, width))
			}
		default:
			if len(m.wsMemList) == 0 {
				return []string{"No members yet. Press n to invite one."}
			}
			for _, mb := range m.wsFilteredMembers() {
				rows = append(rows, m.wsMemberRow(mb, width))
			}
		}
		if len(rows) == 0 {
			return []string{"No matches.", "Press c to clear."}
		}
	case ScreenWorkspaces:
		if len(m.wsWorkspaces) == 0 {
			return []string{"No workspaces yet."}
		}
		for _, w := range m.wsFilteredWorkspaces() {
			rows = append(rows, m.wsWorkspaceRow(w, width))
		}
		if len(rows) == 0 {
			return []string{"No workspaces match.", "Press c to clear."}
		}
		rows = append(rows, "enter/s: switch · e: edit · d: delete · l: leave")
	case ScreenApps:
		for _, e := range m.wsFilteredApps() {
			rows = append(rows, m.appRow(e, width))
		}
		if len(rows) == 0 {
			return []string{"No apps yet."}
		}
	}
	if height <= 0 {
		return nil
	}
	if m.wsOffset < 0 || m.wsOffset > len(rows) {
		m.wsOffset = 0
	}
	end := m.wsOffset + height
	if end > len(rows) {
		end = len(rows)
	}
	out := make([]string, 0, end-m.wsOffset)
	for i := m.wsOffset; i < end; i++ {
		if i == m.wsCursor {
			out = append(out, "> "+rows[i])
		} else {
			out = append(out, "  "+rows[i])
		}
	}
	return out
}

func (m Model) wsAgentRow(a api.Agent, width int) string {
	glyph := "○"
	if a.RuntimeAvailability == "online" {
		glyph = "●"
	}
	line := glyph + " " + a.Name
	if line == "" {
		line = a.ID
	}
	if st := a.StatusText(); st != "" {
		line += " · [" + st + "]"
	}
	var segs []string
	if a.RuntimeID != "" {
		segs = append(segs, a.RuntimeID)
	}
	if a.Model != "" {
		segs = append(segs, a.Model)
	}
	if len(segs) > 0 {
		line += " · " + strings.Join(segs, "/")
	}
	if act := m.wsLastActivity(a.ID); act != "" {
		line += " · " + act
	}
	if n := m.wsActiveRunsForAgent(a.ID); n > 0 {
		line += fmt.Sprintf(" · %d active runs", n)
	}
	if a.Archived() {
		line += " · ARCHIVED"
	}
	return truncateRunes(line, width-2)
}

func (m *Model) wsLastActivity(agentID string) string {
	m.ensureRunAggregates()
	return formatUpdated(m.wsLastByAgent[agentID])
}

func (m Model) wsSquadRow(s api.Squad, width int) string {
	line := s.Name
	if line == "" {
		line = s.ID
	}
	if s.LeaderID != "" {
		line += " · leader " + s.LeaderID
	}
	line += fmt.Sprintf(" · %d members", s.MemberCount)
	if n := m.wsActiveRunsForSquad(s.ID); n > 0 {
		line += fmt.Sprintf(" · %d active runs", n)
	}
	return truncateRunes(line, width-2)
}

func (m *Model) wsActiveRunsForSquad(squadID string) int {
	m.ensureRunAggregates()
	return m.wsActiveBySquad[squadID]
}

func (m Model) wsRunRow(r api.Run, width int) string {
	issue := r.IssueIdentifier
	if issue == "" {
		issue = r.IssueID
	}
	glyph := "●"
	switch r.Status {
	case "running", "queued":
		glyph = "▶"
		if m.animationsOn() && width >= 40 {
			if m.pulse {
				glyph = "●"
			} else {
				glyph = "○"
			}
		}
	case "failed":
		glyph = "✗"
	case "completed", "done":
		glyph = "✓"
	}
	line := glyph + " " + r.ID
	if issue != "" {
		line += " · " + issue
	}
	if r.AgentID != "" {
		line += " · " + r.AgentID
	}
	if r.Status != "" {
		line += " · [" + r.Status + "]"
	}
	if start := runStart(r); start != "" {
		line += " · " + formatUpdated(start)
	}
	if dur := runDuration(r); dur != "" {
		line += " · " + dur
	}
	return truncateRunes(line, width-2)
}

func runStart(r api.Run) string {
	if r.StartedAt != nil {
		return *r.StartedAt
	}
	return r.CreatedAt
}

func runDuration(r api.Run) string {
	if r.StartedAt == nil || r.CompletedAt == nil {
		return ""
	}
	s, e := parseTime(*r.StartedAt), parseTime(*r.CompletedAt)
	if s.IsZero() || e.IsZero() || e.Before(s) {
		return ""
	}
	d := e.Sub(s).Round(time.Second)
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	return fmt.Sprintf("%dm%ds", int(d.Minutes()), int(d.Seconds())%60)
}

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

func (m Model) wsSessionRow(s api.ChatSession, width int) string {
	title := s.Title
	if title == "" {
		title = s.ID
	}
	line := title
	if s.Pinned {
		line = "★ " + line
	}
	if s.Status == "archived" {
		line += " (archived)"
	}
	if s.LastMessage != nil && s.LastMessage.Content != "" {
		line += " · " + strings.ReplaceAll(s.LastMessage.Content, "\n", " ")
	}
	if s.HasUnread || s.UnreadCount > 0 {
		line += fmt.Sprintf(" · %d unread", s.UnreadCount)
	}
	if s.UpdatedAt != "" {
		line += " · " + formatUpdated(s.UpdatedAt)
	}
	return truncateRunes(line, width-2)
}

func (m Model) wsSquadDetailLines(width, height int) []string {
	s := m.wsSquad
	lines := []string{}
	name := s.Name
	if name == "" {
		name = s.ID
	}
	lines = append(lines, truncateRunes(name, width))
	if s.Description != "" {
		lines = append(lines, wrapText(s.Description, width)...)
	}
	if s.LeaderID != "" {
		lines = append(lines, truncateRunes("leader: "+s.LeaderID, width))
	}
	tab := "Members"
	switch m.wsTab {
	case 1:
		tab = "Runs"
	case 2:
		tab = "Activity"
	}
	lines = append(lines, "— "+tab+" (a to switch) —")
	if m.wsTab == 2 {
		if len(m.sqActivity) == 0 {
			return append(lines, "No activity yet.")
		}
		for _, a := range m.sqActivity {
			line := activityHead(a)
			if txt := a.Text(); txt != "" {
				line += " — " + txt
			}
			lines = append(lines, truncateRunes(line, width))
		}
		return lines
	}
	avail := height - len(lines)
	if avail <= 0 {
		return lines[:min(height, len(lines))]
	}
	if m.wsTab == 0 {
		if len(m.wsMembers) == 0 {
			return append(lines, "No members yet.")
		}
		end := min(len(m.wsMembers), m.wsOffset+avail)
		for i := m.wsOffset; i < end; i++ {
			mb := m.wsMembers[i]
			row := mb.MemberID
			if a := m.wsAgentByID(mb.MemberID); a != nil {
				row = a.Name
				if st := a.StatusText(); st != "" {
					row += " · [" + st + "]"
				}
			}
			if mb.Role != "" {
				row += " · " + mb.Role
			}
			if mb.MemberID == s.LeaderID {
				row += " · [leader]"
			}
			prefix := "  "
			if i == m.wsCursor {
				prefix = "> "
			}
			lines = append(lines, truncateRunes(prefix+row, width))
		}
		lines = append(lines, "  + add member · r role · x remove · e edit · d delete · L leader · H handoff · E export · i import")
		return lines
	}
	runs := m.wsSquadRuns()
	if len(runs) == 0 {
		return append(lines, "No runs yet.")
	}
	end := min(len(runs), m.wsOffset+avail)
	for i := m.wsOffset; i < end; i++ {
		prefix := "  "
		if i == m.wsCursor {
			prefix = "> "
		}
		lines = append(lines, truncateRunes(prefix+m.wsRunRow(runs[i], width), width))
	}
	return lines
}

func (m Model) wsAgentByID(id string) *api.Agent {
	for i := range m.wsAgents {
		if m.wsAgents[i].ID == id {
			return &m.wsAgents[i]
		}
	}
	return nil
}

func (m Model) wsRunDetailLines(width, height int) []string {
	r := m.wsRun
	lines := []string{}
	head := r.ID
	if r.Status != "" {
		head += " · [" + r.Status + "]"
	}
	lines = append(lines, truncateRunes(head, width))
	meta := []struct{ k, v string }{
		{"issue", firstNonEmpty(r.IssueIdentifier, r.IssueID)},
		{"agent", r.AgentID}, {"start", formatUpdated(runStart(r))},
		{"end", strPtrVal(r.CompletedAt)}, {"duration", runDuration(r)},
	}
	for _, kv := range meta {
		if kv.v != "" {
			lines = append(lines, truncateRunes(kv.k+": "+kv.v, width))
		}
	}
	if r.Status == "failed" && r.FailureReason != "" {
		lines = append(lines, truncateRunes("error: "+r.FailureReason, width))
	} else if r.Status == "failed" && r.Error != nil && *r.Error != "" {
		lines = append(lines, truncateRunes("error: "+*r.Error, width))
	}
	if el := runLiveElapsed(r, m.wsRunTickAt); el != "" {
		lines = append(lines, "elapsed: "+el+" (live)")
	}
	if r.IssueID != "" {
		lines = append(lines, "c cancel · R rerun")
	}
	lines = append(lines, "— log —")
	avail := height - len(lines)
	if avail <= 0 {
		return lines[:min(height, len(lines))]
	}
	start := m.wsScroll
	if start > len(m.wsRunMsgs) {
		start = len(m.wsRunMsgs)
	}
	end := min(len(m.wsRunMsgs), start+avail)
	for _, msg := range m.wsRunMsgs[start:end] {
		line := msg.Content
		if line == "" {
			line = msg.Output
		}
		if msg.Type != "" {
			line = "[" + msg.Type + "] " + line
		}
		lines = append(lines, truncateRunes(line, width))
	}
	return lines
}

func strPtrVal(p *string) string {
	if p == nil {
		return ""
	}
	return formatUpdated(*p)
}
func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

func (m Model) wsChatLines(width int) []string {
	if ctx := m.chatContextLine(); ctx != "" {
		return append([]string{ctx}, m.wsChatMessageLines(width)...)
	}
	return m.wsChatMessageLines(width)
}

func (m Model) wsChatMessageLines(width int) []string {
	if len(m.wsMessages) == 0 {
		return []string{"No messages yet. Press c to write the first one."}
	}
	var out []string
	lastIdx := -1
	for i := range m.wsMessages {
		if m.wsMessages[i].Role == "assistant" {
			lastIdx = i
		}
	}
	for idx, msg := range m.wsMessages {
		head := msg.Role
		if msg.CreatedAt != "" {
			if head != "" {
				head += " · "
			}
			head += formatUpdated(msg.CreatedAt)
		}
		if head != "" {
			out = append(out, truncateRunes(head, width))
		}
		out = append(out, wrapText(msg.Content, width)...)
		// PRIV-228: quick actions only on the latest assistant turn,
		// numbered for 1-9 picking in wsChatHistory.
		if msg.Role == "assistant" && idx == lastIdx && len(msg.QuickActions) > 0 {
			out = append(out, "Quick actions:")
			for i, a := range msg.QuickActions {
				if i > 8 {
					break
				}
				label := a.Label
				if label == "" {
					label = a.Prompt
				}
				out = append(out, truncateRunes(fmt.Sprintf("  %d. %s", i+1, label), width))
			}
		}
	}
	return out
}

func (m Model) wsChatLinesView(width, height int) []string {
	if width >= 120 { // spec §2.1: two columns only at wide+
		leftW := min(36, width/3)
		if width >= 200 {
			leftW = min(44, width/3)
		}
		rightW := width - leftW - 1
		if leftW < 10 {
			leftW = 10
		}
		if rightW < 10 {
			rightW = 10
		}
		left := m.wsChatThreadPanel(leftW, height)
		right := m.wsChatHistoryPanel(rightW, height)
		rows := max(len(left), len(right))
		out := make([]string, 0, rows)
		for i := 0; i < rows; i++ {
			l, r := "", ""
			if i < len(left) {
				l = left[i]
			}
			if i < len(right) {
				r = right[i]
			}
			out = append(out, truncateRunes(l, leftW)+" "+r)
		}
		return out
	}
	return m.wsChatHistoryPanel(width, height)
}

func (m Model) wsChatThreadPanel(width, height int) []string {
	if len(m.wsSessions) == 0 {
		return []string{"No chats yet."}
	}
	var out []string
	for i, s := range m.wsFilteredSessions() {
		row := m.wsSessionRow(s, width)
		if s.ID == m.wsChatID || (m.wsChatID == "" && i == m.wsCursor) {
			out = append(out, "> "+row)
		} else {
			out = append(out, "  "+row)
		}
	}
	if height > 0 && len(out) > height {
		out = out[:height]
	}
	return out
}

func (m Model) wsChatHistoryPanel(width, height int) []string {
	lines := m.wsChatLines(width)
	start := m.wsScroll
	if start > len(lines) {
		start = max(0, len(lines)-height)
	}
	end := start + height
	if end > len(lines) {
		end = len(lines)
	}
	if m.wsMode == wsChatConfirm {
		return append(lines[start:end], "Send and start a run? y/n")
	}
	if m.wsMode == wsChatRestartConfirm {
		return append(lines[start:end], "Restart session (new chat, same agent)? y/n")
	}
	if m.wsMode == wsChatDiscard {
		return append(lines[start:end], "Discard draft? y/n")
	}
	if m.anim.kind == animChat && end > start {
		hidden := animFrames(animChat) - m.anim.frame
		vis := lines[start : end-hidden]
		out := make([]string, 0, end-start)
		for i := 0; i < hidden; i++ {
			out = append(out, "")
		}
		return append(out, vis...)
	}
	return lines[start:end]
}

func (m Model) wsFooter(width int) string {
	switch m.wsMode {
	case wsSkillDetail:
		return "↑/↓ scroll · e edit · d delete · v versions · u refresh · esc back · ? help · q"
	case wsChatComposer:
		if m.wsSending {
			return "Sending…"
		}
		if m.wsSendErr != nil {
			return "! " + m.wsSendErr.Error()
		}
		if width < 40 {
			return "Ctrl+S send · Esc cancel"
		}
		return composerFooterText()
	case wsChatConfirm:
		return "y send and start run · n cancel"
	case wsChatRestartConfirm:
		return "Restart session (new chat, same agent)? y/n"
	case wsChatDiscard:
		return "Discard draft? y/n"
	case wsChatPickAgent, wsChatForm, wsChatDelete:
		return m.chatFooter(width)
	case wsChatHistory:
		if m.wsSending {
			return "Sending…"
		}
		if m.wsChatErr != nil {
			return "! " + m.wsChatErr.Error()
		}
		if width < 40 {
			return "c write · 1-9 · g · v · n · ? help"
		}
		return "↑/↓ scroll · c write · 1-9 quick · g refresh · v voice · n restart · q quote · p project · ? help"
	case wsAutoDetail:
		return "↑/↓ j/k move · Enter open run · e edit · d delete · w webhook · s schedule · p pause/resume · T run now · v deliveries · u subscribers · r refresh · Esc back · ? help · q quit"
	case wsAutoForm:
		return "tab switch · E mode · S status · ctrl+s save · esc back"
	case wsAutoConfirm:
		return "y confirm · n/esc cancel"
	case wsAutoWebhook:
		return "enter create · esc cancel"
	case wsAutoSchedule:
		return "tab switch · enter create · esc cancel"
	case wsAutoRun:
		return "esc back · ? help · q quit"
	case wsAutoTemplates:
		return "↑/↓ move · Enter apply template · esc back"
	case wsAutoDeliveries:
		return "↑/↓ scroll · esc back"
	case wsAutoSubscribers:
		return "enter/ctrl+s save · esc back"

	case wsCode:
		return "↑/↓ move · Enter/Space toggle · g connect GitHub · n connect VCS · r refresh · Esc back · ? help · q quit"
	case wsCodeForm:
		return "Tab switch · Ctrl+S save · Esc cancel"
	case wsCodeConfirm:
		return "y confirm · n cancel"
	case wsCodePicker:
		return "↑/↓ move · Enter toggle · Ctrl+S save · Esc cancel"

	case wsMemberDetail:
		return "e role · p projects · d remove · l leave · r refresh · Esc back · ? help · q quit"
	case wsMemberForm:
		return "R cycle role · ctrl+s send · esc back"
	case wsMemberRole:
		return "R cycle role · ctrl+s save · esc back"
	case wsMemberProjects:
		return "↑/↓ move · space toggle · enter save · esc back"
	case wsMemberConfirm:
		return "y confirm · n/esc cancel"
	case wsMyInvDetail:
		if m.memInvMine {
			return "a accept · x decline · r refresh · esc back · ? help · q quit"
		}
		return "x revoke · r refresh · esc back · ? help · q quit"
	case wsShareForm:
		return "R cycle role · ctrl+s create · esc back"

	case wsPinsForm:
		return "Tab field · Enter create · Esc back"
	case wsFeedback:
		return "Tab kind · Ctrl+Enter send · Esc back"
	case wsWhatsNew:
		return "s / Enter mark seen · Esc back"
	case wsAgentDetail, wsSquadDetail, wsRunDetail:
		if m.wsDetailLoading {
			return "Loading…"
		}
		if width < 40 {
			if m.wsMode == wsRunDetail {
				return "↑/↓ scroll · r refresh · Esc back · ? help · q quit"
			}
			return "a tab · r refresh · Esc back · ? help · q quit"
		}
		if m.wsMode == wsRunDetail {
			return "↑/↓ j/k scroll · c cancel · R rerun · r refresh · Esc back · ? help · q quit"
		}
		return "↑/↓ j/k move · Enter open · a switch tab · r refresh · Esc/b back · ? help · q quit"
	default:
		if m.wsRefreshing {
			return "Refreshing… · " + m.wsListFooter(width)
		}
		if width < 40 {
			return "? help · q quit"
		}
		return m.wsListFooter(width)
	}
}

func (m Model) wsListFooter(width int) string {
	switch m.currentScreen {
	case ScreenAgents, ScreenSquads, ScreenRuns:
		verb := "move"
		if railWidth(width) > 0 {
			verb = "rail screens"
		}
		if m.currentScreen == ScreenSquads {
			return "↑/↓ j/k " + verb + " · Enter open · / search · r refresh · ? help · q"
		}
		return "↑/↓ j/k " + verb + " · Enter open · f filter · / search · r refresh · ? help · q"
	case ScreenChat:
		return m.chatFooter(width)
	case ScreenPins:
		return "↑/↓ j/k move · a add · d delete · J/K reorder · f feedback · w what's new · r refresh · ? help · q"
	case ScreenAutopilots:
		return "↑/↓ j/k move · Enter open · n new · e edit · d delete · f filter · / search · r refresh · ? help · q"
	case ScreenMembers:
		return "↑/↓ j/k move · a tab (" + m.wsMemTabName() + ") · Enter open · n new · d remove/revoke · / search · r refresh · ? help · q"
	case ScreenSkills:
		return "↑/↓ j/k move · Enter open · n new · i import · / search · r refresh · ? help · q"
	}
	return placeholderFooterText()
}

func (m Model) wsFilterOverlayLines(width int) []string {
	vals := m.wsFilterValues()
	lines := []string{"Filter by status:"}
	for i, v := range vals {
		label := "  " + v
		if v == "" {
			label = "  (all)"
		}
		if i == m.filterCursor {
			label = "> " + label[2:]
		}
		if v == m.wsStatusFilter {
			label += " *"
		}
		lines = append(lines, truncateRunes(label, width))
	}
	return lines
}

func (m Model) wsSkillRow(s api.SkillSummary, width int) string {
	line := s.Name
	if line == "" {
		line = s.ID
	}
	if s.Description != "" {
		line += " · " + s.Description
	}
	if width >= 100 && s.UpdatedAt != "" {
		line += " · " + formatUpdated(s.UpdatedAt)
	}
	return line
}

func (m Model) wsProjectRow(p api.Project, width int) string {
	line := p.Title
	if line == "" {
		line = p.ID
	}
	line += fmt.Sprintf(" · [%s]", p.Status)
	if p.Archived() {
		line += " · ARCHIVED"
	}
	line += fmt.Sprintf(" · %d issues", p.IssueCount)
	if width >= 100 && p.UpdatedAt != "" {
		line += " · " + formatUpdated(p.UpdatedAt)
	}
	return line
}

func (m Model) wsFilteredMyIssues() []api.Issue {
	var out []api.Issue
	for _, iss := range m.wsMyIssues {
		if m.wsSearch != "" {
			q := strings.ToLower(m.wsSearch)
			if !strings.Contains(strings.ToLower(iss.Title), q) && !strings.Contains(strings.ToLower(iss.Identifier), q) && !strings.Contains(strings.ToLower(iss.Status), q) {
				continue
			}
		}
		out = append(out, iss)
	}
	return out
}

func (m Model) wsFilteredInbox() []api.InboxItem {
	var out []api.InboxItem
	for _, it := range m.wsInbox {
		if m.wsSearch != "" {
			q := strings.ToLower(m.wsSearch)
			body := ""
			if it.Body != nil {
				body = *it.Body
			}
			if !strings.Contains(strings.ToLower(it.Title), q) && !strings.Contains(strings.ToLower(body), q) && !strings.Contains(strings.ToLower(it.Type), q) {
				continue
			}
		}
		out = append(out, it)
	}
	return out
}
