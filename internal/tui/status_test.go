package tui

import (
	"errors"
	"strings"
	"testing"

	"github.com/QBANIN/multicatui/internal/api"
)

func TestStatusOfflineWhenWorkspaceFetchFails(t *testing.T) {
	m := wsModel(t, 120)
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	if m.statusText() != "online" {
		t.Fatalf("status after issues success = %q, want online", m.statusText())
	}
	m = apply(m, wsLoadedMsg{screen: ScreenAgents, err: &api.APIError{StatusCode: 401, Message: "bad token"}})
	if m.statusText() != "offline" {
		t.Fatalf("status after agents 401 = %q, want offline", m.statusText())
	}
	if v := m.renderString(); !strings.Contains(v, "status: offline") || !strings.Contains(v, "401") {
		t.Fatalf("render missing offline/401:\n%s", v)
	}
}

func TestStatusOfflineOnDeadHost(t *testing.T) {
	m := wsModel(t, 120)
	m = apply(m, issuesLoadedMsg{err: errors.New(`Get "http://127.0.0.1:1/api/issues": dial tcp 127.0.0.1:1: connect: connection refused`)})
	if m.statusText() != "offline" {
		t.Fatalf("status = %q, want offline", m.statusText())
	}
	if got := bannerText(m.err, false, ""); !strings.Contains(got, "connection refused") {
		t.Fatalf("banner = %q, want connection refused", got)
	}
}
