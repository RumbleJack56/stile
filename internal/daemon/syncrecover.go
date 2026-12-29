package daemon

import (
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"slices"
	"strings"
	"syscall"
	"time"

	"stile/internal/gitdeps"
)

func (s *projectStore) holdSync(projectID, sessionID string) (*os.File, error) {
	path, err := s.syncPath(projectID, sessionID, syncLockName)
	if err != nil {
		return nil, err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		file.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, errStillUpdating
		}
		return nil, err
	}
	return file, nil
}

func emptied(file *os.File) *os.File {
	file.Truncate(0)
	file.Seek(0, io.SeekStart)
	return file
}

func saidIn(file *os.File) string {
	file.Seek(0, io.SeekStart)
	words, _ := io.ReadAll(file)
	lines := slices.DeleteFunc(strings.Split(string(words), "\n"), func(line string) bool {
		return strings.HasPrefix(line, "hint:") || strings.HasPrefix(line, "[detached HEAD ") || strings.HasPrefix(line, " ")
	})
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

func (s *projectStore) syncBusy(projectID, sessionID string) bool {
	lock, err := s.holdSync(projectID, sessionID)
	if err != nil {
		return errors.Is(err, errStillUpdating)
	}
	lock.Close()
	return false
}

func (s *projectStore) recordStop(project Project, session Session, record syncRecord, seen bool) (bool, error) {
	stopped, _, err := gitdeps.RebaseStop(session.Worktree)
	if err != nil || stopped == "" {
		return false, err
	}
	head, err := gitdeps.ResolveCommit(session.Worktree, "HEAD")
	if err != nil {
		return false, err
	}
	record.Current.Waiting = &syncStop{Head: head, Commit: stopped}
	if seen {
		record.Current.Conflicted = []string{stopped}
	} else {
		record.Current.Blind = true
	}
	defer s.announceStanding(project.ID)
	return true, s.writeSync(project.ID, session.ID, record)
}

var errNotAborted = errors.New("git could not undo the rebase")

func (s *projectStore) putBack(project Project, session Session, record *syncRecord, lock *os.File, label string, changed func(origHead, head, snapshot string) ([]string, error)) error {
	run := record.Current
	_, origHead, midway, err := gitdeps.RebaseState(session.Worktree)
	if err != nil {
		return err
	}
	if !midway {
		origHead = run.Tip
	}
	snapshot, _, err := gitdeps.SnapshotWorktree(session.Worktree)
	if err != nil {
		return &requestError{http.StatusConflict, "Stile could not save the files first, so it left everything as it is: " + err.Error()}
	}
	head, err := gitdeps.ResolveCommit(session.Worktree, "HEAD")
	if err != nil {
		return err
	}
	ref := sessionRef(session.ID, fmt.Sprintf("pre-sync-%d-%s-%d", len(record.Done)+1, label, time.Now().UnixNano()))
	if _, err := pinTree(project.Path, ref, head, snapshot, "Stile: files of an update that was "+label); err != nil {
		return err
	}
	files, err := changed(origHead, head, snapshot)
	if err != nil {
		return err
	}
	keptBefore := record.Kept
	if len(files) > 0 {
		record.Kept = append(slices.Clip(keptBefore), keptFiles{Ref: ref, Files: files, Restore: restoreCommand(session.Worktree, ref, files), Cancelled: label == "cancelled"})
		if err := s.writeSync(project.ID, session.ID, *record); err != nil {
			return err
		}
	}
	forgetKept := func(failure error) error {
		if label != "cancelled" {
			return failure
		}
		record.Kept = keptBefore
		return errors.Join(failure, s.writeSync(project.ID, session.ID, *record))
	}
	if midway {
		if err := gitdeps.AbortRebase(session.Worktree, emptied(lock)); err != nil {
			return forgetKept(errNotAborted)
		}
		return gitdeps.UndoCheckout(session.Worktree, origHead, run.Onto)
	}

	if pinned, err := gitdeps.TreeID(project.Path, ref); err != nil || pinned != snapshot {
		return forgetKept(fmt.Errorf("the files were not saved at %s, so nothing was touched: %v", ref, err))
	}
	written, err := gitdeps.ChangedFiles(session.Worktree, run.Tip, head)
	if err != nil {
		return err
	}
	hidden, err := hiddenByGit(session.Worktree, written)
	if err != nil {
		return err
	}
	if hidden != "" {
		return forgetKept(&requestError{http.StatusConflict, fmt.Sprintf("Not cancelled: putting the branch back would overwrite %s: move it out of the worktree, then cancel again.", hidden)})
	}
	if err := gitdeps.ForceCheckout(session.Worktree, session.Branch, emptied(lock)); err != nil {
		return forgetKept(errNotAborted)
	}
	return nil
}

func (s *projectStore) settleSync(project Project, session *Session) error {
	record, err := s.readSync(project.ID, session.ID)
	if err != nil || record.Current == nil || waitingRun(project, *session, record) != nil {
		return nil
	}
	running, err := s.holdSync(project.ID, session.ID)
	if err != nil {
		return err
	}
	running.Close()
	defer s.applyLocks.lock(project.ID)()
	defer s.lockSession(project.ID, session.ID)()
	lock, err := s.holdSync(project.ID, session.ID)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := s.finishSync(project, session.ID, lock); err != nil {
		return err
	}
	fresh, err := s.getSession(project.ID, session.ID)
	if err == nil {
		*session = fresh
	}
	return err
}

func (s *projectStore) settleSyncs() {
	folders, _ := os.ReadDir(s.dir)
	for _, folder := range folders {
		project, err := s.get(folder.Name())
		if err != nil {
			continue
		}
		sessions, err := s.listSessions(project.ID)
		if err != nil {
			log.Printf("looking for unfinished updates in %q: %v", project.ID, err)
		}
		for index := range sessions {
			if err := s.settleSync(project, &sessions[index]); err != nil {
				log.Printf("finishing the update of session %q: %v", sessions[index].ID, err)
			}
		}
	}
}

func (s *projectStore) finishSync(project Project, sessionID string, lock *os.File) error {
	record, err := s.readSync(project.ID, sessionID)
	if err != nil || record.Current == nil {
		return err
	}
	run := *record.Current
	session, err := s.getSession(project.ID, sessionID)
	if err != nil {
		return err
	}
	forget := func() error {
		record.Current = nil
		if err := s.writeSync(project.ID, sessionID, record); err != nil {
			return err
		}
		s.announceStanding(project.ID)
		return nil
	}
	if waitingRun(project, session, record) != nil {
		return nil
	}
	if _, err := os.Stat(session.Worktree); err == nil {
		onto, origHead, found, err := gitdeps.RebaseState(session.Worktree)
		if err != nil {
			return nil
		}
		ours := false
		if found && onto == run.Onto {
			if ours, err = gitdeps.Contains(project.Path, run.Tip, origHead); err != nil {
				return err
			}
		}
		if ours {
			if run.Expected {
				if recorded, err := s.recordStop(project, session, record, false); err != nil || recorded {
					return err
				}
			}
			held, err := gitdeps.ExistingGitPath(session.Worktree, "index.lock")
			if err != nil {
				return err
			}
			if held != "" {
				return &requestError{http.StatusConflict, fmt.Sprintf("an update of this session was interrupted: if no git command is running in its worktree, delete %s, then reload the page", held)}
			}
			err = s.putBack(project, session, &record, lock, "interrupted", func(origHead, head, _ string) ([]string, error) {
				return changedMidway(session.Worktree, run, origHead, head)
			})
			if errors.Is(err, errNotAborted) {
				return &requestError{http.StatusConflict, fmt.Sprintf("an update of this session was interrupted and git could not undo it: fix what git says, then reload the page. git said: %s", saidIn(lock))}
			}
			if err != nil {
				return err
			}
			return forget()
		}
	}
	tip, err := gitdeps.ResolveCommit(project.Path, "refs/heads/"+session.Branch)
	if err != nil {
		return nil
	}
	updated, err := gitdeps.Contains(project.Path, run.Onto, tip)
	if err != nil {
		return err
	}
	untouched, err := gitdeps.Contains(project.Path, run.Tip, tip)
	if err != nil {
		return err
	}
	fastForward, err := gitdeps.Contains(project.Path, run.Tip, run.Onto)
	if err != nil {
		return err
	}
	if !updated || untouched && !fastForward {
		return forget()
	}
	if run.Waiting != nil {
		record.Current.Blind, record.Current.Waiting = true, nil
	}
	return s.carryOver(project, session, record, tip)
}

func changedMidway(worktree string, run syncRun, origHead, head string) ([]string, error) {
	files, err := gitdeps.EditedDuringRebase(worktree, run.Onto, origHead)
	if err != nil {
		return nil, err
	}
	sources, err := gitdeps.SourceCommits(worktree, run.Base, origHead)
	if err != nil {
		return nil, err
	}
	stopped, err := gitdeps.SourceCommits(worktree, run.Onto, head)
	if err != nil {
		return nil, err
	}
	for _, commit := range stopped {
		if slices.ContainsFunc(sources, func(source gitdeps.SourceCommit) bool { return sameCommit(source, commit) }) {
			continue
		}
		made, err := gitdeps.ChangedFiles(worktree, commit.ID+"^", commit.ID)
		if err != nil {
			return nil, err
		}
		files = append(files, made...)
	}
	slices.Sort(files)
	return slices.Compact(files), nil
}

func restoreCommand(worktree, ref string, files []string) string {
	quoted := func(text string) string { return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'" }
	command := fmt.Sprintf("git -C %s --literal-pathspecs restore --source=%s --", quoted(worktree), ref)
	for _, file := range files {
		command += " " + quoted(file)
	}
	return command
}
