package daemon

import (
	"net/http"
	"slices"

	"stile/internal/gitdeps"
)

type HandoverCommit struct {
	gitdeps.Commit
	Unexplained []HunkInfo `json:"unexplained,omitempty"`
}

type PendingReview struct {
	Number     int `json:"number"`
	Unanswered int `json:"unanswered"`
}

type Handover struct {
	Session     Session          `json:"session"`
	Activity    Activity         `json:"activity"`
	ChatLog     string           `json:"chat_log,omitempty"`
	Calls       []string         `json:"calls,omitempty"`
	Commits     []HandoverCommit `json:"commits,omitempty"`
	Reviews     []PendingReview  `json:"reviews,omitempty"`
	Uncommitted []string         `json:"uncommitted,omitempty"`
	Snapshot    string           `json:"snapshot,omitempty"`
	IndexLock   string           `json:"index_lock,omitempty"`
	Operation   string           `json:"operation,omitempty"`
	Sync        *Sync            `json:"sync,omitempty"`
	DoFirst     []string         `json:"do_first,omitempty"`
	LeftOut
}

func (s *projectStore) handover(project Project, session Session) (Handover, error) {
	report := Handover{Session: session, Activity: s.readActivity(project.ID, session.ID).current()}

	commits, generated, err := sessionCommits(project, session)
	if err != nil {
		return Handover{}, err
	}
	for _, branchCommit := range slices.Backward(commits) {
		hunks, err := s.hunkReport(project, session, branchCommit, generated, nil)
		if err != nil {
			return Handover{}, err
		}
		unexplained := slices.DeleteFunc(hunks.Hunks, func(hunk HunkInfo) bool { return hunk.Why != "" })
		report.Commits = append(report.Commits, HandoverCommit{Commit: branchCommit.Commit(), Unexplained: unexplained})
	}

	reviews, err := s.readReviews(project.ID, session.ID)
	if err != nil {
		return Handover{}, err
	}
	for _, review := range reviews {
		if review.Done != nil {
			continue
		}
		open := PendingReview{Number: review.Number}
		for _, comment := range review.Comments {
			if comment.Reply == nil {
				open.Unanswered++
			}
		}
		report.Reviews = append(report.Reviews, open)
	}

	if report.Uncommitted, err = gitdeps.UncommittedFiles(session.Worktree); err != nil {
		return Handover{}, err
	}
	if report.IndexLock, err = gitdeps.ExistingGitPath(session.Worktree, "index.lock"); err != nil {
		return Handover{}, err
	}
	if report.Operation, err = gitdeps.OperationOrBisect(session.Worktree); err != nil {
		return Handover{}, err
	}
	if report.Activity.State == StateStopped {
		report.Snapshot = s.pinUncommitted(project, session, report.Activity.LastSeen)
	}
	if run := s.waiting(project, session); run != nil {
		report.Sync, report.Operation, report.Uncommitted = s.syncingNow(project, session, run), "", nil
	}
	if report.Snapshot != "" {
		leftOut, err := gitdeps.LeftOutFiles(session.Worktree)
		if err != nil {
			return Handover{}, err
		}
		report.LeftOut = firstLeftOut(leftOut)
	}
	if _, report.Calls, err = s.readCalls(project.ID, session.ID); err != nil {
		return Handover{}, err
	}
	report.DoFirst = report.whatToDoFirst()
	return report, nil
}

func (h Handover) whatToDoFirst() []string {
	var todo []string
	if h.IndexLock != "" {
		todo = append(todo, "Check that no git process runs in this worktree, then remove the lock file.")
	}
	if h.Sync != nil {
		switch {
		case h.Sync.Busy:
			return append(todo, "git is still working on the update: wait a moment, then run `stile status`.")
		case h.Sync.Stuck:
			return append(todo, "The waiting update cannot go on: ask the human to press Cancel on the session page. Do not run git yourself.")
		}
		if h.Activity.State == StateStopped {
			todo = append(todo, "The agent before you may have left a resolution half-written: read the files with `git diff HEAD` before you build on them.")
		}
		return append(todo, "Finish the waiting update with the sync steps above (`stile status` prints them too). Do not abort it.", "Then continue with what is left of the task.")
	}
	if h.Operation != "" && len(h.Uncommitted) > 0 {
		todo = append(todo, "Copy the uncommitted changes to a folder outside this worktree (`git diff HEAD` and the new files): the next step discards them.")
	}
	if h.Operation != "" {
		todo = append(todo, "Abort the half-done git operation: `git status` names the command. Then put back what belongs to the task, which may be half-written: run the tests before you commit it.")
	} else if len(h.Uncommitted) > 0 {
		todo = append(todo, "Read the uncommitted changes (`git diff HEAD` and the new files). They may be half-written: run the tests before you build on them. Finish and commit what belongs to the task, ask the human about the rest.")
	}
	if slices.ContainsFunc(h.Commits, func(commit HandoverCommit) bool { return len(commit.Unexplained) > 0 }) {
		todo = append(todo, "Explain every hunk without a why: read its commit with `git show`, then run `stile annotate` with that commit as `--commit`.")
	}
	if len(h.Reviews) > 0 {
		todo = append(todo, "Address the human's review: run `stile review`.")
	}
	if len(todo) > 0 {
		todo = append(todo, "Then continue with what is left of the task.")
	}
	return todo
}

func (s *projectStore) handleHandover(w http.ResponseWriter, req *http.Request) {
	project, session, ok := s.sessionRequest(w, req)
	if !ok {
		return
	}
	report, err := s.handover(project, session)
	if err != nil {
		writeFailure(w, err, "read what was left in the session")
		return
	}
	writeJSON(w, report)
}
