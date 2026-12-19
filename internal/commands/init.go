package commands

import (
	"fmt"
	"os"

	"stile/internal/config"
	"stile/internal/daemon"
	"stile/internal/gitdeps"
	"stile/internal/skills"
)

func Init(args []string) int {
	if Doctor(nil) != 0 {
		fmt.Fprintln(os.Stderr, "\nstile init: fix the problems above first, nothing was changed")
		return 1
	}
	fmt.Println()

	repoRoot, err := gitdeps.FindRepoRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, "stile init: not inside a git repo, run it from your project")
		return 1
	}

	info, started, err := daemon.EnsureRunning()
	if err != nil {
		fmt.Fprintf(os.Stderr, "stile init: %v\n", err)
		return 1
	}
	if started {
		fmt.Printf("daemon:  started on %s (pid %d)\n", info.Addr(), info.PID)
	} else {
		fmt.Printf("daemon:  already running on %s (pid %d)\n", info.Addr(), info.PID)
	}

	project, err := registerProject(info, repoRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "stile init: %v\n", err)
		return 1
	}
	fmt.Printf("project: %s (%s)\n", project.Name, project.ID)

	written, err := config.WriteDefault(repoRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "stile init: %v\n", err)
		return 1
	}
	if written {
		fmt.Printf("config:  wrote %s\n", config.FileName)
	} else {
		fmt.Printf("config:  %s already exists, left as is\n", config.FileName)
	}

	installed, err := skills.Install(repoRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "stile init: %v\n", err)
		return 1
	}
	for _, skill := range installed {
		if skill.Written {
			fmt.Printf("skills:  wrote %s\n", skill.Path)
		} else {
			fmt.Printf("skills:  %s already exists, left as is\n", skill.Path)
		}
	}
	return 0
}
