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
type ProjectsFunc func(ctx context.Context) ([]api.Project, error)
type RuntimesFunc func(ctx context.Context) ([]api.Runtime, error)
type AutopilotsFunc func(ctx context.Context) ([]api.Autopilot, error)
type MyIssuesFunc func(ctx context.Context) ([]api.Issue, error)
type InboxFunc func(ctx context.Context) ([]api.InboxItem, error)
type MembersFunc func(ctx context.Context) ([]api.Member, error)
type SkillsFunc func(ctx context.Context) ([]api.Skill, error)
type UsageFunc func(ctx context.Context) ([]api.UsageDaily, error)
type BillingFunc func(ctx context.Context) (api.BillingBalance, error)
type CreateAgentFunc func(ctx context.Context, name, runtimeID string) (api.Agent, error)
type UpdateAgentFunc func(ctx context.Context, id, name string) (api.Agent, error)
type DeleteAgentFunc func(ctx context.Context, id string) error
type CreateSquadFunc func(ctx context.Context, name, leaderID string) (api.Squad, error)
type UpdateSquadFunc func(ctx context.Context, id, name string) (api.Squad, error)
type DeleteSquadFunc func(ctx context.Context, id string) error
type CreateAutopilotFunc func(ctx context.Context, title, assigneeID string) (api.Autopilot, error)
type UpdateAutopilotFunc func(ctx context.Context, id, title string) (api.Autopilot, error)
type DeleteAutopilotFunc func(ctx context.Context, id string) error
type RunMessagesFunc func(ctx context.Context, runID string) ([]api.RunMessage, error)
type ChatSessionsFunc func(ctx context.Context) ([]api.ChatSession, error)
type ChatMessagesFunc func(ctx context.Context, sessionID string) ([]api.ChatMessage, error)
type SendChatFunc func(ctx context.Context, sessionID, body string) error
type GetProjectFunc func(ctx context.Context, id string) (api.Project, error)
type CreateProjectFunc func(ctx context.Context, title string) (api.Project, error)
type UpdateProjectFunc func(ctx context.Context, id, title string) (api.Project, error)
type DeleteProjectFunc func(ctx context.Context, id string) error
type UpdateRuntimeFunc func(ctx context.Context, id, customName string) (api.Runtime, error)
type DeleteRuntimeFunc func(ctx context.Context, id string) error

type wsMode int

const (
	wsList wsMode = iota
	wsAgentDetail
	wsSquadDetail
	wsRunDetail
	wsProjectDetail
	wsRuntimeDetail
	wsChatHistory
	wsChatComposer
	wsChatConfirm
	wsChatDiscard
	wsCreate
	wsEdit
	wsDeleteConfirm
)

type wsLoadedMsg struct {
	screen     ScreenID
	agents     []api.Agent
	squads     []api.Squad
	runs       []api.Run
	sessions   []api.ChatSession
	projects   []api.Project
	runtimes   []api.Runtime
	autopilots []api.Autopilot
	myIssues   []api.Issue
	inbox      []api.InboxItem
	members    []api.Member
	skills     []api.Skill
	usage      []api.UsageDaily
	billing    api.BillingBalance
	err        error
}

type wsDetailLoadedMsg struct {
	kind     string // agent, squad, run, chat
	id       string
	agent    api.Agent
	agents   []api.Agent
	squad    api.Squad
	members  []api.SquadMember
	runs     []api.Run
	run      api.Run
	project  api.Project
	msgs     []api.RunMessage
	messages []api.ChatMessage
	err      error
}

type wsChatSentMsg struct{ err error }

func isWorkspaceScreen(id ScreenID) bool {
	switch id {
	case ScreenMyIssues, ScreenInbox, ScreenAgents, ScreenSquads, ScreenRuns, ScreenChat, ScreenProjects, ScreenRuntimes, ScreenAutopilots, ScreenMembers, ScreenSkills, ScreenUsage, ScreenBilling:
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
	case ScreenRuntimes:
		return "runtimes"
	case ScreenAutopilots:
		return "autopilots"
	case ScreenMembers:
		return "members"
	case ScreenSkills:
		return "skills"
	case ScreenUsage:
		return "usage"
	case ScreenBilling:
		return "billing"
	}
	return string(id)
}

// NewModelWithWorkspace is NewModelWithWrite plus the M6 fetch funcs.
func NewModelWithWorkspace(fetch FetchFunc, detail DetailFetchFunc, post PostCommentFunc, create CreateIssueFunc, update UpdateIssueFunc, assignees AssigneesFunc, agents AgentsFunc, agentRuns AgentRunsFunc, squads SquadsFunc, members SquadMembersFunc, runs RunsFunc, runMsgs RunMessagesFunc, sessions ChatSessionsFunc, messages ChatMessagesFunc, send SendChatFunc, projects ProjectsFunc, runtimes RuntimesFunc, autopilots AutopilotsFunc, createAgent CreateAgentFunc, updateAgent UpdateAgentFunc, deleteAgent DeleteAgentFunc, createSquad CreateSquadFunc, updateSquad UpdateSquadFunc, deleteSquad DeleteSquadFunc, createAuto CreateAutopilotFunc, updateAuto UpdateAutopilotFunc, deleteAuto DeleteAutopilotFunc, myIssues MyIssuesFunc, inbox InboxFunc, host string) Model {
	st, dumb := defaultStyles()
	m := newModelWithWrite(fetch, detail, post, create, update, assignees, host, st, dumb)
	m.wsAgentsFn, m.wsAgentRunsFn, m.wsSquadsFn, m.wsMembersFn, m.wsRunsFn, m.wsRunMsgsFn, m.wsSessionsFn, m.wsMessagesFn, m.wsSendFn = agents, agentRuns, squads, members, runs, runMsgs, sessions, messages, send
	m.wsProjectsFn, m.wsRuntimesFn, m.wsAutopilotsFn = projects, runtimes, autopilots
	m.wsCreateAgentFn, m.wsUpdateAgentFn, m.wsDeleteAgentFn = createAgent, updateAgent, deleteAgent
	m.wsCreateSquadFn, m.wsUpdateSquadFn, m.wsDeleteSquadFn = createSquad, updateSquad, deleteSquad
	m.wsCreateAutoFn, m.wsUpdateAutoFn, m.wsDeleteAutoFn = createAuto, updateAuto, deleteAuto
	m.wsMyIssuesFn, m.wsInboxFn = myIssues, inbox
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
			}
		case ScreenRuns:
			msg.runs, msg.err = callRuns(runs)
		case ScreenChat:
			msg.sessions, msg.err = callSessions(sessions)
		case ScreenProjects:
			msg.projects, msg.err = callProjects(m.wsProjectsFn)
		case ScreenRuntimes:
			msg.runtimes, msg.err = callRuntimes(m.wsRuntimesFn)
		case ScreenAutopilots:
			msg.autopilots, msg.err = callAutopilots(m.wsAutopilotsFn)
		case ScreenMyIssues:
			msg.myIssues, msg.err = callMyIssues(m.wsMyIssuesFn)
		case ScreenInbox:
			msg.inbox, msg.err = callInbox(m.wsInboxFn)
		case ScreenMembers:
			msg.members, msg.err = callMembers(m.wsWorkspaceMembersFn)
		case ScreenSkills:
			msg.skills, msg.err = callSkills(m.wsSkillsFn)
		case ScreenUsage:
			msg.usage, msg.err = callUsage(m.wsUsageFn)
		case ScreenBilling:
			msg.billing, msg.err = callBilling(m.wsBillingFn)
		}
		return msg
	}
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
func callRuntimes(f RuntimesFunc) ([]api.Runtime, error) {
	if f == nil {
		return nil, fmt.Errorf("no runtimes function")
	}
	return f(context.Background())
}
func callAutopilots(f AutopilotsFunc) ([]api.Autopilot, error) {
	if f == nil {
		return nil, fmt.Errorf("no autopilots function")
	}
	return f(context.Background())
}
func callMyIssues(f MyIssuesFunc) ([]api.Issue, error) {
	if f == nil {
		return nil, fmt.Errorf("no my-issues function")
	}
	return f(context.Background())
}
func callInbox(f InboxFunc) ([]api.InboxItem, error) {
	if f == nil {
		return nil, fmt.Errorf("no inbox function")
	}
	return f(context.Background())
}
func callBilling(f BillingFunc) (api.BillingBalance, error) {
	if f == nil {
		return api.BillingBalance{}, fmt.Errorf("no billing function")
	}
	return f(context.Background())
}
func callMembers(f MembersFunc) ([]api.Member, error) {
	if f == nil {
		return nil, fmt.Errorf("no members function")
	}
	return f(context.Background())
}
func callSkills(f SkillsFunc) ([]api.Skill, error) {
	if f == nil {
		return nil, fmt.Errorf("no skills function")
	}
	return f(context.Background())
}
func callUsage(f UsageFunc) ([]api.UsageDaily, error) {
	if f == nil {
		return nil, fmt.Errorf("no usage function")
	}
	return f(context.Background())
}
func callSessions(f ChatSessionsFunc) ([]api.ChatSession, error) {
	if f == nil {
		return nil, fmt.Errorf("no chat sessions function")
	}
	return f(context.Background())
}

// wsEnter resets to the list and fetches once per screen.
func (m Model) wsEnterScreen() (Model, tea.Cmd) {
	m.wsMode, m.wsTab, m.wsScroll = wsList, 0, 0
	m.wsDetailLoading = false
	if m.wsListScreen == m.currentScreen && m.wsFetched {
		return m, nil
	}
	m.wsLoading, m.wsRefreshing, m.wsListScreen = true, false, m.currentScreen
	return m, m.wsListCmd(m.currentScreen)
}

func (m Model) applyWSLoaded(msg wsLoadedMsg) (Model, tea.Cmd) {
	m.wsLoading, m.wsRefreshing = false, false
	first := !m.wsFetched
	if msg.err != nil {
		m.wsErr = msg.err
		return m, nil
	}
	m.wsFetched = true
	switch msg.screen {
	case ScreenAgents:
		m.wsAgents, m.wsRuns = msg.agents, msg.runs
	case ScreenSquads:
		m.wsSquads, m.wsRuns = msg.squads, msg.runs
	case ScreenRuns:
		m.wsRuns = msg.runs
	case ScreenChat:
		m.wsSessions = msg.sessions
	case ScreenProjects:
		m.wsProjects = msg.projects
	case ScreenRuntimes:
		m.wsRuntimes = msg.runtimes
	case ScreenAutopilots:
		m.wsAutopilots = msg.autopilots
	case ScreenMyIssues:
		m.wsMyIssues = msg.myIssues
	case ScreenInbox:
		m.wsInbox = msg.inbox
	case ScreenMembers:
		m.wsWorkspaceMembers = msg.members
	case ScreenSkills:
		m.wsSkills = msg.skills
	case ScreenUsage:
		m.wsUsage = msg.usage
	case ScreenBilling:
		m.wsBilling = msg.billing
	}
	m.wsErr = nil
	if first {
		m.wsCursor, m.wsOffset = 0, 0
	}
	return m, nil
}

func (m Model) wsRefresh() (Model, tea.Cmd) {
	if m.wsLoading || m.wsRefreshing {
		return m, nil
	}
	switch m.wsMode {
	case wsAgentDetail:
		m.wsDetailLoading, m.wsNotice = true, ""
		tab := m.wsTab
		m2, cmd := m.wsOpenAgent(m.wsDetailID)
		m2.wsTab = tab
		return m2, cmd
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
	default:
		m.wsRefreshing, m.wsNotice = true, ""
		return m, m.wsListCmd(m.currentScreen)
	}
}

func (m Model) wsOpenAgent(id string) (Model, tea.Cmd) {
	m.wsMode, m.wsDetailID, m.wsTab, m.wsCursor, m.wsScroll, m.wsDetailLoading = wsAgentDetail, id, 0, 0, 0, true
	agents, agentRuns := m.wsAgentsFn, m.wsAgentRunsFn
	return m, func() tea.Msg {
		var msg wsDetailLoadedMsg
		msg.kind, msg.id = "agent", id
		if agents != nil {
			msg.agents, msg.err = agents(context.Background())
			for _, a := range msg.agents {
				if a.ID == id {
					msg.agent = a
				}
			}
		}
		if msg.err == nil && agentRuns != nil {
			msg.runs, msg.err = agentRuns(context.Background(), id)
		}
		if msg.err == nil && msg.agent.ID == "" {
			msg.err = fmt.Errorf("agent not found")
		}
		return msg
	}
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
		if msg.err == nil && msg.squad.ID == "" {
			msg.err = fmt.Errorf("squad not found")
		}
		return msg
	}
}

func (m Model) wsOpenRun(id string) (Model, tea.Cmd) {
	m.wsMode, m.wsRunID, m.wsCursor, m.wsScroll, m.wsDetailLoading = wsRunDetail, id, 0, 0, true
	runs, runMsgs := m.wsRunsFn, m.wsRunMsgsFn
	return m, func() tea.Msg {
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
	}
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
		if len(msg.agents) > 0 {
			m.wsAgents = msg.agents
		}
	case "run":
		m.wsRun, m.wsRunMsgs = msg.run, msg.msgs
	case "project":
		m.wsProjectDetail = msg.project
	case "chat":
		if msg.messages == nil {
			msg.messages = []api.ChatMessage{}
		}
		m.wsMessages = msg.messages
		if m.wsWasAtBottom {
			m.wsScroll = max(0, len(m.wsChatLines(m.width))-m.wsChatAvail())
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

func (m Model) wsFilteredProjects() []api.Project {
	var out []api.Project
	for _, pr := range m.wsProjects {
		if m.wsSearch != "" && !strings.Contains(strings.ToLower(pr.Title), strings.ToLower(m.wsSearch)) {
			continue
		}
		out = append(out, pr)
	}
	return out
}
func (m Model) wsFilteredRuntimes() []api.Runtime {
	var out []api.Runtime
	for _, rt := range m.wsRuntimes {
		if m.wsSearch != "" && !strings.Contains(strings.ToLower(rt.DisplayName()), strings.ToLower(m.wsSearch)) {
			continue
		}
		out = append(out, rt)
	}
	return out
}
func (m Model) wsFilteredAutopilots() []api.Autopilot {
	var out []api.Autopilot
	for _, ap := range m.wsAutopilots {
		if m.wsSearch != "" && !strings.Contains(strings.ToLower(ap.Title), strings.ToLower(m.wsSearch)) {
			continue
		}
		out = append(out, ap)
	}
	return out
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

func (m Model) wsFilteredMembers() []api.Member {
	var out []api.Member
	for _, mb := range m.wsWorkspaceMembers {
		if m.wsSearch != "" && !strings.Contains(strings.ToLower(mb.Name), strings.ToLower(m.wsSearch)) && !strings.Contains(strings.ToLower(mb.Email), strings.ToLower(m.wsSearch)) && !strings.Contains(strings.ToLower(mb.Role), strings.ToLower(m.wsSearch)) {
			continue
		}
		out = append(out, mb)
	}
	return out
}

func (m Model) wsFilteredSkills() []api.Skill {
	var out []api.Skill
	for _, sk := range m.wsSkills {
		if m.wsSearch != "" && !strings.Contains(strings.ToLower(sk.Name), strings.ToLower(m.wsSearch)) && !strings.Contains(strings.ToLower(sk.Description), strings.ToLower(m.wsSearch)) {
			continue
		}
		out = append(out, sk)
	}
	return out
}

func (m Model) wsFilteredUsage() []api.UsageDaily {
	var out []api.UsageDaily
	for _, u := range m.wsUsage {
		if m.wsSearch != "" && !strings.Contains(strings.ToLower(u.Provider), strings.ToLower(m.wsSearch)) && !strings.Contains(strings.ToLower(u.Model), strings.ToLower(m.wsSearch)) && !strings.Contains(strings.ToLower(u.Date), strings.ToLower(m.wsSearch)) {
			continue
		}
		out = append(out, u)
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
	case ScreenProjects:
		return len(m.wsFilteredProjects())
	case ScreenRuntimes:
		return len(m.wsFilteredRuntimes())
	case ScreenAutopilots:
		return len(m.wsFilteredAutopilots())
	case ScreenChat:
		return len(m.wsFilteredSessions())
	case ScreenMyIssues:
		return len(m.wsFilteredMyIssues())
	case ScreenInbox:
		return len(m.wsFilteredInbox())
	case ScreenMembers:
		return len(m.wsFilteredMembers())
	case ScreenSkills:
		return len(m.wsFilteredSkills())
	case ScreenUsage:
		return len(m.wsFilteredUsage())
	}
	return 0
}

func (m Model) wsDetailCount() int {
	switch m.wsMode {
	case wsAgentDetail:
		return len(m.wsAgentRuns)
	case wsSquadDetail:
		if m.wsTab == 0 {
			return len(m.wsMembers)
		}
		return len(m.wsSquadRuns())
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
	}
	return []string{""}
}

func (m Model) wsBack() (Model, tea.Cmd) {
	switch m.wsMode {
	case wsAgentDetail, wsSquadDetail, wsRunDetail:
		m.wsMode, m.wsTab, m.wsScroll = wsList, 0, 0
		m.wsCursor, m.wsOffset = m.wsSavedCursor, m.wsSavedOffset
		m.wsDetailErr = nil
		return m, nil
	case wsChatHistory:
		m.wsMode = wsList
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
	case wsChatDiscard:
		m.wsMode = wsChatComposer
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
			m.wsComposer, cmd = m.wsComposer.Update(toTeaKey(msg))
			return m, cmd
		}
	}
	if m2, cmd, ok := m.handleWSWriteKey(msg); ok {
		return m2, cmd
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
	switch {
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
		if m.currentScreen == ScreenAgents || m.currentScreen == ScreenRuns {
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
	case m.wsMode == wsList && wsWritable(m.currentScreen) && key == "n":
		return m.wsStartCreate()
	case m.wsMode == wsList && wsWritable(m.currentScreen) && key == "e":
		return m.wsStartEdit()
	case m.wsMode == wsList && wsWritable(m.currentScreen) && key == "d":
		return m.wsStartDelete()
	case matches(Keys.Enter, key):
		return m.wsEnter()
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
		if m.wsMode == wsAgentDetail || m.wsMode == wsSquadDetail {
			m.wsTab, m.wsCursor, m.wsScroll = 1-m.wsTab, 0, 0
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
				return m.wsOpenProject(f[m.wsCursor].ID)
			}
		case ScreenRuntimes:
			if f := m.wsFilteredRuntimes(); len(f) > 0 && m.wsCursor < len(f) {
				return m.wsOpenRuntime(f[m.wsCursor])
			}
		}
	case wsAgentDetail:
		if m.wsCursor < len(m.wsAgentRuns) {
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
		} else if runs := m.wsSquadRuns(); m.wsCursor < len(runs) {
			return m.wsOpenRun(runs[m.wsCursor].ID)
		}
	case wsRunDetail:
		if m.wsRun.IssueID != "" {
			return m.openDetail(api.Issue{ID: m.wsRun.IssueID, Identifier: m.wsRun.IssueIdentifier})
		}
	}
	return m, nil
}

func (m Model) wsOpenProject(id string) (Model, tea.Cmd) {
	m.wsMode, m.wsDetailID, m.wsDetailLoading = wsProjectDetail, id, true
	get := m.wsGetProjectFn
	return m, func() tea.Msg {
		var msg wsDetailLoadedMsg
		msg.kind, msg.id = "project", id
		if get == nil {
			msg.err = fmt.Errorf("no get project function")
			return msg
		}
		// Reuse msg.agent slot is wrong type; fetch into project field below.
		p, err := get(context.Background(), id)
		msg.project, msg.err = p, err
		return msg
	}
}

func (m Model) wsOpenRuntime(rt api.Runtime) (Model, tea.Cmd) {
	m.wsMode, m.wsDetailID, m.wsRuntimeDetail = wsRuntimeDetail, rt.ID, rt
	m.wsDetailLoading = false
	return m, nil
}

func (m Model) wsProjectDetailLines(width, height int) []string {
	p := m.wsProjectDetail
	lines := []string{truncateRunes(p.Title, width)}
	for _, kv := range []struct{ k, v string }{
		{"status", p.Status}, {"priority", p.Priority},
		{"issues", fmt.Sprintf("%d (%d done)", p.IssueCount, p.DoneCount)},
		{"resources", fmt.Sprint(p.ResourceCount)},
		{"created", formatUpdated(p.CreatedAt)}, {"updated", formatUpdated(p.UpdatedAt)},
	} {
		if kv.v != "" && kv.v != "0" && kv.v != "0 (0 done)" {
			lines = append(lines, truncateRunes(kv.k+": "+kv.v, width))
		}
	}
	if p.Description != nil && *p.Description != "" {
		lines = append(lines, truncateRunes(*p.Description, width))
	}
	lines = append(lines, "e edit title · d delete · Esc back")
	return lines
}

func (m Model) wsRuntimeDetailLines(width, height int) []string {
	r := m.wsRuntimeDetail
	lines := []string{truncateRunes(r.DisplayName(), width)}
	for _, kv := range []struct{ k, v string }{
		{"provider", r.Provider}, {"status", r.Status},
		{"mode", r.RuntimeMode}, {"device", r.DeviceInfo},
		{"created", formatUpdated(r.CreatedAt)}, {"updated", formatUpdated(r.UpdatedAt)},
	} {
		if kv.v != "" {
			lines = append(lines, truncateRunes(kv.k+": "+kv.v, width))
		}
	}
	lines = append(lines, "e rename (custom name) · d delete · Esc back")
	return lines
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
	case ScreenRuntimes:
		return "Loading runtimes…"
	case ScreenAutopilots:
		return "Loading autopilots…"
	case ScreenMyIssues:
		return "Loading my issues…"
	case ScreenInbox:
		return "Loading inbox…"
	case ScreenMembers:
		return "Loading members…"
	case ScreenSkills:
		return "Loading skills…"
	case ScreenUsage:
		return "Loading usage…"
	case ScreenBilling:
		return "Loading billing…"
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
	case ScreenRuntimes:
		return "No runtimes yet."
	case ScreenAutopilots:
		return "No autopilots yet."
	case ScreenMyIssues:
		return "No issues assigned to you."
	case ScreenInbox:
		return "Inbox is empty."
	case ScreenMembers:
		return "No members yet."
	case ScreenSkills:
		return "No skills yet."
	case ScreenUsage:
		return "No usage yet."
	case ScreenBilling:
		return "No billing data."
	}
	return "Nothing here yet."
}

func (m Model) workspaceBodyLines(width, height int) []string {
	if m.wsLoading && !m.wsFetched {
		if m.dumb {
			return []string{"Loading…"}
		}
		return []string{m.loadingText(wsLoadingText(m.currentScreen))}
	}
	if m.wsErr != nil && !m.wsFetched {
		return []string{fmt.Sprintf("%s unavailable — press r to retry.", wsScreenName(m.currentScreen))}
	}
	if m.wsDetailLoading && m.wsMode != wsList {
		if m.dumb {
			return []string{"Loading…"}
		}
		return []string{m.loadingText("Loading…")}
	}
	if m.wsDetailErr != nil && m.wsMode != wsList {
		return []string{"Unavailable — press r to retry."}
	}
	switch m.wsMode {
	case wsAgentDetail:
		return m.wsAgentDetailLines(width, height)
	case wsSquadDetail:
		return m.wsSquadDetailLines(width, height)
	case wsRunDetail:
		return m.wsRunDetailLines(width, height)
	case wsProjectDetail:
		return m.wsProjectDetailLines(width, height)
	case wsRuntimeDetail:
		return m.wsRuntimeDetailLines(width, height)
	case wsChatHistory, wsChatComposer, wsChatConfirm, wsChatDiscard:
		return m.wsChatLinesView(width, height)
	}
	return m.wsListLines(width, height)
}

func (m Model) wsListLines(width, height int) []string {
	if m.wsErr != nil && m.wsListCount() == 0 {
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
			return []string{"No squads yet."}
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
	case ScreenProjects:
		for _, pr := range m.wsFilteredProjects() {
			rows = append(rows, m.wsProjectRow(pr, width))
		}
		if len(rows) == 0 {
			return []string{"No projects match.", "Press c to clear."}
		}
	case ScreenRuntimes:
		for _, rt := range m.wsFilteredRuntimes() {
			rows = append(rows, m.wsRuntimeRow(rt, width))
		}
		if len(rows) == 0 {
			return []string{"No runtimes match.", "Press c to clear."}
		}
	case ScreenAutopilots:
		for _, ap := range m.wsFilteredAutopilots() {
			rows = append(rows, m.wsAutopilotRow(ap, width))
		}
		if len(rows) == 0 {
			return []string{"No autopilots match.", "Press c to clear."}
		}
	case ScreenMyIssues:
		for _, iss := range m.wsFilteredMyIssues() {
			rows = append(rows, wsMyIssueRow(iss, width))
		}
		if len(rows) == 0 {
			return []string{"No issues assigned to you.", "Press c to clear."}
		}
	case ScreenInbox:
		for _, it := range m.wsFilteredInbox() {
			rows = append(rows, wsInboxRow(it, width))
		}
		if len(rows) == 0 {
			return []string{"Inbox is empty.", "Press c to clear."}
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
	case ScreenMembers:
		for _, mb := range m.wsFilteredMembers() {
			rows = append(rows, wsMemberRow(mb, width))
		}
		if len(rows) == 0 {
			return []string{"No members match.", "Press c to clear."}
		}
	case ScreenSkills:
		for _, sk := range m.wsFilteredSkills() {
			rows = append(rows, wsSkillRow(sk, width))
		}
		if len(rows) == 0 {
			return []string{"No skills match.", "Press c to clear."}
		}
	case ScreenBilling:
		return []string{fmt.Sprintf("Balance: $%.2f %s", m.wsBilling.BalanceUSD, m.wsBilling.Currency), "Read-only — top up in the web client."}
	case ScreenUsage:
		for _, u := range m.wsFilteredUsage() {
			rows = append(rows, wsUsageRow(u, width))
		}
		if len(rows) == 0 {
			return []string{"No usage matches.", "Press c to clear."}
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
	line := a.Name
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
	return truncateRunes(line, width-2)
}

func (m Model) wsLastActivity(agentID string) string {
	var latest string
	for _, r := range m.wsRuns {
		if r.AgentID != agentID {
			continue
		}
		if r.StartedAt != nil && *r.StartedAt > latest {
			latest = *r.StartedAt
		} else if r.CreatedAt > latest {
			latest = r.CreatedAt
		}
	}
	return formatUpdated(latest)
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

func (m Model) wsActiveRunsForSquad(squadID string) int {
	n := 0
	for _, r := range m.wsRuns {
		if r.SquadID == squadID && (r.Status == "running" || r.Status == "queued" || r.Status == "dispatched" || r.Status == "waiting_local_directory") {
			n++
		}
	}
	return n
}

func (m Model) wsRunRow(r api.Run, width int) string {
	issue := r.IssueIdentifier
	if issue == "" {
		issue = r.IssueID
	}
	line := r.ID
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

func (m Model) wsAgentDetailLines(width, height int) []string {
	a := m.wsAgent
	lines := []string{}
	name := a.Name
	if name == "" {
		name = a.ID
	}
	head := name
	if st := a.StatusText(); st != "" {
		head += " · [" + st + "]"
	}
	lines = append(lines, truncateRunes(head, width))
	for _, kv := range []struct{ k, v string }{
		{"runtime", a.RuntimeID}, {"model", a.Model}, {"workspace", a.WorkspaceID},
		{"created", formatUpdated(a.CreatedAt)}, {"updated", formatUpdated(a.UpdatedAt)},
	} {
		if kv.v != "" {
			lines = append(lines, truncateRunes(kv.k+": "+kv.v, width))
		}
	}
	tab := "Runs"
	if m.wsTab == 1 {
		tab = "Activity"
	}
	lines = append(lines, "— "+tab+" (a to switch) —")
	avail := height - len(lines)
	if avail <= 0 {
		return lines[:min(height, len(lines))]
	}
	if len(m.wsAgentRuns) == 0 {
		return append(lines, "No runs yet.")
	}
	end := min(len(m.wsAgentRuns), m.wsOffset+avail)
	if m.wsOffset > len(m.wsAgentRuns) {
		m.wsOffset = 0
		end = min(len(m.wsAgentRuns), avail)
	}
	for i := m.wsOffset; i < end; i++ {
		r := m.wsAgentRuns[i]
		var row string
		if m.wsTab == 1 {
			row = runStart(r)
			if r.Status != "" {
				row += " · [" + r.Status + "]"
			}
			if r.IssueIdentifier != "" {
				row += " · " + r.IssueIdentifier
			}
		} else {
			row = m.wsRunRow(r, width)
		}
		prefix := "  "
		if i == m.wsCursor {
			prefix = "> "
		}
		lines = append(lines, truncateRunes(prefix+row, width))
	}
	return lines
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
	if m.wsTab == 1 {
		tab = "Runs"
	}
	lines = append(lines, "— "+tab+" (a to switch) —")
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
	if len(m.wsMessages) == 0 {
		return []string{"No messages yet. Press c to write the first one."}
	}
	var out []string
	for _, msg := range m.wsMessages {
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
	if m.wsMode == wsChatDiscard {
		return append(lines[start:end], "Discard draft? y/n")
	}
	return lines[start:end]
}

func (m Model) wsFooter(width int) string {
	switch m.wsMode {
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
	case wsChatDiscard:
		return "Discard draft? y/n"
	case wsChatHistory:
		if m.wsSending {
			return "Sending…"
		}
		if width < 40 {
			return "c write · r refresh · Esc back · ? help · q quit"
		}
		return "↑/↓ scroll · c write · r refresh · Esc/b back · ? help · q quit"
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
			return "↑/↓ j/k scroll · r refresh · Esc/b back · ? help · q quit"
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
	case ScreenAgents:
		return "↑/↓ j/k move · Enter open · f filter · / search · r refresh · ? help · q"
	case ScreenSquads:
		return "↑/↓ j/k move · Enter open · / search · r refresh · ? help · q"
	case ScreenRuns:
		return "↑/↓ j/k move · Enter open · f filter · / search · r refresh · ? help · q"
	case ScreenChat, ScreenMyIssues, ScreenInbox:
		return "↑/↓ j/k move · Enter open · / search · r refresh · ? help · q"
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
