package daemon

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"stile/internal/gitdeps"
)

const syncSyncing = "syncing"

var errMidSync = &requestError{http.StatusConflict, "an update of this session is waiting halfway, so its commits are about to change: let the agent finish it, or press Cancel on the session page"}

type syncStop struct {
	Head   string `json:"head"`
	Commit string `json:"commit,omitempty"`
}

func waitingRun(project Project, session Session, record syncRecord) *syncRun {
	run := record.Current
	if run == nil || run.Waiting == nil {
		return nil
	}
	onto, origHead, found, err := gitdeps.RebaseState(session.Worktree)
	if err != nil || !found || onto != run.Onto || !gitdeps.IsAncestor(project.Path, run.Tip, origHead) {
		return nil
	}
	return run
}

func (s *projectStore) waiting(project Project, session Session) *syncRun {
	record, err := s.readSync(project.ID, session.ID)
	if err != nil {
		return nil
	}
	return waitingRun(project, session, record)
}

func looksBinary(path string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	start := make([]byte, 8000)
	length, _ := file.Read(start)
	return bytes.IndexByte(start[:length], 0) >= 0
}

func described(worktree string, file gitdeps.Unmerged) string {
	var note string
	switch file.Code {
	case "UD":
		note = "your commit deletes it and the other side changed it: `git add` keeps it, `git rm` deletes it"
	case "DU":
		note = "the other side deleted it and your commit changes it: `git add` keeps it, `git rm` deletes it"
	case "DD":
		note = "an old name, gone on both sides: `git rm` it"
	case "AU":
		note = "the other side's new name for a renamed file: keep one new name, `git add` it and `git rm` the other"
	case "UA":
		note = "your commit's new name for a renamed file: keep one new name, `git add` it and `git rm` the other"
	default:
		if looksBinary(filepath.Join(worktree, file.Path)) {
			note = fmt.Sprintf("binary, so no markers: it holds the other side's version, and `git checkout --theirs -- '%s'` takes your commit's", file.Path)
		}
	}
	if note == "" {
		return file.Path
	}
	return file.Path + " (" + note + ")"
}

const tornStop = "git was stopped in the middle of replaying a commit, so going on could drop it. Ask the human to press Cancel on the session page, then Bring up to date again. Do not run git rebase yourself."

func syncingNow(project Project, session Session, run *syncRun) *Sync {
	found := &Sync{State: syncSyncing, Branch: run.Branch}
	commit, resumable, err := gitdeps.RebaseStop(session.Worktree)
	if err != nil {
		return found
	}
	unmerged, _, err := gitdeps.Unsettled(session.Worktree)
	if err != nil {
		return found
	}
	var listed []string
	for _, file := range unmerged {
		found.Files = append(found.Files, file.Path)
		listed = append(listed, "   - "+described(session.Worktree, file))
	}
	headline := fmt.Sprintf("Stile is bringing this session up to date with %s.", run.Branch)
	if commit != "" {
		if sources, err := gitdeps.SourceCommits(project.Path, commit+"^", commit); err == nil && len(sources) > 0 {
			found.Commit = sources[len(sources)-1].Subject
			headline += fmt.Sprintf(" It stopped at commit %q.", found.Commit)
		}
	}
	found.Steps = []string{headline}
	switch {
	case !resumable:
		found.Steps, found.Stuck = append(found.Steps, tornStop), true
		return found
	case len(listed) > 0:
		found.Steps = append(found.Steps, fmt.Sprintf("1. Resolve these files, keeping what both sides meant (in conflict markers, HEAD is %s and the other side is your commit):", run.Branch))
		found.Steps = append(found.Steps, listed...)
		found.Steps = append(found.Steps,
			"2. `git add` them (`git rm` one that should be gone), and `git add` any other file you edit for this.",
			"3. Run `stile sync --continue`. It may stop again at a later commit.")
	default:
		found.Steps = append(found.Steps, "Nothing is unmerged: `git add` anything you still edit, then run `stile sync --continue`.")
	}
	found.Steps = append(found.Steps, "If both sides changed the same behaviour, ask the human first. Do not commit, rebase or abort yourself.")
	return found
}

func (s *projectStore) updatedNow(project Project, session Session, record syncRecord) (*Sync, error) {
	found := &Sync{State: syncUntested}
	if record.Untested == nil {
		found.State, found.Steps = "", []string{"The update is finished. Nothing is left to do for it."}
		return found, nil
	}
	*found = *record.Untested
	commits, generated, err := sessionCommits(project, session)
	if err != nil {
		return nil, err
	}
	applied, err := s.settleApplied(project, session.ID)
	if err != nil {
		return nil, err
	}
	var unexplained []string
	for _, commit := range slices.Backward(applied.unapplied(project.Path, session, commits)) {
		hunks, _, err := s.commitHunks(project, session, commit, generated)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(hunks, func(hunk reviewHunk) bool { return hunk.Why == "" }) {
			unexplained = append(unexplained, commit.ID[:7])
		}
	}
	steps := []string{"Read these files again, the update changed them under you: " + strings.Join(found.Files, ", ")}
	if len(unexplained) > 0 {
		steps = append(steps, fmt.Sprintf("Explain the hunks that have no explanation, in commits %s: `stile hunks --commit <sha>` lists them, `stile annotate --commit <sha>` explains them.", strings.Join(unexplained, ", ")))
	}
	steps = append(steps, "Run the tests.", "Run `stile sync done --summary \"<what you ran>\"`.")
	found.Steps = []string{fmt.Sprintf("The update onto %s is finished, your work on it is not.", found.Branch)}
	for index, step := range steps {
		found.Steps = append(found.Steps, fmt.Sprintf("%d. %s", index+1, step))
	}
	return found, nil
}

func (r *syncRun) stoppedAt(commit string) {
	if commit != "" && !slices.Contains(r.Conflicted, commit) && !(r.Blind && len(r.Conflicted) == 0) {
		r.Conflicted = append(r.Conflicted, commit)
	}
}

func (s *projectStore) continueSync(project Project, sessionID string) (*Sync, error) {
	defer s.applyLocks.lock(project.ID)()
	defer s.lockSession(project.ID, sessionID)()

	refuse := func(format string, values ...any) (*Sync, error) {
		return nil, &requestError{http.StatusConflict, "Not continued: " + fmt.Sprintf(format, values...)}
	}
	const again = "then run `stile sync --continue`."
	if s.serving.Err() != nil {
		return refuse("Stile is stopping: run the command again.")
	}
	lock, err := s.holdSync(project.ID, sessionID)
	if err != nil {
		return nil, err
	}
	defer lock.Close()
	if err := s.finishSync(project, sessionID, lock); err != nil {
		return nil, err
	}
	session, err := s.getSession(project.ID, sessionID)
	if err != nil {
		return nil, err
	}
	record, err := s.readSync(project.ID, session.ID)
	if err != nil {
		return nil, err
	}
	run := waitingRun(project, session, record)
	if run == nil {
		if record.Untested != nil {
			return s.updatedNow(project, session, record)
		}
		return refuse("no update is waiting in this session: run `stile status`.")
	}

	held, err := gitdeps.ExistingGitPath(session.Worktree, "index.lock")
	if err != nil {
		return nil, err
	}
	if held != "" {
		return refuse("another git command is working in the worktree: wait for it, or delete %s if none is running, %s", held, again)
	}
	stopped, resumable, err := gitdeps.RebaseStop(session.Worktree)
	if err != nil {
		return nil, err
	}
	if !resumable {
		return refuse("%s", tornStop)
	}
	unmerged, unstaged, err := gitdeps.Unsettled(session.Worktree)
	if err != nil {
		return nil, err
	}
	if len(unmerged) > 0 {
		var files []string
		for _, file := range unmerged {
			files = append(files, described(session.Worktree, file))
		}
		return refuse("still unmerged: %s. Resolve them, `git add` or `git rm` them, %s", strings.Join(files, ", "), again)
	}
	if len(unstaged) > 0 {
		return refuse("changed but not staged: %s. `git add` what belongs to the resolution, `git restore` the rest, %s", strings.Join(unstaged, ", "), again)
	}
	marked, line, err := gitdeps.LeftoverMarker(session.Worktree, run.Onto, run.Upstream, run.Tip)
	if err != nil {
		return nil, err
	}
	if marked != "" {
		return refuse("%s:%d still has a conflict marker: finish resolving it, `git add` it, %s", marked, line, again)
	}
	if err := gitdeps.CheckCommitter(project.Path); err != nil {
		return refuse("git does not know who you are: ask the human to set user.name and user.email, %s", again)
	}

	head, err := gitdeps.ResolveCommit(session.Worktree, "HEAD")
	if err != nil {
		return nil, err
	}
	if head != run.Waiting.Head || stopped != run.Waiting.Commit {
		run.Blind = true
		run.stoppedAt(stopped)
	}
	blind := run.Blind
	run.Blind = true
	if err := s.writeSync(project.ID, session.ID, record); err != nil {
		return nil, err
	}

	failed := gitdeps.RebaseContinue(session.Worktree, emptied(lock))
	said := saidIn(lock)
	run.Blind = blind
	_, _, midway, err := gitdeps.RebaseState(session.Worktree)
	if err != nil {
		return nil, err
	}
	if midway {
		next, resumable, err := gitdeps.RebaseStop(session.Worktree)
		if err != nil {
			return nil, err
		}
		if head, err = gitdeps.ResolveCommit(session.Worktree, "HEAD"); err != nil {
			return nil, err
		}
		run.Waiting = &syncStop{Head: head, Commit: next}
		run.Blind = blind || !resumable
		run.stoppedAt(next)
		if err := s.writeSync(project.ID, session.ID, record); err != nil {
			return nil, err
		}
		s.announceStanding(project.ID)
		if !resumable {
			return refuse("%s", tornStop)
		}
		if next != "" && next != stopped {
			return syncingNow(project, session, run), nil
		}
		return refuse("git could not go on. Clear what it names, %s git said: %s", again, said)
	}

	run.Waiting = nil
	if err := s.writeSync(project.ID, session.ID, record); err != nil {
		return nil, err
	}
	if err := s.finishSync(project, session.ID, lock); err != nil {
		return nil, err
	}
	if session, err = s.getSession(project.ID, session.ID); err != nil {
		return nil, err
	}
	if record, err = s.readSync(project.ID, session.ID); err != nil {
		return nil, err
	}
	tip, err := gitdeps.ResolveCommit(project.Path, "refs/heads/"+session.Branch)
	if err != nil {
		return nil, err
	}
	if failed != nil && session.BaseCommit != run.Onto {
		return nil, &requestError{http.StatusConflict, fmt.Sprintf("git ended the update without finishing it, and %s is at %.7s: run `stile status`. git said: %s", session.Branch, tip, said)}
	}
	return s.updatedNow(project, session, record)
}

func cancelledFiles(session Session, run *syncRun, origHead, head, snapshot string) ([]string, error) {
	current, _, err := gitdeps.RebaseStop(session.Worktree)
	if err != nil {
		return nil, err
	}
	asGitLeftIt, err := gitdeps.TreeID(session.Worktree, "AUTO_MERGE")
	if err != nil {
		asGitLeftIt = head
	}
	spans := [][2]string{{asGitLeftIt, snapshot}, {run.Waiting.Head, head}}
	for _, commit := range run.Conflicted {
		if commit != current {
			spans = append(spans, [2]string{commit + "^", commit})
		}
	}
	var files []string
	for _, span := range spans {
		changed, err := gitdeps.ChangedFiles(session.Worktree, span[0], span[1])
		if err != nil {
			return nil, err
		}
		files = append(files, changed...)
	}
	slices.Sort(files)
	return slices.DeleteFunc(slices.Compact(files), func(file string) bool {
		return !gitdeps.InTree(session.Worktree, snapshot, file) && !gitdeps.InTree(session.Worktree, origHead, file)
	}), nil
}

func (s *projectStore) cancelSync(project Project, sessionID, shown string) error {
	defer s.applyLocks.lock(project.ID)()
	defer s.lockSession(project.ID, sessionID)()

	refuse := func(format string, values ...any) error {
		return &requestError{http.StatusConflict, "Not cancelled: " + fmt.Sprintf(format, values...)}
	}
	if s.serving.Err() != nil {
		return refuse("Stile is stopping: run `stile open`, then cancel again.")
	}
	lock, err := s.holdSync(project.ID, sessionID)
	if err != nil {
		return err
	}
	defer lock.Close()
	if err := s.finishSync(project, sessionID, lock); err != nil {
		return err
	}
	session, err := s.getSession(project.ID, sessionID)
	if err != nil {
		return err
	}
	record, err := s.readSync(project.ID, session.ID)
	if err != nil {
		return err
	}
	run := waitingRun(project, session, record)
	if run == nil {
		tip, err := gitdeps.ResolveCommit(project.Path, "refs/heads/"+session.Branch)
		if err != nil {
			return err
		}
		if tip != shown {
			return refuse("the update finished before the click, so there is nothing to put back.")
		}
		return nil
	}
	if s.readActivity(project.ID, session.ID).current().State == StateWorking {
		return refuse("the agent is at work: wait until it is done, or stop it, then cancel again. If none is running, run `stile work done` in the worktree.")
	}
	held, err := gitdeps.ExistingGitPath(session.Worktree, "index.lock")
	if err != nil {
		return err
	}
	if held != "" {
		return refuse("another git command is working in the worktree: wait for it, or delete %s if none is running, then cancel again.", held)
	}

	_, origHead, _, err := gitdeps.RebaseState(session.Worktree)
	if err != nil {
		return err
	}
	head, err := gitdeps.ResolveCommit(session.Worktree, "HEAD")
	if err != nil {
		return err
	}
	snapshot, _, err := gitdeps.SnapshotWorktree(session.Worktree)
	if err != nil {
		return refuse("Stile could not save the files first, so it left everything as it is: %v", err)
	}
	files, err := cancelledFiles(session, run, origHead, head, snapshot)
	if err != nil {
		return err
	}
	keptBefore := record.Kept
	if len(files) > 0 {
		ref := sessionRef(session.ID, fmt.Sprintf("pre-sync-%d-cancelled-%d", len(record.Done)+1, time.Now().UnixNano()))
		if _, err := pinTree(project.Path, ref, head, snapshot, "Stile: files of a cancelled update"); err != nil {
			return err
		}
		record.Kept = append(slices.Clip(record.Kept), keptFiles{Ref: ref, Files: files, Restore: restoreCommand(session.Worktree, ref, files), Cancelled: true})
		if err := s.writeSync(project.ID, session.ID, record); err != nil {
			return err
		}
	}
	onto := run.Onto
	if err := gitdeps.AbortRebase(session.Worktree, emptied(lock)); err != nil {
		record.Kept = keptBefore
		return errors.Join(s.writeSync(project.ID, session.ID, record), &gitFailure{Message: "Not cancelled: git would not undo the update. Move what it names out of the worktree, then cancel again.", Output: saidIn(lock)})
	}
	if err := gitdeps.UndoCheckout(session.Worktree, origHead, onto); err != nil {
		return err
	}
	record.Current = nil
	if err := s.writeSync(project.ID, session.ID, record); err != nil {
		return err
	}
	s.announceStanding(project.ID)
	return nil
}

func (s *projectStore) handleSyncContinue(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	var request struct{}
	if !readJSON(w, req, &request) {
		return
	}
	found, err := s.continueSync(project, session.ID)
	if err != nil {
		writeFailure(w, err, "continue the update")
		return
	}
	writeJSON(w, found)
}

func (s *projectStore) handleSyncCancel(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	var request struct {
		Tip string `json:"tip"`
	}
	if !readJSON(w, req, &request) {
		return
	}
	if err := s.cancelSync(project, session.ID, request.Tip); err != nil {
		writeFailure(w, err, "cancel the update")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
