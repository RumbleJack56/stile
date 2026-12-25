package commands

import (
	"fmt"

	"stile/internal/gitdeps"
)

const (
	minGitMajor = 2
	minGitMinor = 40
)

const DoctorUsage = "doctor"

func Doctor(args []string) int {
	if exit := rejectArguments("doctor", args); exit != 0 {
		return exit
	}
	installedGit, err := gitdeps.DetectVersion()
	if err != nil {
		printCheck("FAIL", "git: %v", err)
		return 1
	}

	exitCode := 0
	gitRequirement := fmt.Sprintf("need %d.%d+ for merge-tree --merge-base", minGitMajor, minGitMinor)
	if installedGit.AtLeast(minGitMajor, minGitMinor) {
		printCheck("ok", "%s (%s)", installedGit.Text, gitRequirement)
	} else {
		printCheck("FAIL", "%s (%s)", installedGit.Text, gitRequirement)
		exitCode = 1
	}

	if repoRoot, err := gitdeps.FindRepoRoot(); err == nil {
		printCheck("ok", "inside git repo %s", repoRoot)
	} else {
		printCheck("info", "not inside a git repo (stile init needs one; stile open then shows the home page)")
	}

	return exitCode
}

func printCheck(level, format string, args ...any) {
	fmt.Printf("%-5s %s\n", level, fmt.Sprintf(format, args...))
}
