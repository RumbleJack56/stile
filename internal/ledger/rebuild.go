package ledger

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"stile/internal/core"
)

// logRef is one log file found on disk.
type logRef struct {
	Key     string
	Path    string
	Project core.ProjectID
	Session core.SessionID
}

// enumerateLogs lists the project logs, then the session logs. Project logs come first because
// sessions reference projects.
func enumerateLogs(dataDir string) ([]logRef, error) {
	projDirs, err := os.ReadDir(filepath.Join(dataDir, "projects"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var projects, sessions []logRef
	for _, pd := range projDirs {
		if !pd.IsDir() {
			continue
		}
		pid := core.ProjectID(pd.Name())
		key, path := logKey(dataDir, pid, "")
		if exists(path) {
			projects = append(projects, logRef{Key: key, Path: path, Project: pid})
		}
		sessDirs, err := os.ReadDir(filepath.Join(dataDir, "projects", pd.Name(), "sessions"))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, sd := range sessDirs {
			if !sd.IsDir() {
				continue
			}
			sid := core.SessionID(sd.Name())
			key, path := logKey(dataDir, pid, sid)
			if exists(path) {
				sessions = append(sessions, logRef{Key: key, Path: path, Project: pid, Session: sid})
			}
		}
	}
	return append(projects, sessions...), nil
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// quickCheck runs PRAGMA quick_check; anything other than "ok" is a failure.
func quickCheck(db *sql.DB) error {
	rows, err := db.Query("PRAGMA quick_check")
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r string
		if err := rows.Scan(&r); err != nil {
			return err
		}
		if r != "ok" {
			return fmt.Errorf("quick_check: %s", r)
		}
	}
	return rows.Err()
}

// logRow is one log_state row.
type logRow struct {
	size    int64
	lastSeq int64
	tail    []byte
}

func readLogState(db *sql.DB) (map[string]logRow, error) {
	rows, err := db.Query("SELECT log_key, byte_size, last_seq, tail_sha256 FROM log_state")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]logRow{}
	for rows.Next() {
		var key string
		var r logRow
		if err := rows.Scan(&key, &r.size, &r.lastSeq, &r.tail); err != nil {
			return nil, err
		}
		out[key] = r
	}
	return out, rows.Err()
}

// verifyOrRebuild is the Open-time check. It keeps a healthy index, catches it up from the logs'
// new bytes, or rebuilds it.
func (s *DB) verifyOrRebuild(ctx context.Context) error {
	if err := s.openPools(); err != nil {
		return err
	}
	if !exists(s.indexPath()) {
		return s.Rebuild(ctx)
	}
	if err := quickCheck(s.writer); err != nil {
		s.log.Warn("index.db failed quick_check; keeping it aside and rebuilding", "err", err)
		if err := s.moveIndexAside(); err != nil {
			return err
		}
		return s.Rebuild(ctx)
	}
	var ver int
	if err := s.writer.QueryRow("PRAGMA user_version").Scan(&ver); err != nil {
		return s.fail("user_version", err)
	}
	switch {
	case ver > schemaVersion:
		return core.E(core.ErrUnavailable, "index.db was written by a newer stile",
			"upgrade stile, or delete index.db to rebuild it with this version")
	case ver < schemaVersion:
		return s.Rebuild(ctx)
	}
	if err := s.catchUp(ctx); err != nil {
		s.log.Warn("catching the index up from the logs failed; rebuilding", "err", err)
		return s.Rebuild(ctx)
	}
	return nil
}

// moveIndexAside renames a corrupt index (and its WAL side files) to index.db.corrupt-<unix> and reopens the pools.
func (s *DB) moveIndexAside() error {
	if err := s.closePools(); err != nil {
		s.log.Warn("closing the corrupt index", "err", err)
	}
	stamp := fmt.Sprintf(".corrupt-%d", time.Now().Unix())
	for _, suffix := range []string{"", "-wal", "-shm"} {
		src := s.indexPath() + suffix
		if !exists(src) {
			continue
		}
		if err := os.Rename(src, src+stamp); err != nil {
			return core.Wrap(err, core.ErrInternal, "move corrupt index aside")
		}
	}
	if err := fsyncDir(s.dataDir); err != nil {
		return core.Wrap(err, core.ErrInternal, "sync data directory")
	}
	return s.openPools()
}

// catchUp brings the index up to date when every logged byte is still present and unchanged.
// Any mismatch means the index cannot be trusted, and it is rebuilt.
func (s *DB) catchUp(ctx context.Context) error {
	logs, err := enumerateLogs(s.dataDir)
	if err != nil {
		return core.Wrap(err, core.ErrInternal, "list event logs")
	}
	state, err := readLogState(s.writer)
	if err != nil {
		return err
	}
	refs := map[string]logRef{}
	for _, ref := range logs {
		refs[ref.Key] = ref
	}
	for key, row := range state {
		ref, ok := refs[key]
		if !ok {
			return errIndexStale
		}
		info, err := os.Stat(ref.Path)
		if err != nil || info.Size() < row.size {
			return errIndexStale
		}
		tail, err := tailHash(ref.Path, row.size)
		if err != nil || !bytes.Equal(tail, row.tail) {
			return errIndexStale
		}
	}
	for _, ref := range logs {
		var from, lastSeq int64
		if row, ok := state[ref.Key]; ok {
			info, err := os.Stat(ref.Path)
			if err != nil {
				return err
			}
			if info.Size() == row.size {
				continue
			}
			from, lastSeq = row.size, row.lastSeq
		}
		if err := s.catchUpLog(ctx, ref, from, lastSeq); err != nil {
			return err
		}
	}
	return nil
}

var errIndexStale = errors.New("index does not match the logs")

// catchUpLog indexes the bytes of one log from offset from onward.
func (s *DB) catchUpLog(ctx context.Context, ref logRef, from, lastSeq int64) error {
	res, err := scanLog(ref.Path, from, lastSeq)
	if err != nil {
		return err
	}
	if res.Torn {
		if err := truncateTail(ref.Path, res.CommittedOff); err != nil {
			return err
		}
		s.log.Warn("truncated a torn tail of the event log", "log", ref.Key, "bytes_removed", res.FileSize-res.CommittedOff)
	}
	tail, err := tailHash(ref.Path, res.CommittedOff)
	if err != nil {
		return err
	}
	lg := &logState{
		key: ref.Key, path: ref.Path, project: ref.Project, session: ref.Session,
		size: res.CommittedOff, lastSeq: res.LastSeq, tail: tail,
	}
	return s.indexBatch(s.writer, lg, res.Events)
}

// Rebuild builds a fresh index from the logs in a temporary file and swaps it in.
func (s *DB) Rebuild(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return core.E(core.ErrUnavailable, "the ledger is closed", "restart stile")
	}
	started := time.Now()
	tmpPath := s.indexPath() + ".rebuild"
	removeIndexFiles(tmpPath)
	tmp, err := openDB(tmpPath, true)
	if err != nil {
		return core.Wrap(err, core.ErrInternal, "open rebuild index")
	}
	nLogs, nEvents, err := s.buildIndex(tmp)
	if err == nil {
		err = closeAndSync(tmp, tmpPath)
	} else {
		_ = tmp.Close()
	}
	if err != nil {
		removeIndexFiles(tmpPath)
		return core.Wrap(err, core.ErrInternal, "rebuild index")
	}

	if err := s.closePools(); err != nil {
		s.log.Warn("closing the live index before the swap", "err", err)
	}
	// Spec 2.7 step 8: drop only the side files. The rename replaces index.db atomically, so a failed
	// swap leaves the old index intact for the reopened pools instead of an empty file.
	_ = os.Remove(s.indexPath() + "-wal")
	_ = os.Remove(s.indexPath() + "-shm")
	if err := os.Rename(tmpPath, s.indexPath()); err != nil {
		removeIndexFiles(tmpPath)
		if rerr := s.openPools(); rerr != nil {
			s.dirty.Store(true)
		}
		return core.Wrap(err, core.ErrInternal, "swap in the rebuilt index")
	}
	if err := fsyncDir(s.dataDir); err != nil {
		return core.Wrap(err, core.ErrInternal, "sync data directory")
	}
	if err := s.openPools(); err != nil {
		s.dirty.Store(true)
		return core.Wrap(err, core.ErrInternal, "reopen index after rebuild")
	}
	s.dirty.Store(false)
	s.log.Info("rebuilt the index from the logs", "logs", nLogs, "events", nEvents, "duration", time.Since(started))
	return nil
}

// removeIndexFiles deletes an index file and its WAL side files, ignoring those that are absent.
func removeIndexFiles(path string) {
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Remove(path + suffix)
	}
}

// buildIndex fills an empty index with the log contents. It carries visited_steps over from the live index.
func (s *DB) buildIndex(tmp *sql.DB) (nLogs, nEvents int, err error) {
	tx, err := tmp.Begin()
	if err != nil {
		return 0, 0, err
	}
	if err := createSchema(tx); err != nil {
		_ = tx.Rollback()
		return 0, 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, err
	}
	if exists(s.indexPath()) {
		if err := copyVisited(s.reader, tmp); err != nil {
			s.log.Warn("could not carry visited steps into the rebuilt index", "err", err)
		}
	}

	s.logsMu.Lock()
	for key, lg := range s.logs {
		if !lg.broken {
			delete(s.logs, key)
		}
	}
	s.logsMu.Unlock()

	logs, err := enumerateLogs(s.dataDir)
	if err != nil {
		return 0, 0, core.Wrap(err, core.ErrInternal, "list event logs")
	}
	for _, ref := range logs {
		res, err := scanLog(ref.Path, 0, 0)
		if err != nil {
			return 0, 0, err
		}
		if res.Torn {
			if err := truncateTail(ref.Path, res.CommittedOff); err != nil {
				return 0, 0, err
			}
			s.log.Warn("truncated a torn tail of the event log", "log", ref.Key, "bytes_removed", res.FileSize-res.CommittedOff)
		}
		tail, err := tailHash(ref.Path, res.CommittedOff)
		if err != nil {
			return 0, 0, err
		}
		lg := &logState{
			key: ref.Key, path: ref.Path, project: ref.Project, session: ref.Session,
			size: res.CommittedOff, lastSeq: res.LastSeq, tail: tail,
		}
		if err := s.indexBatch(tmp, lg, res.Events); err != nil {
			return 0, 0, err
		}
		nEvents += len(res.Events)
	}
	if _, err := tmp.Exec("PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		return 0, 0, err
	}
	return len(logs), nEvents, nil
}

// copyVisited copies visited_steps from the live index into the rebuilt one. Losing it only loses reading progress.
func copyVisited(from *sql.DB, to *sql.DB) error {
	rows, err := from.Query("SELECT session_id, subtask_id, revision_n, step_key, visited_at FROM visited_steps")
	if err != nil {
		return err
	}
	defer rows.Close()
	type visit struct {
		sid, sub, key, at string
		rev               int
	}
	var visits []visit
	for rows.Next() {
		var v visit
		if err := rows.Scan(&v.sid, &v.sub, &v.rev, &v.key, &v.at); err != nil {
			return err
		}
		visits = append(visits, v)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	tx, err := to.Begin()
	if err != nil {
		return err
	}
	for _, v := range visits {
		if _, err := tx.Exec("INSERT OR IGNORE INTO visited_steps(session_id, subtask_id, revision_n, step_key, visited_at) VALUES(?,?,?,?,?)",
			v.sid, v.sub, v.rev, v.key, v.at); err != nil {
			_ = tx.Rollback()
			return err
		}
	}
	return tx.Commit()
}

// closeAndSync closes the temporary index pool, then fsyncs its file.
func closeAndSync(db *sql.DB, path string) error {
	if err := db.Close(); err != nil {
		return err
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return f.Sync()
}
