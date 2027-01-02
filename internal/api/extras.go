package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/QBANIN/multicatui/internal/version"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// Issue extras (PRIV-237, matrix rows 31-39, 42): read state,
// subscribe/unsubscribe, reactions, deliverables, saved views,
// workflows/handoff, and table export. Paths mirror
// packages/core/api/client.ts in multica-ai/multica.

type Reaction struct {
	ID        string `json:"id"`
	ActorType string `json:"actor_type"`
	ActorID   string `json:"actor_id"`
	Emoji     string `json:"emoji"`
	CreatedAt string `json:"created_at"`
}

type IssueReaction struct {
	Reaction
	IssueID string `json:"issue_id"`
}

type Subscriber struct {
	IssueID   string `json:"issue_id"`
	UserType  string `json:"user_type"`
	UserID    string `json:"user_id"`
	Reason    string `json:"reason"`
	CreatedAt string `json:"created_at"`
	Delivery  string `json:"delivery"`
}

func (c *Client) MarkIssueRead(ctx context.Context, id string) error {
	return c.PostJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/read", map[string]any{}, nil)
}
func (c *Client) MarkIssueUnread(ctx context.Context, id string) error {
	return c.PostJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/unread", map[string]any{}, nil)
}
func (c *Client) SubscribeToIssue(ctx context.Context, id string) error {
	return c.PostJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/subscribe", map[string]any{}, nil)
}
func (c *Client) UnsubscribeFromIssue(ctx context.Context, id string) error {
	return c.PostJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/unsubscribe", map[string]any{}, nil)
}
func (c *Client) UnsubscribeFromIssueSubtree(ctx context.Context, id string) error {
	return c.PostJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/unsubscribe/subtree", map[string]any{}, nil)
}
func (c *Client) ListIssueSubscribers(ctx context.Context, id string) ([]Subscriber, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/subscribers", &raw); err != nil {
		return nil, err
	}
	return decodeListT[Subscriber](raw)
}

func (c *Client) AddIssueReaction(ctx context.Context, id, emoji string) (IssueReaction, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/reactions", map[string]string{"emoji": emoji}, &raw); err != nil {
		return IssueReaction{}, err
	}
	var r IssueReaction
	if err := json.Unmarshal(raw, &r); err != nil {
		return IssueReaction{}, fmt.Errorf("decode reaction: %w", err)
	}
	return r, nil
}
func (c *Client) RemoveIssueReaction(ctx context.Context, id, emoji string) error {
	return c.DeleteWithBodyJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/reactions", map[string]string{"emoji": emoji}, nil)
}
func (c *Client) ListIssueReactions(ctx context.Context, id string) ([]IssueReaction, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/issues/"+url.PathEscape(id)+"/reactions", &raw); err != nil {
		return nil, err
	}
	return decodeListT[IssueReaction](raw)
}
func (c *Client) AddCommentReaction(ctx context.Context, commentID, emoji string) (Reaction, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/comments/"+url.PathEscape(commentID)+"/reactions", map[string]string{"emoji": emoji}, &raw); err != nil {
		return Reaction{}, err
	}
	var r Reaction
	if err := json.Unmarshal(raw, &r); err != nil {
		return Reaction{}, fmt.Errorf("decode reaction: %w", err)
	}
	return r, nil
}
func (c *Client) RemoveCommentReaction(ctx context.Context, commentID, emoji string) error {
	return c.DeleteWithBodyJSON(ctx, "/api/comments/"+url.PathEscape(commentID)+"/reactions", map[string]string{"emoji": emoji}, nil)
}
func (c *Client) ListCommentReactions(ctx context.Context, commentID string) ([]Reaction, error) {
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/comments/"+url.PathEscape(commentID)+"/reactions", &raw); err != nil {
		return nil, err
	}
	return decodeListT[Reaction](raw)
}

// decodeList tolerates a bare array or an envelope carrying the slice
// under any of the given keys.
func decodeListT[T any](raw json.RawMessage) ([]T, error) {
	t := bytes.TrimSpace(raw)
	if len(t) == 0 {
		return []T{}, nil
	}
	if t[0] == '[' {
		var out []T
		if err := json.Unmarshal(t, &out); err != nil {
			return nil, fmt.Errorf("decode list: %w", err)
		}
		if out == nil {
			out = []T{}
		}
		return out, nil
	}
	var env map[string]json.RawMessage
	if err := json.Unmarshal(t, &env); err != nil {
		return nil, fmt.Errorf("decode list envelope: %w", err)
	}
	for _, k := range []string{"issues", "comments", "subscribers", "reactions", "views", "workflows", "items"} {
		if v, ok := env[k]; ok && len(bytes.TrimSpace(v)) > 0 && bytes.TrimSpace(v)[0] == '[' {
			var out []T
			if err := json.Unmarshal(v, &out); err != nil {
				return nil, fmt.Errorf("decode %s: %w", k, err)
			}
			return out, nil
		}
	}
	return []T{}, nil
}

// --- Saved views (row 37) ---

type IssueView struct {
	ID           string         `json:"id"`
	Name         string         `json:"name"`
	ScopeType    string         `json:"scope_type"`
	ScopeID      *string        `json:"scope_id"`
	ScopeVariant *string        `json:"scope_variant"`
	Visibility   string         `json:"visibility"`
	Query        map[string]any `json:"query"`
	Display      map[string]any `json:"display"`
	Revision     int            `json:"revision"`
	OwnerID      string         `json:"owner_id"`
	WorkspaceID  string         `json:"workspace_id"`
	CreatedAt    string         `json:"created_at"`
	UpdatedAt    string         `json:"updated_at"`
}

type CreateIssueViewRequest struct {
	Name       string         `json:"name"`
	ScopeType  string         `json:"scope_type"`
	ScopeID    *string        `json:"scope_id,omitempty"`
	Visibility string         `json:"visibility,omitempty"`
	Query      map[string]any `json:"query,omitempty"`
	Display    map[string]any `json:"display,omitempty"`
}

func (c *Client) ListIssueViews(ctx context.Context, scopeType string) ([]IssueView, error) {
	if c.WorkspaceID == "" {
		return []IssueView{}, nil // issue views resolve workspace from the header (PRIV-350)
	}
	path := "/api/issue-views?scope_type=" + url.QueryEscape(scopeType)
	var raw json.RawMessage
	if err := c.GetJSON(ctx, path, &raw); err != nil {
		return nil, err
	}
	return decodeListT[IssueView](raw)
}
func (c *Client) CreateIssueView(ctx context.Context, req CreateIssueViewRequest) (IssueView, error) {
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/issue-views", req, &raw); err != nil {
		return IssueView{}, err
	}
	var v IssueView
	if err := json.Unmarshal(raw, &v); err != nil {
		return IssueView{}, fmt.Errorf("decode view: %w", err)
	}
	return v, nil
}
func (c *Client) UpdateIssueView(ctx context.Context, id string, req map[string]any) (IssueView, error) {
	var raw json.RawMessage
	if err := c.PatchJSON(ctx, "/api/issue-views/"+url.PathEscape(id), req, &raw); err != nil {
		return IssueView{}, err
	}
	var v IssueView
	if err := json.Unmarshal(raw, &v); err != nil {
		return IssueView{}, fmt.Errorf("decode view: %w", err)
	}
	return v, nil
}
func (c *Client) DeleteIssueView(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/issue-views/"+url.PathEscape(id), nil)
}

// --- Workflows / handoff (row 38) ---

type WorkflowHandler struct {
	Type string `json:"type"`
	ID   string `json:"id,omitempty"`
}
type WorkflowStep struct {
	StatusKey     string          `json:"status_key"`
	Handler       WorkflowHandler `json:"handler"`
	Instructions  string          `json:"instructions"`
	NextStatusKey string          `json:"next_status_key,omitempty"`
	BackStatusKey string          `json:"back_status_key,omitempty"`
	RouteByInstr  bool            `json:"route_by_instructions,omitempty"`
}
type IssueWorkflow struct {
	ID          string         `json:"id"`
	WorkspaceID string         `json:"workspace_id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	IsDefault   bool           `json:"is_default"`
	OwnerID     *string        `json:"owner_id"`
	Steps       []WorkflowStep `json:"steps"`
	ProjectIDs  []string       `json:"project_ids"`
	CreatedAt   string         `json:"created_at"`
	UpdatedAt   string         `json:"updated_at"`
}

func (c *Client) ListIssueWorkflows(ctx context.Context) ([]IssueWorkflow, error) {
	if c.WorkspaceID == "" {
		return []IssueWorkflow{}, nil // workspace resolves from the header (PRIV-350)
	}
	var raw json.RawMessage
	if err := c.GetJSON(ctx, "/api/issue-workflows", &raw); err != nil {
		return nil, err
	}
	// Envelope {"workflows":[...],"total":N} or bare array.
	if t := bytes.TrimSpace(raw); len(t) > 0 && t[0] == '{' {
		var env struct {
			Workflows []IssueWorkflow `json:"workflows"`
		}
		if err := json.Unmarshal(raw, &env); err == nil {
			return env.Workflows, nil
		}
	}
	var out []IssueWorkflow
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode workflows: %w", err)
	}
	return out, nil
}
func (c *Client) CreateIssueWorkflow(ctx context.Context, name, desc string, steps []WorkflowStep) (IssueWorkflow, error) {
	body := map[string]any{"name": name, "description": desc, "steps": steps}
	var raw json.RawMessage
	if err := c.PostJSON(ctx, "/api/issue-workflows", body, &raw); err != nil {
		return IssueWorkflow{}, err
	}
	var w IssueWorkflow
	if err := json.Unmarshal(raw, &w); err != nil {
		return IssueWorkflow{}, fmt.Errorf("decode workflow: %w", err)
	}
	return w, nil
}
func (c *Client) UpdateIssueWorkflow(ctx context.Context, id, name, desc string, steps []WorkflowStep) (IssueWorkflow, error) {
	body := map[string]any{"name": name, "description": desc, "steps": steps, "dry_run": false}
	var raw json.RawMessage
	if err := c.PatchJSON(ctx, "/api/issue-workflows/"+url.PathEscape(id), body, &raw); err != nil {
		return IssueWorkflow{}, err
	}
	var w IssueWorkflow
	if err := json.Unmarshal(raw, &w); err != nil {
		return IssueWorkflow{}, fmt.Errorf("decode workflow: %w", err)
	}
	return w, nil
}
func (c *Client) DeleteIssueWorkflow(ctx context.Context, id string) error {
	return c.DeleteJSON(ctx, "/api/issue-workflows/"+url.PathEscape(id), nil)
}

// SetWorkflowHandoff PUTs one column's handoff (row 38).
func (c *Client) SetWorkflowHandoff(ctx context.Context, workflowID, statusKey string, h WorkflowHandler, instructions string) (IssueWorkflow, error) {
	body := map[string]any{"handler": h, "instructions": instructions}
	var raw json.RawMessage
	if err := c.PutJSON(ctx, "/api/issue-workflows/"+url.PathEscape(workflowID)+"/handoffs/"+url.PathEscape(statusKey), body, &raw); err != nil {
		return IssueWorkflow{}, err
	}
	var w IssueWorkflow
	if err := json.Unmarshal(raw, &w); err != nil {
		return IssueWorkflow{}, fmt.Errorf("decode workflow: %w", err)
	}
	return w, nil
}
func (c *Client) PreviewWorkflowHandoff(ctx context.Context, issueID, status string) (map[string]any, error) {
	path := "/api/issues/" + url.PathEscape(issueID) + "/workflow-handoff?status=" + url.QueryEscape(status)
	var out map[string]any
	if err := c.GetJSON(ctx, path, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// ExportIssues writes the current issue list as CSV (row 39). The WebUI
// export pages through listIssueTableRows; the TUI exports the loaded
// page (already fetched), which is the same data the user sees.
func ExportIssuesCSV(issues []Issue) string {
	var b strings.Builder
	b.WriteString("id,identifier,title,status,priority,assignee_id,assignee_type,updated_at\n")
	for _, is := range issues {
		assignee := ""
		if is.AssigneeID != nil {
			assignee = *is.AssigneeID
		}
		fields := []string{is.ID, is.Identifier, is.Title, is.Status, is.Priority, assignee, is.AssigneeType, is.UpdatedAt}
		for i, f := range fields {
			if i > 0 {
				b.WriteByte(',')
			}
			if strings.ContainsAny(f, ",\"\n") {
				b.WriteByte('"')
				b.WriteString(strings.ReplaceAll(f, `"`, `""`))
				b.WriteByte('"')
			} else {
				b.WriteString(f)
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

type SquadExportMember struct {
	AgentID string `json:"agent_id"`
	Name    string `json:"name"`
	Role    string `json:"role"`
}

type SquadExportSkill struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type SquadExportPreview struct {
	Squad   Squad               `json:"squad"`
	Members []SquadExportMember `json:"members"`
	Skills  []SquadExportSkill  `json:"skills"`
}

type ExportSquadRequest struct {
	IncludeMemberKeys []string `json:"include_member_keys,omitempty"`
	IncludeSkillIDs   []string `json:"include_skill_ids,omitempty"`
}

func (c *Client) GetSquadExportPreview(ctx context.Context, id string) (SquadExportPreview, error) {
	var p SquadExportPreview
	if err := c.GetJSON(ctx, "/api/squads/"+url.PathEscape(id)+"/export-preview", &p); err != nil {
		return SquadExportPreview{}, err
	}
	return p, nil
}

// ExportSquad POSTs /api/squads/:id/export and returns the raw .squad
// blob plus the filename from Content-Disposition (upstream exportSquad).

func (c *Client) ExportSquad(ctx context.Context, id string, req *ExportSquadRequest) (string, []byte, error) {
	body := ExportSquadRequest{}
	if req != nil {
		body = *req
	}
	raw, _ := json.Marshal(body)
	r, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/api/squads/"+url.PathEscape(id)+"/export", bytes.NewReader(raw))
	if err != nil {
		return "", nil, fmt.Errorf("build export request: %w", err)
	}
	r.Header.Set("Accept", "application/json")
	r.Header.Set("Content-Type", "application/json")
	if c.Token != "" {
		r.Header.Set("Authorization", "Bearer "+c.Token)
	}
	if c.WorkspaceID != "" {
		r.Header.Set("X-Workspace-ID", c.WorkspaceID)
	}
	r.Header.Set("X-Client-Version", version.Version)
	r.Header.Set("X-Client-Platform", "cli")
	resp, err := c.HTTPClient.Do(r)
	if err != nil {
		return "", nil, fmt.Errorf("POST /api/squads/%s/export: %w", id, err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", nil, fmt.Errorf("read export response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", nil, &APIError{StatusCode: resp.StatusCode, Message: decodeErrorMessage(data), Body: string(data)}
	}
	name := "squad.squad"
	if m := strings.Trim(resp.Header.Get("Content-Disposition"), " "); m != "" {
		for _, part := range strings.Split(m, ";") {
			part = strings.TrimSpace(part)
			if strings.HasPrefix(strings.ToLower(part), "filename=") {
				name = strings.Trim(strings.TrimPrefix(part, "filename="), `"'`)
				break
			}
		}
	}
	if name == "" {
		name = "squad.squad"
	}
	return name, data, nil
}

// ImportSquad mirrors upstream import-squad: upload a local .squad/.zip
// (or take a GitHub URL) and create a "Import squad: <name>" issue
// assigned to an agent, carrying the attachment id when local.

type ImportSquadRequest struct {
	FilePath      string // local archive; empty when GitHubURL is set
	GitHubURL     string
	SquadName     string
	Customization string
	AssigneeID    string
}

func (c *Client) ImportSquad(ctx context.Context, req ImportSquadRequest) (Issue, error) {
	name := strings.TrimSpace(req.SquadName)
	if name == "" {
		name = "Squad"
	}
	var desc, attID string
	if strings.TrimSpace(req.GitHubURL) != "" {
		desc = fmt.Sprintf("Import squad from GitHub: %s", strings.TrimSpace(req.GitHubURL))
	} else {
		if strings.TrimSpace(req.FilePath) == "" {
			return Issue{}, fmt.Errorf("import squad: file path or GitHub URL required")
		}
		if _, err := os.Stat(req.FilePath); err != nil {
			return Issue{}, fmt.Errorf("import squad: %w", err)
		}
		att, err := c.UploadFile(ctx, req.FilePath, UploadOptions{})
		if err != nil {
			return Issue{}, err
		}
		attID = att.ID
		desc = fmt.Sprintf("Import squad from attachment %s (%s).", att.Filename, att.ID)
	}
	if strings.TrimSpace(req.Customization) != "" {
		desc += "\n\nCustomization: " + strings.TrimSpace(req.Customization)
	}
	title := "Import squad: " + name
	assigneeID := strings.TrimSpace(req.AssigneeID)
	if assigneeID == "" {
		return Issue{}, fmt.Errorf("import squad: assignee agent required")
	}
	iss, err := c.CreateIssue(ctx, CreateIssueRequest{
		Title: title, Description: &desc, Status: "todo",
		AssigneeID: &assigneeID, AssigneeType: strPtr("agent"),
		AttachmentIDs: func() []string {
			if attID != "" {
				return []string{attID}
			}
			return nil
		}(),
	})
	if err != nil {
		return Issue{}, err
	}
	return iss, nil
}

func strPtr(s string) *string { return &s }

// Qoder connection (upstream qoder-schema.ts + client.ts Qoder* methods).

type QoderConnection struct {
	Configured        bool     `json:"configured"`
	Available         bool     `json:"available"`
	Name              string   `json:"name"`
	BaseURL           string   `json:"base_url"`
	EnvironmentID     string   `json:"environment_id"`
	HasToken          bool     `json:"has_token"`
	Repositories      []string `json:"repositories"`
	Enabled           bool     `json:"enabled"`
	Status            string   `json:"status"`
	LastError         string   `json:"last_error"`
	MaxConcurrency    int      `json:"max_concurrency"`
	RunTimeoutMinutes int      `json:"run_timeout_minutes"`
	ActiveRuns        int      `json:"active_runs"`
	QueuedRuns        int      `json:"queued_runs"`
}

type QoderInput struct {
	Name              string            `json:"name"`
	BaseURL           string            `json:"base_url"`
	EnvironmentID     string            `json:"environment_id"`
	QoderToken        string            `json:"qoder_token"`
	GitHubTokens      map[string]string `json:"github_tokens,omitempty"`
	MaxConcurrency    int               `json:"max_concurrency"`
	RunTimeoutMinutes int               `json:"run_timeout_minutes"`
}

func (c *Client) GetQoderConnection(ctx context.Context, wsID string) (QoderConnection, error) {
	var q QoderConnection
	err := c.GetJSON(ctx, "/api/workspaces/"+url.PathEscape(wsID)+"/qoder", &q)
	return q, err
}

func (c *Client) SaveQoderConnection(ctx context.Context, wsID string, in QoderInput) (QoderConnection, error) {
	var q QoderConnection
	err := c.PutJSON(ctx, "/api/workspaces/"+url.PathEscape(wsID)+"/qoder", in, &q)
	return q, err
}

func (c *Client) ResumeQoderConnection(ctx context.Context, wsID string, in QoderInput) (QoderConnection, error) {
	var q QoderConnection
	err := c.PostJSON(ctx, "/api/workspaces/"+url.PathEscape(wsID)+"/qoder/resume", in, &q)
	return q, err
}

func (c *Client) CheckQoderConnection(ctx context.Context, wsID string, in QoderInput) error {
	return c.PostJSON(ctx, "/api/workspaces/"+url.PathEscape(wsID)+"/qoder/check", in, nil)
}

func (c *Client) StopQoderConnection(ctx context.Context, wsID string) (QoderConnection, error) {
	var q QoderConnection
	err := c.PostJSON(ctx, "/api/workspaces/"+url.PathEscape(wsID)+"/qoder/stop", nil, &q)
	return q, err
}

func (c *Client) DisconnectQoderConnection(ctx context.Context, wsID string, expectedActiveAgentIDs []string) (QoderConnection, error) {
	var q QoderConnection
	err := c.DeleteWithBodyJSON(ctx, "/api/workspaces/"+url.PathEscape(wsID)+"/qoder",
		map[string]any{"expected_active_agent_ids": expectedActiveAgentIDs}, &q)
	return q, err
}

func (c *Client) ListQoderEnvironments(ctx context.Context, wsID, token, baseURL string) ([]map[string]any, error) {
	var out []map[string]any
	err := c.PostJSON(ctx, "/api/workspaces/"+url.PathEscape(wsID)+"/qoder/environments",
		map[string]string{"qoder_token": token, "base_url": baseURL}, &out)
	return out, err
}

func (c *Client) ListQoderAgents(ctx context.Context, wsID string) ([]map[string]any, error) {
	var out []map[string]any
	err := c.GetJSON(ctx, "/api/workspaces/"+url.PathEscape(wsID)+"/qoder/agents", &out)
	return out, err
}

// Local skills (upstream initiateListLocalSkills / initiateImportLocalSkill).

type RuntimeLocalSkillSummary struct {
	Key         string `json:"key"`
	Name        string `json:"name"`
	Description string `json:"description"`
	SourcePath  string `json:"source_path"`
	Provider    string `json:"provider"`
	Root        string `json:"root"`
	Plugin      string `json:"plugin"`
	FileCount   int    `json:"file_count"`
}

type RuntimeLocalSkillListRequest struct {
	ID        string                     `json:"id"`
	RuntimeID string                     `json:"runtime_id"`
	Status    string                     `json:"status"`
	Skills    []RuntimeLocalSkillSummary `json:"skills"`
	Supported bool                       `json:"supported"`
	Error     string                     `json:"error"`
	CreatedAt string                     `json:"created_at"`
	UpdatedAt string                     `json:"updated_at"`
}

type ImportLocalSkillRequest struct {
	SkillKey         string `json:"skill_key"`
	Name             string `json:"name,omitempty"`
	Description      string `json:"description,omitempty"`
	Action           string `json:"action,omitempty"`
	TargetSkillID    string `json:"target_skill_id,omitempty"`
	SupportsConflict bool   `json:"supports_conflict,omitempty"`
}

type RuntimeLocalSkillImportRequest struct {
	ID        string `json:"id"`
	RuntimeID string `json:"runtime_id"`
	SkillKey  string `json:"skill_key"`
	Status    string `json:"status"`
	Error     string `json:"error"`
}

func (c *Client) InitiateListLocalSkills(ctx context.Context, runtimeID string) (RuntimeLocalSkillListRequest, error) {
	var r RuntimeLocalSkillListRequest
	err := c.PostJSON(ctx, "/api/runtimes/"+url.PathEscape(runtimeID)+"/local-skills", nil, &r)
	return r, err
}

func (c *Client) GetListLocalSkillsResult(ctx context.Context, runtimeID, requestID string) (RuntimeLocalSkillListRequest, error) {
	var r RuntimeLocalSkillListRequest
	err := c.GetJSON(ctx, "/api/runtimes/"+url.PathEscape(runtimeID)+"/local-skills/"+url.PathEscape(requestID), &r)
	return r, err
}

func (c *Client) InitiateImportLocalSkill(ctx context.Context, runtimeID string, req ImportLocalSkillRequest) (RuntimeLocalSkillImportRequest, error) {
	var r RuntimeLocalSkillImportRequest
	err := c.PostJSON(ctx, "/api/runtimes/"+url.PathEscape(runtimeID)+"/local-skills/import", req, &r)
	return r, err
}

func (c *Client) GetImportLocalSkillResult(ctx context.Context, runtimeID, requestID string) (RuntimeLocalSkillImportRequest, error) {
	var r RuntimeLocalSkillImportRequest
	err := c.GetJSON(ctx, "/api/runtimes/"+url.PathEscape(runtimeID)+"/local-skills/import/"+url.PathEscape(requestID), &r)
	return r, err
}

// Chat pinned agents (upstream pin/unpin/listChatPinnedAgents).

type ChatPinnedAgent struct {
	AgentID  string `json:"agent_id"`
	Position int    `json:"position"`
}

func (c *Client) ListChatPinnedAgents(ctx context.Context) ([]ChatPinnedAgent, error) {
	if c.WorkspaceID == "" {
		return []ChatPinnedAgent{}, nil // workspace resolves from the header (PRIV-350)
	}
	var out []ChatPinnedAgent
	if err := c.GetJSON(ctx, "/api/chat/pinned-agents", &out); err != nil {
		return nil, err
	}
	if out == nil {
		out = []ChatPinnedAgent{}
	}
	return out, nil
}

func (c *Client) PinChatAgent(ctx context.Context, agentID string) (ChatPinnedAgent, error) {
	var p ChatPinnedAgent
	err := c.PostJSON(ctx, "/api/chat/pinned-agents", map[string]string{"agent_id": agentID}, &p)
	return p, err
}

func (c *Client) UnpinChatAgent(ctx context.Context, agentID string) error {
	return c.DeleteJSON(ctx, "/api/chat/pinned-agents/"+url.PathEscape(agentID), nil)
}

// Chat wakeups (upstream listChatSessionWakeups / listMyChatWakeups etc.).

type ChatWakeup struct {
	ID               string `json:"id"`
	ChatSessionID    string `json:"chat_session_id"`
	ChatSessionTitle string `json:"chat_session_title"`
	AgentID          string `json:"agent_id"`
	Title            string `json:"title"`
	Instruction      string `json:"instruction"`
	Kind             string `json:"kind"`
	IntervalSeconds  *int   `json:"interval_seconds"`
	FireAt           string `json:"fire_at"`
	NextEvalAt       string `json:"next_eval_at"`
	ExpiresAt        string `json:"expires_at"`
	Status           string `json:"status"`
	EndReason        string `json:"end_reason"`
	CheckCount       int    `json:"check_count"`
	LastError        string `json:"last_error"`
	CreatedAt        string `json:"created_at"`
	UpdatedAt        string `json:"updated_at"`
}

type ChatWakeupTiming struct {
	IntervalSeconds *int    `json:"interval_seconds,omitempty"`
	FireAt          *string `json:"fire_at,omitempty"`
}

func (c *Client) ListChatSessionWakeups(ctx context.Context, sessionID string) ([]ChatWakeup, error) {
	var out []ChatWakeup
	err := c.GetJSON(ctx, "/api/chat/sessions/"+url.PathEscape(sessionID)+"/wakeups", &out)
	if err != nil {
		if IsNotFound(err) {
			return []ChatWakeup{}, nil
		}
		return nil, err
	}
	if out == nil {
		out = []ChatWakeup{}
	}
	return out, nil
}

func (c *Client) ListMyChatWakeups(ctx context.Context) ([]ChatWakeup, error) {
	if c.WorkspaceID == "" {
		return []ChatWakeup{}, nil // workspace resolves from the header (PRIV-350)
	}
	var out []ChatWakeup
	err := c.GetJSON(ctx, "/api/chat/my-wakeups", &out)
	if err != nil {
		if IsNotFound(err) {
			return []ChatWakeup{}, nil
		}
		return nil, err
	}
	if out == nil {
		out = []ChatWakeup{}
	}
	return out, nil
}

func (c *Client) RescheduleChatWakeup(ctx context.Context, sessionID, wakeupID string, t ChatWakeupTiming) error {
	return c.PatchJSON(ctx, "/api/chat/sessions/"+url.PathEscape(sessionID)+"/wakeups/"+url.PathEscape(wakeupID), t, nil)
}

func (c *Client) CancelChatWakeup(ctx context.Context, sessionID, wakeupID string) error {
	return c.PostJSON(ctx, "/api/chat/sessions/"+url.PathEscape(sessionID)+"/wakeups/"+url.PathEscape(wakeupID)+"/cancel", nil, nil)
}

func (c *Client) RestoreChatWakeup(ctx context.Context, sessionID, wakeupID string) error {
	return c.PostJSON(ctx, "/api/chat/sessions/"+url.PathEscape(sessionID)+"/wakeups/"+url.PathEscape(wakeupID)+"/restore", nil, nil)
}

func (c *Client) RetryChatWakeup(ctx context.Context, sessionID, wakeupID string) error {
	return c.PostJSON(ctx, "/api/chat/sessions/"+url.PathEscape(sessionID)+"/wakeups/"+url.PathEscape(wakeupID)+"/retry", nil, nil)
}

func (c *Client) FireChatWakeup(ctx context.Context, sessionID, wakeupID string) error {
	return c.PostJSON(ctx, "/api/chat/sessions/"+url.PathEscape(sessionID)+"/wakeups/"+url.PathEscape(wakeupID)+"/fire", nil, nil)
}

// Pending chat tasks (upstream listPendingChatTasks / clearQueuedChatTasks).

type PendingChatTaskItem struct {
	TaskID        string `json:"task_id"`
	Status        string `json:"status"`
	ChatSessionID string `json:"chat_session_id"`
}

type PendingChatTasksResponse struct {
	Tasks []PendingChatTaskItem `json:"tasks"`
}

type ChatPendingTask struct {
	TaskID string `json:"task_id"`
	Status string `json:"status"`
}

func (c *Client) ListPendingChatTasks(ctx context.Context) (PendingChatTasksResponse, error) {
	if c.WorkspaceID == "" {
		return PendingChatTasksResponse{}, nil // workspace resolves from the header (PRIV-350)
	}
	var r PendingChatTasksResponse
	err := c.GetJSON(ctx, "/api/chat/pending-tasks", &r)
	if r.Tasks == nil {
		r.Tasks = []PendingChatTaskItem{}
	}
	return r, err
}

func (c *Client) HasAnyPendingChatTasks(ctx context.Context) (bool, error) {
	var r struct {
		HasPending bool `json:"has_pending"`
	}
	err := c.GetJSON(ctx, "/api/chat/pending-tasks/has-any", &r)
	return r.HasPending, err
}

func (c *Client) GetPendingChatTask(ctx context.Context, sessionID string) (ChatPendingTask, error) {
	var r ChatPendingTask
	err := c.GetJSON(ctx, "/api/chat/sessions/"+url.PathEscape(sessionID)+"/pending-task", &r)
	return r, err
}

func (c *Client) ClearQueuedChatTasks(ctx context.Context, sessionID string) error {
	return c.DeleteJSON(ctx, "/api/chat/sessions/"+url.PathEscape(sessionID)+"/queued-tasks", nil)
}
