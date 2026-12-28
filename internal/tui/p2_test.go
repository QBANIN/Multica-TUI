package tui

import (
	"context"
	"strings"
	"testing"
	"time"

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
