package daemon

import (
	"net/http"

	"stile/internal/gitdeps"
	"stile/internal/ledger"
)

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
	Body        string              `json:"body"`
	Hunks       []overviewHunk      `json:"hunks"`
	FileChanges []ledger.FileChange `json:"file_changes"`
}

type sessionOverview struct {
	Commits []overviewCommit `json:"commits"`
	Apply   applyStatus      `json:"apply"`
}

func (s *projectStore) describeOverview(project Project, session Session) (sessionOverview, error) {
	commits, generated, err := sessionCommits(project, session)
	if err != nil {
		return sessionOverview{}, err
	}
	overview := sessionOverview{Commits: make([]overviewCommit, 0, len(commits))}
	for _, branchCommit := range commits {
		commit, err := gitdeps.ReadCommit(project.Path, branchCommit.ID)
		if err != nil {
			return sessionOverview{}, err
		}
		hunks, fileChanges, err := s.commitHunks(project, session, branchCommit.ID, generated)
		if err != nil {
			return sessionOverview{}, err
		}
		entry := overviewCommit{
			commitSummary: summarizeCommit(branchCommit, generated),
			Body:          commit.Body,
			Hunks:         make([]overviewHunk, len(hunks)),
			FileChanges:   fileChanges,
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
	if overview.Apply, err = s.applyCheck(project, session, commits, generated); err != nil {
		return sessionOverview{}, err
	}
	overview.Apply.Prediction = s.predictApply(project, session, commits, overview.Apply)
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
