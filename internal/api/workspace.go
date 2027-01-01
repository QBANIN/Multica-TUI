package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// Upstream (multica-ai/multica, server/cmd/server/router.go) has no
// /api/runs: runs are agent tasks. Field names below are the upstream
// response structs (AgentResponse, SquadResponse, AgentTaskResponse,
// ChatSessionResponse, ChatMessageResponse), not guesses.

// Agent is one agent as returned by GET /api/agents. Status is the raw
// upstream value; RuntimeAvailability is the coarse liveness projection
// ("online"/"offline") when the runtime row itself is hidden.
type Agent struct {
	ID                  string              `json:"id"`
	WorkspaceID         string              `json:"workspace_id"`
	RuntimeID           string              `json:"runtime_id"`
	RuntimeBound        bool                `json:"runtime_bound"`
	RuntimeAvailability string              `json:"runtime_availability"`
	Name                string              `json:"name"`
	Description         string              `json:"description"`
	Instructions        string              `json:"instructions"`
	Status              string              `json:"status"`
	Model               string              `json:"model"`
	RuntimeMode         string              `json:"runtime_mode"`
	Visibility          string              `json:"visibility"`
	PermissionMode      string              `json:"permission_mode"`
	MaxConcurrentTasks  int                 `json:"max_concurrent_tasks"`
	SystemInstructions  string              `json:"system_instructions"`
	RuntimeConfig       json.RawMessage     `json:"runtime_config"`
	CustomArgs          []string            `json:"custom_args"`
	MCPConfig           json.RawMessage     `json:"mcp_config"`
	Skills              []AgentSkillSummary `json:"skills"`
	HasCustomEnv        bool                `json:"has_custom_env"`
	CustomEnvKeyCount   int                 `json:"custom_env_key_count"`
	ArchivedAt          *string             `json:"archived_at"`
	CreatedAt           string              `json:"created_at"`
	UpdatedAt           string              `json:"updated_at"`
}

// StatusText prefers runtime availability, then the raw status.
func (a Agent) StatusText() string {
	if a.RuntimeAvailability != "" {
		return a.RuntimeAvailability
	}
	return a.Status
}

// Archived reports whether the agent is archived (upstream archived_at).
func (a Agent) Archived() bool { return a.ArchivedAt != nil && *a.ArchivedAt != "" }

// GetListJSON decodes a bare JSON array or an envelope {"<key>":[...]}.
func (c *Client) GetListJSON(ctx context.Context, path, key string, out any) error {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, path, &raw); err != nil {
		return err
	}
	return decodeList(raw, key, out)
}

func decodeList(raw json.RawMessage, key string, out any) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return json.Unmarshal([]byte("[]"), out)
	}
	if trimmed[0] == '[' {
		if err := json.Unmarshal(trimmed, out); err != nil {
			return fmt.Errorf("decode list response: %w", err)
		}
		return nil
	}
	env := map[string]json.RawMessage{}
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return fmt.Errorf("decode list response: %w", err)
	}
	arr, ok := env[key]
	if !ok {
		return fmt.Errorf("decode list response: no %q field", key)
	}
	if err := json.Unmarshal(arr, out); err != nil {
		return fmt.Errorf("decode list response: %w", err)
	}
	return nil
}

// ListAgents fetches agents (bare array upstream). Workspace is passed
// as a query param only when the client has one.
func (c *Client) ListAgents(ctx context.Context) ([]Agent, error) {
	// include_archived so archived agents can be restored from the list.
	path := "/api/agents?include_archived=true"
	if c.WorkspaceID != "" {
		path += "&workspace_id=" + url.QueryEscape(c.WorkspaceID)
	}
	var agents []Agent
	if err := c.GetListJSON(ctx, path, "agents", &agents); err != nil {
		return nil, err
	}
	if agents == nil {
		agents = []Agent{}
	}
	return agents, nil
}

// GetAgent fetches one agent by ID.
func (c *Client) GetAgent(ctx context.Context, id string) (Agent, error) {
	var a Agent
	if err := c.GetJSON(ctx, "/api/agents/"+url.PathEscape(id), &a); err != nil {
		return Agent{}, err
	}
	return a, nil
}

// Squad is one squad as returned by GET /api/squads. MemberCount and
// MemberPreview are upstream fields; active-run counts are not, so the
// UI derives them from the task snapshot instead of inventing a field.
type Squad struct {
	ID           string  `json:"id"`
	WorkspaceID  string  `json:"workspace_id"`
	Name         string  `json:"name"`
	Description  string  `json:"description"`
	Instructions string  `json:"instructions"`
	AvatarURL    *string `json:"avatar_url"`
	LeaderID     string  `json:"leader_id"`
	MemberCount  int     `json:"member_count"`
	HandoffMode  string  `json:"handoff_mode"`
	CreatedAt    string  `json:"created_at"`
	UpdatedAt    string  `json:"updated_at"`
	ID           string  `json:"id"`
	WorkspaceID  string  `json:"workspace_id"`
	Name         string  `json:"name"`
	Description  string  `json:"description"`
	Instructions string  `json:"instructions"`
	AvatarURL    *string `json:"avatar_url"`
	LeaderID     string  `json:"leader_id"`
	MemberCount  int     `json:"member_count"`
	HandoffMode  string  `json:"handoff_mode"`
	CreatedAt    string  `json:"created_at"`
	UpdatedAt    string  `json:"updated_at"`
}

// ListSquads fetches squads. Upstream requires workspace_id as a URL
// segment (chi route /api/squads?workspace_id= parsed by
// workspaceIDFromURL), so it is sent as a query param.
func (c *Client) ListSquads(ctx context.Context) ([]Squad, error) {
	path := "/api/squads"
	if c.WorkspaceID != "" {
		path += "?workspace_id=" + url.QueryEscape(c.WorkspaceID)
	}
	var squads []Squad
	if err := c.GetListJSON(ctx, path, "squads", &squads); err != nil {
		return nil, err
	}
	if squads == nil {
		squads = []Squad{}
	}
	return squads, nil
}

// GetSquad fetches one squad by ID.
func (c *Client) GetSquad(ctx context.Context, id string) (Squad, error) {
	var s Squad
	if err := c.GetJSON(ctx, "/api/squads/"+url.PathEscape(id), &s); err != nil {
		return Squad{}, err
	}
	return s, nil
}

// SquadMember is one row of GET /api/squads/{id}/members.
type SquadMember struct {
	ID         string `json:"id"`
	SquadID    string `json:"squad_id"`
	MemberType string `json:"member_type"`
	MemberID   string `json:"member_id"`
	Role       string `json:"role"`
	CreatedAt  string `json:"created_at"`
}

// ListSquadMembers fetches a squad's members.
func (c *Client) ListSquadMembers(ctx context.Context, squadID string) ([]SquadMember, error) {
	var members []SquadMember
	if err := c.GetListJSON(ctx, "/api/squads/"+url.PathEscape(squadID)+"/members", "members", &members); err != nil {
		return nil, err
	}
	if members == nil {
		members = []SquadMember{}
	}
	return members, nil
}

// Run is one agent task (AgentTaskResponse). There is no global runs
// endpoint: ListRuns reads the workspace task snapshot, ListAgentRuns
// reads GET /api/agents/{id}/tasks. Status values are upstream task
// statuses (queued, dispatched, running, waiting_local_directory,
// completed, failed, cancelled).
type Run struct {
	ID              string  `json:"id"`
	AgentID         string  `json:"agent_id"`
	RuntimeID       string  `json:"runtime_id"`
	IssueID         string  `json:"issue_id"`
	IssueIdentifier string  `json:"issue_identifier"`
	IssueTitle      string  `json:"issue_title"`
	Status          string  `json:"status"`
	StartedAt       *string `json:"started_at"`
	CompletedAt     *string `json:"completed_at"`
	DispatchedAt    *string `json:"dispatched_at"`
	CreatedAt       string  `json:"created_at"`
	Error           *string `json:"error"`
	FailureReason   string  `json:"failure_reason"`
	SquadID         string  `json:"squad_id"`
	Kind            string  `json:"kind"`
}

// RunStatuses are the upstream task statuses offered by the filter.
var RunStatuses = []string{"queued", "dispatched", "running", "waiting_local_directory", "completed", "failed", "cancelled"}

// ListRuns fetches the workspace task snapshot (active tasks plus each
// agent's most recent outcome task).
func (c *Client) ListRuns(ctx context.Context) ([]Run, error) {
	var runs []Run
	if err := c.GetListJSON(ctx, "/api/agent-task-snapshot", "tasks", &runs); err != nil {
		return nil, err
	}
	if runs == nil {
		runs = []Run{}
	}
	return runs, nil
}

// ListAgentRuns fetches one agent's task history (newest first).
func (c *Client) ListAgentRuns(ctx context.Context, agentID string, limit int) ([]Run, error) {
	if limit <= 0 {
		limit = DefaultIssueLimit
	}
	var runs []Run
	if err := c.GetListJSON(ctx, "/api/agents/"+url.PathEscape(agentID)+"/tasks?limit="+strconv.Itoa(limit), "tasks", &runs); err != nil {
		return nil, err
	}
	if runs == nil {
		runs = []Run{}
	}
	return runs, nil
}

// RunMessage is one daemon-reported task message (GET /api/tasks/{id}/messages).
type RunMessage struct {
	Seq     int    `json:"seq"`
	Type    string `json:"type"`
	Content string `json:"content"`
	Output  string `json:"output"`
	Created string `json:"created_at"`
}

// ListRunMessages fetches the run's log messages.
func (c *Client) ListRunMessages(ctx context.Context, runID string) ([]RunMessage, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/tasks/"+url.PathEscape(runID)+"/messages", &raw); err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return []RunMessage{}, nil
	}
	if trimmed[0] == '[' {
		var msgs []RunMessage
		if err := json.Unmarshal(trimmed, &msgs); err != nil {
			return nil, fmt.Errorf("decode run messages response: %w", err)
		}
		if msgs == nil {
			msgs = []RunMessage{}
		}
		return msgs, nil
	}
	var env struct {
		Messages []RunMessage `json:"messages"`
	}
	if err := json.Unmarshal(trimmed, &env); err != nil {
		return nil, fmt.Errorf("decode run messages response: %w", err)
	}
	if env.Messages == nil {
		return []RunMessage{}, nil
	}
	return env.Messages, nil
}

// ChatSession is one row of GET /api/chat/sessions. Every send enqueues
// a run upstream, so the UI confirms before sending in every thread.
type ChatSession struct {
	ID          string       `json:"id"`
	AgentID     string       `json:"agent_id"`
	Title       string       `json:"title"`
	Status      string       `json:"status"`
	Pinned      bool         `json:"pinned"`
	HasUnread   bool         `json:"has_unread"`
	UnreadCount int          `json:"unread_count"`
	LastMessage *ChatLastMsg `json:"last_message"`
	CreatedAt   string       `json:"created_at"`
	UpdatedAt   string       `json:"updated_at"`
}

// ChatLastMsg is the session list's last-message preview.
type ChatLastMsg struct {
	Content   string `json:"content"`
	Role      string `json:"role"`
	CreatedAt string `json:"created_at"`
}

// ListChatSessions fetches sessions (status=all includes archived).
func (c *Client) ListChatSessions(ctx context.Context) ([]ChatSession, error) {
	var sessions []ChatSession
	if err := c.GetListJSON(ctx, "/api/chat/sessions?status=all", "sessions", &sessions); err != nil {
		return nil, err
	}
	if sessions == nil {
		sessions = []ChatSession{}
	}
	return sessions, nil
}

// ChatMessage is one row of GET /api/chat/sessions/{id}/messages.
type ChatMessage struct {
	ID           string            `json:"id"`
	Role         string            `json:"role"`
	Content      string            `json:"content"`
	CreatedAt    string            `json:"created_at"`
	QuickActions []ChatQuickAction `json:"quick_actions"`
}

// ChatQuickAction is one follow-up suggestion on an assistant message
// (upstream ChatQuickAction): Label is shown, Prompt is sent verbatim.
type ChatQuickAction struct {
	Label   string `json:"label"`
	Prompt  string `json:"prompt"`
	Primary bool   `json:"primary"`
}

// RegenerateChatQuickActions refreshes the quick-action suggestions for
// the session's latest assistant turn (POST .../quick-actions/regenerate,
// {"message_id": …}). Fire-and-forget upstream: refreshed pills arrive
// via realtime, so the TUI reloads history when the call returns.
func (c *Client) RegenerateChatQuickActions(ctx context.Context, sessionID, messageID string) error {
	return c.PostJSON(ctx, "/api/chat/sessions/"+url.PathEscape(sessionID)+"/quick-actions/regenerate", map[string]string{"message_id": messageID}, nil)
}

// ListChatMessages fetches a session's history.
func (c *Client) ListChatMessages(ctx context.Context, sessionID string) ([]ChatMessage, error) {
	var msgs []ChatMessage
	if err := c.GetListJSON(ctx, "/api/chat/sessions/"+url.PathEscape(sessionID)+"/messages", "messages", &msgs); err != nil {
		return nil, err
	}
	if msgs == nil {
		msgs = []ChatMessage{}
	}
	return msgs, nil
}

// SendChatMessage posts one message (POST .../messages, {"content": …}).
func (c *Client) SendChatMessage(ctx context.Context, sessionID, content string) error {
	return c.PostJSON(ctx, "/api/chat/sessions/"+url.PathEscape(sessionID)+"/messages", map[string]string{"content": content}, nil)
}

// CreateChatSession creates a session for an agent (POST /api/chat/sessions).
// Title is optional upstream; empty leaves the server default.
func (c *Client) CreateChatSession(ctx context.Context, agentID, title string) (ChatSession, error) {
	var s ChatSession
	body := map[string]string{"agent_id": agentID}
	if title != "" {
		body["title"] = title
	}
	err := c.PostJSON(ctx, "/api/chat/sessions", body, &s)
	return s, err
}

// DeleteChatSession deletes a session (DELETE /api/chat/sessions/{id}).
func (c *Client) DeleteChatSession(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/chat/sessions/"+url.PathEscape(id), nil)
}

// UpdateChatSession renames a session (PATCH /api/chat/sessions/{id}).
func (c *Client) UpdateChatSession(ctx context.Context, id, title string) (ChatSession, error) {
	var s ChatSession
	err := c.PatchJSON(ctx, "/api/chat/sessions/"+url.PathEscape(id), map[string]string{"title": title}, &s)
	return s, err
}

// SetChatSessionPinned pins/unpins a session (PATCH .../pin).
func (c *Client) SetChatSessionPinned(ctx context.Context, id string, pinned bool) (ChatSession, error) {
	var s ChatSession
	err := c.PatchJSON(ctx, "/api/chat/sessions/"+url.PathEscape(id)+"/pin", map[string]bool{"pinned": pinned}, &s)
	return s, err
}

// SetChatSessionArchived archives/unarchives a session (PATCH .../archive).
func (c *Client) SetChatSessionArchived(ctx context.Context, id string, archived bool) (ChatSession, error) {
	var s ChatSession
	err := c.PatchJSON(ctx, "/api/chat/sessions/"+url.PathEscape(id)+"/archive", map[string]bool{"archived": archived}, &s)
	return s, err
}
