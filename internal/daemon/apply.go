package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"stile/internal/gitdeps"
)

const (
	appliedFileName  = "applied.json"
	dirtyFilesListed = 5
)

type Applied struct {
	At      time.Time `json:"at"`
	Branch  string    `json:"branch"`
	From    string    `json:"from"`
	Commits []string  `json:"commits"`
}

type applyStatus struct {
	Branch     string           `json:"branch"`
	Moved      bool             `json:"moved"`
	Commits    int              `json:"commits"`
	Ready      bool             `json:"ready"`
	Blockers   []string         `json:"blockers"`
	Applied    *Applied         `json:"applied"`
	Prediction *mergePrediction `json:"prediction,omitempty"`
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

func (s *projectStore) applyCheck(project Project, session Session, commits []gitdeps.BranchCommit, generated map[string]bool) (applyStatus, error) {
	status := applyStatus{Blockers: []string{}}
	block := func(format string, values ...any) {
		status.Blockers = append(status.Blockers, fmt.Sprintf(format, values...))
	}

	applied, err := s.readApplied(project.ID, session.ID)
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

func (s *projectStore) apply(project Project, session Session) (Applied, error) {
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
	if !status.Ready {
		return Applied{}, &requestError{http.StatusConflict, "cannot apply yet: " + strings.Join(status.Blockers, " ")}
	}
	before, err := gitdeps.HeadCommit(project.Path)
	if err != nil {
		return Applied{}, err
	}
	oldestFirst := make([]string, len(commits))
	for index, commit := range commits {
		oldestFirst[len(commits)-1-index] = commit.ID
	}
	if err := gitdeps.CherryPick(project.Path, before, oldestFirst); err != nil {
		return Applied{}, err
	}
	created, err := gitdeps.RevList(project.Path, before, "HEAD")
	if err != nil {
		return Applied{}, err
	}
	applied := Applied{At: time.Now().UTC(), Branch: status.Branch, From: before, Commits: created}
	dir, err := s.sessionDir(project.ID, session.ID)
	if err != nil {
		return Applied{}, err
	}
	if err := writeJSONFile(filepath.Join(dir, appliedFileName), applied); err != nil {
		return Applied{}, fmt.Errorf("the commits are on %s, but recording the Apply failed: %w", status.Branch, err)
	}
	return applied, nil
}

func (s *projectStore) handleApply(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	var request struct{}
	if !readJSON(w, req, &request) {
		return
	}
	applied, err := s.apply(project, session)
	var failure *gitdeps.PickFailure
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
