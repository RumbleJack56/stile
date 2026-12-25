package daemon

import (
	"log"
	"net/http"
	"slices"
	"sync"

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
	Changed   bool   `json:"changed_by_update,omitempty"`
}

type overviewCommit struct {
	commitSummary
	Body        string              `json:"body"`
	Hunks       []overviewHunk      `json:"hunks"`
	FileChanges []ledger.FileChange `json:"file_changes"`
}

const ignoredListed = 10

type sessionOverview struct {
	Commits      []overviewCommit `json:"commits"`
	Apply        applyStatus      `json:"apply"`
	Siblings     []Sibling        `json:"siblings"`
	Behind       *behindStatus    `json:"behind,omitempty"`
	Tested       *TestReport      `json:"tested,omitempty"`
	Kept         []keptFiles      `json:"kept,omitempty"`
	Dropped      []droppedCommit  `json:"dropped,omitempty"`
	Sync         *Sync            `json:"sync,omitempty"`
	Ignored      []string         `json:"ignored,omitempty"`
	IgnoredCount int              `json:"ignored_count,omitempty"`
}

func (s *projectStore) describeOverview(project Project, session Session) (sessionOverview, error) {
	commits, generated, err := sessionCommits(project, session)
	if err != nil {
		return sessionOverview{}, err
	}
	overview := sessionOverview{Commits: make([]overviewCommit, 0, len(commits)), Siblings: []Sibling{}}
	applied, err := s.settleApplied(project, session.ID)
	if err != nil {
		return sessionOverview{}, err
	}
	waiting := len(applied.unapplied(project.Path, session, commits))
	for position, branchCommit := range commits {
		hunks, fileChanges, err := s.commitHunks(project, session, branchCommit, generated)
		if err != nil {
			return sessionOverview{}, err
		}
		entry := overviewCommit{
			commitSummary: summarizeCommit(branchCommit, generated),
			Body:          branchCommit.Body,
			Hunks:         make([]overviewHunk, len(hunks)),
			FileChanges:   fileChanges,
		}
		entry.Applied = position >= waiting
		for index, hunk := range hunks {
			entry.Hunks[index] = overviewHunk{
				ID: hunk.ID, File: hunk.File,
				OldStart: hunk.OldStart, OldCount: hunk.OldCount, NewStart: hunk.NewStart, NewCount: hunk.NewCount,
				Added: hunk.Added, Removed: hunk.Removed, Oversized: hunk.Oversized,
				Why: hunk.Why, Order: hunk.Order, Accepted: hunk.Accepted, Changed: hunk.Changed,
			}
		}
		overview.Commits = append(overview.Commits, entry)
	}
	if session.Archived != nil {
		overview.Apply.Blockers, overview.Apply.Applied = []string{}, applied
		return overview, nil
	}
	if overview.Apply, err = s.applyCheck(project, session, commits, generated); err != nil {
		return sessionOverview{}, err
	}
	synced, err := s.readSync(project.ID, session.ID)
	if err != nil {
		return sessionOverview{}, err
	}
	if synced.Report != nil && synced.Report.Tip == overview.Apply.Tip {
		overview.Tested = synced.Report
	}
	overview.Kept = synced.Kept
	if len(synced.Done) > 0 && (synced.Report == nil || overview.Apply.Commits > 0) {
		overview.Dropped = synced.Done[len(synced.Done)-1].Dropped
	}
	var found *Sync
	var predictions map[string]mergePrediction
	var checking sync.WaitGroup
	refs := refsOf(project)
	checking.Go(func() {
		behind, err := s.behind(project, session)
		if err != nil {
			log.Printf("comparing session %q with your branch: %v", session.ID, err)
		}
		overview.Behind = behind
	})
	checking.Go(func() {
		found, predictions = s.standingOf(project, session, s.inspect(project, session, refs), refs, true)
	})
	overview.Siblings = slices.DeleteFunc(s.siblings(project, session), func(sibling Sibling) bool { return len(sibling.Files) == 0 })
	checking.Wait()
	overview.Sync = s.syncOf(project, session, found, refs)
	if overview.Apply.Ready || found != nil {
		overview.Apply.Prediction = predictions
	}
	if len(overview.Apply.Applied) > 0 && overview.Apply.Commits == 0 {
		_, ignored, err := gitdeps.WorktreeChanges(session.Worktree)
		if err != nil {
			return sessionOverview{}, err
		}
		overview.Ignored, overview.IgnoredCount = ignored[:min(len(ignored), ignoredListed)], len(ignored)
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
