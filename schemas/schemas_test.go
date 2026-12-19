package schemas_test

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"strconv"
	"strings"
	"testing"

	"stile/internal/core"
	"stile/schemas"
)

var agentTools = []string{
	"annotate_hunks", "apply_rule_change", "ask", "begin_revision", "begin_subtask",
	"commit_subtask", "delete_subtask", "get_check_results", "get_review", "get_status",
	"post_plan_review", "propose_config", "query_events", "reply_thread", "request_plan_review",
	"set_research_brief", "set_tier", "submit_for_review", "upsert_subtask",
}

func TestAgentToolFilesMatchList(t *testing.T) {
	inFiles, err := fs.Glob(schemas.FS, "agent/*.in.json")
	if err != nil {
		t.Fatal(err)
	}
	outFiles, err := fs.Glob(schemas.FS, "agent/*.out.json")
	if err != nil {
		t.Fatal(err)
	}
	inNames := trimNames(inFiles, ".in.json")
	outNames := trimNames(outFiles, ".out.json")
	if missing := setDiff(inNames, agentTools); len(missing) > 0 {
		t.Errorf("embedded tools missing from agentTools: %v", missing)
	}
	if extra := setDiff(agentTools, inNames); len(extra) > 0 {
		t.Errorf("agentTools entries with no agent/<name>.in.json: %v", extra)
	}
	if orphan := setDiff(outNames, inNames); len(orphan) > 0 {
		t.Errorf("agent output schemas with no input schema: %v", orphan)
	}
	for _, name := range agentTools {
		if _, err := fs.Stat(schemas.FS, "agent/"+name+".out.json"); err != nil {
			t.Errorf("%s: missing output schema: %v", name, err)
		}
	}
}

func TestAgentToolsBundle(t *testing.T) {
	for _, name := range agentTools {
		in, out, err := schemas.AgentTool(name)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		checkBundled(t, name+".in", in)
		checkBundled(t, name+".out", out)
	}
	if _, _, err := schemas.AgentTool("no_such_tool"); err == nil {
		t.Error("AgentTool(unknown name) returned no error")
	}
}

// checkBundled verifies that a bundled schema is valid JSON, has no non-local $ref,
// no goJSONSchema key, and that every #/$defs/X it references exists in its root $defs.
func checkBundled(t *testing.T, label string, raw json.RawMessage) {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Errorf("%s: invalid JSON: %v", label, err)
		return
	}
	defs, _ := doc["$defs"].(map[string]any)
	visit(doc, func(key string, val any) {
		if key == "goJSONSchema" {
			t.Errorf("%s: goJSONSchema key present", label)
		}
		if key != "$ref" {
			return
		}
		ref, _ := val.(string)
		if !strings.HasPrefix(ref, "#/") {
			t.Errorf("%s: non-local $ref %q", label, ref)
			return
		}
		if name, ok := strings.CutPrefix(ref, "#/$defs/"); ok {
			if _, found := defs[name]; !found {
				t.Errorf("%s: $ref %q has no root $defs entry", label, ref)
			}
		}
	})
}

// visit calls fn for every key/value pair under v.
func visit(v any, fn func(key string, val any)) {
	switch t := v.(type) {
	case map[string]any:
		for key, child := range t {
			fn(key, child)
			visit(child, fn)
		}
	case []any:
		for _, child := range t {
			visit(child, fn)
		}
	}
}

// coreEnums maps each enum $def in common.schema.json to the values of its core constants.
var coreEnums = map[string][]string{
	"Actor":         {string(core.ActorAgent), string(core.ActorHuman), string(core.ActorStile)},
	"Tier":          {string(core.TierTrivial), string(core.TierStandard), string(core.TierHeavy)},
	"SessionStatus": {string(core.SessionStatusResearching), string(core.SessionStatusPlanning), string(core.SessionStatusPlanReview), string(core.SessionStatusImplementing), string(core.SessionStatusAwaitingReview), string(core.SessionStatusAgentWorking), string(core.SessionStatusErrored), string(core.SessionStatusDone), string(core.SessionStatusArchived)},
	"SubtaskStatus": {string(core.SubtaskStatusPlanned), string(core.SubtaskStatusDesigning), string(core.SubtaskStatusReadyForReview), string(core.SubtaskStatusInReview), string(core.SubtaskStatusApproved), string(core.SubtaskStatusChangesRequested), string(core.SubtaskStatusApplied), string(core.SubtaskStatusStale), string(core.SubtaskStatusDropped)},
	"HunkStatus":    {string(core.HunkStatusProposed), string(core.HunkStatusApproved), string(core.HunkStatusChangesRequested), string(core.HunkStatusSuperseded), string(core.HunkStatusApplied)},
	"ThreadStatus":  {string(core.ThreadStatusOpen), string(core.ThreadStatusAddressed), string(core.ThreadStatusWontDo), string(core.ThreadStatusNeedsInput), string(core.ThreadStatusResolved), string(core.ThreadStatusReopened)},
	"Scope":         {string(core.ScopeHunk), string(core.ScopeSubtask), string(core.ScopeFuture)},
	"Tag":           {string(core.TagMistake), string(core.TagPreference), string(core.TagNit)},
	"Category":      {string(core.CategoryNaming), string(core.CategoryErrorHandling), string(core.CategoryStructure), string(core.CategoryScopeCreep), string(core.CategoryTesting), string(core.CategoryPerformance), string(core.CategorySecurity), string(core.CategoryAPIDesign), string(core.CategoryStyle), string(core.CategoryOther)},
	"Verdict":       {string(core.VerdictApprove), string(core.VerdictRequestChanges), string(core.VerdictComment)},
	"HunkVerdict":   {string(core.HunkVerdictApprove), string(core.HunkVerdictRequestChanges)},
	"ItemKind":      {string(core.ItemKindComment), string(core.ItemKindSuggestion), string(core.ItemKindEdit)},
	"HunkKind":      {string(core.HunkKindText), string(core.HunkKindBinary), string(core.HunkKindRename), string(core.HunkKindMode), string(core.HunkKindSubmodule)},
	"StaleCause":    {string(core.StaleCauseRestackConflict), string(core.StaleCauseUpstreamRevision), string(core.StaleCauseFileOverlap), string(core.StaleCauseBaseMoved), string(core.StaleCausePlanEdit)},
	"StaleKind":     {string(core.StaleKindMechanical), string(core.StaleKindHeuristic)},
	"Side":          {string(core.SideOld), string(core.SideNew)},
	"CheckStatus":   {string(core.CheckStatusRunning), string(core.CheckStatusPassed), string(core.CheckStatusFailed), string(core.CheckStatusTimedOut), string(core.CheckStatusSkipped), string(core.CheckStatusUnverified)},
	"ActionType":    {string(core.ActionTypeFixSetup), string(core.ActionTypeAddressReview), string(core.ActionTypeReplan), string(core.ActionTypeReviseStale), string(core.ActionTypeResearch), string(core.ActionTypePlan), string(core.ActionTypeReviewPlan), string(core.ActionTypeDesignNext), string(core.ActionTypeAwaitHuman)},
	"LockHolder":    {string(core.LockHolderAgent), string(core.LockHolderHuman), string(core.LockHolderStile)},
	"Trigger":       {string(core.TriggerSessionCreated), string(core.TriggerReviewSubmitted), string(core.TriggerPlanSubmitted), string(core.TriggerThreadAnswered), string(core.TriggerNudge), string(core.TriggerResume)},
	"SetupTrigger":  {string(core.SetupTriggerSessionCreated), string(core.SetupTriggerSetupRetrigger), string(core.SetupTriggerConfigApproved), string(core.SetupTriggerSetupManual)},
	"BaseMoveCause": {string(core.BaseMoveCauseApply), string(core.BaseMoveCauseRebase)},
	"SSEType":       {string(core.SSESessionUpdated), string(core.SSESubtaskUpdated), string(core.SSEHunksUpdated), string(core.SSEThreadUpdated), string(core.SSECheckProgress), string(core.SSEAgentStatus), string(core.SSEStaleChanged), string(core.SSERuleChanged), string(core.SSELockChanged), string(core.SSEConfigChanged), string(core.SSEWorktreeChanged), string(core.SSEDraftUpdated), string(core.SSEResync), string(core.SSEProjectUpdated)},
}

func TestSchemaEnumsMatchCore(t *testing.T) {
	enums := schemaEnums(t)
	for name, want := range coreEnums {
		got, ok := enums[name]
		if !ok {
			t.Errorf("%s: core enum has no enum $def in common.schema.json", name)
			continue
		}
		missing := setDiff(want, got)
		extra := setDiff(got, want)
		if len(missing) > 0 || len(extra) > 0 {
			t.Errorf("%s: core values missing from schema %v; schema values missing from core %v", name, missing, extra)
		}
	}
	for name := range enums {
		if _, ok := coreEnums[name]; !ok {
			t.Errorf("%s: enum in common.schema.json has no core type in this test", name)
		}
	}
}

// TestSchemaEnumsCoverEveryCoreConstant checks, from the source of internal/core/types.go, that every
// string constant declared with an enum type name is a schema enum value and vice versa. Constants
// declared without an explicit type (iota-style or inferred) are skipped.
func TestSchemaEnumsCoverEveryCoreConstant(t *testing.T) {
	enums := schemaEnums(t)
	consts := coreStringConsts(t)
	for name, want := range enums {
		got := consts[name]
		if missing := setDiff(want, got); len(missing) > 0 {
			t.Errorf("%s: schema values with no core constant: %v", name, missing)
		}
		if extra := setDiff(got, want); len(extra) > 0 {
			t.Errorf("%s: core constants with no schema enum value: %v", name, extra)
		}
	}
}

// schemaEnums returns the enum values of every enum $def in common.schema.json, keyed by $def name.
func schemaEnums(t *testing.T) map[string][]string {
	t.Helper()
	raw, err := fs.ReadFile(schemas.FS, "common.schema.json")
	if err != nil {
		t.Fatal(err)
	}
	var common struct {
		Defs map[string]struct {
			Enum []string `json:"enum"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &common); err != nil {
		t.Fatal(err)
	}
	enums := map[string][]string{}
	for name, def := range common.Defs {
		if def.Enum != nil {
			enums[name] = def.Enum
		}
	}
	return enums
}

// coreStringConsts returns, keyed by declared type name, the values of the typed string-literal
// constants in internal/core/types.go.
func coreStringConsts(t *testing.T) map[string][]string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "../internal/core/types.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	consts := map[string][]string{}
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		for _, spec := range gen.Specs {
			vs := spec.(*ast.ValueSpec)
			typ, ok := vs.Type.(*ast.Ident)
			if !ok {
				continue
			}
			for _, value := range vs.Values {
				lit, ok := value.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					continue
				}
				s, err := strconv.Unquote(lit.Value)
				if err != nil {
					t.Fatal(err)
				}
				consts[typ.Name] = append(consts[typ.Name], s)
			}
		}
	}
	return consts
}

// trimNames strips the "agent/" directory and the suffix from each embedded file path.
func trimNames(files []string, suffix string) []string {
	names := make([]string, 0, len(files))
	for _, f := range files {
		names = append(names, strings.TrimSuffix(strings.TrimPrefix(f, "agent/"), suffix))
	}
	return names
}

// setDiff returns the values of a that are not in b.
func setDiff(a, b []string) []string {
	inB := make(map[string]bool, len(b))
	for _, v := range b {
		inB[v] = true
	}
	var out []string
	for _, v := range a {
		if !inB[v] {
			out = append(out, v)
		}
	}
	return out
}
