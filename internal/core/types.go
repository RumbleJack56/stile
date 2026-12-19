package core

import (
	"context"
	"fmt"
	"time"
)

type (
	ProjectID    string
	SessionID    string
	SubtaskID    string
	RevisionID   string
	HunkID       string
	ThreadID     string
	ReviewID     string
	ItemID       string
	DirectiveID  string
	ProposalID   string
	RuleChangeID string
	CheckRunID   string
	SHA          string
)

type Actor string

const (
	ActorAgent Actor = "agent"
	ActorHuman Actor = "human"
	ActorStile Actor = "stile"
)

type Tier string

const (
	TierTrivial  Tier = "trivial"
	TierStandard Tier = "standard"
	TierHeavy    Tier = "heavy"
)

type SessionStatus string

const (
	SessionStatusResearching    SessionStatus = "researching"
	SessionStatusPlanning       SessionStatus = "planning"
	SessionStatusPlanReview     SessionStatus = "plan_review"
	SessionStatusImplementing   SessionStatus = "implementing"
	SessionStatusAwaitingReview SessionStatus = "awaiting_review"
	SessionStatusAgentWorking   SessionStatus = "agent_working"
	SessionStatusErrored        SessionStatus = "errored"
	SessionStatusDone           SessionStatus = "done"
	SessionStatusArchived       SessionStatus = "archived"
)

type SubtaskStatus string

const (
	SubtaskStatusPlanned          SubtaskStatus = "planned"
	SubtaskStatusDesigning        SubtaskStatus = "designing"
	SubtaskStatusReadyForReview   SubtaskStatus = "ready_for_review"
	SubtaskStatusInReview         SubtaskStatus = "in_review"
	SubtaskStatusApproved         SubtaskStatus = "approved"
	SubtaskStatusChangesRequested SubtaskStatus = "changes_requested"
	SubtaskStatusApplied          SubtaskStatus = "applied"
	SubtaskStatusStale            SubtaskStatus = "stale"
	SubtaskStatusDropped          SubtaskStatus = "dropped"
)

type HunkStatus string

const (
	HunkStatusProposed         HunkStatus = "proposed"
	HunkStatusApproved         HunkStatus = "approved"
	HunkStatusChangesRequested HunkStatus = "changes_requested"
	HunkStatusSuperseded       HunkStatus = "superseded"
	HunkStatusApplied          HunkStatus = "applied"
)

type ThreadStatus string

const (
	ThreadStatusOpen       ThreadStatus = "open"
	ThreadStatusAddressed  ThreadStatus = "addressed"
	ThreadStatusWontDo     ThreadStatus = "wont_do"
	ThreadStatusNeedsInput ThreadStatus = "needs_input"
	ThreadStatusResolved   ThreadStatus = "resolved"
	ThreadStatusReopened   ThreadStatus = "reopened"
)

type Scope string

const (
	ScopeHunk    Scope = "hunk"
	ScopeSubtask Scope = "subtask"
	ScopeFuture  Scope = "future"
)

type Tag string

const (
	TagMistake    Tag = "mistake"
	TagPreference Tag = "preference"
	TagNit        Tag = "nit"
)

type Category string

const (
	CategoryNaming        Category = "naming"
	CategoryErrorHandling Category = "error_handling"
	CategoryStructure     Category = "structure"
	CategoryScopeCreep    Category = "scope_creep"
	CategoryTesting       Category = "testing"
	CategoryPerformance   Category = "performance"
	CategorySecurity      Category = "security"
	CategoryAPIDesign     Category = "api_design"
	CategoryStyle         Category = "style"
	CategoryOther         Category = "other"
)

type Verdict string

const (
	VerdictApprove        Verdict = "approve"
	VerdictRequestChanges Verdict = "request_changes"
	VerdictComment        Verdict = "comment"
)

type HunkVerdict string

const (
	HunkVerdictApprove        HunkVerdict = "approve"
	HunkVerdictRequestChanges HunkVerdict = "request_changes"
)

type ItemKind string

const (
	ItemKindComment    ItemKind = "comment"
	ItemKindSuggestion ItemKind = "suggestion"
	ItemKindEdit       ItemKind = "edit"
)

type HunkKind string

const (
	HunkKindText      HunkKind = "text"
	HunkKindBinary    HunkKind = "binary"
	HunkKindRename    HunkKind = "rename"
	HunkKindMode      HunkKind = "mode"
	HunkKindSubmodule HunkKind = "submodule"
)

type StaleCause string

const (
	StaleCauseRestackConflict  StaleCause = "restack_conflict"
	StaleCauseUpstreamRevision StaleCause = "upstream_revision"
	StaleCauseFileOverlap      StaleCause = "file_overlap"
	StaleCauseBaseMoved        StaleCause = "base_moved"
	StaleCausePlanEdit         StaleCause = "plan_edit"
)

type StaleKind string

const (
	StaleKindMechanical StaleKind = "mechanical"
	StaleKindHeuristic  StaleKind = "heuristic"
)

type Side string

const (
	SideOld Side = "old"
	SideNew Side = "new"
)

type CheckStatus string

const (
	CheckStatusRunning    CheckStatus = "running"
	CheckStatusPassed     CheckStatus = "passed"
	CheckStatusFailed     CheckStatus = "failed"
	CheckStatusTimedOut   CheckStatus = "timed_out"
	CheckStatusSkipped    CheckStatus = "skipped"
	CheckStatusUnverified CheckStatus = "unverified"
)

type ActionType string

const (
	ActionTypeFixSetup      ActionType = "fix_setup"
	ActionTypeAddressReview ActionType = "address_review"
	ActionTypeReplan        ActionType = "replan"
	ActionTypeReviseStale   ActionType = "revise_stale"
	ActionTypeResearch      ActionType = "research"
	ActionTypePlan          ActionType = "plan"
	ActionTypeReviewPlan    ActionType = "review_plan"
	ActionTypeDesignNext    ActionType = "design_next"
	ActionTypeAwaitHuman    ActionType = "await_human"
)

type LockHolder string

const (
	LockHolderAgent LockHolder = "agent"
	LockHolderHuman LockHolder = "human"
	LockHolderStile LockHolder = "stile"
)

type Trigger string

const (
	TriggerSessionCreated  Trigger = "session_created"
	TriggerReviewSubmitted Trigger = "review_submitted"
	TriggerPlanSubmitted   Trigger = "plan_submitted"
	TriggerThreadAnswered  Trigger = "thread_answered"
	TriggerNudge           Trigger = "nudge"
	TriggerResume          Trigger = "resume"
)

type SetupTrigger string

const (
	SetupTriggerSessionCreated SetupTrigger = "session_created"
	SetupTriggerSetupRetrigger SetupTrigger = "setup_retrigger"
	SetupTriggerConfigApproved SetupTrigger = "config_approved"
	SetupTriggerSetupManual    SetupTrigger = "setup_manual"
)

type BaseMoveCause string

const (
	BaseMoveCauseApply  BaseMoveCause = "apply"
	BaseMoveCauseRebase BaseMoveCause = "rebase"
)

type SSEType string

const (
	SSESessionUpdated  SSEType = "session.updated"
	SSESubtaskUpdated  SSEType = "subtask.updated"
	SSEHunksUpdated    SSEType = "hunks.updated"
	SSEThreadUpdated   SSEType = "thread.updated"
	SSECheckProgress   SSEType = "check.progress"
	SSEAgentStatus     SSEType = "agent.status"
	SSEStaleChanged    SSEType = "stale.changed"
	SSERuleChanged     SSEType = "rule.changed"
	SSELockChanged     SSEType = "lock.changed"
	SSEConfigChanged   SSEType = "config.changed"
	SSEWorktreeChanged SSEType = "worktree.changed"
	SSEDraftUpdated    SSEType = "draft.updated"
	SSEResync          SSEType = "resync"
	SSEProjectUpdated  SSEType = "project.updated"
)

// LineRange is 1-based. Count==0 is an insertion point before line Start.
type LineRange struct {
	Start int `json:"start"`
	Count int `json:"count"`
}

type Project struct {
	ID        ProjectID `json:"id"`
	Path      string    `json:"path"`
	Name      string    `json:"name"`
	Missing   bool      `json:"missing,omitempty"`
	MovedTo   string    `json:"moved_to,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Session struct {
	ID           SessionID     `json:"id"`
	ProjectID    ProjectID     `json:"project_id"`
	Objective    string        `json:"objective"`
	Tier         Tier          `json:"tier"`
	Status       SessionStatus `json:"status"`
	Branch       string        `json:"branch"`
	BaseBranch   string        `json:"base_branch"`
	WorktreeDir  string        `json:"worktree_dir"`
	AdminDir     string        `json:"admin_dir"`
	BaseCommit   SHA           `json:"base_commit"`
	SkillVersion string        `json:"skill_version"`
	Adapter      string        `json:"adapter"`
	CreatedAt    time.Time     `json:"created_at"`
	ArchivedAt   *time.Time    `json:"archived_at,omitempty"`
}

type Subtask struct {
	ID              SubtaskID     `json:"id"`
	Session         SessionID     `json:"session"`
	Parent          *SubtaskID    `json:"parent,omitempty"`
	Order           int           `json:"order"`
	Title           string        `json:"title"`
	ObjectiveClause string        `json:"objective_clause"`
	DependsOn       []SubtaskID   `json:"depends_on"`
	FilesHint       []string      `json:"files_hint"`
	Status          SubtaskStatus `json:"status"`
	Revision        int           `json:"revision"`
}

type Grouping struct {
	StepGap  int `json:"step_gap"`
	HunkGap  int `json:"hunk_gap"`
	MaxLines int `json:"max_lines"`
}

type Revision struct {
	ID        RevisionID `json:"id"`
	Subtask   SubtaskID  `json:"subtask"`
	N         int        `json:"n"`
	Commit    SHA        `json:"commit"`
	Parent    SHA        `json:"parent"`
	Actor     Actor      `json:"actor"`
	Message   string     `json:"message"`
	CreatedAt time.Time  `json:"created_at"`
	Grouping  Grouping   `json:"grouping"`
}

type Hunk struct {
	ID           HunkID     `json:"id"`
	Subtask      SubtaskID  `json:"subtask"`
	Revision     int        `json:"revision"`
	File         string     `json:"file"`
	OldPath      string     `json:"old_path"`
	Kind         HunkKind   `json:"kind"`
	Old          LineRange  `json:"old"`
	New          LineRange  `json:"new"`
	Fingerprint  string     `json:"fingerprint"`
	Oversized    bool       `json:"oversized"`
	Why          string     `json:"why"`
	AltRejected  string     `json:"alt_rejected"`
	BreaksIf     string     `json:"breaks_if"`
	WaivedReason string     `json:"waived_reason"`
	Status       HunkStatus `json:"status"`
}

type StepPart struct {
	Old     LineRange `json:"old"`
	New     LineRange `json:"new"`
	Removed []string  `json:"removed"`
	Added   []string  `json:"added"`
}

type Step struct {
	Index   int        `json:"index"`
	Hunk    HunkID     `json:"hunk"`
	File    string     `json:"file"`
	Old     LineRange  `json:"old"`
	New     LineRange  `json:"new"`
	Removed []string   `json:"removed"`
	Added   []string   `json:"added"`
	Parts   []StepPart `json:"parts"`
}

type Anchor struct {
	Subtask  SubtaskID `json:"subtask"`
	Revision int       `json:"revision"`
	Hunk     HunkID    `json:"hunk"`
	File     string    `json:"file"`
	Side     Side      `json:"side"`
	Range    LineRange `json:"range"`
	Text     []string  `json:"text"`
}

type Item struct {
	ID          ItemID    `json:"id"`
	Kind        ItemKind  `json:"kind"`
	Anchor      *Anchor   `json:"anchor,omitempty"`
	Body        string    `json:"body"`
	Replacement []string  `json:"replacement"`
	Scope       Scope     `json:"scope"`
	Tag         *Tag      `json:"tag,omitempty"`
	Category    *Category `json:"category,omitempty"`
	Thread      ThreadID  `json:"thread"`
	EditBefore  SHA       `json:"edit_before"`
	EditAfter   SHA       `json:"edit_after"`
	Reason      string    `json:"reason"`
	Subtask     SubtaskID `json:"subtask"`
	Outdated    bool      `json:"outdated"`
}

type HunkDecision struct {
	Hunk    HunkID      `json:"hunk"`
	Verdict HunkVerdict `json:"verdict"`
	DwellMS int64       `json:"dwell_ms"`
}

type Draft struct {
	Version   int            `json:"version"`
	Items     []Item         `json:"items"`
	Decisions []HunkDecision `json:"decisions"`
	UpdatedAt time.Time      `json:"updated_at"`
	Summary   string         `json:"summary"`
}

type Review struct {
	ID          ReviewID       `json:"id"`
	N           int            `json:"n"`
	Verdict     Verdict        `json:"verdict"`
	Summary     string         `json:"summary"`
	Subtasks    []SubtaskID    `json:"subtasks"`
	Items       []Item         `json:"items"`
	Decisions   []HunkDecision `json:"decisions"`
	SubmittedAt time.Time      `json:"submitted_at"`
}

type Thread struct {
	ID       ThreadID     `json:"id"`
	Session  SessionID    `json:"session"`
	Anchor   *Anchor      `json:"anchor,omitempty"`
	Subtask  SubtaskID    `json:"subtask"`
	Scope    Scope        `json:"scope"`
	Status   ThreadStatus `json:"status"`
	Outdated bool         `json:"outdated"`
	Blocking bool         `json:"blocking"`
	Items    []ThreadItem `json:"items"`
}

type ThreadItem struct {
	ID        ItemID    `json:"id"`
	Actor     Actor     `json:"actor"`
	Text      string    `json:"text"`
	Tag       *Tag      `json:"tag,omitempty"`
	Category  *Category `json:"category,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Directive struct {
	ID         DirectiveID `json:"id"`
	Text       string      `json:"text"`
	SourceItem ItemID      `json:"source_item"`
	CreatedAt  time.Time   `json:"created_at"`
	Withdrawn  bool        `json:"withdrawn"`
}

type StaleMark struct {
	Subtask SubtaskID  `json:"subtask"`
	Cause   StaleCause `json:"cause"`
	Kind    StaleKind  `json:"kind"`
	Detail  string     `json:"detail"`
}

type CheckResult struct {
	Name       string      `json:"name"`
	Status     CheckStatus `json:"status"`
	Required   bool        `json:"required"`
	ExitCode   int         `json:"exit_code"`
	DurationMS int64       `json:"duration_ms"`
	LogTail    string      `json:"log_tail"`
}

type CheckRecord struct {
	Run        CheckRunID  `json:"run"`
	Subtask    SubtaskID   `json:"subtask"`
	Revision   int         `json:"revision"`
	Result     CheckResult `json:"result"`
	ConfigHash string      `json:"config_hash"`
}

type ResearchRule struct {
	Text       string `json:"text"`
	Source     string `json:"source"`
	Confidence string `json:"confidence"`
	AppliesTo  string `json:"applies_to"`
	Precedent  string `json:"precedent"`
}

type Finding struct {
	Type     string    `json:"type"`
	Subtask  SubtaskID `json:"subtask"`
	Severity string    `json:"severity"`
	Text     string    `json:"text"`
}

type PlanReview struct {
	Findings           []Finding `json:"findings"`
	SmallerAlternative string    `json:"smaller_alternative"`
}

type Annotation struct {
	Hunk        HunkID `json:"hunk"`
	Why         string `json:"why"`
	AltRejected string `json:"alt_rejected"`
	BreaksIf    string `json:"breaks_if"`
	WaiveReason string `json:"waive_reason"`
}

type RuleChange struct {
	ID         RuleChangeID `json:"id"`
	Path       string       `json:"path"`
	Rationale  string       `json:"rationale"`
	Backup     string       `json:"backup"`
	BeforeHash string       `json:"before_hash"`
	AfterHash  string       `json:"after_hash"`
	Evidence   []string     `json:"evidence"`
	Reverted   bool         `json:"reverted"`
	CreatedAt  time.Time    `json:"created_at"`
	Project    ProjectID    `json:"project"`
	Session    SessionID    `json:"session"`
}

type Proposal struct {
	ID        ProposalID `json:"id"`
	Project   ProjectID  `json:"project"`
	TOML      string     `json:"toml"`
	Rationale string     `json:"rationale"`
	Hash      string     `json:"hash"`
	State     string     `json:"state"`
	Source    string     `json:"source"`
	CreatedAt time.Time  `json:"created_at"`
}

type TreeEntry struct {
	Path    string `json:"path"`
	BlobSHA SHA    `json:"blob_sha"`
	Mode    string `json:"mode"`
}

type RawEntry struct {
	Status  string `json:"status"`
	Path    string `json:"path"`
	OldPath string `json:"old_path"`
	OldMode string `json:"old_mode"`
	NewMode string `json:"new_mode"`
	OldOID  SHA    `json:"old_oid"`
	NewOID  SHA    `json:"new_oid"`
	Binary  bool   `json:"binary"`
}

type Action struct {
	Type     ActionType  `json:"type"`
	Review   ReviewID    `json:"review_id,omitempty"`
	Subtasks []SubtaskID `json:"subtask_ids,omitempty"`
}

type RefUpdate struct {
	Name string `json:"name"`
	New  SHA    `json:"new"`
	Old  SHA    `json:"old"`
}

type Identity struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

// Ports implemented outside engine.

type Publisher interface {
	Publish(topic SSEType, project ProjectID, session SessionID, data any)
}

type Adapter interface {
	Start(ctx context.Context, r TurnRequest) (Turn, error)
	Resume(ctx context.Context, r TurnRequest) (Turn, error)
}

type Turn interface {
	Stream() <-chan AgentEvent
	Cancel() error
	Wait() (TurnResult, error)
}

type SandboxPlan struct {
	Read           []string `json:"read"`
	Edit           []string `json:"edit"`
	Write          []string `json:"write"`
	SandboxRead    []string `json:"sandbox_read"`
	SandboxWrite   []string `json:"sandbox_write"`
	AllowedDomains []string `json:"allowed_domains"`
}

type TurnRequest struct {
	Session        Session     `json:"session"`
	HarnessSession string      `json:"harness_session"`
	Prompt         string      `json:"prompt"`
	MainDir        string      `json:"main_dir"`
	SessionDir     string      `json:"session_dir"`
	PluginDir      string      `json:"plugin_dir"`
	Env            []string    `json:"env"`
	Turn           int         `json:"turn"`
	Sandbox        SandboxPlan `json:"sandbox"`
}

type AgentEvent struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
	Tool string `json:"tool"`
}

type TurnResult struct {
	IsError bool     `json:"is_error"`
	CostUSD float64  `json:"cost_usd"`
	Denials []string `json:"denials"`
	LogTail string   `json:"log_tail"`
}

// BranchRef returns the full shadow branch ref for a session.
func BranchRef(sid SessionID) string {
	return "refs/heads/stile/" + string(sid)
}

// RevRef returns the full immutable revision ref for a subtask revision.
func RevRef(sid SessionID, st SubtaskID, n int) string {
	return fmt.Sprintf("refs/stile/%s/rev/%s/%d", sid, st, n)
}
