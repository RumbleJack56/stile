package gitdeps

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

const (
	projectIDConfigKey = "stile.projectId"
	projectIDBytes     = 8
)

var versionPattern = regexp.MustCompile(`(\d+)\.(\d+)`)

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
