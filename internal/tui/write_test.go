package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

func writeModel(t *testing.T, create CreateIssueFunc, update UpdateIssueFunc) Model {
	t.Helper()
	m := newModelWithWrite(fakeFetch(sampleIssues(), nil),
		func(context.Context, string) (Detail, error) { return sampleDetail(), nil },
		nil, create, update,
		func(context.Context) ([]api.Assignee, error) {
			return []api.Assignee{{ID: "u-1", Type: "member", Label: "Ann"}, {ID: "a-1", Type: "agent", Label: "Bot"}}, nil
		},
		"https://api.multica.ai", newStyles(false), false)
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	return m
}

func TestEditSavesWithOneUpdate(t *testing.T) {
	var gotID, gotStatus, gotPriority string
	var gotAssignee *string
	m := writeModel(t, nil, func(_ context.Context, id, status, priority string, aid *string, typ string, _, _ *string, _ *int) (api.Issue, error) {
		gotID, gotStatus, gotPriority, gotAssignee = id, status, priority, aid
		return api.Issue{ID: id, Identifier: "PRIV-1", Title: "First issue", Status: status, Priority: priority, AssigneeID: aid}, nil
	})
	m, _ = send(t, m, "enter")
	m, _ = send(t, m, "enter") // promote floating detail
	m = apply(m, detailLoadedMsg{detail: sampleDetail()})
	m, cmd := send(t, m, "e")
	m = apply(m, cmd()) // assignees
	if m.detailMode != detailEdit || !strings.Contains(m.renderString(), "Edit issue") {
		t.Fatalf("e should open edit, mode=%v:\n%s", m.detailMode, m.renderString())
	}
	m, _ = send(t, m, "down") // status -> in_review
	m, _ = send(t, m, "esc")  // cancel: no update
	if gotID != "" || m.detailMode != detailBrowse {
		t.Fatalf("Esc should cancel without update, got=%s mode=%v", gotID, m.detailMode)
	}
	m, _ = send(t, m, "e")
	m = apply(m, m.assigneesCmd()())
	m, _ = send(t, m, "down")
	m, cmd = send(t, m, "enter")
	if cmd == nil {
		t.Fatal("Enter should save")
	}
	m = apply(m, cmd())
	if gotID != "1" || gotStatus != "in_review" || gotPriority != "high" || gotAssignee == nil || *gotAssignee != "user-1" {
		t.Errorf("update = %s %s %s %v, want 1 in_review high user-1", gotID, gotStatus, gotPriority, gotAssignee)
	}
	if m.detailMode != detailBrowse || !strings.Contains(m.renderString(), "Saved: status in_review") {
		t.Errorf("after save mode=%v:\n%s", m.detailMode, m.renderString())
	}
}

func TestBannerStaleData(t *testing.T) {
	m := writeModel(t, nil, nil)
	m = apply(m, issuesLoadedMsg{err: errors.New("dial tcp: connection refused")})
	for m.anim.kind != animNone { // PRIV-363 banner sweep: wait for final frame
		m, _ = m.stepAnim()
	}
	v := m.renderString()
	if !strings.Contains(v, "PRIV-1") || !strings.Contains(v, "Offline — showing last-known data (updated 2026-12-23)") || !strings.Contains(v, "status: offline") {
		t.Errorf("stale banner wrong:\n%s", v)
	}
}

func TestBannerText(t *testing.T) {
	cases := []struct {
		err     error
		want    string
		hasData bool
		updated string
	}{
		{&api.APIError{StatusCode: 401}, "Session expired", false, ""},
		{&api.APIError{StatusCode: 401, IsTaskToken: true}, "Task token expired (mat_…", false, ""},
		{&api.APIError{StatusCode: 404}, "! Not found (404).", false, ""},
		{&api.APIError{StatusCode: 500, Message: "boom"}, "! boom (500)", false, ""},
		{errors.New("dial"), "Offline — showing last-known data (updated 2026-12-23)", true, "2026-12-23"},
		{errors.New("dial"), "Offline — no data yet", false, ""},
	}
	for _, tc := range cases {
		if got := bannerText(tc.err, tc.hasData, tc.updated); !strings.Contains(got, tc.want) {
			t.Errorf("bannerText(%v, %v) = %q, want %q", tc.err, tc.hasData, got, tc.want)
		}
	}
}

func metaModel(t *testing.T, update UpdateIssueFunc) (Model, *[]string, *map[string]any) {
	t.Helper()
	var labelCalls []string
	propCalls := map[string]any{}
	m := writeModel(t, nil, update)
	m.labelsFn = func(context.Context) ([]api.Label, error) {
		return []api.Label{{ID: "l1", Name: "bug"}, {ID: "l2", Name: "ui"}}, nil
	}
	m.issueLabelsFn = func(context.Context, string) ([]api.Label, error) {
		return []api.Label{{ID: "l1", Name: "bug"}}, nil
	}
	m.propsFn = func(context.Context) ([]api.IssueProperty, error) {
		return []api.IssueProperty{
			{ID: "p1", Name: "Effort", Type: "number"},
			{ID: "p2", Name: "Note", Type: "text"},
		}, nil
	}
	m.setLabelsFn = func(_ context.Context, _ string, ids []string) ([]api.Label, error) {
		labelCalls = append(labelCalls, strings.Join(ids, ","))
		return nil, nil
	}
	m.setPropFn = func(_ context.Context, _, pid string, v any) (map[string]any, error) {
		propCalls[pid] = v
		return nil, nil
	}
	m.unsetPropFn = func(_ context.Context, _, pid string) (map[string]any, error) {
		delete(propCalls, pid)
		return nil, nil
	}
	return m, &labelCalls, &propCalls
}

func openEditMeta(t *testing.T, m Model) Model {
	t.Helper()
	m, _ = send(t, m, "enter")
	m, _ = send(t, m, "enter")
	m = apply(m, detailLoadedMsg{detail: sampleDetail()})
	m, _ = send(t, m, "e")
	// openEdit returns Batch(assignees, meta); execute both cmds via Update
	// by re-sending? Batch cmd returns []Msg; apply each.
	return m
}

// drainBatch executes a Batch cmd and applies returned msgs.
func drainBatch(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	if cmd == nil {
		return m
	}
	msg := cmd()
	if msgs, ok := msg.(tea.BatchMsg); ok {
		for _, c := range msgs {
			if c == nil {
				continue
			}
			m = apply(m, c())
		}
		return m
	}
	return apply(m, msg)
}

func TestEditDatesStagePersist(t *testing.T) {
	var gotStart, gotDue *string
	var gotStage *int
	m, _, _ := metaModel(t, func(_ context.Context, _, _, _ string, _ *string, _ string, start, due *string, stage *int) (api.Issue, error) {
		gotStart, gotDue, gotStage = start, due, stage
		return api.Issue{ID: "1", Identifier: "PRIV-1", Status: "in_progress", Priority: "high"}, nil
	})
	m, _ = send(t, m, "enter")
	m, _ = send(t, m, "enter")
	m = apply(m, detailLoadedMsg{detail: sampleDetail()})
	var cmd tea.Cmd
	m, cmd = send(t, m, "e")
	m = drainBatch(t, m, cmd)
	if m.editFocus != 0 {
		t.Fatalf("focus = %d", m.editFocus)
	}
	m, _ = send(t, m, "tab")
	m, _ = send(t, m, "tab")
	m, _ = send(t, m, "tab") // focus 3 start date
	m, _ = send(t, m, "2026-01-15")
	m, _ = send(t, m, "tab") // focus 4 due date
	m, _ = send(t, m, "2026-02-20")
	m, _ = send(t, m, "tab") // focus 5 stage
	m, _ = send(t, m, "down")
	m, _ = send(t, m, "down") // stage 2
	if v := m.renderString(); !strings.Contains(v, "Start date: [2026-01-15]") || !strings.Contains(v, "Due date: [2026-02-20]") || !strings.Contains(v, "Stage: [2]") {
		t.Fatalf("edit bar missing dates/stage:\n%s", v)
	}
	_, cmd = send(t, m, "enter")
	if cmd == nil {
		t.Fatal("Enter should save")
	}
	m = apply(m, cmd())
	if gotStart == nil || *gotStart != "2026-01-15" || gotDue == nil || *gotDue != "2026-02-20" || gotStage == nil || *gotStage != 2 {
		t.Errorf("saved start=%v due=%v stage=%v", gotStart, gotDue, gotStage)
	}
	if m.detailMode != detailBrowse {
		t.Errorf("mode = %v, want browse", m.detailMode)
	}
}

func TestEditInvalidDateBlocksSave(t *testing.T) {
	called := false
	m, _, _ := metaModel(t, func(context.Context, string, string, string, *string, string, *string, *string, *int) (api.Issue, error) {
		called = true
		return api.Issue{}, nil
	})
	m, _ = send(t, m, "enter")
	m, _ = send(t, m, "enter")
	m = apply(m, detailLoadedMsg{detail: sampleDetail()})
	m, cmd := send(t, m, "e")
	m = drainBatch(t, m, cmd)
	for i := 0; i < 3; i++ {
		m, _ = send(t, m, "tab")
	}
	m, _ = send(t, m, "2026-13-01")
	m, cmd = send(t, m, "enter")
	if cmd != nil || called || m.detailMode != detailEdit || m.editErr == nil {
		t.Errorf("invalid date: cmd=%v called=%v mode=%v err=%v", cmd != nil, called, m.detailMode, m.editErr)
	}
}

func TestEditLabelsAndPropertyPersist(t *testing.T) {
	m, labelCalls, propCalls := metaModel(t, func(_ context.Context, id, status, priority string, _ *string, _ string, _, _ *string, _ *int) (api.Issue, error) {
		return api.Issue{ID: id, Identifier: "PRIV-1", Status: status, Priority: priority}, nil
	})
	m, _ = send(t, m, "enter")
	m, _ = send(t, m, "enter")
	m = apply(m, detailLoadedMsg{detail: sampleDetail()})
	var cmd tea.Cmd
	m, cmd = send(t, m, "e")
	m = drainBatch(t, m, cmd)
	if len(m.editLabels) != 2 || !m.editLabelSel["l1"] || m.editLabelSel["l2"] {
		t.Fatalf("meta load: labels=%+v sel=%v", m.editLabels, m.editLabelSel)
	}
	for i := 0; i < 6; i++ { // focus 6 labels
		m, _ = send(t, m, "tab")
	}
	m, _ = send(t, m, "down") // cursor -> l2
	m, _ = send(t, m, " ")    // toggle l2 on
	m, _ = send(t, m, "tab")  // focus 7 property
	m, _ = send(t, m, "3")    // Effort = 3 (number)
	m, cmd = send(t, m, "enter")
	if cmd == nil {
		t.Fatal("Enter should save")
	}
	m, cmd = func() (Model, tea.Cmd) { m2, c := m.Update(cmd()); return m2.(Model), c }()
	if cmd != nil {
		m = apply(m, cmd()) // extras
	}
	if len(*labelCalls) != 1 || (*labelCalls)[0] != "l1,l2" {
		t.Fatalf("label calls = %v, want [l1,l2]", *labelCalls)
	}
	if (*propCalls)["p1"] != float64(3) {
		t.Errorf("prop calls = %v, want p1=3", *propCalls)
	}
	if m.detailMode != detailBrowse {
		t.Errorf("mode = %v after extras, want browse", m.detailMode)
	}
}

func TestDetailShowsDatesStageLabels(t *testing.T) {
	d := sampleDetail()
	d.Issue.StartDate, d.Issue.DueDate = strptr("2026-01-02"), strptr("2026-03-04")
	st := 2
	d.Issue.Stage = &st
	d.Issue.Labels = []api.Label{{ID: "l1", Name: "bug"}}
	d.Issue.Properties = map[string]any{"p1": float64(3)}
	m := detailModel(t, d, nil)
	v := m.renderString()
	for _, want := range []string{"start 2026-01-02", "Stage: 2", "Labels: bug", "Property p1: 3"} {
		if !strings.Contains(v, want) {
			t.Errorf("detail missing %q:\n%s", want, v)
		}
	}
}
