package daemon

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"stile/internal/gitdeps"
)

const dirtyFilesListed = 5

type Applied struct {
	At       time.Time `json:"at"`
	Branch   string    `json:"branch"`
	From     string    `json:"from"`
	Commits  []string  `json:"commits"`
	Strategy string    `json:"strategy,omitempty"`
	Tip      string    `json:"tip,omitempty"`
	Base     string    `json:"base,omitempty"`
	Pending  bool      `json:"pending,omitempty"`
}

type applyStatus struct {
	Branch     string                     `json:"branch"`
	Tip        string                     `json:"tip"`
	Head       string                     `json:"head"`
	Moved      bool                       `json:"moved"`
	Commits    int                        `json:"commits"`
	Ready      bool                       `json:"ready"`
	Blockers   []string                   `json:"blockers"`
	Applied    applications               `json:"applied,omitempty"`
	Lacks      string                     `json:"lacks,omitempty"`
	Prediction map[string]mergePrediction `json:"prediction,omitempty"`
	from       string
}

type applyRequest struct {
	Strategy string `json:"strategy"`
	Tip      string `json:"tip"`
	Branch   string `json:"branch"`
	Head     string `json:"head"`
}

type gitFailure struct {
	Message string `json:"error"`
	Output  string `json:"git_output,omitempty"`
}

func (f *gitFailure) Error() string {
	return f.Message
}

func nothingChanged(cause string, err error) error {
	failure := &gitFailure{Message: "Nothing was changed: " + cause + "."}
	if err != nil {
		lines := slices.DeleteFunc(strings.Split(err.Error(), "\n"), func(line string) bool { return strings.HasPrefix(line, "hint:") })
		text := strings.Join(lines, "\n")
		if _, said, found := strings.Cut(text, "git said: "); found {
			text = said
		}
		failure.Output = text
	}
	return failure
}

func rewrittenBlocker(applied applications, session Session) string {
	return fmt.Sprintf("The agent rewrote commits that are already applied, so Stile cannot tell what is new. Keep the new work on another branch, run `git reset --keep %.7s` in %s, and have the agent add its fix as a new commit.", applied[len(applied)-1].Tip, session.Worktree)
}

func (s *projectStore) applyCheck(project Project, session Session, commits []gitdeps.BranchCommit, generated map[string]bool) (applyStatus, error) {
	status := applyStatus{Blockers: []string{}}
	block := func(format string, values ...any) {
		status.Blockers = append(status.Blockers, fmt.Sprintf(format, values...))
	}

	applied, err := s.settleApplied(project, session.ID)
	if err != nil {
		return applyStatus{}, err
	}
	status.Applied = applied
	if len(commits) > 0 {
		status.Tip = commits[0].ID
	}
	head, headErr := gitdeps.HeadCommit(project.Path)
	state := applied.state(project.Path, session, status.Tip, cmp.Or(head, "HEAD"))
	status.from, status.Lacks = state.from, state.lacks
	waiting := commitsAfter(state.from, commits)
	if state.rewritten {
		block("%s", rewrittenBlocker(applied, session))
	}
	status.Commits = len(waiting)
	if status.Tip == "" {
		if status.Tip, err = gitdeps.ResolveCommit(project.Path, session.ref()); err != nil {
			return applyStatus{}, err
		}
	}
	switch {
	case len(applied) > 0 && len(waiting) == 0:
		block("This session is already applied to %s.", applied[len(applied)-1].Branch)
	case len(commits) == 0:
		block("There are no commits to apply yet.")
	}
	if version, err := gitdeps.DetectVersion(); err != nil || !version.AtLeast(2, 40) {
		block("Apply needs git 2.40 or newer: upgrade git, then run `stile doctor`.")
	}
	for _, commit := range waiting {
		if commit.Merge {
			block("Commit %s is a merge, which Apply cannot copy yet.", commit.ID[:7])
		}
	}

	if branch, err := gitdeps.CurrentBranch(project.Path); err == nil {
		status.Branch = branch
	} else {
		block("Your checkout is not on a branch: check out the branch to apply to.")
	}
	if headErr == nil {
		status.Head = head
		status.Moved = head != session.BaseCommit && head != applied.lastCommit()
	}

	uncommitted, err := gitdeps.HasUncommittedChanges(session.Worktree, ".")
	if err != nil {
		return applyStatus{}, err
	}
	if uncommitted {
		block("The agent's worktree has uncommitted changes: they must be committed or dropped first.")
	}

	draft, reviews, err := s.readReviewState(project.ID, session.ID)
	if err != nil {
		return applyStatus{}, err
	}
	if len(draft.Comments) > 0 || draft.Overall != "" {
		block("You have draft comments that are not sent: submit or delete them first.")
	}
	for _, review := range reviews {
		if review.Done == nil {
			block("Review %d is still waiting on the agent.", review.Number)
		}
	}

	total, accepted := 0, 0
	for _, commit := range waiting {
		hunks, fileChanges, err := s.commitHunks(project, session, commit, generated)
		if err != nil {
			return applyStatus{}, err
		}
		total += len(hunks) + len(fileChanges)
		for _, hunk := range hunks {
			if hunk.Accepted {
				accepted++
			}
		}
		for _, change := range fileChanges {
			if change.Accepted {
				accepted++
			}
		}
	}
	if accepted < total {
		block("%d of %d changes are not accepted yet.", total-accepted, total)
	}

	operation, err := gitdeps.OperationInProgress(project.Path)
	if err != nil {
		return applyStatus{}, err
	}
	if operation != "" {
		block("Your checkout is in the middle of %s: finish or abort it first.", operation)
	}

	staged, err := gitdeps.HasStagedChanges(project.Path)
	if err != nil {
		return applyStatus{}, err
	}
	if staged {
		block("Your checkout has staged changes: commit, stash or unstage them first.")
	}

	if len(commits) > 0 {
		files, err := gitdeps.ChangedFiles(project.Path, status.from, commits[0].ID)
		if err != nil {
			return applyStatus{}, err
		}
		dirty, err := gitdeps.DirtyPaths(project.Path, files)
		if err != nil {
			return applyStatus{}, err
		}
		if len(dirty) > 0 {
			listed := dirty
			more := ""
			if len(dirty) > dirtyFilesListed {
				listed = dirty[:dirtyFilesListed]
				more = fmt.Sprintf(" and %d more", len(dirty)-dirtyFilesListed)
			}
			block("Files the session changes have uncommitted changes in your checkout: %s%s. Commit or stash them first.", strings.Join(listed, ", "), more)
		}
	}

	if s.waiting(project, session) != nil {
		status.Blockers = []string{errMidSync.message}
	}
	status.Ready = len(status.Blockers) == 0
	return status, nil
}

func (s *projectStore) apply(project Project, session Session, request applyRequest) (Applied, error) {
	defer s.applyLocks.lock(project.ID)()
	defer s.lockSession(project.ID, session.ID)()
	if s.serving.Err() != nil {
		return Applied{}, &requestError{http.StatusConflict, "Stile is stopping, so nothing was applied: run `stile open`, then apply again"}
	}

	commits, generated, err := sessionCommits(project, session)
	if err != nil {
		return Applied{}, err
	}
	status, err := s.applyCheck(project, session, commits, generated)
	if err != nil {
		return Applied{}, err
	}
	moved := &requestError{http.StatusConflict, fmt.Sprintf("%s or the session changed since you looked: check the page again, then apply", cmp.Or(status.Branch, "your branch"))}
	if request.Tip != status.Tip || request.Branch != status.Branch || request.Head != status.Head {
		return Applied{}, moved
	}
	if !status.Ready {
		return Applied{}, &requestError{http.StatusConflict, "cannot apply yet: " + strings.Join(status.Blockers, " ")}
	}
	if status.Commits == 1 {
		request.Strategy = replayStrategy
	}
	if request.Strategy != squashStrategy && request.Strategy != replayStrategy {
		return Applied{}, &requestError{http.StatusBadRequest, "unknown way to apply: reload the page, then apply again"}
	}
	if err := gitdeps.CheckCommitter(project.Path); err != nil {
		return Applied{}, nothingChanged("git does not know who you are: set user.name and user.email with `git config`, then apply again", err)
	}

	merger, err := gitdeps.NewMerger(project.Path)
	if err != nil {
		return Applied{}, err
	}
	input := mergeInput{repo: project.Path, base: status.from, onto: status.Head, tip: status.Tip}
	result, err := input.build(merger, request.Strategy, session)
	switch {
	case errors.Is(err, gitdeps.ErrTooSlow):
		return Applied{}, nothingChanged("git did not finish in time, perhaps while a signing prompt was waiting: apply again", err)
	case errors.Is(err, gitdeps.ErrSigning):
		return Applied{}, nothingChanged("git could not sign the commit: check your signing key, then apply again", err)
	case err != nil:
		return Applied{}, nothingChanged("git could not build the commits: see what it said", err)
	case result.conflicted:
		what := "the session"
		if result.stoppedAt != nil {
			what = fmt.Sprintf("commit %q", result.stoppedAt.Subject)
		}
		return Applied{}, nothingChanged(fmt.Sprintf("%s conflicts with %s", what, status.Branch), nil)
	case len(result.commits) == 0:
		return Applied{}, nothingChanged(status.Branch+" already has these changes", nil)
	}

	branch, _ := gitdeps.CurrentBranch(project.Path)
	head, err := gitdeps.HeadCommit(project.Path)
	if err != nil {
		return Applied{}, err
	}
	if branch != status.Branch || head != status.Head {
		return Applied{}, moved
	}
	lock, err := gitdeps.ExistingGitPath(project.Path, "index.lock")
	if err != nil {
		return Applied{}, err
	}
	if lock != "" {
		return Applied{}, nothingChanged(fmt.Sprintf("another git command is working in your checkout: wait for it, or delete %s if none is running", lock), nil)
	}

	applied := Applied{At: time.Now().UTC(), Branch: status.Branch, From: status.Head, Commits: result.commits, Strategy: request.Strategy, Tip: status.Tip, Base: status.from, Pending: true}
	if err := s.writeApplied(project.ID, session.ID, append(slices.Clone(status.Applied), applied)); err != nil {
		return Applied{}, nothingChanged("Stile could not record the Apply first: "+err.Error(), nil)
	}
	target := result.commits[len(result.commits)-1]
	files, err := gitdeps.ChangedFiles(project.Path, status.Head, target)
	if err != nil {
		return Applied{}, err
	}
	dirtyBefore, err := gitdeps.DirtyPaths(project.Path, files)
	if err != nil {
		return Applied{}, err
	}

	failed := gitdeps.FastForward(project.Path, target)
	landed, err := s.settleApplied(project, session.ID)
	switch {
	case err != nil:
		return Applied{}, fmt.Errorf("check the page: Stile could not tell whether the commits reached %s: %w", status.Branch, err)
	case len(landed) > len(status.Applied):
		return landed[len(landed)-1], nil
	}
	if dirtyAfter, err := gitdeps.DirtyPaths(project.Path, files); err != nil || !slices.Equal(dirtyBefore, dirtyAfter) {
		return Applied{}, &gitFailure{Message: fmt.Sprintf("git stopped part way: %s did not move, but run `git status` in %s before you apply again.", status.Branch, project.Path), Output: fmt.Sprint(failed)}
	}
	if errors.Is(failed, gitdeps.ErrTooSlow) {
		return Applied{}, nothingChanged("git did not finish in time: apply again", failed)
	}
	return Applied{}, nothingChanged("git would not update your checkout: clear what it names, then apply again", failed)
}

func (s *projectStore) handleApply(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	var request applyRequest
	if !readJSON(w, req, &request) {
		return
	}
	applied, err := s.apply(project, session, request)
	if err != nil {
		writeFailure(w, err, "apply the session")
		return
	}
	writeJSON(w, applied)
}
