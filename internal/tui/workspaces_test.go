package tui

import (
	"context"
	"errors"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestSlugify(t *testing.T) {
	for in, want := range map[string]string{"Acme Corp!": "acme-corp", "  Team 2 ": "team-2", "---": ""} {
		if got := slugify(in); got != want {
			t.Errorf("slugify(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCreateWorkspaceFormFlow(t *testing.T) {
	var gotReq api.CreateWorkspaceRequest
	m := NewModel(nil, "srv").WithWorkspaceCreate(
		func(ctx context.Context, req api.CreateWorkspaceRequest) (api.Workspace, error) {
			gotReq = req
			return api.Workspace{ID: "w1", Name: req.Name, Slug: req.Slug, IssuePrefix: "ACME"}, nil
		},
		func(m Model, id string) (Model, tea.Cmd) { return m, nil },
	)
	tm, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'w'}})
	m2 := tm.(Model)
	if !m2.wsFormOpen {
		t.Fatal("w did not open form")
	}
	// Type name; slug left empty -> derived on submit.
	for _, r := range "Acme Corp" {
		tm, _ := m2.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		m2 = tm.(Model)
	}
	tm, cmd := m2.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m3 := tm.(Model)
	if cmd == nil {
		t.Fatal("enter returned no cmd")
	}
	msg := cmd().(wsCreatedMsg)
	tm, _ = m3.Update(msg)
	m4 := Model{}
	m4 = tm.(Model)
	if m4.wsFormOpen || m4.wsNotice != "Workspace created: Acme Corp (acme-corp)" {
		t.Fatalf("after create: open=%v notice=%q", m4.wsFormOpen, m4.wsNotice)
	}
	if gotReq.Name != "Acme Corp" || gotReq.Slug != "acme-corp" {
		t.Fatalf("req: %+v", gotReq)
	}
}

func TestCreateWorkspaceValidationAndError(t *testing.T) {
	m := NewModel(nil, "srv").WithWorkspaceCreate(
		func(ctx context.Context, req api.CreateWorkspaceRequest) (api.Workspace, error) {
			return api.Workspace{}, errors.New("slug taken")
		}, nil)
	m2 := m.wsCreateFormCmd()
	// Empty name -> validation error, no cmd.
	if mm, cmd := m2.wsCreateSubmit(); cmd != nil || mm.wsFormErr == nil {
		t.Fatalf("empty name: cmd=%v err=%v", cmd, mm.wsFormErr)
	}
	m2.wsFormName.SetValue("Acme")
	m2.wsFormSlug.SetValue("Bad Slug!")
	if mm, cmd := m2.wsCreateSubmit(); cmd != nil || mm.wsFormErr == nil {
		t.Fatalf("bad slug: cmd=%v err=%v", cmd, mm.wsFormErr)
	}
	m2.wsFormSlug.SetValue("acme")
	_, cmd := m2.wsCreateSubmit()
	tm, _ := m2.Update(cmd().(wsCreatedMsg))
	m3 := tm.(Model)
	if !m3.wsFormOpen || m3.wsFormErr == nil || m3.wsFormErr.Error() != "slug taken" {
		t.Fatalf("error should reopen form: open=%v err=%v", m3.wsFormOpen, m3.wsFormErr)
	}
}
