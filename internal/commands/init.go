package commands

import (
	"fmt"
	"os"
	"strings"

	"stile/internal/config"
	"stile/internal/daemon"
	"stile/internal/gitdeps"
	"stile/internal/skills"
)

const InitUsage = "init"

func Init(args []string) int {
	if exit := rejectArguments("init", args); exit != 0 {
		return exit
	}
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
	setupPaths := []string{config.FileName}
	for _, skill := range installed {
		if skill.Written {
			fmt.Printf("skills:  wrote %s\n", skill.Path)
		} else {
			fmt.Printf("skills:  %s already exists, left as is\n", skill.Path)
		}
		setupPaths = append(setupPaths, skill.Path)
	}

	if err := printCommitNotice(repoRoot, setupPaths); err != nil {
		fmt.Fprintf(os.Stderr, "stile init: %v\n", err)
		return 1
	}
	return 0
}

func printCommitNotice(repoRoot string, setupPaths []string) error {
	var uncommitted []string
	for _, path := range setupPaths {
		changed, err := gitdeps.HasUncommittedChanges(repoRoot, path)
		if err != nil {
			return err
		}
		if changed {
			uncommitted = append(uncommitted, path)
		}
	}
	if len(uncommitted) == 0 {
		return nil
	}

	paths := strings.Join(uncommitted, " ")
	fmt.Printf("commit:  not committed yet: %s\n", paths)
	fmt.Println("         Stile sessions start from your last commit, so the agent cannot see these files until you commit them.")
	fmt.Println("         To commit just these files, run:")
	fmt.Printf("           git -C %q add %s && git -C %q commit -m \"Add Stile setup\" -- %s\n", repoRoot, paths, repoRoot, paths)
	return nil
}
