package commands

import (
	"fmt"
	"os"

	"stile/internal/browser"
	"stile/internal/daemon"
	"stile/internal/gitdeps"
)

const OpenUsage = "open"

func Open(args []string) int {
	if exit := rejectArguments("open", args); exit != 0 {
		return exit
	}
	repoRoot, err := gitdeps.FindRepoRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, "stile open: not inside a git repo, run it from your project")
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

	project, err := registerProject(info, repoRoot)
	if err != nil {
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
