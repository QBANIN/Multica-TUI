package tui

import (
	"context"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestMembersSkillsUsageScreens(t *testing.T) {
	t.Run("members", func(t *testing.T) {
		m := wsModel(t, 120)
		m = m.WithMembers(func(context.Context) ([]api.Member, error) {
			return []api.Member{{ID: "m1", UserID: "u1", Name: "Qba", Email: "qba@example.com", Role: "admin"}}, nil
		}, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		m, cmd := m.gotoScreen(ScreenMembers)
		m = drain(t, m, cmd)
		if v := m.renderString(); !strings.Contains(v, "Qba") || !strings.Contains(v, "admin") {
			t.Errorf("members view:\n%s", v)
		}
	})
	t.Run("skills", func(t *testing.T) {
		m := wsModel(t, 120)
		m = m.WithSkills(func(context.Context) ([]api.SkillSummary, error) {
			return []api.SkillSummary{{ID: "s1", Name: "go", Description: "Go skills"}}, nil
		}, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		m, cmd := m.gotoScreen(ScreenSkills)
		m = drain(t, m, cmd)
		if v := m.renderString(); !strings.Contains(v, "Go skills") {
			t.Errorf("skills view:\n%s", v)
		}
	})
	t.Run("usage", func(t *testing.T) {
		m := wsModel(t, 120)
		m = m.WithUsage(func(ctx context.Context, days int) ([]api.UsageDaily, []api.UsageByAgent, []api.UsageBySquad, api.StorageUsage, api.AppCallUsage, error) {
			cost := int64(10000000000)
			return []api.UsageDaily{{Date: "2026-12-25", Provider: "claude", Model: "opus", InputTokens: 100, OutputTokens: 50, CostUSDTicks: &cost}}, nil, nil, api.StorageUsage{}, api.AppCallUsage{}, nil
		})
		m, cmd := m.gotoScreen(ScreenUsage)
		if cmd != nil {
			m2, _ := m.Update(cmd())
			m = m2.(Model)
		}
		if v := m.renderString(); !strings.Contains(v, "in 100") || !strings.Contains(v, "$1.00") {
			t.Errorf("usage view:\n%s", v)
		}
	})
}
