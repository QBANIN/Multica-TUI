// Package tui is the Bubble Tea shell for multicatui: header, footer,
// screens registry, and the M3 issue list screen. All data comes from the
// API through an injected fetch function; no server logic lives here.
package tui

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/textarea"
	tea "charm.land/bubbletea/v2"

	"github.com/QBANIN/multicatui/internal/api"
	"github.com/QBANIN/multicatui/internal/config"
	"github.com/QBANIN/multicatui/internal/notify"
	"github.com/QBANIN/multicatui/internal/version"
)

// Statuses are the canonical API status values, in filter order.
var Statuses = []string{
	"todo", "in_progress", "in_review", "done", "blocked", "backlog", "cancelled",
}

// FetchFunc loads one page of issues. Injected so tests use a fake API.
type FetchFunc func(ctx context.Context) ([]api.Issue, error)

// DetailFetchFunc loads one issue with its comments and activity.
// ActivityErr is non-fatal: a missing activity endpoint renders as
// "Activity unavailable." while comments keep working.
type DetailFetchFunc func(ctx context.Context, issueID string) (Detail, error)

// PostCommentFunc posts a comment and returns the created one.
type PostCommentFunc func(ctx context.Context, issueID, body string, attachmentIDs []string) (api.Comment, error)

// CommentActionFunc applies one state change to a comment and returns it.
// action is "resolve", "unresolve", "pin", "unpin" or "restore".
type CommentActionFunc func(ctx context.Context, id, action string) (api.Comment, error)

// UploadFunc uploads one local file for an issue; injected for tests.
type UploadFunc func(ctx context.Context, path, issueID string) (api.Attachment, error)

// DeleteAttachmentFunc deletes an uploaded attachment (discard).
type DeleteAttachmentFunc func(ctx context.Context, id string) error

// ClipboardFunc returns a temp-file path holding a clipboard image.
type ClipboardFunc func() (string, error)

// CreateIssueFunc creates an issue (M5 write path).
type CreateIssueFunc func(ctx context.Context, req api.CreateIssueRequest) (api.Issue, error)

// UpdateIssueFunc updates status/priority/assignee (M5 write path).
type UpdateIssueFunc func(ctx context.Context, id, status, priority string, assigneeID *string, assigneeType string, startDate, dueDate *string, stage *int) (api.Issue, error)

type LabelsFunc func(ctx context.Context) ([]api.Label, error)
type IssueLabelsFunc func(ctx context.Context, issueID string) ([]api.Label, error)
type PropertiesFunc func(ctx context.Context) ([]api.IssueProperty, error)
type SetIssueLabelsFunc func(ctx context.Context, issueID string, labelIDs []string) ([]api.Label, error)
type SetIssuePropertyFunc func(ctx context.Context, issueID, propertyID string, value any) (map[string]any, error)
type UnsetIssuePropertyFunc func(ctx context.Context, issueID, propertyID string) (map[string]any, error)

// AssigneesFunc loads selectable assignees (members + agents).
type AssigneesFunc func(ctx context.Context) ([]api.Assignee, error)

type viewKind int

const (
	viewList viewKind = iota
	viewDetail
	viewPlan
	viewConfig
	viewExtras
)

type detailMode int

const (
	detailBrowse detailMode = iota
	detailComposer
	detailDiscard
	detailEdit
)

type overlayKind int

const (
	overlayNone overlayKind = iota
	overlayHelp
	overlayFilter
	overlaySearch
	overlayConfirm   // destructive y/n (PRIV-200 §2)
	overlayWorkspace // Ctrl+W workspace switcher (PRIV-200 §5.9)
	overlayQuick     // quick-create prompt (PRIV-212)
	overlayGlobalActions
	overlayGlobalSearch
)

type issuesLoadedMsg struct {
	issues []api.Issue
	err    error
}

// Model is the Bubble Tea app shell: one tab bar over the registered
// screens. Focus model: exactly one focused pane per screen — the issue
// list, the detail feed, or a placeholder body. The tab bar is never a
// focus target; number/Tab/click activate it and focus lands on the
// target screen's pane. An open overlay captures focus until closed.
type Model struct {
	submenuOpen    bool
	submenuArea    area
	submenuCursor  int
	dropdownOpen   bool
	dropdownCursor int
	planReturn     ScreenID // screen Plan was opened from (Esc returns here)
	fetch          FetchFunc
	host           string
	st             styles
	dumb           bool
	loomSurf       *loomSurface                   // persistent Issues-list loom surface (PRIV-141)
	windows        *windowRegistry                // window rects/focus for the Issues screen
	winFocus       WindowID                       // focused window (default WinBody)
	multi          *multiWin                      // multi-window manager (PRIV-172)
	winStack       []overlayKind                  // overlay stack; top == overlay
	loomWS         map[ScreenID]*loomSurface      // one persistent loom surface per workspace list (PRIV-142)
	loomDetail     *loomBlockHolder               // persistent loom surface for issue detail (PRIV-143)
	loomChat       *loomBlockHolder               // persistent loom surface for chat history (PRIV-143)
	loomWSDetail   map[ScreenID]*loomBlockSurface // one persistent loom surface per workspace detail (PRIV-143)
	loomConfig     *loomFormHolder                // persistent loom surface for config (PRIV-151)
	loomPlan       *loomFormHolder                // persistent loom surface for plan (PRIV-151)
	loomChromeSurf *loomChromeHolder              // persistent loom surface for chrome (PRIV-145)
	loomHelp       *loomHelpHolder                // persistent loom surface for help overlay (PRIV-145)
	root           *rootHolder                    // the one persistent loom Surface for the whole screen (PRIV-168)

	width   int
	height  int
	resized bool // full repaint pending: View clears, next Update clears flag

	spinner spinner.Model

	loading    bool // first fetch only
	refreshing bool
	fetched    bool
	issues     []api.Issue
	err        error

	cursor        int
	offset        int // first rendered row (viewport)
	filters       Filters
	search        string  // accepted `/` query, "" = no search
	prevSearch    string  // query before the current search edit
	filterDim     int     // filter overlay dimension: 0 status, 1 assignee, 2 priority
	draftFilters  Filters // filter overlay draft, applied on Enter
	filterCursor  int
	meID          string // current-user assignee id for the "me" preset
	overlay       overlayKind
	helpOffset    int // first help line shown when the overlay scrolls
	notice        string
	currentScreen ScreenID

	states       map[ScreenID]screenState // per-screen cursor/scroll/filter
	backStack    []ScreenID
	forwardStack []ScreenID
	now          func() time.Time
	lastClick    clickMark

	detailFetch       DetailFetchFunc
	postComment       PostCommentFunc
	commentAction     CommentActionFunc
	commentBusy       bool
	createIssue       CreateIssueFunc
	plan              planState
	notifBackend      notify.Backend
	notifCfg          config.Notifications
	lastAPIKey        string
	lastAPITime       time.Time
	config            configState
	view              viewKind
	themePicker       themePickerState
	themeCfg          config.Config
	themeSave         func(config.Config) error
	anim              animState       // PRIV-363 active one-shot effect
	animationsEnabled bool            // animations_enabled config, default true
	pulse             bool            // PRIV-363 ambient running-dot phase (1 Hz)
	pulseArmed        bool            // pulse tick currently scheduled
	seenIssueIDs      map[string]bool // PRIV-363 ids already shown (new-row highlight)
	homeWelcomed      bool            // PRIV-363 welcome shown once

	auth             authState
	authFn           authFuncs
	detailID         string
	detailIssue      api.Issue
	detailPulls      []api.PullRequest // PRIV-288
	detailPullErr    bool
	comments         []api.Comment
	activity         []api.ActivityEntry
	activityErr      bool
	detailErr        error
	detailLoading    bool
	detailRefreshing bool
	detailFetched    bool
	detailTab        int // 0 comments, 1 activity
	detailCursor     int
	detailOffset     int // first rendered feed line (viewport)
	detailMode       detailMode
	composer         *textarea.Model
	attach           ComposerState
	upload           UploadFunc
	deleteAttachment DeleteAttachmentFunc
	clipboard        ClipboardFunc
	picker           bool
	pickerDir        string
	pickerCursor     int
	pickerEntries    []pickerEntry
	chipFocus        bool
	uploading        bool
	posting          bool
	postErr          error
	detailRefreshErr error

	updateIssue     UpdateIssueFunc
	assigneesFn     AssigneesFunc
	labelsFn        LabelsFunc
	issueLabelsFn   IssueLabelsFunc
	propsFn         PropertiesFunc
	setLabelsFn     SetIssueLabelsFunc
	setPropFn       SetIssuePropertyFunc
	unsetPropFn     UnsetIssuePropertyFunc
	assignees       []api.Assignee
	assigneeErr     error
	selectCreatedID string
	download        DownloadFunc
	openFn          OpenFunc
	saveFn          SaveFunc
	preview         previewState
	previewClear    string // Kitty delete emitted while closing
	// Detail edit bar (write.go): 0 status, 1 priority, 2 assignee,
	// 3 start date, 4 due date, 5 stage, 6 labels, 7 property.
	editFocus        int
	editStatus       int
	editPriority     int
	editAssignee     int
	editStart        string
	editDue          string
	editStage        int
	editLabels       []api.Label
	editCurrent      []api.Label
	editLabelSel     map[string]bool
	editLabelCursor  int
	editLabelTouched bool
	editProps        []api.IssueProperty
	editPropValues   map[string]string
	editPropOrig     map[string]string
	editPropIdx      int
	editSaving       bool
	editErr          error
	// M6 workspace screens (workspace.go).
	wsMyIssues        []api.Issue
	wsInbox           []api.InboxItem
	wsMyIssuesFn      func(ctx context.Context) ([]api.Issue, error)
	wsInboxFn         func(ctx context.Context) ([]api.InboxItem, error)
	rtClient          *api.RealtimeClient
	wsProjectsFn      func(ctx context.Context) ([]api.Project, error)
	wsRuntimesFn      func(ctx context.Context) ([]api.Runtime, error)
	wsProjectDetail   api.Project
	wsRuntimeDetail   api.Runtime
	wsGetProjectFn    func(ctx context.Context, id string) (api.Project, error)
	wsCreateProjectFn func(ctx context.Context, title string) (api.Project, error)
	wsDeleteProjectFn func(ctx context.Context, id string) error
	wsUpdateProjectFn func(ctx context.Context, id, title string) (api.Project, error)
	wsGetRuntimeFn    func(ctx context.Context, id string) (api.Runtime, error)
	wsUpdateRuntimeFn func(ctx context.Context, id, customName string) (api.Runtime, error)
	wsDeleteRuntimeFn func(ctx context.Context, id string) error
	wsAgentsFn        AgentsFunc
	wsWriteErr        error
	wsWriteID         string
	wsCreateAgentFn   func(ctx context.Context, name, runtimeID string) (api.Agent, error)
	wsUpdateAgentFn   func(ctx context.Context, id, name string) (api.Agent, error)
	wsDeleteAgentFn   func(ctx context.Context, id string) error
	wsCreateSquadFn   func(ctx context.Context, name, leaderID string) (api.Squad, error)
	wsUpdateSquadFn   func(ctx context.Context, id, name string) (api.Squad, error)
	wsDeleteSquadFn   func(ctx context.Context, id string) error
	wsCreateAutoFn    func(ctx context.Context, title, assigneeID string) (api.Autopilot, error)
	wsUpdateAutoFn    func(ctx context.Context, id, title string) (api.Autopilot, error)
	wsDeleteAutoFn    func(ctx context.Context, id string) error
	wsAgentRunsFn     AgentRunsFunc
	wsSquadsFn        SquadsFunc
	wsMembersFn       SquadMembersFunc
	wsRunsFn          RunsFunc
	wsRunMsgsFn       RunMessagesFunc
	wsSessionsFn      ChatSessionsFunc
	wsMessagesFn      ChatMessagesFunc
	wsSendFn          SendChatFunc
	wsChatCtxFn       ChatSendCtxFunc            // PRIV-288 quote/project context
	wsRegenFn         RegenerateQuickActionsFunc // PRIV-228
	wsCreateSessionFn RestartChatSessionFunc     // PRIV-228 restart
	wsVoiceFn         VoiceTranscribeFunc        // PRIV-228 voice
	wsChatErr         error                      // PRIV-228 quick/voice/restart error
	wsQuickBase       string                     // PRIV-228 signature before regenerate
	wsQuickPoll       int                        // PRIV-228 remaining history re-polls
	// Chat session CRUD (PRIV-218, chat.go).
	chatCreateFn   CreateChatSessionFunc
	chatDeleteFn   DeleteChatSessionFunc
	chatUpdateFn   UpdateChatSessionFunc
	chatPinFn      SetChatPinnedFunc
	chatArchiveFn  SetChatArchivedFunc
	chatForm       *textarea.Model
	chatFormEdit   bool
	chatFormID     string
	chatFormAgent  string
	chatSaving     bool
	chatErr        error
	chatDeleteID   string
	chatPickAgents []api.Agent
	chatPickErr    error
	wsAgents       []api.Agent
	wsAgent        api.Agent
	wsSquads       []api.Squad
	wsSquad        api.Squad
	wsMembers      []api.SquadMember
	wsRuns         []api.Run
	// Run aggregates over wsRuns, rebuilt once per applyWSLoaded (PRIV-306):
	// per-row O(len(wsRuns)) scans made View() quadratic in agents×runs.
	wsActiveByAgent map[string]int    // running/queued runs per agent id
	wsLastByAgent   map[string]string // latest StartedAt/CreatedAt per agent id
	wsActiveBySquad map[string]int    // active runs per squad id
	wsAggRuns       []api.Run         // wsRuns backing array the aggregates were built from
	wsAgentRuns     []api.Run
	wsSentBody      string
	wsSavedCursor   int
	wsSavedOffset   int
	wsRun           api.Run
	wsRunMsgs       []api.RunMessage
	wsSessions      []api.ChatSession
	wsMessages      []api.ChatMessage
	wsLoading       bool
	// wsAttempted marks screens whose list fetch completed, success or
	// error; wsLoadingScreens is the in-flight twin (PRIV-350).
	wsAttempted      map[ScreenID]bool
	wsLoadingScreens map[ScreenID]bool
	wsRefreshing     bool
	wsFetched        bool
	wsAgentsErr      bool     // last Agents fetch failed (Home aggregate)
	wsErrScreen      ScreenID // screen that set wsErr (per-screen error)
	wsListScreen     ScreenID
	wsErr            error
	wsDetailLoading  bool
	wsDetailErr      error
	wsMode           wsMode
	wsDetailID       string
	wsRunID          string
	wsChatID         string
	wsTab            int
	wsCursor         int
	wsOffset         int
	wsScroll         int
	wsStatusFilter   string
	wsFilterDraft    string
	wsSearch         string
	wsComposer       *textarea.Model
	wsSending        bool
	wsSendErr        error
	// Projects (PRIV-214, projects.go).

	projListFn         ProjectsFunc
	projGetFn          ProjectFunc
	projCreateFn       CreateProjectFunc
	projUpdateFn       UpdateProjectFunc
	projDeleteFn       DeleteProjectFunc
	projArchiveFn      ArchiveProjectFunc
	projRestoreFn      RestoreProjectFunc
	projIssuesFn       ProjectIssuesFunc
	projSetIssueFn     SetIssueProjectFunc
	projMembersFn      ProjectMembersFunc
	projAddMembersFn   AddProjectMembersFunc
	projRemoveMemberFn RemoveProjectMemberFunc
	projWSMembersFn    WorkspaceMembersFunc
	projResourcesFn    ProjectResourcesFunc
	projCreateResFn    CreateProjectResourceFunc
	projUpdateResFn    UpdateProjectResourceFunc
	projDeleteResFn    DeleteProjectResourceFunc
	wsProjects         []api.Project
	pinListFn          PinsFunc
	pinCreateFn        CreatePinFunc
	pinDeleteFn        DeletePinFunc
	pinReorderFn       ReorderPinsFunc
	feedbackFn         FeedbackFunc
	whatsNewSeenFn     WhatsNewSeenFunc
	wsPins             []api.Pin
	pinForm            [2]string
	pinFormFocus       int
	feedbackKind       string
	wsProject          api.Project
	wsProjectIssues    []api.Issue
	wsProjectMembers   []api.ProjectMember
	wsProjectResources []api.ProjectResource
	projFormEdit       bool
	projFormID         string
	projTitle          *textarea.Model
	projDesc           *textarea.Model
	projFormFocus      int // 0 title, 1 description
	projStatus         string
	projPriority       string
	projFormErr        error
	projSaving         bool
	projConfirm        string // delete, archive, restore, remove-member, delete-resource
	projConfirmTarget  string // member user_id or resource id
	projConfirmReturn  string // "members" | "resources" | "" (cancel destination)
	projConfirmDetail  bool   // confirm opened from detail (cancel returns there)
	projAddIssues      []api.Issue
	projAddLoading     bool
	// Project members/resources (PRIV-225).
	projMembersLoading bool
	projResLoading     bool
	projWSLoading      bool
	projWSMembers      []api.WorkspaceMember
	projResFormEdit    bool
	projResFormID      string
	projResType        string // github_repo | local_directory
	projResValue       *textarea.Model
	projResRef         *textarea.Model
	projResLabel       *textarea.Model
	projResFocus       int // 0 value, 1 ref, 2 label
	// Project lead / check-in (PRIV-287).
	projLeadFn      func(ctx context.Context) ([]api.WorkspaceMember, []api.Agent, error)
	projCheckinFn   func(ctx context.Context, id string) (api.ProjectCheckinStatus, error)
	projRunFn       func(ctx context.Context, id string) (api.ProjectCheckinStatus, error)
	projLeadCands   []leadChoice
	projCheckin     api.ProjectCheckinStatus
	projLeadLoad    bool
	projCheckinLoad bool
	// Runtimes (PRIV-227, runtimes.go).
	rtListFn         RuntimesFunc
	rtGetFn          RuntimeFunc
	rtUpdateFn       UpdateRuntimeFunc
	rtDeleteFn       DeleteRuntimeFunc
	rtUnbindFn       UnbindRuntimeFunc
	rtUsageFn        RuntimeUsageFunc
	rtUsageByAgentFn RuntimeUsageByAgentFunc
	rtLimitsFn       RuntimeRateLimitsFunc
	rtProfilesFn     RuntimeProfilesFunc
	rtProfiles       []api.RuntimeProfile
	rtProfilesErr    error
	rtProfileCursor  int
	wsRuntimes       []api.Runtime
	wsRuntime        api.Runtime
	rtUsage          []api.RuntimeUsage
	rtUsageByAgent   []api.RuntimeUsage
	rtUsageErr       error
	rtLimitsErr      error
	rtLimits         *api.RuntimeRateLimits
	rtFormID         string
	rtName, rtMax    *textarea.Model
	rtFormFocus      int // 0 name, 1 max
	rtVisibility     string
	rtFormErr        error
	rtSaving         bool
	rtConfirm        string // delete, unbind
	rtConflictIDs    []string
	rtConflictNames  []string
	// Apps (PRIV-231, apps.go).
	appOverviewFn        AppsOverviewFunc
	appCatalogFn         AppCatalogFunc
	appConnectTeamFn     ConnectAppFunc
	appConnectPersonalFn ConnectAppFunc
	appDisconnectFn      DisconnectAppFunc
	appRequestFn         RequestTeamAppFunc
	appDismissFn         DismissTeamAppFunc
	wsApps               api.AppsOverview
	wsAppCatalog         []api.AppCatalogEntry
	wsAppSlug            string
	appErr               error
	// Members & invitations (PRIV-222, members.go).
	memListFn       MembersFunc
	memCreateFn     CreateMemberFunc
	memUpdateFn     UpdateMemberFunc
	memSetProjFn    SetMemberProjectsFunc
	memDeleteFn     DeleteMemberFunc
	memLeaveFn      LeaveCurrentWorkspaceFunc
	memWsInvFn      WorkspaceInvitationsFunc
	memRevokeInvFn  RevokeInvitationFunc
	memMyInvFn      MyInvitationsFunc
	memGetInvFn     GetInvitationFunc
	memAcceptFn     AcceptInvitationFunc
	memDeclineFn    DeclineInvitationFunc
	memCreateLinkFn CreateShareLinkFunc
	memLinksFn      ShareLinksFunc
	memRevokeLinkFn RevokeShareLinkFunc
	wsMemList       []api.Member
	wsInvitations   []api.Invitation
	wsMyInvitations []api.Invitation
	wsShareLinks    []api.ShareLink
	wsMemDetail     api.Member
	wsMemInv        api.Invitation
	memInvMine      bool
	memEmail        *textarea.Model
	memRole         string
	memFormID       string
	memFormMember   api.Member
	memPick         []bool
	memPickCursor   int
	memConfirm      string
	memConfirmID    string
	memErr          error
	memSaving       bool
	// Workspaces (PRIV-221, workspaces.go).
	wsListFn           WorkspacesFunc
	wsUpdateFn         UpdateWorkspaceFunc
	wsDeleteFn         DeleteWorkspaceFunc
	wsLeaveFn          LeaveWorkspaceFunc
	wsListSwitchFn     SwitchWorkspaceFunc
	wsWorkspaces       []api.Workspace
	currentWorkspaceID string
	wsNeedSwitch       bool
	wsEditID           string
	wsEditFocus        int // 0 name, 1 description, 2 context, 3 prefix
	wsName             *textarea.Model
	wsDesc             *textarea.Model
	wsCtx              *textarea.Model
	wsPrefix           *textarea.Model
	wsEditErr          error
	wsEditSaving       bool
	wsEditConfirm      string // delete, leave
	wsCreateSwitchFn   SwitchWorkspaceFunc
	wsCreateFocus      int // 0 name, 1 slug, 2 description
	wsCreateErr        error
	// Skills (PRIV-230, skills.go).
	skillListFn       SkillsFunc
	skillGetFn        SkillFunc
	skillCreateFn     CreateSkillFunc
	skillUpdateFn     UpdateSkillFunc
	skillDeleteFn     DeleteSkillFunc
	skillImportFn     ImportSkillFunc
	skillRefreshFn    RefreshSkillFunc
	skillVersionsFn   SkillVersionsFunc
	skillVersionFn    SkillVersionFunc
	skillRestoreFn    RestoreSkillVersionFunc
	wsSkills          []api.SkillSummary
	wsSkill           api.Skill
	wsSkillVersions   []api.SkillVersionSummary
	wsSkillVersion    api.SkillVersion
	wsSkillVersionNum int
	skillFormEdit     bool
	skillFormID       string
	skillName         *textarea.Model
	skillDesc         *textarea.Model
	skillContent      *textarea.Model
	skillFiles        *textarea.Model
	skillImportURL    *textarea.Model
	skillFormFocus    int
	skillVisibility   string
	skillFormErr      error
	skillSaving       bool
	skillConfirm      string // delete, restore-version
	// Agents CRUD (PRIV-215, agents.go).
	agCreateFn        CreateAgentFunc
	agUpdateFn        UpdateAgentFunc
	agArchiveFn       ArchiveAgentFunc
	agRestoreFn       RestoreAgentFunc
	agCancelFn        CancelAgentTasksFunc
	agRuntimesFn      RuntimesFunc
	agBuilderFn       BuilderSessionFunc
	agRuntimes        []api.Runtime
	agRuntime         string
	agFormEdit        bool
	agFormID          string
	agName            *textarea.Model
	agDesc            *textarea.Model
	agInstr           *textarea.Model
	agModel           *textarea.Model
	agFormFocus       int // 0 name, 1 description, 2 instructions, 3 model
	agVisibility      string
	agPermission      string
	agMaxConc         int
	agTemplate        string
	agFormErr         error
	agSaving          bool
	agConfirm         string // archive, restore, cancel-tasks
	agFromDetail      bool
	agNewErr          error
	agBuilderSession  api.AgentBuilderSession
	agTemplateFn      AgentTemplatesFunc // PRIV-288 catalog
	agTemplates       []api.AgentTemplate
	agBuilderSendFn   BuilderSendFunc
	agBuilderMsgsFn   BuilderMsgsFunc
	agBuilderMsgs     []api.ChatMessage
	agBuilderComposer *textarea.Model
	agBuilderEditing  bool
	sqActivityFn      SquadActivityFunc // PRIV-288
	sqActivity        []api.ActivityEntry
	wsRunTickAt       time.Time // PRIV-288 run-detail tick
	chatQuoteID       string
	chatQuoteText     string
	chatProjectID     string
	// Usage dashboard (PRIV-232, usage.go).
	usageFn       UsageFunc
	usageDaily    []api.UsageDaily
	usageByAgent  []api.UsageByAgent
	usageBySquad  []api.UsageBySquad
	usageStorage  api.StorageUsage
	usageAppCalls api.AppCallUsage
	usageTab      int
	usageDays     int
	usageLoading  bool
	usageSeq      int // generation counter; stale usageLoadedMsg is dropped
	usageFetched  bool
	usageErr      error
	// Docs (PRIV-229, docs.go).
	docTreeFn          DocTreeFunc
	docCollabFn        DocCollabFunc
	docPresence        bool
	docPresenceEnabled bool
	docPresenceRev     int
	docPresenceAt      time.Time
	docPresenceErr     error
	docGetFn           DocFunc
	docCreateFn        CreateDocFunc
	docUpdateFn        UpdateDocFunc
	docMoveFn          MoveDocFunc
	docDeleteFn        DeleteDocFunc
	docCommentsFn      DocCommentsFunc
	docCreateCommentFn CreateDocCommentFunc
	docResolveFn       SetDocCommentResolvedFunc
	docDeleteCommentFn DeleteDocCommentFunc
	docVersionsFn      DocVersionsFunc
	docVersionFn       DocVersionFunc
	docCreateFolderFn  CreateDocFolderFunc
	docRenameFolderFn  RenameDocFolderFunc
	docMoveFolderFn    MoveDocFolderFunc
	docDeleteFolderFn  DeleteDocFolderFunc
	docReorderFn       ReorderDocTreeFunc
	wsDocFolders       []api.DocFolder
	wsDocs             []api.DocSummary
	wsDoc              api.Doc
	wsDocComments      []api.DocComment
	wsDocVersions      []api.DocVersion
	wsDocVersion       api.DocVersion
	docCollapsed       map[string]bool
	docFormEdit        bool
	docFormID          string
	docFormFolder      *string
	docTitle           *textarea.Model
	docContent         *textarea.Model
	docFormFocus       int
	docFormErr         error
	docSaving          bool
	docConfirm         string
	docConfirmID       string
	docFolderEdit      bool
	docFolderID        string
	docFolderParent    *string
	docFolderTitle     *textarea.Model
	docCommentBody     *textarea.Model
	docPickKind        string
	docPickID          string
	// Squads CRUD + members (PRIV-216, squads.go).
	sqCreateFn       SquadCreateFunc
	sqUpdateFn       SquadUpdateFunc
	sqDeleteFn       SquadDeleteFunc
	sqAddMemFn       SquadAddMemberFunc
	sqRemMemFn       SquadRemoveMemberFunc
	sqRoleFn         SquadMemberRoleFunc
	sqFormEdit       bool
	sqFormID         string
	sqName           *textarea.Model
	sqDesc           *textarea.Model
	sqInstr          *textarea.Model
	sqFormFocus      int // 0 name, 1 description, 2 instructions
	sqHandoff        string
	sqLeaderIdx      int // -1 = target leader not yet resolved
	sqLeaderIDTarget string
	sqAgents         []api.Agent
	sqFormErr        error
	sqSaving         bool
	sqConfirm        string // delete, remove-member
	sqPick           []api.Assignee
	sqPickCursor     int
	sqPickLoad       bool
	sqRole           *textarea.Model
	sqRoleIsAdd      bool // role form: true = add member, false = edit member role
	sqPending        api.Assignee
	sqPendingMem     api.SquadMember
	exView           string
	exCursor         int
	exErr            error
	exNotice         string
	exLoading        bool
	exWorkspaceID    string
	exQoder          api.QoderConnection
	exQForm          [6]*textarea.Model
	exQFocus         int
	exQEdit          bool
	exQEnvs          []map[string]any
	exSkills         []api.RuntimeLocalSkillSummary
	exRuntimeID      string
	exWakeups        []api.ChatWakeup
	exPinned         []api.ChatPinnedAgent
	exPending        []api.PendingChatTaskItem
	exChatTab        int
	exImp            [4]*textarea.Model
	exImpFocus       int
	exImpAgent       int
	exExportFn       SquadExportFunc
	exImportFn       SquadImportFunc
	exQGetFn         QoderGetFunc
	exQSaveFn        QoderSaveFunc
	exQResumeFn      QoderResumeFunc
	exQCheckFn       QoderCheckFunc
	exQStopFn        QoderStopFunc
	exQDiscFn        QoderDisconnectFunc
	exQEnvFn         QoderEnvsFunc
	exSkillListFn    SkillListFunc
	exSkillImpFn     SkillImportFunc
	exWakeFn         ChatWakeupsFunc
	exMyWakeFn       MyChatWakeupsFunc
	exWakeActFn      ChatWakeupActionFunc
	exPinListFn      ChatPinnedListFunc
	exPinFn          ChatPinFunc
	exUnpinFn        ChatUnpinFunc
	exPendFn         PendingTasksFunc
	exPendClearFn    ClearPendingFunc
	wsNotice         string
	extras           extrasState
	extrasFn         SettingsExtraFuncs
	wsAtBottom       bool
	wsWasAtBottom    bool
	homeCursor       int
	deleteIssue      DeleteIssueFunc
	wsCursor2        int // workspace-switcher cursor
	board            bool
	boardCol         int
	boardRow         int
	boardOffset      int // first visible column (narrow terminals)
	boardMoving      bool
	// Inbox (PRIV-279, inbox.go).
	inboxListFn    InboxListFunc
	inboxReadFn    InboxReadFunc
	inboxUnreadFn  InboxReadFunc
	inboxArchiveFn InboxReadFunc
	inboxSnoozeFn  InboxSnoozeFunc
	inboxMarkAllFn InboxMarkAllFunc
	inboxItems     []api.InboxItem
	inboxCursor    int
	inboxOffset    int
	inboxLoading   bool
	inboxBusy      bool
	inboxFetched   bool
	inboxErr       error
	// Issue extras (PRIV-237, extras.go).
	exMarkRead          MarkReadFunc
	exMarkUnread        MarkUnreadFunc
	exSubscribe         SubscribeFunc
	exUnsubscribe       UnsubscribeFunc
	exAddIssueReac      AddIssueReactionFunc
	exAddCommentReac    AddCommentReactionFunc
	exRemoveIssueReac   RemoveIssueReactionFunc
	exRemoveCommentReac RemoveCommentReactionFunc
	exListViews         ListIssueViewsFunc
	exCreateView        CreateIssueViewFunc
	exUpdateView        UpdateIssueViewFunc
	exDeleteView        DeleteIssueViewFunc
	exListWorkflows     ListWorkflowsFunc
	exCreateWorkflow    CreateWorkflowFunc
	exDeleteWorkflow    DeleteWorkflowFunc
	exSetHandoff        SetHandoffFunc
	exPreviewHandoff    PreviewHandoffFunc
	exKind              int
	exViews             []api.IssueView
	exWorkflows         []api.IssueWorkflow
	exWorkflow          api.IssueWorkflow
	exForm              bool
	exFormPrompt        string
	exFormTA            *textarea.Model
	exConfirm           string
	exReacIdx           int
	exReturnDetail      bool // extras opened from detail: Esc returns there
	exExportConfirm     bool // x on an existing issues.csv: y/n first
	exListSubscribers   ListSubscribersFunc
	exListCommentReacts ListCommentReactionsFunc
	exUnsubSubtree      UnsubscribeFunc
	exSubscribers       []api.Subscriber
	exCommentReacts     []api.Reaction
	exCommentID         string
	// Global actions + search (PRIV-223).
	globalSearchFn SearchFunc
	gsQuery        string
	gsSeq          int
	gsCursor       int
	gsLoading      bool
	gsErr          error
	gsIssues       []api.SearchIssueResult
	gsProjects     []api.SearchProjectResult
	gsDocs         []api.SearchDocResult
	gsFilter       int // gsFilterAll|Issues|Projects|Docs|Commands
	gaCursor       int
	wsCreateFn     CreateWorkspaceFunc
	wsSwitchFn     SwitchWorkspaceFunc
	wsFormOpen     bool
	wsFormName     *textarea.Model
	wsFormSlug     *textarea.Model
	wsFormDesc     *textarea.Model
	wsFormFocus    int // 0 name, 1 slug, 2 description
	wsFormErr      error
	wsCreating     bool
	// Agent details (PRIV-226, agentdetail.go).
	adGetFn       AgentDetailFunc
	adUpdFn       AgentUpdateFunc
	adEnvGetFn    AgentEnvGetFunc
	adEnvPutFn    AgentEnvPutFunc
	adSkillsFn    AgentSkillsFunc
	adCatalogFn   AgentCatalogFunc
	adSetFn       AgentSkillsSetFunc
	adAddFn       AgentSkillsAddFunc
	adToggleFn    AgentSkillToggleFunc
	adRemoveFn    AgentSkillRemoveFunc
	adAppsGetFn   AgentAppsGetFunc
	adAppsPutFn   AgentAppsPutFunc
	wsEnv         api.AgentEnv
	wsAgentSkills []api.AgentSkillSummary
	wsAgentApps   []api.AgentApp
	wsChannels    []api.ChannelInstallation
	adEditor      *textarea.Model
	adPick        []api.AgentSkillSummary
	adPickSet     bool
	adPickSel     map[string]bool
	adPickLoading bool
	adSaving      bool
	adErr         error
	// Code settings (PRIV-234, code.go).
	codeWsFn         CurrentWorkspaceFunc
	codeUpdFn        UpdateWorkspaceFunc
	codeGHListFn     GHInstallationsFunc
	codeGHConnectFn  GHConnectURLFunc
	codeGHDelFn      GHDeleteFunc
	codeGHReposFn    GHReposFunc
	codeVCSListFn    VCSListFunc
	codeVCSConnectFn VCSConnectFunc
	codeVCSDelFn     VCSDeleteFunc
	codeVCSRotateFn  VCSRotateFunc
	codePluginsFn    PluginsFunc
	wsWorkspace      api.Workspace
	codeGH           api.GitHubInstallationsResponse
	codeVCS          api.VCSConnectionsResponse
	codePlugins      []api.PluginInstallation
	codeErr          error
	codeFormKind     string
	codeFormFocus    int
	codeProvider     api.VCSProvider
	codeF0, codeF1   *textarea.Model
	codeConfirm      string
	codeConfirmID    string
	codePickRepos    []api.GitHubRepository
	codePickSel      map[int64]bool
	// Settings (PRIV-233).
	workspaceID         string
	stGetMe             func(ctx context.Context) (api.User, error)
	stUpdateMe          func(ctx context.Context, req api.UpdateMeRequest) (api.User, error)
	stGHConnect         func(ctx context.Context) (api.MeGitHubConnectResponse, error)
	stGHDisc            func(ctx context.Context) (api.User, error)
	stDeleteAcct        func(ctx context.Context, email, code string, workspaceIDs []string) error
	stTFStatus          func(ctx context.Context) (api.TwoFactorStatus, error)
	stTFSetup           func(ctx context.Context, emailCode string) (api.TotpSetup, error)
	stTFConfirm         func(ctx context.Context, code string) ([]string, error)
	stTFDisable         func(ctx context.Context, code string) (api.TwoFactorStatus, error)
	stNotifGet          func(ctx context.Context) (api.NotificationPreferences, error)
	stNotifSet          func(ctx context.Context, prefs map[string]string) (api.NotificationPreferences, error)
	stPrefsGet          func(ctx context.Context) (api.UserPreferences, error)
	stPrefsSet          func(ctx context.Context, p api.UserPreferences) (api.UserPreferences, error)
	stLabels            func(ctx context.Context) ([]api.Label, error)
	stLabelCreate       func(ctx context.Context, req api.CreateLabelRequest) (api.Label, error)
	stLabelUpdate       func(ctx context.Context, id string, req api.UpdateLabelRequest) (api.Label, error)
	stLabelDel          func(ctx context.Context, id string) error
	stStatuses          func(ctx context.Context) ([]api.IssueStatusEntry, error)
	stStatusCreate      func(ctx context.Context, req api.CreateIssueStatusRequest) (api.IssueStatusEntry, error)
	stStatusUpdate      func(ctx context.Context, id string, req api.UpdateIssueStatusRequest) (api.IssueStatusEntry, error)
	stStatusArch        func(ctx context.Context, id string) (api.IssueStatusEntry, error)
	stProps             func(ctx context.Context) ([]api.IssueProperty, error)
	stPropCreate        func(ctx context.Context, req api.CreatePropertyRequest) (api.IssueProperty, error)
	stPropUpdate        func(ctx context.Context, id string, req api.UpdatePropertyRequest) (api.IssueProperty, error)
	settingsTab         int
	settingsMode        int
	settingsCursor      int
	settingsLoading     bool
	settingsFetched     bool
	settingsErr         error
	settingsNotice      string
	settingsMe          api.User
	settingsTF          api.TwoFactorStatus
	settingsTotp        api.TotpSetup
	settingsGHURL       string
	settingsRecovery    []string
	settingsNotif       map[string]string
	settingsNotifDraft  map[string]string
	settingsLabels      []api.Label
	settingsStatuses    []api.IssueStatusEntry
	settingsProps       []api.IssueProperty
	settingsFormFocus   int
	settingsTaxKind     int
	settingsTaxEdit     bool
	settingsTaxID       string
	settingsTaxFocus    int
	settingsTaxColor    string
	settingsTaxCategory string
	settingsTaxType     string
	settingsName        *textarea.Model
	settingsDesc        *textarea.Model
	settingsTimezone    *textarea.Model
	settingsLanguage    *textarea.Model
	settingsGitName     *textarea.Model
	settingsGitEmail    *textarea.Model
	settingsCode        *textarea.Model
	settingsTaxName     *textarea.Model
	settingsTaxDesc     *textarea.Model
	stGetWorkspace      func(ctx context.Context, id string) (api.Workspace, error)
	stUpdateWorkspace   func(ctx context.Context, id string, req api.UpdateWorkspaceRequest) (api.Workspace, error)
	settingsWorkspace   api.Workspace
	settingsWSName      *textarea.Model
	settingsWSDesc      *textarea.Model
	settingsWSContext   *textarea.Model
	settingsWSPrefix    *textarea.Model
	settingsPrefs       api.UserPreferences // loaded (server)
	settingsPrefsDraft  api.UserPreferences // edited in Preferences tab
	settingsPrefChat    *textarea.Model     // comma-separated chat agent IDs
	settingsPrefCapture string              // shortcut action awaiting a key, "" = none
	keyOverrides        map[string]string   // action -> key, applied by keyFor

	// Autopilots (PRIV-217, autopilots.go).
	autoListFn                                          AutopilotsFunc
	autoGetFn                                           AutopilotFunc
	autoCreateFn                                        CreateAutopilotFunc
	autoUpdateFn                                        UpdateAutopilotFunc
	autoDeleteFn                                        DeleteAutopilotFunc
	autoCreateTrigFn                                    CreateTriggerFunc
	autoDeleteTrigFn                                    DeleteTriggerFunc
	autoRunsFn                                          AutopilotRunsFunc
	autoRunFn                                           AutopilotRunFunc
	autoTriggerFn                                       TriggerAutopilotFunc
	autoWakeupsFn                                       SystemWakeupsFunc
	autoDeliveriesFn                                    AutopilotDeliveriesFunc
	wsAutopilots                                        []api.Autopilot
	wsAuto                                              api.Autopilot
	wsAutoTriggers                                      []api.AutopilotTrigger
	wsAutoRuns                                          []api.AutopilotRun
	wsAutoDeliveries                                    []api.WebhookDelivery
	wsWakeups                                           []api.WorkspaceSystemWakeup
	wsAutoRun                                           api.AutopilotRun
	autoFormEdit                                        bool
	autoFormID                                          string
	autoFormFocus                                       int
	autoExecMode, autoStatus                            string
	autoTitle, autoDesc, autoAssignee, autoWebhookLabel *textarea.Model
	autoCron, autoTimezone, autoScheduleLabel           *textarea.Model
	autoSubscribers                                     *textarea.Model
	autoFormErr                                         error
	autoSaving                                          bool
	autoConfirm, autoConfirmTriggerID                   string
	autoWebhookErr, autoScheduleErr                     error
	autoTemplate                                        *api.AutopilotTemplate
	autoTemplateCursor                                  int
	autoSubsErr                                         error
	autoDeliveriesErr                                   error

	autoTriggerCursor int
	fetchQuery        FetchQueryFunc
	moveIssue         MoveIssueFunc
	batchDelete       BatchDeleteFunc
	quickCreate       QuickCreateFunc
	updateCommentFn   UpdateCommentFunc
	deleteCommentFn   DeleteCommentFunc
	meFn              MeFunc
	listSort, listDir string
	listOffset        int
	selected          map[string]bool
	batchPending      bool
	myScope           string // assigned|created|agents|all
	quickPrompt       string
	quickMode         bool
	editingComment    string // comment id edited in composer, "" = new
	// Issue relations / tasks / wakeups (PRIV-213, relations.go).
	relChildren         ChildrenFunc
	relDups             DuplicatesFunc
	relSetParent        SetParentFunc
	relAddBlocker       BinaryIssueFunc
	relRemoveBlocker    BinaryIssueFunc
	relAddBlocking      BinaryIssueFunc
	relRemoveBlocking   BinaryIssueFunc
	relMarkDup          BinaryIssueFunc
	relTasks            TasksFunc
	relRerun            RerunFunc
	relCancel           CancelTaskFunc
	relWakeups          WakeupsFunc
	relSysWakeups       IssueSystemWakeupsFunc
	relCreateWakeup     CreateWakeupFunc
	wkEnable            WakeupActionFunc
	wkDisable           WakeupActionFunc
	wkRestore           WakeupActionFunc
	wkTrigger           WakeupActionFunc
	wkDelete            WakeupActionFunc
	wkEdit              EditWakeupFunc
	wkSysUpdate         SystemWakeupUpdateFunc
	children            []api.Issue
	dups                api.Duplicates
	tasks               []api.AgentTask
	wakeups             []api.IssueWakeup
	sysWakeups          []api.SystemWakeup
	relErr              error
	pickKind            string
	lastPickKind        string
	pickCursor          int
	wakeForm            bool
	wakeFormFocus       int
	wakeFormAgent       int
	wakeFormKind        int
	wakeFormInstruction string
	wakeFormValue       string
	wakeEdit            bool
	wakeEditSystem      bool
	wakeEditID          string
	wakeEditExpected    string
	wakeEditRevision    int
}

// NewModel builds a model using the process environment for color/TERM.
func NewModel(fetch FetchFunc, host string) Model {
	st, dumb := defaultStyles()
	return newModel(fetch, host, st, dumb)
}

// NewModelWithDetail is NewModel plus injected detail/post functions.
func NewModelWithDetail(fetch FetchFunc, detail DetailFetchFunc, post PostCommentFunc, host string) Model {
	st, dumb := defaultStyles()
	return newModelWithDetail(fetch, detail, post, host, st, dumb)
}

func newModel(fetch FetchFunc, host string, st styles, dumb bool) Model {
	return newModelWithDetail(fetch, nil, nil, host, st, dumb)
}

func newModelWithDetail(fetch FetchFunc, detail DetailFetchFunc, post PostCommentFunc, host string, st styles, dumb bool) Model {
	return newModelWithWrite(fetch, detail, post, nil, nil, nil, host, st, dumb)
}

func newModelWithWrite(fetch FetchFunc, detail DetailFetchFunc, post PostCommentFunc, create CreateIssueFunc, update UpdateIssueFunc, assignees AssigneesFunc, host string, st styles, dumb bool) Model {
	ta := textarea.New()
	ta.Placeholder = "Write a comment…"
	ta.SetHeight(3)
	ta.ShowLineNumbers = false
	return Model{
		settingsName: newTA(), settingsDesc: newTA(), settingsTimezone: newTA(),
		settingsLanguage: newTA(), settingsGitName: newTA(), settingsGitEmail: newTA(),
		settingsCode: newTA(), settingsTaxName: newTA(), settingsTaxDesc: newTA(),
		settingsWSName: newTA(), settingsWSDesc: newTA(), settingsWSContext: newTA(), settingsWSPrefix: newTA(),
		settingsPrefChat: newTA(), keyOverrides: map[string]string{},
		fetch:             fetch,
		detailFetch:       detail,
		postComment:       post,
		createIssue:       create,
		updateIssue:       update,
		assigneesFn:       assignees,
		plan:              newPlanState(),
		docCollapsed:      map[string]bool{},
		host:              host,
		st:                st,
		dumb:              dumb,
		loomSurf:          newLoomIssuesSurface(),
		windows:           newWindowRegistry(),
		winFocus:          WinBody,
		loomWS:            map[ScreenID]*loomSurface{},
		loomDetail:        &loomBlockHolder{ls: newLoomBlockSurface()},
		loomChat:          &loomBlockHolder{ls: newLoomBlockSurface()},
		loomWSDetail:      map[ScreenID]*loomBlockSurface{},
		loomConfig:        &loomFormHolder{ls: newLoomFormSurface()},
		loomPlan:          &loomFormHolder{ls: newLoomFormSurface()},
		loomChromeSurf:    &loomChromeHolder{ls: newLoomChromeSurface()},
		loomHelp:          &loomHelpHolder{ls: newLoomHelpSurface()},
		root:              &rootHolder{ls: newRootSurface()},
		spinner:           spinner.New(),
		loading:           true,
		animationsEnabled: true,
		seenIssueIDs:      map[string]bool{},
		currentScreen:     InitialScreen(),
		states:            map[ScreenID]screenState{},
		now:               time.Now,
		composer:          &ta,
		wsComposer: func() *textarea.Model {
			wc := textarea.New()
			wc.Placeholder = "Write a message…"
			wc.SetHeight(3)
			wc.ShowLineNumbers = false
			return &wc
		}(),
		clipboard: ClipboardImagePath,
	}
}

func newModelWithPlan(fetch FetchFunc, detail DetailFetchFunc, post PostCommentFunc, create CreateIssueFunc, host string, st styles, dumb bool) Model {
	return newModelWithWrite(fetch, detail, post, create, nil, nil, host, st, dumb)
}

func newTA() *textarea.Model { t := textarea.New(); return &t }

func updTA(ta *textarea.Model, msg keyMsg) (*textarea.Model, tea.Cmd) {
	u, c := ta.Update(toTeaKey(msg))
	return &u, c
}

// NewModelWithWrite is NewModelWithDetail plus the M5 write functions.
func NewModelWithWrite(fetch FetchFunc, detail DetailFetchFunc, post PostCommentFunc, create CreateIssueFunc, update UpdateIssueFunc, assignees AssigneesFunc, host string) Model {
	st, dumb := defaultStyles()
	return newModelWithWrite(fetch, detail, post, create, update, assignees, host, st, dumb)
}

// NewModelWithPlan is NewModelWithDetail plus the plan create function.
func NewModelWithPlan(fetch FetchFunc, detail DetailFetchFunc, post PostCommentFunc, create CreateIssueFunc, host string) Model {
	st, dumb := defaultStyles()
	return newModelWithWrite(fetch, detail, post, create, nil, nil, host, st, dumb)
}

// WithUpload returns m with injected upload/clipboard functions (run.go).
func (m Model) WithDelete(d DeleteAttachmentFunc) Model { m.deleteAttachment = d; return m }

func (m Model) WithUpload(u UploadFunc, cb ClipboardFunc) Model {
	m.upload, m.clipboard = u, cb
	if m.clipboard == nil {
		m.clipboard = ClipboardImagePath
	}
	return m
}

// WithDownload returns m with injected preview download/open/save
// functions (run.go). Download fetches the thumbnail when set.
func (m Model) WithDownload(dl DownloadFunc, op OpenFunc, save SaveFunc) Model {
	m.download, m.openFn, m.saveFn = dl, op, save
	return m
}

// batchInitModel runs applyClient's cmd (fetch + Home agents/runs)
// together with the inner model's Init, exactly once each.
type batchInitModel struct {
	Model
	init tea.Cmd
}

func (b batchInitModel) Init() tea.Cmd { return tea.Batch(b.init, b.Model.Init()) }
func (b batchInitModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	return b.Model.Update(msg)
}

func (m Model) Init() tea.Cmd {
	if m.view == viewConfig {
		return m.notifStatusCmd() // gate: D-Bus check async, no API fetch
	}
	// Home shows agents/runs aggregates. applyClient already issued
	// them via homeEnter (wsLoading set); only fetch here when no
	// Home fetch is in flight or done, so startup fetches exactly once.
	if m.currentScreen == ScreenHome && m.wsAgentsFn != nil && !m.wsLoading && !m.wsFetched {
		if !m.animationsEnabled || m.dumb || reducedMotion(os.LookupEnv) {
			return tea.Batch(m.fetchCmd(), m.wsListCmd(ScreenAgents), m.wsListCmd(ScreenRuns))
		}
		return tea.Batch(m.fetchCmd(), func() tea.Msg { return m.spinner.Tick() }, m.wsListCmd(ScreenAgents), m.wsListCmd(ScreenRuns))
	}
	if !m.animationsEnabled || m.dumb || reducedMotion(os.LookupEnv) {
		return m.fetchCmd() // reduced motion / animations off: no spinner ticks
	}
	return tea.Batch(m.fetchCmd(), themeWatchCmd(), func() tea.Msg { return m.spinner.Tick() })
}

// wsScreenErr is wsErr only when it belongs to the current screen:
// a success on another screen must not clobber this screen's error.
func (m Model) wsScreenErr() error {
	if m.wsErrScreen == m.currentScreen {
		return m.wsErr
	}
	return nil
}

func (m Model) fetchCmd() tea.Cmd {
	if m.fetch == nil {
		return nil
	}
	fetch := m.fetch
	return func() tea.Msg {
		issues, err := fetch(context.Background())
		return issuesLoadedMsg{issues: issues, err: err}
	}
}

func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case keyMsg, tea.KeyPressMsg, tea.MouseClickMsg, tea.MouseReleaseMsg, tea.MouseWheelMsg, tea.MouseMotionMsg, tea.WindowSizeMsg:
		m = m.cancelAnim() // any input cancels a running effect
	case animTickMsg:
		m2, cmd := m.stepAnim()
		return m2, cmd
	case pulseTickMsg:
		m2, cmd := m.stepPulse()
		return m2, cmd
	}
	if _, ok := msg.(tea.WindowSizeMsg); !ok {
		m.resized = false
	}
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height, m.resized = msg.Width, msg.Height, true
		m.multiRelayout()
		m.syncComposerSize()
		m.wsComposer.SetWidth(max(1, m.width-2))
		if m.preview.open {
			old := m.preview.proto
			m.preview.proto = DetectImageProtocol(os.Getenv, msg.Width)
			if old == ProtocolKitty && m.preview.proto != ProtocolKitty {
				m.previewClear = KittyDelete(m.preview.kittyID)
			}
			m.renderPreview()
		}
		if m.view == viewDetail {
			m.clampDetailCursor()
		} else if m.view == viewPlan {
			m.syncPlanSize()
		} else {
			m.clampCursor()
		}
		if m.view == viewList && m.currentScreen == ScreenIssues {
			m.clampOffset()
			if m.board {
				m.clampBoard()
			}
		} else if m.view == viewList && m.currentScreen == ScreenInbox {
			m.inboxClamp()
		} else if m.view == viewList && isWorkspaceScreen(m.currentScreen) {
			m.clampWSList()
		}
		if m.previewClear != "" {
			return m, func() tea.Msg { return previewClearedMsg{} }
		}
		return m, nil
	case spinner.TickMsg:
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	case issuesLoadedMsg:
		m.loading, m.refreshing, m.fetched = false, false, true
		if msg.err != nil {
			hadErr := m.err != nil
			m.err = msg.err
			if !hadErr {
				m, ac := m.startAnim(animBanner, "")
				return m, tea.Batch(m.apiErrorCmd("issues", msg.err), ac)
			}
			return m, m.apiErrorCmd("issues", msg.err)
		}
		m.issues = msg.issues
		if m.issues == nil {
			m.issues = []api.Issue{}
		}
		m.err = nil
		m.cursor, m.offset = 0, 0
		if m.seenIssueIDs == nil {
			m.seenIssueIDs = map[string]bool{}
		}
		var newID string
		for _, iss := range m.issues {
			if len(m.seenIssueIDs) > 0 && !m.seenIssueIDs[iss.ID] && newID == "" {
				newID = iss.ID
			}
			m.seenIssueIDs[iss.ID] = true
		}
		if newID != "" {
			m, ac := m.startAnim(animHighlight, newID)
			return m, ac
		}
		m.boardMoving = false
		if m.board {
			m.clampBoard()
		}
		return m, nil
	case detailLoadedMsg:
		return m.applyDetailLoaded(msg)
	case commentPostedMsg:
		return m.applyCommentPosted(msg)
	case commentActionMsg:
		return m.applyCommentAction(msg)
	case assigneesLoadedMsg:
		return m.applyAssigneesLoaded(msg)
	case editMetaLoadedMsg:
		return m.applyEditMetaLoaded(msg)
	case issueUpdatedMsg:
		return m.applyIssueUpdated(msg)
	case boardMovedMsg:
		return m.applyBoardMoved(msg)
	case issueExtrasMsg:
		return m.applyIssueExtras(msg)
	case attachmentUploadedMsg:
		return m.applyAttachmentUploaded(msg)
	case relLoadedMsg:
		return m.applyRelLoaded(msg)
	case relActionMsg:
		return m.applyRelAction(msg)
	case planCreatedMsg:
		return m.applyPlanCreated(msg)
	case loginSentMsg:
		return m.applyLoginSent(msg)
	case connTestMsg:
		return m.applyConnTest(msg), nil
	case loginVerifiedMsg:
		return m.applyLoginVerified(msg)
	case globalSearchMsg:
		return m.applyGlobalSearch(msg)
	case loginFirstMsg:
		return m.applyLoginFirst(msg)
	case loginConfigMsg:
		return m.applyLoginConfig(msg)
	case loginPasskeyBeginMsg:
		return m.applyLoginPasskeyBegin(msg)
	case wsLoadedMsg:
		return m.applyWSLoaded(msg)
	case pinActionMsg:
		if msg.err != nil {
			m.notice = msg.err.Error()
		} else {
			m.notice = msg.notice
			return m, m.pinLoad()
		}
		return m, nil
	case rtEventMsg:
		return m.applyRTEvent(msg)
	case usageLoadedMsg:
		return m.applyUsageLoaded(msg)
	case codeLoadedMsg:
		return m.applyCodeLoaded(msg)
	case codeActionMsg:
		return m.applyCodeAction(msg)
	case codePickerMsg:
		m.wsMode, m.codePickRepos, m.codePickSel, m.wsCursor = wsCodePicker, msg.repos, map[int64]bool{}, 0
		return m, nil
	case projDetailMsg:
		return m.applyProjDetailMsg(msg)
	case projLeadMsg:
		m.projLeadLoad = false
		if msg.err != nil {
			m.projFormErr = msg.err
		} else {
			m.projLeadCands, m.wsCursor = msg.cands, 0
		}
		return m, nil
	case projCheckinMsg:
		m.projCheckinLoad = false
		if msg.err != nil {
			m.projFormErr = msg.err
		} else {
			m.projCheckin = msg.status
		}
		return m, nil
	case authDoneMsg:
		return m.applyAuthDone(msg)
	case projActionMsg:
		return m.applyProjAction(msg)
	case docLoadedMsg:
		return m.applyDocLoaded(msg)
	case docDetailMsg:
		m.wsDetailLoading = false
		if msg.err != nil {
			m.wsDetailErr = msg.err
		} else {
			m.wsDetailErr, m.wsDoc = nil, msg.doc
		}
		return m, nil
	case docCommentsMsg:
		m.wsDetailLoading = false
		if msg.err != nil {
			m.wsDetailErr = msg.err
		} else {
			m.wsDetailErr, m.wsDocComments = nil, msg.comments
		}
		return m, nil
	case docHistoryMsg:
		m.wsDetailLoading = false
		if msg.err != nil {
			m.wsDetailErr = msg.err
		} else {
			m.wsDetailErr, m.wsDocVersions = nil, msg.versions
		}
		return m, nil
	case docPresenceMsg:
		return m.applyDocPresence(msg)
	case docPresenceTickMsg:
		if m.docPresence && m.wsMode == wsDocDetail && msg.id == m.wsDetailID {
			return m, tea.Batch(m.docPresencePoll(msg.id), m.docPresenceTick(msg.id))
		}
		return m, nil
	case docVersionMsg:
		m.wsDetailLoading = false
		if msg.err != nil {
			m.wsDetailErr = msg.err
		} else {
			m.wsDetailErr, m.wsDocVersion = nil, msg.version
		}
		return m, nil
	case docActionMsg:
		return m.applyDocAction(msg)
	case memLoadedMsg:
		return m.applyMemLoaded(msg)
	case memInvMsg:
		return m.applyMemInv(msg)
	case memActionMsg:
		return m.applyMemAction(msg)
	case wsActionMsg:
		return m.applyWSAction(msg)
	case appActionMsg:
		return m.applyAppAction(msg)
	case agRuntimesMsg:
		if msg.err != nil {
			m.agNewErr = msg.err
			return m, nil
		}
		m.agRuntimes = msg.runtimes
		if m.agRuntime == "" && len(m.agRuntimes) > 0 {
			m.agRuntime = m.agRuntimes[0].ID
		}
		return m, nil
	case agActionMsg:
		m.agSaving = false
		if msg.err != nil {
			m.agFormErr = msg.err
			return m, nil
		}
		m.wsNotice = msg.notice
		if msg.toList {
			m.wsMode = wsList
			return m, m.wsListCmd(ScreenAgents)
		}
		if msg.refresh && m.wsDetailID != "" {
			return m.wsOpenAgent(m.wsDetailID)
		}
		m.wsMode = wsList
		return m, m.wsListCmd(ScreenAgents)
	case sqCycleMsg:
		if msg.err != nil {
			m.wsNotice = "squad update: " + msg.err.Error()
			m.wsSquad.LeaderID, m.wsSquad.HandoffMode = msg.prevLeader, msg.prevHandoff
		}
		return m, nil
	case sqActivityMsg:
		return m.applySqActivity(msg)
	case agTemplatesMsg:
		if msg.err == nil && len(msg.templates) > 0 {
			m.agTemplates = msg.templates
		}
		return m, nil
	case agBuilderMsgsMsg:
		if msg.err == nil {
			m.agBuilderMsgs = msg.msgs
		}
		return m, nil
	case agBuilderSentMsg:
		return m, m.agBuilderLoadCmd()
	case runDetailTickMsg:
		return m.applyRunDetailTick()
	case agBuilderMsg:
		m.wsMode = wsAgentBuilder
		if msg.err != nil {
			m.agNewErr = msg.err
		}
		m.agBuilderSession = msg.session
		return m, m.agBuilderLoadCmd()
	case wsCreatedMsg:
		return m.applyWSCreated(msg)
	case autoDetailMsg:
		return m.applyAutoDetail(msg)
	case autoDeliveriesMsg:
		return m.applyAutoDeliveries(msg)
	case autoRunMsg:
		return m.applyAutoRun(msg)
	case autoActionMsg:
		return m.applyAutoAction(msg)
	case runActionMsg:
		return m.applyRunAction(msg)
	case skillDetailMsg:
		return m.applySkillDetailMsg(msg)
	case skillActionMsg:
		return m.applySkillAction(msg)
	case skillVersionMsg:
		m.wsDetailLoading = false
		if msg.err != nil {
			m.wsDetailErr = msg.err
		} else {
			m.wsDetailErr, m.wsSkillVersion = nil, msg.version
		}
		return m, nil
	case projIssuesMsg:
		m.projAddLoading = false
		if msg.err != nil {
			m.projFormErr = msg.err
		} else {
			m.projAddIssues = msg.issues
		}
		return m, nil
	case sqActionMsg:
		return m.applySqAction(msg)

	case projMembersMsg:
		m.projMembersLoading = false
		if msg.err != nil {
			m.projFormErr = msg.err
		} else {
			m.wsProjectMembers = msg.members
			m.wsCursor = 0
		}
		return m, nil
	case projWSMembersMsg:
		m.projWSLoading = false
		if msg.err != nil {
			m.projFormErr = msg.err
		} else {
			m.projWSMembers = msg.members
		}
		return m, nil
	case projResourcesMsg:
		m.projResLoading = false
		if msg.err != nil {
			m.projFormErr = msg.err
		} else {
			m.wsProjectResources = msg.resources
			m.wsCursor = 0
		}
		return m, nil
	case rtLoadedMsg:
		return m.applyRtLoaded(msg)
	case rtDetailMsg:
		return m.applyRtDetailMsg(msg)
	case rtActionMsg:
		return m.applyRtAction(msg)
	case rtProfilesMsg:
		return m.applyRtProfilesMsg(msg)

	case extrasLoadedMsg:
		return m.applyExtrasLoaded(msg)
	case extrasActionMsg:
		return m.applyExtrasAction(msg)
	case inboxLoadedMsg:
		return m.applyInboxLoaded(msg)
	case inboxActionMsg:
		return m.applyInboxAction(msg)
	case exQoderMsg, exSkillsMsg, exChatMsg, exActionMsg, exImportMsg, exEnvsMsg:
		return m.exApply(msg)
	case sqPickMsg:
		m.sqPickLoad = false
		if msg.err != nil {
			m.sqFormErr = msg.err
		} else {
			m.sqPick = msg.assignees
		}
		return m, nil
	case settingsLoadedMsg:
		return m.applySettingsLoaded(msg)
	case settingsActionMsg:
		return m.applySettingsAction(msg)
	case seLoadedMsg:
		return m.applySeLoaded(msg)
	case seActionMsg:
		return m.applySeAction(msg)
	case sqAgentsMsg:
		if msg.err == nil {
			m.sqAgents = msg.agents
			m.sqLeaderIdx = -1
			for i, a := range m.sqAgents {
				if a.ID == m.sqLeaderIDTarget {
					m.sqLeaderIdx = i
					break
				}
			}
			if m.sqLeaderIdx < 0 && !m.sqFormEdit && len(m.sqAgents) > 0 {
				m.sqLeaderIdx = 0
			}
		}
		return m, nil
	case wsDetailLoadedMsg:
		return m.applyWSDetail(msg)
	case adLoadedMsg:
		return m.applyADLoaded(msg)
	case adActionMsg:
		if len(msg.apps) > 0 {
			m.wsAgentApps = msg.apps
		}
		return m.applyADAction(msg)
	case adCatalogMsg:
		m.adPickLoading = false
		if msg.err != nil {
			m.adErr = msg.err
		} else {
			m.adPick = msg.skills
		}
		return m, nil
	case wsChatSentMsg:
		return m.applyWSSent(msg)
	case wsQuickMsg:
		return m.applyWSQuick(msg)
	case wsQuickTickMsg:
		return m.wsQuickTick()
	case wsRestartMsg:
		return m.applyWSRestart(msg)
	case wsVoiceMsg:
		return m.applyWSVoice(msg)
	case chatPickMsg:
		return m.applyChatPick(msg)
	case chatActionMsg:
		return m.applyChatAction(msg)
	case runsTickMsg:
		if m.currentScreen != ScreenRuns || m.wsMode != wsList {
			return m, nil
		}
		m2, cmd := m.wsRefresh()
		return m2, tea.Batch(cmd, tea.Tick(5*time.Second, func(time.Time) tea.Msg { return runsTickMsg{} }))
	case deletedMsg:
		return m.applyDeleted(msg)
	case batchDeletedMsg:
		return m.applyBatchDeleted(msg)
	case movedMsg:
		return m.applyMoved(msg)
	case quickCreatedMsg:
		return m.applyQuickCreated(msg)
	case meLoadedMsg:
		return m.applyMeLoaded(msg)
	case commentEditedMsg:
		return m.applyCommentEdited(msg)
	case commentDeletedMsg:
		return m.applyCommentDeleted(msg)
	case configReloadMsg:
		return m.applyConfigReload(msg), nil
	case configSavedMsg:
		return m.handleConfigSavedMsg(msg)
	case notifStatusMsg:
		m.config.notifStatus = msg.status
		return m, nil
	case notifyDoneMsg:
		if msg.err != nil {
			m.notice = "Notification failed: " + msg.err.Error()
		}
		return m, nil
	case previewLoadedMsg:
		return m.applyPreviewLoaded(msg)
	case previewOpenedMsg:
		if msg.err != nil {
			m.notice = "Open failed: " + msg.err.Error()
		} else {
			m.notice = "Opened: " + msg.path
		}
		if m.preview.transient {
			m.preview.open, m.preview.transient = false, false
		}
		return m, nil
	case previewClearedMsg:
		m.previewClear = ""
		return m, nil
	case previewSavedMsg:
		if msg.err != nil {
			m.notice = "Download failed: " + msg.err.Error()
		} else {
			m.notice = "Downloaded: " + msg.path
		}
		if m.preview.transient {
			m.preview.open, m.preview.transient = false, false
		}
		return m, nil
	case tea.KeyPressMsg:
		return m.handleKeyMsg(keyMsg{s: msg.String(), text: msg.Key().Text})
	case themeChangedMsg:
		invalidateLoomTheme()
		return m, themeWatchCmd()
	case keyMsg:
		return m.handleKeyMsg(msg)
	case tea.MouseClickMsg:
		return m.handleMouseMsg(mouseMsg{X: msg.X, Y: msg.Y, Button: msg.Button, Action: mousePress})
	case tea.MouseReleaseMsg:
		return m.handleMouseMsg(mouseMsg{X: msg.X, Y: msg.Y, Button: msg.Button, Action: mouseRelease})
	case tea.MouseWheelMsg:
		return m.handleMouseMsg(mouseMsg{X: msg.X, Y: msg.Y, Button: msg.Button, Action: mousePress})
	case mouseMsg:
		return m.handleMouseMsg(msg)
	case tea.MouseMotionMsg:
		return m.handleMouseMsg(mouseMsg{X: msg.X, Y: msg.Y, Button: msg.Button, Action: mouseMotion})
	case tea.PasteMsg:
		if m.view == viewDetail && m.detailMode == detailComposer && !m.picker {
			return m.handlePaste(msg.Content)
		}
		return m, nil
	default:
		return m, nil
	}
}

func (m Model) handleKeyMsg(msg keyMsg) (Model, tea.Cmd) {
	if m.currentScreen == ScreenAuth && m.view == viewList {
		return m.handleAuthKey(msg)
	}

	if m.overlay == overlayTheme {
		return m.handleThemeKey(msg.String())
	}
	if m.overlay == overlayGlobalActions || m.overlay == overlayGlobalSearch {
		return m.globalKey(msg)
	}
	if m.overlay == overlayNone {
		switch {
		case matches(Keys.GlobalSearch, msg.String()) || msg.String() == m.keyFor("global_search"):
			return m.openGlobalSearch()
		case matches(Keys.GlobalActions, msg.String()) || m.keyFor("global_actions") != "" && msg.String() == m.keyFor("global_actions"):
			m.gaCursor = 0
			m.pushOverlay(overlayGlobalActions)
			return m, nil
		}
	}
	if msg.String() == "t" && !themeEditing(m) && m.wsMode != wsAgentForm && !m.submenuOpen && !m.dropdownOpen {
		m.openThemePicker()
		return m, nil
	}
	if m.board && m.view == viewList && m.currentScreen == ScreenIssues && m.overlay == overlayNone && !m.multiActive() && m.winFocus == WinBody {
		return m.handleBoardKey(msg)
	}
	km := msg
	// Bracketed paste is a separate v2 message (tea.PasteMsg).
	if km.paste && m.view == viewDetail && m.detailMode == detailComposer && !m.picker {
		return m.handlePaste(km.text)
	}
	if m2, cmd, ok := m.handleMultiKey(km); ok {
		return m2, cmd
	} else {
		m = m2 // side effects (e.g. Tab clears multi) still apply
	}
	// A focused detail window takes detail-only keys (c/e/a/v/o/d/r/Esc).
	if m.multiActive() {
		if w := m.multi.focused(); w != nil && w.kind == winDetail {
			if m.detailMode != detailBrowse {
				if km.paste && !m.picker {
					return m.handlePaste(km.text)
				}
				return m.handleDetailKey(km)
			}
			switch km.String() {
			case "c", "e", "a", "v", "o", "d", "r", "esc", "b", "R", "P", "U", "h", "l", "left", "right":
				return m.handleDetailKey(km)
			}
		}
	}
	// Enter on the Issues list opens detail as a floating window
	// (list keeps cursor/offset); <40 columns keeps the old switch.
	if km.String() == "enter" && !m.preview.open && m.overlay == overlayNone && !m.dropdownOpen && !m.submenuOpen &&
		m.view == viewList && m.currentScreen == ScreenIssues && m.width >= 40 && m.height >= 8 {
		if filtered := m.filtered(); len(filtered) > 0 {
			return m.addWin(winDetail)
		}
	}
	if m.preview.open {
		return m.handlePreviewKey(km)
	}
	if m.currentScreen == ScreenHome && m.view == viewList && m.overlay == overlayNone {
		if m.wsFormOpen {
			if m2, cmd, ok := m.handleWSCreateKey(km); ok {
				return m2, cmd
			}
		} else if km.String() == "w" {
			return m.wsCreateFormCmd(), nil
		}
	}
	if m.overlay == overlayHelp {
		return m.handleOverlayKey(km.String())
	}
	if m.view == viewList && (m.submenuOpen || m.dropdownOpen) {
		if m.dropdownOpen {
			return m.handleDropdownKey(km)
		}
		return m.handleSubmenuKey(km)
	}
	if m.view == viewList && m.overlay == overlayNone && m.wsMode == wsList && isRailScreen(m.currentScreen) && (km.String() == "right" || km.String() == "l") {
		return m.openSubmenu()
	}
	if km.String() == "o" && m.currentScreen == ScreenIssues && m.view == viewList && m.overlay == overlayNone && !m.multiActive() {
		return m.openDropdown()
	}
	if m.view == viewConfig {
		return m.handleConfigKey(km)
	}
	if m.view == viewExtras {
		return m.handleExtrasKey(km)
	}
	if m.exView == "" && m.currentScreen == ScreenRuntimes && (km.String() == "q" || km.String() == "s") {
		view := "qoder"
		if km.String() == "s" {
			view = "skills"
		}
		return m.exOpen(view)
	}
	if m.currentScreen == ScreenSettings && m.view == viewList {
		if m2, cmd, ok := m.handleSettingsKey(km); ok {
			return m2, cmd
		}
	}
	if m.exView != "" {
		return m.exViewKey(km)
	}
	if m.currentScreen == ScreenInbox && m.view == viewList && m.overlay == overlayNone {
		return m.handleInboxKey(km)
	}
	if m.view == viewPlan {
		return m.handlePlanKey(km)
	}
	if m.view == viewDetail {
		return m.handleDetailKey(km)
	}
	if isWorkspaceScreen(m.currentScreen) && m.view == viewList {
		if m.overlay != overlayNone {
			return m.handleOverlayKey(km.String())
		}
		return m.handleWorkspaceKey(km)
	}
	return m.handleKey(km)
}

// scrollHelp moves the help overlay by one key, reporting whether the key
// scrolled. The overlay is taller than a typical viewport.
func (m *Model) scrollHelp(key string) bool {
	max := len(m.helpLines()) - m.helpHeight()
	if max < 0 {
		max = 0
	}
	switch {
	case matches(Keys.Down, key):
		m.helpOffset++
	case matches(Keys.Up, key):
		m.helpOffset--
	case matches(Keys.PageDown, key):
		m.helpOffset += m.helpHeight()
	case matches(Keys.PageUp, key):
		m.helpOffset -= m.helpHeight()
	case matches(Keys.Top, key):
		m.helpOffset = 0
	case matches(Keys.Bottom, key):
		m.helpOffset = max
	default:
		return false
	}
	if m.helpOffset < 0 {
		m.helpOffset = 0
	}
	if m.helpOffset > max {
		m.helpOffset = max
	}
	return true
}

func (m Model) helpHeight() int {
	h := m.height - 2 // header + footer (tab bar is hidden under help)
	if m.showTabBar() && m.overlay != overlayHelp {
		h--
	}
	h -= 2 // root <modal> border rows (rootView renders innerH lines)
	if h < 1 {
		h = 1
	}
	return h
}

// helpWindow returns the help lines visible at the current scroll offset.
func (m Model) helpWindow(height int) []string {
	lines := m.helpLines()
	if m.helpOffset >= len(lines) {
		m.helpOffset = 0
	}
	if m.helpOffset < 0 {
		m.helpOffset = 0
	}
	if len(lines)-m.helpOffset > height {
		return lines[m.helpOffset : m.helpOffset+height]
	}
	return lines[m.helpOffset:]
}

func (m Model) handleKey(msg keyMsg) (Model, tea.Cmd) {
	key := msg.String()
	if m.currentScreen == ScreenSettingsExtras && m.view == viewList && m.overlay == overlayNone {
		return m.extrasKey(key)
	}
	if m.view == viewList {
		if (key == "tab" || key == "shift+tab") && m.overlay != overlayFilter {
			// PRIV-358: Tab never changes screen (focus only).
			dir := 1
			if key == "shift+tab" {
				dir = -1
			}
			return m.cycleFocus(dir), nil
		}
		if m.currentScreen == ScreenIssues && m.overlay == overlayNone && m.winFocus != WinBody && m.winFocus != WinTabbar {
			// Body actions go to the focused window only.
			if key != "q" && key != "ctrl+c" && key != "?" && key != "esc" {
				return m, nil
			}
		}
	}
	if m.overlay == overlaySearch {
		return m.handleOverlayKey(key)
	}
	if matches(Keys.Quit, key) && key == "ctrl+c" {
		return m, tea.Quit
	}
	if m.overlay != overlayNone {
		return m.handleOverlayKey(key)
	}
	if m.currentScreen == ScreenUsage {
		if m2, cmd, ok := m.handleUsageKey(key); ok {
			return m2, cmd
		}
	}
	if m2, cmd, ok := m.handleIssueCoreKey(key); ok {
		return m2, cmd
	}
	switch {
	case matches(Keys.Quit, key) || key == m.keyFor("quit"):
		return m, tea.Quit
	case matches(Keys.Help, key) || key == m.keyFor("help"):
		if m.view == viewList && m.currentScreen == ScreenIssues {
			m.pushOverlay(overlayHelp)
		} else {
			m.overlay = overlayHelp
		}
	case matches(Keys.Close, key) || matches(Keys.Back, key):
		return m.goBack()
	case matches(Keys.Forward, key):
		return m.goForward()
	case key == "ctrl+left":
		return m.switchRelative(-1)
	case key == "ctrl+right":
		return m.switchRelative(1)
	case m.railVisible() && (matches(Keys.Left, key) || matches(Keys.Right, key)):
		return m, nil // rail takes Up/Down; Left/Right are no-ops here
	case matches(Keys.Left, key):
		return m.switchRelative(-1)
	case matches(Keys.Right, key):
		return m.switchRelative(1)
	case m.exExportConfirm:
		switch key {
		case "y":
			m.exExportConfirm = false
			return m.writeIssuesCSV()
		case "n", "esc":
			m.exExportConfirm = false
			m.notice = ""
		}
		return m, nil
	case key == "x" && m.currentScreen == ScreenIssues && m.overlay == overlayNone:
		return m.exportIssuesCSV()
	case key == "V" && m.currentScreen == ScreenIssues && m.overlay == overlayNone:
		return m.openExtras(exViews)
	case key == "W" && m.currentScreen == ScreenIssues && m.overlay == overlayNone:
		return m.openExtras(exWorkflows)
	case key == "ctrl+w":
		m.wsCursor2 = 0
		m.pushOverlay(overlayWorkspace)
	case len(key) == 1 && ((key[0] >= '1' && key[0] <= '9') || key[0] == '0'):
		return m.switchByNumber(int(key[0] - '0'))
	case key == "m" || key == "i" || key == "u" || key == "p":
		if m2, cmd, ok := m.gotoByKey(key); ok {
			return m2, cmd
		}
	case key == "v" && m.currentScreen == ScreenIssues && m.overlay == overlayNone:
		m2, cmd := m.enterBoard()
		return m2, cmd
	case key == "d" && m.currentScreen == ScreenIssues && m.overlay == overlayNone:
		if len(m.filtered()) > 0 {
			m.pushOverlay(overlayConfirm)
		}
	case key == "W" && m.currentScreen == ScreenHome && m.overlay == overlayNone:
		return m.gotoScreen(ScreenWorkspaces)
	case matches(Keys.Filter, key) || key == m.keyFor("filter"):
		if m.currentScreen == ScreenIssues {
			m.draftFilters = m.filters.clone()
			m.filterDim = 0
			m.filterCursor = m.filterCursorForDim(0)
			m.pushOverlay(overlayFilter)
		}
	case matches(Keys.Search, key) || key == m.keyFor("search"):
		if m.currentScreen == ScreenIssues {
			m.prevSearch = m.search
			m.pushOverlay(overlaySearch)
		}
	case matches(Keys.Comment, key): // c: clear filters + search (spec §6)
		if m.currentScreen == ScreenIssues {
			m.filters, m.search, m.cursor, m.offset = Filters{}, "", 0, 0
		}
	case matches(Keys.Refresh, key) || key == m.keyFor("refresh"):
		if m.loading || m.refreshing {
			return m, nil
		}
		m.refreshing, m.notice = true, ""
		return m, m.fetchCmd()
	case matches(Keys.OpenConfig, key):
		return m.openSettingsHub()
	case matches(Keys.NewPlan, key):
		if m.currentScreen == ScreenIssues {
			return m.openPlan()
		}
	case matches(Keys.Enter, key):
		if m.currentScreen == ScreenHome {
			if m.homeCursor < len(m.issues) {
				m2, cmd := m.openDetail(m.issues[m.homeCursor])
				m2.backStack = append(m2.backStack, ScreenHome)
				return m2, cmd
			}
			return m.gotoScreen(ScreenIssues)
		}
		if filtered := m.filtered(); len(filtered) > 0 {
			m2, cmd := m.openDetail(filtered[m.cursor])
			m2.backStack = append(m2.backStack, ScreenIssues)
			return m2, cmd
		}
	case m.railVisible() && (matches(Keys.Up, key) || key == m.keyFor("up")):
		return m.switchRail(-1)
	case m.railVisible() && (matches(Keys.Down, key) || key == m.keyFor("down")):
		return m.switchRail(1)
	case matches(Keys.Up, key) || key == m.keyFor("up"):
		if m.currentScreen == ScreenHome {
			if m.homeCursor > 0 {
				m.homeCursor--
			}
			return m, nil
		}
		m.move(-1)
	case matches(Keys.Down, key) || key == m.keyFor("down"):
		if m.currentScreen == ScreenHome {
			if m.homeCursor < len(m.issues)-1 {
				m.homeCursor++
			}
			return m, nil
		}
		m.move(1)
	case matches(Keys.Top, key):
		m.cursor, m.notice = 0, ""
		m.ensureVisible()
	case matches(Keys.Bottom, key):
		if filtered := m.filtered(); len(filtered) > 0 {
			m.cursor, m.notice = len(filtered)-1, ""
			m.ensureVisible()
		}
	case matches(Keys.PageUp, key):
		m.move(-m.pageSize())
	case matches(Keys.PageDown, key):
		m.move(m.pageSize())
	default:
		return m, nil
	}
	return m, nil
}

func (m *Model) saveState() {
	if m.states == nil {
		m.states = map[ScreenID]screenState{}
	}
	m.states[m.currentScreen] = screenState{cursor: m.cursor, offset: m.offset, filters: m.filters.clone(), search: m.search, wsCursor: m.wsCursor, wsOffset: m.wsOffset, wsSearch: m.wsSearch, wsStatusFilter: m.wsStatusFilter}
}

func (m *Model) restoreState() {
	if st, ok := m.states[m.currentScreen]; ok {
		m.cursor, m.offset, m.filters, m.search = st.cursor, st.offset, st.filters.clone(), st.search
		m.wsCursor, m.wsOffset, m.wsSearch, m.wsStatusFilter = st.wsCursor, st.wsOffset, st.wsSearch, st.wsStatusFilter
	}
	m.clampCursor()
}

// enterScreen lands on id without touching history. Detail opens the
// currently selected issue; with no selection it shows the placeholder.
func (m Model) enterScreen(id ScreenID) (Model, tea.Cmd) {
	m.multi = nil // a screen switch discards window state
	switch id {
	case ScreenIssueDetail:
		if filtered := m.filtered(); len(filtered) > 0 {
			return m.openDetail(filtered[m.cursor])
		}
		m.currentScreen, m.view, m.detailID = id, viewList, ""
		return m, nil
	case ScreenConfig:
		return m.openConfig()
	case ScreenPlan:
		m2 := m
		m2.resetPlan()
		m2.view, m2.currentScreen = viewPlan, ScreenPlan
		m2.overlay, m2.notice = overlayNone, ""
		return m2, m2.assigneesCmd()
	case ScreenSettings:
		m.currentScreen, m.view = id, viewList
		m.settingsLoading, m.settingsMode, m.settingsTab, m.settingsCursor = true, stBrowse, 0, 0
		return m, m.settingsEnterCmd()
	case ScreenHome:
		m.currentScreen, m.view = id, viewList
		return m.homeEnter()
	case ScreenInbox:
		return m.inboxEnter()
	case ScreenIssues:
		m.currentScreen, m.view = id, viewList
		m.restoreState()
		return m, nil
	case ScreenUsage:
		m.currentScreen, m.view = id, viewList
		if m.usageDays == 0 {
			m.usageDays = 30
		}
		m.usageLoading = true
		m, cmd := m.usageCmd()
		return m, cmd
	case ScreenMyIssues:
		m.currentScreen, m.view = id, viewList
		if m.myScope == "" {
			m.myScope = "assigned"
		}
		if m.meFn != nil && m.meID == "" {
			return m, m.meCmd()
		}
		return m, m.fetchQueryCmd()
	case ScreenRuntimes:
		m.currentScreen, m.view = id, viewList
		return m.wsEnterScreen()
	case ScreenSettingsExtras:
		m.currentScreen, m.view = id, viewList
		if m.extras.scanStatus == "" {
			m.extras.scanStatus = "open"
		}
		m.extras.loading = true
		return m, m.seLoadCmd()
	default:
		m.currentScreen, m.view = id, viewList
		m.restoreState()
		if isWorkspaceScreen(id) {
			return m.wsEnterScreen()
		}
		return m, nil
	}
}

// gotoScreen switches to id, pushing history. Current/unknown IDs are no-ops.
func (m Model) gotoScreen(id ScreenID) (Model, tea.Cmd) {
	if id == m.currentScreen {
		return m, nil
	}
	if _, ok := screenByID(id); !ok {
		return m, nil
	}
	m.saveState()
	m.winFocus = WinBody
	m.backStack = append(m.backStack, m.currentScreen)
	m.forwardStack = nil
	m2, cmd := m.enterScreen(id)
	m2, ac := m2.startAnim(animHeader, "")
	m2, pc := m2.maybeStartPulse()
	return m2, tea.Batch(cmd, ac, pc)
}

func (m Model) switchByNumber(n int) (Model, tea.Cmd) {
	if n == 0 {
		return m.gotoScreen(ScreenRuntimes)
	}
	if n < 1 || n > len(railScreens) {
		m.notice = fmt.Sprintf("No screen %d", n)
		return m, nil
	}
	return m.gotoScreen(railScreens[n-1])
}

// gotoByKey jumps to the screen gotoKey maps key to, if any.
func (m Model) gotoByKey(key string) (Model, tea.Cmd, bool) {
	id, ok := gotoKey(key)
	if !ok {
		return m, nil, false
	}
	m2, cmd := m.gotoScreen(id)
	return m2, cmd, true
}

// railVisible reports the rail navigation state: list view at >=80 cols
// with no overlay (detail view never reaches handleKey).
func (m Model) railVisible() bool {
	return m.view == viewList && m.overlay == overlayNone && railWidth(m.width) > 0 && railHas(m.currentScreen)
}

func railHas(id ScreenID) bool {
	for _, r := range railScreens {
		if r == id {
			return true
		}
	}
	return false
}

// switchRail cycles railScreens only, wrapping at both ends. A screen
// outside the rail enters at the first (Down) or last (Up) entry.
func (m Model) switchRail(delta int) (Model, tea.Cmd) {
	for i, id := range railScreens {
		if id == m.currentScreen {
			return m.gotoScreen(railScreens[(i+delta+len(railScreens))%len(railScreens)])
		}
	}
	if delta > 0 {
		return m.gotoScreen(railScreens[0])
	}
	return m.gotoScreen(railScreens[len(railScreens)-1])
}

func (m Model) switchRelative(delta int) (Model, tea.Cmd) {
	screens := RegisteredScreens()
	for i, s := range screens {
		if s.ID == m.currentScreen {
			return m.gotoScreen(screens[(i+delta+len(screens))%len(screens)].ID)
		}
	}
	return m.gotoScreen(InitialScreen())
}

func (m Model) goBack() (Model, tea.Cmd) {
	if len(m.backStack) == 0 {
		return m, nil
	}
	m.saveState()
	m.forwardStack = append(m.forwardStack, m.currentScreen)
	target := m.backStack[len(m.backStack)-1]
	m.backStack = m.backStack[:len(m.backStack)-1]
	return m.enterScreen(target)
}

func (m Model) goForward() (Model, tea.Cmd) {
	if len(m.forwardStack) == 0 {
		return m, nil
	}
	m.saveState()
	m.winFocus = WinBody
	m.backStack = append(m.backStack, m.currentScreen)
	target := m.forwardStack[len(m.forwardStack)-1]
	m.forwardStack = m.forwardStack[:len(m.forwardStack)-1]
	return m.enterScreen(target)
}

func (m *Model) move(delta int) {
	filtered := m.filtered()
	if len(filtered) == 0 {
		return
	}
	m.cursor += delta
	if m.cursor < 0 {
		m.cursor = 0
	}
	if m.cursor >= len(filtered) {
		m.cursor = len(filtered) - 1
	}
	m.notice = ""
	m.ensureVisible()
}

// pushOverlay opens an overlay on the stack (body state is untouched).
func (m *Model) pushOverlay(k overlayKind) {
	m.overlay = k
	m.winStack = append(m.winStack, k)
	m.winFocus = overlayWindowID(k)
}

// popOverlay closes the top overlay, restoring the previous one.
func (m *Model) popOverlay() {
	if len(m.winStack) > 0 {
		m.winStack = m.winStack[:len(m.winStack)-1]
	}
	if len(m.winStack) > 0 {
		m.overlay = m.winStack[len(m.winStack)-1]
		m.winFocus = overlayWindowID(m.overlay)
	} else {
		m.overlay = overlayNone
		m.winFocus = WinBody
	}
}

func (m Model) handleOverlayKey(key string) (Model, tea.Cmd) {
	switch m.overlay {
	case overlayConfirm:
		switch key {
		case "y":
			if m.batchPending && m.batchDelete != nil && len(m.selected) > 0 {
				ids := make([]string, 0, len(m.selected))
				for id := range m.selected {
					ids = append(ids, id)
				}
				fn := m.batchDelete
				m.overlay, m.batchPending = overlayNone, false
				return m, func() tea.Msg { _, err := fn(context.Background(), ids); return batchDeletedMsg{ids: ids, err: err} }
			}
			if f := m.filtered(); len(f) > 0 && m.cursor < len(f) && m.deleteIssue != nil {
				id := f[m.cursor].ID
				fn := m.deleteIssue
				m.overlay = overlayNone
				return m, func() tea.Msg { return deletedMsg{id: id, err: fn(context.Background(), id)} }
			}
			m.overlay = overlayNone
			if m.deleteIssue == nil {
				m.notice = "No delete function"
			}
		case "n", "esc", "enter":
			m.overlay, m.batchPending = overlayNone, false
		}
		return m, nil
	case overlayQuick:
		return m.handleQuickKey(key)
	case overlayWorkspace:
		switch key {
		case "esc":
			m.overlay = overlayNone
		case "enter":
			m.overlay = overlayNone
			m.notice = "Workspace: " + m.host
		}
		return m, nil
	}
	if isWorkspaceScreen(m.currentScreen) {
		switch m.overlay {
		case overlayFilter:
			vals := m.wsFilterValues()
			switch {
			case matches(Keys.Close, key) || key == "ctrl+c":
				m.overlay = overlayNone
			case matches(Keys.Enter, key):
				m.wsStatusFilter, m.overlay, m.wsCursor, m.wsOffset = m.wsFilterDraft, overlayNone, 0, 0
			case matches(Keys.Left, key) || matches(Keys.Up, key):
				if m.filterCursor > 0 {
					m.filterCursor--
				}
				m.wsFilterDraft = vals[m.filterCursor]
			case matches(Keys.Right, key) || matches(Keys.Down, key):
				if m.filterCursor < len(vals)-1 {
					m.filterCursor++
				}
				m.wsFilterDraft = vals[m.filterCursor]
			case matches(Keys.Top, key):
				m.filterCursor, m.wsFilterDraft = 0, vals[0]
			case matches(Keys.Bottom, key):
				m.filterCursor, m.wsFilterDraft = len(vals)-1, vals[len(vals)-1]
			case key == "c":
				m.wsFilterDraft = ""
				m.filterCursor = 0
			}
			return m, nil
		case overlaySearch:
			switch {
			case matches(Keys.Close, key) || key == "ctrl+c":
				m.wsSearch, m.overlay, m.wsCursor, m.wsOffset = m.prevSearch, overlayNone, 0, 0
			case matches(Keys.Enter, key):
				m.overlay = overlayNone
			case key == "ctrl+u":
				m.wsSearch, m.wsCursor, m.wsOffset = "", 0, 0
			case key == "backspace":
				if r := []rune(m.wsSearch); len(r) > 0 {
					m.wsSearch, m.wsCursor, m.wsOffset = string(r[:len(r)-1]), 0, 0
				}
			case len([]rune(key)) == 1 && []rune(key)[0] >= ' ':
				m.wsSearch, m.wsCursor, m.wsOffset = m.wsSearch+key, 0, 0
			}
			return m, nil
		case overlayHelp:
			if m.scrollHelp(key) {
				return m, nil
			}
			if key == "ctrl+right" || key == "ctrl+left" {
				m.popOverlay()
				dir := 1
				if key == "ctrl+left" {
					dir = -1
				}
				return m.switchRelative(dir)
			}
			if matches(Keys.Close, key) || matches(Keys.Help, key) || key == "q" || key == "ctrl+c" {
				m.popOverlay()
			}
			return m, nil
		}
	}
	switch m.overlay {
	case overlayHelp:
		if m.scrollHelp(key) {
			return m, nil
		}
		if key == "ctrl+right" || key == "ctrl+left" {
			m.popOverlay()
			dir := 1
			if key == "ctrl+left" {
				dir = -1
			}
			return m.switchRelative(dir)
		}
		if matches(Keys.Close, key) || matches(Keys.Help, key) || key == "q" || key == "ctrl+c" {
			m.popOverlay()
		}
	case overlaySearch:
		switch {
		case matches(Keys.Close, key) || key == "ctrl+c":
			m.search, m.cursor, m.offset = m.prevSearch, 0, 0
			m.popOverlay()
			m.clampCursor()
		case matches(Keys.Enter, key):
			m.popOverlay()
		case key == "ctrl+u":
			m.search, m.cursor, m.offset = "", 0, 0
		case key == "backspace":
			r := []rune(m.search)
			if len(r) > 0 {
				m.search, m.cursor, m.offset = string(r[:len(r)-1]), 0, 0
			}
		case len([]rune(key)) == 1 && []rune(key)[0] >= ' ':
			m.search, m.cursor, m.offset = m.search+key, 0, 0
		}
	case overlayFilter:
		vals := m.filterValues(m.filterDim)
		switch {
		case matches(Keys.Close, key):
			m.popOverlay()
		case matches(Keys.Enter, key):
			// Apply the draft as-is: Space toggles are the OR within a
			// dimension, so Enter must not collapse it to the cursor.
			m.filters, m.cursor, m.offset = m.draftFilters.clone(), 0, 0
			m.popOverlay()
		case key == "tab":
			m.filterDim = (m.filterDim + 1) % 3
			m.filterCursor = m.filterCursorForDim(m.filterDim)
		case key == "shift+tab":
			m.filterDim = (m.filterDim + 2) % 3
			m.filterCursor = m.filterCursorForDim(m.filterDim)
		case matches(Keys.Left, key):
			m.filterDim = (m.filterDim + 2) % 3
			m.filterCursor = m.filterCursorForDim(m.filterDim)
		case matches(Keys.Right, key):
			m.filterDim = (m.filterDim + 1) % 3
			m.filterCursor = m.filterCursorForDim(m.filterDim)
		case key == " ":
			m.draftFilters.toggle(m.filterDim, vals[m.filterCursor])
		case matches(Keys.Comment, key): // c clears all draft dimensions
			m.draftFilters = Filters{}
		case matches(Keys.Up, key):
			if m.filterCursor > 0 {
				m.filterCursor--
			}
		case matches(Keys.Down, key):
			if m.filterCursor < len(vals)-1 {
				m.filterCursor++
			}
		case matches(Keys.Top, key):
			m.filterCursor = 0
		case matches(Keys.Bottom, key):
			m.filterCursor = len(vals) - 1
		case matches(Keys.PageUp, key):
			m.filterCursor -= m.pageSize()
			if m.filterCursor < 0 {
				m.filterCursor = 0
			}
		case matches(Keys.PageDown, key):
			m.filterCursor += m.pageSize()
			if max := len(vals) - 1; m.filterCursor > max {
				m.filterCursor = max
			}
		}
	}
	return m, nil
}

func (m Model) handleMouseMsg(msg mouseMsg) (Model, tea.Cmd) {
	if m.preview.open {
		return m.handlePreviewMouse(msg)
	}
	if m2, cmd, ok := m.handleMultiMouse(msg); ok {
		return m2, cmd
	}
	return m.handleMouse(msg)
}

func (m Model) handleMouse(msg mouseMsg) (Model, tea.Cmd) {
	m.root.flushMouse(msg)
	m.loomChromeSurf.flushMouse(msg, 0)
	if m.overlay == overlayHelp {
		m.loomHelp.flushMouse(msg, m.bodyTop())
	}
	if m.view == viewConfig && msg.Y >= m.bodyTop() {
		return m.handleConfigMouse(msg)
	}
	if m.view == viewPlan && msg.Y >= m.bodyTop() {
		return m.handlePlanMouse(msg)
	}
	// Right button, motion and releases are no-ops.
	if msg.Action != mousePress {
		return m, nil
	}
	if msg.Button == tea.MouseLeft && m.isWindowedList() {
		if m.windows != nil {
			m.winFocus = m.windows.Hit(msg.X, msg.Y)
		}
	}
	if m.overlay != overlayNone {
		m.handleOverlayMouse(msg)
		return m, nil
	}
	if msg.Button == tea.MouseWheelUp || msg.Button == tea.MouseWheelDown {
		d := -3
		if msg.Button == tea.MouseWheelDown {
			d = 3
		}
		if m.currentScreen == ScreenIssues && m.view == viewList {
			if m.board {
				m.boardRow = max(0, m.boardRow+d)
				m.clampBoard()
			} else {
				m.move(d)
			}
		} else if m.currentScreen == ScreenInbox && m.view == viewList {
			m.inboxMove(d)
		} else if isWorkspaceScreen(m.currentScreen) && m.view == viewList && m.wsMode == wsList {
			m.wsMove(d)
		} else if m.view == viewDetail && m.detailMode == detailBrowse {
			m.moveDetail(d / 3)
		}
		return m, nil
	}
	if msg.Button != tea.MouseLeft {
		return m, nil
	}
	if msg.Y <= 0 {
		return m, nil // header
	}
	if m.height > 0 && msg.Y >= m.height-1 { // footer
		if m.overlay == overlayNone && m.currentScreen == ScreenIssues {
			m.prevSearch = m.search
			m.overlay = overlaySearch
		}
		return m, nil
	}
	if m.showTabBar() && msg.Y == 1 {
		if m.windows == nil || m.windows.width != m.width {
			m.windows = newWindowRegistry()
			m.windows.layout(m, m.width, m.height)
		}
		for _, r := range m.tabRects() {
			if msg.X >= r.x0 && msg.X < r.x1 {
				return m.gotoScreen(r.id)
			}
		}
		return m, nil
	}
	if m.view == viewDetail {
		// Composer area: textarea is the 3 rows above the footer.
		if m.height > 5 && msg.Y >= m.height-4 {
			if m.detailMode == detailBrowse {
				m.composer.SetValue("")
				m.attach.Reset()
				m.composer.Focus()
				m.detailMode = detailComposer
			}
			return m, nil
		}
		// Chip row is always directly above the textarea (picker rows
		// render below the chip row), so height-5 holds even with picker open.
		if m.detailMode == detailComposer && len(m.attach.Chips) > 0 && m.height > 5 && msg.Y == m.height-5 {
			// Chip row: select by horizontal position, double-click removes.
			x := 0
			for i, ch := range m.attach.Chips {
				w := len([]rune(ch.Label()))
				if msg.X < x+w {
					m.chipFocus = true
					m.attach.ChipCursor = i
					double := m.lastClick.screen == ScreenIssueDetail && m.lastClick.row == i &&
						m.now().Sub(m.lastClick.at) <= 500*time.Millisecond
					m.lastClick = clickMark{screen: ScreenIssueDetail, row: i, at: m.now()}
					if double {
						m.attach.Remove(i)
					}
					return m, nil
				}
				x += w + 2
			}
		}
		if m.detailMode == detailBrowse {
			return m.handleDetailFeedClick(msg)
		}
		return m, nil
	}
	if m.view == viewList && m.currentScreen == ScreenIssues && m.board && m.overlay == overlayNone {
		if m2, cmd, hit := m.boardHandleMouse(msg); hit {
			return m2, cmd
		}
	}
	if m.view == viewList && m.currentScreen == ScreenIssues && m.overlay == overlayNone {
		if m2, cmd, hit := m.loomHandleMouse(msg); hit {
			return m2, cmd
		}
		// no loom rect yet (View not run): fall through to generic row math
	}
	if m.view == viewList && isWorkspaceScreen(m.currentScreen) && m.wsMode == wsList && m.overlay == overlayNone {
		if m2, cmd, hit := m.loomWSHandleMouse(msg); hit {
			return m2, cmd
		}
		return m, nil
	}
	if m.view == viewPlan || m.currentScreen != ScreenIssues || m.view != viewList {
		return m, nil // detail / plan / placeholder bodies: no actionable rows
	}
	idx := m.offset + msg.Y - m.bodyTop()
	if idx < 0 || idx >= len(m.filtered()) {
		return m, nil
	}
	double := m.lastClick.screen == m.currentScreen && m.lastClick.row == idx &&
		m.now().Sub(m.lastClick.at) <= 500*time.Millisecond
	m.lastClick = clickMark{screen: m.currentScreen, row: idx, at: m.now()}
	if m.cursor != idx {
		m.cursor, m.notice = idx, ""
		m.ensureVisible()
	}
	if double && len(m.filtered()) > 0 {
		m2, cmd := m.openDetail(m.filtered()[idx])
		m2.backStack = append(m2.backStack, ScreenIssues)
		return m2, cmd
	}
	return m, nil
}

func (m *Model) handleOverlayMouse(msg mouseMsg) {
	if msg.Button != tea.MouseLeft {
		return
	}
	switch m.overlay {
	case overlaySearch:
		// Clicking the search field (first body row) or anywhere else
		// keeps focus; there is nothing else to select while searching.
		return
	case overlayFilter:
		_, targets := m.filterOverlayLayout()
		for _, t := range targets {
			if msg.Y-m.bodyTop() != t.y {
				continue
			}
			double := m.lastClick.screen == ScreenIssues && m.lastClick.row == t.y &&
				m.now().Sub(m.lastClick.at) <= 500*time.Millisecond
			m.lastClick = clickMark{screen: ScreenIssues, row: t.y, at: m.now()}
			m.filterDim, m.filterCursor = t.dim, t.idx
			if double {
				m.draftFilters.toggle(t.dim, m.filterValues(t.dim)[t.idx])
				m.filters, m.overlay, m.cursor, m.offset = m.draftFilters.clone(), overlayNone, 0, 0
			}
			return
		}
		m.overlay = overlayNone // click outside the overlay discards, like Esc
	}
}

// bodyTop is the Y of the first interior body row (0-based): header
// (+ tabbar, + banner) plus the root modal's top border, so
// msg.Y - bodyTop() is the 0-based interior index. -1 adjustments
// elsewhere account for an in-body header line, not this border.
func (m Model) bodyTop() int {
	top := 2 // header + root modal top border
	if m.showTabBar() {
		top = 3
	}
	if m.bannerLine(m.width) != "" {
		top++
	}
	return top
}

// showTabBar: hidden below 80 cols (rail takes over at >=80; below
// 80 there is no rail and no tabbar, the menu lives in `?` — PRIV-249).
func (m Model) showTabBar() bool { return m.view != viewConfig && m.width >= 80 }

func (m Model) tabLabel(s screen) string { return m.tabLabelAt(s, m.width) }

func (m Model) tabLabelAt(s screen, width int) string {
	if width >= 80 && width < 120 {
		return railCode(s.ID)
	}
	if width < 120 && s.Short != "" {
		return s.Short
	}
	return s.Title
}

// visibleTabs returns a stable prefix (PRIV-358: no anchoring on the
// current screen, so positions never jump).
func (m Model) visibleTabs() []screen {
	screens := RegisteredScreens()
	padded := m.width >= 120
	segW := func(s screen) int {
		w := len([]rune(m.tabLabel(s)))
		if padded {
			w += 2
		}
		return w
	}
	total := len(screens) - 1
	for _, s := range screens {
		total += segW(s)
	}
	if total <= m.width {
		return screens
	}
	hi, used := -1, 0
	for i, s := range screens {
		w := segW(s)
		if i > 0 {
			w++
		}
		if used+w > m.width {
			break
		}
		used += w
		hi = i
	}
	if hi < 0 {
		hi = 0
	}
	return screens[:hi+1]
}

// tabRect is one clickable tab segment in the rendered tab bar.
type tabRect struct {
	id     ScreenID
	x0, x1 int // rune range [x0, x1) in the plain (unstyled) row
}

func (m Model) tabRects() []tabRect {
	// Registry first (computed by the last layout); fall back to a
	// fresh compute when View has not run for this size yet. The nil
	// case only happens before handleMouse/viewBody create the
	// registry on the value copy; the computed tabs are stored back
	// on that copy, which is fine for a one-off hit test.
	if m.windows != nil && m.windows.width == m.width && m.windows.band != "" && m.windows.tabsScreen == m.currentScreen {
		return m.windows.TabRects()
	}
	if m.windows == nil {
		m.windows = newWindowRegistry()
	}
	m.windows.tabs = computeTabRects(m)
	m.windows.tabsScreen = m.currentScreen
	return append([]tabRect(nil), m.windows.tabs...)
}

// renderTabBar styles only the active segment, so ANSI codes never shift
// the X positions tabRects computes.
func (m Model) renderTabBar(width int) string {
	parts := make([]string, 0, len(m.visibleTabs()))
	for _, s := range m.visibleTabs() {
		seg := m.tabLabel(s)
		if m.width >= 120 {
			seg = " " + seg + " "
		}
		if s.ID == m.currentScreen {
			parts = append(parts, m.st.selected.Render(seg))
		} else {
			parts = append(parts, seg)
		}
	}
	return joinStrings(parts, "│")
}

// placeholderBodyLines is the explicit state for registered but
// unimplemented screens — and for unknown IDs, which must never blank.
func (m Model) placeholderBodyLines() []string {
	s, ok := screenByID(m.currentScreen)
	if !ok {
		return []string{
			fmt.Sprintf("Unknown screen: %s.", m.currentScreen),
			"Press 1-9 or Tab to switch to a registered screen.",
		}
	}
	lines := []string{fmt.Sprintf("Not yet available: %s.", s.Title)}
	if s.Milestone != "" {
		lines = append(lines, fmt.Sprintf("This screen arrives in %s.", s.Milestone))
	}
	lines = append(lines, "Press 1-9 or Tab to switch screens · b to go back.")
	return lines
}

// filtered returns issues matching the current status filter.
func (m Model) filtered() []api.Issue {
	out := make([]api.Issue, 0, len(m.issues))
	for _, iss := range m.issues {
		if m.filters.matches(iss, m.meID) && searchMatches(iss, m.search) {
			out = append(out, iss)
		}
	}
	return out
}

// activeFilterText is the header/footer summary, "" when nothing is active.
func (m Model) activeFilterText() string {
	parts := ""
	if d := m.filters.describe(); d != "" {
		parts = d
	}
	if m.search != "" {
		if parts != "" {
			parts += ","
		}
		parts += fmt.Sprintf("search:%q", m.search)
	}
	return parts
}

func (m *Model) clampCursor() {
	if max := len(m.filtered()) - 1; max < 0 {
		m.cursor, m.offset = 0, 0
		return
	} else if m.cursor > max {
		m.cursor = max
	}
	m.ensureVisible()
}

// pageSize is the viewport height used for PgUp/PgDn.
func (m Model) pageSize() int {
	body := m.height - 2
	if m.showTabBar() {
		body--
	}
	if body < 1 {
		return 1
	}
	return body
}

func (m *Model) ensureVisible() {
	page := m.pageSize()
	if page <= 0 {
		return
	}
	if m.cursor < m.offset {
		m.offset = m.cursor
	}
	if m.cursor >= m.offset+page {
		m.offset = m.cursor - page + 1
	}
	if m.offset < 0 {
		m.offset = 0
	}
}

func (m Model) statusText() string {
	switch {
	case m.loading && !m.fetched:
		return "loading"
	case m.err != nil || m.wsErr != nil:
		// online only after a successful API request: any fetch
		// error (issues or workspace) means offline, even if
		// another fetch succeeded.
		return "offline"
	case m.fetched && m.err == nil:
		return "online"
	default:
		return "loading"
	}
}

// View renders from scratch. After a resize it first clears the
// screen, so no orphan border cells from the previous size survive
// (Bubble Tea would otherwise diff lines).
func (m Model) View() tea.View {
	v := tea.NewView(m.renderString())
	v.AltScreen = true
	if !m.dumb {
		v.MouseMode = tea.MouseModeAllMotion
	}
	return v
}

func (m Model) renderString() string {
	if m.resized {
		return "\x1b[2J\x1b[H" + m.rootView()
	}
	return m.rootView()
}

func (m Model) viewBody() string {
	width := m.width
	if width <= 0 {
		width = 80
	}
	height := m.height
	if height <= 0 {
		height = 24
	}
	if m.windows == nil {
		m.windows = newWindowRegistry()
	}
	switch {
	case m.isWindowedList():
		m.windows.layout(m, width, height)
	case m.view == viewDetail || (isWorkspaceScreen(m.currentScreen) && (m.wsMode == wsChatHistory || m.wsMode == wsChatConfirm || m.wsMode == wsChatDiscard)):
		m.windows.layoutDetail(m, width, height)
	default: // every other view (forms overwrite via layoutForm)
		m.windows.layout(m, width, height)
	}
	header, tabbar, footer, ok := m.loomChrome(width)
	if !ok {
		header, footer = m.renderHeader(width), m.renderFooter(width)
	}
	if m.anim.kind == animHeader {
		// Slide only the header (never the list): 4, 2, 0 leading spaces.
		header = strings.Repeat(" ", (animFrames(animHeader)-m.anim.frame)*2) + header
	}
	if m.isWindowedList() || m.view == viewDetail || (isWorkspaceScreen(m.currentScreen) && m.wsMode == wsChatHistory) {
		// Visible focus marker, distinct from row selection (">").
		switch m.winFocus {
		case WinBody:
			if isWorkspaceScreen(m.currentScreen) && m.wsMode == wsChatHistory {
				header = cursorIcon() + " " + header // chat body marker on the chrome header
			}
		case WinHeader:
			header = cursorIcon() + " " + header
		case WinTabbar:
			tabbar = cursorIcon() + " " + tabbar
		case WinFooter:
			footer = cursorIcon() + " " + footer
		}
	}
	// PRIV-200: left rail replaces the tab bar at >=80 cols.
	rw := 0
	if m.view == viewList && m.currentScreen != ScreenIssueDetail && m.overlay != overlayHelp {
		rw = railWidth(width)
	}
	showTabs := m.showTabBar() && rw == 0
	chrome := 2 // header + footer
	if showTabs {
		chrome++
	}
	if height <= chrome {
		return header + "\n" + footer
	}
	banner := m.bannerLine(width)
	var out string
	if showTabs {
		if !ok {
			tabbar = m.renderTabBar(width)
		}
		out = header + "\n" + tabbar + "\n"
	} else {
		out = header + "\n"
	}
	if banner != "" {
		out += banner + "\n"
	}
	bodyHeight := height - chrome
	if banner != "" {
		bodyHeight--
	}
	if m.preview.open && !m.preview.transient {
		lines, _ := m.previewBodyLines(width, bodyHeight)
		return out + joinLines(lines) + "\n" + m.st.footer.Render(truncateRunes(m.previewFooter(width), width)) + m.previewClear
	}
	bodyW := width
	if rw > 0 {
		bodyW = width - rw - 1
	}
	body := m.renderBody(bodyW, bodyHeight)
	if body != "" && (m.view == viewDetail && m.detailMode == detailBrowse && m.winFocus == WinFeed) {
		if i := strings.IndexByte(body, '\n'); i >= 0 {
			body = cursorIcon() + " " + body[:i] + body[i:]
		} else {
			body = cursorIcon() + " " + body
		}
	}
	if m.wsMode == wsChatComposer && isWorkspaceScreen(m.currentScreen) && height > 5 {
		body = joinLines(m.workspaceBodyLines(width, height-chrome-composerHeight()))
		return out + body + "\n" + m.wsComposer.View() + "\n" + footer
	}
	if m.view == viewDetail && (m.detailMode == detailComposer || m.detailMode == detailDiscard) && height > 5 {
		// Chips + picker sit above the textarea; shrink the body by
		// the composer height plus the chip/picker rows.
		extra := 0
		if len(m.attach.Chips) > 0 {
			extra++
		}
		if m.picker {
			extra += len(m.pickerEntries) + 1
			if extra > 10 {
				extra = 10
			}
		}
		composer := m.composer.View()
		if extra > 0 {
			composer = m.composerBlock(width) + "\n" + composer
		}
		if body != "" {
			body = joinLines(m.detailBodyLines(width, height-chrome-composerHeight()-extra))
		}
		return out + body + "\n" + composer + "\n" + footer
	}
	if body == "" {
		if banner == "" {
			return out + footer
		}
		return out + footer
	}
	if rw > 0 {
		rail := railLines(m, width, bodyHeight)
		blines := strings.Split(body, "\n")
		for len(blines) < len(rail) {
			blines = append(blines, "")
		}
		for i := range blines {
			r := " " + strings.Repeat(" ", rw-1) + "│"
			if i < len(rail) {
				r = rail[i]
			}
			blines[i] = r + " " + blines[i]
		}
		body = strings.Join(blines, "\n")
	}
	return out + body + "\n" + footer + m.previewClear
}

func (m Model) bannerLine(width int) string {
	if themeWarn != "" && !themeWarnSeen {
		return themeWarn
	}
	if m.view == viewConfig {
		return ""
	}
	var err error
	hasData, updated := false, ""
	switch m.view {
	case viewDetail:
		if m.detailErr != nil {
			err = m.detailErr
		} else if m.detailFetched {
			err, hasData = m.detailRefreshErr, true
			if m.detailIssue.UpdatedAt != "" {
				updated = formatUpdated(m.detailIssue.UpdatedAt)
			}
		}
		if err == nil && m.assigneeErr != nil {
			err, hasData = m.assigneeErr, len(m.assignees) > 0
		}
	case viewList:
		if m.currentScreen == ScreenInbox {
			if m.inboxFetched && len(m.inboxItems) > 0 {
				err, hasData = m.inboxErr, true
			} else {
				err = m.inboxErr
			}
		} else if isWorkspaceScreen(m.currentScreen) {
			if m.wsFetched && m.wsListCount() > 0 {
				err, hasData = m.wsScreenErr(), true
			} else {
				err = m.wsErr
			}
		} else if m.fetched && len(m.issues) > 0 {
			err, hasData = m.err, true
			if err == nil {
				err = m.wsErr
			}
			if m.issues[0].UpdatedAt != "" {
				updated = formatUpdated(m.issues[0].UpdatedAt)
			}
		} else if m.err != nil {
			err = m.err
		} else {
			// Home aggregates: a failed agents/runs fetch is a
			// connection error too, even when issues loaded.
			err = m.wsErr
		}
	}
	if s := bannerText(err, hasData, updated); s != "" {
		if m.anim.kind == animBanner {
			s = sweepRunes(s, m.anim.frame, animFrames(animBanner))
		}
		return truncateRunes(s, width)
	}
	return ""
}

func (m Model) renderHeader(width int) string {
	if m.view == viewConfig {
		title := "Settings"
		switch m.config.section {
		case sectionServer, sectionNotifications, sectionAppearance:
			title = "Settings / " + m.config.section.title()
		case sectionWizard:
			title = "Settings / Connection wizard (step " + itoa(m.config.wizardStep+1) + "/4)"
		}
		if width < 40 {
			if parts := strings.Split(title, " / "); len(parts) > 1 {
				title = "… / " + parts[len(parts)-1]
			}
		}
		return m.st.header.Render(truncateRunes("multicatui — "+title, max(0, width-10)))
	}
	if m.view == viewDetail {
		ident := m.detailIssue.Identifier
		if ident == "" {
			ident = m.detailIssue.ID
		}
		line := fmt.Sprintf("multicatui — Issue %s · status: %s", ident, m.statusText())
		if m.host != "" {
			line = fmt.Sprintf("multicatui — Issue %s · host: %s · status: %s", ident, m.host, m.statusText())
		}
		return m.st.header.Render(truncateRunes(appendBuild(line, width), width))
	}
	// Header stays short below 80 cols (PRIV-261 40-col fix); at >=80
	// host/status return to the header, out of the footer (PRIV-249/261).
	line := "multicatui — " + m.breadcrumbs()
	if width >= 80 && m.host != "" {
		line += fmt.Sprintf(" · host: %s · status: %s", m.host, m.statusText())
	}
	if active := m.activeFilterText(); active != "" && m.view == viewList && m.currentScreen == ScreenIssues {
		line += " · Filters: " + active + fmt.Sprintf(" (%d)", len(m.filtered()))
	}
	if m.view == viewList && isWorkspaceScreen(m.currentScreen) && m.currentScreen != ScreenRuns && (m.wsStatusFilter != "" || m.wsSearch != "") {
		chip := ""
		if m.wsStatusFilter != "" {
			chip = "status:" + m.wsStatusFilter
		}
		if m.wsSearch != "" {
			if chip != "" {
				chip += ","
			}
			chip += fmt.Sprintf("search:%q", m.wsSearch)
		}
		line += " · Filters: " + chip
	}
	if m.view == viewList && m.currentScreen == ScreenRuns {
		if m.wsStatusFilter != "" || m.wsSearch != "" {
			chip := ""
			if m.wsStatusFilter != "" {
				chip = "status:" + m.wsStatusFilter
			}
			if m.wsSearch != "" {
				if chip != "" {
					chip += ","
				}
				chip += fmt.Sprintf("search:%q", m.wsSearch)
			}
			line += " · Filters: " + chip
		}
	}
	return m.st.header.Render(truncateRunes(appendBuild(line, width), width))
}

// appendBuild adds the version/commit stamp to the header, but only
// when it fits whole: narrow terminals keep screen/host/status.
func appendBuild(line string, width int) string {
	if suffix := " · build: " + version.Short(); len([]rune(line))+len([]rune(suffix)) <= width {
		return line + suffix
	}
	return line
}

func (m Model) renderFooter(width int) string {
	var line string
	if m.view == viewConfig {
		return m.st.footer.Render(truncateRunes(settingsFooter(m), width))
	} else if m.view == viewPlan {
		line = m.st.footer.Render(truncateRunes(planFooterText(width, m), width))
		return line
	} else if m.overlay == overlayGlobalActions {
		line = "↑/↓ move · Enter select · Esc close"
	} else if m.overlay == overlayGlobalSearch {
		line = "Type to search · ↑/↓ move · Enter open · Esc close"
	} else if m.currentScreen == ScreenSettings && m.view == viewList {
		return m.st.footer.Render(truncateRunes("1-4/tab tabs · ↑/↓ move · r refresh · esc back · q quit", width))
	} else if m.view == viewList && m.currentScreen == ScreenInbox {
		if m.overlay == overlayHelp {
			line = "Esc / ? / q close"
		} else {
			line = inboxFooter(width)
		}
		line = m.st.footer.Render(truncateRunes(line, width))
		return line
	} else if isWorkspaceScreen(m.currentScreen) && m.view == viewList {
		if m.overlay == overlayHelp {
			line = "Esc / ? / q close"
		} else if m.overlay == overlayFilter {
			line = "↑/↓ move · Enter apply · Esc cancel · c clear"
		} else if m.overlay == overlaySearch {
			line = "Enter accept · Esc/Ctrl+C cancel · Ctrl+U clear · Backspace delete"
		} else {
			line = m.wsFooter(width)
		}
		line = m.st.footer.Render(truncateRunes(line, width))
		return line
	} else if m.view == viewDetail {
		line = m.detailFooter(width)
	} else {
		switch {
		case m.overlay == overlayConfirm:
			line = "[y] tak · [n] nie · Enter does not confirm"
		case m.overlay == overlayWorkspace:
			line = "Enter select · Esc close · Ctrl+W workspaces"
		case m.currentScreen == ScreenHome:
		case m.currentScreen == ScreenHome && m.wsFormOpen:
			line = "tab switch field · ctrl+s create · esc back"
			line = "↑/↓ j/k move · Enter otwórz · [n] nowe issue · [w] następne okno · r odśwież · ? pomoc · q"
		case m.currentScreen == ScreenSettingsExtras:
			line = "h/l tab · j/k move · n new · d delete · r refresh · ? help · q quit"
		case isSimpleScreen(m.currentScreen):
			line = "1-9/0 screens · m/i/u/p · r refresh · ? help · q quit"
		case m.board && m.currentScreen == ScreenIssues && m.overlay == overlayNone:
			line = "↑/↓ j/k card · ←/→ h/l column · >/< move · Enter open · v list · r refresh · ? help · q"
		case width < 40 && m.overlay == overlayNone:
			line = "? help · q quit"
		case m.overlay == overlayHelp:
			line = "Esc / ? / q close"
		case m.overlay == overlayFilter:
			line = "↑/↓ move · Tab dimension · Space toggle · c clear · Enter apply · Esc cancel"
		case m.overlay == overlaySearch:
			line = "Enter accept · Esc/Ctrl+C cancel · Ctrl+U clear · Backspace delete"
		case m.refreshing:
			line = "Refreshing… · " + footerText(width)
		case m.notice != "":
			line = m.notice
		case m.currentScreen == ScreenMyIssues:
			line = fmt.Sprintf("My issues: %s · 1 assigned · 2 created · 3 agents · 4 all · %s", m.myScope, footerText(width))
		case m.currentScreen != ScreenIssues:
			line = placeholderFooterText()
		default:
			line = footerText(width)
		}
	}
	if m.view == viewList && m.currentScreen == ScreenIssues && m.overlay == overlayNone {
		if active := m.activeFilterText(); active != "" {
			line += fmt.Sprintf(" · Filter: %s · %d issues", active, len(m.filtered()))
		}
	}
	if width >= 60 && m.overlay == overlayNone && m.host != "" && len([]rune(line))+len([]rune(fmt.Sprintf(" · host: %s · status: %s", m.host, m.statusText()))) <= width {
		line += fmt.Sprintf(" · host: %s · status: %s", m.host, m.statusText())
	}
	if m.view == viewList && m.overlay == overlayNone && m.sortLabel() != "" {
		line += " · " + m.sortLabel()
	}
	if m.view == viewList && m.currentScreen == ScreenIssues && m.overlay == overlayNone && len(m.issues) >= api.DefaultIssueLimit {
		line += fmt.Sprintf(" · Showing first %d issues", api.DefaultIssueLimit)
	}
	return m.st.footer.Render(truncateRunes(line, width))
}

func (m Model) renderBody(width, height int) string {
	if m.overlay == overlayHelp {
		return m.loomHelpBody(width, height)
	}
	if m.view == viewList && m.submenuOpen {
		return joinLines(m.submenuLines(width))
	}
	if m.view == viewList && m.dropdownOpen {
		return joinLines(m.dropdownLines(width))
	}
	if m.exView != "" {
		return joinLines(m.extrasLines(width, height))
	}
	var lines []string
	switch {
	case m.overlay == overlayGlobalActions:
		lines = m.globalActionsLines()
	case m.overlay == overlayGlobalSearch:
		lines = m.globalSearchLines(width)
	case m.view == viewExtras:
		return m.extrasBody(width, height)
	case m.view == viewConfig && m.overlay == overlayHelp:
		return m.loomHelpBody(width, height)
	case m.view == viewConfig:
		return m.loomConfigBody(width, height)
	case m.view == viewPlan && m.overlay == overlayHelp:
		return m.loomHelpBody(width, height)
	case m.currentScreen == ScreenSettings && m.view == viewList:
		return m.settingsBody(width, height)
	case m.view == viewPlan:
		return m.loomPlanBody(width, height)
	case m.view == viewDetail && m.overlay == overlayHelp:
		return m.loomHelpBody(width, height)
	case m.view == viewDetail && (m.detailMode == detailComposer || m.detailMode == detailDiscard):
		lines = m.detailBodyLines(width, height) // viewBody re-renders with composer height; skip loom Patch
	case m.view == viewDetail:
		return m.loomDetailBody(width, height)
	case m.currentScreen == ScreenInbox && m.overlay == overlayNone:
		return m.inboxBodyLines(width, height)
	case m.overlay == overlayHelp:
		return m.loomHelpBody(width, height)
	case isWorkspaceScreen(m.currentScreen) && m.overlay == overlayNone && m.wsMode == wsList:
		return m.loomWSBody(width, height)
	case isWorkspaceScreen(m.currentScreen) && m.overlay == overlayNone && (m.wsMode == wsAgentDetail || m.wsMode == wsSquadDetail || m.wsMode == wsRunDetail):
		return m.loomWSDetailBody(width, height)
	case isWorkspaceScreen(m.currentScreen) && m.overlay == overlayNone && (m.wsMode == wsChatHistory || m.wsMode == wsChatConfirm || m.wsMode == wsChatDiscard):
		return m.loomChatBody(width, height)
	case isWorkspaceScreen(m.currentScreen) && m.overlay == overlayNone:
		lines = m.workspaceBodyLines(width, height)
	case isWorkspaceScreen(m.currentScreen) && m.overlay == overlaySearch:
		lines = append([]string{truncateRunes("/ "+m.wsSearch+cursorIcon(), width)}, m.wsListLines(width, height-1)...)
	case isWorkspaceScreen(m.currentScreen) && m.overlay == overlayFilter:
		lines = m.wsFilterOverlayLines(width)
	case m.overlay == overlayFilter:
		for _, l := range m.filterOverlayLines() {
			lines = append(lines, truncateRunes(l, width))
		}
	case m.overlay == overlaySearch:
		lines = append([]string{truncateRunes("/ "+m.search+cursorIcon(), width)}, m.listBodyLines(width, height-1)...)
	case m.overlay == overlayConfirm:
		lines = m.confirmLines(width)
	case m.overlay == overlayWorkspace:
		lines = m.workspaceLines(width)
	case m.currentScreen == ScreenUsage:
		lines = m.usageBodyLines(width, height)
	case m.currentScreen == ScreenMyIssues && m.overlay == overlayNone:
		return m.loomListBody(width, height)
	case m.overlay == overlayQuick:
		lines = []string{"Quick-create — prompt for an agent (Enter dispatch · Esc cancel)", "> " + m.quickPrompt + cursorIcon()}
	case m.currentScreen == ScreenHome:
		lines = m.homeBodyLines(width, height)
	case m.currentScreen == ScreenAuth:
		lines = m.authBodyLines(width, height)
	case m.currentScreen == ScreenHome:
	case m.currentScreen == ScreenSettingsExtras:
		lines = m.extrasBodyLines(width, height)
	case isSimpleScreen(m.currentScreen):
		lines = m.simpleBodyLines(width, height)
	case m.currentScreen != ScreenIssues:
		lines = m.placeholderBodyLines()
	case m.board:
		return joinLines(m.boardBodyLines(width, height))
	default:
		return m.loomListBody(width, height)
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return joinLines(lines)
}

func (m Model) listBodyLines(width, height int) []string {
	return m.listBodyLinesAt(width, height, m.offset, m.cursor)
}

// listBodyLinesAt renders the list with an explicit viewport/cursor,
// so a list window keeps its own scroll independent of other windows.
func (m Model) listBodyLinesAt(width, height, offset, cursor int) []string {
	if m.loading && !m.fetched {
		if m.dumb {
			return []string{"Loading…"}
		}
		return []string{m.loadingText("Loading issues…")}
	}
	if m.err != nil && len(m.issues) == 0 {
		return []string{"No issues yet — press r to retry."}
	}
	if len(m.issues) == 0 {
		return []string{
			"No issues yet.",
			"Press n to create a new plan (issue).",
		}
	}
	filtered := m.filtered()
	if len(filtered) == 0 {
		if m.search != "" && m.filters.empty() {
			return []string{
				fmt.Sprintf("No issues match search: %q.", m.search),
				"Press c to clear.",
			}
		}
		return []string{
			"No issues match filters.",
			"Press c to clear.",
		}
	}
	if offset < 0 || offset > len(filtered) {
		offset = 0
	}
	end := offset + height
	if end > len(filtered) {
		end = len(filtered)
	}
	lines := make([]string, 0, end-offset)
	for i := offset; i < end; i++ {
		lines = append(lines, m.renderRow(filtered[i], i == cursor, width))
	}
	return lines
}

func (m Model) renderRow(iss api.Issue, selected bool, width int) string {
	ident := iss.Identifier
	if ident == "" {
		ident = iss.ID
	}
	var line string
	switch {
	case width < 40:
		line = ident
		if iss.Title != "" {
			line += " " + iss.Title
		}
	case width < 80:
		line = "[" + iss.Status + "] " + ident
		if iss.Title != "" {
			line += " " + iss.Title
		}
	default:
		line = "[" + iss.Status + "] " + ident
		if iss.Title != "" {
			line += "  " + iss.Title
		}
		for _, seg := range secondarySegments(iss) {
			line += " · " + seg
		}
	}
	prefix := "  "
	if selected {
		prefix = "> "
	}
	if m.anim.kind == animHighlight && m.anim.id == iss.ID {
		prefix = "✦ "
	}
	line = truncateRunes(prefix+line, width)
	if selected {
		return m.st.selected.Render(line)
	}
	return line
}

func secondarySegments(iss api.Issue) []string {
	var segs []string
	if iss.AssigneeID != nil && *iss.AssigneeID != "" {
		segs = append(segs, *iss.AssigneeID)
	}
	if iss.Priority != "" {
		segs = append(segs, iss.Priority)
	}
	if iss.UpdatedAt != "" {
		segs = append(segs, formatUpdated(iss.UpdatedAt))
	}
	return segs
}

func formatUpdated(raw string) string {
	if t, err := time.Parse(time.RFC3339, raw); err == nil {
		return t.Format("2006-01-02")
	}
	return raw
}

// truncateRunes cuts s to at most width cells (spec §0.2).
func truncateRunes(s string, width int) string { return truncateCells(s, width) }

func joinLines(lines []string) string {
	out := ""
	for i, l := range lines {
		if i > 0 {
			out += "\n"
		}
		out += l
	}
	return out
}

// screenState is the preserved per-screen list state (cursor/scroll/filter).
type screenState struct {
	cursor                   int
	offset                   int
	filters                  Filters
	search                   string
	wsCursor, wsOffset       int
	wsSearch, wsStatusFilter string
}

// clickMark records the last single press for double-click detection.
// Double-click is per spec "the same row", so X is not compared.
type clickMark struct {
	screen ScreenID
	row    int
	at     time.Time
}
