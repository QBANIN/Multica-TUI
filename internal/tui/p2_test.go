package tui

import (
	"context"
	"errors"

	"github.com/charmbracelet/bubbles/textarea"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

var errTest = errors.New("api down")

func TestP2PRChipsLine(t *testing.T) {
	m := Model{detailPulls: []api.PullRequest{{Number: 42, Title: "Fix", State: "open"}, {Number: 43, State: "merged"}}}
	got := m.prChipsLine()
	if !strings.Contains(got, "PRs: #42 Fix (open)") || !strings.Contains(got, "#43 (merged)") {
		t.Errorf("chips = %q", got)
	}
	if (Model{}).prChipsLine() != "" {
		t.Error("empty pulls must give no chips line")
	}
}

func TestP2SquadCycleLeaderAndHandoff(t *testing.T) {
	var gotReq api.UpdateSquadRequest
	m := Model{wsMode: wsSquadDetail, wsDetailID: "s1",
		wsSquad:   api.Squad{ID: "s1", LeaderID: "a1", HandoffMode: "leader"},
		wsMembers: []api.SquadMember{{MemberID: "a1"}, {MemberID: "a2"}},
	}
	m = m.WithSquads(nil, func(ctx context.Context, id string, req api.UpdateSquadRequest) (api.Squad, error) {
		gotReq = req
		return api.Squad{}, nil
	}, nil, nil, nil, nil)
	m2, cmd := m.sqCycleLeader()
	if m2.wsSquad.LeaderID != "a2" || cmd == nil {
		t.Fatalf("leader=%q cmd=%v", m2.wsSquad.LeaderID, cmd)
	}
	if cmd().(sqCycleMsg).err != nil || gotReq.LeaderID == nil || *gotReq.LeaderID != "a2" {
		t.Fatalf("req=%+v", gotReq)
	}
	m3, _ := m2.sqCycleHandoff()
	if m3.wsSquad.HandoffMode != "direct" {
		t.Errorf("handoff = %q", m3.wsSquad.HandoffMode)
	}
}

func TestP2SquadActivityTab(t *testing.T) {
	m := Model{currentScreen: ScreenSquads, wsMode: wsSquadDetail, wsTab: 2,
		wsSquad: api.Squad{ID: "s1", Name: "S"}, sqActivity: []api.ActivityEntry{{Type: "handoff", Body: "passed"}}}
	lines := strings.Join(m.wsSquadDetailLines(80, 24), "\n")
	if !strings.Contains(lines, "Activity") || !strings.Contains(lines, "passed") {
		t.Errorf("lines = %q", lines)
	}
}

func TestP2TemplateCatalog(t *testing.T) {
	m := Model{}
	if len(m.agTemplateList()) != len(agentTemplates) {
		t.Fatal("fallback catalog empty")
	}
	m = m.WithP2(func(ctx context.Context) ([]api.AgentTemplate, error) {
		return []api.AgentTemplate{{Key: "custom", Name: "Custom", Instructions: "x"}}, nil
	}, nil, nil, nil, nil)
	_, cmd := m, m.agTemplatesCmd()
	m2, _ := m.Update(cmd())
	if got := m2.(Model).agTemplates; len(got) != 1 || got[0].Key != "custom" {
		t.Fatalf("catalog = %+v", got)
	}
}

func TestP2RunDetailTick(t *testing.T) {
	start := time.Now().Add(-90 * time.Second).UTC().Format(time.RFC3339)
	m := Model{currentScreen: ScreenRuns, wsMode: wsRunDetail, wsRunID: "r1",
		wsRun: api.Run{ID: "r1", Status: "running", StartedAt: &start},
		wsRunsFn: func(ctx context.Context) ([]api.Run, error) {
			return []api.Run{{ID: "r1", Status: "running", StartedAt: &start}}, nil
		},
		wsRunMsgsFn: func(ctx context.Context, id string) ([]api.RunMessage, error) { return nil, nil },
	}
	m2, cmd := m.Update(runDetailTickMsg{})
	if cmd == nil {
		t.Fatal("tick must re-arm/re-fetch")
	}
	if got := runLiveElapsed(m2.(Model).wsRun, m2.(Model).wsRunTickAt); got != "1m30s" && got != "1m29s" && got != "1m31s" {
		t.Errorf("elapsed = %q", got)
	}
	// terminal run: tick is a no-op
	done := m
	done.wsRun.Status = "completed"
	if _, cmd := done.Update(runDetailTickMsg{}); cmd != nil {
		t.Error("terminal run tick must not re-fetch")
	}
	// open: tick command is returned (wsOpenRun batches fetch + tick)
	if _, cmd := m.wsOpenRun("r1"); cmd == nil {
		t.Error("wsOpenRun must return a tick-armed command")
	}
}

func TestP2ChatQuoteAndProject(t *testing.T) {
	m := Model{currentScreen: ScreenChat, wsMode: wsChatHistory, wsChatID: "c1",
		wsMessages: []api.ChatMessage{{ID: "m1", Role: "assistant", Content: "first line\nsecond"}},
		wsProjects: []api.Project{{ID: "p1"}, {ID: "p2"}},
	}
	m.chatSetQuote()
	if m.chatQuoteID != "m1" || m.chatQuoteText != "first line" {
		t.Fatalf("quote = %q %q", m.chatQuoteID, m.chatQuoteText)
	}
	m.chatCycleProject()
	if m.chatProjectID != "p1" {
		t.Fatalf("project = %q", m.chatProjectID)
	}
	if line := m.chatContextLine(); !strings.Contains(line, "quoting: first line") || !strings.Contains(line, "project: p1") {
		t.Errorf("context = %q", line)
	}
	// q key in history sets quote
	m2, _ := m.handleWorkspaceKey(keyMsg("q"))
	if m2.chatQuoteID != "m1" {
		t.Errorf("q key quote = %q", m2.chatQuoteID)
	}
}

func TestP2BuilderConversation(t *testing.T) {
	var sent string
	m := Model{currentScreen: ScreenAgents, wsMode: wsAgentBuilder,
		agBuilderSession: api.AgentBuilderSession{SessionID: "bs1", BuilderAgentID: "ba1"}}
	m = m.WithP2(nil, func(ctx context.Context, id, body string) (api.ChatMessage, error) {
		sent = body
		return api.ChatMessage{ID: "m1", Role: "user", Content: body}, nil
	}, func(ctx context.Context, id string) ([]api.ChatMessage, error) {
		return []api.ChatMessage{{ID: "m1", Role: "user", Content: sent}}, nil
	}, nil, nil)
	m2, _, _ := m.handleAgentBuilderKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
	if !m2.agBuilderEditing {
		t.Fatal("c must open composer")
	}
	m2.agBuilderComposer.SetValue("build a reviewer")
	m5, sendCmd, _ := m2.handleAgentBuilderKey(keyMsg("ctrl+enter"))
	if sendCmd == nil {
		t.Fatal("ctrl+enter must send")
	}
	if sendCmd().(agBuilderSentMsg).err != nil || sent != "build a reviewer" {
		t.Fatalf("sent = %q", sent)
	}
	lines := strings.Join(m5.wsAgentBuilderLines(), "\n")
	if !strings.Contains(lines, "c: chat") {
		t.Errorf("builder lines = %q", lines)
	}
}

func TestP2BuilderDispatchViaWorkspaceKey(t *testing.T) {
	m := Model{currentScreen: ScreenAgents, wsMode: wsAgentBuilder,
		agBuilderSession: api.AgentBuilderSession{SessionID: "bs1", BuilderAgentID: "ba1"},
		wsAgents:         []api.Agent{{ID: "ba1", Name: "Builder"}},
		wsAgentRuns:      nil,
	}
	m = m.WithP2(nil, nil, func(ctx context.Context, id string) ([]api.ChatMessage, error) {
		return []api.ChatMessage{{ID: "m1", Role: "assistant", Content: "hello"}}, nil
	}, nil, nil)
	// c via real dispatch opens composer (was swallowed by wsAgentBuilder case)
	m2, _ := m.handleWorkspaceKey(keyMsg("c"))
	if !m2.agBuilderEditing {
		t.Fatal("c via handleWorkspaceKey must open composer")
	}
	// r via real dispatch reloads history
	m3, cmd := m.handleWorkspaceKey(keyMsg("r"))
	if cmd == nil {
		t.Fatal("r via handleWorkspaceKey must load messages")
	}
	m4, _ := m3.Update(cmd())
	if len(m4.(Model).agBuilderMsgs) != 1 {
		t.Fatalf("msgs = %+v", m4.(Model).agBuilderMsgs)
	}
}

func TestP2SqCycleErrorReverts(t *testing.T) {
	m := Model{wsMode: wsSquadDetail, wsDetailID: "s1",
		wsSquad:   api.Squad{ID: "s1", LeaderID: "a1", HandoffMode: "leader"},
		wsMembers: []api.SquadMember{{MemberID: "a1"}, {MemberID: "a2"}},
	}
	m = m.WithSquads(nil, func(ctx context.Context, id string, req api.UpdateSquadRequest) (api.Squad, error) {
		return api.Squad{}, errTest
	}, nil, nil, nil, nil)
	m2, cmd := m.sqCycleLeader()
	if m2.wsSquad.LeaderID != "a2" {
		t.Fatal("optimistic leader")
	}
	m3, _ := m2.Update(cmd())
	if m3.(Model).wsSquad.LeaderID != "a1" || m3.(Model).wsNotice == "" {
		t.Fatalf("revert/notice: %+v %q", m3.(Model).wsSquad, m3.(Model).wsNotice)
	}
}

func TestP2ChatContextRenderedAndCleared(t *testing.T) {
	m := Model{currentScreen: ScreenChat, wsMode: wsChatHistory, wsChatID: "c1",
		wsMessages: []api.ChatMessage{{ID: "m1", Role: "assistant", Content: "quoted text"}},
		wsProjects: []api.Project{{ID: "p1"}},
	}
	composer := textarea.New()
	m.wsComposer = &composer
	m.chatSetQuote()
	m.chatCycleProject()
	if lines := strings.Join(m.wsChatLines(80), "\n"); !strings.Contains(lines, "Context: quoting: quoted text") {
		t.Errorf("lines = %q", lines)
	}
	m2, _ := m.applyWSSent(wsChatSentMsg{})
	if m2.chatQuoteID != "" || m2.chatProjectID != "" {
		t.Errorf("context not cleared: %q %q", m2.chatQuoteID, m2.chatProjectID)
	}
}
