package commands

import (
	"errors"
	"path/filepath"

	"stile/internal/daemon"
	"stile/internal/gitdeps"
)

type workspace struct {
	info     daemon.Info
	project  daemon.Project
	repoRoot string
}

func openWorkspace() (*workspace, error) {
	repoRoot, err := gitdeps.FindRepoRoot()
	if err != nil {
		return nil, errors.New("not inside a git repo: start from your project directory")
	}

	projectID, err := gitdeps.ReadProjectID(repoRoot)
	if err != nil {
		return nil, err
	}
	if projectID == "" {
		return nil, errors.New("this repo has no stile project yet: ask the human to run `stile open`")
	}

	info, err := daemon.Find()
	if errors.Is(err, daemon.ErrNotRunning) {
		return nil, errors.New("the stile daemon is not running: ask the human to run `stile open`")
	}
	if err != nil {
		return nil, err
	}

	project, err := info.Project(projectID)
	if errors.Is(err, daemon.ErrProjectNotFound) {
		return nil, errors.New("this project is not registered with the stile daemon: ask the human to run `stile open`")
	}
	if err != nil {
		return nil, err
	}
	return &workspace{info: info, project: project, repoRoot: repoRoot}, nil
}

func (w *workspace) session() (daemon.SessionListItem, bool, error) {
	sessions, err := w.info.Sessions(w.project.ID)
	if err != nil {
		return daemon.SessionListItem{}, false, err
	}
	here := resolvedPath(w.repoRoot)
	for _, session := range sessions {
		if resolvedPath(session.Worktree) == here {
			return session, true, nil
		}
	}
	return daemon.SessionListItem{}, false, nil
}

func (w *workspace) sessionHere() (daemon.Session, error) {
	session, inSession, err := w.session()
	if err == nil && !inSession {
		err = errors.New("this directory is not a stile session worktree: run it from the worktree path the web UI shows")
	}
	return session.Session, err
}

func resolvedPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}
	return filepath.Clean(path)
}
