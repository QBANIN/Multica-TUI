package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestMembersSkillsUsageScreens(t *testing.T) {
	cases := []struct {
		screen ScreenID
		setup  func(*Model)
		check  func(t *testing.T, m Model)
	}{
		{
			screen: ScreenMembers,
			setup: func(m *Model) {
				m.wsWorkspaceMembersFn = func(context.Context) ([]api.Member, error) {
					return []api.Member{{ID: "m1", UserID: "u1", Name: "Qba", Email: "qba@example.com", Role: "admin"}}, nil
				}
			},
			check: func(t *testing.T, m Model) {
				if len(m.wsWorkspaceMembers) != 1 || m.wsWorkspaceMembers[0].Name != "Qba" {
					t.Fatalf("members: %+v err=%v", m.wsWorkspaceMembers, m.wsErr)
				}
				if !strings.Contains(m.renderString(), "Qba") || !strings.Contains(m.renderString(), "admin") {
					t.Errorf("members view:\n%s", m.renderString())
				}
			},
		},
		{
			screen: ScreenSkills,
			setup: func(m *Model) {
				m.wsSkillsFn = func(context.Context) ([]api.Skill, error) {
					return []api.Skill{{ID: "s1", Name: "go", Description: "Go skills"}}, nil
				}
			},
			check: func(t *testing.T, m Model) {
				if len(m.wsSkills) != 1 || m.wsSkills[0].Name != "go" {
					t.Fatalf("skills: %+v err=%v", m.wsSkills, m.wsErr)
				}
				if !strings.Contains(m.renderString(), "Go skills") {
					t.Errorf("skills view:\n%s", m.renderString())
				}
			},
		},
		{
			screen: ScreenUsage,
			setup: func(m *Model) {
				m.wsUsageFn = func(context.Context) ([]api.UsageDaily, error) {
					return []api.UsageDaily{{Date: "2026-12-25", Provider: "claude", Model: "opus", InputTokens: 100, OutputTokens: 50, CostUSDTicks: 10000000000}}, nil
				}
			},
			check: func(t *testing.T, m Model) {
				if len(m.wsUsage) != 1 || m.wsUsage[0].TotalTokens() != 150 {
					t.Fatalf("usage: %+v err=%v", m.wsUsage, m.wsErr)
				}
				if !strings.Contains(m.renderString(), "150 tokens") || !strings.Contains(m.renderString(), "$1.0000") {
					t.Errorf("usage view:\n%s", m.renderString())
				}
			},
		},
	}
	for _, tc := range cases {
		t.Run(string(tc.screen), func(t *testing.T) {
			m := wsModel(t, 120)
			tc.setup(&m)
			m.currentScreen = tc.screen
			m2, cmd := m.wsEnterScreen()
			m2 = drain(t, m2, cmd)
			if m2.currentScreen != tc.screen {
				t.Fatalf("screen = %q", m2.currentScreen)
			}
			tc.check(t, m2)
		})
	}
}

func TestMemberSkillUsageRows(t *testing.T) {
	if got := wsMemberRow(api.Member{Name: "Qba", Email: "qba@example.com", Role: "admin"}, 80); !strings.Contains(got, "Qba") || !strings.Contains(got, "[admin]") {
		t.Errorf("member row = %q", got)
	}
	if got := wsSkillRow(api.Skill{Name: "go", Description: "Go skills"}, 80); got != "go · Go skills" {
		t.Errorf("skill row = %q", got)
	}
	if got := wsUsageRow(api.UsageDaily{Date: "2026-12-25", Provider: "claude", InputTokens: 100, OutputTokens: 50, CostUSDTicks: 10000000000}, 80); !strings.Contains(got, "150 tokens") || !strings.Contains(got, "$1.0000") {
		t.Errorf("usage row = %q", got)
	}
}
