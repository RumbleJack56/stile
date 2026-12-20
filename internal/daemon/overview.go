package daemon

import (
	"net/http"

	"stile/internal/gitdeps"
	"stile/internal/ledger"
)

// overviewHunk is a hunk without its lines: enough to list it on the session overview.
type overviewHunk struct {
	ID        string `json:"id"`
	File      string `json:"file"`
	OldStart  int    `json:"old_start"`
	OldCount  int    `json:"old_count"`
	NewStart  int    `json:"new_start"`
	NewCount  int    `json:"new_count"`
	Added     int    `json:"added"`
	Removed   int    `json:"removed"`
	Oversized bool   `json:"oversized"`
	Why       string `json:"why"`
	Order     int    `json:"order"`
	Accepted  bool   `json:"accepted"`
}

type overviewCommit struct {
	commitSummary
	Body    string         `json:"body"`
	Hunks   []overviewHunk `json:"hunks"`
	Unshown int            `json:"unshown"`
}

type sessionOverview struct {
	Commits []overviewCommit `json:"commits"`
	Apply   applyStatus      `json:"apply"`
}

func (s *projectStore) describeOverview(project Project, session Session) (sessionOverview, error) {
	commits, err := gitdeps.BranchCommits(project.Path, session.BaseCommit, "refs/heads/"+session.Branch)
	if err != nil {
		return sessionOverview{}, err
	}
	overview := sessionOverview{Commits: make([]overviewCommit, 0, len(commits))}
	for _, branchCommit := range commits {
		commit, err := gitdeps.ReadCommit(project.Path, branchCommit.ID)
		if err != nil {
			return sessionOverview{}, err
		}
		hunks, unshown, err := s.commitHunks(project, session, branchCommit.ID)
		if err != nil {
			return sessionOverview{}, err
		}
		entry := overviewCommit{
			commitSummary: commitSummary{BranchCommit: branchCommit, Large: ledger.IsLargeCommit(branchCommit.Added, branchCommit.Removed)},
			Body:          commit.Body,
			Hunks:         make([]overviewHunk, len(hunks)),
			Unshown:       len(unshown),
		}
		for index, hunk := range hunks {
			entry.Hunks[index] = overviewHunk{
				ID: hunk.ID, File: hunk.File,
				OldStart: hunk.OldStart, OldCount: hunk.OldCount, NewStart: hunk.NewStart, NewCount: hunk.NewCount,
				Added: hunk.Added, Removed: hunk.Removed, Oversized: hunk.Oversized,
				Why: hunk.Why, Order: hunk.Order, Accepted: hunk.Accepted,
			}
		}
		overview.Commits = append(overview.Commits, entry)
	}
	if overview.Apply, _, err = s.applyCheck(project, session); err != nil {
		return sessionOverview{}, err
	}
	return overview, nil
}

func (s *projectStore) handleOverview(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	overview, err := s.describeOverview(project, session)
	if err != nil {
		writeFailure(w, err, "read the session's subtasks")
		return
	}
	writeJSON(w, overview)
}
