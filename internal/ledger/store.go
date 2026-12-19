package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"stile/internal/core"
)

// Options configures Open. Clock nil means time.Now; Log nil means slog.Default().
type Options struct {
	DataDir string
	Clock   func() time.Time
	Log     *slog.Logger
}

// Store is the ledger as the engine sees it.
type Store interface {
	Append(ctx context.Context, evs ...*core.Event) error // one call = one atomic batch in one log
	Events(ctx context.Context, f core.EventFilter) ([]core.Event, error)
	EventsByID(ctx context.Context, ids []string) ([]core.Event, error) // id order; unknown ids omitted
	Rebuild(ctx context.Context) error
	Close() error
	Project(ctx context.Context, id core.ProjectID) (core.Project, error)
	Projects(ctx context.Context) ([]core.Project, error)
	Session(ctx context.Context, id core.SessionID) (core.Session, error)
	Sessions(ctx context.Context, pid core.ProjectID) ([]core.Session, error)
	Subtasks(ctx context.Context, sid core.SessionID) ([]core.Subtask, error)
	Subtask(ctx context.Context, sid core.SessionID, id core.SubtaskID) (core.Subtask, error)
	Revisions(ctx context.Context, st core.SubtaskID) ([]core.Revision, error)
	Revision(ctx context.Context, st core.SubtaskID, n int /*0=latest*/) (core.Revision, error)
	Hunks(ctx context.Context, st core.SubtaskID, n int /*0=latest*/) ([]core.Hunk, error)
	Threads(ctx context.Context, sid core.SessionID) ([]core.Thread, error)
	Thread(ctx context.Context, id core.ThreadID) (core.Thread, error)
	Reviews(ctx context.Context, sid core.SessionID) ([]core.Review, error)
	Directives(ctx context.Context, sid core.SessionID) ([]core.Directive, error)
	StaleMarks(ctx context.Context, sid core.SessionID) ([]core.StaleMark, error)
	CheckResults(ctx context.Context, sid core.SessionID) ([]core.CheckRecord, error)
	CheckRuns(ctx context.Context, sid core.SessionID, st core.SubtaskID, rev int /*0=latest*/) ([]core.CheckRecord, error)
	PlanReview(ctx context.Context, sid core.SessionID) (*core.PlanReview, error)
	RuleChanges(ctx context.Context, pid core.ProjectID) ([]core.RuleChange, error)
	Proposals(ctx context.Context, pid core.ProjectID) ([]core.Proposal, error)
	Proposal(ctx context.Context, id core.ProposalID) (core.Proposal, error)
	MarkVisited(ctx context.Context, sid core.SessionID, st core.SubtaskID, rev int, keys []string) error // UI state, no event
	Visited(ctx context.Context, sid core.SessionID, st core.SubtaskID, rev int) ([]string, error)
	DeleteSession(ctx context.Context, sid core.SessionID) error // index rows and in-memory log state only
	DeleteProject(ctx context.Context, pid core.ProjectID) error // every session of it, then its own rows
}

// DB is the JSONL + SQLite implementation of Store.
type DB struct {
	dataDir string
	clock   func() time.Time
	log     *slog.Logger
	lock    *os.File
	// write performs the data write of an Append. Tests replace it to inject short writes and to count calls.
	write func(w io.Writer, b []byte) (int, error)

	// mu: Append and reads take RLock; Rebuild, DeleteSession, DeleteProject and Close take Lock.
	mu     sync.RWMutex
	closed bool
	writer *sql.DB
	reader *sql.DB
	dirty  atomic.Bool

	logsMu sync.Mutex
	logs   map[string]*logState
}

var _ Store = (*DB)(nil)

// Open takes the ledger lock, verifies the index against the logs (catching it up or rebuilding it)
// and returns the store.
func Open(ctx context.Context, o Options) (*DB, error) {
	if err := ctx.Err(); err != nil {
		return nil, core.Wrap(err, core.ErrUnavailable, "open ledger")
	}
	clock := o.Clock
	if clock == nil {
		clock = time.Now
	}
	logger := o.Log
	if logger == nil {
		logger = slog.Default()
	}
	if err := os.MkdirAll(o.DataDir, 0o700); err != nil {
		return nil, core.Wrap(err, core.ErrInternal, "create data directory")
	}
	lock, err := lockDataDir(o.DataDir)
	if err != nil {
		return nil, err
	}
	s := &DB{
		dataDir: o.DataDir,
		clock:   clock,
		log:     logger,
		lock:    lock,
		write:   writeTo,
		logs:    map[string]*logState{},
	}
	if err := s.verifyOrRebuild(ctx); err != nil {
		_ = s.closePools()
		_ = lock.Close()
		return nil, err
	}
	return s, nil
}

func writeTo(w io.Writer, b []byte) (int, error) { return w.Write(b) }

func lockDataDir(dir string) (*os.File, error) {
	f, err := os.OpenFile(filepath.Join(dir, "ledger.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, core.Wrap(err, core.ErrInternal, "open ledger.lock")
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		_ = f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, core.E(core.ErrLocked, "the ledger is in use by another stile process",
				"stop the other stile process, then retry")
		}
		return nil, core.Wrap(err, core.ErrInternal, "lock ledger")
	}
	return f, nil
}

// openPools creates the writer and reader pools. sql.Open does not touch the file.
func (s *DB) openPools() error {
	w, err := openDB(s.indexPath(), true)
	if err != nil {
		return core.Wrap(err, core.ErrInternal, "open index writer")
	}
	r, err := openDB(s.indexPath(), false)
	if err != nil {
		_ = w.Close()
		return core.Wrap(err, core.ErrInternal, "open index reader")
	}
	s.writer, s.reader = w, r
	return nil
}

func (s *DB) closePools() error {
	var errs []error
	if s.writer != nil {
		errs = append(errs, s.writer.Close())
	}
	if s.reader != nil {
		errs = append(errs, s.reader.Close())
	}
	return errors.Join(errs...)
}

func (s *DB) indexPath() string { return filepath.Join(s.dataDir, "index.db") }

// Close releases the pools and the ledger lock. A second Close does nothing.
func (s *DB) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	return errors.Join(s.closePools(), s.lock.Close())
}

// ensureClean rebuilds the index first when an earlier failure marked it dirty.
func (s *DB) ensureClean(ctx context.Context) error {
	if !s.dirty.Load() {
		return nil
	}
	return s.Rebuild(ctx)
}

// read runs fn against the reader pool after bringing the index up to date.
func (s *DB) read(ctx context.Context, fn func(q *sql.DB) error) error {
	if err := s.ensureClean(ctx); err != nil {
		return err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return core.E(core.ErrUnavailable, "the ledger is closed", "restart stile")
	}
	return fn(s.reader)
}

// fail logs a failed query by name and wraps it as internal.
func (s *DB) fail(name string, err error) error {
	s.log.Error("ledger query failed", "query", name, "err", err)
	return core.Wrap(err, core.ErrInternal, "ledger query "+name+" failed")
}

func notFound(kind, id, list string) error {
	return core.E(core.ErrNotFound, fmt.Sprintf("%s %s not found", kind, id),
		fmt.Sprintf("%s %s is not in the index; list them with `%s`", kind, id, list))
}

// querier is the query surface shared by *sql.DB and *sql.Tx.
type querier interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

const tsLayout = "2006-01-02T15:04:05.000Z"

func tsText(t time.Time) string { return t.UTC().Format(tsLayout) }

func parseTS(s string) (time.Time, error) { return time.Parse(tsLayout, s) }

func nullTS(t *time.Time) any {
	if t == nil {
		return nil
	}
	return tsText(*t)
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// jsonText encodes v as JSON. A nil slice is stored as an empty array.
func jsonText(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	if string(b) == "null" {
		return "[]", nil
	}
	return string(b), nil
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// ---- read methods ----

// PlanReview returns nil, nil when no plan review was posted.
func (s *DB) PlanReview(ctx context.Context, sid core.SessionID) (*core.PlanReview, error) {
	var out *core.PlanReview
	err := s.read(ctx, func(q *sql.DB) error {
		var alt string
		err := q.QueryRow("SELECT smaller_alternative FROM plan_reviews WHERE session_id = ?", string(sid)).Scan(&alt)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return s.fail("plan_review", err)
		}
		rows, err := q.Query("SELECT type, subtask_id, severity, text FROM plan_findings WHERE session_id = ? ORDER BY ord", string(sid))
		if err != nil {
			return s.fail("plan_findings", err)
		}
		defer rows.Close()
		pr := &core.PlanReview{SmallerAlternative: alt}
		for rows.Next() {
			var f core.Finding
			var st string
			if err := rows.Scan(&f.Type, &st, &f.Severity, &f.Text); err != nil {
				return s.fail("plan_findings", err)
			}
			f.Subtask = core.SubtaskID(st)
			pr.Findings = append(pr.Findings, f)
		}
		if err := rows.Err(); err != nil {
			return s.fail("plan_findings", err)
		}
		out = pr
		return nil
	})
	return out, err
}

func (s *DB) Events(ctx context.Context, f core.EventFilter) ([]core.Event, error) {
	if f.AfterSeq > 0 && len(f.Sessions) != 1 {
		return nil, core.E(core.ErrInvalid, "AfterSeq needs exactly one session", "use AfterID to page across several logs")
	}
	where := []string{"1 = 1"}
	var args []any
	if f.Project != "" {
		where = append(where, "project_id = ?")
		args = append(args, string(f.Project))
	}
	if len(f.Sessions) > 0 {
		where = append(where, "session_id IN ("+placeholders(len(f.Sessions))+")")
		for _, sid := range f.Sessions {
			args = append(args, string(sid))
		}
	}
	if len(f.Types) > 0 {
		where = append(where, "type IN ("+placeholders(len(f.Types))+")")
		for _, t := range f.Types {
			args = append(args, string(t))
		}
	}
	if !f.Since.IsZero() {
		where = append(where, "ts >= ?")
		args = append(args, tsText(f.Since))
	}
	if len(f.Tags) > 0 {
		where = append(where, "EXISTS (SELECT 1 FROM event_labels l WHERE l.event_id = events.id AND l.tag IN ("+placeholders(len(f.Tags))+"))")
		for _, t := range f.Tags {
			args = append(args, string(t))
		}
	}
	if len(f.Categories) > 0 {
		where = append(where, "EXISTS (SELECT 1 FROM event_labels l WHERE l.event_id = events.id AND l.category IN ("+placeholders(len(f.Categories))+"))")
		for _, c := range f.Categories {
			args = append(args, string(c))
		}
	}
	if f.AfterSeq > 0 {
		where = append(where, "seq > ?")
		args = append(args, f.AfterSeq)
	}
	if f.AfterID != "" {
		where = append(where, "id > ?")
		args = append(args, f.AfterID)
	}
	order := "id"
	if len(f.Sessions) == 1 {
		order = "seq" // one log: seq is the log order, immune to clock steps
	}
	dir := "ASC"
	if f.Desc {
		dir = "DESC"
	}
	query := "SELECT id, seq, ts, project_id, session_id, actor, type, skill_version, payload FROM events WHERE " +
		strings.Join(where, " AND ") + " ORDER BY " + order + " " + dir
	if f.Limit > 0 {
		query += " LIMIT ?"
		args = append(args, f.Limit)
	}
	var out []core.Event
	err := s.read(ctx, func(q *sql.DB) error {
		rows, err := q.Query(query, args...)
		if err != nil {
			return s.fail("events", err)
		}
		out, err = scanEvents(rows)
		if err != nil {
			return s.fail("events", err)
		}
		return nil
	})
	return out, err
}

func (s *DB) EventsByID(ctx context.Context, ids []string) ([]core.Event, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	sorted := append([]string(nil), ids...)
	sort.Strings(sorted)
	var out []core.Event
	err := s.read(ctx, func(q *sql.DB) error {
		for start := 0; start < len(sorted); start += 500 {
			end := min(start+500, len(sorted))
			chunk := sorted[start:end]
			args := make([]any, len(chunk))
			for i, id := range chunk {
				args[i] = id
			}
			rows, err := q.Query("SELECT id, seq, ts, project_id, session_id, actor, type, skill_version, payload FROM events WHERE id IN ("+
				placeholders(len(chunk))+") ORDER BY id", args...)
			if err != nil {
				return s.fail("events_by_id", err)
			}
			evs, err := scanEvents(rows)
			if err != nil {
				return s.fail("events_by_id", err)
			}
			out = append(out, evs...)
		}
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, err
}

func scanEvents(rows *sql.Rows) ([]core.Event, error) {
	defer rows.Close()
	var out []core.Event
	for rows.Next() {
		var ev core.Event
		var ts, pid, sid, actor, typ, payload string
		if err := rows.Scan(&ev.ID, &ev.Seq, &ts, &pid, &sid, &actor, &typ, &ev.SkillVersion, &payload); err != nil {
			return nil, err
		}
		t, err := parseTS(ts)
		if err != nil {
			return nil, err
		}
		ev.TS = t
		ev.Project, ev.Session = core.ProjectID(pid), core.SessionID(sid)
		ev.Actor, ev.Type = core.Actor(actor), core.EventType(typ)
		ev.Payload = json.RawMessage(payload)
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (s *DB) Project(ctx context.Context, id core.ProjectID) (core.Project, error) {
	var p core.Project
	err := s.read(ctx, func(q *sql.DB) error {
		var pid, created string
		err := q.QueryRow("SELECT id, path, name, created_at FROM projects WHERE id = ?", string(id)).
			Scan(&pid, &p.Path, &p.Name, &created)
		if errors.Is(err, sql.ErrNoRows) {
			return notFound("project", string(id), "stile projects")
		}
		if err != nil {
			return s.fail("project", err)
		}
		p.ID = core.ProjectID(pid)
		p.CreatedAt, err = parseTS(created)
		if err != nil {
			return s.fail("project", err)
		}
		return nil
	})
	return p, err
}

func (s *DB) Projects(ctx context.Context) ([]core.Project, error) {
	var out []core.Project
	err := s.read(ctx, func(q *sql.DB) error {
		rows, err := q.Query("SELECT id, path, name, created_at FROM projects ORDER BY created_at, id")
		if err != nil {
			return s.fail("projects", err)
		}
		defer rows.Close()
		for rows.Next() {
			var p core.Project
			var pid, created string
			if err := rows.Scan(&pid, &p.Path, &p.Name, &created); err != nil {
				return s.fail("projects", err)
			}
			p.ID = core.ProjectID(pid)
			if p.CreatedAt, err = parseTS(created); err != nil {
				return s.fail("projects", err)
			}
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}

const sessionCols = "id, project_id, objective, tier, status, branch, base_branch, worktree_dir, admin_dir, base_commit, skill_version, adapter, created_at, archived_at"

func (s *DB) Session(ctx context.Context, id core.SessionID) (core.Session, error) {
	var out core.Session
	err := s.read(ctx, func(q *sql.DB) error {
		row := q.QueryRow("SELECT "+sessionCols+" FROM sessions WHERE id = ?", string(id))
		sess, err := scanSession(row)
		if errors.Is(err, sql.ErrNoRows) {
			return notFound("session", string(id), "stile sessions")
		}
		if err != nil {
			return s.fail("session", err)
		}
		out = sess
		return nil
	})
	return out, err
}

func (s *DB) Sessions(ctx context.Context, pid core.ProjectID) ([]core.Session, error) {
	var out []core.Session
	err := s.read(ctx, func(q *sql.DB) error {
		rows, err := q.Query("SELECT "+sessionCols+" FROM sessions WHERE project_id = ? ORDER BY created_at, id", string(pid))
		if err != nil {
			return s.fail("sessions", err)
		}
		defer rows.Close()
		for rows.Next() {
			sess, err := scanSession(rows)
			if err != nil {
				return s.fail("sessions", err)
			}
			out = append(out, sess)
		}
		return rows.Err()
	})
	return out, err
}

type scanner interface {
	Scan(dest ...any) error
}

func scanSession(r scanner) (core.Session, error) {
	var sess core.Session
	var id, pid, created string
	var archived sql.NullString
	err := r.Scan(&id, &pid, &sess.Objective, &sess.Tier, &sess.Status, &sess.Branch, &sess.BaseBranch,
		&sess.WorktreeDir, &sess.AdminDir, &sess.BaseCommit, &sess.SkillVersion, &sess.Adapter, &created, &archived)
	if err != nil {
		return sess, err
	}
	sess.ID, sess.ProjectID = core.SessionID(id), core.ProjectID(pid)
	if sess.CreatedAt, err = parseTS(created); err != nil {
		return sess, err
	}
	if archived.Valid {
		t, err := parseTS(archived.String)
		if err != nil {
			return sess, err
		}
		sess.ArchivedAt = &t
	}
	return sess, nil
}

// Subtasks returns the session's subtasks in plan order, with their dependencies.
func (s *DB) Subtasks(ctx context.Context, sid core.SessionID) ([]core.Subtask, error) {
	var out []core.Subtask
	err := s.read(ctx, func(q *sql.DB) error {
		deps, err := subtaskDeps(q, "session_id = ?", string(sid))
		if err != nil {
			return s.fail("subtask_deps", err)
		}
		rows, err := q.Query("SELECT "+subtaskCols+" FROM subtasks WHERE session_id = ? ORDER BY ord, id", string(sid))
		if err != nil {
			return s.fail("subtasks", err)
		}
		defer rows.Close()
		for rows.Next() {
			st, err := scanSubtask(rows)
			if err != nil {
				return s.fail("subtasks", err)
			}
			st.DependsOn = deps[st.ID]
			out = append(out, st)
		}
		return rows.Err()
	})
	return out, err
}

func (s *DB) Subtask(ctx context.Context, sid core.SessionID, id core.SubtaskID) (core.Subtask, error) {
	var out core.Subtask
	err := s.read(ctx, func(q *sql.DB) error {
		deps, err := subtaskDeps(q, "subtask_id = ?", string(id))
		if err != nil {
			return s.fail("subtask_deps", err)
		}
		st, err := scanSubtask(q.QueryRow("SELECT "+subtaskCols+" FROM subtasks WHERE id = ? AND session_id = ?", string(id), string(sid)))
		if errors.Is(err, sql.ErrNoRows) {
			return notFound("subtask", string(id), "stile show "+string(sid))
		}
		if err != nil {
			return s.fail("subtask", err)
		}
		st.DependsOn = deps[st.ID]
		out = st
		return nil
	})
	return out, err
}

const subtaskCols = "id, session_id, parent_id, ord, title, objective_clause, files_hint, status, revision"

// subtaskDeps groups dependency rows by subtask. where filters subtask_deps by the given column.
func subtaskDeps(q querier, where string, arg string) (map[core.SubtaskID][]core.SubtaskID, error) {
	rows, err := q.Query("SELECT subtask_id, depends_on FROM subtask_deps WHERE "+where+" ORDER BY subtask_id, ord", arg)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[core.SubtaskID][]core.SubtaskID{}
	for rows.Next() {
		var st, dep string
		if err := rows.Scan(&st, &dep); err != nil {
			return nil, err
		}
		out[core.SubtaskID(st)] = append(out[core.SubtaskID(st)], core.SubtaskID(dep))
	}
	return out, rows.Err()
}

func scanSubtask(r scanner) (core.Subtask, error) {
	var st core.Subtask
	var id, sid string
	var parent sql.NullString
	var files, status string
	err := r.Scan(&id, &sid, &parent, &st.Order, &st.Title, &st.ObjectiveClause, &files, &status, &st.Revision)
	if err != nil {
		return st, err
	}
	st.ID, st.Session, st.Status = core.SubtaskID(id), core.SessionID(sid), core.SubtaskStatus(status)
	if parent.Valid {
		p := core.SubtaskID(parent.String)
		st.Parent = &p
	}
	if err := json.Unmarshal([]byte(files), &st.FilesHint); err != nil {
		return st, err
	}
	return st, nil
}

func (s *DB) Revisions(ctx context.Context, st core.SubtaskID) ([]core.Revision, error) {
	var out []core.Revision
	err := s.read(ctx, func(q *sql.DB) error {
		rows, err := q.Query("SELECT "+revisionCols+" FROM revisions WHERE subtask_id = ? ORDER BY n", string(st))
		if err != nil {
			return s.fail("revisions", err)
		}
		defer rows.Close()
		for rows.Next() {
			r, err := scanRevision(rows)
			if err != nil {
				return s.fail("revisions", err)
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

// Revision returns revision n of st, or the latest when n is 0.
func (s *DB) Revision(ctx context.Context, st core.SubtaskID, n int) (core.Revision, error) {
	var out core.Revision
	err := s.read(ctx, func(q *sql.DB) error {
		query := "SELECT " + revisionCols + " FROM revisions WHERE subtask_id = ? AND n = ?"
		args := []any{string(st), n}
		if n == 0 {
			query = "SELECT " + revisionCols + " FROM revisions WHERE subtask_id = ? AND n = (SELECT MAX(n) FROM revisions WHERE subtask_id = ?)"
			args = []any{string(st), string(st)}
		}
		r, err := scanRevision(q.QueryRow(query, args...))
		if errors.Is(err, sql.ErrNoRows) {
			return notFound("revision", fmt.Sprintf("%s/%d", st, n), "stile show")
		}
		if err != nil {
			return s.fail("revision", err)
		}
		out = r
		return nil
	})
	return out, err
}

const revisionCols = "id, subtask_id, n, commit_sha, parent_sha, actor, message, created_at, step_gap, hunk_gap, max_lines"

func scanRevision(r scanner) (core.Revision, error) {
	var rev core.Revision
	var id, sub, commit, parent, actor, created string
	err := r.Scan(&id, &sub, &rev.N, &commit, &parent, &actor, &rev.Message, &created,
		&rev.Grouping.StepGap, &rev.Grouping.HunkGap, &rev.Grouping.MaxLines)
	if err != nil {
		return rev, err
	}
	rev.ID, rev.Subtask = core.RevisionID(id), core.SubtaskID(sub)
	rev.Commit, rev.Parent, rev.Actor = core.SHA(commit), core.SHA(parent), core.Actor(actor)
	rev.CreatedAt, err = parseTS(created)
	return rev, err
}

// Hunks returns the hunks of revision n of st, or of the subtask's current revision when n is 0.
func (s *DB) Hunks(ctx context.Context, st core.SubtaskID, n int) ([]core.Hunk, error) {
	var out []core.Hunk
	err := s.read(ctx, func(q *sql.DB) error {
		var err error
		if n == 0 {
			out, err = currentHunks(q, string(st))
		} else {
			out, err = hunksAt(q, string(st), n)
		}
		if err != nil {
			return s.fail("hunks", err)
		}
		return nil
	})
	return out, err
}

const hunkCols = "id, subtask_id, revision_n, file, old_path, kind, old_start, old_count, new_start, new_count, fingerprint, oversized, why, alt_rejected, breaks_if, waived_reason, status"

// currentHunks returns the hunks of the subtask's current revision, in order.
func currentHunks(q querier, st string) ([]core.Hunk, error) {
	rows, err := q.Query("SELECT "+hunkCols+" FROM hunks WHERE subtask_id = ? AND revision_n = (SELECT revision FROM subtasks WHERE id = ?) ORDER BY ord", st, st)
	if err != nil {
		return nil, err
	}
	return scanHunks(rows)
}

func hunksAt(q querier, st string, n int) ([]core.Hunk, error) {
	rows, err := q.Query("SELECT "+hunkCols+" FROM hunks WHERE subtask_id = ? AND revision_n = ? ORDER BY ord", st, n)
	if err != nil {
		return nil, err
	}
	return scanHunks(rows)
}

func scanHunks(rows *sql.Rows) ([]core.Hunk, error) {
	defer rows.Close()
	var out []core.Hunk
	for rows.Next() {
		var h core.Hunk
		var id, sub, kind, status string
		var oversized int
		err := rows.Scan(&id, &sub, &h.Revision, &h.File, &h.OldPath, &kind, &h.Old.Start, &h.Old.Count,
			&h.New.Start, &h.New.Count, &h.Fingerprint, &oversized, &h.Why, &h.AltRejected, &h.BreaksIf,
			&h.WaivedReason, &status)
		if err != nil {
			return nil, err
		}
		h.ID, h.Subtask = core.HunkID(id), core.SubtaskID(sub)
		h.Kind, h.Status = core.HunkKind(kind), core.HunkStatus(status)
		h.Oversized = oversized != 0
		out = append(out, h)
	}
	return out, rows.Err()
}

const threadCols = "id, session_id, subtask_id, scope, status, outdated, blocking, anchor_subtask_id, anchor_revision_n, anchor_hunk_id, anchor_file, anchor_side, anchor_start, anchor_count, anchor_text"

// threadsWhere loads the threads matching where, each with its items, in two queries.
func threadsWhere(q querier, where string, args ...any) ([]core.Thread, error) {
	rows, err := q.Query("SELECT "+threadCols+" FROM threads WHERE "+where+" ORDER BY id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []core.Thread
	index := map[core.ThreadID]int{}
	for rows.Next() {
		t, err := scanThread(rows)
		if err != nil {
			return nil, err
		}
		index[t.ID] = len(out)
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(out) == 0 {
		return nil, nil
	}
	items, err := q.Query("SELECT thread_id, id, actor, text, tag, category, created_at FROM thread_items WHERE thread_id IN (SELECT id FROM threads WHERE "+
		where+") ORDER BY thread_id, ord", args...)
	if err != nil {
		return nil, err
	}
	defer items.Close()
	for items.Next() {
		var threadID string
		var it core.ThreadItem
		var actor, created string
		var tag, category sql.NullString
		if err := items.Scan(&threadID, &it.ID, &actor, &it.Text, &tag, &category, &created); err != nil {
			return nil, err
		}
		it.Actor = core.Actor(actor)
		if it.CreatedAt, err = parseTS(created); err != nil {
			return nil, err
		}
		it.Tag, it.Category = optTag(tag), optCategory(category)
		i := index[core.ThreadID(threadID)]
		out[i].Items = append(out[i].Items, it)
	}
	return out, items.Err()
}

func scanThread(r scanner) (core.Thread, error) {
	var t core.Thread
	var id, sid, sub, scope, status string
	var outdated, blocking int
	var aSub, aHunk, aFile, aSide, aText sql.NullString
	var aRev, aStart, aCount sql.NullInt64
	err := r.Scan(&id, &sid, &sub, &scope, &status, &outdated, &blocking, &aSub, &aRev, &aHunk, &aFile,
		&aSide, &aStart, &aCount, &aText)
	if err != nil {
		return t, err
	}
	t.ID, t.Session, t.Subtask = core.ThreadID(id), core.SessionID(sid), core.SubtaskID(sub)
	t.Scope, t.Status = core.Scope(scope), core.ThreadStatus(status)
	t.Outdated, t.Blocking = outdated != 0, blocking != 0
	if aFile.Valid {
		a := &core.Anchor{
			Subtask:  core.SubtaskID(aSub.String),
			Revision: int(aRev.Int64),
			Hunk:     core.HunkID(aHunk.String),
			File:     aFile.String,
			Side:     core.Side(aSide.String),
			Range:    core.LineRange{Start: int(aStart.Int64), Count: int(aCount.Int64)},
		}
		if aText.Valid {
			if err := json.Unmarshal([]byte(aText.String), &a.Text); err != nil {
				return t, err
			}
		}
		t.Anchor = a
	}
	return t, nil
}

func optTag(v sql.NullString) *core.Tag {
	if !v.Valid {
		return nil
	}
	t := core.Tag(v.String)
	return &t
}

func optCategory(v sql.NullString) *core.Category {
	if !v.Valid {
		return nil
	}
	c := core.Category(v.String)
	return &c
}

func (s *DB) Threads(ctx context.Context, sid core.SessionID) ([]core.Thread, error) {
	var out []core.Thread
	err := s.read(ctx, func(q *sql.DB) error {
		var err error
		out, err = threadsWhere(q, "session_id = ?", string(sid))
		if err != nil {
			return s.fail("threads", err)
		}
		return nil
	})
	return out, err
}

func (s *DB) Thread(ctx context.Context, id core.ThreadID) (core.Thread, error) {
	var out core.Thread
	err := s.read(ctx, func(q *sql.DB) error {
		ths, err := threadsWhere(q, "id = ?", string(id))
		if err != nil {
			return s.fail("thread", err)
		}
		if len(ths) == 0 {
			return notFound("thread", string(id), "stile threads")
		}
		out = ths[0]
		return nil
	})
	return out, err
}

// Reviews returns the session's reviews in submit order, each with its subtasks, items and decisions.
func (s *DB) Reviews(ctx context.Context, sid core.SessionID) ([]core.Review, error) {
	var out []core.Review
	err := s.read(ctx, func(q *sql.DB) error {
		rows, err := q.Query("SELECT id, n, verdict, summary, submitted_at FROM reviews WHERE session_id = ? ORDER BY n", string(sid))
		if err != nil {
			return s.fail("reviews", err)
		}
		index := map[core.ReviewID]int{}
		for rows.Next() {
			var rv core.Review
			var id, verdict, submitted string
			if err := rows.Scan(&id, &rv.N, &verdict, &rv.Summary, &submitted); err != nil {
				rows.Close()
				return s.fail("reviews", err)
			}
			rv.ID, rv.Verdict = core.ReviewID(id), core.Verdict(verdict)
			if rv.SubmittedAt, err = parseTS(submitted); err != nil {
				rows.Close()
				return s.fail("reviews", err)
			}
			index[rv.ID] = len(out)
			out = append(out, rv)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return s.fail("reviews", err)
		}
		rows.Close()
		if err := loadReviewChildren(q, sid, out, index); err != nil {
			return s.fail("review children", err)
		}
		return nil
	})
	return out, err
}

// loadReviewChildren fills subtasks, items and decisions for the reviews of one session.
func loadReviewChildren(q querier, sid core.SessionID, out []core.Review, index map[core.ReviewID]int) error {
	subs, err := q.Query("SELECT review_id, subtask_id FROM review_subtasks WHERE review_id IN (SELECT id FROM reviews WHERE session_id = ?) ORDER BY review_id, subtask_id", string(sid))
	if err != nil {
		return err
	}
	for subs.Next() {
		var rid, st string
		if err := subs.Scan(&rid, &st); err != nil {
			subs.Close()
			return err
		}
		i := index[core.ReviewID(rid)]
		out[i].Subtasks = append(out[i].Subtasks, core.SubtaskID(st))
	}
	if err := subs.Err(); err != nil {
		subs.Close()
		return err
	}
	subs.Close()

	items, err := q.Query("SELECT review_id, id, kind, anchor_subtask_id, anchor_revision_n, anchor_hunk_id, anchor_file, anchor_side, anchor_start, anchor_count, anchor_text, body, replacement, scope, tag, category, thread_id, edit_before, edit_after, reason, item_subtask_id, outdated FROM review_items WHERE review_id IN (SELECT id FROM reviews WHERE session_id = ?) ORDER BY review_id, ord", string(sid))
	if err != nil {
		return err
	}
	for items.Next() {
		var rid string
		it, err := scanReviewItem(items, &rid)
		if err != nil {
			items.Close()
			return err
		}
		i := index[core.ReviewID(rid)]
		out[i].Items = append(out[i].Items, it)
	}
	if err := items.Err(); err != nil {
		items.Close()
		return err
	}
	items.Close()

	decs, err := q.Query("SELECT review_id, hunk_id, verdict, dwell_ms FROM review_decisions WHERE review_id IN (SELECT id FROM reviews WHERE session_id = ?) ORDER BY review_id, rowid", string(sid))
	if err != nil {
		return err
	}
	defer decs.Close()
	for decs.Next() {
		var rid, hunk, verdict string
		var d core.HunkDecision
		if err := decs.Scan(&rid, &hunk, &verdict, &d.DwellMS); err != nil {
			return err
		}
		d.Hunk, d.Verdict = core.HunkID(hunk), core.HunkVerdict(verdict)
		i := index[core.ReviewID(rid)]
		out[i].Decisions = append(out[i].Decisions, d)
	}
	return decs.Err()
}

// scanReviewItem reads one review_items row whose first column is review_id (stored in rid).
func scanReviewItem(r scanner, rid *string) (core.Item, error) {
	var it core.Item
	var id, kind, scope string
	var aSub, aHunk, aFile, aSide, aText, replacement, tag, category, thread, before, after sql.NullString
	var aRev, aStart, aCount sql.NullInt64
	var outdated int
	var itemSub string
	err := r.Scan(rid, &id, &kind, &aSub, &aRev, &aHunk, &aFile, &aSide, &aStart, &aCount, &aText, &it.Body,
		&replacement, &scope, &tag, &category, &thread, &before, &after, &it.Reason, &itemSub, &outdated)
	if err != nil {
		return it, err
	}
	it.ID, it.Kind, it.Scope = core.ItemID(id), core.ItemKind(kind), core.Scope(scope)
	it.Subtask, it.Outdated = core.SubtaskID(itemSub), outdated != 0
	it.Tag, it.Category = optTag(tag), optCategory(category)
	it.Thread = core.ThreadID(thread.String)
	it.EditBefore, it.EditAfter = core.SHA(before.String), core.SHA(after.String)
	if aFile.Valid {
		a := &core.Anchor{
			Subtask:  core.SubtaskID(aSub.String),
			Revision: int(aRev.Int64),
			Hunk:     core.HunkID(aHunk.String),
			File:     aFile.String,
			Side:     core.Side(aSide.String),
			Range:    core.LineRange{Start: int(aStart.Int64), Count: int(aCount.Int64)},
		}
		if aText.Valid {
			if err := json.Unmarshal([]byte(aText.String), &a.Text); err != nil {
				return it, err
			}
		}
		it.Anchor = a
	}
	if replacement.Valid {
		if err := json.Unmarshal([]byte(replacement.String), &it.Replacement); err != nil {
			return it, err
		}
	}
	return it, nil
}

func (s *DB) Directives(ctx context.Context, sid core.SessionID) ([]core.Directive, error) {
	var out []core.Directive
	err := s.read(ctx, func(q *sql.DB) error {
		rows, err := q.Query("SELECT id, text, source_item, created_at, withdrawn FROM directives WHERE session_id = ? ORDER BY created_at, id", string(sid))
		if err != nil {
			return s.fail("directives", err)
		}
		defer rows.Close()
		for rows.Next() {
			var d core.Directive
			var id, src, created string
			var withdrawn int
			if err := rows.Scan(&id, &d.Text, &src, &created, &withdrawn); err != nil {
				return s.fail("directives", err)
			}
			d.ID, d.SourceItem, d.Withdrawn = core.DirectiveID(id), core.ItemID(src), withdrawn != 0
			if d.CreatedAt, err = parseTS(created); err != nil {
				return s.fail("directives", err)
			}
			out = append(out, d)
		}
		return rows.Err()
	})
	return out, err
}

func (s *DB) StaleMarks(ctx context.Context, sid core.SessionID) ([]core.StaleMark, error) {
	var out []core.StaleMark
	err := s.read(ctx, func(q *sql.DB) error {
		rows, err := q.Query("SELECT subtask_id, cause, kind, detail FROM stale_marks WHERE session_id = ? ORDER BY subtask_id, cause", string(sid))
		if err != nil {
			return s.fail("stale_marks", err)
		}
		defer rows.Close()
		for rows.Next() {
			var m core.StaleMark
			var st, cause, kind string
			if err := rows.Scan(&st, &cause, &kind, &m.Detail); err != nil {
				return s.fail("stale_marks", err)
			}
			m.Subtask, m.Cause, m.Kind = core.SubtaskID(st), core.StaleCause(cause), core.StaleKind(kind)
			out = append(out, m)
		}
		return rows.Err()
	})
	return out, err
}

const checkCols = "run_id, subtask_id, revision_n, name, status, required, exit_code, duration_ms, log_tail, config_hash"

func scanCheck(r scanner) (core.CheckRecord, error) {
	var c core.CheckRecord
	var run, sub, name, status string
	var required int
	err := r.Scan(&run, &sub, &c.Revision, &name, &status, &required, &c.Result.ExitCode,
		&c.Result.DurationMS, &c.Result.LogTail, &c.ConfigHash)
	if err != nil {
		return c, err
	}
	c.Run, c.Subtask = core.CheckRunID(run), core.SubtaskID(sub)
	c.Result.Name, c.Result.Status, c.Result.Required = name, core.CheckStatus(status), required != 0
	return c, nil
}

// CheckResults returns the latest run per (subtask, name). A run for an older revision is unverified.
func (s *DB) CheckResults(ctx context.Context, sid core.SessionID) ([]core.CheckRecord, error) {
	var out []core.CheckRecord
	err := s.read(ctx, func(q *sql.DB) error {
		rows, err := q.Query("SELECT "+checkCols+", (SELECT revision FROM subtasks WHERE subtasks.id = c.subtask_id) FROM check_runs c "+
			"WHERE c.session_id = ? AND c.started_seq = (SELECT MAX(started_seq) FROM check_runs p WHERE p.session_id = c.session_id "+
			"AND p.subtask_id = c.subtask_id AND p.name = c.name) ORDER BY c.subtask_id, c.name", string(sid))
		if err != nil {
			return s.fail("check_results", err)
		}
		defer rows.Close()
		for rows.Next() {
			var curRev sql.NullInt64
			var c core.CheckRecord
			var run, sub, name, status string
			var required int
			err := rows.Scan(&run, &sub, &c.Revision, &name, &status, &required, &c.Result.ExitCode,
				&c.Result.DurationMS, &c.Result.LogTail, &c.ConfigHash, &curRev)
			if err != nil {
				return s.fail("check_results", err)
			}
			c.Run, c.Subtask = core.CheckRunID(run), core.SubtaskID(sub)
			c.Result.Name, c.Result.Status, c.Result.Required = name, core.CheckStatus(status), required != 0
			if !curRev.Valid || int64(c.Revision) != curRev.Int64 {
				c.Result.Status = core.CheckStatusUnverified
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

// CheckRuns returns the latest run per name for one revision (the current revision when rev is 0).
func (s *DB) CheckRuns(ctx context.Context, sid core.SessionID, st core.SubtaskID, rev int) ([]core.CheckRecord, error) {
	var out []core.CheckRecord
	err := s.read(ctx, func(q *sql.DB) error {
		revExpr, revArg := "?", any(rev)
		if rev == 0 {
			revExpr, revArg = "(SELECT revision FROM subtasks WHERE id = ?)", any(string(st))
		}
		query := "SELECT " + checkCols + " FROM check_runs c WHERE c.session_id = ? AND c.subtask_id = ? AND c.revision_n = " + revExpr +
			" AND c.started_seq = (SELECT MAX(started_seq) FROM check_runs p WHERE p.session_id = c.session_id AND p.subtask_id = c.subtask_id " +
			"AND p.revision_n = c.revision_n AND p.name = c.name) ORDER BY c.name"
		rows, err := q.Query(query, string(sid), string(st), revArg)
		if err != nil {
			return s.fail("check_runs", err)
		}
		defer rows.Close()
		for rows.Next() {
			c, err := scanCheck(rows)
			if err != nil {
				return s.fail("check_runs", err)
			}
			out = append(out, c)
		}
		return rows.Err()
	})
	return out, err
}

func (s *DB) RuleChanges(ctx context.Context, pid core.ProjectID) ([]core.RuleChange, error) {
	var out []core.RuleChange
	err := s.read(ctx, func(q *sql.DB) error {
		rows, err := q.Query("SELECT id, path, rationale, backup, before_hash, after_hash, evidence, reverted, created_at, project_id, session_id FROM rule_changes WHERE project_id = ? ORDER BY created_at, id", string(pid))
		if err != nil {
			return s.fail("rule_changes", err)
		}
		defer rows.Close()
		for rows.Next() {
			var rc core.RuleChange
			var id, evidence, created, proj, sess string
			var reverted int
			if err := rows.Scan(&id, &rc.Path, &rc.Rationale, &rc.Backup, &rc.BeforeHash, &rc.AfterHash, &evidence, &reverted, &created, &proj, &sess); err != nil {
				return s.fail("rule_changes", err)
			}
			rc.ID, rc.Reverted = core.RuleChangeID(id), reverted != 0
			rc.Project, rc.Session = core.ProjectID(proj), core.SessionID(sess)
			if err := json.Unmarshal([]byte(evidence), &rc.Evidence); err != nil {
				return s.fail("rule_changes", err)
			}
			if rc.CreatedAt, err = parseTS(created); err != nil {
				return s.fail("rule_changes", err)
			}
			out = append(out, rc)
		}
		return rows.Err()
	})
	return out, err
}

const proposalCols = "id, project_id, toml, rationale, hash, state, source, created_at"

func scanProposal(r scanner) (core.Proposal, error) {
	var p core.Proposal
	var id, proj, created string
	err := r.Scan(&id, &proj, &p.TOML, &p.Rationale, &p.Hash, &p.State, &p.Source, &created)
	if err != nil {
		return p, err
	}
	p.ID, p.Project = core.ProposalID(id), core.ProjectID(proj)
	p.CreatedAt, err = parseTS(created)
	return p, err
}

func (s *DB) Proposals(ctx context.Context, pid core.ProjectID) ([]core.Proposal, error) {
	var out []core.Proposal
	err := s.read(ctx, func(q *sql.DB) error {
		rows, err := q.Query("SELECT "+proposalCols+" FROM config_proposals WHERE project_id = ? ORDER BY created_at, id", string(pid))
		if err != nil {
			return s.fail("proposals", err)
		}
		defer rows.Close()
		for rows.Next() {
			p, err := scanProposal(rows)
			if err != nil {
				return s.fail("proposals", err)
			}
			out = append(out, p)
		}
		return rows.Err()
	})
	return out, err
}

func (s *DB) Proposal(ctx context.Context, id core.ProposalID) (core.Proposal, error) {
	var out core.Proposal
	err := s.read(ctx, func(q *sql.DB) error {
		p, err := scanProposal(q.QueryRow("SELECT "+proposalCols+" FROM config_proposals WHERE id = ?", string(id)))
		if errors.Is(err, sql.ErrNoRows) {
			return notFound("proposal", string(id), "stile config")
		}
		if err != nil {
			return s.fail("proposal", err)
		}
		out = p
		return nil
	})
	return out, err
}

// MarkVisited records viewed step keys. It is UI state: no event, and it survives a rebuild.
func (s *DB) MarkVisited(ctx context.Context, sid core.SessionID, st core.SubtaskID, rev int, keys []string) error {
	if err := s.ensureClean(ctx); err != nil {
		return err
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return core.E(core.ErrUnavailable, "the ledger is closed", "restart stile")
	}
	tx, err := s.writer.Begin()
	if err != nil {
		return s.fail("mark_visited", err)
	}
	now := tsText(s.clock())
	for _, k := range keys {
		if _, err := tx.Exec("INSERT OR IGNORE INTO visited_steps(session_id, subtask_id, revision_n, step_key, visited_at) VALUES(?,?,?,?,?)",
			string(sid), string(st), rev, k, now); err != nil {
			_ = tx.Rollback()
			return s.fail("mark_visited", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return s.fail("mark_visited", err)
	}
	return nil
}

func (s *DB) Visited(ctx context.Context, sid core.SessionID, st core.SubtaskID, rev int) ([]string, error) {
	var out []string
	err := s.read(ctx, func(q *sql.DB) error {
		rows, err := q.Query("SELECT step_key FROM visited_steps WHERE session_id = ? AND subtask_id = ? AND revision_n = ? ORDER BY step_key",
			string(sid), string(st), rev)
		if err != nil {
			return s.fail("visited", err)
		}
		defer rows.Close()
		for rows.Next() {
			var k string
			if err := rows.Scan(&k); err != nil {
				return s.fail("visited", err)
			}
			out = append(out, k)
		}
		return rows.Err()
	})
	return out, err
}

// ---- deletion ----

// DeleteSession removes the session's index rows and forgets its log state. Files are left to the caller,
// which removes the directory first. Project-log rows (rule changes, config) survive.
func (s *DB) DeleteSession(ctx context.Context, sid core.SessionID) error {
	if err := s.ensureClean(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return core.E(core.ErrUnavailable, "the ledger is closed", "restart stile")
	}
	tx, err := s.writer.Begin()
	if err != nil {
		return s.fail("delete_session", err)
	}
	if err := deleteSessionRows(tx, string(sid)); err != nil {
		_ = tx.Rollback()
		return s.fail("delete_session", err)
	}
	if err := tx.Commit(); err != nil {
		return s.fail("delete_session", err)
	}
	s.logsMu.Lock()
	delete(s.logs, "s/"+string(sid))
	s.logsMu.Unlock()
	return nil
}

// deleteSessionRows deletes one session from every session-scoped table, children first.
func deleteSessionRows(tx *sql.Tx, sid string) error {
	stmts := []string{
		"DELETE FROM hunk_reviews WHERE session_id = ?",
		"DELETE FROM hunks WHERE session_id = ?",
		"DELETE FROM revisions WHERE session_id = ?",
		"DELETE FROM subtask_deps WHERE session_id = ?",
		"DELETE FROM stale_marks WHERE session_id = ?",
		"DELETE FROM check_runs WHERE session_id = ?",
		"DELETE FROM reviews WHERE session_id = ?",
		"DELETE FROM thread_items WHERE session_id = ?",
		"DELETE FROM threads WHERE session_id = ?",
		"DELETE FROM directives WHERE session_id = ?",
		"DELETE FROM subtasks WHERE session_id = ?",
		"DELETE FROM plan_findings WHERE session_id = ?",
		"DELETE FROM plan_reviews WHERE session_id = ?",
		"DELETE FROM plan_submissions WHERE session_id = ?",
		"DELETE FROM research_rules WHERE session_id = ?",
		"DELETE FROM session_research WHERE session_id = ?",
		"DELETE FROM suggestion_outcomes WHERE session_id = ?",
		"DELETE FROM human_edits WHERE session_id = ?",
		"DELETE FROM projection_errors WHERE session_id = ?",
		"DELETE FROM visited_steps WHERE session_id = ?",
		"DELETE FROM agent_turns WHERE session_id = ?",
		"DELETE FROM apply_runs WHERE session_id = ?",
		"DELETE FROM setup_runs WHERE session_id = ?",
		"DELETE FROM event_labels WHERE session_id = ?",
		"DELETE FROM events WHERE session_id = ?",
		"DELETE FROM log_state WHERE session_id = ?",
		"DELETE FROM sessions WHERE id = ?",
	}
	for _, q := range stmts {
		if _, err := tx.Exec(q, sid); err != nil {
			return fmt.Errorf("%s: %w", q, err)
		}
	}
	return nil
}

// DeleteProject deletes every session of the project, then the project's own rows and project log.
func (s *DB) DeleteProject(ctx context.Context, pid core.ProjectID) error {
	if err := s.ensureClean(ctx); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return core.E(core.ErrUnavailable, "the ledger is closed", "restart stile")
	}
	tx, err := s.writer.Begin()
	if err != nil {
		return s.fail("delete_project", err)
	}
	if err := deleteProjectRows(tx, string(pid)); err != nil {
		_ = tx.Rollback()
		return s.fail("delete_project", err)
	}
	if err := tx.Commit(); err != nil {
		return s.fail("delete_project", err)
	}
	s.logsMu.Lock()
	for key, lg := range s.logs {
		if lg.project == pid {
			delete(s.logs, key)
		}
	}
	s.logsMu.Unlock()
	return nil
}

func deleteProjectRows(tx *sql.Tx, pid string) error {
	rows, err := tx.Query("SELECT id FROM sessions WHERE project_id = ?", pid)
	if err != nil {
		return err
	}
	var sids []string
	for rows.Next() {
		var sid string
		if err := rows.Scan(&sid); err != nil {
			rows.Close()
			return err
		}
		sids = append(sids, sid)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, sid := range sids {
		if err := deleteSessionRows(tx, sid); err != nil {
			return err
		}
	}
	stmts := []string{
		"DELETE FROM event_labels WHERE event_id IN (SELECT id FROM events WHERE project_id = ?)",
		"DELETE FROM events WHERE project_id = ?",
		"DELETE FROM log_state WHERE project_id = ?",
		"DELETE FROM config_approvals WHERE project_id = ?",
		"DELETE FROM config_proposals WHERE project_id = ?",
		"DELETE FROM rule_changes WHERE project_id = ?",
		"DELETE FROM projects WHERE id = ?",
	}
	for _, q := range stmts {
		if _, err := tx.Exec(q, pid); err != nil {
			return fmt.Errorf("%s: %w", q, err)
		}
	}
	return nil
}

// subtaskStatus reads the stored status of one subtask.
func subtaskStatus(q querier, id string) (core.SubtaskStatus, error) {
	var status string
	if err := q.QueryRow("SELECT status FROM subtasks WHERE id = ?", id).Scan(&status); err != nil {
		return "", fmt.Errorf("subtask %s: %w", id, err)
	}
	return core.SubtaskStatus(status), nil
}
