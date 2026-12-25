package tui

import (
	"context"
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

func docsModel(t *testing.T) Model {
	t.Helper()
	m := wsModel(t, 120)
	pos := func(v float64) *float64 { return &v }
	m = m.WithDocs(
		func(context.Context) (api.DocTree, error) {
			return api.DocTree{
				Folders: []api.DocFolder{{ID: "f1", Title: "Guides", Position: pos(1)}},
				Docs: []api.DocSummary{
					{ID: "d1", Title: "Getting started", FolderID: strPtr("f1"), Position: pos(1)},
					{ID: "d2", Title: "Root doc", Position: pos(2)},
				},
			}, nil
		},
		func(context.Context, string) (api.Doc, error) {
			return api.Doc{DocSummary: api.DocSummary{ID: "d1", Title: "Getting started", Revision: 3}, Content: "# Hello"}, nil
		},
		func(context.Context, api.CreateDocRequest) (api.Doc, error) {
			return api.Doc{DocSummary: api.DocSummary{ID: "d3", Title: "New"}}, nil
		},
		func(context.Context, string, api.UpdateDocRequest) (api.Doc, error) {
			return api.Doc{DocSummary: api.DocSummary{ID: "d1", Title: "Edited"}}, nil
		},
		func(context.Context, string, *string) (api.DocSummary, error) { return api.DocSummary{ID: "d1"}, nil },
		func(context.Context, string) error { return nil },
		func(context.Context, string) ([]api.DocComment, error) {
			return []api.DocComment{{ID: "c1", Content: "Nice doc", AuthorType: "agent"}}, nil
		},
		func(context.Context, string, api.CreateDocCommentRequest) (api.DocComment, error) {
			return api.DocComment{ID: "c2"}, nil
		},
		func(context.Context, string, string, bool) (api.DocComment, error) {
			return api.DocComment{ID: "c1"}, nil
		},
		func(context.Context, string, string) error { return nil },
		func(context.Context, string) ([]api.DocVersion, error) {
			return []api.DocVersion{{Number: 3}, {Number: 2}}, nil
		},
		func(context.Context, string, int) (api.DocVersion, error) {
			return api.DocVersion{Number: 2, Content: "old"}, nil
		},
		func(context.Context, api.CreateDocFolderRequest) (api.DocFolder, error) {
			return api.DocFolder{ID: "f2"}, nil
		},
		func(context.Context, string, string) (api.DocFolder, error) { return api.DocFolder{ID: "f1"}, nil },
		func(context.Context, string, *string) (api.DocFolder, error) {
			return api.DocFolder{ID: "f1"}, nil
		},
		func(context.Context, string) error { return nil },
		func(context.Context, api.ReorderDocTreeRequest) error { return nil },
	)
	return m
}

func TestDocsTreeAndDetail(t *testing.T) {
	m := docsModel(t)
	m2, cmd := m.gotoScreen(ScreenDocs)
	m = drain(t, m2, cmd)
	if len(m.wsDocFolders) != 1 || len(m.wsDocs) != 2 {
		t.Fatalf("tree: folders=%d docs=%d err=%v", len(m.wsDocFolders), len(m.wsDocs), m.wsErr)
	}
	if v := m.renderString(); !strings.Contains(v, "Guides") || !strings.Contains(v, "Getting started") {
		t.Errorf("tree view missing:\n%s", v)
	}
	m = wsGo(t, m, "j")
	m = wsGo(t, m, "enter")
	if m.wsMode != wsDocDetail || m.wsDoc.Title != "Getting started" {
		t.Fatalf("detail: mode=%v doc=%+v", m.wsMode, m.wsDoc)
	}
	if v := m.renderString(); !strings.Contains(v, "# Hello") {
		t.Errorf("detail view missing content:\n%s", v)
	}
}

func TestDocsNewAndComments(t *testing.T) {
	m := docsModel(t)
	m2, cmd := m.gotoScreen(ScreenDocs)
	m = drain(t, m2, cmd)
	m = wsGo(t, m, "n")
	if m.wsMode != wsDocForm {
		t.Fatalf("n mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "New doc")
	m = wsGo(t, m, "ctrl+s")
	if m.wsMode != wsList || m.wsNotice != "Doc created" {
		t.Fatalf("create: mode=%v notice=%q", m.wsMode, m.wsNotice)
	}
	m = wsGo(t, m, "j")
	m = wsGo(t, m, "enter")
	m = wsGo(t, m, "c")
	if m.wsMode != wsDocComments || len(m.wsDocComments) != 1 {
		t.Fatalf("comments: mode=%v n=%d", m.wsMode, len(m.wsDocComments))
	}
}

func TestDocsHistory(t *testing.T) {
	m := docsModel(t)
	m2, cmd := m.gotoScreen(ScreenDocs)
	m = drain(t, m2, cmd)
	m = wsGo(t, m, "j")
	m = wsGo(t, m, "enter")
	m = wsGo(t, m, "h")
	if m.wsMode != wsDocHistory || len(m.wsDocVersions) != 2 {
		t.Fatalf("history: mode=%v n=%d", m.wsMode, len(m.wsDocVersions))
	}
	m = wsGo(t, m, "j")
	m = wsGo(t, m, "enter")
	if m.wsMode != wsDocVersion || m.wsDocVersion.Content != "old" {
		t.Fatalf("version: mode=%v %+v", m.wsMode, m.wsDocVersion)
	}
}

func TestDocsEscAndScroll(t *testing.T) {
	m := docsModel(t)
	m2, cmd := m.gotoScreen(ScreenDocs)
	m = drain(t, m2, cmd)
	m = wsGo(t, m, "j")
	m = wsGo(t, m, "enter")
	if m.wsMode != wsDocDetail {
		t.Fatalf("mode = %v", m.wsMode)
	}
	for range 20 {
		m = wsGo(t, m, "down")
	}
	m = wsGo(t, m, "esc")
	if m.wsMode != wsList {
		t.Fatalf("esc from detail: mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "j")
	m = wsGo(t, m, "enter")
	m = wsGo(t, m, "h")
	m = wsGo(t, m, "j")
	if m.wsCursor != 1 {
		t.Fatalf("j in history: cursor = %d", m.wsCursor)
	}
	m = wsGo(t, m, "enter")
	if m.wsMode != wsDocVersion {
		t.Fatalf("version mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "esc")
	if m.wsMode != wsDocHistory {
		t.Fatalf("esc from version: mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "esc")
	if m.wsMode != wsDocDetail {
		t.Fatalf("esc from history: mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "c")
	if m.wsMode != wsDocComments {
		t.Fatalf("comments mode = %v", m.wsMode)
	}
	m = wsGo(t, m, "esc")
	if m.wsMode != wsDocDetail {
		t.Fatalf("esc from comments: mode = %v", m.wsMode)
	}
}

func TestLoomWSGoldenDocs(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	for _, tc := range []struct {
		name          string
		width, height int
		dumb          bool
	}{
		{"80x24", 80, 24, false}, {"40x20", 40, 20, false}, {"120x35", 120, 35, false}, {"80x24-dumb", 80, 24, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := docsModel(t)
			if tc.dumb {
				m.dumb = true
			}
			m2, cmd := m.gotoScreen(ScreenDocs)
			m = drain(t, m2, cmd)
			m = apply(m, tea.WindowSizeMsg{Width: tc.width, Height: tc.height})
			got := strings.TrimPrefix(stripANSIForTest(m.renderString()), "\x1b[2J\x1b[H")
			path := "testdata/golden/docs-list-" + tc.name + ".txt"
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
