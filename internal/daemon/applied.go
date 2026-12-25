package daemon

import (
	"bytes"
	"cmp"
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"stile/internal/gitdeps"
)

const appliedFileName = "applied.json"

type applications []Applied

func (a *applications) UnmarshalJSON(data []byte) error {
	if !bytes.HasPrefix(bytes.TrimSpace(data), []byte("{")) {
		return json.Unmarshal(data, (*[]Applied)(a))
	}
	var only Applied
	err := json.Unmarshal(data, &only)
	*a = applications{only}
	return err
}

func (a applications) lastCommit() string {
	if len(a) == 0 || len(a[len(a)-1].Commits) == 0 {
		return ""
	}
	commits := a[len(a)-1].Commits
	return commits[len(commits)-1]
}

func (s *projectStore) readApplied(projectID, sessionID string) (applications, error) {
	dir, err := s.sessionDir(projectID, sessionID)
	if err != nil {
		return nil, err
	}
	var applied applications
	if _, err := readJSONFile(filepath.Join(dir, appliedFileName), &applied); err != nil {
		return nil, err
	}
	return applied, nil
}

func (s *projectStore) writeApplied(projectID, sessionID string, applied applications) error {
	defer s.appliedLocks.lock(sessionKey(projectID, sessionID))()
	dir, err := s.sessionDir(projectID, sessionID)
	if err != nil {
		return err
	}
	return writeJSONFile(filepath.Join(dir, appliedFileName), applied)
}

func (s *projectStore) settleApplied(project Project, sessionID string) (applications, error) {
	defer s.appliedLocks.lock(sessionKey(project.ID, sessionID))()
	applied, err := s.readApplied(project.ID, sessionID)
	if err != nil || len(applied) == 0 || !applied[len(applied)-1].Pending {
		return applied, err
	}
	last := &applied[len(applied)-1]
	if at := applied.lastCommit(); at == "" || !gitdeps.IsAncestor(project.Path, at, "refs/heads/"+last.Branch) {
		return applied[:len(applied)-1], nil
	}
	last.Pending = false
	dir, err := s.sessionDir(project.ID, sessionID)
	if err != nil {
		return nil, err
	}
	return applied, writeJSONFile(filepath.Join(dir, appliedFileName), applied)
}

type appliedState struct {
	from      string
	lacks     string
	rewritten bool
}

func (a applications) state(repo string, session Session, tip, head string) appliedState {
	if len(a) == 0 || gitdeps.IsAncestor(repo, a.lastCommit(), session.BaseCommit) {
		return appliedState{from: session.BaseCommit}
	}
	last := a[len(a)-1].Tip
	if last == "" {
		last = tip
	}
	if lacks := a.current(session).lackingBranch(repo, head, last != tip); lacks != "" {
		return appliedState{from: session.BaseCommit, lacks: lacks}
	}
	if gitdeps.IsAncestor(repo, session.BaseCommit, last) && gitdeps.IsAncestor(repo, last, tip) {
		return appliedState{from: last}
	}
	return appliedState{from: session.BaseCommit, rewritten: true}
}

func (a applications) current(session Session) applications {
	whole := 0
	for index, applied := range a {
		if applied.Base == session.BaseCommit {
			whole = index
		}
	}
	return a[whole:]
}

func (a applications) onAnotherBranch(repo string, session Session, head string) (string, error) {
	for _, applied := range a.current(session) {
		if applied.isIn(repo, head) {
			continue
		}
		if applied.isIn(repo, "refs/heads/"+applied.Branch) {
			return applied.Branch, nil
		}
		branches, err := gitdeps.BranchesContaining(repo, applied.Commits[len(applied.Commits)-1])
		if err != nil {
			return "", err
		}
		for _, branch := range branches {
			if !strings.HasPrefix(branch, sessionBranchPrefix) {
				return branch, nil
			}
		}
	}
	return "", nil
}

func (a applications) lackingBranch(repo, head string, inCheckout bool) string {
	for _, applied := range a {
		if applied.isIn(repo, head) {
			continue
		}
		if inCheckout {
			branch, _ := gitdeps.CurrentBranch(repo)
			return cmp.Or(branch, "Your checkout")
		}
		if !applied.isIn(repo, "refs/heads/"+applied.Branch) {
			return applied.Branch
		}
	}
	return ""
}

func (a Applied) isIn(repo, rev string) bool {
	if len(a.Commits) > 0 && gitdeps.IsAncestor(repo, a.Commits[len(a.Commits)-1], rev) {
		return true
	}
	return !slices.ContainsFunc(a.Commits, func(commit string) bool { return !gitdeps.HasCommit(repo, rev, commit) })
}

func (a applications) unapplied(repo string, session Session, newestFirst []gitdeps.BranchCommit) []gitdeps.BranchCommit {
	if len(a) == 0 || len(newestFirst) == 0 {
		return newestFirst
	}
	return commitsAfter(a.state(repo, session, newestFirst[0].ID, "HEAD").from, newestFirst)
}

func commitsAfter(from string, newestFirst []gitdeps.BranchCommit) []gitdeps.BranchCommit {
	if at := slices.IndexFunc(newestFirst, func(commit gitdeps.BranchCommit) bool { return commit.ID == from }); at >= 0 {
		return newestFirst[:at]
	}
	return newestFirst
}
