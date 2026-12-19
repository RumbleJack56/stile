package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNewIDPrefixes(t *testing.T) {
	prefixes := []string{"s_", "st_", "rev_", "h_", "th_", "rv_", "it_", "dr_", "cp_", "rc_", "ck_"}
	for _, p := range prefixes {
		id := NewID(p)
		pat := regexp.MustCompile(`^` + regexp.QuoteMeta(p) + `[0-9A-HJKMNP-TV-Z]{26}$`)
		if !pat.MatchString(id) {
			t.Fatalf("NewID(%q) = %q, failed pattern %s", p, id, pat)
		}
	}
}

func TestNewIDUnknownPrefixPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic on unknown prefix")
		}
	}()
	NewID("bad_")
}

func TestNewULIDConcurrentUniqueMonotonic(t *testing.T) {
	const workers = 8
	const perWorker = 2000
	results := make([][]string, workers)
	var wg sync.WaitGroup
	wg.Add(workers)
	for w := 0; w < workers; w++ {
		go func(idx int) {
			defer wg.Done()
			list := make([]string, perWorker)
			for i := 0; i < perWorker; i++ {
				list[i] = NewULID()
			}
			results[idx] = list
		}(w)
	}
	wg.Wait()

	seen := make(map[string]bool, workers*perWorker)
	for w := 0; w < workers; w++ {
		for i, id := range results[w] {
			if seen[id] {
				t.Fatalf("duplicate ULID %q", id)
			}
			seen[id] = true
			if i > 0 && results[w][i-1] >= id {
				t.Fatalf("non-monotonic within worker %d: %q >= %q", w, results[w][i-1], id)
			}
		}
	}
}

func TestWrapKeepsOuterCodeAndInnerHint(t *testing.T) {
	inner := E(ErrNotFound, "no subtask st_1", "call get_status")
	outer := Wrap(inner, ErrInternal, "load failed")
	if CodeOf(outer) != ErrInternal {
		t.Fatalf("CodeOf = %q, want internal", CodeOf(outer))
	}
	if HintOf(outer) != "call get_status" {
		t.Fatalf("HintOf = %q, want inner hint", HintOf(outer))
	}
	if Wrap(nil, ErrInternal, "ignored") != nil {
		t.Fatal("Wrap(nil) must return nil")
	}
}

func TestSentinelSurvivesWrap(t *testing.T) {
	err := Wrap(fmt.Errorf("disk full: %w", ErrNotWritten), ErrUnavailable, "append failed")
	if !errors.Is(err, ErrNotWritten) {
		t.Fatal("expected errors.Is(err, ErrNotWritten) to be true")
	}
	err2 := Wrap(fmt.Errorf("sync: %w", ErrDurabilityUnknown), ErrUnavailable, "append failed")
	if !errors.Is(err2, ErrDurabilityUnknown) {
		t.Fatal("expected errors.Is(err2, ErrDurabilityUnknown) to be true")
	}
}

func TestCodeOfNested(t *testing.T) {
	inner := E(ErrConflict, "inner", "hint1")
	outer := Wrap(inner, ErrLocked, "outer")
	if CodeOf(outer) != ErrLocked {
		t.Fatalf("CodeOf = %q, want locked", CodeOf(outer))
	}
	if CodeOf(nil) != "" {
		t.Fatalf("CodeOf(nil) = %q, want empty", CodeOf(nil))
	}
}

func TestCodeOfPlainErrorIsInternal(t *testing.T) {
	if CodeOf(errors.New("boom")) != ErrInternal {
		t.Fatal("plain error must map to internal")
	}
}

func TestErrorStringOmitsHint(t *testing.T) {
	err := E(ErrInvalid, "bad input", "do not include this hint")
	if strings.Contains(err.Error(), "do not include") {
		t.Fatalf("Error() leaked hint: %q", err.Error())
	}
}

func TestJSONTagsSnakeCase(t *testing.T) {
	snakeRe := regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	types := []any{
		LineRange{}, Project{}, Session{}, Subtask{}, Grouping{}, Revision{}, Hunk{},
		StepPart{}, Step{}, Anchor{}, Item{}, HunkDecision{}, Draft{}, Review{},
		Thread{}, ThreadItem{}, Directive{}, StaleMark{}, CheckResult{}, CheckRecord{},
		ResearchRule{}, Finding{}, PlanReview{}, Annotation{}, RuleChange{}, Proposal{},
		TreeEntry{}, RawEntry{}, Action{}, RefUpdate{}, Identity{}, Event{}, TagRef{},
		SandboxPlan{}, TurnRequest{}, AgentEvent{}, TurnResult{},
		SessionStatusChanged{}, SessionArchived{}, SessionBaseMoved{}, SessionPruned{},
		ProjectPathUpdated{}, ResearchSet{}, TierSet{}, SubtaskDeleted{}, PlanSubmitted{},
		SubtaskBegun{}, SubtaskRevisionCreated{}, HunksDerived{}, HunksAnnotated{},
		HunkWaived{}, SubtaskReady{}, RestackCompleted{}, RestackConflict{},
		CheckStarted{}, CheckFinished{}, HunkReviewed{}, ThreadReplied{},
		ThreadStateChanged{}, ThreadRemapped{}, SuggestionApplied{}, SuggestionRejected{},
		HumanEditRecorded{}, StaleMarked{}, StaleCleared{}, DirectiveWithdrawn{},
		RuleRejected{}, RuleReverted{}, RuleUnreportedChange{}, ApplyCommit{},
		ApplyStarted{}, ApplyCompleted{}, ApplyAborted{}, AgentTurnStarted{},
		AgentTurnEnded{}, AgentErrored{}, ConfigApproved{}, ConfigRejected{}, SetupFinished{},
	}

	for _, sample := range types {
		rt := reflect.TypeOf(sample)
		for i := 0; i < rt.NumField(); i++ {
			f := rt.Field(i)
			if !f.IsExported() || f.Anonymous {
				continue
			}
			tag := f.Tag.Get("json")
			if tag == "" || tag == "-" {
				t.Fatalf("%s.%s missing json tag", rt.Name(), f.Name)
			}
			name := strings.Split(tag, ",")[0]
			if !snakeRe.MatchString(name) {
				t.Fatalf("%s.%s json tag %q is not snake_case", rt.Name(), f.Name, name)
			}
		}
	}
}

func TestActionJSONNames(t *testing.T) {
	a := Action{
		Type:     ActionTypeAddressReview,
		Review:   "rv_01ARZ3NDEKTSV4RRFFQ69G5FAV",
		Subtasks: []SubtaskID{"st_01ARZ3NDEKTSV4RRFFQ69G5FAV"},
	}
	b, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	if m["type"] != "address_review" || m["review_id"] == nil || m["subtask_ids"] == nil {
		t.Fatalf("unexpected Action JSON: %s", b)
	}
}

func TestHasCommitTable(t *testing.T) {
	cases := []struct {
		status SubtaskStatus
		rev    int
		want   bool
	}{
		{SubtaskStatusPlanned, 0, false},
		{SubtaskStatusDesigning, 0, false},
		{SubtaskStatusDesigning, 1, true},
		{SubtaskStatusReadyForReview, 1, true},
		{SubtaskStatusInReview, 1, true},
		{SubtaskStatusChangesRequested, 1, true},
		{SubtaskStatusApproved, 1, true},
		{SubtaskStatusApplied, 1, false},
		{SubtaskStatusDropped, 1, false},
	}
	for _, tc := range cases {
		if got := HasCommit(Subtask{Status: tc.status, Revision: tc.rev}); got != tc.want {
			t.Fatalf("HasCommit(%s, %d) = %v, want %v", tc.status, tc.rev, got, tc.want)
		}
	}
}

func TestIsBlockingTable(t *testing.T) {
	nit := TagNit
	mistake := TagMistake
	cases := []struct {
		name string
		th   Thread
		want bool
	}{
		{"open", Thread{Scope: ScopeHunk, Status: ThreadStatusOpen, Items: []ThreadItem{{Tag: &mistake}}}, true},
		{"reopened", Thread{Scope: ScopeSubtask, Status: ThreadStatusReopened}, true},
		{"needs_input", Thread{Scope: ScopeSubtask, Status: ThreadStatusNeedsInput}, true},
		{"wont_do", Thread{Scope: ScopeHunk, Status: ThreadStatusWontDo}, true},
		{"addressed", Thread{Scope: ScopeHunk, Status: ThreadStatusAddressed}, false},
		{"resolved", Thread{Scope: ScopeHunk, Status: ThreadStatusResolved}, false},
		{"outdated", Thread{Scope: ScopeHunk, Status: ThreadStatusOpen, Outdated: true}, false},
		{"future", Thread{Scope: ScopeFuture, Status: ThreadStatusOpen}, false},
		{"nit", Thread{Scope: ScopeHunk, Status: ThreadStatusWontDo, Items: []ThreadItem{{Tag: &nit}}}, false},
	}
	for _, tc := range cases {
		if got := IsBlocking(tc.th); got != tc.want {
			t.Fatalf("%s: IsBlocking = %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestCarryHunksPairsDuplicatesInOrder(t *testing.T) {
	prev := []Hunk{
		{ID: "h_1", File: "a.go", Fingerprint: "fp1", Why: "first", Status: HunkStatusApproved},
		{ID: "h_2", File: "a.go", Fingerprint: "fp1", Why: "second", Status: HunkStatusChangesRequested},
	}
	next := []Hunk{
		{ID: "h_3", File: "a.go", Fingerprint: "fp1", Status: HunkStatusProposed},
		{ID: "h_4", File: "a.go", Fingerprint: "fp1", Status: HunkStatusProposed},
		{ID: "h_5", File: "a.go", Fingerprint: "fp1", Status: HunkStatusProposed},
	}
	got := CarryHunks(prev, next)
	if got[0].Why != "first" || got[0].Status != HunkStatusApproved {
		t.Fatalf("got[0] = %+v", got[0])
	}
	if got[1].Why != "second" || got[1].Status != HunkStatusChangesRequested {
		t.Fatalf("got[1] = %+v", got[1])
	}
	if got[2].Why != "" || got[2].Status != HunkStatusProposed {
		t.Fatalf("got[2] = %+v", got[2])
	}
}

func TestCarryHunksSurvivesLineShift(t *testing.T) {
	prev := []Hunk{{ID: "h_1", File: "a.go", Fingerprint: "fp1", Old: LineRange{2, 1}, New: LineRange{2, 1}, Why: "shifted", Status: HunkStatusApproved}}
	next := []Hunk{{ID: "h_2", File: "a.go", Fingerprint: "fp1", Old: LineRange{20, 1}, New: LineRange{20, 1}, Status: HunkStatusProposed}}
	got := CarryHunks(prev, next)
	if got[0].Why != "shifted" || got[0].Status != HunkStatusApproved {
		t.Fatalf("got[0] = %+v", got[0])
	}
}

func TestOutcomeTable(t *testing.T) {
	st := SubtaskID("st_1")
	h1 := Hunk{ID: "h_1", Subtask: st, Status: HunkStatusProposed}
	nit := TagNit
	mistake := TagMistake

	cases := []struct {
		name string
		rv   Review
		cur  SubtaskStatus
		want SubtaskStatus
	}{
		{"planned unchanged", Review{Verdict: VerdictApprove}, SubtaskStatusPlanned, SubtaskStatusPlanned},
		{"approve", Review{Verdict: VerdictApprove}, SubtaskStatusReadyForReview, SubtaskStatusApproved},
		{"comment moves ready to in_review", Review{Verdict: VerdictComment}, SubtaskStatusReadyForReview, SubtaskStatusInReview},
		{"comment keeps changes_requested", Review{Verdict: VerdictComment}, SubtaskStatusChangesRequested, SubtaskStatusChangesRequested},
		{"comment with reject decision", Review{Verdict: VerdictComment, Decisions: []HunkDecision{{Hunk: "h_1", Verdict: HunkVerdictRequestChanges}}}, SubtaskStatusReadyForReview, SubtaskStatusChangesRequested},
		{"request_changes summary only", Review{Verdict: VerdictRequestChanges, Summary: "needs work"}, SubtaskStatusReadyForReview, SubtaskStatusChangesRequested},
		{"request_changes nit only with approved hunk", Review{Verdict: VerdictRequestChanges, Decisions: []HunkDecision{{Hunk: "h_1", Verdict: HunkVerdictApprove}}, Items: []Item{{Kind: ItemKindComment, Scope: ScopeHunk, Subtask: st, Tag: &nit}}}, SubtaskStatusReadyForReview, SubtaskStatusApproved},
		{"request_changes mistake item", Review{Verdict: VerdictRequestChanges, Decisions: []HunkDecision{{Hunk: "h_1", Verdict: HunkVerdictApprove}}, Items: []Item{{Kind: ItemKindComment, Scope: ScopeHunk, Subtask: st, Tag: &mistake}}}, SubtaskStatusReadyForReview, SubtaskStatusChangesRequested},
	}
	for _, tc := range cases {
		if got := ReviewOutcome(tc.rv, st, tc.cur, []Hunk{h1}); got != tc.want {
			t.Fatalf("%s: got %s, want %s", tc.name, got, tc.want)
		}
	}
}

func TestEventTypesKnown(t *testing.T) {
	all := []EventType{
		EventSessionCreated, EventSessionStatusChanged, EventSessionArchived, EventSessionBaseMoved, EventSessionPruned,
		EventProjectRegistered, EventProjectPathUpdated, EventResearchSet, EventTierSet, EventSubtaskUpserted,
		EventSubtaskDeleted, EventPlanReviewRequested, EventPlanReviewPosted, EventPlanSubmitted, EventSubtaskBegun,
		EventSubtaskRevisionCreated, EventHunksDerived, EventHunksAnnotated, EventHunkWaived, EventSubtaskReady,
		EventRestackCompleted, EventRestackConflict, EventCheckStarted, EventCheckFinished, EventReviewSubmitted,
		EventHunkReviewed, EventThreadOpened, EventThreadReplied, EventThreadResolved, EventThreadReopened,
		EventThreadRemapped, EventSuggestionApplied, EventSuggestionRejected, EventHumanEditRecorded, EventStaleMarked,
		EventStaleCleared, EventStaleClearedByHuman, EventDirectiveAdded, EventDirectiveWithdrawn, EventRuleApplied,
		EventRuleRejected, EventRuleReverted, EventRuleUnreportedChange, EventApplyStarted, EventApplyCompleted,
		EventApplyAborted, EventAgentTurnStarted, EventAgentTurnEnded, EventAgentErrored, EventConfigProposed,
		EventConfigApproved, EventConfigRejected, EventSetupFinished,
	}
	if len(all) != 53 {
		t.Fatalf("expected 53 types, got %d", len(all))
	}
	seen := map[EventType]bool{}
	for _, et := range all {
		if seen[et] {
			t.Fatalf("duplicate event type %q", et)
		}
		seen[et] = true
		if !et.Known() {
			t.Fatalf("event type %q not Known()", et)
		}
	}
	if EventType("typo.event").Known() {
		t.Fatal("typo event should not be Known()")
	}
}

func TestProjectScopedRule(t *testing.T) {
	projectScoped := []EventType{
		EventProjectRegistered, EventProjectPathUpdated, EventSessionPruned,
		EventConfigProposed, EventConfigApproved, EventConfigRejected,
		EventRuleApplied, EventRuleRejected, EventRuleReverted, EventRuleUnreportedChange,
	}
	for _, et := range projectScoped {
		if !et.ProjectScoped() {
			t.Fatalf("%s should be ProjectScoped()", et)
		}
	}
	if EventSessionCreated.ProjectScoped() || EventSubtaskReady.ProjectScoped() {
		t.Fatal("session event should not be ProjectScoped()")
	}
}

func TestEventTags(t *testing.T) {
	mistake := TagMistake
	pref := TagPreference
	cat := CategoryTesting

	rvPayload, _ := json.Marshal(ReviewSubmitted{Review: Review{
		Items: []Item{
			{Kind: ItemKindComment, Tag: &mistake, Category: &cat},
			{Kind: ItemKindSuggestion, Tag: &pref},
			{Kind: ItemKindEdit, Tag: &mistake}, // skipped
		},
	}})
	ev := Event{Actor: ActorHuman, Type: EventReviewSubmitted, Payload: rvPayload}
	tags := EventTags(ev)
	if len(tags) != 2 || tags[0].Tag != TagMistake || *tags[0].Category != CategoryTesting || tags[1].Tag != TagPreference {
		t.Fatalf("unexpected tags: %+v", tags)
	}

	evAgent := Event{Actor: ActorAgent, Type: EventReviewSubmitted, Payload: rvPayload}
	if got := EventTags(evAgent); len(got) != 0 {
		t.Fatalf("agent event must return no tags, got %+v", got)
	}

	hePayload, _ := json.Marshal(HumanEditRecorded{Tag: &mistake, Category: &cat})
	evEdit := Event{Actor: ActorHuman, Type: EventHumanEditRecorded, Payload: hePayload}
	if got := EventTags(evEdit); len(got) != 1 || got[0].Tag != TagMistake {
		t.Fatalf("unexpected edit tags: %+v", got)
	}
}

func TestEmbeddedPayloadMatchesEntity(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Millisecond)
	d := Directive{ID: "dr_1", Text: "always test", SourceItem: "it_1", CreatedAt: now}
	b1, _ := json.Marshal(d)
	b2, _ := json.Marshal(DirectiveAdded{Directive: d})
	if string(b1) != string(b2) {
		t.Fatalf("embedded mismatch:\n%s\nvs\n%s", b1, b2)
	}
}

func TestPayloadRoundTripAndUnknownFieldsIgnored(t *testing.T) {
	raw := []byte(`{"id":"dr_1","text":"hi","source_item":"it_1","created_at":"2026-01-01T00:00:00Z","withdrawn":false,"extra_future_field":123}`)
	var da DirectiveAdded
	if err := json.Unmarshal(raw, &da); err != nil {
		t.Fatal(err)
	}
	if da.ID != "dr_1" || da.Text != "hi" {
		t.Fatalf("unexpected unmarshal: %+v", da)
	}
}
