package daemon

import (
	"log"
	"time"

	"stile/internal/gitdeps"
)

const sessionBranchPrefix = "stile/"

func sessionRef(sessionID, name string) string {
	return "refs/stile/" + sessionID + "/" + name
}

func CrashRef(sessionID string) string {
	return sessionRef(sessionID, "crash")
}

func pinTree(repoRoot, ref, tip, tree, message string) (string, error) {
	tipTree, err := gitdeps.TreeID(repoRoot, tip)
	if err != nil {
		return "", err
	}
	commit := tip
	if tree != tipTree {
		if commit, err = gitdeps.CommitTree(repoRoot, tree, tip, message); err != nil {
			return "", err
		}
	}
	return commit, gitdeps.UpdateRef(repoRoot, ref, commit)
}

func (s *projectStore) pinUncommitted(project Project, session Session, lastSeen time.Time) string {
	defer s.lockSession(project.ID, session.ID)()
	ref, err := pinCrashState(project, session, lastSeen)
	if err != nil {
		log.Printf("pinning the uncommitted files of session %q: %v", session.ID, err)
		return ""
	}
	return ref
}

func pinCrashState(project Project, session Session, lastSeen time.Time) (string, error) {
	ref := CrashRef(session.ID)
	if pinned, err := gitdeps.CommitTime(project.Path, ref); err == nil && pinned.After(lastSeen) {
		return ref, nil
	}
	tree, _, err := gitdeps.SnapshotWorktree(session.Worktree)
	if err != nil {
		return "", err
	}
	head, err := gitdeps.TreeID(session.Worktree, "HEAD")
	if err != nil || tree == head {
		return "", err
	}
	tip, err := gitdeps.ResolveCommit(project.Path, "refs/heads/"+session.Branch)
	if err != nil {
		return "", err
	}
	_, err = pinTree(project.Path, ref, tip, tree, "Stile: uncommitted files of a stopped agent")
	return ref, err
}
