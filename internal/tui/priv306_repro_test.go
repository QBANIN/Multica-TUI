package tui

import (
	"context"
	"fmt"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/QBANIN/multicatui/internal/api"
)

// execBounded runs cmd with a deadline so delayed tea.Tick cmds
// (spinner FPS, 5s runs tick) don't block the drain.
func execBounded(cmd tea.Cmd) (tea.Msg, bool) {
	ch := make(chan tea.Msg, 1)
	go func() { ch <- cmd() }()
	select {
	case m := <-ch:
		return m, true
	case <-time.After(150 * time.Millisecond):
		return nil, false
	}
}

// drainBounded executes cmds recursively, counting Update calls and
// stopping (fail) after cap — a self-perpetuating Cmd/Msg cycle must
// fail here, not hang the test.
func drainBounded(t *testing.T, m Model, cmd tea.Cmd, cap int) (Model, int, []string) {
	t.Helper()
	count, seen := 0, []string{}
	var walk func(Model, tea.Cmd) Model
	walk = func(m Model, cmd tea.Cmd) Model {
		if cmd == nil {
			return m
		}
		msg, ok := execBounded(cmd)
		if !ok {
			return m // delayed tick (spinner / 5s runs tick): stop here
		}
		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, c := range batch {
				if c == nil {
					continue
				}
				m = walk(m, c)
			}
			return m
		}
		if msg == nil {
			return m
		}
		seen = append(seen, fmt.Sprintf("%T", msg))
		if len(seen) > 8 {
			seen = seen[len(seen)-8:]
		}
		count++
		if count > cap {
			t.Fatalf("SPIN: >%d Update cycles from one cmd; last msgs %v", cap, seen)
		}
		m2, cmd2 := m.Update(msg)
		return walk(m2.(Model), cmd2)
	}
	return walk(m, cmd), count, seen
}

func TestPriv306DrainInitAllScreens(t *testing.T) {
	// Home init with workspace funcs (wsModel) — spinner.Tick chain.
	m := wsModel(t, 120)
	_, n, _ := drainBounded(t, m, m.Init(), 100)
	t.Logf("home Init drained in %d updates", n)
	// Issues init, dumb off.
	m2 := newModel(fakeFetch(sampleIssues(), nil), "h", newStyles(false), false)
	m2 = apply(m2, tea.WindowSizeMsg{Width: 120, Height: 24})
	_, n, _ = drainBounded(t, m2, m2.Init(), 100)
	t.Logf("issues Init drained in %d updates", n)
}

func TestPriv306DrainDowns(t *testing.T) {
	for _, screen := range []string{"2", "5", "6", "7", "8", "9", "1"} {
		m := wsModel(t, 120)
		m, cmd := send(t, m, screen)
		m, _, _ = drainBounded(t, m, cmd, 200)
		for i := 0; i < 10; i++ {
			var c tea.Cmd
			m, c = send(t, m, "down")
			m, _, _ = drainBounded(t, m, c, 200)
		}
		t.Logf("screen %s: downs drained ok, cursor=%d wsCursor=%d", screen, m.cursor, m.wsCursor)
	}
}

func TestPriv306DrainRunsTickAndSpinner(t *testing.T) {
	m := wsModel(t, 120)
	m, cmd := send(t, m, "8") // Runs
	m, _, _ = drainBounded(t, m, cmd, 200)
	m2, c := m.Update(runsTickMsg{})
	m2, n, _ := drainBounded(t, m2.(Model), c, 200)
	t.Logf("runsTick drained in %d", n)
	// notif-enabled wsLoaded with finished runs
	m3 := wsModel(t, 120)
	m3.notifCfg.Enabled, m3.notifCfg.RunFinished = true, true
	_, n, _ = drainBounded(t, m3, m3.Init(), 200)
	t.Logf("notif home Init drained in %d", n)
	_ = context.Background()
	_ = api.Run{}
}
