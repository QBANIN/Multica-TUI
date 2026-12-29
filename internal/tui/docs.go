package tui

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Docs screen (PRIV-229, matrix rows #78–80): tree, doc details and
// version history, doc comments, folder CRUD/move/reorder.

type DocTreeFunc func(ctx context.Context) (api.DocTree, error)
type DocFunc func(ctx context.Context, id string) (api.Doc, error)
type CreateDocFunc func(ctx context.Context, req api.CreateDocRequest) (api.Doc, error)
type UpdateDocFunc func(ctx context.Context, id string, req api.UpdateDocRequest) (api.Doc, error)
type MoveDocFunc func(ctx context.Context, id string, folderID *string) (api.DocSummary, error)
type DeleteDocFunc func(ctx context.Context, id string) error
type DocCommentsFunc func(ctx context.Context, docID string) ([]api.DocComment, error)
type CreateDocCommentFunc func(ctx context.Context, docID string, req api.CreateDocCommentRequest) (api.DocComment, error)
type SetDocCommentResolvedFunc func(ctx context.Context, docID, commentID string, resolved bool) (api.DocComment, error)
type DeleteDocCommentFunc func(ctx context.Context, docID, commentID string) error
type DocVersionsFunc func(ctx context.Context, id string) ([]api.DocVersion, error)
type DocVersionFunc func(ctx context.Context, id string, number int) (api.DocVersion, error)
type CreateDocFolderFunc func(ctx context.Context, req api.CreateDocFolderRequest) (api.DocFolder, error)
type RenameDocFolderFunc func(ctx context.Context, id, title string) (api.DocFolder, error)
type MoveDocFolderFunc func(ctx context.Context, id string, parentID *string) (api.DocFolder, error)
type DeleteDocFolderFunc func(ctx context.Context, id string) error
type ReorderDocTreeFunc func(ctx context.Context, req api.ReorderDocTreeRequest) error

func (m Model) WithDocs(tree DocTreeFunc, get DocFunc, create CreateDocFunc, update UpdateDocFunc, move MoveDocFunc, del DeleteDocFunc, comments DocCommentsFunc, createComment CreateDocCommentFunc, resolve SetDocCommentResolvedFunc, delComment DeleteDocCommentFunc, versions DocVersionsFunc, version DocVersionFunc, createFolder CreateDocFolderFunc, renameFolder RenameDocFolderFunc, moveFolder MoveDocFolderFunc, delFolder DeleteDocFolderFunc, reorder ReorderDocTreeFunc) Model {
	m.docTreeFn, m.docGetFn, m.docCreateFn, m.docUpdateFn, m.docMoveFn, m.docDeleteFn = tree, get, create, update, move, del
	m.docCommentsFn, m.docCreateCommentFn, m.docResolveFn, m.docDeleteCommentFn = comments, createComment, resolve, delComment
	m.docVersionsFn, m.docVersionFn = versions, version
	m.docCreateFolderFn, m.docRenameFolderFn, m.docMoveFolderFn, m.docDeleteFolderFn, m.docReorderFn = createFolder, renameFolder, moveFolder, delFolder, reorder
	return m
}

const (
	wsDocDetail wsMode = 800 + iota
	wsDocForm
	wsDocFolderForm
	wsDocConfirm
	wsDocComments
	wsDocCommentForm
	wsDocHistory
	wsDocVersion
	wsDocPick
)

type docLoadedMsg struct {
	tree api.DocTree
	err  error
}
type docDetailMsg struct {
	doc api.Doc
	err error
}
type docCommentsMsg struct {
	comments []api.DocComment
	err      error
}
type docHistoryMsg struct {
	versions []api.DocVersion
	err      error
}
type docVersionMsg struct {
	version api.DocVersion
	err     error
}
type docActionMsg struct {
	err          error
	notice       string
	toList       bool
	refresh      bool // refresh current detail
	refreshList  bool // refresh tree
	refreshExtra bool // refresh comments/history of current doc
}

type docRow struct {
	kind     string // "folder" | "doc"
	folder   api.DocFolder
	doc      api.DocSummary
	depth    int
	parentID *string // folder's parent / doc's folder
}

func strPtrEq(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func sortDocNodes[T interface {
	Pos() *float64
	DocTitle() string
}](items []T) {
	sort.SliceStable(items, func(i, j int) bool {
		pi, pj := items[i].Pos(), items[j].Pos()
		if pi != nil && pj != nil && *pi != *pj {
			return *pi < *pj
		}
		if pi != nil && pj == nil {
			return true
		}
		if pi == nil && pj != nil {
			return false
		}
		return strings.ToLower(items[i].DocTitle()) < strings.ToLower(items[j].DocTitle())
	})
}

func (m Model) docRows() []docRow {
	searching := m.wsSearch != ""
	var out []docRow
	var walk func(parent *string, depth int)
	walk = func(parent *string, depth int) {
		var folders []api.DocFolder
		for _, f := range m.wsDocFolders {
			if strPtrEq(f.ParentID, parent) {
				folders = append(folders, f)
			}
		}
		sortDocNodes(folders)
		for _, f := range folders {
			if searching || !m.docCollapsed[f.ID] {
				out = append(out, docRow{kind: "folder", folder: f, depth: depth, parentID: f.ParentID})
			}
			if !searching && m.docCollapsed[f.ID] {
				continue
			}
			walk(&f.ID, depth+1)
		}
		var docs []api.DocSummary
		for _, d := range m.wsDocs {
			if strPtrEq(d.FolderID, parent) {
				docs = append(docs, d)
			}
		}
		sortDocNodes(docs)
		for _, d := range docs {
			out = append(out, docRow{kind: "doc", doc: d, depth: depth, parentID: d.FolderID})
		}
	}
	walk(nil, 0)
	if !searching {
		return out
	}
	q := strings.ToLower(m.wsSearch)
	keep := map[string]bool{}
	for _, r := range out {
		title := r.folder.Title
		if r.kind == "doc" {
			title = r.doc.Title
		}
		if !strings.Contains(strings.ToLower(title), q) {
			continue
		}
		if r.kind == "folder" {
			keep[r.folder.ID] = true
		} else {
			// Keep the doc and every ancestor folder.
			keep["doc:"+r.doc.ID] = true
			for fid := r.doc.FolderID; fid != nil; {
				keep[*fid] = true
				next := (*string)(nil)
				for _, f := range m.wsDocFolders {
					if f.ID == *fid {
						next = f.ParentID
					}
				}
				fid = next
			}
		}
	}
	var filtered []docRow
	for _, r := range out {
		if r.kind == "folder" {
			if keep[r.folder.ID] {
				filtered = append(filtered, r)
			}
		} else if keep["doc:"+r.doc.ID] {
			filtered = append(filtered, r)
		}
	}
	return filtered
}

func (m Model) docRowTitle(r docRow) string {
	if r.kind == "folder" {
		return r.folder.Title
	}
	return r.doc.Title
}

func (m Model) docCursorRow() (docRow, bool) {
	rows := m.docRows()
	if m.wsCursor < len(rows) {
		return rows[m.wsCursor], true
	}
	return docRow{}, false
}

func (m Model) docListCmd() tea.Cmd {
	f := m.docTreeFn
	return func() tea.Msg {
		if f == nil {
			return docLoadedMsg{err: fmt.Errorf("no doc tree function")}
		}
		tree, err := f(context.Background())
		return docLoadedMsg{tree: tree, err: err}
	}
}

func (m Model) docRefreshList() (Model, tea.Cmd) {
	m.wsMode, m.wsCursor, m.wsOffset, m.wsLoading = wsList, 0, 0, true
	return m, m.docListCmd()
}

func (m Model) applyDocLoaded(msg docLoadedMsg) (Model, tea.Cmd) {
	m.wsLoading, m.wsRefreshing = false, false
	if msg.err != nil {
		m.wsErr, m.wsErrScreen = msg.err, m.currentScreen
		return m, nil
	}
	m.wsFetched = true
	if m.wsErrScreen == m.currentScreen {
		m.wsErr = nil
	}
	m.wsDocFolders, m.wsDocs = msg.tree.Folders, msg.tree.Docs
	if m.wsDocFolders == nil {
		m.wsDocFolders = []api.DocFolder{}
	}
	if m.wsDocs == nil {
		m.wsDocs = []api.DocSummary{}
	}
	m.clampWSList()
	return m, nil
}

func (m Model) docOpen(id string) (Model, tea.Cmd) {
	m.wsMode, m.wsDetailID, m.wsCursor, m.wsScroll, m.wsDetailLoading = wsDocDetail, id, 0, 0, true
	m.docPresence, m.docPresenceErr = false, nil
	f := m.docGetFn
	return m, func() tea.Msg {
		if f == nil {
			return docDetailMsg{err: fmt.Errorf("no doc function")}
		}
		d, err := f(context.Background(), id)
		return docDetailMsg{doc: d, err: err}
	}
}

func (m Model) docOpenComments() (Model, tea.Cmd) {
	m.wsMode, m.wsCursor, m.wsDetailLoading = wsDocComments, 0, true
	f := m.docCommentsFn
	id := m.wsDetailID
	return m, func() tea.Msg {
		if f == nil {
			return docCommentsMsg{err: fmt.Errorf("no doc comments function")}
		}
		cs, err := f(context.Background(), id)
		return docCommentsMsg{comments: cs, err: err}
	}
}

func (m Model) docOpenHistory() (Model, tea.Cmd) {
	m.wsMode, m.wsCursor, m.wsDetailLoading = wsDocHistory, 0, true
	f := m.docVersionsFn
	id := m.wsDetailID
	return m, func() tea.Msg {
		if f == nil {
			return docHistoryMsg{err: fmt.Errorf("no doc versions function")}
		}
		vs, err := f(context.Background(), id)
		return docHistoryMsg{versions: vs, err: err}
	}
}

func (m Model) applyDocAction(msg docActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.wsNotice, m.docSaving = "", false
		m.docFormErr = msg.err
		return m, nil
	}
	m.wsNotice, m.docSaving = msg.notice, false
	switch {
	case msg.toList:
		m.wsMode, m.wsDetailErr = wsList, nil
		return m.docRefreshList()
	case msg.refreshExtra:
		if m.wsMode == wsDocComments {
			m2, c := m.docOpenComments()
			return m2, c
		}
		return m.docOpenHistory()
	case msg.refresh:
		return m.docOpen(m.wsDetailID)
	case msg.refreshList:
		return m.docRefreshList()
	}
	return m, m.docListCmd()
}

func (m Model) docFormCmd(edit bool, d api.Doc, folderID *string) Model {
	m.wsMode, m.docFormEdit, m.docFormID, m.docFormFolder, m.docFormFocus, m.docFormErr = wsDocForm, edit, d.ID, folderID, 0, nil
	nt := textarea.New()
	nt.Placeholder = "Doc title"
	nt.SetValue(d.Title)
	nd := textarea.New()
	nd.Placeholder = "Markdown content"
	nd.SetValue(d.Content)
	m.docTitle, m.docContent = &nt, &nd
	m.docTitle.Focus()
	return m
}

func (m Model) docSubmit() (Model, tea.Cmd) {
	title := strings.TrimSpace(m.docTitle.Value())
	if title == "" {
		m.docFormErr = fmt.Errorf("title is required")
		return m, nil
	}
	m.docSaving = true
	create, update, edit, id := m.docCreateFn, m.docUpdateFn, m.docFormEdit, m.docFormID
	content, folderID, baseRev := strings.TrimSpace(m.docContent.Value()), m.docFormFolder, m.wsDoc.Revision
	return m, func() tea.Msg {
		if edit {
			if update == nil {
				return docActionMsg{err: fmt.Errorf("no update function")}
			}
			_, err := update(context.Background(), id, api.UpdateDocRequest{BaseRevision: baseRev, Title: &title, Content: &content})
			if err != nil {
				return docActionMsg{err: err}
			}
			return docActionMsg{notice: "Doc updated", refresh: true}
		}
		if create == nil {
			return docActionMsg{err: fmt.Errorf("no create function")}
		}
		if _, err := create(context.Background(), api.CreateDocRequest{Title: title, Content: content, FolderID: folderID}); err != nil {
			return docActionMsg{err: err}
		}
		return docActionMsg{notice: "Doc created", toList: true}
	}
}

func (m Model) docFolderFormCmd(edit bool, parentID *string, f api.DocFolder) Model {
	m.wsMode, m.docFolderEdit, m.docFolderID, m.docFolderParent, m.docFormErr = wsDocFolderForm, edit, f.ID, parentID, nil
	nt := textarea.New()
	nt.Placeholder = "Folder title"
	nt.SetValue(f.Title)
	m.docFolderTitle = &nt
	m.docFolderTitle.Focus()
	return m
}

func (m Model) docFolderSubmit() (Model, tea.Cmd) {
	title := strings.TrimSpace(m.docFolderTitle.Value())
	if title == "" {
		m.docFormErr = fmt.Errorf("title is required")
		return m, nil
	}
	m.docSaving = true
	edit, id, parent := m.docFolderEdit, m.docFolderID, m.docFolderParent
	return m, func() tea.Msg {
		var err error
		var notice string
		if edit {
			if m.docRenameFolderFn == nil {
				err = fmt.Errorf("no rename function")
			} else {
				_, err = m.docRenameFolderFn(context.Background(), id, title)
				notice = "Folder renamed"
			}
		} else {
			if m.docCreateFolderFn == nil {
				err = fmt.Errorf("no create folder function")
			} else {
				_, err = m.docCreateFolderFn(context.Background(), api.CreateDocFolderRequest{Title: title, ParentID: parent})
				notice = "Folder created"
			}
		}
		if err != nil {
			return docActionMsg{err: err}
		}
		return docActionMsg{notice: notice, refreshList: true}
	}
}

func (m Model) docConfirmCmd(action, id string) (Model, tea.Cmd) {
	m.wsMode, m.docConfirm, m.docConfirmID = wsDocConfirm, action, id
	return m, nil
}

func (m Model) docDoConfirm() (Model, tea.Cmd) {
	action, id := m.docConfirm, m.docConfirmID
	docID := m.wsDetailID
	return m, func() tea.Msg {
		var err error
		var notice string
		switch action {
		case "delete-doc":
			if m.docDeleteFn == nil {
				err = fmt.Errorf("no delete function")
			} else {
				err, notice = m.docDeleteFn(context.Background(), id), "Doc deleted"
			}
		case "delete-folder":
			if m.docDeleteFolderFn == nil {
				err = fmt.Errorf("no delete folder function")
			} else {
				err, notice = m.docDeleteFolderFn(context.Background(), id), "Folder deleted"
			}
		case "delete-comment":
			if m.docDeleteCommentFn == nil {
				err = fmt.Errorf("no delete comment function")
			} else {
				err, notice = m.docDeleteCommentFn(context.Background(), docID, id), "Comment deleted"
			}
		}
		if err != nil {
			return docActionMsg{err: err}
		}
		if action == "delete-comment" {
			return docActionMsg{notice: notice, refreshExtra: true}
		}
		return docActionMsg{notice: notice, toList: true}
	}
}

func (m Model) docPickCmd(kind, id string) (Model, tea.Cmd) {
	m.wsMode, m.wsCursor, m.docPickKind, m.docPickID = wsDocPick, 0, kind, id
	return m, nil
}

func (m Model) docPickTargets() []struct {
	id    *string
	title string
} {
	var out []struct {
		id    *string
		title string
	}
	out = append(out, struct {
		id    *string
		title string
	}{nil, "(root)"})
	var folders []api.DocFolder
	for _, f := range m.wsDocFolders {
		if m.docPickKind == "folder" && (f.ID == m.docPickID || m.docIsDescendant(f.ID, m.docPickID)) {
			continue
		}
		folders = append(folders, f)
	}
	sortDocNodes(folders)
	for _, f := range folders {
		id := f.ID
		out = append(out, struct {
			id    *string
			title string
		}{&id, f.Title})
	}
	return out
}

func (m Model) docIsDescendant(id, ancestor string) bool {
	for _, f := range m.wsDocFolders {
		if f.ID == id && f.ParentID != nil && *f.ParentID == ancestor {
			return true
		}
		if f.ID == id && f.ParentID != nil {
			return m.docIsDescendant(*f.ParentID, ancestor)
		}
	}
	return false
}

func (m Model) docReorder(row docRow, delta int) (Model, tea.Cmd) {
	kind, parent := row.kind, row.parentID
	var ids []string
	if kind == "folder" {
		var fs []api.DocFolder
		for _, f := range m.wsDocFolders {
			if strPtrEq(f.ParentID, parent) {
				fs = append(fs, f)
			}
		}
		sortDocNodes(fs)
		for _, f := range fs {
			ids = append(ids, f.ID)
		}
	} else {
		var ds []api.DocSummary
		for _, d := range m.wsDocs {
			if strPtrEq(d.FolderID, parent) {
				ds = append(ds, d)
			}
		}
		sortDocNodes(ds)
		for _, d := range ds {
			ids = append(ids, d.ID)
		}
	}
	idx := -1
	if kind == "folder" {
		idx = docIndexOf(ids, row.folder.ID)
	} else {
		idx = docIndexOf(ids, row.doc.ID)
	}
	j := idx + delta
	if idx < 0 || j < 0 || j >= len(ids) {
		return m, nil
	}
	ids[idx], ids[j] = ids[j], ids[idx]
	f := m.docReorderFn
	return m, func() tea.Msg {
		if f == nil {
			return docActionMsg{err: fmt.Errorf("no reorder function")}
		}
		if err := f(context.Background(), api.ReorderDocTreeRequest{Kind: kind, ParentID: parent, OrderedIDs: ids}); err != nil {
			return docActionMsg{err: err}
		}
		return docActionMsg{notice: "Order updated", refreshList: true}
	}
}

func docIndexOf(ids []string, id string) int {
	for i, v := range ids {
		if v == id {
			return i
		}
	}
	return -1
}

func (m Model) docToggle(row docRow) Model {
	if row.kind == "folder" {
		m.docCollapsed[row.folder.ID] = !m.docCollapsed[row.folder.ID]
	}
	return m
}

func (m Model) handleDocKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	switch m.wsMode {
	case wsDocForm:
		if m.docSaving {
			return m, nil, true
		}
		switch key {
		case "tab", "shift+tab":
			if m.docFormFocus == 0 {
				m.docTitle.Blur()
				m.docContent.Focus()
				m.docFormFocus = 1
			} else {
				m.docContent.Blur()
				m.docTitle.Focus()
				m.docFormFocus = 0
			}
			return m, nil, true
		case "ctrl+s":
			m2, c := m.docSubmit()
			return m2, c, true
		case "esc":
			if m.docFormEdit {
				m2, c := m.docOpen(m.docFormID)
				return m2, c, true
			}
			m.wsMode = wsList
			return m, nil, true
		}
		if m.docFormFocus == 0 {
			var cmd tea.Cmd
			m.docTitle, cmd = updTA(m.docTitle, msg)
			return m, cmd, true
		}
		var cmd tea.Cmd
		m.docContent, cmd = updTA(m.docContent, msg)
		return m, cmd, true
	case wsDocFolderForm:
		if m.docSaving {
			return m, nil, true
		}
		switch key {
		case "ctrl+s":
			m2, c := m.docFolderSubmit()
			return m2, c, true
		case "esc":
			if m.docFolderEdit {
				m.wsMode = wsList
			} else {
				m.wsMode = wsList
			}
			return m, nil, true
		}
		var cmd tea.Cmd
		m.docFolderTitle, cmd = updTA(m.docFolderTitle, msg)
		return m, cmd, true
	case wsDocConfirm:
		switch key {
		case "y":
			m2, c := m.docDoConfirm()
			return m2, c, true
		case "n", "esc":
			if m.docConfirm == "delete-comment" {
				m2, c := m.docOpenComments()
				return m2, c, true
			}
			m.wsMode = wsList
		}
		return m, nil, true
	case wsDocComments:
		switch key {
		case "esc", "b", "q", "tab", "shift+tab":
			return m, nil, false
		case "up", "k":
			if m.wsCursor > 0 {
				m.wsCursor--
			}
		case "down", "j":
			if m.wsCursor < len(m.wsDocComments)-1 {
				m.wsCursor++
			}
		case "n":
			nt := textarea.New()
			nt.Placeholder = "Comment…"
			m.docCommentBody = &nt
			m.docCommentBody.Focus()
			m.wsMode = wsDocCommentForm
		case "x":
			if m.wsCursor < len(m.wsDocComments) {
				c, docID := m.wsDocComments[m.wsCursor], m.wsDetailID
				f := m.docResolveFn
				return m, func() tea.Msg {
					if f == nil {
						return docActionMsg{err: fmt.Errorf("no resolve function")}
					}
					_, err := f(context.Background(), docID, c.ID, !c.Resolved())
					if err != nil {
						return docActionMsg{err: err}
					}
					return docActionMsg{notice: "Comment updated", refreshExtra: true}
				}, true
			}
		case "d":
			if m.wsCursor < len(m.wsDocComments) {
				m2, c := m.docConfirmCmd("delete-comment", m.wsDocComments[m.wsCursor].ID)
				return m2, c, true
			}
		}
		return m, nil, true
	case wsDocCommentForm:
		switch key {
		case "ctrl+s":
			body := strings.TrimSpace(m.docCommentBody.Value())
			if body == "" {
				m.docFormErr = fmt.Errorf("comment is empty")
				return m, nil, true
			}
			docID, f := m.wsDetailID, m.docCreateCommentFn
			return m, func() tea.Msg {
				if f == nil {
					return docActionMsg{err: fmt.Errorf("no create comment function")}
				}
				if _, err := f(context.Background(), docID, api.CreateDocCommentRequest{Content: body}); err != nil {
					return docActionMsg{err: err}
				}
				return docActionMsg{notice: "Comment added", refreshExtra: true}
			}, true
		case "esc":
			m.wsMode = wsDocComments
			return m, nil, true
		}
		var cmd tea.Cmd
		m.docCommentBody, cmd = updTA(m.docCommentBody, msg)
		return m, cmd, true
	case wsDocHistory:
		switch key {
		case "esc", "b", "q", "tab", "shift+tab":
			return m, nil, false
		case "up", "k":
			if m.wsCursor > 0 {
				m.wsCursor--
			}
		case "down", "j":
			if m.wsCursor < len(m.wsDocVersions)-1 {
				m.wsCursor++
			}
		case "enter":
			if m.wsCursor < len(m.wsDocVersions) {
				v, id := m.wsDocVersions[m.wsCursor], m.wsDetailID
				f := m.docVersionFn
				m.wsMode, m.wsDetailLoading = wsDocVersion, true
				return m, func() tea.Msg {
					if f == nil {
						return docVersionMsg{err: fmt.Errorf("no version function")}
					}
					ver, err := f(context.Background(), id, v.Number)
					return docVersionMsg{version: ver, err: err}
				}, true
			}
		}
		return m, nil, true
	case wsDocPick:
		switch key {
		case "esc", "b", "q", "tab", "shift+tab":
			return m, nil, false
		case "up", "k":
			if m.wsCursor > 0 {
				m.wsCursor--
			}
		case "down", "j":
			if m.wsCursor < len(m.docPickTargets())-1 {
				m.wsCursor++
			}
		case "enter":
			targets := m.docPickTargets()
			if m.wsCursor >= len(targets) {
				return m, nil, true
			}
			target := targets[m.wsCursor].id
			kind, id := m.docPickKind, m.docPickID
			return m, func() tea.Msg {
				var err error
				if kind == "folder" {
					if m.docMoveFolderFn == nil {
						err = fmt.Errorf("no move folder function")
					} else {
						_, err = m.docMoveFolderFn(context.Background(), id, target)
					}
				} else {
					if m.docMoveFn == nil {
						err = fmt.Errorf("no move function")
					} else {
						_, err = m.docMoveFn(context.Background(), id, target)
					}
				}
				if err != nil {
					return docActionMsg{err: err}
				}
				return docActionMsg{notice: "Moved", refreshList: true}
			}, true
		}
		return m, nil, true
	case wsDocDetail:
		switch key {
		case "esc", "b", "q", "tab", "shift+tab":
			return m, nil, false
		case "up", "k":
			if m.wsScroll > 0 {
				m.wsScroll--
			}
		case "down", "j":
			if m.wsScroll < len(m.wsDocLines())-1 {
				m.wsScroll++
			}
		case "e":
			return m.docFormCmd(true, m.wsDoc, nil), nil, true
		case "d":
			m2, c := m.docConfirmCmd("delete-doc", m.wsDetailID)
			return m2, c, true
		case "m":
			m2, c := m.docPickCmd("doc", m.wsDetailID)
			return m2, c, true
		case "c":
			m2, c := m.docOpenComments()
			return m2, c, true
		case "h":
			m2, c := m.docOpenHistory()
			return m2, c, true
		case "p":
			m2, c := m.docTogglePresence()
			return m2, c, true
		}
		return m, nil, true
	case wsDocVersion:
		switch key {
		case "esc", "b", "q", "tab", "shift+tab":
			return m, nil, false
		}
		return m, nil, true
	}
	// List mode.
	row, ok := m.docCursorRow()
	switch key {
	case "up", "k":
		if m.wsCursor > 0 {
			m.wsCursor--
		}
		return m, nil, true
	case "down", "j":
		if m.wsCursor < len(m.docRows())-1 {
			m.wsCursor++
		}
		return m, nil, true
	case "right", "space":
		if ok {
			m = m.docToggle(row)
		}
		return m, nil, true
	case "left":
		if ok && row.kind == "folder" {
			m.docCollapsed[row.folder.ID] = true
		}
		return m, nil, true
	case "enter":
		if !ok {
			return m, nil, true
		}
		if row.kind == "folder" {
			return m.docToggle(row), nil, true
		}
		m2, c := m.docOpen(row.doc.ID)
		return m2, c, true
	case "n":
		var folderID *string
		if ok {
			if row.kind == "folder" {
				folderID = &row.folder.ID
			} else {
				folderID = row.doc.FolderID
			}
		}
		return m.docFormCmd(false, api.Doc{}, folderID), nil, true
	case "f":
		var parent *string
		if ok && row.kind == "folder" {
			parent = &row.folder.ID
		}
		return m.docFolderFormCmd(false, parent, api.DocFolder{}), nil, true
	case "r":
		if ok && row.kind == "folder" {
			return m.docFolderFormCmd(true, nil, row.folder), nil, true
		}
	case "m":
		if !ok {
			return m, nil, true
		}
		if row.kind == "folder" {
			m2, c := m.docPickCmd("folder", row.folder.ID)
			return m2, c, true
		}
		m2, c := m.docPickCmd("doc", row.doc.ID)
		return m2, c, true
	case "d":
		if !ok {
			return m, nil, true
		}
		if row.kind == "folder" {
			m2, c := m.docConfirmCmd("delete-folder", row.folder.ID)
			return m2, c, true
		}
		m2, c := m.docConfirmCmd("delete-doc", row.doc.ID)
		return m2, c, true
	case "J":
		if ok {
			m2, c := m.docReorder(row, 1)
			return m2, c, true
		}
	case "K":
		if ok {
			m2, c := m.docReorder(row, -1)
			return m2, c, true
		}
	}
	return m, nil, false
}

func (m Model) docListLines() []string {
	rows := m.docRows()
	if len(m.wsDocFolders) == 0 && len(m.wsDocs) == 0 {
		return []string{"No docs yet. Press n to create one, f for a folder."}
	}
	if len(rows) == 0 {
		return []string{"No docs match.", "Press c to clear."}
	}
	var lines []string
	for i, r := range rows {
		mark := "  "
		if i == m.wsCursor {
			mark = "> "
		}
		indent := strings.Repeat("  ", r.depth)
		if r.kind == "folder" {
			icon := "▸"
			if !m.docCollapsed[r.folder.ID] {
				icon = "▾"
			}
			lines = append(lines, fmt.Sprintf("%s%s%s %s", mark, indent, icon, r.folder.Title))
		} else {
			lines = append(lines, fmt.Sprintf("%s%s  %s [%d versions]", mark, indent, r.doc.Title, r.doc.VersionCount))
		}
	}
	lines = append(lines, "enter: open/toggle · n new doc · f new folder · r rename · m move · d delete · J/K reorder")
	return lines
}

func (m Model) wsDocLines() []string {
	d := m.wsDoc
	var lines []string
	lines = append(lines, d.Title)
	meta := fmt.Sprintf("revision %d · %d versions · %s", d.Revision, d.VersionCount, d.Visibility)
	if d.UpdatedAt != "" {
		meta += " · updated " + formatUpdated(d.UpdatedAt)
	}
	lines = append(lines, meta, "")
	if pl := m.docPresenceLine(); pl != "" {
		lines = append(lines, pl)
	}
	if strings.TrimSpace(d.Content) == "" {
		lines = append(lines, "(empty)")
	} else {
		lines = append(lines, strings.Split(d.Content, "\n")...)
	}
	lines = append(lines, "", "e edit · d delete · m move · c comments · h history · esc back")
	if m.wsScroll > 0 {
		if m.wsScroll >= len(lines) {
			m.wsScroll = len(lines) - 1
		}
		lines = lines[m.wsScroll:]
	}
	return lines
}

func (m Model) docCommentsLines() []string {
	if m.wsDetailLoading {
		return []string{"Loading comments…"}
	}
	if len(m.wsDocComments) == 0 {
		return []string{"No comments yet. Press n to add one.", "", "esc back"}
	}
	var lines []string
	for i, c := range m.wsDocComments {
		mark := "  "
		if i == m.wsCursor {
			mark = "> "
		}
		state := "open"
		if c.Resolved() {
			state = "resolved"
		}
		lines = append(lines, fmt.Sprintf("%s[%s %s · %s] %s", mark, c.AuthorType, c.AuthorID, state, c.CreatedAt))
		lines = append(lines, "    "+c.Content)
	}
	lines = append(lines, "", "n new · x resolve/reopen · d delete · esc back")
	return lines
}

func (m Model) docHistoryLines() []string {
	if m.wsDetailLoading {
		return []string{"Loading history…"}
	}
	if len(m.wsDocVersions) == 0 {
		return []string{"No versions."}
	}
	var lines []string
	for i, v := range m.wsDocVersions {
		mark := "  "
		if i == m.wsCursor {
			mark = "> "
		}
		line := fmt.Sprintf("%sv%d %s [%s] %s/%s", mark, v.Number, v.Title, v.Action, v.AuthorType, v.AuthorID)
		if v.Message != "" {
			line += " — " + v.Message
		}
		if v.UpdatedAt != "" {
			line += " · " + formatUpdated(v.UpdatedAt)
		}
		lines = append(lines, line)
	}
	lines = append(lines, "", "enter: view version · esc back")
	return lines
}

func (m Model) docVersionLines() []string {
	if m.wsDetailLoading {
		return []string{"Loading version…"}
	}
	v := m.wsDocVersion
	var lines []string
	lines = append(lines, fmt.Sprintf("Version %d — %s [%s]", v.Number, v.Title, v.Action))
	if v.Message != "" {
		lines = append(lines, v.Message)
	}
	lines = append(lines, "")
	if strings.TrimSpace(v.Content) == "" {
		lines = append(lines, "(empty)")
	} else {
		lines = append(lines, strings.Split(v.Content, "\n")...)
	}
	lines = append(lines, "", "esc back")
	return lines
}

func (m Model) docPickLines() []string {
	targets := m.docPickTargets()
	if len(targets) == 0 {
		return []string{"No destinations."}
	}
	var lines []string
	for i, t := range targets {
		mark := "  "
		if i == m.wsCursor {
			mark = "> "
		}
		lines = append(lines, mark+t.title)
	}
	lines = append(lines, "enter: move · esc back")
	return lines
}

func (m Model) docCommentFormLines() []string {
	lines := []string{"New comment", "> " + strings.ReplaceAll(m.docCommentBody.Value(), "\n", "\n  "), "  ctrl+s: save · esc: back"}
	if m.docFormErr != nil {
		lines = append(lines, "  "+m.docFormErr.Error())
	}
	return lines
}

func (m Model) docFormLines() []string {
	verb := "New doc"
	if m.docFormEdit {
		verb = "Edit doc"
	}
	var lines []string
	lines = append(lines, verb)
	if m.docFormFocus == 0 {
		lines = append(lines, "> title: "+m.docTitle.Value())
	} else {
		lines = append(lines, "  title: "+m.docTitle.Value())
	}
	lines = append(lines, "  content:")
	if m.docFormFocus == 1 {
		lines = append(lines, "  > "+strings.ReplaceAll(m.docContent.Value(), "\n", "\n    "))
	} else {
		lines = append(lines, "    "+strings.ReplaceAll(m.docContent.Value(), "\n", "\n    "))
	}
	lines = append(lines, "  tab: switch field · ctrl+s: save · esc: back")
	if m.docFormErr != nil {
		lines = append(lines, "  "+m.docFormErr.Error())
	}
	return lines
}

func (m Model) docFolderFormLines() []string {
	verb := "New folder"
	if m.docFolderEdit {
		verb = "Rename folder"
	}
	lines := []string{verb, "> title: " + m.docFolderTitle.Value(), "  ctrl+s: save · esc: back"}
	if m.docFormErr != nil {
		lines = append(lines, "  "+m.docFormErr.Error())
	}
	return lines
}

func (m Model) docConfirmLines() []string {
	what := map[string]string{"delete-doc": "doc", "delete-folder": "folder", "delete-comment": "comment"}[m.docConfirm]
	return []string{fmt.Sprintf("Confirm delete %s %q? (y/n)", what, m.docConfirmID), "y: yes · n/esc: cancel"}
}

func (m Model) docLoomRow(r docRow, width int) loomRow {
	indent := strings.Repeat("  ", r.depth)
	if r.kind == "folder" {
		icon := "▸"
		if !m.docCollapsed[r.folder.ID] {
			icon = "▾"
		}
		return loomRow{cells: []loomCell{{text: indent + icon + " " + r.folder.Title, role: "info"}}}
	}
	return loomRow{cells: []loomCell{{text: indent + r.doc.Title, role: "body"}}}
}
