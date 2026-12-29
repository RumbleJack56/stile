package gitdeps

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func AddWorktree(repoRoot, worktreePath, branch, baseCommit string) error {
	_, err := slow.run(repoRoot, "worktree", "add", "-b", branch, worktreePath, baseCommit)
	return err
}

func RestoreWorktree(repoRoot, worktreePath, branch string) error {
	quick.run(repoRoot, "worktree", "remove", worktreePath)
	_, err := slow.run(repoRoot, "worktree", "add", worktreePath, branch)
	return err
}

func RemoveWorktree(repoRoot, worktreePath string) error {
	seeingNewFiles := gitCommand{limit: SlowLimit, options: []string{"-c", "status.showUntrackedFiles=normal"}}
	_, err := seeingNewFiles.run(repoRoot, "worktree", "remove", worktreePath)
	return err
}

func WorktreeChanges(worktree string) (changed, ignored []string, err error) {
	output, err := readOnly.run(worktree, "status", "--porcelain=v1", "-z", "--ignored", "--untracked-files=normal", "--ignore-submodules=none", "--no-renames")
	if err != nil {
		return nil, nil, fmt.Errorf("reading the status of %s: %w", worktree, err)
	}
	for _, entry := range splitNUL(output) {
		if path, found := strings.CutPrefix(entry, "!! "); found {
			ignored = append(ignored, path)
		} else {
			changed = append(changed, entry[3:])
		}
	}
	return changed, ignored, nil
}

func FilledSubmodule(worktree string) (path string, err error) {
	output, err := readOnly.run(worktree, "ls-files", "--stage", "-z")
	if err != nil {
		return "", fmt.Errorf("listing the files of %s: %w", worktree, err)
	}
	for _, entry := range splitNUL(output) {
		if !strings.HasPrefix(entry, "160000 ") {
			continue
		}
		_, path, _ := strings.Cut(entry, "\t")
		if files, _ := os.ReadDir(filepath.Join(worktree, path)); len(files) > 0 {
			return path, nil
		}
	}
	return "", nil
}

func HiddenFromStatus(worktree string) (path, flag string, err error) {
	output, err := readOnly.run(worktree, "ls-files", "-v", "-z")
	if err != nil {
		return "", "", fmt.Errorf("listing the files of %s: %w", worktree, err)
	}
	for _, entry := range splitNUL(output) {
		tag, path := entry[0], entry[2:]
		assumed := tag >= 'a' && tag <= 'z'
		if !assumed && tag != 'S' {
			continue
		}
		if _, err := os.Lstat(filepath.Join(worktree, path)); err != nil {
			continue
		}
		if assumed {
			return path, "--no-assume-unchanged", nil
		}
		return path, "--no-skip-worktree", nil
	}
	return "", "", nil
}

func SessionRefs(repoRoot string) (map[string]string, error) {
	output, err := quick.run(repoRoot, "for-each-ref", "--format=%(HEAD) %(objectname) %(refname)", "refs/heads/", "refs/stile/*/archived")
	if err != nil {
		return nil, fmt.Errorf("listing the branches of %s: %w", repoRoot, err)
	}
	refs := map[string]string{}
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		name := fields[len(fields)-1]
		refs[name] = fields[len(fields)-2]
		if fields[0] == "*" {
			refs["HEAD"] = name
		}
	}
	return refs, nil
}

type Worktree struct {
	Path   string
	Branch string
	Locked bool
}

func Worktrees(repoRoot string) ([]Worktree, error) {
	output, err := quick.run(repoRoot, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, fmt.Errorf("listing the worktrees of %s: %w", repoRoot, err)
	}
	worktrees := []Worktree{}
	for _, line := range strings.Split(output, "\n") {
		key, value, _ := strings.Cut(line, " ")
		switch key {
		case "worktree":
			worktrees = append(worktrees, Worktree{Path: value})
		case "branch":
			worktrees[len(worktrees)-1].Branch = strings.TrimPrefix(value, "refs/heads/")
		case "locked":
			worktrees[len(worktrees)-1].Locked = true
		}
	}
	return worktrees, nil
}

func WorktreeHead(repoRoot, name, branch string) (tip string, detached bool) {
	common, err := CommonDir(repoRoot)
	if err != nil {
		return "", false
	}
	admin := filepath.Join(common, "worktrees", name)
	head, err := os.ReadFile(filepath.Join(admin, "HEAD"))
	if err != nil {
		return "", false
	}
	ref := strings.TrimSpace(string(head))
	if !strings.HasPrefix(ref, "ref: ") {
		return "", true
	}
	if ref != "ref: refs/heads/"+branch {
		return "", false
	}
	log, err := os.ReadFile(filepath.Join(admin, "logs", "HEAD"))
	if err != nil {
		return "", false
	}
	lines := strings.Split(strings.TrimSpace(string(log)), "\n")
	fields := strings.Fields(lines[len(lines)-1])
	if len(fields) < 2 {
		return "", false
	}
	return fields[1], false
}

func HasUncommittedChanges(repoRoot, path string) (bool, error) {
	output, err := quick.run(repoRoot, "status", "--porcelain", "--", path)
	if err != nil {
		return false, fmt.Errorf("checking %s with git status: %w", path, err)
	}
	return strings.TrimSpace(output) != "", nil
}
