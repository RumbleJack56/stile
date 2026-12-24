package commands

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"stile/internal/config"
	"stile/internal/daemon"
	"stile/internal/gitdeps"
	"stile/internal/skills"
)

const InitUsage = "init [--update-skill]"

func Init(args []string) int {
	flags := newFlags("init")
	updateSkill := flags.Bool("update-skill", false, "")
	if err := flags.Parse(args); err != nil {
		return usageError("init", InitUsage, err.Error())
	}
	if flags.NArg() != 0 {
		return usageError("init", InitUsage, fmt.Sprintf("takes no arguments, got %q", flags.Arg(0)))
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

	skillLines, outdated, err := skills.Install(repoRoot, *updateSkill)
	for _, line := range skillLines {
		fmt.Printf("skills:  %s\n", line)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "stile init: %v\n", err)
		return 1
	}
	if outdated {
		return 0
	}

	if err := printCommitNotice(repoRoot); err != nil {
		fmt.Fprintf(os.Stderr, "stile init: %v\n", err)
		return 1
	}
	return 0
}

func printCommitNotice(repoRoot string) error {
	var paths []string
	for _, setupPath := range []string{config.FileName, skills.CopyPath, skills.LinkPath} {
		path := skills.Location(repoRoot, setupPath)
		if !filepath.IsLocal(path) {
			continue
		}
		location, file := path, path
		if info, err := os.Lstat(filepath.Join(repoRoot, path)); err == nil && info.IsDir() {
			path += "/"
			file = path + "SKILL.md"
		}
		changed, err := gitdeps.HasUncommittedChanges(repoRoot, location)
		ignored, ignoredErr := gitdeps.IsIgnored(repoRoot, file)
		if err := errors.Join(err, ignoredErr); err != nil {
			return fmt.Errorf("%w. If %s was a submodule, run `git rm --cached %s`, commit that, then run `stile init` again", err, location, location)
		}
		if ignored {
			fmt.Printf("commit:  git ignores %s, so sessions will not have it. Un-ignore it if you want them to.\n", path)
		} else if changed && !slices.Contains(paths, shellQuote(path)) {
			paths = append(paths, shellQuote(path))
		}
	}
	if len(paths) == 0 {
		return nil
	}

	git, list := "git -C "+shellQuote(repoRoot), strings.Join(paths, " ")
	fmt.Println("commit:  Stile sessions start from your last commit, so the agent cannot see the setup until you commit it:")
	fmt.Printf("           %s add %s && %s commit -m 'Add Stile setup' -- %s\n", git, list, git, list)
	return nil
}

func shellQuote(text string) string {
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}
