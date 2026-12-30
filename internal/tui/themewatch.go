package tui

import (
	"os"

	tea "charm.land/bubbletea/v2"
	"tuios.dev/swatch"
	"tuios.dev/swatch/termconfig"
)

// themeChangedMsg is sent when the  file changes.
type themeChangedMsg struct{ watcher *swatch.Watcher }

func themeWatchCmd() tea.Cmd {
	path := os.Getenv("MULTICATUI_THEME")
	if path == "" {
		return nil
	}
	w, err := swatch.Watch(termconfig.Source(path))
	if err != nil {
		return nil
	}
	return func() tea.Msg {
		select {
		case _, ok := <-w.Changes():
			if !ok {
				return nil
			}
			return themeChangedMsg{watcher: w}
		}
	}
}
