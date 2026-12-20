package commands

import (
	"fmt"
	"os"

	"stile/internal/browser"
	"stile/internal/daemon"
	"stile/internal/gitdeps"
)

const OpenUsage = "open [--resume]"

func Open(args []string) int {
	flags := newFlags("open")
	resume := flags.Bool("resume", false, "")
	if err := flags.Parse(args); err != nil {
		return usageError("open", OpenUsage, err.Error())
	}
	if flags.NArg() != 0 {
		return usageError("open", OpenUsage, fmt.Sprintf("takes no arguments, got %q", flags.Arg(0)))
	}
	repoRoot, repoErr := gitdeps.FindRepoRoot()

	info, started, err := daemon.EnsureRunning()
	if err != nil {
		fmt.Fprintf(os.Stderr, "stile open: %v\n", err)
		return 1
	}
	if started {
		fmt.Printf("daemon:  started on %s (pid %d)\n", info.Addr(), info.PID)
	}

	if repoErr != nil {
		pageURL := info.HomeURL()
		fmt.Println("project: none (not inside a git repo), showing every project")
		fmt.Printf("url:     %s\n", pageURL)
		openBrowser(pageURL)
		return 0
	}

	project, err := registerProject(info, repoRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "stile open: %v\n", err)
		return 1
	}

	pageURL := info.ProjectURL(project.ID)
	if *resume {
		pageURL += "/sessions"
	}
	fmt.Printf("project: %s (%s)\n", project.Name, project.ID)
	fmt.Printf("url:     %s\n", pageURL)
	openBrowser(pageURL)
	return 0
}

func openBrowser(pageURL string) {
	if err := browser.Open(pageURL); err != nil {
		fmt.Fprintf(os.Stderr, "stile open: could not open a browser (%v), open the url yourself\n", err)
	}
}
