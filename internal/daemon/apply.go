package daemon

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"stile/internal/gitdeps"
)

const (
	appliedFileName  = "applied.json"
	dirtyFilesListed = 5
)

type Applied struct {
	At       time.Time `json:"at"`
	Branch   string    `json:"branch"`
	From     string    `json:"from"`
	Commits  []string  `json:"commits"`
	Strategy string    `json:"strategy,omitempty"`
	Tip      string    `json:"tip,omitempty"`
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
	Applied    *Applied                   `json:"applied"`
	Prediction map[string]mergePrediction `json:"prediction,omitempty"`
}

type applyRequest struct {
	Strategy string `json:"strategy"`
	Tip      string `json:"tip"`
	Branch   string `json:"branch"`
	Head     string `json:"head"`
}

type applyFailure struct {
	Message string `json:"error"`
	Output  string `json:"git_output,omitempty"`
}

func (f *applyFailure) Error() string {
	return f.Message
}

func notApplied(cause string, err error) error {
	failure := &applyFailure{Message: "Nothing was changed: " + cause + "."}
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

func (s *projectStore) readApplied(projectID, sessionID string) (*Applied, error) {
	dir, err := s.sessionDir(projectID, sessionID)
	if err != nil {
		return nil, err
	}
	var applied Applied
	found, err := readJSONFile(filepath.Join(dir, appliedFileName), &applied)
	if err != nil || !found {
		return nil, err
	}
	return &applied, nil
}

func (s *projectStore) writeApplied(projectID, sessionID string, applied Applied) error {
	dir, err := s.sessionDir(projectID, sessionID)
	if err != nil {
		return err
	}
	return writeJSONFile(filepath.Join(dir, appliedFileName), applied)
}

func (s *projectStore) settleApplied(project Project, sessionID string) (*Applied, error) {
	applied, err := s.readApplied(project.ID, sessionID)
	if err != nil || applied == nil || !applied.Pending {
		return applied, err
	}
	if len(applied.Commits) == 0 || !gitdeps.IsAncestor(project.Path, applied.Commits[len(applied.Commits)-1], "refs/heads/"+applied.Branch) {
		return nil, nil
	}
	applied.Pending = false
	return applied, s.writeApplied(project.ID, sessionID, *applied)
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
	if applied != nil {
		block("This session is already applied to %s.", applied.Branch)
	}

	status.Commits = len(commits)
	if len(commits) == 0 {
		block("There are no commits to apply yet.")
	} else {
		status.Tip = commits[0].ID
	}
	if version, err := gitdeps.DetectVersion(); err != nil || !version.AtLeast(2, 40) {
		block("Apply needs git 2.40 or newer: upgrade git, then run `stile doctor`.")
	}
	for _, commit := range commits {
		if commit.Merge {
			block("Commit %s is a merge, which Apply cannot copy yet.", commit.ID[:7])
		}
	}

	if branch, err := gitdeps.CurrentBranch(project.Path); err == nil {
		status.Branch = branch
	} else {
		block("Your checkout is not on a branch: check out the branch to apply to.")
	}
	if head, err := gitdeps.HeadCommit(project.Path); err == nil {
		status.Head = head
		status.Moved = head != session.BaseCommit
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
	for _, commit := range commits {
		hunks, fileChanges, err := s.commitHunks(project, session, commit.ID, generated)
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
		files, err := gitdeps.ChangedFiles(project.Path, session.BaseCommit, commits[0].ID)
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
	if len(commits) == 1 {
		request.Strategy = replayStrategy
	}
	if request.Strategy != squashStrategy && request.Strategy != replayStrategy {
		return Applied{}, &requestError{http.StatusBadRequest, "unknown way to apply: reload the page, then apply again"}
	}
	if err := gitdeps.CheckCommitter(project.Path); err != nil {
		return Applied{}, notApplied("git does not know who you are: set user.name and user.email with `git config`, then apply again", err)
	}

	merger, err := gitdeps.NewMerger(project.Path)
	if err != nil {
		return Applied{}, err
	}
	input := mergeInput{repo: project.Path, base: session.BaseCommit, onto: status.Head, tip: status.Tip}
	result, err := input.build(merger, request.Strategy, session)
	switch {
	case errors.Is(err, gitdeps.ErrTooSlow):
		return Applied{}, notApplied("git did not finish in time, perhaps while a signing prompt was waiting: apply again", err)
	case errors.Is(err, gitdeps.ErrSigning):
		return Applied{}, notApplied("git could not sign the commit: check your signing key, then apply again", err)
	case err != nil:
		return Applied{}, notApplied("git could not build the commits: see what it said", err)
	case result.conflicted:
		what := "the session"
		if result.stoppedAt != nil {
			what = fmt.Sprintf("commit %q", result.stoppedAt.Subject)
		}
		return Applied{}, notApplied(fmt.Sprintf("%s conflicts with %s", what, status.Branch), nil)
	case len(result.commits) == 0:
		return Applied{}, notApplied(status.Branch+" already has these changes", nil)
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
		return Applied{}, notApplied(fmt.Sprintf("another git command is working in your checkout: wait for it, or delete %s if none is running", lock), nil)
	}

	applied := Applied{At: time.Now().UTC(), Branch: status.Branch, From: status.Head, Commits: result.commits, Strategy: request.Strategy, Tip: status.Tip, Pending: true}
	if err := s.writeApplied(project.ID, session.ID, applied); err != nil {
		return Applied{}, notApplied("Stile could not record the Apply first: "+err.Error(), nil)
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
	case landed != nil:
		return *landed, nil
	}
	if dirtyAfter, err := gitdeps.DirtyPaths(project.Path, files); err != nil || !slices.Equal(dirtyBefore, dirtyAfter) {
		return Applied{}, &applyFailure{Message: fmt.Sprintf("git stopped part way: %s did not move, but run `git status` in %s before you apply again.", status.Branch, project.Path), Output: fmt.Sprint(failed)}
	}
	if errors.Is(failed, gitdeps.ErrTooSlow) {
		return Applied{}, notApplied("git did not finish in time: apply again", failed)
	}
	return Applied{}, notApplied("git would not update your checkout: clear what it names, then apply again", failed)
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
	var failure *applyFailure
	if errors.As(err, &failure) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusConflict)
		json.NewEncoder(w).Encode(failure)
		return
	}
	if err != nil {
		writeFailure(w, err, "apply the session")
		return
	}
	writeJSON(w, applied)
}
