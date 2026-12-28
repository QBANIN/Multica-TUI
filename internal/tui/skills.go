package tui

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Skills screen (PRIV-230, matrix row #81): list/details, CRUD,
// URL import, refresh, and version history with restore. Reuses the
// workspace list machinery (wsCursor/wsSearch) with dedicated modes,
// mirroring projects.go.

type SkillsFunc func(ctx context.Context) ([]api.SkillSummary, error)
type SkillFunc func(ctx context.Context, id string) (api.Skill, error)
type CreateSkillFunc func(ctx context.Context, req api.CreateSkillRequest) (api.Skill, error)
type UpdateSkillFunc func(ctx context.Context, id string, req api.UpdateSkillRequest) (api.Skill, error)
type DeleteSkillFunc func(ctx context.Context, id string) error
type ImportSkillFunc func(ctx context.Context, req api.ImportSkillRequest) (api.SkillImportResult, error)
type RefreshSkillFunc func(ctx context.Context, id string) (api.Skill, error)
type SkillVersionsFunc func(ctx context.Context, skillID string) ([]api.SkillVersionSummary, error)
type SkillVersionFunc func(ctx context.Context, skillID string, version int) (api.SkillVersion, error)
type RestoreSkillVersionFunc func(ctx context.Context, skillID string, version int) (api.Skill, error)

func (m Model) WithSkills(list SkillsFunc, get SkillFunc, create CreateSkillFunc, update UpdateSkillFunc, del DeleteSkillFunc, importFn ImportSkillFunc, refresh RefreshSkillFunc, versions SkillVersionsFunc, version SkillVersionFunc, restore RestoreSkillVersionFunc) Model {
	m.skillListFn, m.skillGetFn, m.skillCreateFn, m.skillUpdateFn, m.skillDeleteFn = list, get, create, update, del
	m.skillImportFn, m.skillRefreshFn, m.skillVersionsFn, m.skillVersionFn, m.skillRestoreFn = importFn, refresh, versions, version, restore
	return m
}

const (
	wsSkillDetail wsMode = 700 + iota
	wsSkillForm
	wsSkillConfirm
	wsSkillVersions
	wsSkillVersionDetail
	wsSkillImport
)

type skillDetailMsg struct {
	skill    api.Skill
	versions []api.SkillVersionSummary
	err      error
}
type skillActionMsg struct {
	err     error
	notice  string
	toList  bool
	refresh bool // reload detail
}
type skillVersionMsg struct {
	version api.SkillVersion
	err     error
}

func (m Model) wsFilteredSkills() []api.SkillSummary {
	var out []api.SkillSummary
	q := strings.ToLower(m.wsSearch)
	for _, s := range m.wsSkills {
		if q != "" && !strings.Contains(strings.ToLower(s.Name+" "+s.Description), q) {
			continue
		}
		out = append(out, s)
	}
	return out
}

func (m Model) skillOpen(id string) (Model, tea.Cmd) {
	m.wsMode, m.wsDetailID, m.wsCursor, m.wsScroll, m.wsDetailLoading = wsSkillDetail, id, 0, 0, true
	get, versions := m.skillGetFn, m.skillVersionsFn
	return m, func() tea.Msg {
		var msg skillDetailMsg
		if get == nil {
			msg.err = fmt.Errorf("no skill function")
			return msg
		}
		msg.skill, msg.err = get(context.Background(), id)
		if msg.err == nil && versions != nil {
			msg.versions, msg.err = versions(context.Background(), id)
		}
		return msg
	}
}

func (m Model) applySkillDetailMsg(msg skillDetailMsg) (Model, tea.Cmd) {
	m.wsDetailLoading = false
	if msg.err != nil {
		m.wsDetailErr = msg.err
		return m, nil
	}
	m.wsDetailErr, m.wsSkill, m.wsSkillVersions = nil, msg.skill, msg.versions
	return m, nil
}

func (m Model) applySkillAction(msg skillActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.skillFormErr, m.skillSaving, m.wsDetailErr = msg.err, false, msg.err
		return m, nil
	}
	m.wsDetailErr = nil
	m.wsNotice, m.skillSaving = msg.notice, false
	if msg.toList {
		m.wsMode, m.wsDetailErr = wsList, nil
		return m, m.wsListCmd(ScreenSkills)
	}
	if msg.refresh {
		return m.skillOpen(m.wsDetailID)
	}
	return m, m.wsListCmd(ScreenSkills)
}

var skillVisibilities = []string{"workspace", "private"}

func (m Model) skillFormCmd(edit bool, s api.Skill) Model {
	m.wsMode, m.skillFormEdit, m.skillFormID, m.skillFormFocus, m.skillFormErr = wsSkillForm, edit, s.ID, 0, nil
	m.skillVisibility = s.Visibility
	if m.skillVisibility == "" {
		m.skillVisibility = "workspace"
	}
	mk := func(ph, v string) *textarea.Model {
		t := textarea.New()
		t.Placeholder = ph
		t.SetValue(v)
		return &t
	}
	var filesVal string
	for _, f := range s.Files {
		filesVal += f.Path + " | " + f.Content + "\n"
	}
	m.skillName, m.skillDesc, m.skillContent, m.skillFiles = mk("Skill name", s.Name), mk("Description (optional)", s.Description), mk("SKILL.md content (optional)", s.Content), mk("Files: one per line path | content (optional)", strings.TrimRight(filesVal, "\n"))
	m.skillName.Focus()
	return m
}

func parseSkillFiles(val string) []api.SkillFileInput {
	// Non-nil so an emptied field sends "files":[] (omitempty drops nil),
	// clearing files on the server instead of leaving them untouched.
	out := []api.SkillFileInput{}
	for _, line := range strings.Split(val, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		path, content, _ := strings.Cut(line, " | ")
		out = append(out, api.SkillFileInput{Path: strings.TrimSpace(path), Content: content})
	}
	return out
}

func (m Model) skillSubmit() (Model, tea.Cmd) {
	name := strings.TrimSpace(m.skillName.Value())
	if name == "" {
		m.skillFormErr = fmt.Errorf("name is required")
		return m, nil
	}
	m.skillSaving = true
	create, update, edit, id := m.skillCreateFn, m.skillUpdateFn, m.skillFormEdit, m.skillFormID
	desc, content := strings.TrimSpace(m.skillDesc.Value()), m.skillContent.Value()
	files, vis := parseSkillFiles(m.skillFiles.Value()), m.skillVisibility
	return m, func() tea.Msg {
		if edit {
			if update == nil {
				return skillActionMsg{err: fmt.Errorf("no update function")}
			}
			if _, err := update(context.Background(), id, api.UpdateSkillRequest{
				Name: api.StrPtr(name), Description: api.StrPtr(desc), Content: api.StrPtr(content),
				Visibility: api.StrPtr(vis), Files: files,
			}); err != nil {
				return skillActionMsg{err: err}
			}
			return skillActionMsg{notice: "Skill updated", refresh: true}
		}
		if create == nil {
			return skillActionMsg{err: fmt.Errorf("no create function")}
		}
		if _, err := create(context.Background(), api.CreateSkillRequest{Name: name, Description: desc, Content: content, Visibility: vis, Files: files}); err != nil {
			return skillActionMsg{err: err}
		}
		return skillActionMsg{notice: "Skill created", toList: true}
	}
}

func (m Model) skillConfirmCmd(action string) (Model, tea.Cmd) {
	m.wsMode, m.skillConfirm = wsSkillConfirm, action
	return m, nil
}

func (m Model) skillDoConfirm() (Model, tea.Cmd) {
	action, id := m.skillConfirm, m.wsDetailID
	del, rest := m.skillDeleteFn, m.skillRestoreFn
	version := m.wsSkillVersionNum
	return m, func() tea.Msg {
		switch action {
		case "delete":
			if del != nil {
				if err := del(context.Background(), id); err != nil {
					return skillActionMsg{err: err}
				}
			}
			return skillActionMsg{notice: "Skill deleted", toList: true}
		case "restore-version":
			if rest != nil {
				if _, err := rest(context.Background(), id, version); err != nil {
					return skillActionMsg{err: err}
				}
			}
			return skillActionMsg{notice: fmt.Sprintf("Restored version %d", version), refresh: true}
		}
		return skillActionMsg{notice: "Done", refresh: true}
	}
}

func (m Model) skillImportCmd() Model {
	t := textarea.New()
	t.Placeholder = "https://… (skill URL)"
	t.Focus()
	m.wsMode, m.skillImportURL, m.skillFormErr, m.skillSaving = wsSkillImport, &t, nil, false
	return m
}

func (m Model) skillImportSubmit() (Model, tea.Cmd) {
	url := strings.TrimSpace(m.skillImportURL.Value())
	if url == "" {
		m.skillFormErr = fmt.Errorf("URL is required")
		return m, nil
	}
	m.skillSaving = true
	f := m.skillImportFn
	return m, func() tea.Msg {
		if f == nil {
			return skillActionMsg{err: fmt.Errorf("no import function")}
		}
		res, err := f(context.Background(), api.ImportSkillRequest{URL: url})
		if err != nil {
			return skillActionMsg{err: err}
		}
		if res.Status != "created" && res.Status != "updated" {
			return skillActionMsg{err: fmt.Errorf("import %s: %s", res.Status, res.Reason)}
		}
		return skillActionMsg{notice: "Skill imported", toList: true}
	}
}

func (m Model) skillOpenVersion(v int) (Model, tea.Cmd) {
	m.wsMode, m.wsSkillVersionNum, m.wsDetailLoading = wsSkillVersionDetail, v, true
	f, id := m.skillVersionFn, m.wsDetailID
	return m, func() tea.Msg {
		if f == nil {
			return skillVersionMsg{err: fmt.Errorf("no version function")}
		}
		vv, err := f(context.Background(), id, v)
		return skillVersionMsg{version: vv, err: err}
	}
}

func (m Model) skillCursor() (api.SkillSummary, bool) {
	if m.wsMode == wsSkillDetail || m.wsMode == wsSkillVersions || m.wsMode == wsSkillVersionDetail {
		return api.SkillSummary{ID: m.wsDetailID}, m.wsDetailID != ""
	}
	f := m.wsFilteredSkills()
	if m.wsCursor < len(f) {
		return f[m.wsCursor], true
	}
	return api.SkillSummary{}, false
}

func (m Model) handleSkillKey(msg tea.KeyMsg) (Model, tea.Cmd, bool) {
	key := msg.String()
	switch m.wsMode {
	case wsSkillForm:
		if m.skillSaving {
			return m, nil, true
		}
		fields := []*textarea.Model{m.skillName, m.skillDesc, m.skillContent, m.skillFiles}
		switch key {
		case "tab", "shift+tab":
			dir := 1
			if key == "shift+tab" {
				dir = -1
			}
			fields[m.skillFormFocus].Blur()
			m.skillFormFocus = (m.skillFormFocus + dir + len(fields)) % len(fields)
			fields[m.skillFormFocus].Focus()
			return m, nil, true
		case "ctrl+s":
			m2, c := m.skillSubmit()
			return m2, c, true
		case "V":
			m.skillVisibility = cycle(skillVisibilities, m.skillVisibility, 1)
			return m, nil, true
		case "esc":
			m.wsMode = wsList
			if m.skillFormEdit {
				m2, c := m.skillOpen(m.skillFormID)
				return m2, c, true
			}
			return m, nil, true
		}
		var cmd tea.Cmd
		fields[m.skillFormFocus], cmd = updTA(fields[m.skillFormFocus], msg)
		return m, cmd, true
	case wsSkillImport:
		if m.skillSaving {
			return m, nil, true
		}
		switch key {
		case "ctrl+s", "enter":
			m2, c := m.skillImportSubmit()
			return m2, c, true
		case "esc":
			m.wsMode = wsList
			return m, nil, true
		}
		var cmd tea.Cmd
		m.skillImportURL, cmd = updTA(m.skillImportURL, msg)
		return m, cmd, true
	case wsSkillConfirm:
		switch key {
		case "y":
			m2, c := m.skillDoConfirm()
			return m2, c, true
		case "n", "esc":
			if m.skillConfirm == "restore-version" {
				m.wsMode, m.wsCursor = wsSkillVersions, 0
			} else {
				m2, c := m.skillOpen(m.wsDetailID)
				return m2, c, true
			}
		}
		return m, nil, true
	case wsSkillVersions:
		switch key {
		case "esc":
			m2, c := m.skillOpen(m.wsDetailID)
			return m2, c, true
		case "up":
			if m.wsCursor > 0 {
				m.wsCursor--
			}
			return m, nil, true
		case "down":
			if m.wsCursor < len(m.wsSkillVersions)-1 {
				m.wsCursor++
			}
			return m, nil, true
		case "enter":
			if m.wsCursor < len(m.wsSkillVersions) {
				m2, c := m.skillOpenVersion(m.wsSkillVersions[m.wsCursor].Version)
				return m2, c, true
			}
		}
		return m, nil, true
	case wsSkillVersionDetail:
		switch key {
		case "r":
			m2, c := m.skillConfirmCmd("restore-version")
			return m2, c, true
		case "esc":
			m.wsMode, m.wsCursor = wsSkillVersions, 0
			return m, nil, true
		}
		return m, nil, true
	}
	// List / detail actions.
	cur, ok := m.skillCursor()
	switch key {
	case "n":
		if m.wsMode == wsList {
			return m.skillFormCmd(false, api.Skill{}), nil, true
		}
	case "i":
		if m.wsMode == wsList {
			return m.skillImportCmd(), nil, true
		}
	case "e":
		if ok && m.wsMode == wsSkillDetail {
			return m.skillFormCmd(true, m.wsSkill), nil, true
		}
	case "d":
		if ok {
			m.wsDetailID = cur.ID
			m2, c := m.skillConfirmCmd("delete")
			return m2, c, true
		}
	case "v":
		if ok && m.wsMode == wsSkillDetail {
			m.wsMode, m.wsCursor = wsSkillVersions, 0
			return m, nil, true
		}
	case "u":
		if ok && m.wsMode == wsSkillDetail {
			f, id := m.skillRefreshFn, m.wsDetailID
			return m, func() tea.Msg {
				if f == nil {
					return skillActionMsg{err: fmt.Errorf("no refresh function")}
				}
				if _, err := f(context.Background(), id); err != nil {
					return skillActionMsg{err: err}
				}
				return skillActionMsg{notice: "Skill refreshed", refresh: true}
			}, true
		}
	}
	return m, nil, false
}

func (m Model) wsSkillLines() []string {
	s := m.wsSkill
	var lines []string
	lines = append(lines, s.Name)
	if s.Description != "" {
		lines = append(lines, s.Description)
	}
	meta := fmt.Sprintf("visibility: %s", orDash(s.Visibility))
	if s.UpdatedAt != "" {
		meta += " · updated " + formatUpdated(s.UpdatedAt)
	}
	if len(m.wsSkillVersions) > 0 {
		meta += fmt.Sprintf(" · %d versions", len(m.wsSkillVersions))
	}
	lines = append(lines, meta)
	if len(s.Files) > 0 {
		lines = append(lines, "", "Files:")
		for _, f := range s.Files {
			lines = append(lines, "  "+f.Path)
		}
	}
	if len(s.VisibleTo) > 0 {
		lines = append(lines, "visible to: "+strings.Join(s.VisibleTo, ", "))
	}
	if strings.TrimSpace(s.Content) != "" {
		lines = append(lines, "", "SKILL.md:")
		for _, l := range strings.Split(strings.TrimRight(s.Content, "\n"), "\n") {
			lines = append(lines, "  "+l)
		}
	}
	lines = append(lines, "", "e edit · d delete · v versions · u refresh · esc back")
	return lines
}

func (m Model) wsSkillFormLines() []string {
	verb := "New skill"
	if m.skillFormEdit {
		verb = "Edit skill"
	}
	fields := []struct {
		label string
		val   string
	}{{"name", m.skillName.Value()}, {"description", m.skillDesc.Value()}, {"content", m.skillContent.Value()}, {"files", m.skillFiles.Value()}}
	lines := []string{verb}
	for i, f := range fields {
		mark := "  "
		if i == m.skillFormFocus {
			mark = "> "
		}
		lines = append(lines, fmt.Sprintf("%s%s: %s", mark, f.label, f.val))
	}
	lines = append(lines, fmt.Sprintf("  visibility: %s (V to cycle)", m.skillVisibility))
	lines = append(lines, "  tab: switch field · ctrl+s: save · esc: back")
	if m.skillFormErr != nil {
		lines = append(lines, "  "+m.skillFormErr.Error())
	}
	return lines
}

func (m Model) wsSkillConfirmLines() []string {
	target := m.wsDetailID
	if m.skillConfirm == "restore-version" {
		target = fmt.Sprintf("version %d of %s", m.wsSkillVersionNum, m.wsDetailID)
	}
	lines := []string{fmt.Sprintf("Confirm %s %q? (y/n)", m.skillConfirm, target), "y: yes · n/esc: cancel"}
	if m.wsDetailErr != nil {
		lines = append(lines, "  "+m.wsDetailErr.Error())
	}
	return lines
}

func (m Model) wsSkillVersionsLines() []string {
	if len(m.wsSkillVersions) == 0 {
		return []string{"No versions yet.", "esc: back"}
	}
	var lines []string
	for i, v := range m.wsSkillVersions {
		mark := "  "
		if i == m.wsCursor {
			mark = "> "
		}
		lines = append(lines, fmt.Sprintf("%sv%d %s · %s%s", mark, v.Version, v.Name, v.Source, versionDate(v)))
	}
	lines = append(lines, "enter: view · esc: back")
	return lines
}

func versionDate(v api.SkillVersionSummary) string {
	if v.CreatedAt != "" {
		return " · " + formatUpdated(v.CreatedAt)
	}
	return ""
}

func (m Model) wsSkillVersionDetailLines() []string {
	v := m.wsSkillVersion
	var lines []string
	lines = append(lines, fmt.Sprintf("Version %d · %s", v.Version, v.Source))
	if v.Description != "" {
		lines = append(lines, v.Description)
	}
	if strings.TrimSpace(v.Content) != "" {
		lines = append(lines, "", "SKILL.md:")
		for _, l := range strings.Split(strings.TrimRight(v.Content, "\n"), "\n") {
			lines = append(lines, "  "+l)
		}
	}
	if len(v.Files) > 0 {
		lines = append(lines, "", "Files:")
		for _, f := range v.Files {
			lines = append(lines, "  "+f.Path)
		}
	}
	lines = append(lines, "", "r restore · esc back")
	return lines
}

func (m Model) wsSkillImportLines() []string {
	lines := []string{"Import skill from URL", "> url: " + m.skillImportURL.Value(), "ctrl+s/enter: import · esc: back"}
	if m.skillFormErr != nil {
		lines = append(lines, "  "+m.skillFormErr.Error())
	}
	return lines
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
