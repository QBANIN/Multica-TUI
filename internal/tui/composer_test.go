package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
)

func writeFile(t *testing.T, name string, size int) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, make([]byte, size), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func composerModel(t *testing.T, upload UploadFunc, post PostCommentFunc) Model {
	t.Helper()
	if upload == nil {
		upload = func(_ context.Context, path, _ string) (api.Attachment, error) {
			return api.Attachment{ID: "att-" + filepath.Base(path), Filename: filepath.Base(path), ContentType: "application/octet-stream"}, nil
		}
	}
	if post == nil {
		post = func(_ context.Context, _, body string, ids []string) (api.Comment, error) {
			return api.Comment{ID: "c9", Body: body, UpdatedAt: "2026-12-23T12:00:00Z"}, nil
		}
	}
	m := newModelWithDetail(fakeFetch(sampleIssues(), nil),
		func(context.Context, string) (Detail, error) { return sampleDetail(), nil }, post, "", newStyles(false), false)
	m.upload = upload
	m = apply(m, tea.WindowSizeMsg{Width: 120, Height: 24})
	m = apply(m, issuesLoadedMsg{issues: sampleIssues()})
	m, _ = send(t, m, "2")
	m, _ = send(t, m, "enter")
	m, _ = send(t, m, "enter") // promote floating detail
	m = apply(m, detailLoadedMsg{detail: sampleDetail()})
	m, _ = send(t, m, "c")
	return m
}

func paste(m Model, s string) Model {
	m2, _ := m.Update(keyMsg{s: s, text: s, paste: true})
	return m2.(Model)
}

func TestComposerPasteTextAndMultiline(t *testing.T) {
	m := composerModel(t, nil, nil)
	m = paste(m, "hello q\nsecond line")
	if m.composer.Value() != "hello q\nsecond line" {
		t.Fatalf("paste value = %q", m.composer.Value())
	}
	if len(m.attach.Chips) != 0 {
		t.Fatalf("text paste should not attach: %+v", m.attach.Chips)
	}
}

func TestComposerPasteFilePathAttaches(t *testing.T) {
	m := composerModel(t, nil, nil)
	p := writeFile(t, "shot.png", 12)
	m = paste(m, p)
	if len(m.attach.Chips) != 1 || m.attach.Chips[0].Name != "shot.png" || m.composer.Value() != "" {
		t.Fatalf("paste path: chips=%+v value=%q", m.attach.Chips, m.composer.Value())
	}
	if !strings.Contains(m.renderString(), "[img] shot.png") {
		t.Errorf("chip not rendered:\n%s", m.renderString())
	}
	// Duplicate paste is rejected, composer stays open.
	m = paste(m, p)
	if len(m.attach.Chips) != 1 || m.detailMode != detailComposer || !strings.Contains(m.renderString(), "duplicate") {
		t.Fatalf("duplicate paste: %+v mode=%v\n%s", m.attach.Chips, m.detailMode, m.renderString())
	}
}

func TestComposerAttachRemoveOversizeInvalid(t *testing.T) {
	m := composerModel(t, nil, nil)
	p := writeFile(t, "a.txt", 5)
	if err := m.attach.Add(p); err != nil {
		t.Fatal(err)
	}
	if err := m.attach.Add(filepath.Join(t.TempDir(), "missing.txt")); err == nil {
		t.Error("missing file should be rejected")
	}
	if err := m.attach.Add(t.TempDir()); err == nil {
		t.Error("directory should be rejected")
	}
	huge := filepath.Join(t.TempDir(), "huge.bin")
	f, _ := os.Create(huge)
	_ = f.Truncate(api.MaxUploadSize + 1)
	_ = f.Close()
	if err := m.attach.Add(huge); err == nil || !strings.Contains(err.Error(), "limit") {
		t.Errorf("oversize err = %v", err)
	}
	if len(m.attach.Chips) != 1 {
		t.Fatalf("rejections must not add chips: %+v", m.attach.Chips)
	}
	m, _ = send(t, m, "up")
	m, _ = send(t, m, "x")
	if len(m.attach.Chips) != 0 {
		t.Fatalf("x in chip focus should remove chip: %+v", m.attach.Chips)
	}
}

func TestComposerEmptySendBlockedAndCancelDiscards(t *testing.T) {
	m := composerModel(t, nil, nil)
	m, _ = send(t, m, "ctrl+s")
	if m.detailMode != detailComposer || !strings.Contains(m.renderString(), "Nothing to send") {
		t.Fatalf("empty send should stay: mode=%v\n%s", m.detailMode, m.renderString())
	}
	// Attachment-only send is allowed; Esc with only chips asks discard.
	m = paste(m, writeFile(t, "only.txt", 3))
	m, _ = send(t, m, "esc")
	if m.detailMode != detailDiscard {
		t.Fatalf("Esc with chip should ask discard, mode=%v", m.detailMode)
	}
	m, _ = send(t, m, "y")
	if m.detailMode != detailBrowse || len(m.attach.Chips) != 0 || m.composer.Value() != "" {
		t.Fatalf("y should discard all: mode=%v chips=%+v", m.detailMode, m.attach.Chips)
	}
}

func TestComposerSendUploadsThenPosts(t *testing.T) {
	var order []string
	var gotIDs []string
	m := composerModel(t,
		func(_ context.Context, path, id string) (api.Attachment, error) {
			order = append(order, "upload:"+filepath.Base(path)+":"+id)
			return api.Attachment{ID: "att-" + filepath.Base(path), Filename: filepath.Base(path), ContentType: "image/png"}, nil
		},
		func(_ context.Context, _, body string, ids []string) (api.Comment, error) {
			order = append(order, "post:"+body)
			gotIDs = ids
			return api.Comment{ID: "c9", Body: body}, nil
		})
	m = paste(m, writeFile(t, "one.png", 4))
	m = paste(m, writeFile(t, "two.txt", 4))
	m, _ = send(t, m, "h")
	m, cmd := send(t, m, "ctrl+s")
	if !m.uploading || cmd == nil {
		t.Fatalf("send with chips should upload first: uploading=%v", m.uploading)
	}
	// Drain upload -> upload -> post chain.
	for cmd != nil {
		var mm tea.Model
		mm, cmd = m.Update(cmd())
		m = mm.(Model)
	}
	if len(m.comments) != 3 || m.detailMode != detailBrowse {
		t.Fatalf("posted: comments=%d mode=%v order=%v", len(m.comments), m.detailMode, order)
	}
	if len(order) != 3 || order[0] != "upload:one.png:1" || order[2] != "post:h" {
		t.Errorf("order = %v", order)
	}
	if len(gotIDs) != 2 || gotIDs[0] != "att-one.png" || gotIDs[1] != "att-two.txt" {
		t.Errorf("attachment_ids = %v", gotIDs)
	}
}

func TestComposerUploadFailureKeepsComposer(t *testing.T) {
	m := composerModel(t, func(context.Context, string, string) (api.Attachment, error) {
		return api.Attachment{}, errors.New("boom")
	}, nil)
	m = paste(m, writeFile(t, "x.png", 4))
	m, cmd := send(t, m, "ctrl+s")
	m = apply(m, cmd())
	if m.detailMode != detailComposer || len(m.attach.Chips) != 1 || m.attach.Chips[0].Status != chipFailed || !strings.Contains(m.renderString(), "Upload failed") {
		t.Fatalf("failed upload: mode=%v chips=%+v\n%s", m.detailMode, m.attach.Chips, m.renderString())
	}
}

func TestComposerPickerAndClipboard(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "note.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	entries, err := ListPicker(dir)
	if err != nil {
		t.Fatal(err)
	}
	// sub/ first, then note.txt; no hidden, no ".." assertion beyond presence.
	if len(entries) < 3 || entries[0].Name != ".." || !entries[1].IsDir || entries[1].Name != "sub" {
		t.Fatalf("picker order = %+v", entries)
	}
	m := composerModel(t, nil, nil)
	m.pickerDir = dir
	m, _ = send(t, m, "ctrl+a")
	if !m.picker {
		t.Fatal("a should open picker")
	}
	m, _ = send(t, m, "esc")
	if m.picker {
		t.Fatal("Esc should close picker")
	}
	clip := writeFile(t, "clip.png", 4)
	m.clipboard = func() (string, error) { return clip, nil }
	m, _ = send(t, m, "ctrl+i")
	if len(m.attach.Chips) != 1 || m.attach.Chips[0].Name != "clip.png" {
		t.Fatalf("ctrl+i chip = %+v", m.attach.Chips)
	}
	m.clipboard = func() (string, error) { return "", errors.New("no helper") }
	m, _ = send(t, m, "ctrl+v")
	if !strings.Contains(m.renderString(), "no helper") || m.detailMode != detailComposer {
		t.Fatalf("clipboard error should keep composer:\n%s", m.renderString())
	}
}

func TestComposerMouseChipAndFocus(t *testing.T) {
	m := composerModel(t, nil, nil)
	m = paste(m, writeFile(t, "m.png", 4))
	// Chip row is height-5 (120x24); click selects it.
	m2, _ := m.Update(mouseMsg{Button: tea.MouseLeft, Action: mousePress, X: 5, Y: 19})
	m = m2.(Model)
	if !m.chipFocus || m.attach.ChipCursor != 0 {
		t.Fatalf("chip click: focus=%v cursor=%d", m.chipFocus, m.attach.ChipCursor)
	}
	// Clicking textarea area in browse focuses the composer.
	m = composerModel(t, nil, nil)
	// back to browse
	m, _ = send(t, m, "esc")
	m2, _ = m.Update(mouseMsg{Button: tea.MouseLeft, Action: mousePress, X: 5, Y: 21})
	m = m2.(Model)
	if m.detailMode != detailComposer {
		t.Fatalf("composer click should focus, mode=%v", m.detailMode)
	}
}

func TestComposerTextKeysWithChip(t *testing.T) {
	m := composerModel(t, nil, nil)
	m = paste(m, writeFile(t, "keep.png", 4))
	m, _ = send(t, m, "a")
	m, _ = send(t, m, "x")
	m, _ = send(t, m, "delete")
	if m.composer.Value() != "ax" || len(m.attach.Chips) != 1 {
		t.Fatalf("a/x/Del in text mode: value=%q chips=%+v", m.composer.Value(), m.attach.Chips)
	}
	// Up moves to chips, then x removes.
	m, _ = send(t, m, "up")
	if !m.chipFocus {
		t.Fatal("up should focus chips")
	}
	m, _ = send(t, m, "x")
	if len(m.attach.Chips) != 0 {
		t.Fatalf("x in chip focus should remove: %+v", m.attach.Chips)
	}
	if ExpandPath("~") != os.Getenv("HOME") {
		t.Errorf("ExpandPath(~) = %q", ExpandPath("~"))
	}
	// Discard deletes already-uploaded chips.
	m = composerModel(t, nil, nil)
	m = paste(m, writeFile(t, "up.png", 4))
	m.attach.Chips[0].Status, m.attach.Chips[0].Attachment = chipUploaded, api.Attachment{ID: "att-1"}
	var deleted []string
	m.deleteAttachment = func(_ context.Context, id string) error { deleted = append(deleted, id); return nil }
	m, _ = send(t, m, "esc")
	m, cmd := send(t, m, "y")
	if cmd != nil {
		_ = cmd()
	}
	if len(deleted) != 1 || deleted[0] != "att-1" {
		t.Errorf("deleted = %v", deleted)
	}
}
