package gitdeps

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const pathsAtOnce = 100

var rebaseSettings = []string{
	"-c", "core.hooksPath=/dev/null", "-c", "commit.gpgsign=false", "-c", "rerere.enabled=false", "-c", "submodule.recurse=false",
	"-c", "gc.auto=0", "-c", "maintenance.auto=false", "-c", "rebase.instructionFormat=%s",
}

func rebasing(said *os.File) gitCommand {
	return gitCommand{limit: SlowLimit, options: rebaseSettings, env: []string{"GIT_EDITOR=true", "GIT_SEQUENCE_EDITOR=true"}, output: said}
}

func Rebase(worktree, onto, upstream string, said *os.File) error {
	_, err := rebasing(said).run(worktree, "rebase", "--merge", "--no-autostash", "--no-autosquash", "--no-update-refs", "--no-rebase-merges",
		"--quiet", "--no-fork-point", "--no-gpg-sign", "--no-rerere-autoupdate", "--no-verify", "--no-stat", "--reapply-cherry-picks", "--empty=drop", "--onto", onto, upstream)
	return err
}

func AbortRebase(worktree string, said *os.File) error {
	_, err := rebasing(said).run(worktree, "rebase", "--abort")
	return err
}

func RebaseState(worktree string) (onto, origHead string, found bool, err error) {
	paths, err := gitPaths(worktree, "rebase-merge", "rebase-apply")
	if err != nil {
		return "", "", false, err
	}
	for _, folder := range paths {
		if _, err := os.Stat(folder); err != nil {
			continue
		}
		read := func(name string) string {
			data, _ := os.ReadFile(filepath.Join(folder, name))
			return strings.TrimSpace(string(data))
		}
		return read("onto"), read("orig-head"), true, nil
	}
	return "", "", false, nil
}

func UndoCheckout(worktree, tip, onto string) error {
	output, err := readOnly.run(worktree, "diff", "-z", "--name-status", "--no-renames", tip, onto, "--")
	if err != nil {
		return fmt.Errorf("listing the files changed between %s and %s: %w", tip, onto, err)
	}
	var restore []string
	for fields := splitNUL(output); len(fields) >= 2; fields = fields[2:] {
		added, file := fields[0] == "A", fields[1]
		path := filepath.Join(worktree, file)
		info, err := os.Lstat(path)
		missing := errors.Is(err, fs.ErrNotExist)
		written := fields[0] != "D" && err == nil && info.Mode().IsRegular() && holds(worktree, onto, file)
		switch {
		case added && written:
			if err := os.Remove(path); err != nil {
				return fmt.Errorf("removing what an interrupted update left: %w", err)
			}
			for folder := filepath.Dir(file); folder != "."; folder = filepath.Dir(folder) {
				if os.Remove(filepath.Join(worktree, folder)) != nil {
					break
				}
			}
		case !added && (missing || written):
			restore = append(restore, file)
		}
	}
	for chunk := range slices.Chunk(restore, pathsAtOnce) {
		checkout := gitCommand{limit: SlowLimit, options: append([]string{"--literal-pathspecs"}, rebaseSettings...)}
		if _, err := checkout.run(worktree, "checkout", append([]string{tip, "--"}, chunk...)...); err != nil {
			return fmt.Errorf("putting back what an interrupted update changed: %w", err)
		}
	}
	return nil
}

func holds(worktree, commit, file string) bool {
	committed, committedErr := readOnly.run(worktree, "rev-parse", commit+":"+file)
	found, foundErr := readOnly.run(worktree, "hash-object", "--", file)
	return committedErr == nil && foundErr == nil && found == committed
}

func HasUnmergedFiles(worktree string) bool {
	output, err := readOnly.run(worktree, "ls-files", "--unmerged")
	return err == nil && output != ""
}

func TrackedFiles(worktree string) ([]string, error) {
	output, err := readOnly.run(worktree, "ls-files", "-z")
	if err != nil {
		return nil, fmt.Errorf("listing the files of %s: %w", worktree, err)
	}
	return slices.Compact(splitNUL(output)), nil
}

func (m Merger) ChangedFiles(from, to string) ([]string, error) {
	output, err := m.git.run(m.repoRoot, "diff", "--name-only", "-z", "--no-renames", "--ignore-submodules=none", from, to, "--")
	if err != nil {
		return nil, fmt.Errorf("listing the files changed between %s and %s: %w", from, to, err)
	}
	return splitNUL(output), nil
}
