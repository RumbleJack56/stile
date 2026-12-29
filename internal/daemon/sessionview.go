package daemon

import (
	"fmt"
	"log"
	"net/http"
	"slices"

	"stile/internal/gitdeps"
	"stile/internal/ledger"
)

const uncommittedSelection = "uncommitted"

type commitSummary struct {
	gitdeps.BranchCommit
	Added   int  `json:"added"`
	Removed int  `json:"removed"`
	Large   bool `json:"large"`
	Left    *int `json:"left,omitempty"`
	Applied bool `json:"applied,omitempty"`
}

type uncommittedSummary struct {
	Files   int    `json:"files"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	Large   bool   `json:"large"`
	Error   string `json:"error,omitempty"`
	LeftOut
}

type LeftOut struct {
	LeftOutPaths []string `json:"left_out,omitempty"`
	LeftOutCount int      `json:"left_out_count,omitempty"`
}

func firstLeftOut(paths []string) LeftOut {
	return LeftOut{LeftOutPaths: paths[:min(len(paths), leftOutListed)], LeftOutCount: len(paths)}
}

type sessionDetail struct {
	Session
	CommitsAhead int                 `json:"commits_ahead"`
	Commits      []commitSummary     `json:"commits"`
	Uncommitted  uncommittedSummary  `json:"uncommitted"`
	Selected     string              `json:"selected"`
	Commit       *gitdeps.Commit     `json:"commit"`
	Hunks        []reviewHunk        `json:"hunks"`
	FileChanges  []ledger.FileChange `json:"file_changes"`
	Draft        Draft               `json:"draft"`
	Reviews      []Review            `json:"reviews"`
	Activity     Activity            `json:"activity"`
	Sync         *Sync               `json:"sync,omitempty"`
	Damage
}

func uncommittedHunks(snapshot gitdeps.Snapshot, generated map[string]bool) ([]reviewHunk, []ledger.FileChange, error) {
	patch, err := snapshot.Patch(ledger.ContextLines, ledger.SectionStart.String())
	if err != nil {
		return nil, nil, err
	}
	derived, err := ledger.Derive(patch, generated)
	if err != nil {
		return nil, nil, fmt.Errorf("reading the uncommitted changes: %w", err)
	}
	return withAnnotations(derived.Hunks, nil), derived.FileChanges, nil
}

func (s *projectStore) viewHunks(project Project, session Session, selection string) ([]reviewHunk, error) {
	if selection == uncommittedSelection {
		snapshot, err := gitdeps.ViewWorktree(session.Worktree)
		if err != nil {
			return nil, err
		}
		defer snapshot.Close()
		hunks, _, err := uncommittedHunks(snapshot, nil)
		return hunks, err
	}
	hunks, _, err := s.commitHunks(project, session, gitdeps.BranchCommit{ID: selection}, nil)
	return hunks, err
}

func (s *projectStore) describeSession(project Project, session Session, selection string) (sessionDetail, error) {
	detail := sessionDetail{Session: session, Commits: []commitSummary{}, Hunks: []reviewHunk{}, FileChanges: []ledger.FileChange{}, Activity: s.readActivity(project.ID, session.ID).current()}

	refs, _ := gitdeps.SessionRefs(project.Path)
	detail.Damage = s.inspect(project, session, refs)
	needed, _ := s.standingOf(project, session, detail.Damage, refs, false)
	detail.Sync = needed
	if detail.Refusal() != nil {
		detail.Draft, detail.Reviews = Draft{Comments: []Comment{}}, []Review{}
		return detail, nil
	}

	var err error
	if detail.Draft, detail.Reviews, err = s.readReviewState(project.ID, session.ID); err != nil {
		return sessionDetail{}, err
	}
	synced, err := s.readSync(project.ID, session.ID)
	if err != nil {
		return sessionDetail{}, err
	}
	synced.translate(detail.Reviews)
	detail.Sync = s.syncOf(project, session, needed, refs)

	commits, err := gitdeps.BranchCommits(project.Path, session.BaseCommit, session.ref())
	if err != nil {
		return sessionDetail{}, err
	}
	detail.CommitsAhead = len(commits)

	var uncommitted []gitdeps.FileLines
	var snapshot gitdeps.Snapshot
	var snapshotErr error
	if session.Archived == nil {
		snapshot, snapshotErr = gitdeps.ViewWorktree(session.Worktree)
		defer snapshot.Close()
		if snapshotErr == nil {
			uncommitted, snapshotErr = snapshot.FileLines()
		}
	} else if selection == uncommittedSelection {
		selection = ""
	}
	generated, err := findGenerated(project, session, append(filesOf(commits), uncommitted...))
	if err != nil {
		return sessionDetail{}, err
	}
	accepted, _, err := s.readAccepted(project.ID, session.ID)
	if err != nil {
		return sessionDetail{}, err
	}
	applied, err := s.settleApplied(project, session.ID)
	if err != nil {
		return sessionDetail{}, err
	}
	waiting := len(applied.unapplied(project.Path, session, commits))
	for position, commit := range commits {
		summary := summarizeCommit(commit, generated)
		if summary.Applied = position >= waiting; summary.Applied {
			detail.Commits = append(detail.Commits, summary)
			continue
		}
		derived, err := s.hunks.derive(project.Path, commit, generated)
		if err != nil {
			return sessionDetail{}, err
		}
		summary.Left = changesLeft(derived, accepted[commit.ID])
		detail.Commits = append(detail.Commits, summary)
	}
	added, removed := countedLines(uncommitted, generated)
	detail.Uncommitted = uncommittedSummary{Files: len(uncommitted) + len(snapshot.LeftOut), Added: added, Removed: removed, Large: ledger.IsLargeCommit(added, removed), LeftOut: firstLeftOut(snapshot.LeftOut)}
	if snapshotErr != nil {
		log.Printf("reading the uncommitted changes of session %q: %v", session.ID, snapshotErr)
		detail.Uncommitted.Error = snapshotErr.Error()
	}

	listed := func(id string) bool {
		return slices.ContainsFunc(commits, func(commit gitdeps.BranchCommit) bool { return commit.ID == id })
	}
	if now := synced.commitNow(selection); !listed(selection) && listed(now) {
		selection = now
	}
	if !listed(selection) && synced.dropped(selection) {
		selection = ""
	}

	switch {
	case selection == uncommittedSelection:
		if snapshotErr != nil {
			return sessionDetail{}, snapshotErr
		}
		detail.Selected = uncommittedSelection
	case selection != "":
		if !listed(selection) {
			return sessionDetail{}, &requestError{http.StatusNotFound, fmt.Sprintf("this session has no commit %q on its branch", selection)}
		}
		detail.Selected = selection
	case snapshotErr == nil && detail.Uncommitted.Files > 0:
		detail.Selected = uncommittedSelection
	case len(commits) > 0:
		detail.Selected = commits[0].ID
	default:
		return detail, nil
	}

	if detail.Selected != uncommittedSelection {
		shown := commits[slices.IndexFunc(commits, func(commit gitdeps.BranchCommit) bool { return commit.ID == detail.Selected })]
		commit := shown.Commit()
		detail.Commit = &commit
		detail.Hunks, detail.FileChanges, err = s.commitHunks(project, session, shown, generated)
		return detail, err
	}

	detail.Hunks, detail.FileChanges, err = uncommittedHunks(snapshot, generated)
	return detail, err
}
