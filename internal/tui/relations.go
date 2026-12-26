package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/QBANIN/multicatui/internal/api"
)

// Injected relation/task/wakeup functions (run.go wires the client).
type ChildrenFunc func(ctx context.Context, id string) ([]api.Issue, error)
type DuplicatesFunc func(ctx context.Context, id string) (api.Duplicates, error)
type SetParentFunc func(ctx context.Context, id string, parent *string) (api.Issue, error)
type BinaryIssueFunc func(ctx context.Context, id, target string) (api.Issue, error)
type TasksFunc func(ctx context.Context, id string) ([]api.AgentTask, error)
type RerunFunc func(ctx context.Context, id, taskID string) (api.AgentTask, error)
type CancelTaskFunc func(ctx context.Context, id, taskID string) (api.AgentTask, error)
type WakeupsFunc func(ctx context.Context, id string) ([]api.IssueWakeup, error)
type IssueSystemWakeupsFunc func(ctx context.Context, id string) ([]api.SystemWakeup, error)
type CreateWakeupFunc func(ctx context.Context, id string, in api.IssueWakeupInput) error
type WakeupActionFunc func(ctx context.Context, id, wakeupID string, revision int) error
type EditWakeupFunc func(ctx context.Context, id, wakeupID, instruction, expected string, revision int) error
type SystemWakeupUpdateFunc func(ctx context.Context, id, rule string, in api.SystemWakeupInput) error

type relLoadedMsg struct {
	kind     string // relations, tasks, wakeups
	children []api.Issue
	dups     api.Duplicates
	tasks    []api.AgentTask
	wakeups  []api.IssueWakeup
	sysWake  []api.SystemWakeup
	err      error
}

type relActionMsg struct {
	err     error
	refresh string // relations, tasks, wakeups, or ""
	notice  string
}

// WithRelations injects relation functions.
func (m Model) WithRelations(children ChildrenFunc, dups DuplicatesFunc, setParent SetParentFunc, addBlocker, removeBlocker, addBlocking, removeBlocking, markDup BinaryIssueFunc) Model {
	m.relChildren, m.relDups, m.relSetParent = children, dups, setParent
	m.relAddBlocker, m.relRemoveBlocker, m.relAddBlocking, m.relRemoveBlocking, m.relMarkDup = addBlocker, removeBlocker, addBlocking, removeBlocking, markDup
	return m
}

// WithTasks injects task list/rerun/cancel functions.
func (m Model) WithTasks(list TasksFunc, rerun RerunFunc, cancel CancelTaskFunc) Model {
	m.relTasks, m.relRerun, m.relCancel = list, rerun, cancel
	return m
}

// WithWakeups injects wakeup functions.
func (m Model) WithWakeups(list WakeupsFunc, sysList IssueSystemWakeupsFunc, create CreateWakeupFunc, enable, disable, restore, trigger, del WakeupActionFunc, edit EditWakeupFunc, sysUpdate SystemWakeupUpdateFunc) Model {
	m.relWakeups, m.relSysWakeups, m.relCreateWakeup = list, sysList, create
	m.wkEnable, m.wkDisable, m.wkRestore, m.wkTrigger, m.wkDelete = enable, disable, restore, trigger, del
	m.wkEdit, m.wkSysUpdate = edit, sysUpdate
	return m
}

const (
	detailTabRelations = 2
	detailTabTasks     = 3
	detailTabWakeups   = 4
)

func (m Model) enterDetailTab(tab int) (Model, tea.Cmd) {
	m.detailTab, m.detailCursor, m.detailOffset = tab, 0, 0
	switch tab {
	case detailTabRelations:
		return m, m.relCmd()
	case detailTabTasks:
		return m, m.tasksCmd()
	case detailTabWakeups:
		return m, m.wakeupsCmd()
	}
	return m, nil
}

func (m Model) relCmd() tea.Cmd {
	children, dups, id := m.relChildren, m.relDups, m.detailID
	return func() tea.Msg {
		var kids []api.Issue
		var d api.Duplicates
		var err error
		if children != nil {
			kids, err = children(context.Background(), id)
		}
		if err == nil && dups != nil {
			d, err = dups(context.Background(), id)
		}
		return relLoadedMsg{kind: "relations", children: kids, dups: d, err: err}
	}
}

func (m Model) tasksCmd() tea.Cmd {
	list, id := m.relTasks, m.detailID
	return func() tea.Msg {
		var tasks []api.AgentTask
		var err error
		if list != nil {
			tasks, err = list(context.Background(), id)
		}
		return relLoadedMsg{kind: "tasks", tasks: tasks, err: err}
	}
}

func (m Model) wakeupsCmd() tea.Cmd {
	list, sys, id := m.relWakeups, m.relSysWakeups, m.detailID
	return func() tea.Msg {
		var ws []api.IssueWakeup
		var sw []api.SystemWakeup
		var err error
		if list != nil {
			ws, err = list(context.Background(), id)
		}
		if err == nil && sys != nil {
			sw, err = sys(context.Background(), id)
		}
		return relLoadedMsg{kind: "wakeups", wakeups: ws, sysWake: sw, err: err}
	}
}

func (m Model) applyRelLoaded(msg relLoadedMsg) (Model, tea.Cmd) {
	switch msg.kind {
	case "relations":
		m.children, m.dups, m.relErr = msg.children, msg.dups, msg.err
	case "tasks":
		m.tasks, m.relErr = msg.tasks, msg.err
	case "wakeups":
		m.wakeups, m.sysWakeups, m.relErr = msg.wakeups, msg.sysWake, msg.err
	}
	if msg.err != nil {
		m.notice = msg.err.Error()
	}
	m.clampDetailCursor()
	return m, nil
}

func (m Model) applyRelAction(msg relActionMsg) (Model, tea.Cmd) {
	if msg.err != nil {
		m.notice = msg.err.Error()
		return m, nil
	}
	m.notice = msg.notice
	switch msg.refresh {
	case "relations":
		return m, m.relCmd()
	case "tasks":
		return m, m.tasksCmd()
	case "wakeups":
		return m, m.wakeupsCmd()
	}
	return m, nil
}

func (m Model) issueActionCmd(fn func() error, refresh, notice string) tea.Cmd {
	return func() tea.Msg {
		if fn == nil {
			return relActionMsg{err: fmt.Errorf("no function"), refresh: refresh}
		}
		return relActionMsg{err: fn(), refresh: refresh, notice: notice}
	}
}

func (m Model) binaryCmd(fn BinaryIssueFunc, target, refresh, notice string) tea.Cmd {
	return m.issueActionCmd(func() error {
		if fn == nil {
			return fmt.Errorf("no function")
		}
		_, err := fn(context.Background(), m.detailID, target)
		return err
	}, refresh, notice)
}

func (m Model) tabItemCount() int {
	switch m.detailTab {
	case detailTabRelations:
		return len(m.relItems())
	case detailTabTasks:
		return len(m.tasks)
	case detailTabWakeups:
		return len(m.wakeupItems())
	}
	return m.feedCount()
}

func (m *Model) moveDetailTab(delta int) {
	n := m.tabItemCount()
	if n == 0 {
		return
	}
	m.detailCursor += delta
	if m.detailCursor < 0 {
		m.detailCursor = 0
	}
	if m.detailCursor >= n {
		m.detailCursor = n - 1
	}
}

// --- Relations tab ---

type relItem struct {
	kind    string // parent, child, blocker, blocking, duplicate, duplicate_of
	issue   *api.Issue
	blocker *api.Blocker
}

func (m Model) relItems() []relItem {
	var items []relItem
	if m.detailIssue.ParentIssueID != nil && *m.detailIssue.ParentIssueID != "" {
		items = append(items, relItem{kind: "parent", issue: m.issueByID(*m.detailIssue.ParentIssueID)})
	}
	for i := range m.children {
		c := m.children[i]
		items = append(items, relItem{kind: "child", issue: &c})
	}
	for i := range m.detailIssue.BlockedBy {
		b := m.detailIssue.BlockedBy[i]
		items = append(items, relItem{kind: "blocker", blocker: &b})
	}
	for i := range m.detailIssue.Blocking {
		b := m.detailIssue.Blocking[i]
		items = append(items, relItem{kind: "blocking", blocker: &b})
	}
	if m.detailIssue.DuplicateOf != nil {
		items = append(items, relItem{kind: "duplicate_of", issue: m.issueByID(m.detailIssue.DuplicateOf.ID)})
	}
	for i := range m.dups.Duplicates {
		d := m.dups.Duplicates[i]
		items = append(items, relItem{kind: "duplicate", issue: &d})
	}
	return items
}

func (m Model) issueByID(id string) *api.Issue {
	for i := range m.issues {
		if m.issues[i].ID == id {
			return &m.issues[i]
		}
	}
	for i := range m.children {
		if m.children[i].ID == id {
			return &m.children[i]
		}
	}
	return &api.Issue{ID: id}
}

func (m Model) selectedRelItem() (relItem, bool) {
	items := m.relItems()
	if m.detailCursor < 0 || m.detailCursor >= len(items) {
		return relItem{}, false
	}
	return items[m.detailCursor], true
}

func (m Model) pickCandidates() []api.Issue {
	exclude := map[string]bool{m.detailID: true}
	if m.detailIssue.ParentIssueID != nil {
		exclude[*m.detailIssue.ParentIssueID] = true
	}
	for _, c := range m.children {
		exclude[c.ID] = true
	}
	for _, b := range m.detailIssue.BlockedBy {
		exclude[b.ID] = true
	}
	for _, b := range m.detailIssue.Blocking {
		exclude[b.ID] = true
	}
	var out []api.Issue
	for _, iss := range m.issues {
		if !exclude[iss.ID] {
			out = append(out, iss)
		}
	}
	return out
}

func (m *Model) openPick(kind string) {
	m.pickKind, m.lastPickKind, m.pickCursor = kind, kind, 0
}

func (m Model) handlePickKey(key string) (Model, tea.Cmd) {
	switch key {
	case "esc":
		m.pickKind = ""
	case "up", "k":
		if m.pickCursor > 0 {
			m.pickCursor--
		}
	case "down", "j":
		if m.pickCursor < len(m.pickCandidates())-1 {
			m.pickCursor++
		}
	case "enter":
		cands := m.pickCandidates()
		if m.pickCursor < len(cands) {
			id := cands[m.pickCursor].ID
			kind := m.pickKind
			m.pickKind = ""
			switch kind {
			case "parent":
				parent := id
				return m, m.issueActionCmd(func() error {
					if m.relSetParent == nil {
						return fmt.Errorf("no function")
					}
					_, err := m.relSetParent(context.Background(), m.detailID, &parent)
					return err
				}, "relations", "Parent set")
			case "blocker":
				return m, m.binaryCmd(m.relAddBlocker, id, "relations", "Blocker added")
			case "blocking":
				return m, m.binaryCmd(m.relAddBlocking, id, "relations", "Blocking added")
			case "duplicate":
				return m, m.binaryCmd(m.relMarkDup, id, "relations", "Marked duplicate")
			}
		}
	case "x":
		if m.pickKind == "parent" {
			m.pickKind = ""
			return m, m.issueActionCmd(func() error {
				if m.relSetParent == nil {
					return fmt.Errorf("no function")
				}
				_, err := m.relSetParent(context.Background(), m.detailID, nil)
				return err
			}, "relations", "Parent cleared")
		}
	}
	return m, nil
}

// --- Tasks tab ---

func (m Model) handleTasksKey(key string) (Model, tea.Cmd) {
	if m.detailCursor < 0 || m.detailCursor >= len(m.tasks) {
		return m, nil
	}
	task := m.tasks[m.detailCursor]
	switch key {
	case "R":
		return m, m.issueActionCmd(func() error {
			if m.relRerun == nil {
				return fmt.Errorf("no function")
			}
			_, err := m.relRerun(context.Background(), m.detailID, task.ID)
			return err
		}, "tasks", "Task rerun")
	case "x":
		return m, m.issueActionCmd(func() error {
			if m.relCancel == nil {
				return fmt.Errorf("no function")
			}
			_, err := m.relCancel(context.Background(), m.detailID, task.ID)
			return err
		}, "tasks", "Task cancelled")
	}
	return m, nil
}

// --- Wakeups tab ---

type wakeupItem struct {
	kind   string // wakeup, system
	wakeup *api.IssueWakeup
	system *api.SystemWakeup
}

func (m Model) wakeupItems() []wakeupItem {
	var items []wakeupItem
	for i := range m.wakeups {
		w := m.wakeups[i]
		items = append(items, wakeupItem{kind: "wakeup", wakeup: &w})
	}
	for i := range m.sysWakeups {
		s := m.sysWakeups[i]
		items = append(items, wakeupItem{kind: "system", system: &s})
	}
	return items
}

func (m Model) selectedWakeup() (wakeupItem, bool) {
	items := m.wakeupItems()
	if m.detailCursor < 0 || m.detailCursor >= len(items) {
		return wakeupItem{}, false
	}
	return items[m.detailCursor], true
}

func (m Model) handleWakeupsKey(key string) (Model, tea.Cmd) {
	if key == "n" {
		m.wakeForm, m.wakeFormFocus = true, 0
		m.wakeFormKind, m.wakeFormInstruction, m.wakeFormValue = 0, "", ""
		if len(m.assignees) > 0 {
			m.wakeFormAgent = 0
		}
		m.composer.SetValue("")
		m.composer.Focus()
		return m, nil
	}
	item, ok := m.selectedWakeup()
	if !ok {
		return m, nil
	}
	act := func(fn WakeupActionFunc, rev int, refresh, notice string) (Model, tea.Cmd) {
		return m, m.issueActionCmd(func() error {
			if fn == nil {
				return fmt.Errorf("no function")
			}
			return fn(context.Background(), m.detailID, item.wakeup.ID, rev)
		}, refresh, notice)
	}
	if item.kind == "system" {
		switch key {
		case "x":
			en := !item.system.Enabled
			return m, m.issueActionCmd(func() error {
				if m.wkSysUpdate == nil {
					return fmt.Errorf("no function")
				}
				return m.wkSysUpdate(context.Background(), m.detailID, item.system.Rule, api.SystemWakeupInput{Enabled: &en})
			}, "wakeups", "System wakeup toggled")
		case "i":
			m.wakeEdit, m.wakeEditSystem, m.wakeEditID, m.wakeEditExpected, m.wakeEditRevision = true, true, item.system.ID, item.system.Instruction, item.system.Revision
			m.composer.SetValue(item.system.Instruction)
			m.composer.Focus()
		}
		return m, nil
	}
	rev := 0
	if item.wakeup.Revision != nil {
		rev = *item.wakeup.Revision
	}
	switch key {
	case "x":
		if item.wakeup.Enabled {
			return act(m.wkDisable, rev, "wakeups", "Wakeup disabled")
		}
		return act(m.wkEnable, rev, "wakeups", "Wakeup enabled")
	case "T":
		return act(m.wkTrigger, rev, "wakeups", "Wakeup triggered")
	case "d":
		return act(m.wkDelete, rev, "wakeups", "Wakeup deleted")
	case "u":
		return act(m.wkRestore, rev, "wakeups", "Wakeup restored")
	case "i":
		m.wakeEdit, m.wakeEditSystem, m.wakeEditID, m.wakeEditExpected, m.wakeEditRevision = true, false, item.wakeup.ID, item.wakeup.Instruction, rev
		m.composer.SetValue(item.wakeup.Instruction)
		m.composer.Focus()
	}
	return m, nil
}

var wakeupKinds = []string{"event", "at", "every", "cron"}

func (m Model) handleWakeFormKey(key string) (Model, tea.Cmd) {
	save := func() {
		if m.wakeFormFocus == 1 {
			m.wakeFormInstruction = m.composer.Value()
		} else if m.wakeFormFocus == 3 {
			m.wakeFormValue = m.composer.Value()
		}
	}
	load := func() {
		m.composer.Blur()
		if m.wakeFormFocus == 1 {
			m.composer.SetValue(m.wakeFormInstruction)
			m.composer.Focus()
		} else if m.wakeFormFocus == 3 {
			m.composer.SetValue(m.wakeFormValue)
			m.composer.Focus()
		}
	}
	switch key {
	case "esc":
		m.wakeForm = false
		m.composer.Blur()
	case "tab", "shift+tab":
		save()
		if key == "tab" {
			m.wakeFormFocus = (m.wakeFormFocus + 1) % 4
		} else {
			m.wakeFormFocus = (m.wakeFormFocus + 3) % 4
		}
		load()
	case "ctrl+s", "ctrl+enter", "ctrl+j":
		save()
		return m, m.wakeFormCmd()
	case "up", "k":
		if m.wakeFormFocus == 0 && m.wakeFormAgent > 0 {
			m.wakeFormAgent--
		}
		if m.wakeFormFocus == 2 && m.wakeFormKind > 0 {
			m.wakeFormKind--
		}
	case "down", "j":
		if m.wakeFormFocus == 0 && m.wakeFormAgent < len(m.agentAssignees())-1 {
			m.wakeFormAgent++
		}
		if m.wakeFormFocus == 2 && m.wakeFormKind < len(wakeupKinds)-1 {
			m.wakeFormKind++
		}
	default:
		if m.wakeFormFocus == 1 || m.wakeFormFocus == 3 {
			var cmd tea.Cmd
			m.composer, cmd = m.composer.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
			return m, cmd
		}
	}
	return m, nil
}

func (m Model) agentAssignees() []api.Assignee {
	var out []api.Assignee
	for _, a := range m.assignees {
		if a.Type == "agent" {
			out = append(out, a)
		}
	}
	return out
}

func (m Model) wakeFormCmd() tea.Cmd {
	agents := m.agentAssignees()
	in := api.IssueWakeupInput{Kind: wakeupKinds[m.wakeFormKind], Instruction: strings.TrimSpace(m.wakeFormInstruction)}
	if m.wakeFormAgent < len(agents) {
		in.AgentID = agents[m.wakeFormAgent].ID
	}
	v := strings.TrimSpace(m.wakeFormValue)
	switch in.Kind {
	case "every":
		if n, err := strconv.Atoi(v); err == nil && n > 0 {
			in.IntervalSeconds = &n
		}
	case "at":
		if v != "" {
			in.At = &v
		}
	case "cron":
		if v != "" {
			in.CronExpression = &v
		}
	case "event":
		if v != "" {
			in.EventTypes = strings.Split(v, ",")
			for i := range in.EventTypes {
				in.EventTypes[i] = strings.TrimSpace(in.EventTypes[i])
			}
		}
	}
	m.wakeForm = false
	m.composer.Blur()
	return m.issueActionCmd(func() error {
		if m.relCreateWakeup == nil {
			return fmt.Errorf("no function")
		}
		return m.relCreateWakeup(context.Background(), m.detailID, in)
	}, "wakeups", "Wakeup created")
}

func (m Model) handleWakeEditKey(key string) (Model, tea.Cmd) {
	switch key {
	case "esc":
		m.wakeEdit = false
		m.composer.Blur()
	case "ctrl+s", "ctrl+enter", "ctrl+j":
		val := strings.TrimSpace(m.composer.Value())
		m.wakeEdit = false
		m.composer.Blur()
		if m.wakeEditSystem {
			return m, m.issueActionCmd(func() error {
				if m.wkSysUpdate == nil {
					return fmt.Errorf("no function")
				}
				return m.wkSysUpdate(context.Background(), m.detailID, "child_done", api.SystemWakeupInput{Instruction: &val})
			}, "wakeups", "System instruction updated")
		}
		return m, m.issueActionCmd(func() error {
			if m.wkEdit == nil {
				return fmt.Errorf("no function")
			}
			return m.wkEdit(context.Background(), m.detailID, m.wakeEditID, val, m.wakeEditExpected, m.wakeEditRevision)
		}, "wakeups", "Instruction updated")
	default:
		var cmd tea.Cmd
		m.composer, cmd = m.composer.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
		return m, cmd
	}
	return m, nil
}

// --- Rendering ---

func (m Model) relationsLines() []string {
	if m.pickKind != "" {
		lines := []string{"Select " + m.pickKind + ":", "Enter select · Esc cancel"}
		if m.pickKind == "parent" && m.detailIssue.ParentIssueID != nil {
			lines = append(lines, "x clear parent")
		}
		for i, iss := range m.pickCandidates() {
			mark := " "
			if i == m.pickCursor {
				mark = ">"
			}
			lines = append(lines, fmt.Sprintf(" %s %s [%s] %s", mark, iss.Identifier, iss.Status, iss.Title))
		}
		if len(m.pickCandidates()) == 0 {
			lines = append(lines, "No candidates.")
		}
		return lines
	}
	lines := []string{"Relations — n new child · p set parent · + blocker · * blocking · d duplicate · Enter open · x remove"}
	if len(m.relItems()) == 0 {
		lines = append(lines, "No relations yet.")
	}
	for i, it := range m.relItems() {
		mark := " "
		if i == m.detailCursor {
			mark = ">"
		}
		switch it.kind {
		case "parent":
			id := "?"
			if it.issue != nil {
				id = it.issue.Identifier
			}
			lines = append(lines, fmt.Sprintf(" %s Parent: %s", mark, id))
		case "child":
			lines = append(lines, fmt.Sprintf(" %s Sub-issue: %s [%s] %s", mark, it.issue.Identifier, it.issue.Status, it.issue.Title))
		case "blocker", "blocking":
			lines = append(lines, fmt.Sprintf(" %s %s: %s [%s] %s (x remove)", mark, it.kind, it.blocker.Identifier, it.blocker.Status, it.blocker.Title))
		case "duplicate_of":
			id := "?"
			if it.issue != nil {
				id = it.issue.Identifier
			}
			lines = append(lines, fmt.Sprintf(" %s Duplicate of: %s", mark, id))
		case "duplicate":
			lines = append(lines, fmt.Sprintf(" %s Duplicates: %s [%s] %s", mark, it.issue.Identifier, it.issue.Status, it.issue.Title))
		}
	}
	return lines
}

func (m Model) tasksLines() []string {
	lines := []string{"Tasks — R rerun · x cancel selected"}
	if len(m.tasks) == 0 {
		lines = append(lines, "No tasks yet.")
	}
	for i, t := range m.tasks {
		mark := " "
		if i == m.detailCursor {
			mark = ">"
		}
		lines = append(lines, fmt.Sprintf(" %s Task %s [%s] agent:%s created:%s", mark, t.ID, t.Status, t.AgentID, t.CreatedAt))
	}
	return lines
}

func (m Model) wakeupsLines() []string {
	if m.wakeForm {
		lines := []string{"New wakeup — Tab field · ↑/↓ agent/kind · Ctrl+S create · Esc cancel"}
		agents := m.agentAssignees()
		agent := "none"
		if m.wakeFormAgent < len(agents) {
			agent = agents[m.wakeFormAgent].Label + " (" + agents[m.wakeFormAgent].ID + ")"
		}
		lines = append(lines,
			"Agent: "+agent,
			"Instruction: "+m.composerOr(m.wakeFormInstruction, 1),
			"Kind: "+wakeupKinds[m.wakeFormKind],
			"Value: "+m.composerOr(m.wakeFormValue, 3)+"  (interval s / at RFC3339 / cron / event types comma-separated)",
		)
		return lines
	}
	if m.wakeEdit {
		lines := []string{"Edit wakeup instruction — Ctrl+S save · Esc cancel"}
		lines = append(lines, strings.Split(m.composer.View(), "\n")...)
		return lines
	}
	lines := []string{"Wakeups — n new · x enable/disable · T trigger · d delete · u restore · i edit instruction"}
	if len(m.wakeupItems()) == 0 {
		lines = append(lines, "No wakeups yet.")
	}
	for i, it := range m.wakeupItems() {
		mark := " "
		if i == m.detailCursor {
			mark = ">"
		}
		if it.kind == "system" {
			state := "disabled"
			if it.system.Enabled {
				state = "enabled"
			}
			lines = append(lines, fmt.Sprintf(" %s System %s [%s] timing=%s remaining %d/%d — %s", mark, it.system.Rule, state, it.system.Timing, it.system.Remaining, it.system.Total, it.system.Instruction))
		} else {
			state := "disabled"
			if it.wakeup.Enabled {
				state = "enabled"
			}
			lines = append(lines, fmt.Sprintf(" %s Wakeup %s [%s] %s agent:%s — %s", mark, it.wakeup.ID, state, it.wakeup.Kind, it.wakeup.AgentID, it.wakeup.Instruction))
		}
	}
	return lines
}

func (m Model) composerOr(fallback string, focus int) string {
	if m.wakeFormFocus == focus {
		return m.composer.Value()
	}
	return fallback
}

func (m Model) detailTabLines() []string {
	switch m.detailTab {
	case detailTabRelations:
		return m.relationsLines()
	case detailTabTasks:
		return m.tasksLines()
	case detailTabWakeups:
		return m.wakeupsLines()
	}
	return nil
}

// handleRelTabKey handles browse keys on tabs 2-4 (relations/tasks/wakeups),
// including the global keys the generic browse switch would handle.
func (m Model) handleRelTabKey(key string) (Model, tea.Cmd) {
	switch {
	case matches(Keys.Quit, key):
		return m, tea.Quit
	case matches(Keys.Help, key):
		m.overlay = overlayHelp
	case matches(Keys.Close, key) || matches(Keys.Back, key):
		m.forwardStack = append(m.forwardStack, ScreenIssueDetail)
		m.view, m.currentScreen = viewList, ScreenIssues
		m.detailMode = detailBrowse
		m.composer.Blur()
		return m, nil
	case matches(Keys.ToggleFeed, key):
		return m.enterDetailTab((m.detailTab + 1) % 5)
	case matches(Keys.Refresh, key):
		return m.enterDetailTab(m.detailTab)
	case matches(Keys.Up, key):
		m.moveDetailTab(-1)
	case matches(Keys.Down, key):
		m.moveDetailTab(1)
	case matches(Keys.Top, key):
		m.detailCursor, m.notice = 0, ""
	case matches(Keys.Bottom, key):
		if n := m.tabItemCount(); n > 0 {
			m.detailCursor, m.notice = n-1, ""
		}
	case matches(Keys.PageUp, key):
		m.moveDetailTab(-m.pageSize())
	case matches(Keys.PageDown, key):
		m.moveDetailTab(m.pageSize())
	}
	switch m.detailTab {
	case detailTabRelations:
		switch key {
		case "n":
			return m.openPlanForParent(m.detailID)
		case "p":
			m.openPick("parent")
		case "+":
			m.openPick("blocker")
		case "*":
			m.openPick("blocking")
		case "d":
			m.openPick("duplicate")
		case "enter":
			if it, ok := m.selectedRelItem(); ok && it.issue != nil {
				return m.openDetail(*it.issue)
			}
		case "x":
			if it, ok := m.selectedRelItem(); ok && it.blocker != nil {
				if it.kind == "blocker" {
					return m, m.binaryCmd(m.relRemoveBlocker, it.blocker.ID, "relations", "Blocker removed")
				}
				return m, m.binaryCmd(m.relRemoveBlocking, it.blocker.ID, "relations", "Blocking removed")
			}
		}
	case detailTabTasks:
		if key == "R" || key == "x" {
			return m.handleTasksKey(key)
		}
	case detailTabWakeups:
		return m.handleWakeupsKey(key)
	}
	return m, nil
}
