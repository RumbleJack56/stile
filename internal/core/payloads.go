package core

import "time"

type SessionCreated struct {
	Session
}

type SessionStatusChanged struct {
	From   SessionStatus `json:"from"`
	To     SessionStatus `json:"to"`
	Reason string        `json:"reason"`
}

type SessionArchived struct {
	KeepRefsUntil time.Time `json:"keep_refs_until"`
}

type SessionBaseMoved struct {
	Old    SHA           `json:"old"`
	New    SHA           `json:"new"`
	Cause  BaseMoveCause `json:"cause"`
	Branch string        `json:"branch"`
}

type SessionPruned struct {
	Session    SessionID `json:"session"`
	ArchivedAt time.Time `json:"archived_at"`
	PrunedAt   time.Time `json:"pruned_at"`
}

type ProjectRegistered struct {
	Project
}

type ProjectPathUpdated struct {
	Old       string               `json:"old"`
	New       string               `json:"new"`
	AdminDirs map[SessionID]string `json:"admin_dirs"`
}

type ResearchSet struct {
	Markdown string         `json:"markdown"`
	Rules    []ResearchRule `json:"rules"`
}

type TierSet struct {
	Tier   Tier   `json:"tier"`
	Reason string `json:"reason"`
}

type SubtaskUpserted struct {
	Subtask
}

type SubtaskDeleted struct {
	ID   SubtaskID `json:"id"`
	Hard bool      `json:"hard"`
}

type PlanReviewRequested struct{}

type PlanReviewPosted struct {
	PlanReview
}

type PlanSubmitted struct {
	Note string `json:"note"`
}

type SubtaskBegun struct {
	Subtask  Subtask `json:"subtask"`
	Revising bool    `json:"revising"`
	Head     SHA     `json:"head"`
	Onto     SHA     `json:"onto"`
	Tree     SHA     `json:"tree"`
}

type SubtaskRevisionCreated struct {
	Revision Revision `json:"revision"`
	Files    []string `json:"files"`
}

type HunksDerived struct {
	Subtask  SubtaskID `json:"subtask"`
	Revision int       `json:"revision"`
	Hunks    []Hunk    `json:"hunks"`
}

type HunksAnnotated struct {
	Subtask     SubtaskID    `json:"subtask"`
	Revision    int          `json:"revision"`
	Annotations []Annotation `json:"annotations"`
}

type HunkWaived struct {
	Hunk   HunkID `json:"hunk"`
	Reason string `json:"reason"`
}

type SubtaskReady struct {
	Subtask  Subtask `json:"subtask"`
	Revision int     `json:"revision"`
}

type RestackCompleted struct {
	From      SubtaskID  `json:"from"`
	Revisions []Revision `json:"revisions"`
	Tip       SHA        `json:"tip"`
}

type RestackConflict struct {
	Subtask SubtaskID `json:"subtask"`
	Files   []string  `json:"files"`
	Tip     SHA       `json:"tip"`
}

type CheckStarted struct {
	Run      CheckRunID `json:"run"`
	Subtask  SubtaskID  `json:"subtask"`
	Revision int        `json:"revision"`
	Name     string     `json:"name"`
}

type CheckFinished struct {
	Record CheckRecord `json:"record"`
}

type ReviewSubmitted struct {
	Review
}

type HunkReviewed struct {
	Hunk     HunkID      `json:"hunk"`
	Subtask  SubtaskID   `json:"subtask"`
	Revision int         `json:"revision"`
	Verdict  HunkVerdict `json:"verdict"`
	DwellMS  int64       `json:"dwell_ms"`
	Path     string      `json:"path"`
	Language string      `json:"language"`
}

type ThreadOpened struct {
	Thread
}

type ThreadReplied struct {
	ID     ThreadID     `json:"id"`
	Item   ThreadItem   `json:"item"`
	Status ThreadStatus `json:"status"`
}

type ThreadStateChanged struct {
	ID ThreadID `json:"id"`
}

type ThreadRemapped struct {
	ID       ThreadID `json:"id"`
	Anchor   *Anchor  `json:"anchor,omitempty"`
	Outdated bool     `json:"outdated"`
}

type SuggestionApplied struct {
	Item     Item      `json:"item"`
	Subtask  SubtaskID `json:"subtask"`
	Revision int       `json:"revision"`
}

type SuggestionRejected struct {
	Item   Item   `json:"item"`
	Reason string `json:"reason"`
}

type HumanEditRecorded struct {
	Subtask  SubtaskID `json:"subtask"`
	Before   SHA       `json:"before"`
	After    SHA       `json:"after"`
	Files    []string  `json:"files"`
	Tag      *Tag      `json:"tag,omitempty"`
	Category *Category `json:"category,omitempty"`
	Reason   string    `json:"reason"`
}

type StaleMarked struct {
	Mark StaleMark `json:"mark"`
}

type StaleCleared struct {
	Subtask SubtaskID  `json:"subtask"`
	Cause   StaleCause `json:"cause"`
	Detail  string     `json:"detail"`
	Reason  string     `json:"reason"`
}

type DirectiveAdded struct {
	Directive
}

type DirectiveWithdrawn struct {
	ID DirectiveID `json:"id"`
}

type RuleApplied struct {
	RuleChange
}

type RuleRejected struct {
	Path     string   `json:"path"`
	Reason   string   `json:"reason"`
	Evidence []string `json:"evidence"`
}

type RuleReverted struct {
	ID RuleChangeID `json:"id"`
}

type RuleUnreportedChange struct {
	Path       string `json:"path"`
	BeforeHash string `json:"before_hash"`
	AfterHash  string `json:"after_hash"`
}

type ApplyCommit struct {
	Subtask SubtaskID `json:"subtask"`
	SHA     SHA       `json:"sha,omitempty"`
	Empty   bool      `json:"empty"`
}

type ApplyStarted struct {
	Mode     string        `json:"mode"`
	Subtasks []SubtaskID   `json:"subtasks"`
	Target   string        `json:"target"`
	Head     SHA           `json:"head"`
	Planned  []ApplyCommit `json:"planned"`
}

type ApplyCompleted struct {
	Mode    string        `json:"mode"`
	Commits []ApplyCommit `json:"commits"`
	NewHead SHA           `json:"new_head"`
}

type ApplyAborted struct {
	Reason  string    `json:"reason"`
	Subtask SubtaskID `json:"subtask"`
}

type AgentTurnStarted struct {
	Turn           int     `json:"turn"`
	Trigger        Trigger `json:"trigger"`
	HarnessSession string  `json:"harness_session"`
}

type AgentTurnEnded struct {
	Turn    int      `json:"turn"`
	CostUSD float64  `json:"cost_usd"`
	Denials []string `json:"denials"`
}

type AgentErrored struct {
	Turn        int    `json:"turn"`
	Message     string `json:"message"`
	LogTail     string `json:"log_tail"`
	HarnessInit bool   `json:"harness_init"`
}

type ConfigProposed struct {
	Proposal
}

type ConfigApproved struct {
	ID   ProposalID `json:"id"`
	Hash string     `json:"hash"`
}

type ConfigRejected struct {
	ID     ProposalID `json:"id"`
	Actor  Actor      `json:"actor"`
	Reason string     `json:"reason"`
}

type SetupFinished struct {
	OK            bool         `json:"ok"`
	LogTail       string       `json:"log_tail"`
	Trigger       SetupTrigger `json:"trigger"`
	ConfigHash    string       `json:"config_hash"`
	RetriggerHash string       `json:"retrigger_hash"`
}
