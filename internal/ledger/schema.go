package ledger

import (
	"database/sql"
	"net/url"

	_ "modernc.org/sqlite" // registers the "sqlite" driver (pure Go, CGO_ENABLED=0)
)

// schemaVersion is stored in PRAGMA user_version. The index is derived data, so there are no migrations:
// an older index is rebuilt from the logs.
const schemaVersion = 1

const ddl = `
CREATE TABLE log_state(log_key TEXT PRIMARY KEY, path TEXT NOT NULL, project_id TEXT NOT NULL,
  session_id TEXT, byte_size INTEGER NOT NULL, last_seq INTEGER NOT NULL, tail_sha256 BLOB NOT NULL);

CREATE TABLE events(id TEXT PRIMARY KEY,
  seq INTEGER NOT NULL, log_key TEXT NOT NULL REFERENCES log_state(log_key),
  ts TEXT NOT NULL,
  project_id TEXT NOT NULL, session_id TEXT NOT NULL DEFAULT '', actor TEXT NOT NULL,
  type TEXT NOT NULL, skill_version TEXT NOT NULL DEFAULT '', payload TEXT NOT NULL);
CREATE INDEX events_session ON events(session_id, seq);
CREATE INDEX events_type ON events(type, id);
CREATE INDEX events_project ON events(project_id, id);
CREATE TABLE event_labels(event_id TEXT NOT NULL REFERENCES events(id) ON DELETE CASCADE,
  tag TEXT NOT NULL DEFAULT '', category TEXT NOT NULL DEFAULT '', session_id TEXT NOT NULL DEFAULT '',
  PRIMARY KEY(event_id, tag, category));
CREATE INDEX event_labels_tag ON event_labels(tag, category);

CREATE TABLE projects(id TEXT PRIMARY KEY, path TEXT NOT NULL, name TEXT NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE sessions(id TEXT PRIMARY KEY, project_id TEXT NOT NULL REFERENCES projects(id),
  objective TEXT NOT NULL, tier TEXT NOT NULL, status TEXT NOT NULL,
  branch TEXT NOT NULL, base_branch TEXT NOT NULL, worktree_dir TEXT NOT NULL, admin_dir TEXT NOT NULL,
  base_commit TEXT NOT NULL,
  skill_version TEXT NOT NULL, adapter TEXT NOT NULL, created_at TEXT NOT NULL,
  archived_at TEXT, refs_keep_until TEXT);
CREATE INDEX sessions_project ON sessions(project_id, created_at);
CREATE TABLE session_research(session_id TEXT PRIMARY KEY REFERENCES sessions(id), markdown TEXT NOT NULL);
CREATE TABLE research_rules(session_id TEXT NOT NULL REFERENCES sessions(id), ord INTEGER NOT NULL,
  text TEXT NOT NULL, source TEXT NOT NULL, confidence TEXT NOT NULL, applies_to TEXT NOT NULL,
  precedent TEXT NOT NULL DEFAULT '', PRIMARY KEY(session_id, ord));

CREATE TABLE subtasks(id TEXT PRIMARY KEY, session_id TEXT NOT NULL REFERENCES sessions(id),
  parent_id TEXT,
  ord INTEGER NOT NULL, title TEXT NOT NULL, objective_clause TEXT NOT NULL,
  files_hint TEXT NOT NULL DEFAULT '[]', status TEXT NOT NULL,
  revision INTEGER NOT NULL DEFAULT 0);
CREATE INDEX subtasks_session ON subtasks(session_id, ord);
CREATE TABLE subtask_deps(session_id TEXT NOT NULL, subtask_id TEXT NOT NULL, depends_on TEXT NOT NULL,
  ord INTEGER NOT NULL, PRIMARY KEY(subtask_id, depends_on));

CREATE TABLE revisions(id TEXT PRIMARY KEY, session_id TEXT NOT NULL,
  subtask_id TEXT NOT NULL REFERENCES subtasks(id) ON DELETE CASCADE, n INTEGER NOT NULL,
  commit_sha TEXT NOT NULL, parent_sha TEXT NOT NULL, actor TEXT NOT NULL,
  message TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL,
  step_gap INTEGER NOT NULL DEFAULT 0, hunk_gap INTEGER NOT NULL DEFAULT 0, max_lines INTEGER NOT NULL DEFAULT 0,
  UNIQUE(subtask_id, n));
CREATE TABLE hunks(id TEXT PRIMARY KEY, session_id TEXT NOT NULL, subtask_id TEXT NOT NULL,
  revision_n INTEGER NOT NULL, ord INTEGER NOT NULL, file TEXT NOT NULL, old_path TEXT NOT NULL DEFAULT '',
  kind TEXT NOT NULL, old_start INTEGER NOT NULL, old_count INTEGER NOT NULL,
  new_start INTEGER NOT NULL, new_count INTEGER NOT NULL, fingerprint TEXT NOT NULL,
  oversized INTEGER NOT NULL DEFAULT 0, why TEXT NOT NULL DEFAULT '', alt_rejected TEXT NOT NULL DEFAULT '',
  breaks_if TEXT NOT NULL DEFAULT '', waived_reason TEXT NOT NULL DEFAULT '', status TEXT NOT NULL,
  FOREIGN KEY(subtask_id, revision_n) REFERENCES revisions(subtask_id, n) ON DELETE CASCADE);
CREATE INDEX hunks_rev ON hunks(subtask_id, revision_n, ord);

CREATE TABLE threads(id TEXT PRIMARY KEY, session_id TEXT NOT NULL,
  subtask_id TEXT NOT NULL DEFAULT '', scope TEXT NOT NULL, status TEXT NOT NULL,
  outdated INTEGER NOT NULL DEFAULT 0, blocking INTEGER NOT NULL DEFAULT 0,
  anchor_subtask_id TEXT, anchor_revision_n INTEGER, anchor_hunk_id TEXT, anchor_file TEXT,
  anchor_side TEXT, anchor_start INTEGER, anchor_count INTEGER, anchor_text TEXT);
CREATE INDEX threads_session ON threads(session_id, status);
CREATE TABLE thread_items(id TEXT NOT NULL, thread_id TEXT NOT NULL REFERENCES threads(id) ON DELETE CASCADE,
  session_id TEXT NOT NULL, ord INTEGER NOT NULL, actor TEXT NOT NULL, text TEXT NOT NULL,
  tag TEXT, category TEXT, created_at TEXT NOT NULL, PRIMARY KEY(thread_id, id));

CREATE TABLE reviews(id TEXT PRIMARY KEY, session_id TEXT NOT NULL, n INTEGER NOT NULL,
  verdict TEXT NOT NULL, summary TEXT NOT NULL DEFAULT '', submitted_at TEXT NOT NULL);
CREATE INDEX reviews_session ON reviews(session_id, n);
CREATE TABLE review_subtasks(review_id TEXT NOT NULL REFERENCES reviews(id) ON DELETE CASCADE,
  subtask_id TEXT NOT NULL, PRIMARY KEY(review_id, subtask_id));
CREATE TABLE review_items(review_id TEXT NOT NULL REFERENCES reviews(id) ON DELETE CASCADE, id TEXT NOT NULL,
  session_id TEXT NOT NULL, ord INTEGER NOT NULL, kind TEXT NOT NULL,
  anchor_subtask_id TEXT, anchor_revision_n INTEGER, anchor_hunk_id TEXT, anchor_file TEXT,
  anchor_side TEXT, anchor_start INTEGER, anchor_count INTEGER, anchor_text TEXT,
  body TEXT NOT NULL DEFAULT '', replacement TEXT, scope TEXT NOT NULL,
  tag TEXT, category TEXT, thread_id TEXT, edit_before TEXT, edit_after TEXT,
  reason TEXT NOT NULL DEFAULT '', item_subtask_id TEXT NOT NULL DEFAULT '', outdated INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY(review_id, id));
CREATE TABLE review_decisions(review_id TEXT NOT NULL REFERENCES reviews(id) ON DELETE CASCADE,
  session_id TEXT NOT NULL, hunk_id TEXT NOT NULL, verdict TEXT NOT NULL, dwell_ms INTEGER NOT NULL,
  PRIMARY KEY(review_id, hunk_id));
CREATE TABLE hunk_reviews(event_id TEXT PRIMARY KEY REFERENCES events(id) ON DELETE CASCADE,
  session_id TEXT NOT NULL, subtask_id TEXT NOT NULL, revision_n INTEGER NOT NULL, hunk_id TEXT NOT NULL,
  verdict TEXT NOT NULL, dwell_ms INTEGER NOT NULL, path TEXT NOT NULL, language TEXT NOT NULL, ts TEXT NOT NULL);

CREATE TABLE directives(id TEXT PRIMARY KEY, session_id TEXT NOT NULL, text TEXT NOT NULL,
  source_item TEXT NOT NULL, created_at TEXT NOT NULL, withdrawn INTEGER NOT NULL DEFAULT 0);
CREATE TABLE stale_marks(session_id TEXT NOT NULL, subtask_id TEXT NOT NULL, cause TEXT NOT NULL,
  kind TEXT NOT NULL, detail TEXT NOT NULL DEFAULT '', PRIMARY KEY(subtask_id, cause));
CREATE TABLE check_runs(run_id TEXT PRIMARY KEY, session_id TEXT NOT NULL, subtask_id TEXT NOT NULL,
  revision_n INTEGER NOT NULL, name TEXT NOT NULL, status TEXT NOT NULL, required INTEGER NOT NULL DEFAULT 0,
  exit_code INTEGER NOT NULL DEFAULT 0, duration_ms INTEGER NOT NULL DEFAULT 0, log_tail TEXT NOT NULL DEFAULT '',
  config_hash TEXT NOT NULL DEFAULT '', started_seq INTEGER NOT NULL, finished_at TEXT);
CREATE INDEX check_runs_latest ON check_runs(session_id, subtask_id, name, started_seq);

CREATE TABLE plan_reviews(session_id TEXT PRIMARY KEY REFERENCES sessions(id), smaller_alternative TEXT NOT NULL);
CREATE TABLE plan_findings(session_id TEXT NOT NULL, ord INTEGER NOT NULL, type TEXT NOT NULL,
  subtask_id TEXT NOT NULL DEFAULT '', severity TEXT NOT NULL, text TEXT NOT NULL, PRIMARY KEY(session_id, ord));
CREATE TABLE plan_submissions(event_id TEXT PRIMARY KEY, session_id TEXT NOT NULL, note TEXT NOT NULL, ts TEXT NOT NULL);

CREATE TABLE rule_changes(id TEXT PRIMARY KEY, project_id TEXT NOT NULL, session_id TEXT NOT NULL DEFAULT '',
  path TEXT NOT NULL, rationale TEXT NOT NULL, backup TEXT NOT NULL, before_hash TEXT NOT NULL,
  after_hash TEXT NOT NULL, evidence TEXT NOT NULL, reverted INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL);
CREATE TABLE config_proposals(id TEXT PRIMARY KEY, project_id TEXT NOT NULL, toml TEXT NOT NULL,
  rationale TEXT NOT NULL, hash TEXT NOT NULL, state TEXT NOT NULL, reason TEXT NOT NULL DEFAULT '',
  rejected_by TEXT NOT NULL DEFAULT '', source TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL);
CREATE TABLE config_approvals(project_id TEXT NOT NULL, hash TEXT NOT NULL, proposal_id TEXT NOT NULL,
  approved_at TEXT NOT NULL, PRIMARY KEY(project_id, hash));
CREATE TABLE setup_runs(event_id TEXT PRIMARY KEY, session_id TEXT NOT NULL, ok INTEGER NOT NULL,
  trigger TEXT NOT NULL, log_tail TEXT NOT NULL, config_hash TEXT NOT NULL DEFAULT '',
  retrigger_hash TEXT NOT NULL DEFAULT '', ts TEXT NOT NULL);
CREATE TABLE agent_turns(session_id TEXT NOT NULL, turn INTEGER NOT NULL, trigger TEXT NOT NULL DEFAULT '',
  harness_session TEXT NOT NULL DEFAULT '', status TEXT NOT NULL,
  cost_usd REAL NOT NULL DEFAULT 0, denials TEXT NOT NULL DEFAULT '[]', error_message TEXT NOT NULL DEFAULT '',
  log_tail TEXT NOT NULL DEFAULT '', harness_init INTEGER NOT NULL DEFAULT 0,
  started_ts TEXT NOT NULL, ended_ts TEXT, PRIMARY KEY(session_id, turn));

CREATE TABLE apply_runs(id INTEGER PRIMARY KEY AUTOINCREMENT, session_id TEXT NOT NULL, seq INTEGER NOT NULL,
  mode TEXT NOT NULL, target TEXT NOT NULL, head_before TEXT NOT NULL, head_after TEXT,
  subtasks TEXT NOT NULL, planned TEXT NOT NULL DEFAULT '[]', outcome TEXT NOT NULL,
  reason TEXT NOT NULL DEFAULT '', started_ts TEXT NOT NULL, ended_ts TEXT);
CREATE INDEX apply_runs_session ON apply_runs(session_id, outcome, seq);
CREATE TABLE apply_commits(apply_id INTEGER NOT NULL REFERENCES apply_runs(id) ON DELETE CASCADE,
  subtask_id TEXT NOT NULL, sha TEXT NOT NULL, PRIMARY KEY(apply_id, subtask_id));
CREATE TABLE suggestion_outcomes(item_id TEXT NOT NULL, session_id TEXT NOT NULL,
  outcome TEXT NOT NULL CHECK(outcome IN ('applied','rejected')), reason TEXT NOT NULL DEFAULT '',
  subtask_id TEXT NOT NULL DEFAULT '', revision_n INTEGER NOT NULL DEFAULT 0, PRIMARY KEY(session_id, item_id));
CREATE TABLE human_edits(event_id TEXT PRIMARY KEY, session_id TEXT NOT NULL, subtask_id TEXT NOT NULL,
  before_sha TEXT NOT NULL, after_sha TEXT NOT NULL, files TEXT NOT NULL, tag TEXT, category TEXT,
  reason TEXT NOT NULL DEFAULT '', ts TEXT NOT NULL);

CREATE TABLE projection_errors(event_id TEXT PRIMARY KEY, session_id TEXT NOT NULL, type TEXT NOT NULL,
  error TEXT NOT NULL, ts TEXT NOT NULL);

CREATE TABLE visited_steps(session_id TEXT NOT NULL, subtask_id TEXT NOT NULL, revision_n INTEGER NOT NULL,
  step_key TEXT NOT NULL, visited_at TEXT NOT NULL, PRIMARY KEY(session_id, subtask_id, revision_n, step_key));

PRAGMA user_version = 1;
`

const (
	writerParams = "_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)" +
		"&_pragma=foreign_keys(1)&_txlock=immediate"
	readerParams = "_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)&_pragma=query_only(1)"
)

// openDB returns a pool on the index file at path. The writer pool has one connection; the
// reader pool has four. The file itself is created on first use, not here.
func openDB(path string, writer bool) (*sql.DB, error) {
	params := readerParams
	if writer {
		params = writerParams
	}
	db, err := sql.Open("sqlite", "file:"+(&url.URL{Path: path}).EscapedPath()+"?"+params)
	if err != nil {
		return nil, err
	}
	if writer {
		db.SetMaxOpenConns(1)
	} else {
		db.SetMaxOpenConns(4)
	}
	return db, nil
}

// createSchema runs the DDL, including PRAGMA user_version, inside tx.
func createSchema(tx *sql.Tx) error {
	_, err := tx.Exec(ddl)
	return err
}
