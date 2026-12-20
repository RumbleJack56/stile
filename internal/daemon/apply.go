package daemon

import (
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

// Applied records an Apply: the branch, its commit before, and the new commits on it, oldest first.
type Applied struct {
	At      time.Time `json:"at"`
	Branch  string    `json:"branch"`
	From    string    `json:"from"`
	Commits []string  `json:"commits"`
}

type applyStatus struct {
	Branch   string   `json:"branch"`
	Moved    bool     `json:"moved"`
	Commits  int      `json:"commits"`
	Ready    bool     `json:"ready"`
	Blockers []string `json:"blockers"`
	Applied  *Applied `json:"applied"`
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

// applyCheck says whether the session's commits can be applied to the main checkout's branch. It lists every blocker, so the page shows them all at once.
// The commits it returns are newest first, as gitdeps.BranchCommits gives them.
func (s *projectStore) applyCheck(project Project, session Session) (applyStatus, []gitdeps.BranchCommit, error) {
	status := applyStatus{Blockers: []string{}}
	block := func(format string, values ...any) {
		status.Blockers = append(status.Blockers, fmt.Sprintf(format, values...))
	}

	applied, err := s.readApplied(project.ID, session.ID)
	if err != nil {
		return applyStatus{}, nil, err
	}
	status.Applied = applied
	if applied != nil {
		block("This session is already applied to %s.", applied.Branch)
	}

	commits, err := gitdeps.BranchCommits(project.Path, session.BaseCommit, "refs/heads/"+session.Branch)
	if err != nil {
		return applyStatus{}, nil, err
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
		return applyStatus{}, nil, err
	}
	if uncommitted {
		block("The agent's worktree has uncommitted changes: they must be committed or dropped first.")
	}

	draft, reviews, err := s.readReviewState(project.ID, session.ID)
	if err != nil {
		return applyStatus{}, nil, err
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
		hunks, _, err := s.commitHunks(project, session, commit.ID)
		if err != nil {
			return applyStatus{}, nil, err
		}
		for _, hunk := range hunks {
			total++
			if hunk.Accepted {
				accepted++
			}
		}
	}
	if accepted < total {
		block("%d of %d hunks are not accepted yet.", total-accepted, total)
	}

	operation, err := gitdeps.OperationInProgress(project.Path)
	if err != nil {
		return applyStatus{}, nil, err
	}
	if operation != "" {
		block("Your checkout is in the middle of %s: finish or abort it first.", operation)
	}

	if len(commits) > 0 {
		files, err := gitdeps.ChangedFiles(project.Path, session.BaseCommit, commits[0].ID)
		if err != nil {
			return applyStatus{}, nil, err
		}
		dirty, err := gitdeps.DirtyPaths(project.Path, files)
		if err != nil {
			return applyStatus{}, nil, err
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
	return status, commits, nil
}

func (s *projectStore) apply(project Project, session Session) (Applied, error) {
	s.sessionMu.Lock()
	defer s.sessionMu.Unlock()

	status, commits, err := s.applyCheck(project, session)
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
	if err := gitdeps.CherryPick(project.Path, oldestFirst); err != nil {
		return Applied{}, &requestError{http.StatusConflict, fmt.Sprintf("the commits do not apply cleanly to %s, so nothing was changed. git said: %v", status.Branch, err)}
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
	if err != nil {
		writeFailure(w, err, "apply the session")
		return
	}
	writeJSON(w, applied)
}
