package daemon

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"stile/internal/gitdeps"
)

const syncSyncing = "syncing"

var errMidSync = &requestError{http.StatusConflict, "an update of this session is waiting halfway, so its commits are about to change: let the agent finish it, or press Cancel on the session page"}

type syncStop struct {
	Head   string `json:"head"`
	Commit string `json:"commit,omitempty"`
	Said   string `json:"said,omitempty"`
}

func waitingRun(project Project, session Session, record syncRecord) *syncRun {
	run := record.Current
	if run == nil || run.Waiting == nil {
		return nil
	}
	onto, origHead, found, err := gitdeps.RebaseState(session.Worktree)
	switch {
	case err != nil:
		return run
	case found:
		ours, err := gitdeps.Contains(project.Path, run.Tip, origHead)
		if onto != run.Onto || err == nil && !ours {
			return nil
		}
	default:
		tip, err := gitdeps.ResolveCommit(project.Path, "refs/heads/"+session.Branch)
		if err == nil && tip != run.Tip {
			return nil
		}
		if _, err := gitdeps.CurrentBranch(session.Worktree); err == nil {
			return nil
		}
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

const (
	askToCancel = "Ask the human to press Cancel on the session page, then Bring up to date again. Do not run git rebase, switch or commit yourself."
	tornStop    = "git was stopped in the middle of replaying a commit, so going on could drop it. " + askToCancel
	quitStop    = "the rebase was quit part way, so the update cannot go on. " + askToCancel
)

func upTo10(files []string) string {
	if len(files) > 10 {
		return fmt.Sprintf("%s and %d more", strings.Join(files[:10], ", "), len(files)-10)
	}
	return strings.Join(files, ", ")
}

func (s *projectStore) syncingNow(project Project, session Session, run *syncRun) *Sync {
	found := &Sync{State: syncSyncing, Branch: run.Branch}
	_, _, midway, err := gitdeps.RebaseState(session.Worktree)
	if err != nil {
		return found
	}
	commit, resumable, err := gitdeps.RebaseStop(session.Worktree)
	if err != nil {
		return found
	}
	if !resumable && s.syncBusy(project.ID, session.ID) {
		found.Busy, found.Steps = true, []string{"git is still working on this update: wait a moment, then run `stile status` again."}
		return found
	}
	unmerged, unstaged, untracked, err := gitdeps.Unsettled(session.Worktree)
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
	case !midway:
		found.Steps, found.Stuck = append(found.Steps, quitStop), true
		return found
	case !resumable:
		found.Steps, found.Stuck = append(found.Steps, tornStop), true
		return found
	case len(listed) > 0:
		head := run.Branch
		if at, err := gitdeps.ResolveCommit(session.Worktree, "HEAD"); err == nil && at != run.Onto {
			head += " plus your commits replayed so far"
		}
		found.Steps = append(found.Steps, "Run `stile work start --note \"resolving the update\"` first, so the human does not cancel while you edit.")
		found.Steps = append(found.Steps, fmt.Sprintf("1. Resolve these files, keeping what both sides meant (in conflict markers, HEAD is %s, and the other side is your commit):", head))
		found.Steps = append(found.Steps, listed...)
		found.Steps = append(found.Steps,
			"2. `git add` them (`git rm` one that should be gone), and `git add` any other file you edit for this.",
			"3. Run `stile sync --continue`. It may stop again at a later commit.")
	default:
		var blocks []string
		if len(unstaged) > 0 {
			blocks = append(blocks, "   - changed but not staged: "+upTo10(unstaged))
		}
		if len(untracked) > 0 {
			blocks = append(blocks, "   - new and not added: "+upTo10(untracked))
		}
		if marked, line, err := gitdeps.LeftoverMarker(session.Worktree, run.Onto, run.Upstream, run.Tip); err == nil && marked != "" {
			blocks = append(blocks, fmt.Sprintf("   - %s:%d still has a conflict marker", marked, line))
		}
		if run.Waiting.Said != "" {
			blocks = append(blocks, "   - git could not go on last time, and said: "+strings.ReplaceAll(run.Waiting.Said, "\n", "\n     "))
		}
		if len(blocks) == 0 {
			found.Steps = append(found.Steps, "Nothing is unmerged: `git add` anything you still edit, then run `stile sync --continue`.")
			break
		}
		found.Steps = append(found.Steps, "Nothing is unmerged, but these can stop the update:")
		found.Steps = append(found.Steps, blocks...)
		found.Steps = append(found.Steps, "Clear them (`git add` what belongs to the resolution, delete or move the rest), then run `stile sync --continue`.")
	}
	found.Steps = append(found.Steps, "If both sides changed the same behaviour, ask the human first. Do not commit, rebase or abort yourself.")
	return found
}

func (s *projectStore) updatedNow(project Project, session Session, record syncRecord) (*Sync, error) {
	var left []string
	if len(record.Done) > 0 {
		run := record.Done[len(record.Done)-1]
		for _, commit := range run.Dropped {
			if commit.Had {
				left = append(left, fmt.Sprintf("Already on %s, so not repeated: %q.", run.Branch, commit.Subject))
			} else {
				left = append(left, fmt.Sprintf("Left out by the update, nothing of it was left to commit: %q. Tell the human.", commit.Subject))
			}
		}
	}
	found := &Sync{State: syncUntested}
	if record.Untested == nil {
		found.State, found.Steps = "", append([]string{"The update is finished. Nothing is left to do for it."}, left...)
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
	found.Steps = append([]string{fmt.Sprintf("The update onto %s is finished, your work on it is not.", found.Branch)}, left...)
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

func notContinued(format string, values ...any) error {
	return &requestError{http.StatusConflict, "Not continued: " + fmt.Sprintf(format, values...)}
}

const thenContinue = "then run `stile sync --continue`."

func unready(project Project, session Session, run *syncRun) error {
	held, err := gitdeps.ExistingGitPath(session.Worktree, "index.lock")
	if err != nil {
		return err
	}
	if held != "" {
		return notContinued("another git command is working in the worktree: wait for it, or delete %s if none is running, %s", held, thenContinue)
	}
	_, _, midway, err := gitdeps.RebaseState(session.Worktree)
	if err != nil {
		return err
	}
	if !midway {
		return notContinued("%s", quitStop)
	}
	if _, resumable, err := gitdeps.RebaseStop(session.Worktree); err != nil || !resumable {
		return cmp.Or(err, notContinued("%s", tornStop))
	}
	unmerged, unstaged, untracked, err := gitdeps.Unsettled(session.Worktree)
	if err != nil {
		return err
	}
	if len(unmerged) > 0 {
		var files []string
		for _, file := range unmerged {
			files = append(files, described(session.Worktree, file))
		}
		return notContinued("still unmerged: %s. Resolve them, `git add` or `git rm` them, %s", strings.Join(files, ", "), thenContinue)
	}
	if len(unstaged) > 0 {
		return notContinued("changed but not staged: %s. `git add` what belongs to the resolution, `git restore` the rest, %s", upTo10(unstaged), thenContinue)
	}
	if len(untracked) > 0 {
		return notContinued("new files that are not added, so they would be left out: %s. `git add` what belongs to the resolution, delete the rest, %s", upTo10(untracked), thenContinue)
	}
	marked, line, err := gitdeps.LeftoverMarker(session.Worktree, run.Onto, run.Upstream, run.Tip)
	if err != nil {
		return err
	}
	if marked != "" {
		return notContinued("%s:%d still has a conflict marker: finish resolving it, `git add` it, %s", marked, line, thenContinue)
	}
	if err := gitdeps.CheckCommitter(project.Path); err != nil {
		return notContinued("git does not know who you are: ask the human to set user.name and user.email, %s", thenContinue)
	}
	return nil
}

func (s *projectStore) continueSync(project Project, sessionID string) (*Sync, error) {
	defer s.applyLocks.lock(project.ID)()
	defer s.lockSession(project.ID, sessionID)()

	if s.serving.Err() != nil {
		return nil, notContinued("Stile is stopping: run the command again.")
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
		return nil, notContinued("no update is waiting in this session: run `stile status`.")
	}
	if err := unready(project, session, run); err != nil {
		return nil, err
	}

	stopped, _, err := gitdeps.RebaseStop(session.Worktree)
	if err != nil {
		return nil, err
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
		return s.stoppedAgain(project, session, record, stopped, said)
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

func (s *projectStore) stoppedAgain(project Project, session Session, record syncRecord, stopped, said string) (*Sync, error) {
	run := record.Current
	next, resumable, err := gitdeps.RebaseStop(session.Worktree)
	if err != nil {
		return nil, err
	}
	head, err := gitdeps.ResolveCommit(session.Worktree, "HEAD")
	if err != nil {
		return nil, err
	}
	onward := resumable && next != "" && next != stopped
	run.Waiting = &syncStop{Head: head, Commit: next}
	if resumable && !onward {
		run.Waiting.Said = said
	}
	run.Blind = run.Blind || !resumable
	run.stoppedAt(next)
	if err := s.writeSync(project.ID, session.ID, record); err != nil {
		return nil, err
	}
	s.announceStanding(project.ID)
	switch {
	case !resumable:
		return nil, notContinued("%s", tornStop)
	case onward:
		return s.syncingNow(project, session, run), nil
	}
	return nil, notContinued("git could not go on. Clear what it names, %s git said: %s", thenContinue, said)
}

func cancelledFiles(session Session, run *syncRun, origHead, head, snapshot string) ([]string, error) {
	asGitLeftIt, err := gitdeps.TreeID(session.Worktree, "AUTO_MERGE")
	if err != nil {
		asGitLeftIt = head
	}
	spans := [][2]string{{asGitLeftIt, snapshot}}
	if len(run.Conflicted) > 1 || run.Blind || head != run.Waiting.Head {
		spans = append(spans, [2]string{run.Onto, head})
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

	err = s.putBack(project, session, &record, lock, "cancelled", func(origHead, head, snapshot string) ([]string, error) {
		return cancelledFiles(session, run, origHead, head, snapshot)
	})
	if errors.Is(err, errNotAborted) {
		return &gitFailure{Message: "Not cancelled: git would not undo the update. Move what it names out of the worktree, then cancel again.", Output: saidIn(lock)}
	}
	if err != nil {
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
