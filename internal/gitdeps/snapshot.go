package gitdeps

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

func DiffPatch(repoRoot, from, to string, contextLines int, headingPattern string) (string, error) {
	return diffPatch(quick, repoRoot, from, to, contextLines, headingPattern)
}

func diffPatch(git gitCommand, repoRoot, from, to string, contextLines int, headingPattern string) (string, error) {
	git.options = slices.Concat(git.options, []string{"-c", "core.quotePath=false", "-c", "diff.default.xfuncname=" + headingPattern})
	return git.run(repoRoot, "diff", "--full-index", "-M", "--submodule=short", "--ignore-submodules=none", "--no-color", "--no-ext-diff", "--no-textconv",
		"--src-prefix=a/", "--dst-prefix=b/", "--inter-hunk-context=0", "--unified="+strconv.Itoa(contextLines), from, to, "--")
}

func untrackedWithinCaps(git gitCommand, worktree string) (kept, leftOut []string, err error) {
	listing, err := git.run(worktree, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, nil, fmt.Errorf("listing the new files of %s: %w", worktree, err)
	}
	size := int64(0)
	for _, path := range splitNUL(listing) {
		path = strings.TrimSuffix(path, "/")
		length := int64(0)
		if info, err := os.Lstat(filepath.Join(worktree, path)); err == nil && !info.IsDir() {
			length = info.Size()
		}
		if len(kept) == maxUntrackedFiles || size+length > maxUntrackedBytes {
			leftOut = append(leftOut, path)
			continue
		}
		kept, size = append(kept, path), size+length
	}
	return kept, leftOut, nil
}

func LeftOutFiles(worktree string) ([]string, error) {
	_, leftOut, err := untrackedWithinCaps(readOnly, worktree)
	return leftOut, err
}

type Snapshot struct {
	Tree     string
	LeftOut  []string
	worktree string
	git      gitCommand
	scratch  string
}

func SnapshotWorktree(worktree string) (tree string, leftOut []string, err error) {
	snapshot, err := takeSnapshot(worktree, false)
	snapshot.Close()
	return snapshot.Tree, snapshot.LeftOut, err
}

func ViewWorktree(worktree string) (Snapshot, error) {
	return takeSnapshot(worktree, true)
}

func (s Snapshot) Close() {
	os.RemoveAll(s.scratch)
}

func (s Snapshot) FileLines() ([]FileLines, error) {
	output, err := s.git.run(s.worktree, "diff", "--numstat", "-z", "-M", "--ignore-submodules=none", "--no-ext-diff", "--no-textconv", "HEAD", s.Tree, "--")
	if err != nil {
		return nil, fmt.Errorf("counting the uncommitted changes of %s: %w", s.worktree, err)
	}
	return parseNumstat(output), nil
}

func (s Snapshot) Patch(contextLines int, headingPattern string) (string, error) {
	return diffPatch(s.git, s.worktree, "HEAD", s.Tree, contextLines, headingPattern)
}

func takeSnapshot(worktree string, forViewing bool) (_ Snapshot, err error) {
	if _, err := os.Stat(worktree); err != nil {
		return Snapshot{}, fmt.Errorf("the worktree folder %s cannot be read (was it deleted or moved?)", worktree)
	}
	paths, err := gitPaths(worktree, "index", "objects")
	if err != nil {
		return Snapshot{}, err
	}
	scratch, err := os.MkdirTemp("", "stile-snapshot-*")
	if err != nil {
		return Snapshot{}, err
	}
	defer func() {
		if err != nil {
			os.RemoveAll(scratch)
		}
	}()

	scratchIndex := filepath.Join(scratch, "index")
	onScratchIndex := gitCommand{limit: quickLimit, env: []string{"GIT_INDEX_FILE=" + scratchIndex}}
	if forViewing {
		onScratchIndex.env = append(onScratchIndex.env, borrowingObjects(paths[1], scratch)...)
		onScratchIndex.options = []string{"-c", "core.looseCompression=0"}
	}
	if realIndex, err := os.ReadFile(paths[0]); err == nil {
		if err := os.WriteFile(scratchIndex, realIndex, 0o600); err != nil {
			return Snapshot{}, err
		}
	} else if _, err := onScratchIndex.run(worktree, "read-tree", "HEAD"); err != nil {
		return Snapshot{}, err
	}
	if _, err := onScratchIndex.run(worktree, "add", "-u"); err != nil {
		return Snapshot{}, err
	}
	kept, leftOut, err := untrackedWithinCaps(onScratchIndex, worktree)
	if err != nil {
		return Snapshot{}, err
	}
	addingKept := onScratchIndex
	addingKept.input = strings.Join(kept, "\x00")
	if _, err := addingKept.run(worktree, "update-index", "--add", "--remove", "-z", "--stdin"); err != nil {
		return Snapshot{}, fmt.Errorf("reading the new files (a new git repository inside the worktree needs a commit or a .gitignore entry): %w", err)
	}
	tree, err := onScratchIndex.run(worktree, "write-tree")
	return Snapshot{Tree: strings.TrimSpace(tree), LeftOut: leftOut, worktree: worktree, git: onScratchIndex, scratch: scratch}, err
}

func WorktreeFingerprint(worktree string) (string, error) {
	output, err := readOnly.run(worktree, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
	if err != nil {
		return "", fmt.Errorf("reading the status of %s: %w", worktree, err)
	}
	hash := sha256.New()
	hash.Write([]byte(output))
	for _, entry := range strings.Split(output, "\x00") {
		if len(entry) < 4 {
			continue
		}
		path := entry[3:]
		if info, err := os.Lstat(filepath.Join(worktree, path)); err == nil {
			fmt.Fprintf(hash, "%s|%d|%d\n", path, info.ModTime().UnixNano(), info.Size())
		}
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}

func UncommittedFiles(worktree string) ([]string, error) {
	output, err := readOnly.run(worktree, "status", "--porcelain", "--untracked-files=normal", "--no-renames")
	if err != nil {
		return nil, fmt.Errorf("reading the status of %s: %w", worktree, err)
	}
	return strings.FieldsFunc(output, func(char rune) bool { return char == '\n' }), nil
}

func UncommittedPaths(worktree string) ([]string, error) {
	output, err := glance.run(worktree, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames", "--ignore-submodules=none")
	if err != nil {
		return nil, fmt.Errorf("reading the status of %s: %w", worktree, err)
	}
	paths := splitNUL(output)
	for index, entry := range paths {
		paths[index] = entry[3:]
	}
	return paths, nil
}

func HasUncommittedEdits(worktree string) (bool, error) {
	output, err := readOnly.run(worktree, "status", "--porcelain", "--untracked-files=no")
	if err != nil {
		return false, fmt.Errorf("reading the status of %s: %w", worktree, err)
	}
	return output != "", nil
}
