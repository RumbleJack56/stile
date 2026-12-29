package daemon

import (
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"stile/internal/gitdeps"
)

const (
	syncFileName = "sync.json"
	syncLockName = "sync.lock"
	syncUntested = "untested"
)

type behindStatus struct {
	Branch    string   `json:"branch"`
	Head      string   `json:"head"`
	Tip       string   `json:"tip"`
	Commits   int      `json:"commits"`
	Blocker   string   `json:"blocker,omitempty"`
	Conflicts []string `json:"conflicts,omitempty"`
	upstream  string
}

type syncRequest struct {
	Tip    string `json:"tip"`
	Branch string `json:"branch"`
	Head   string `json:"head"`
}

var errStillUpdating = &requestError{http.StatusConflict, "an update of this session is still running: wait a moment, then try again"}

func syncUpstream(project Project, session Session, applied applications, tip, head string) appliedState {
	if len(applied) > 0 && applied[len(applied)-1].Tip == "" {
		return appliedState{from: session.BaseCommit}
	}
	return applied.state(project.Path, session, tip, head)
}

func (s *projectStore) behind(project Project, session Session) (*behindStatus, error) {
	if s.waiting(project, session) != nil {
		return nil, nil
	}
	head, err := gitdeps.HeadCommit(project.Path)
	if err != nil {
		return nil, err
	}
	tip, err := gitdeps.ResolveCommit(project.Path, "refs/heads/"+session.Branch)
	if err != nil {
		return nil, err
	}
	missing, err := gitdeps.CommitsAhead(project.Path, tip, head)
	if err != nil || missing == 0 {
		return nil, err
	}
	applied, err := s.settleApplied(project, session.ID)
	if err != nil {
		return nil, err
	}
	for _, application := range applied {
		for _, commit := range application.Commits {
			if gitdeps.IsAncestor(project.Path, commit, head) && !gitdeps.IsAncestor(project.Path, commit, tip) {
				missing--
			}
		}
	}
	if missing <= 0 {
		return nil, nil
	}
	status := &behindStatus{Branch: "your checkout", Head: head, Tip: tip, Commits: missing}
	branch, branchErr := gitdeps.CurrentBranch(project.Path)
	if branchErr == nil {
		status.Branch = branch
	}
	state := syncUpstream(project, session, applied, tip, head)
	status.upstream = state.from
	elsewhere, err := applied.onAnotherBranch(project.Path, session, head)
	if err != nil {
		return nil, err
	}

	if version, err := gitdeps.DetectVersion(); err != nil || !version.AtLeast(2, 40) {
		status.Blocker = "Updating needs git 2.40 or newer: upgrade git, then run `stile doctor`."
		return status, nil
	}
	if branchErr != nil {
		status.Blocker = "Your checkout is not on a branch: check out the branch this session should follow."
		return status, nil
	}
	operation, err := gitdeps.OperationInProgress(project.Path)
	if err != nil {
		return nil, err
	}
	switch {
	case operation != "":
		status.Blocker = fmt.Sprintf("Your checkout is in the middle of %s: finish or abort it first.", operation)
		return status, nil
	case !gitdeps.IsAncestor(project.Path, session.BaseCommit, head):
		status.Blocker = fmt.Sprintf("%s does not contain the commit this session started from: check out the branch it came from.", status.Branch)
		return status, nil
	case !gitdeps.IsAncestor(project.Path, session.BaseCommit, tip):
		status.Blocker = fmt.Sprintf("%s no longer starts from its base %.7s, so Stile cannot tell which commits are the session's: put the branch back on it.", session.Branch, session.BaseCommit)
		return status, nil
	case elsewhere != "":
		status.Blocker = fmt.Sprintf("The commits Stile applied are on %s, not on %s: check out %s, or merge it into %s, then update.", elsewhere, status.Branch, elsewhere, status.Branch)
		return status, nil
	case state.rewritten:
		status.Blocker = rewrittenBlocker(applied, session)
		return status, nil
	}
	commits, err := gitdeps.BranchCommits(project.Path, session.BaseCommit, tip)
	if err != nil {
		return nil, err
	}
	if merge := slices.IndexFunc(commits, func(commit gitdeps.BranchCommit) bool { return commit.Merge }); merge >= 0 {
		status.Blocker = fmt.Sprintf("Commit %.7s is a merge, which Stile cannot carry over: go on without updating, or start a new session.", commits[merge].ID)
		return status, nil
	}

	predicted, err := s.predictSync(mergeInput{repo: project.Path, base: status.upstream, onto: head, tip: tip})
	if err != nil {
		return nil, err
	}
	status.Conflicts = predicted.conflicts
	status.Blocker, err = s.syncBlocker(project, session, predicted.written)
	return status, err
}

func (s *projectStore) syncBlocker(project Project, session Session, written []string) (string, error) {
	if s.readActivity(project.ID, session.ID).current().State == StateWorking {
		return "The agent is at work: wait until it is done. If none is running, run `stile work done` in the worktree.", nil
	}
	lock, err := gitdeps.ExistingGitPath(session.Worktree, "index.lock")
	if err != nil {
		return "", err
	}
	if lock != "" {
		return fmt.Sprintf("Another git command is working in the worktree: wait for it, or delete %s if none is running.", lock), nil
	}
	operation, err := gitdeps.OperationOrBisect(session.Worktree)
	if err != nil {
		return "", err
	}
	if operation != "" {
		return fmt.Sprintf("The worktree is in the middle of %s: finish or abort it first.", operation), nil
	}
	if branch, err := gitdeps.CurrentBranch(session.Worktree); err != nil || branch != session.Branch {
		return fmt.Sprintf("The worktree is not on %s: run `git switch %s` in it.", session.Branch, session.Branch), nil
	}
	hidden, flag, err := gitdeps.HiddenFromStatus(session.Worktree)
	if err != nil {
		return "", err
	}
	if hidden != "" {
		return fmt.Sprintf("git is told not to look for changes in %s: run `git update-index %s '%s'` in the worktree.", hidden, flag, hidden), nil
	}
	changed, _, err := gitdeps.WorktreeChanges(session.Worktree)
	if err != nil {
		return "", err
	}
	if len(changed) > 0 {
		return fmt.Sprintf("The worktree has uncommitted or untracked files, such as %s: have the agent commit them, or delete them.", changed[0]), nil
	}
	draft, reviews, err := s.readReviewState(project.ID, session.ID)
	if err != nil {
		return "", err
	}
	if len(draft.Comments) > 0 || draft.Overall != "" {
		return "You have comments that are not sent: submit or delete them first.", nil
	}
	if open := slices.IndexFunc(reviews, func(review Review) bool { return review.Done == nil }); open >= 0 {
		return fmt.Sprintf("Review %d is still open: the agent has to answer and close it first.", reviews[open].Number), nil
	}
	inTheWay, err := hiddenByGit(session.Worktree, written)
	if err != nil {
		return "", err
	}
	if inTheWay != "" {
		return fmt.Sprintf("The update would overwrite %s, which git ignores: move it out of the worktree first.", inTheWay), nil
	}
	return "", nil
}

func (s *projectStore) bringUpToDate(project Project, sessionID string, request syncRequest) error {
	defer s.applyLocks.lock(project.ID)()
	defer s.lockSession(project.ID, sessionID)()

	refuse := func(format string, values ...any) error {
		return &requestError{http.StatusConflict, "Not updated: " + fmt.Sprintf(format, values...)}
	}
	if s.serving.Err() != nil {
		return refuse("Stile is stopping: run `stile open`, then try again.")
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
	if session.Archived != nil {
		return errArchived
	}
	if s.waiting(project, session) != nil {
		return errMidSync
	}
	refs := refsOf(project)
	if found := s.inspect(project, session, refs); found.Refusal() != nil {
		return refuse("this session is damaged (%s). Fix that first.", strings.TrimSuffix(found.Damaged, "."))
	}

	status, err := s.behind(project, session)
	if err != nil {
		return err
	}
	if status == nil {
		return refuse("your branch has no commits that this session lacks.")
	}
	moved := refuse("%s or the session changed since you looked: check the page again.", status.Branch)
	switch {
	case request.Tip != status.Tip || request.Branch != status.Branch || request.Head != status.Head:
		return moved
	case status.Blocker != "":
		return refuse("%s", status.Blocker)
	}
	if err := gitdeps.CheckCommitter(project.Path); err != nil {
		return nothingChanged("git does not know who you are: set user.name and user.email with `git config`, then try again", err)
	}

	record, err := s.readSync(project.ID, session.ID)
	if err != nil {
		return err
	}
	run := syncRun{At: time.Now().UTC(), Branch: status.Branch, Tip: status.Tip, Base: session.BaseCommit, Upstream: status.upstream, Onto: status.Head, Expected: len(status.Conflicts) > 0}
	record.Current = &run
	if err := s.writeSync(project.ID, session.ID, record); err != nil {
		return nothingChanged("Stile could not record the update first: "+err.Error(), nil)
	}
	if err := gitdeps.UpdateRef(project.Path, sessionRef(session.ID, fmt.Sprintf("pre-sync-%d", len(record.Done)+1)), run.Tip); err != nil {
		return nothingChanged("Stile could not keep the old commits first", err)
	}
	if tip, err := gitdeps.ResolveCommit(project.Path, "refs/heads/"+session.Branch); err != nil || tip != run.Tip {
		record.Current = nil
		return errors.Join(s.writeSync(project.ID, session.ID, record), moved)
	}

	keptBefore := len(record.Kept)
	failed := gitdeps.Rebase(session.Worktree, run.Onto, run.Upstream, emptied(lock))
	said, conflicted := saidIn(lock), failed != nil && gitdeps.HasUnmergedFiles(session.Worktree)
	if run.Expected && failed != nil {
		if recorded, err := s.recordStop(project, session, record, true); err != nil || recorded {
			return err
		}
	}
	if err := s.finishSync(project, session.ID, lock); err != nil {
		return err
	}
	tip, err := gitdeps.ResolveCommit(project.Path, "refs/heads/"+session.Branch)
	if err != nil || tip != run.Tip && gitdeps.IsAncestor(project.Path, run.Onto, tip) {
		return err
	}
	if _, _, midway, err := gitdeps.RebaseState(session.Worktree); tip == run.Tip && err == nil && !midway {
		if err := gitdeps.UndoCheckout(session.Worktree, run.Tip, run.Onto); err != nil {
			return &gitFailure{Message: fmt.Sprintf("The update stopped part way: run `git status` in %s before anything else.", session.Worktree), Output: said + "\n" + err.Error()}
		}
	}
	if record, err = s.readSync(project.ID, session.ID); err != nil {
		return err
	}
	if len(record.Kept) > keptBefore {
		kept := record.Kept[len(record.Kept)-1]
		return &gitFailure{Message: fmt.Sprintf("Not updated: files in the worktree changed while the update ran, so it was undone. They are kept at %s. Bring them back with: %s", kept.Ref, kept.Restore), Output: said}
	}
	cause := "git would not replay the commits, so clear what it names, then try again"
	switch {
	case conflicted:
		cause = "git hit a conflict that Stile did not predict, so the update was undone"
	case errors.Is(failed, gitdeps.ErrTooSlow):
		cause = "git did not finish in time, so the update was undone"
	}
	return nothingChanged(cause, errors.New(said))
}

func (s *projectStore) reportTested(project Project, session Session, summary string) (TestReport, error) {
	defer s.lockSession(project.ID, session.ID)()

	summary, err := cleanText(summary, "the summary")
	if err != nil {
		return TestReport{}, err
	}
	record, err := s.readSync(project.ID, session.ID)
	if err != nil {
		return TestReport{}, err
	}
	if waitingRun(project, session, record) != nil {
		return TestReport{}, errMidSync
	}
	if record.Untested == nil {
		return TestReport{}, &requestError{http.StatusConflict, "this session is not waiting for a re-test, so there is nothing to report"}
	}
	tip, err := gitdeps.ResolveCommit(project.Path, "refs/heads/"+session.Branch)
	if err != nil {
		return TestReport{}, err
	}
	record.Untested, record.Report = nil, &TestReport{Summary: summary, At: time.Now().UTC(), Tip: tip}
	return *record.Report, s.writeSync(project.ID, session.ID, record)
}

func (s *projectStore) handleSync(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	var request syncRequest
	if !readJSON(w, req, &request) {
		return
	}
	if err := s.bringUpToDate(project, session.ID, request); err != nil {
		writeFailure(w, err, "bring the session up to date")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *projectStore) handleSyncDone(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	var request struct {
		Summary string `json:"summary"`
	}
	if !readJSON(w, req, &request) {
		return
	}
	report, err := s.reportTested(project, session, request.Summary)
	if err != nil {
		writeFailure(w, err, "record the report")
		return
	}
	s.announceStanding(project.ID)
	writeJSON(w, report)
}
