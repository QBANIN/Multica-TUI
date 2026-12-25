package tui

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

var errSkillsDelete = errors.New("boom")

func skillModel(t *testing.T) Model {
	t.Helper()
	m := wsModel(t, 120)
	skills := []api.SkillSummary{{ID: "s1", Name: "Deploy", Description: "Ship it", Visibility: "workspace"}}
	detail := api.Skill{SkillSummary: skills[0], Content: "# Deploy"}
	m = m.WithSkills(
		func(context.Context) ([]api.SkillSummary, error) { return skills, nil },
		func(context.Context, string) (api.Skill, error) { return detail, nil },
		func(_ context.Context, req api.CreateSkillRequest) (api.Skill, error) {
			return api.Skill{SkillSummary: api.SkillSummary{ID: "s2", Name: req.Name}}, nil
		},
		func(context.Context, string, api.UpdateSkillRequest) (api.Skill, error) { return detail, nil },
		func(context.Context, string) error { return nil },
		func(context.Context, api.ImportSkillRequest) (api.SkillImportResult, error) {
			return api.SkillImportResult{Status: "created", Skill: &api.Skill{SkillSummary: api.SkillSummary{ID: "s3"}}}, nil
		},
		func(context.Context, string) (api.Skill, error) { return detail, nil },
		func(context.Context, string) ([]api.SkillVersionSummary, error) {
			return []api.SkillVersionSummary{{ID: "v2", SkillID: "s1", Version: 2, Name: "Deploy", Source: "update"}}, nil
		},
		func(context.Context, string, int) (api.SkillVersion, error) {
			return api.SkillVersion{SkillVersionSummary: api.SkillVersionSummary{Version: 2, Source: "update"}, Content: "old body"}, nil
		},
		func(context.Context, string, int) (api.Skill, error) { return detail, nil },
	)
	// Skills is not a rail digit; reach it directly (gotoScreen).
	// Single-step drain: full drain follows tea.Tick(5s) chains (~15s).
	m, cmd := m.gotoScreen(ScreenSkills)
	if cmd != nil {
		if msg := cmd(); msg != nil {
			m2, _ := m.Update(msg)
			m = m2.(Model)
		}
	}
	if m.currentScreen != ScreenSkills {
		t.Fatalf("screen = %q", m.currentScreen)
	}
	return m
}

// skillDrain sends one key and drains its (async fetch) cmd.
func skillDrain(t *testing.T, m Model, key string) Model {
	t.Helper()
	m2, cmd := send(t, m, key)
	return drain(t, m2, cmd)
}

// skillKey sends one key without draining follow-up cmds (textarea
// blink ticks would block drain ~15s per test).
func skillKey(t *testing.T, m Model, key string) Model {
	t.Helper()
	m2, _ := send(t, m, key)
	return m2
}

func TestSkillsListDetailVersions(t *testing.T) {
	m := skillModel(t)
	if len(m.wsSkills) != 1 {
		t.Fatalf("skills = %v err=%v", m.wsSkills, m.wsErr)
	}
	m = skillDrain(t, m, "enter")
	if m.wsMode != wsSkillDetail || m.wsSkill.Name != "Deploy" || len(m.wsSkillVersions) != 1 {
		t.Fatalf("detail mode=%v skill=%+v versions=%v", m.wsMode, m.wsSkill, m.wsSkillVersions)
	}
	if v := m.renderString(); !strings.Contains(v, "# Deploy") {
		t.Errorf("detail view missing content:\n%s", v)
	}
	m = skillDrain(t, m, "v")
	if m.wsMode != wsSkillVersions {
		t.Fatalf("mode = %v", m.wsMode)
	}
	m = skillDrain(t, m, "enter")
	if m.wsMode != wsSkillVersionDetail || m.wsSkillVersion.Content != "old body" {
		t.Fatalf("version detail mode=%v version=%+v", m.wsMode, m.wsSkillVersion)
	}
	m = skillDrain(t, m, "r")
	m = skillDrain(t, m, "y")
	if m.wsMode != wsSkillDetail || m.wsNotice != "Restored version 2" {
		t.Fatalf("after restore mode=%v notice=%q", m.wsMode, m.wsNotice)
	}
}

func TestSkillsCreateAndImport(t *testing.T) {
	m := skillModel(t)
	m = skillDrain(t, m, "n")
	if m.wsMode != wsSkillForm {
		t.Fatalf("mode = %v", m.wsMode)
	}
	for _, r := range "NewSkill" {
		m = skillKey(t, m, string(r))
	}
	m = skillDrain(t, m, "ctrl+s")
	if m.wsMode != wsList || len(m.wsSkills) != 1 {
		t.Fatalf("after create mode=%v skills=%v err=%v", m.wsMode, m.wsSkills, m.skillFormErr)
	}
	m = skillDrain(t, m, "i")
	if m.wsMode != wsSkillImport {
		t.Fatalf("mode = %v", m.wsMode)
	}
	for _, r := range "https://example.com/s" {
		m = skillKey(t, m, string(r))
	}
	m = skillDrain(t, m, "ctrl+s")
	if m.wsMode != wsList || m.wsNotice != "Skill imported" {
		t.Fatalf("after import mode=%v notice=%q", m.wsMode, m.wsNotice)
	}
}

func TestSkillsDeleteConfirm(t *testing.T) {
	m := skillModel(t)
	m = skillDrain(t, m, "d")
	if m.wsMode != wsSkillConfirm {
		t.Fatalf("mode = %v", m.wsMode)
	}
	m = skillDrain(t, m, "y")
	if m.wsMode != wsList || m.wsNotice != "Skill deleted" {
		t.Fatalf("after delete mode=%v notice=%q", m.wsMode, m.wsNotice)
	}
}

func TestSkillsEmptyName(t *testing.T) {
	m := skillModel(t)
	m = skillDrain(t, m, "n")
	m = skillDrain(t, m, "ctrl+s")
	if m.skillFormErr == nil {
		t.Fatal("empty name should error")
	}
}

func TestSkillsEditRefreshAndDeleteError(t *testing.T) {
	m := skillModel(t)
	m = skillDrain(t, m, "enter")
	if m.wsMode != wsSkillDetail {
		t.Fatalf("mode = %v", m.wsMode)
	}
	m = skillDrain(t, m, "e")
	if m.wsMode != wsSkillForm || m.skillName.Value() != "Deploy" {
		t.Fatalf("edit mode=%v name=%q", m.wsMode, m.skillName.Value())
	}
	m = skillDrain(t, m, "ctrl+s")
	if m.wsMode != wsSkillDetail || m.wsNotice != "Skill updated" {
		t.Fatalf("after edit mode=%v notice=%q err=%v", m.wsMode, m.wsNotice, m.skillFormErr)
	}
	m = skillDrain(t, m, "u")
	if m.wsNotice != "Skill refreshed" {
		t.Fatalf("refresh notice=%q", m.wsNotice)
	}
}

func TestSkillsDeleteErrorVisible(t *testing.T) {
	m := wsModel(t, 120)
	m = m.WithSkills(
		func(context.Context) ([]api.SkillSummary, error) {
			return []api.SkillSummary{{ID: "s1", Name: "Deploy"}}, nil
		},
		func(context.Context, string) (api.Skill, error) {
			return api.Skill{SkillSummary: api.SkillSummary{ID: "s1", Name: "Deploy"}}, nil
		},
		func(context.Context, api.CreateSkillRequest) (api.Skill, error) { return api.Skill{}, nil },
		func(context.Context, string, api.UpdateSkillRequest) (api.Skill, error) { return api.Skill{}, nil },
		func(context.Context, string) error { return errSkillsDelete },
		func(context.Context, api.ImportSkillRequest) (api.SkillImportResult, error) {
			return api.SkillImportResult{}, nil
		},
		func(context.Context, string) (api.Skill, error) { return api.Skill{}, nil },
		func(context.Context, string) ([]api.SkillVersionSummary, error) { return nil, nil },
		func(context.Context, string, int) (api.SkillVersion, error) { return api.SkillVersion{}, nil },
		func(context.Context, string, int) (api.Skill, error) { return api.Skill{}, nil },
	)
	m, cmd := m.gotoScreen(ScreenSkills)
	m = drain(t, m, cmd)
	m = skillDrain(t, m, "d")
	m = skillDrain(t, m, "y")
	if m.wsMode != wsSkillConfirm || m.wsDetailErr == nil || !strings.Contains(m.renderString(), "boom") {
		t.Fatalf("delete error mode=%v err=%v view:\n%s", m.wsMode, m.wsDetailErr, m.renderString())
	}
}

func TestSkillsEmptyList(t *testing.T) {
	m := wsModel(t, 120)
	m = m.WithSkills(
		func(context.Context) ([]api.SkillSummary, error) { return nil, nil },
		func(context.Context, string) (api.Skill, error) { return api.Skill{}, nil },
		func(context.Context, api.CreateSkillRequest) (api.Skill, error) { return api.Skill{}, nil },
		func(context.Context, string, api.UpdateSkillRequest) (api.Skill, error) { return api.Skill{}, nil },
		func(context.Context, string) error { return nil },
		func(context.Context, api.ImportSkillRequest) (api.SkillImportResult, error) {
			return api.SkillImportResult{}, nil
		},
		func(context.Context, string) (api.Skill, error) { return api.Skill{}, nil },
		func(context.Context, string) ([]api.SkillVersionSummary, error) { return nil, nil },
		func(context.Context, string, int) (api.SkillVersion, error) { return api.SkillVersion{}, nil },
		func(context.Context, string, int) (api.Skill, error) { return api.Skill{}, nil },
	)
	m, cmd := m.gotoScreen(ScreenSkills)
	m = drain(t, m, cmd)
	if !strings.Contains(m.renderString(), "No skills yet") {
		t.Errorf("empty view:\n%s", m.renderString())
	}
}

func TestSkillsGolden(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	for _, tc := range []struct {
		name          string
		keys          []string
		width, height int
	}{
		{"skills-list-120x35", nil, 120, 35},
		{"skills-detail-80x24", []string{"enter"}, 80, 24},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := skillModel(t)
			for _, k := range tc.keys {
				m = skillDrain(t, m, k)
			}
			m = apply(m, tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			got := strings.TrimPrefix(stripANSIForTest(m.renderString()), "\x1b[2J\x1b[H")
			path := "testdata/golden/" + tc.name + ".txt"
			if *updateGolden {
				if err := os.WriteFile(path, []byte(got+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				return
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("missing golden %s (run with -update): %v", path, err)
			}
			if got+"\n" != string(want) {
				t.Errorf("golden %s mismatch\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
			}
		})
	}
}
