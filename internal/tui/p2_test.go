package tui

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/textarea"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestP2WorkspaceSettingsTab(t *testing.T) {
	m := settingsModel(t)
	var saved api.UpdateWorkspaceRequest
	m.workspaceID = "ws-1"
	m.stGetWorkspace = func(context.Context, string) (api.Workspace, error) {
		return api.Workspace{ID: "ws-1", Name: "Old", Slug: "old", IssuePrefix: "PRIV"}, nil
	}
	m.stUpdateWorkspace = func(_ context.Context, id string, req api.UpdateWorkspaceRequest) (api.Workspace, error) {
		if id != "ws-1" {
			t.Errorf("id = %s", id)
		}
		saved = req
		return api.Workspace{ID: "ws-1", Name: *req.Name}, nil
	}
	var cmd tea.Cmd
	m, cmd = m.enterScreen(ScreenSettings)
	m = drain(t, m, cmd)
	m.settingsTab = settingsTabWorkspace
	m2, _, _ := m.handleSettingsKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("e")})
	m2.settingsWSName.SetValue("New name")
	m2, cmd, _ = m2.handleSettingsKey(tea.KeyMsg{Type: tea.KeyCtrlS})
	if cmd == nil {
		t.Fatal("no save cmd")
	}
	m3 := apply(m2, cmd())
	if m3.settingsWorkspace.Name != "New name" || saved.Name == nil || *saved.Name != "New name" || saved.IssuePrefix == nil || *saved.IssuePrefix != "PRIV" {
		t.Fatalf("saved=%+v workspace=%+v", saved, m3.settingsWorkspace)
	}
	if v := m3.settingsLines(120, 40); !strings.Contains(strings.Join(v, "\n"), "New name") {
		t.Fatalf("workspace tab view: %v", v)
	}
}

func TestP2DocPresencePolling(t *testing.T) {
	m := docsModel(t)
	m = m.WithDocCollab(func(context.Context, string) (api.DocCollabTicket, error) {
		return api.DocCollabTicket{Enabled: true, Ticket: "tk"}, nil
	})
	m2, cmd := m.gotoScreen(ScreenDocs)
	m = drain(t, m2, cmd)
	m = wsGo(t, m, "j")
	m = wsGo(t, m, "enter")
	if m.wsMode != wsDocDetail {
		t.Fatalf("mode = %v", m.wsMode)
	}
	m3, cmd, _ := m.handleDocKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("p")})
	if !m3.docPresence || cmd == nil {
		t.Fatalf("presence not on: %+v", m3.docPresence)
	}
	// Run the poll (first cmd in batch may be tick; call poll directly).
	m4 := apply(m3, m3.docPresencePoll(m3.wsDetailID)())
	if !m4.docPresenceEnabled || !strings.Contains(m4.docPresenceLine(), "live editing enabled") {
		t.Fatalf("presence line = %q", m4.docPresenceLine())
	}
	if v := m4.View(); !strings.Contains(v, "Collab presence") {
		t.Fatalf("detail view missing presence:\n%s", v)
	}
	// One tick schedules exactly one next tick (no doubling chain).
	mTickM, cmd := m4.Update(docPresenceTickMsg{id: m4.wsDetailID})
	mTick := mTickM.(Model)
	if cmd == nil {
		t.Fatal("tick scheduled nothing")
	}
	ticks := 0
	if batch, ok := cmd().(tea.BatchMsg); ok {
		ticks = len(batch) // poll + one next tick
	} else {
		t.Fatal("tick cmd is not a batch")
	}
	if ticks != 2 {
		t.Fatalf("tick batch has %d cmds, want 2 (poll + one tick)", ticks)
	}
	if _, cmd := m4.applyDocPresence(docPresenceMsg{id: m4.wsDetailID, ticket: api.DocCollabTicket{Enabled: true}, at: time.Now()}); cmd != nil {
		t.Fatal("applyDocPresence scheduled a tick (doubling)")
	}

	m6, _, _ := mTick.handleDocKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("p")})
	if m6.docPresence {
		t.Fatal("presence did not stop")
	}
}

func TestP2HTMLPreview(t *testing.T) {
	if got := htmlText("<h1>Hi &amp; bye</h1><p>One<br>Two</p><!-- x --><p>Three</p>"); got != "Hi & bye\nOne\nTwo\nThree" {
		t.Fatalf("htmlText = %q", got)
	}
	if got := htmlText("&#39;a &apos;b &nbsp;c"); got != "'a 'b  c" {
		t.Fatalf("htmlText entities = %q", got)
	}
	m := loadedModel(t, nil, nil)
	att := api.Attachment{ID: "a1", Filename: "page.html", ContentType: "text/html"}
	m2, _ := m.openPreview([]api.Attachment{att}, 0)
	m2.preview.proto = ProtocolHalfBlock
	m3 := apply(m2, previewLoadedMsg{index: 0, data: []byte("<p>Hello <b>world</b></p><p>Again</p>")})
	if len(m3.preview.textLines) != 2 || m3.preview.textLines[0] != "Hello world" || m3.preview.textLines[1] != "Again" {
		t.Fatalf("textLines = %q", m3.preview.textLines)
	}
}

func TestP2BillingPlanChangeTrialVoice(t *testing.T) {
	var changed, trialSrc string
	var voiceSaved bool
	m := seExtrasModel(t, SettingsExtraFuncs{
		Summary: func(context.Context) (*api.SubscriptionSummary, error) {
			return &api.SubscriptionSummary{BillingInterval: "monthly", HumanMembers: 1}, nil
		},
		Balance: func(context.Context) (api.BillingBalance, error) {
			return api.BillingBalance{Balance: 1, Currency: "usd"}, nil
		},
		PreviewPlan: func(context.Context, string) (api.PlanChangePreview, error) {
			return api.PlanChangePreview{Plan: "business", ProrationAmount: 9.5, Currency: "usd", ExpectedVersion: 2, QuotedAt: "q"}, nil
		},
		ChangePlan: func(_ context.Context, plan, key string, _ api.PlanChangePreview) (api.ChangePlanResponse, error) {
			changed = plan + ":" + key
			return api.ChangePlanResponse{Plan: plan}, nil
		},
		StartTrial: func(_ context.Context, src string) (*api.SubscriptionSummary, error) {
			trialSrc = src
			return &api.SubscriptionSummary{Trial: &api.SubscriptionTrial{Kind: "active", EndsAt: "2027-01-01"}}, nil
		},
		VoicePref: func(_ context.Context, on bool) error { voiceSaved = on; return nil },
	})
	m.extras.tab = 4
	// c opens form, submit previews, y applies.
	m2, _ := m.extrasKey("c")
	if m2.extras.form == nil || m2.extras.form.kind != "plan-change" {
		t.Fatalf("form = %+v", m2.extras.form)
	}
	m3, cmd := m2.extrasSubmitForm()
	m4 := apply(m3, cmd())
	if m4.extras.planPreview == nil {
		t.Fatalf("no preview: notice=%s", m4.notice)
	}
	m5, cmd := m4.extrasKey("y")
	apply(m5, cmd())
	if !strings.HasPrefix(changed, "business:") {
		t.Fatalf("changed = %q", changed)
	}
	m6, cmd := m4.extrasKey("t")
	apply(m6, cmd())
	if trialSrc != "tui" {
		t.Fatalf("trialSrc = %q", trialSrc)
	}
	// Voice toggle on Quick/Voice tab.
	m9 := seExtrasModel(t, SettingsExtraFuncs{VoicePref: func(_ context.Context, on bool) error { voiceSaved = on; return nil }})
	m9.extras.tab = 1
	m10, cmd := m9.extrasKey("u")
	if cmd != nil {
		apply(m10, cmd())
	}
	if !m10.extras.voiceEnabled || !voiceSaved {
		t.Fatalf("voiceEnabled=%v saved=%v", m10.extras.voiceEnabled, voiceSaved)
	}
	if !strings.Contains(strings.Join(m10.extrasBodyLines(120, 40), "\n"), "Voice input: enabled") {
		t.Fatalf("voice line missing")
	}
}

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
