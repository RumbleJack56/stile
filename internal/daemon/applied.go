package daemon

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"slices"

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

func unappliedFrom(repo string, session Session, applied applications, tip string) string {
	if len(applied) == 0 {
		return session.BaseCommit
	}
	switch last := applied[len(applied)-1].Tip; {
	case last == "":
		return tip
	case gitdeps.IsAncestor(repo, session.BaseCommit, last) && gitdeps.IsAncestor(repo, last, tip):
		return last
	}
	return session.BaseCommit
}

func unappliedCommits(project Project, session Session, applied applications, newestFirst []gitdeps.BranchCommit) []gitdeps.BranchCommit {
	if len(applied) == 0 || len(newestFirst) == 0 {
		return newestFirst
	}
	from := unappliedFrom(project.Path, session, applied, newestFirst[0].ID)
	if at := slices.IndexFunc(newestFirst, func(commit gitdeps.BranchCommit) bool { return commit.ID == from }); at >= 0 {
		return newestFirst[:at]
	}
	return newestFirst
}

func lacksApplied(project Project, applied applications, head, branch string, waiting bool) string {
	at := applied.lastCommit()
	if at == "" || head == "" || gitdeps.HasCommit(project.Path, head, at) {
		return ""
	}
	if waiting {
		return branch
	}
	appliedTo := applied[len(applied)-1].Branch
	if gitdeps.HasCommit(project.Path, "refs/heads/"+appliedTo, at) {
		return ""
	}
	return appliedTo
}
