package gitdeps

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const (
	projectIDConfigKey = "stile.projectId"
	projectIDBytes     = 8
)

var versionPattern = regexp.MustCompile(`(\d+)\.(\d+)`)

type Commit struct {
	ID      string `json:"id"`
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

type Version struct {
	Text  string
	Major int
	Minor int
}

func (v Version) AtLeast(major, minor int) bool {
	return v.Major > major || (v.Major == major && v.Minor >= minor)
}

func DetectVersion() (Version, error) {
	output, err := exec.Command("git", "--version").Output()
	if err != nil {
		return Version{}, err
	}

	text := strings.TrimSpace(string(output))
	match := versionPattern.FindStringSubmatch(text)
	if match == nil {
		return Version{}, fmt.Errorf("cannot read a version from %q", text)
	}

	major, _ := strconv.Atoi(match[1])
	minor, _ := strconv.Atoi(match[2])
	return Version{Text: text, Major: major, Minor: minor}, nil
}

func FindRepoRoot() (string, error) {
	output, err := exec.Command("git", "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func CurrentBranch(repoRoot string) (string, error) {
	output, err := exec.Command("git", "-C", repoRoot, "symbolic-ref", "--short", "HEAD").Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(output)), nil
}

func ReadProjectID(repoRoot string) (string, error) {
	output, err := exec.Command("git", "-C", repoRoot, "config", "--local", "--get", projectIDConfigKey).Output()
	if err == nil {
		return strings.TrimSpace(string(output)), nil
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
		return "", nil
	}
	return "", fmt.Errorf("reading %s from git config: %w", projectIDConfigKey, err)
}

func LoadOrCreateProjectID(repoRoot string) (string, error) {
	projectID, err := ReadProjectID(repoRoot)
	if err != nil || projectID != "" {
		return projectID, err
	}

	randomBytes := make([]byte, projectIDBytes)
	if _, err := rand.Read(randomBytes); err != nil {
		return "", err
	}
	projectID = hex.EncodeToString(randomBytes)
	if err := exec.Command("git", "-C", repoRoot, "config", "--local", projectIDConfigKey, projectID).Run(); err != nil {
		return "", fmt.Errorf("saving %s to git config: %w", projectIDConfigKey, err)
	}
	return projectID, nil
}

func HeadCommit(repoRoot string) (string, error) {
	output, err := exec.Command("git", "-C", repoRoot, "rev-parse", "--verify", "--quiet", "HEAD^{commit}").Output()
	if err == nil {
		return strings.TrimSpace(string(output)), nil
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return "", err
	}
	if exitErr.ExitCode() == 1 {
		return "", fmt.Errorf("%s has no commits yet: make a commit, then try again", repoRoot)
	}
	return "", fmt.Errorf("reading HEAD of %s: %s", repoRoot, strings.TrimSpace(string(exitErr.Stderr)))
}

func AddWorktree(repoRoot, worktreePath, branch, baseCommit string) error {
	output, err := exec.Command("git", "-C", repoRoot, "worktree", "add", "-b", branch, worktreePath, baseCommit).CombinedOutput()
	if err != nil {
		return fmt.Errorf("git worktree add: %s", strings.TrimSpace(string(output)))
	}
	return nil
}

func HasUncommittedChanges(repoRoot, path string) (bool, error) {
	output, err := exec.Command("git", "-C", repoRoot, "status", "--porcelain", "--", path).Output()
	if err != nil {
		return false, fmt.Errorf("checking %s with git status: %w", path, err)
	}
	return strings.TrimSpace(string(output)) != "", nil
}

func ResolveCommit(repoRoot, ref string) (string, error) {
	output, err := exec.Command("git", "-C", repoRoot, "rev-parse", "--verify", "--quiet", ref+"^{commit}").Output()
	if err == nil {
		return strings.TrimSpace(string(output)), nil
	}
	var exitErr *exec.ExitError
	if !errors.As(err, &exitErr) {
		return "", err
	}
	if exitErr.ExitCode() == 1 {
		return "", fmt.Errorf("%q does not name a commit in %s", ref, repoRoot)
	}
	return "", fmt.Errorf("resolving %q in %s: %s", ref, repoRoot, strings.TrimSpace(string(exitErr.Stderr)))
}

func CommitsAhead(repoRoot, base, branch string) (int, error) {
	output, err := exec.Command("git", "-C", repoRoot, "rev-list", "--count", base+".."+branch).Output()
	if err != nil {
		return 0, fmt.Errorf("counting the commits of %s since %s: %w", branch, base, err)
	}
	return strconv.Atoi(strings.TrimSpace(string(output)))
}

func ResetHard(repoRoot, commit string) error {
	output, err := exec.Command("git", "-C", repoRoot, "reset", "--hard", "--quiet", commit).CombinedOutput()
	if err != nil {
		return fmt.Errorf("git reset --hard: %s", strings.TrimSpace(string(output)))
	}
	return nil
}

type BranchCommit struct {
	ID      string `json:"id"`
	Subject string `json:"subject"`
	Merge   bool   `json:"merge"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

type DiffTotals struct {
	Files   int
	Added   int
	Removed int
}

func BranchCommits(repoRoot, base, ref string) ([]BranchCommit, error) {
	output, err := exec.Command("git", "-C", repoRoot, "log", "--first-parent", "-m", "--numstat", "--no-renames", "--no-show-signature",
		"--format=%x01%H%x00%P%x00%s", base+".."+ref, "--").Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return nil, fmt.Errorf("listing the commits of %s since %s: %s", ref, base, strings.TrimSpace(string(exitErr.Stderr)))
		}
		return nil, err
	}

	commits := []BranchCommit{}
	for _, record := range strings.Split(string(output), "\x01")[1:] {
		header, stats, _ := strings.Cut(record, "\n")
		fields := strings.SplitN(header, "\x00", 3)
		if len(fields) != 3 {
			return nil, fmt.Errorf("cannot read the commit record %q", header)
		}
		totals := sumNumstat(stats)
		commits = append(commits, BranchCommit{ID: fields[0], Subject: fields[2], Merge: strings.Contains(fields[1], " "), Added: totals.Added, Removed: totals.Removed})
	}
	return commits, nil
}

func sumNumstat(numstat string) DiffTotals {
	var totals DiffTotals
	for _, line := range strings.Split(numstat, "\n") {
		columns := strings.SplitN(line, "\t", 3)
		if len(columns) < 3 {
			continue
		}
		added, _ := strconv.Atoi(columns[0])
		removed, _ := strconv.Atoi(columns[1])
		totals.Files++
		totals.Added += added
		totals.Removed += removed
	}
	return totals
}

func DiffTotalsBetween(repoRoot, from, to string) (DiffTotals, error) {
	output, err := exec.Command("git", "-C", repoRoot, "diff", "--numstat", "--no-renames", "--no-ext-diff", "--no-textconv", from, to, "--").Output()
	if err != nil {
		return DiffTotals{}, fmt.Errorf("counting the changes from %s to %s: %w", from, to, err)
	}
	return sumNumstat(string(output)), nil
}

func TreeID(repoRoot, rev string) (string, error) {
	output, err := exec.Command("git", "-C", repoRoot, "rev-parse", "--verify", "--quiet", rev+"^{tree}").Output()
	if err != nil {
		return "", fmt.Errorf("reading the tree of %s in %s: %w", rev, repoRoot, err)
	}
	return strings.TrimSpace(string(output)), nil
}

func CommitTree(repoRoot, tree, parent, message string) (string, error) {
	command := exec.Command("git", "-C", repoRoot, "-c", "commit.gpgsign=false", "commit-tree", tree, "-p", parent, "-m", message)
	command.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=Stile", "GIT_AUTHOR_EMAIL=stile@localhost",
		"GIT_COMMITTER_NAME=Stile", "GIT_COMMITTER_EMAIL=stile@localhost")
	output, err := command.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git commit-tree: %s", strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(string(output)), nil
}

func UpdateRef(repoRoot, ref, commit string) error {
	output, err := exec.Command("git", "-C", repoRoot, "update-ref", ref, commit).CombinedOutput()
	if err != nil {
		return fmt.Errorf("git update-ref %s: %s", ref, strings.TrimSpace(string(output)))
	}
	return nil
}

func ReadCommit(repoRoot, ref string) (Commit, error) {
	output, err := exec.Command("git", "-C", repoRoot, "log", "-1", "--no-show-signature", "--format=%H%x00%B", ref, "--").Output()
	if err != nil {
		return Commit{}, fmt.Errorf("reading commit %s: %w", ref, err)
	}
	id, message, _ := strings.Cut(string(output), "\x00")
	subject, body, _ := strings.Cut(strings.TrimSpace(message), "\n")
	return Commit{ID: id, Subject: subject, Body: strings.TrimSpace(body)}, nil
}

func DiffPatch(repoRoot, from, to string, contextLines int) (string, error) {
	output, err := exec.Command("git", "-C", repoRoot, "-c", "core.quotePath=false",
		"diff", "--no-renames", "--no-color", "--no-ext-diff", "--no-textconv",
		"--src-prefix=a/", "--dst-prefix=b/", "--inter-hunk-context=0", "--unified="+strconv.Itoa(contextLines), from, to, "--").Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return "", fmt.Errorf("git diff %s %s: %s", from, to, strings.TrimSpace(string(exitErr.Stderr)))
		}
		return "", err
	}
	return string(output), nil
}

func SnapshotWorktree(worktree string) (string, error) {
	if _, err := os.Stat(worktree); err != nil {
		return "", fmt.Errorf("the worktree folder %s cannot be read (was it deleted or moved?)", worktree)
	}
	indexPath, err := exec.Command("git", "-C", worktree, "rev-parse", "--path-format=absolute", "--git-path", "index").Output()
	if err != nil {
		return "", fmt.Errorf("finding the index of %s: %w", worktree, err)
	}
	scratchDir, err := os.MkdirTemp("", "stile-snapshot-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(scratchDir)

	scratchIndex := filepath.Join(scratchDir, "index")
	environment := append(os.Environ(), "GIT_INDEX_FILE="+scratchIndex)
	run := func(args ...string) ([]byte, error) {
		command := exec.Command("git", append([]string{"-C", worktree}, args...)...)
		command.Env = environment
		output, err := command.CombinedOutput()
		if err != nil {
			return nil, fmt.Errorf("git %s: %s", args[0], strings.TrimSpace(string(output)))
		}
		return output, nil
	}

	if realIndex, err := os.ReadFile(strings.TrimSpace(string(indexPath))); err == nil {
		if err := os.WriteFile(scratchIndex, realIndex, 0o600); err != nil {
			return "", err
		}
	} else if _, err := run("read-tree", "HEAD"); err != nil {
		return "", err
	}
	if _, err := run("add", "-A", "--", "."); err != nil {
		return "", err
	}
	tree, err := run("write-tree")
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(tree)), nil
}

func WorktreeFingerprint(worktree string) (string, error) {
	output, err := exec.Command("git", "--no-optional-locks", "-C", worktree, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames").Output()
	if err != nil {
		return "", fmt.Errorf("reading the status of %s: %w", worktree, err)
	}
	hash := sha256.New()
	hash.Write(output)
	for _, entry := range strings.Split(string(output), "\x00") {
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

// ChangedFiles lists the paths that differ between two commits.
func ChangedFiles(repoRoot, from, to string) ([]string, error) {
	output, err := exec.Command("git", "-C", repoRoot, "diff", "--name-only", "-z", "--no-renames", from, to, "--").Output()
	if err != nil {
		return nil, fmt.Errorf("listing the files changed between %s and %s: %w", from, to, err)
	}
	paths := []string{}
	for _, path := range strings.Split(string(output), "\x00") {
		if path != "" {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

// DirtyPaths returns which of paths have uncommitted changes (staged, unstaged or untracked) in repoRoot's working tree.
func DirtyPaths(repoRoot string, paths []string) ([]string, error) {
	dirty := []string{}
	if len(paths) == 0 {
		return dirty, nil
	}
	args := append([]string{"--literal-pathspecs", "-C", repoRoot, "status", "--porcelain", "-z", "--untracked-files=all", "--"}, paths...)
	output, err := exec.Command("git", args...).Output()
	if err != nil {
		return nil, fmt.Errorf("checking %s with git status: %w", repoRoot, err)
	}
	entries := strings.Split(string(output), "\x00")
	for index := 0; index < len(entries); index++ {
		entry := entries[index]
		if len(entry) < 4 {
			continue
		}
		dirty = append(dirty, entry[3:])
		if entry[0] == 'R' || entry[0] == 'C' {
			index++
		}
	}
	return dirty, nil
}

// OperationInProgress names the merge, rebase, cherry-pick or revert that repoRoot is in the middle of, or returns "".
func OperationInProgress(repoRoot string) (string, error) {
	markers := []struct{ path, name string }{
		{"MERGE_HEAD", "a merge"},
		{"CHERRY_PICK_HEAD", "a cherry-pick"},
		{"REVERT_HEAD", "a revert"},
		{"rebase-merge", "a rebase"},
		{"rebase-apply", "a rebase or git am"},
		{"sequencer", "a cherry-pick or revert"},
	}
	for _, marker := range markers {
		output, err := exec.Command("git", "-C", repoRoot, "rev-parse", "--git-path", marker.path).Output()
		if err != nil {
			return "", fmt.Errorf("finding the git directory of %s: %w", repoRoot, err)
		}
		path := strings.TrimSpace(string(output))
		if !filepath.IsAbs(path) {
			path = filepath.Join(repoRoot, path)
		}
		if _, err := os.Stat(path); err == nil {
			return marker.name, nil
		}
	}
	return "", nil
}

// CherryPick copies commits, oldest first, onto the current branch of repoRoot with `git cherry-pick -x`.
// If one fails it runs `git cherry-pick --abort`, so the branch and the working tree are as they were.
func CherryPick(repoRoot string, commits []string) error {
	args := append([]string{"-C", repoRoot, "cherry-pick", "-x", "--allow-empty"}, commits...)
	output, err := exec.Command("git", args...).CombinedOutput()
	if err == nil {
		return nil
	}
	kept := []string{}
	for _, line := range strings.Split(string(output), "\n") {
		if !strings.HasPrefix(line, "hint:") {
			kept = append(kept, line)
		}
	}
	message := strings.TrimSpace(strings.Join(kept, "\n"))
	if abortErr := exec.Command("git", "-C", repoRoot, "cherry-pick", "--abort").Run(); abortErr != nil {
		return fmt.Errorf("git cherry-pick failed, and so did git cherry-pick --abort: run `git cherry-pick --abort` in %s yourself. git said: %s", repoRoot, message)
	}
	return fmt.Errorf("%s", message)
}

// RevList lists the commits in from..to, oldest first.
func RevList(repoRoot, from, to string) ([]string, error) {
	output, err := exec.Command("git", "-C", repoRoot, "rev-list", "--reverse", from+".."+to).Output()
	if err != nil {
		return nil, fmt.Errorf("listing the commits since %s: %w", from, err)
	}
	return strings.Fields(string(output)), nil
}
