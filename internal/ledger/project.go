package ledger

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"stile/internal/core"
)

// errUnhandled is returned for an event type the projector has no case for. Known types that are
// deliberately index-free have an explicit no-op case instead.
var errUnhandled = errors.New("no projector case for event type")

// label is one row of event_labels.
type label struct{ Tag, Category string }

// labelsOf returns the labels of ev (core.EventTags), with an empty category when there is none.
func labelsOf(ev core.Event) []label {
	refs := core.EventTags(ev)
	out := make([]label, 0, len(refs))
	for _, r := range refs {
		l := label{Tag: string(r.Tag)}
		if r.Category != nil {
			l.Category = string(*r.Category)
		}
		out = append(out, l)
	}
	return out
}

// project applies one event to the index. It is the only code that writes projection rows.
// It must be called inside a savepoint: a returned error rolls the event's rows back.
func project(tx *sql.Tx, ev core.Event) error {
	switch ev.Type {
	case core.EventProjectRegistered:
		return projectRegistered(tx, ev)
	case core.EventProjectPathUpdated:
		return projectPathUpdated(tx, ev)
	case core.EventSessionCreated:
		return projectSessionCreated(tx, ev)
	case core.EventSessionStatusChanged:
		return projectSessionStatusChanged(tx, ev)
	case core.EventSessionArchived:
		return projectSessionArchived(tx, ev)
	case core.EventResearchSet:
		return projectResearchSet(tx, ev)
	case core.EventTierSet:
		return projectTierSet(tx, ev)
	case core.EventSubtaskUpserted:
		return projectSubtaskUpserted(tx, ev)
	case core.EventSubtaskDeleted:
		return projectSubtaskDeleted(tx, ev)
	case core.EventPlanReviewPosted:
		return projectPlanReviewPosted(tx, ev)
	case core.EventPlanSubmitted:
		return projectPlanSubmitted(tx, ev)
	case core.EventSubtaskBegun:
		return projectSubtaskBegun(tx, ev)
	case core.EventSubtaskRevisionCreated:
		return projectRevisionCreated(tx, ev)
	case core.EventHunksDerived:
		return projectHunksDerived(tx, ev)
	case core.EventHunksAnnotated:
		return projectHunksAnnotated(tx, ev)
	case core.EventHunkWaived:
		return projectHunkWaived(tx, ev)
	case core.EventSubtaskReady:
		return projectSubtaskReady(tx, ev)
	case core.EventRestackCompleted:
		return projectRestackCompleted(tx, ev)
	case core.EventCheckStarted:
		return projectCheckStarted(tx, ev)
	case core.EventCheckFinished:
		return projectCheckFinished(tx, ev)
	case core.EventReviewSubmitted:
		return projectReviewSubmitted(tx, ev)
	case core.EventHunkReviewed:
		return projectHunkReviewed(tx, ev)
	case core.EventThreadOpened:
		return projectThreadOpened(tx, ev)
	case core.EventThreadReplied:
		return projectThreadReplied(tx, ev)
	case core.EventThreadResolved:
		return projectThreadState(tx, ev, "resolved")
	case core.EventThreadReopened:
		return projectThreadState(tx, ev, "reopened")
	case core.EventThreadRemapped:
		return projectThreadRemapped(tx, ev)
	case core.EventSuggestionApplied:
		return projectSuggestionApplied(tx, ev)
	case core.EventSuggestionRejected:
		return projectSuggestionRejected(tx, ev)
	case core.EventHumanEditRecorded:
		return projectHumanEdit(tx, ev)
	case core.EventStaleMarked:
		return projectStaleMarked(tx, ev)
	case core.EventStaleCleared, core.EventStaleClearedByHuman:
		return projectStaleCleared(tx, ev)
	case core.EventDirectiveAdded:
		return projectDirectiveAdded(tx, ev)
	case core.EventDirectiveWithdrawn:
		return projectDirectiveWithdrawn(tx, ev)
	case core.EventRuleApplied:
		return projectRuleApplied(tx, ev)
	case core.EventRuleReverted:
		return projectRuleReverted(tx, ev)
	case core.EventApplyStarted:
		return projectApplyStarted(tx, ev)
	case core.EventApplyCompleted:
		return projectApplyCompleted(tx, ev)
	case core.EventApplyAborted:
		return projectApplyAborted(tx, ev)
	case core.EventAgentTurnStarted:
		return projectTurnStarted(tx, ev)
	case core.EventAgentTurnEnded:
		return projectTurnEnded(tx, ev)
	case core.EventAgentErrored:
		return projectTurnErrored(tx, ev)
	case core.EventConfigProposed:
		return projectConfigProposed(tx, ev)
	case core.EventConfigApproved:
		return projectConfigApproved(tx, ev)
	case core.EventConfigRejected:
		return projectConfigRejected(tx, ev)
	case core.EventSetupFinished:
		return projectSetupFinished(tx, ev)
	case core.EventSessionBaseMoved, core.EventSessionPruned, core.EventPlanReviewRequested,
		core.EventRestackConflict, core.EventRuleRejected, core.EventRuleUnreportedChange:
		return nil // log-only: read with Events, or removed by DeleteSession
	default:
		return fmt.Errorf("%w: %s", errUnhandled, ev.Type)
	}
}

// ---- shared helpers ----

// setStatus applies a stored-status transition to subtask id. core.NextStatus decides the target.
func setStatus(tx querier, id string, t core.Transition) error {
	cur, err := subtaskStatus(tx, id)
	if err != nil {
		return err
	}
	next, ok := core.NextStatus(cur, t)
	if !ok {
		return fmt.Errorf("subtask %s: transition %s is not allowed from %s", id, t, cur)
	}
	_, err = tx.Exec("UPDATE subtasks SET status = ? WHERE id = ?", string(next), id)
	return err
}

// reviewable reports whether a subtask in status s can take a review verdict of approve.
func reviewable(s core.SubtaskStatus) bool {
	switch s {
	case core.SubtaskStatusReadyForReview, core.SubtaskStatusInReview,
		core.SubtaskStatusChangesRequested, core.SubtaskStatusApproved:
		return true
	}
	return false
}

// anchorArgs returns the eight anchor columns; all NULL when a is nil.
func anchorArgs(a *core.Anchor) ([]any, error) {
	if a == nil {
		return []any{nil, nil, nil, nil, nil, nil, nil, nil}, nil
	}
	var text any
	if a.Text != nil {
		t, err := jsonText(a.Text)
		if err != nil {
			return nil, err
		}
		text = t
	}
	return []any{string(a.Subtask), a.Revision, string(a.Hunk), a.File, string(a.Side), a.Range.Start, a.Range.Count, text}, nil
}

func tagArg(t *core.Tag) any {
	if t == nil {
		return nil
	}
	return string(*t)
}

func categoryArg(c *core.Category) any {
	if c == nil {
		return nil
	}
	return string(*c)
}

// hunkArgs returns the hunks columns in the order of hunkUpsert.
func hunkArgs(sid, subtask string, rev, ord int, h core.Hunk) []any {
	return []any{string(h.ID), sid, subtask, rev, ord, h.File, h.OldPath, string(h.Kind),
		h.Old.Start, h.Old.Count, h.New.Start, h.New.Count, h.Fingerprint, b2i(h.Oversized),
		h.Why, h.AltRejected, h.BreaksIf, h.WaivedReason, string(h.Status)}
}

const hunkUpsert = `INSERT INTO hunks(id, session_id, subtask_id, revision_n, ord, file, old_path, kind,
	old_start, old_count, new_start, new_count, fingerprint, oversized, why, alt_rejected, breaks_if, waived_reason, status)
	VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
	ON CONFLICT(id) DO UPDATE SET session_id=excluded.session_id, subtask_id=excluded.subtask_id,
	revision_n=excluded.revision_n, ord=excluded.ord, file=excluded.file, old_path=excluded.old_path,
	kind=excluded.kind, old_start=excluded.old_start, old_count=excluded.old_count,
	new_start=excluded.new_start, new_count=excluded.new_count, fingerprint=excluded.fingerprint,
	oversized=excluded.oversized, why=excluded.why, alt_rejected=excluded.alt_rejected,
	breaks_if=excluded.breaks_if, waived_reason=excluded.waived_reason, status=excluded.status`

// recomputeBlocking sets threads.blocking from core.IsBlocking over the thread's stored state.
func recomputeBlocking(tx *sql.Tx, id string) error {
	ths, err := threadsWhere(tx, "id = ?", id)
	if err != nil {
		return err
	}
	if len(ths) != 1 {
		return fmt.Errorf("thread %s not found", id)
	}
	_, err = tx.Exec("UPDATE threads SET blocking = ? WHERE id = ?", b2i(core.IsBlocking(ths[0])), id)
	return err
}

// ---- project and session ----

func projectRegistered(tx *sql.Tx, ev core.Event) error {
	var p core.ProjectRegistered
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO projects(id, path, name, created_at) VALUES(?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET path=excluded.path, name=excluded.name`,
		string(p.ID), p.Path, p.Name, tsText(ev.TS))
	return err
}

func projectPathUpdated(tx *sql.Tx, ev core.Event) error {
	var p core.ProjectPathUpdated
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE projects SET path = ? WHERE id = ?", p.New, string(ev.Project)); err != nil {
		return err
	}
	for sid, dir := range p.AdminDirs {
		if _, err := tx.Exec("UPDATE sessions SET admin_dir = ? WHERE id = ?", dir, string(sid)); err != nil {
			return err
		}
	}
	return nil
}

func projectSessionCreated(tx *sql.Tx, ev core.Event) error {
	var p core.SessionCreated
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	s := p.Session
	_, err := tx.Exec(`INSERT INTO sessions(id, project_id, objective, tier, status, branch, base_branch, worktree_dir,
		admin_dir, base_commit, skill_version, adapter, created_at, archived_at, refs_keep_until)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,NULL)
		ON CONFLICT(id) DO UPDATE SET project_id=excluded.project_id, objective=excluded.objective,
		tier=excluded.tier, status=excluded.status, branch=excluded.branch, base_branch=excluded.base_branch,
		worktree_dir=excluded.worktree_dir, admin_dir=excluded.admin_dir, base_commit=excluded.base_commit,
		skill_version=excluded.skill_version, adapter=excluded.adapter, created_at=excluded.created_at,
		archived_at=excluded.archived_at`,
		string(s.ID), string(s.ProjectID), s.Objective, string(s.Tier), string(s.Status), s.Branch, s.BaseBranch,
		s.WorktreeDir, s.AdminDir, string(s.BaseCommit), s.SkillVersion, s.Adapter, tsText(ev.TS), nullTS(s.ArchivedAt))
	return err
}

func projectSessionStatusChanged(tx *sql.Tx, ev core.Event) error {
	var p core.SessionStatusChanged
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	_, err := tx.Exec("UPDATE sessions SET status = ? WHERE id = ?", string(p.To), string(ev.Session))
	return err
}

func projectSessionArchived(tx *sql.Tx, ev core.Event) error {
	var p core.SessionArchived
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	_, err := tx.Exec("UPDATE sessions SET status = 'archived', archived_at = ?, refs_keep_until = ? WHERE id = ?",
		tsText(ev.TS), tsText(p.KeepRefsUntil), string(ev.Session))
	return err
}

func projectResearchSet(tx *sql.Tx, ev core.Event) error {
	var p core.ResearchSet
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	sid := string(ev.Session)
	if _, err := tx.Exec(`INSERT INTO session_research(session_id, markdown) VALUES(?,?)
		ON CONFLICT(session_id) DO UPDATE SET markdown=excluded.markdown`, sid, p.Markdown); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM research_rules WHERE session_id = ?", sid); err != nil {
		return err
	}
	for i, r := range p.Rules {
		if _, err := tx.Exec(`INSERT INTO research_rules(session_id, ord, text, source, confidence, applies_to, precedent)
			VALUES(?,?,?,?,?,?,?)`, sid, i, r.Text, r.Source, r.Confidence, r.AppliesTo, r.Precedent); err != nil {
			return err
		}
	}
	return nil
}

func projectTierSet(tx *sql.Tx, ev core.Event) error {
	var p core.TierSet
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	_, err := tx.Exec("UPDATE sessions SET tier = ? WHERE id = ?", string(p.Tier), string(ev.Session))
	return err
}

// ---- subtasks and plan ----

func projectSubtaskUpserted(tx *sql.Tx, ev core.Event) error {
	var p core.SubtaskUpserted
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	st := p.Subtask
	var parent any
	if st.Parent != nil {
		parent = string(*st.Parent)
	}
	files, err := jsonText(st.FilesHint)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO subtasks(id, session_id, parent_id, ord, title, objective_clause, files_hint, status, revision)
		VALUES(?,?,?,?,?,?,?,'planned',0)
		ON CONFLICT(id) DO UPDATE SET parent_id=excluded.parent_id, ord=excluded.ord, title=excluded.title,
		objective_clause=excluded.objective_clause, files_hint=excluded.files_hint`,
		string(st.ID), string(ev.Session), parent, st.Order, st.Title, st.ObjectiveClause, files); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM subtask_deps WHERE subtask_id = ?", string(st.ID)); err != nil {
		return err
	}
	for i, d := range st.DependsOn {
		if _, err := tx.Exec("INSERT OR IGNORE INTO subtask_deps(session_id, subtask_id, depends_on, ord) VALUES(?,?,?,?)",
			string(ev.Session), string(st.ID), string(d), i); err != nil {
			return err
		}
	}
	return nil
}

func projectSubtaskDeleted(tx *sql.Tx, ev core.Event) error {
	var p core.SubtaskDeleted
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	id := string(p.ID)
	if !p.Hard {
		if err := setStatus(tx, id, core.TxDrop); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM stale_marks WHERE subtask_id = ?", id)
		return err
	}
	cur, err := subtaskStatus(tx, id)
	if err != nil {
		return err
	}
	if _, ok := core.NextStatus(cur, core.TxHardDelete); !ok {
		return fmt.Errorf("subtask %s cannot be hard-deleted from %s", id, cur)
	}
	stmts := []struct {
		q    string
		args []any
	}{
		{"DELETE FROM subtask_deps WHERE subtask_id = ? OR depends_on = ?", []any{id, id}},
		{"DELETE FROM stale_marks WHERE subtask_id = ?", []any{id}},
		{"UPDATE threads SET status = 'resolved', blocking = 0 WHERE subtask_id = ? AND status IN ('open','reopened','addressed','wont_do','needs_input')", []any{id}},
		{"DELETE FROM subtasks WHERE id = ?", []any{id}},
	}
	for _, s := range stmts {
		if _, err := tx.Exec(s.q, s.args...); err != nil {
			return err
		}
	}
	return nil
}

func projectPlanReviewPosted(tx *sql.Tx, ev core.Event) error {
	var p core.PlanReviewPosted
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	sid := string(ev.Session)
	if _, err := tx.Exec(`INSERT INTO plan_reviews(session_id, smaller_alternative) VALUES(?,?)
		ON CONFLICT(session_id) DO UPDATE SET smaller_alternative=excluded.smaller_alternative`,
		sid, p.SmallerAlternative); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM plan_findings WHERE session_id = ?", sid); err != nil {
		return err
	}
	for i, f := range p.Findings {
		if _, err := tx.Exec(`INSERT INTO plan_findings(session_id, ord, type, subtask_id, severity, text) VALUES(?,?,?,?,?,?)`,
			sid, i, f.Type, string(f.Subtask), f.Severity, f.Text); err != nil {
			return err
		}
	}
	return nil
}

func projectPlanSubmitted(tx *sql.Tx, ev core.Event) error {
	var p core.PlanSubmitted
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	_, err := tx.Exec("INSERT INTO plan_submissions(event_id, session_id, note, ts) VALUES(?,?,?,?)",
		ev.ID, string(ev.Session), p.Note, tsText(ev.TS))
	return err
}

func projectSubtaskBegun(tx *sql.Tx, ev core.Event) error {
	if ev.Actor != core.ActorAgent {
		return nil // a human opening a subtask for edit changes no status
	}
	var p core.SubtaskBegun
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	t := core.TxBegin
	if p.Revising {
		t = core.TxBeginRevision
	}
	return setStatus(tx, string(p.Subtask.ID), t)
}

// ---- revisions, hunks and restack ----

func projectRevisionCreated(tx *sql.Tx, ev core.Event) error {
	var p core.SubtaskRevisionCreated
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	r := p.Revision
	sub := string(r.Subtask)
	if _, err := tx.Exec(`INSERT INTO revisions(id, session_id, subtask_id, n, commit_sha, parent_sha, actor, message, created_at,
		step_gap, hunk_gap, max_lines) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(subtask_id, n) DO UPDATE SET commit_sha=excluded.commit_sha, parent_sha=excluded.parent_sha,
		actor=excluded.actor, message=excluded.message, step_gap=excluded.step_gap, hunk_gap=excluded.hunk_gap,
		max_lines=excluded.max_lines`,
		string(r.ID), string(ev.Session), sub, r.N, string(r.Commit), string(r.Parent), string(r.Actor), r.Message,
		tsText(ev.TS), r.Grouping.StepGap, r.Grouping.HunkGap, r.Grouping.MaxLines); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE subtasks SET revision = ? WHERE id = ?", r.N, sub); err != nil {
		return err
	}
	if ev.Actor == core.ActorHuman {
		return setStatus(tx, sub, core.TxHumanRevision)
	}
	return nil
}

func projectHunksDerived(tx *sql.Tx, ev core.Event) error {
	var p core.HunksDerived
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	sub, sid, n := string(p.Subtask), string(ev.Session), p.Revision

	// prev: the rows of the highest revision of this subtask below n, whatever their status.
	var prevN sql.NullInt64
	if err := tx.QueryRow("SELECT MAX(n) FROM revisions WHERE subtask_id = ? AND n < ?", sub, n).Scan(&prevN); err != nil {
		return err
	}
	var prev []core.Hunk
	if prevN.Valid {
		var err error
		prev, err = hunksAt(tx, sub, int(prevN.Int64))
		if err != nil {
			return err
		}
	}

	next := make([]core.Hunk, len(p.Hunks))
	copy(next, p.Hunks)
	for i := range next {
		next[i].Subtask, next[i].Revision = p.Subtask, n
	}
	next = core.CarryHunks(prev, next)
	for i, h := range next {
		if _, err := tx.Exec(hunkUpsert, hunkArgs(sid, sub, n, i, h)...); err != nil {
			return err
		}
	}

	_, err := tx.Exec(`UPDATE hunks SET status = 'superseded' WHERE subtask_id = ? AND revision_n < ?
		AND status IN ('proposed','approved','changes_requested')`, sub, n)
	return err
}

func projectHunksAnnotated(tx *sql.Tx, ev core.Event) error {
	var p core.HunksAnnotated
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	for _, a := range p.Annotations {
		if _, err := tx.Exec(`UPDATE hunks SET why = ?, alt_rejected = ?, breaks_if = ?
			WHERE id = ? AND subtask_id = ? AND revision_n = ?`,
			a.Why, a.AltRejected, a.BreaksIf, string(a.Hunk), string(p.Subtask), p.Revision); err != nil {
			return err
		}
	}
	return nil
}

func projectHunkWaived(tx *sql.Tx, ev core.Event) error {
	var p core.HunkWaived
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	_, err := tx.Exec("UPDATE hunks SET waived_reason = ? WHERE id = ?", p.Reason, string(p.Hunk))
	return err
}

func projectSubtaskReady(tx *sql.Tx, ev core.Event) error {
	var p core.SubtaskReady
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	return setStatus(tx, string(p.Subtask.ID), core.TxReady)
}

func projectRestackCompleted(tx *sql.Tx, ev core.Event) error {
	var p core.RestackCompleted
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	for _, r := range p.Revisions {
		sub := string(r.Subtask)
		cur, err := subtaskStatus(tx, sub)
		if err != nil {
			return err
		}
		if cur != core.SubtaskStatusApproved {
			continue
		}
		newSet, err := fingerprintSet(tx, sub, r.N)
		if err != nil {
			return err
		}
		oldSet, err := fingerprintSet(tx, sub, r.N-1)
		if err != nil {
			return err
		}
		if !sameSet(newSet, oldSet) {
			if err := setStatus(tx, sub, core.TxRestacked); err != nil {
				return err
			}
		}
	}
	return nil
}

// fingerprintSet returns the sorted (file, fingerprint) pairs of one revision, one entry per hunk.
func fingerprintSet(tx querier, sub string, n int) ([]string, error) {
	rows, err := tx.Query("SELECT file, fingerprint FROM hunks WHERE subtask_id = ? AND revision_n = ?", sub, n)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var file, fp string
		if err := rows.Scan(&file, &fp); err != nil {
			return nil, err
		}
		out = append(out, file+"\x00"+fp)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}

func sameSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// ---- checks ----

func projectCheckStarted(tx *sql.Tx, ev core.Event) error {
	var p core.CheckStarted
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO check_runs(run_id, session_id, subtask_id, revision_n, name, status, started_seq)
		VALUES(?,?,?,?,?,'running',?)
		ON CONFLICT(run_id) DO UPDATE SET status='running', started_seq=excluded.started_seq`,
		string(p.Run), string(ev.Session), string(p.Subtask), p.Revision, p.Name, ev.Seq)
	return err
}

func projectCheckFinished(tx *sql.Tx, ev core.Event) error {
	var p core.CheckFinished
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	r := p.Record
	_, err := tx.Exec(`INSERT INTO check_runs(run_id, session_id, subtask_id, revision_n, name, status, required, exit_code,
		duration_ms, log_tail, config_hash, started_seq, finished_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(run_id) DO UPDATE SET subtask_id=excluded.subtask_id, revision_n=excluded.revision_n,
		name=excluded.name, status=excluded.status, required=excluded.required, exit_code=excluded.exit_code,
		duration_ms=excluded.duration_ms, log_tail=excluded.log_tail, config_hash=excluded.config_hash,
		finished_at=excluded.finished_at`,
		string(r.Run), string(ev.Session), string(r.Subtask), r.Revision, r.Result.Name, string(r.Result.Status),
		b2i(r.Result.Required), r.Result.ExitCode, r.Result.DurationMS, r.Result.LogTail, r.ConfigHash,
		ev.Seq, tsText(ev.TS))
	return err
}

// ---- review ----

func projectReviewSubmitted(tx *sql.Tx, ev core.Event) error {
	var p core.ReviewSubmitted
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	rv := p.Review
	sid := string(ev.Session)
	if _, err := tx.Exec(`INSERT INTO reviews(id, session_id, n, verdict, summary, submitted_at) VALUES(?,?,?,?,?,?)`,
		string(rv.ID), sid, rv.N, string(rv.Verdict), rv.Summary, tsText(ev.TS)); err != nil {
		return err
	}
	for _, st := range rv.Subtasks {
		if _, err := tx.Exec("INSERT INTO review_subtasks(review_id, subtask_id) VALUES(?,?)", string(rv.ID), string(st)); err != nil {
			return err
		}
	}
	for i, it := range rv.Items {
		if err := insertReviewItem(tx, string(rv.ID), sid, i, it); err != nil {
			return err
		}
	}
	for _, d := range rv.Decisions {
		if _, err := tx.Exec(`INSERT INTO review_decisions(review_id, session_id, hunk_id, verdict, dwell_ms) VALUES(?,?,?,?,?)`,
			string(rv.ID), sid, string(d.Hunk), string(d.Verdict), d.DwellMS); err != nil {
			return err
		}
	}

	unmatched, err := applyDecisions(tx, rv.Decisions)
	if err != nil {
		return err
	}
	for _, st := range rv.Subtasks {
		if err := applyVerdict(tx, rv, string(st), unmatched); err != nil {
			return err
		}
	}
	return nil
}

// applyDecisions applies each decision to the matching hunk of the subtask's current revision. A decision whose
// hunk content no longer exists is returned with its decided status, so the verdict can still see it.
func applyDecisions(tx *sql.Tx, decisions []core.HunkDecision) ([]core.Hunk, error) {
	var unmatched []core.Hunk
	for _, d := range decisions {
		var sub, file, fp string
		var rev, ord int
		err := tx.QueryRow("SELECT subtask_id, revision_n, file, fingerprint, ord FROM hunks WHERE id = ?", string(d.Hunk)).
			Scan(&sub, &rev, &file, &fp, &ord)
		if errors.Is(err, sql.ErrNoRows) {
			continue // unknown hunk: the decision row is kept, nothing else to update
		}
		if err != nil {
			return nil, err
		}
		status := core.HunkStatusApproved
		if d.Verdict == core.HunkVerdictRequestChanges {
			status = core.HunkStatusChangesRequested
		}
		var k int
		if err := tx.QueryRow(`SELECT COUNT(*) FROM hunks WHERE subtask_id = ? AND revision_n = ? AND file = ? AND fingerprint = ? AND ord < ?`,
			sub, rev, file, fp, ord).Scan(&k); err != nil {
			return nil, err
		}
		ids, err := currentPairIDs(tx, sub, file, fp)
		if err != nil {
			return nil, err
		}
		if k < len(ids) {
			if _, err := tx.Exec("UPDATE hunks SET status = ? WHERE id = ?", string(status), ids[k]); err != nil {
				return nil, err
			}
			continue
		}
		unmatched = append(unmatched, core.Hunk{
			ID: d.Hunk, Subtask: core.SubtaskID(sub), Revision: rev, File: file, Fingerprint: fp, Status: status,
		})
	}
	return unmatched, nil
}

// currentPairIDs lists, in order, the hunk ids of the subtask's current revision with this (file, fingerprint).
func currentPairIDs(tx *sql.Tx, sub, file, fp string) ([]string, error) {
	rows, err := tx.Query(`SELECT id FROM hunks WHERE subtask_id = ? AND revision_n = (SELECT revision FROM subtasks WHERE id = ?)
		AND file = ? AND fingerprint = ? ORDER BY ord`, sub, sub, file, fp)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// applyVerdict stores core.ReviewOutcome for one subtask and, on approve, approves its hunks.
func applyVerdict(tx *sql.Tx, rv core.Review, sub string, unmatched []core.Hunk) error {
	cur, err := subtaskStatus(tx, sub)
	if err != nil {
		return err
	}
	hunks, err := currentHunks(tx, sub)
	if err != nil {
		return err
	}
	for _, h := range unmatched {
		if string(h.Subtask) == sub {
			hunks = append(hunks, h)
		}
	}
	next := core.ReviewOutcome(rv, core.SubtaskID(sub), cur, hunks)
	if _, err := tx.Exec("UPDATE subtasks SET status = ? WHERE id = ?", string(next), sub); err != nil {
		return err
	}
	if rv.Verdict == core.VerdictApprove && reviewable(cur) {
		_, err := tx.Exec(`UPDATE hunks SET status = 'approved' WHERE subtask_id = ?
			AND revision_n = (SELECT revision FROM subtasks WHERE id = ?) AND status <> 'applied'`, sub, sub)
		return err
	}
	return nil
}

func insertReviewItem(tx *sql.Tx, reviewID, sid string, ord int, it core.Item) error {
	anchor, err := anchorArgs(it.Anchor)
	if err != nil {
		return err
	}
	var replacement any
	if it.Replacement != nil {
		r, err := jsonText(it.Replacement)
		if err != nil {
			return err
		}
		replacement = r
	}
	args := []any{reviewID, string(it.ID), sid, ord, string(it.Kind)}
	args = append(args, anchor...)
	args = append(args, it.Body, replacement, string(it.Scope), tagArg(it.Tag), categoryArg(it.Category),
		string(it.Thread), string(it.EditBefore), string(it.EditAfter), it.Reason, string(it.Subtask), b2i(it.Outdated))
	_, err = tx.Exec(`INSERT INTO review_items(review_id, id, session_id, ord, kind,
		anchor_subtask_id, anchor_revision_n, anchor_hunk_id, anchor_file, anchor_side, anchor_start, anchor_count, anchor_text,
		body, replacement, scope, tag, category, thread_id, edit_before, edit_after, reason, item_subtask_id, outdated)
		VALUES(?,?,?,?,?, ?,?,?,?,?,?,?,?, ?,?,?,?,?,?,?,?,?,?,?)`, args...)
	return err
}

func projectHunkReviewed(tx *sql.Tx, ev core.Event) error {
	var p core.HunkReviewed
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	if _, err := tx.Exec(`INSERT INTO hunk_reviews(event_id, session_id, subtask_id, revision_n, hunk_id, verdict, dwell_ms, path, language, ts)
		VALUES(?,?,?,?,?,?,?,?,?,?)`,
		ev.ID, string(ev.Session), string(p.Subtask), p.Revision, string(p.Hunk), string(p.Verdict), p.DwellMS,
		p.Path, p.Language, tsText(ev.TS)); err != nil {
		return err
	}
	cur, err := subtaskStatus(tx, string(p.Subtask))
	if err != nil {
		return err
	}
	if next, ok := core.NextStatus(cur, core.TxFirstReviewed); ok {
		_, err := tx.Exec("UPDATE subtasks SET status = ? WHERE id = ?", string(next), string(p.Subtask))
		return err
	}
	return nil
}

// ---- threads ----

func threadArgs(sid string, t core.Thread) ([]any, error) {
	anchor, err := anchorArgs(t.Anchor)
	if err != nil {
		return nil, err
	}
	args := []any{string(t.ID), sid, string(t.Subtask), string(t.Scope), string(t.Status), b2i(t.Outdated), 0}
	return append(args, anchor...), nil
}

const threadUpsert = `INSERT INTO threads(id, session_id, subtask_id, scope, status, outdated, blocking,
	anchor_subtask_id, anchor_revision_n, anchor_hunk_id, anchor_file, anchor_side, anchor_start, anchor_count, anchor_text)
	VALUES(?,?,?,?,?,?,?, ?,?,?,?,?,?,?,?)
	ON CONFLICT(id) DO UPDATE SET session_id=excluded.session_id, subtask_id=excluded.subtask_id, scope=excluded.scope,
	status=excluded.status, outdated=excluded.outdated,
	anchor_subtask_id=excluded.anchor_subtask_id, anchor_revision_n=excluded.anchor_revision_n,
	anchor_hunk_id=excluded.anchor_hunk_id, anchor_file=excluded.anchor_file, anchor_side=excluded.anchor_side,
	anchor_start=excluded.anchor_start, anchor_count=excluded.anchor_count, anchor_text=excluded.anchor_text`

const threadItemUpsert = `INSERT INTO thread_items(thread_id, id, session_id, ord, actor, text, tag, category, created_at)
	VALUES(?,?,?,?,?,?,?,?,?)
	ON CONFLICT(thread_id, id) DO UPDATE SET actor=excluded.actor, text=excluded.text,
	tag=excluded.tag, category=excluded.category`

func insertThreadItem(tx *sql.Tx, threadID, sid string, ord int, it core.ThreadItem, ts time.Time) error {
	_, err := tx.Exec(threadItemUpsert, threadID, string(it.ID), sid, ord, string(it.Actor), it.Text,
		tagArg(it.Tag), categoryArg(it.Category), tsText(ts))
	return err
}

func projectThreadOpened(tx *sql.Tx, ev core.Event) error {
	var p core.ThreadOpened
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	t := p.Thread
	args, err := threadArgs(string(ev.Session), t)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(threadUpsert, args...); err != nil {
		return err
	}
	for i, it := range t.Items {
		if err := insertThreadItem(tx, string(t.ID), string(ev.Session), i, it, ev.TS); err != nil {
			return err
		}
	}
	return recomputeBlocking(tx, string(t.ID))
}

func projectThreadReplied(tx *sql.Tx, ev core.Event) error {
	var p core.ThreadReplied
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	id := string(p.ID)
	var next int
	if err := tx.QueryRow("SELECT COALESCE(MAX(ord), -1) + 1 FROM thread_items WHERE thread_id = ?", id).Scan(&next); err != nil {
		return err
	}
	if err := insertThreadItem(tx, id, string(ev.Session), next, p.Item, ev.TS); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE threads SET status = ? WHERE id = ?", string(p.Status), id); err != nil {
		return err
	}
	return recomputeBlocking(tx, id)
}

func projectThreadState(tx *sql.Tx, ev core.Event, status string) error {
	var p core.ThreadStateChanged
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE threads SET status = ? WHERE id = ?", status, string(p.ID)); err != nil {
		return err
	}
	return recomputeBlocking(tx, string(p.ID))
}

func projectThreadRemapped(tx *sql.Tx, ev core.Event) error {
	var p core.ThreadRemapped
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	id := string(p.ID)
	if p.Anchor != nil {
		anchor, err := anchorArgs(p.Anchor)
		if err != nil {
			return err
		}
		anchor = append(anchor, id)
		if _, err := tx.Exec(`UPDATE threads SET anchor_subtask_id=?, anchor_revision_n=?, anchor_hunk_id=?, anchor_file=?,
			anchor_side=?, anchor_start=?, anchor_count=?, anchor_text=? WHERE id = ?`, anchor...); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("UPDATE threads SET outdated = ? WHERE id = ?", b2i(p.Outdated), id); err != nil {
		return err
	}
	return recomputeBlocking(tx, id)
}

// ---- suggestions, human edits, stale marks, directives ----

func projectSuggestionApplied(tx *sql.Tx, ev core.Event) error {
	var p core.SuggestionApplied
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO suggestion_outcomes(item_id, session_id, outcome, reason, subtask_id, revision_n)
		VALUES(?,?,'applied','',?,?)
		ON CONFLICT(session_id, item_id) DO UPDATE SET outcome=excluded.outcome, reason=excluded.reason,
		subtask_id=excluded.subtask_id, revision_n=excluded.revision_n`,
		string(p.Item.ID), string(ev.Session), string(p.Subtask), p.Revision)
	return err
}

func projectSuggestionRejected(tx *sql.Tx, ev core.Event) error {
	var p core.SuggestionRejected
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO suggestion_outcomes(item_id, session_id, outcome, reason, subtask_id, revision_n)
		VALUES(?,?,'rejected',?,?,0)
		ON CONFLICT(session_id, item_id) DO UPDATE SET outcome=excluded.outcome, reason=excluded.reason,
		subtask_id=excluded.subtask_id, revision_n=excluded.revision_n`,
		string(p.Item.ID), string(ev.Session), p.Reason, string(p.Item.Subtask))
	return err
}

func projectHumanEdit(tx *sql.Tx, ev core.Event) error {
	var p core.HumanEditRecorded
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	files, err := jsonText(p.Files)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO human_edits(event_id, session_id, subtask_id, before_sha, after_sha, files, tag, category, reason, ts)
		VALUES(?,?,?,?,?,?,?,?,?,?)`,
		ev.ID, string(ev.Session), string(p.Subtask), string(p.Before), string(p.After), files,
		tagArg(p.Tag), categoryArg(p.Category), p.Reason, tsText(ev.TS))
	return err
}

func projectStaleMarked(tx *sql.Tx, ev core.Event) error {
	var p core.StaleMarked
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	m := p.Mark
	_, err := tx.Exec(`INSERT INTO stale_marks(session_id, subtask_id, cause, kind, detail) VALUES(?,?,?,?,?)
		ON CONFLICT(subtask_id, cause) DO UPDATE SET session_id=excluded.session_id, kind=excluded.kind, detail=excluded.detail`,
		string(ev.Session), string(m.Subtask), string(m.Cause), string(m.Kind), m.Detail)
	return err
}

func projectStaleCleared(tx *sql.Tx, ev core.Event) error {
	var p core.StaleCleared
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	_, err := tx.Exec("DELETE FROM stale_marks WHERE subtask_id = ? AND cause = ?", string(p.Subtask), string(p.Cause))
	return err
}

func projectDirectiveAdded(tx *sql.Tx, ev core.Event) error {
	var p core.DirectiveAdded
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	d := p.Directive
	_, err := tx.Exec(`INSERT INTO directives(id, session_id, text, source_item, created_at, withdrawn) VALUES(?,?,?,?,?,0)
		ON CONFLICT(id) DO UPDATE SET text=excluded.text, source_item=excluded.source_item, withdrawn=0`,
		string(d.ID), string(ev.Session), d.Text, string(d.SourceItem), tsText(ev.TS))
	return err
}

func projectDirectiveWithdrawn(tx *sql.Tx, ev core.Event) error {
	var p core.DirectiveWithdrawn
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	_, err := tx.Exec("UPDATE directives SET withdrawn = 1 WHERE id = ?", string(p.ID))
	return err
}

// ---- rules ----

func projectRuleApplied(tx *sql.Tx, ev core.Event) error {
	var p core.RuleApplied
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	r := p.RuleChange
	evidence, err := jsonText(r.Evidence)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO rule_changes(id, project_id, session_id, path, rationale, backup, before_hash, after_hash,
		evidence, reverted, created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(id) DO UPDATE SET project_id=excluded.project_id, session_id=excluded.session_id, path=excluded.path,
		rationale=excluded.rationale, backup=excluded.backup, before_hash=excluded.before_hash,
		after_hash=excluded.after_hash, evidence=excluded.evidence, reverted=excluded.reverted,
		created_at=excluded.created_at`,
		string(r.ID), string(ev.Project), string(r.Session), r.Path, r.Rationale, r.Backup, r.BeforeHash,
		r.AfterHash, evidence, b2i(r.Reverted), tsText(ev.TS))
	return err
}

func projectRuleReverted(tx *sql.Tx, ev core.Event) error {
	var p core.RuleReverted
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	_, err := tx.Exec("UPDATE rule_changes SET reverted = 1 WHERE id = ?", string(p.ID))
	return err
}

// ---- apply ----

// openApplyRun returns the id of the session's latest running apply run, inserting one if none exists.
func openApplyRun(tx *sql.Tx, ev core.Event, mode string) (int64, error) {
	var id int64
	err := tx.QueryRow("SELECT id FROM apply_runs WHERE session_id = ? AND outcome = 'running' ORDER BY id DESC LIMIT 1",
		string(ev.Session)).Scan(&id)
	if err == nil {
		return id, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, err
	}
	res, err := tx.Exec(`INSERT INTO apply_runs(session_id, seq, mode, target, head_before, subtasks, planned, outcome, started_ts)
		VALUES(?,?,?,'','','[]','[]','running',?)`, string(ev.Session), ev.Seq, mode, tsText(ev.TS))
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func projectApplyStarted(tx *sql.Tx, ev core.Event) error {
	var p core.ApplyStarted
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	subtasks, err := jsonText(p.Subtasks)
	if err != nil {
		return err
	}
	planned, err := jsonText(p.Planned)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO apply_runs(session_id, seq, mode, target, head_before, head_after, subtasks, planned, outcome, started_ts)
		VALUES(?,?,?,?,?,NULL,?,?,'running',?)`,
		string(ev.Session), ev.Seq, p.Mode, p.Target, string(p.Head), subtasks, planned, tsText(ev.TS))
	return err
}

func projectApplyCompleted(tx *sql.Tx, ev core.Event) error {
	var p core.ApplyCompleted
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	id, err := openApplyRun(tx, ev, p.Mode)
	if err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE apply_runs SET outcome = 'completed', head_after = ?, ended_ts = ? WHERE id = ?",
		string(p.NewHead), tsText(ev.TS), id); err != nil {
		return err
	}
	for _, c := range p.Commits {
		if c.SHA == "" {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO apply_commits(apply_id, subtask_id, sha) VALUES(?,?,?)
			ON CONFLICT(apply_id, subtask_id) DO UPDATE SET sha=excluded.sha`, id, string(c.Subtask), string(c.SHA)); err != nil {
			return err
		}
	}
	if p.Mode != "commits" {
		return nil // branch mode changes no status
	}
	for _, c := range p.Commits {
		sub := string(c.Subtask)
		if err := setStatus(tx, sub, core.TxApplied); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE hunks SET status = 'applied' WHERE subtask_id = ?
			AND revision_n = (SELECT revision FROM subtasks WHERE id = ?)`, sub, sub); err != nil {
			return err
		}
	}
	return nil
}

func projectApplyAborted(tx *sql.Tx, ev core.Event) error {
	var p core.ApplyAborted
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	id, err := openApplyRun(tx, ev, "")
	if err != nil {
		return err
	}
	_, err = tx.Exec("UPDATE apply_runs SET outcome = 'aborted', reason = ?, ended_ts = ? WHERE id = ?", p.Reason, tsText(ev.TS), id)
	return err
}

// ---- agent turns ----

func projectTurnStarted(tx *sql.Tx, ev core.Event) error {
	var p core.AgentTurnStarted
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO agent_turns(session_id, turn, trigger, harness_session, status, started_ts)
		VALUES(?,?,?,?,'running',?)
		ON CONFLICT(session_id, turn) DO UPDATE SET trigger=excluded.trigger, harness_session=excluded.harness_session,
		status='running', started_ts=excluded.started_ts`,
		string(ev.Session), p.Turn, string(p.Trigger), p.HarnessSession, tsText(ev.TS))
	return err
}

func projectTurnEnded(tx *sql.Tx, ev core.Event) error {
	var p core.AgentTurnEnded
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	denials, err := jsonText(p.Denials)
	if err != nil {
		return err
	}
	_, err = tx.Exec(`INSERT INTO agent_turns(session_id, turn, status, cost_usd, denials, ended_ts, started_ts)
		VALUES(?,?,'ended',?,?,?,?)
		ON CONFLICT(session_id, turn) DO UPDATE SET status='ended', cost_usd=excluded.cost_usd,
		denials=excluded.denials, ended_ts=excluded.ended_ts`,
		string(ev.Session), p.Turn, p.CostUSD, denials, tsText(ev.TS), tsText(ev.TS))
	return err
}

func projectTurnErrored(tx *sql.Tx, ev core.Event) error {
	var p core.AgentErrored
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO agent_turns(session_id, turn, status, error_message, log_tail, harness_init, started_ts)
		VALUES(?,?,'errored',?,?,?,?)
		ON CONFLICT(session_id, turn) DO UPDATE SET status='errored', error_message=excluded.error_message,
		log_tail=excluded.log_tail, harness_init=excluded.harness_init`,
		string(ev.Session), p.Turn, p.Message, p.LogTail, b2i(p.HarnessInit), tsText(ev.TS))
	return err
}

// ---- config and setup ----

func projectConfigProposed(tx *sql.Tx, ev core.Event) error {
	var p core.ConfigProposed
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	pr := p.Proposal
	_, err := tx.Exec(`INSERT INTO config_proposals(id, project_id, toml, rationale, hash, state, source, created_at)
		VALUES(?,?,?,?,?,'pending',?,?)
		ON CONFLICT(id) DO UPDATE SET toml=excluded.toml, rationale=excluded.rationale, hash=excluded.hash,
		state='pending', source=excluded.source, created_at=excluded.created_at`,
		string(pr.ID), string(ev.Project), pr.TOML, pr.Rationale, pr.Hash, pr.Source, tsText(ev.TS))
	return err
}

func projectConfigApproved(tx *sql.Tx, ev core.Event) error {
	var p core.ConfigApproved
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	if _, err := tx.Exec("UPDATE config_proposals SET state = 'approved' WHERE id = ?", string(p.ID)); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO config_approvals(project_id, hash, proposal_id, approved_at) VALUES(?,?,?,?)
		ON CONFLICT(project_id, hash) DO UPDATE SET proposal_id=excluded.proposal_id, approved_at=excluded.approved_at`,
		string(ev.Project), p.Hash, string(p.ID), tsText(ev.TS))
	return err
}

func projectConfigRejected(tx *sql.Tx, ev core.Event) error {
	var p core.ConfigRejected
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	by := p.Actor
	if by == "" {
		by = ev.Actor
	}
	_, err := tx.Exec("UPDATE config_proposals SET state = 'rejected', reason = ?, rejected_by = ? WHERE id = ?",
		p.Reason, string(by), string(p.ID))
	return err
}

func projectSetupFinished(tx *sql.Tx, ev core.Event) error {
	var p core.SetupFinished
	if err := json.Unmarshal(ev.Payload, &p); err != nil {
		return err
	}
	_, err := tx.Exec(`INSERT INTO setup_runs(event_id, session_id, ok, trigger, log_tail, config_hash, retrigger_hash, ts)
		VALUES(?,?,?,?,?,?,?,?)`,
		ev.ID, string(ev.Session), b2i(p.OK), string(p.Trigger), p.LogTail, p.ConfigHash, p.RetriggerHash, tsText(ev.TS))
	return err
}
