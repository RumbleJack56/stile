package commands

import (
	"path/filepath"

	"stile/internal/daemon"
	"stile/internal/gitdeps"
)

func registerProject(info daemon.Info, repoRoot string) (daemon.Project, error) {
	projectID, err := gitdeps.LoadOrCreateProjectID(repoRoot)
	if err != nil {
		return daemon.Project{}, err
	}
	project := daemon.Project{ID: projectID, Name: filepath.Base(repoRoot), Path: repoRoot}
	if err := info.Register(project); err != nil {
		return daemon.Project{}, err
	}
	return project, nil
}
