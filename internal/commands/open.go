package commands

import (
	"fmt"
	"os"
	"path/filepath"

	"stile/internal/browser"
	"stile/internal/daemon"
	"stile/internal/gitdeps"
)

func Open(args []string) int {
	repoRoot, err := gitdeps.FindRepoRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, "stile open: not inside a git repo, run it from your project")
		return 1
	}

	projectID, err := gitdeps.LoadOrCreateProjectID(repoRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "stile open: %v\n", err)
		return 1
	}

	info, started, err := daemon.EnsureRunning()
	if err != nil {
		fmt.Fprintf(os.Stderr, "stile open: %v\n", err)
		return 1
	}
	if started {
		fmt.Printf("daemon:  started on %s (pid %d)\n", info.Addr(), info.PID)
	}

	project := daemon.Project{ID: projectID, Name: filepath.Base(repoRoot), Path: repoRoot}
	if err := info.Register(project); err != nil {
		fmt.Fprintf(os.Stderr, "stile open: %v\n", err)
		return 1
	}

	projectURL := info.ProjectURL(project.ID)
	fmt.Printf("project: %s (%s)\n", project.Name, project.ID)
	fmt.Printf("url:     %s\n", projectURL)
	if err := browser.Open(projectURL); err != nil {
		fmt.Fprintf(os.Stderr, "stile open: could not open a browser (%v), open the url yourself\n", err)
	}
	return 0
}
