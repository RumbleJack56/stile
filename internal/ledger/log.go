package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"stile/internal/core"
)

// logState is the in-memory state of one log file. mu serialises appends to that log.
type logState struct {
	key     string
	path    string
	project core.ProjectID
	session core.SessionID

	mu      sync.Mutex
	loaded  bool
	size    int64
	lastSeq int64
	tail    []byte
	broken  bool // after a failed fsync or rollback; cleared only by a restart
}

// logKey returns the log key and file path for an event's log.
// Project log: <dataDir>/projects/<pid>/events.jsonl. Session log: .../sessions/<sid>/events.jsonl.
func logKey(dataDir string, pid core.ProjectID, sid core.SessionID) (key, path string) {
	if sid == "" {
		return "p/" + string(pid), filepath.Join(dataDir, "projects", string(pid), "events.jsonl")
	}
	return "s/" + string(sid), filepath.Join(dataDir, "projects", string(pid), "sessions", string(sid), "events.jsonl")
}

// logFor returns the state for the log of ev, creating it on first use. It does no I/O.
func (s *DB) logFor(ev *core.Event) *logState {
	key, path := logKey(s.dataDir, ev.Project, ev.Session)
	s.logsMu.Lock()
	defer s.logsMu.Unlock()
	lg := s.logs[key]
	if lg == nil {
		lg = &logState{key: key, path: path, project: ev.Project, session: ev.Session}
		s.logs[key] = lg
	}
	return lg
}

// rejected is an Append error that matches ErrNotWritten: nothing reached the log.
func rejected(code core.ErrCode, msg, hint string, cause error) error {
	return &core.Error{Code: code, Msg: msg, Hint: hint, Err: sentinel(core.ErrNotWritten, cause)}
}

// unknownDurability is an Append error that matches ErrDurabilityUnknown: the caller must not undo side effects.
func unknownDurability(msg, hint string, cause error) error {
	return &core.Error{Code: core.ErrUnavailable, Msg: msg, Hint: hint, Err: sentinel(core.ErrDurabilityUnknown, cause)}
}

func sentinel(s, cause error) error {
	if cause == nil {
		return s
	}
	return fmt.Errorf("%w: %w", s, cause)
}

// validateBatch applies Append step 1.
func validateBatch(evs []*core.Event) error {
	first := evs[0]
	for _, ev := range evs {
		switch {
		case ev == nil:
			return rejected(core.ErrInvalid, "nil event in batch", "pass events built by the engine", nil)
		case !ev.Type.Known():
			return rejected(core.ErrInvalid, fmt.Sprintf("unknown event type %q", ev.Type), "use a type from the event registry", nil)
		case ev.Project == "":
			return rejected(core.ErrInvalid, "event has no project", "set the project id before appending", nil)
		case ev.Project != first.Project || ev.Session != first.Session:
			return rejected(core.ErrInvalid, "a batch must write to one log", "split the batch by project and session", nil)
		case ev.Type.ProjectScoped() != (ev.Session == ""):
			return rejected(core.ErrInvalid, fmt.Sprintf("event type %s has the wrong scope for its session", ev.Type),
				"project-scoped types go to the project log with no session", nil)
		}
	}
	return nil
}

// Append writes one batch to one log: assigns ID, Seq and TS, appends and fsyncs the lines,
// then projects them into the index. A nil return means the batch is durable.
func (s *DB) Append(ctx context.Context, evs ...*core.Event) error {
	if len(evs) == 0 {
		return nil
	}
	if err := validateBatch(evs); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return rejected(core.ErrUnavailable, "append cancelled before anything was written", "retry the request", ctx.Err())
	}
	if s.dirty.Load() {
		if err := s.Rebuild(ctx); err != nil {
			return rejected(core.ErrUnavailable, "the index is being rebuilt", "retry in a moment", err)
		}
	}

	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.closed {
		return rejected(core.ErrUnavailable, "the ledger is closed", "restart stile", nil)
	}
	lg := s.logFor(evs[0])
	lg.mu.Lock()
	defer lg.mu.Unlock()
	if lg.broken {
		return rejected(core.ErrUnavailable, "the event log is in an unknown state", "restart stile", nil)
	}
	if !lg.loaded {
		if err := s.loadLog(lg); err != nil {
			return err
		}
	}

	now := s.clock().UTC().Truncate(time.Millisecond)
	batch := core.NewULID()
	n := len(evs)
	var buf []byte
	for i, ev := range evs {
		ev.ID = core.NewULID()
		ev.Seq = lg.lastSeq + int64(i) + 1
		ev.TS = now
		line, err := encodeLine(frame{
			Fmt: 1, Batch: batch, BI: i, BN: n,
			ID: ev.ID, Seq: ev.Seq, TS: ev.TS,
			Project: ev.Project, Session: ev.Session, Actor: ev.Actor, Type: ev.Type,
			Payload: ev.Payload, SkillVersion: ev.SkillVersion,
		})
		if err != nil {
			return rejected(core.ErrInvalid, fmt.Sprintf("payload of %s is not valid JSON", ev.Type), "fix the payload encoding", err)
		}
		buf = append(buf, line...)
	}

	dir := filepath.Dir(lg.path)
	if err := s.mkdirLogDir(dir); err != nil {
		return rejected(core.ErrUnavailable, "cannot create the log directory", "check disk space and permissions on "+s.dataDir, err)
	}
	_, statErr := os.Stat(lg.path)
	created := errors.Is(statErr, fs.ErrNotExist)
	f, err := os.OpenFile(lg.path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o600)
	if err != nil {
		return rejected(core.ErrUnavailable, "cannot open the event log", "check disk space and permissions on "+dir, err)
	}
	defer f.Close()

	w, err := s.write(f, buf)
	if err != nil || w != len(buf) {
		if terr := f.Truncate(lg.size); terr == nil {
			if serr := f.Sync(); serr == nil {
				return rejected(core.ErrUnavailable, "the event write failed and was rolled back",
					"check disk space and permissions on "+dir, err)
			}
		}
		lg.broken = true
		return unknownDurability("the event write failed and could not be rolled back", "restart stile; the batch is kept if it reached disk", err)
	}
	if err := f.Sync(); err != nil {
		lg.broken = true
		return unknownDurability("fsync of the event log failed", "restart stile; the batch is kept if it reached disk", err)
	}
	if created {
		if err := fsyncDir(dir); err != nil {
			lg.broken = true
			return unknownDurability("fsync of the log directory failed", "restart stile; the batch is kept if it reached disk", err)
		}
	}
	if err := f.Close(); err != nil {
		s.log.Warn("closing the event log after a durable write", "err", err)
	}

	lg.size += int64(len(buf))
	lg.lastSeq += int64(n)
	tail, err := tailHash(lg.path, lg.size)
	if err != nil {
		lg.broken = true
		s.log.Error("cannot hash the event log tail; the log is marked broken", "log", lg.key, "err", err)
	} else {
		lg.tail = tail
	}

	// The batch is durable. A projection failure only marks the index dirty; it is not returned.
	stored := make([]core.Event, len(evs))
	for i, ev := range evs {
		stored[i] = *ev
	}
	if err := s.indexBatch(s.writer, lg, stored); err != nil {
		s.dirty.Store(true)
		s.log.Error("index transaction failed after a durable append; the index will be rebuilt", "log", lg.key, "err", err)
	}
	return nil
}

// loadLog reads a log's state from its file on first use, truncating a torn tail.
func (s *DB) loadLog(lg *logState) error {
	res, err := scanLog(lg.path, 0, 0)
	if err != nil {
		return rejected(core.ErrInternal, "cannot read the event log", corruptHint(lg.path), err)
	}
	if res.Torn {
		if err := truncateTail(lg.path, res.CommittedOff); err != nil {
			return rejected(core.ErrUnavailable, "cannot truncate a torn event log tail", "check disk space and permissions", err)
		}
		s.log.Warn("truncated a torn tail of the event log", "log", lg.key, "bytes_removed", res.FileSize-res.CommittedOff)
	}
	tail, err := tailHash(lg.path, res.CommittedOff)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return rejected(core.ErrUnavailable, "cannot read the event log", "check permissions on "+lg.path, err)
	}
	lg.size, lg.lastSeq, lg.tail = res.CommittedOff, res.LastSeq, tail
	lg.loaded = true
	return nil
}

// truncateTail cuts a log file to size and fsyncs it.
func truncateTail(path string, size int64) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	if err := f.Truncate(size); err != nil {
		return err
	}
	return f.Sync()
}

// mkdirLogDir creates dir with mode 0700 and fsyncs the parent of each directory it created.
func (s *DB) mkdirLogDir(dir string) error {
	var missing []string
	for d := dir; d != s.dataDir; d = filepath.Dir(d) {
		if _, err := os.Stat(d); err == nil {
			break
		}
		missing = append(missing, d)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for _, d := range missing {
		if err := fsyncDir(filepath.Dir(d)); err != nil {
			return err
		}
	}
	return nil
}

// fsyncDir makes a directory entry change (a created file or renamed index) durable.
func fsyncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return d.Sync()
}

// indexBatch writes one batch into db in one transaction: the log state, the events and their labels,
// then the projections. evs must already carry their ID, Seq and TS.
func (s *DB) indexBatch(db *sql.DB, lg *logState, evs []core.Event) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	if err := s.writeBatch(tx, lg, evs); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// writeBatch upserts the log state, inserts the events and labels, then projects each event inside its own
// savepoint. A projection error is recorded in projection_errors and the other events still project.
func (s *DB) writeBatch(tx *sql.Tx, lg *logState, evs []core.Event) error {
	tail := lg.tail
	if tail == nil {
		tail = []byte{} // tail_sha256 is NOT NULL; a log with no bytes has no tail
	}
	var sessionArg any
	if lg.session != "" {
		sessionArg = string(lg.session)
	}
	if _, err := tx.Exec(`INSERT INTO log_state(log_key, path, project_id, session_id, byte_size, last_seq, tail_sha256)
		VALUES(?,?,?,?,?,?,?)
		ON CONFLICT(log_key) DO UPDATE SET path=excluded.path, byte_size=excluded.byte_size,
		last_seq=excluded.last_seq, tail_sha256=excluded.tail_sha256`,
		lg.key, lg.path, string(lg.project), sessionArg, lg.size, lg.lastSeq, tail); err != nil {
		return err
	}
	for _, ev := range evs {
		if _, err := tx.Exec(`INSERT INTO events(id, seq, log_key, ts, project_id, session_id, actor, type, skill_version, payload)
			VALUES(?,?,?,?,?,?,?,?,?,?)`,
			ev.ID, ev.Seq, lg.key, tsText(ev.TS), string(ev.Project), string(ev.Session), string(ev.Actor),
			string(ev.Type), ev.SkillVersion, string(ev.Payload)); err != nil {
			return err
		}
		for _, l := range labelsOf(ev) {
			if _, err := tx.Exec("INSERT OR IGNORE INTO event_labels(event_id, tag, category, session_id) VALUES(?,?,?,?)",
				ev.ID, l.Tag, l.Category, string(ev.Session)); err != nil {
				return err
			}
		}
	}
	return s.projectEach(tx, evs)
}

// projectEach runs project for every event inside its own savepoint.
func (s *DB) projectEach(tx *sql.Tx, evs []core.Event) error {
	for _, ev := range evs {
		if _, err := tx.Exec("SAVEPOINT ev_proj"); err != nil {
			return err
		}
		if err := project(tx, ev); err != nil {
			if _, err := tx.Exec("ROLLBACK TO ev_proj"); err != nil {
				return err
			}
			if _, err := tx.Exec("RELEASE ev_proj"); err != nil {
				return err
			}
			msg := fmt.Sprintf("projection failed for event %s (%s): %v", ev.ID, ev.Type, err)
			s.log.Error("projection failed; event quarantined", "event", ev.ID, "type", ev.Type, "err", err)
			if _, err := tx.Exec("INSERT INTO projection_errors(event_id, session_id, type, error, ts) VALUES(?,?,?,?,?)",
				ev.ID, string(ev.Session), string(ev.Type), msg, tsText(ev.TS)); err != nil {
				return err
			}
			continue
		}
		if _, err := tx.Exec("RELEASE ev_proj"); err != nil {
			return err
		}
	}
	return nil
}
