package gitdeps

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	projectIDConfigKey = "stile.projectId"
	projectIDBytes     = 8
	maxUntrackedFiles  = 2000
	maxUntrackedBytes  = 64 << 20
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
	output, err := quick.run("", "--version")
	if err != nil {
		return Version{}, err
	}

	text := strings.TrimSpace(output)
	match := versionPattern.FindStringSubmatch(text)
	if match == nil {
		return Version{}, fmt.Errorf("cannot read a version from %q", text)
	}

	major, _ := strconv.Atoi(match[1])
	minor, _ := strconv.Atoi(match[2])
	return Version{Text: text, Major: major, Minor: minor}, nil
}

func FindRepoRoot() (string, error) {
	output, err := quick.run("", "rev-parse", "--show-toplevel")
	return strings.TrimSpace(output), err
}

func CurrentBranch(repoRoot string) (string, error) {
	output, err := quick.run(repoRoot, "symbolic-ref", "--short", "HEAD")
	return strings.TrimSpace(output), err
}

func ReadProjectID(repoRoot string) (string, error) {
	output, err := quick.run(repoRoot, "config", "--local", "--default", "", "--get", projectIDConfigKey)
	if err != nil {
		return "", fmt.Errorf("reading %s from git config: %w", projectIDConfigKey, err)
	}
	return strings.TrimSpace(output), nil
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
	if _, err := quick.run(repoRoot, "config", "--local", projectIDConfigKey, projectID); err != nil {
		return "", fmt.Errorf("saving %s to git config: %w", projectIDConfigKey, err)
	}
	return projectID, nil
}

func HeadCommit(repoRoot string) (string, error) {
	output, err := quick.run(repoRoot, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if foundNothing(err) {
		return "", fmt.Errorf("%s has no commits yet: make a commit, then try again", repoRoot)
	}
	if err != nil {
		return "", fmt.Errorf("reading HEAD of %s: %w", repoRoot, err)
	}
	return strings.TrimSpace(output), nil
}

func IsIgnored(repoRoot, path string) (bool, error) {
	_, err := quick.run(repoRoot, "check-ignore", "--quiet", "--", path)
	if foundNothing(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("checking %s with git check-ignore: %w", path, err)
	}
	return true, nil
}

func CommonDir(repoRoot string) (string, error) {
	output, err := quick.run(repoRoot, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", fmt.Errorf("finding the git directory of %s: %w", repoRoot, err)
	}
	return strings.TrimSpace(output), nil
}

func ResolveCommit(repoRoot, ref string) (string, error) {
	output, err := quick.run(repoRoot, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	if foundNothing(err) {
		return "", fmt.Errorf("%q does not name a commit in %s", ref, repoRoot)
	}
	if err != nil {
		return "", fmt.Errorf("resolving %q in %s: %w", ref, repoRoot, err)
	}
	return strings.TrimSpace(output), nil
}

func CommitsAhead(repoRoot, base, branch string) (int, error) {
	output, err := quick.run(repoRoot, "rev-list", "--count", base+".."+branch)
	if err != nil {
		return 0, fmt.Errorf("counting the commits of %s since %s: %w", branch, base, err)
	}
	return strconv.Atoi(strings.TrimSpace(output))
}

func ResetHard(repoRoot, commit string) error {
	_, err := slow.run(repoRoot, "reset", "--hard", "--quiet", commit)
	return err
}

func MergeBase(repoRoot, one, other string) (string, error) {
	output, err := quick.run(repoRoot, "merge-base", one, other)
	if err != nil {
		return "", fmt.Errorf("finding where %s and %s meet: %w", one, other, err)
	}
	return strings.TrimSpace(output), nil
}

var RunsGit240 = sync.OnceValue(func() bool {
	version, err := DetectVersion()
	return err == nil && version.AtLeast(2, 40)
})

func LinguistGenerated(repoRoot, commit string, paths []string) (map[string]string, error) {
	values := map[string]string{}
	if len(paths) == 0 || !RunsGit240() {
		return values, nil
	}
	info, err := ExistingGitPath(repoRoot, "info/attributes")
	if err != nil {
		return nil, err
	}
	if local, _ := os.ReadFile(info); strings.Contains(string(local), "linguist-generated") {
		return values, nil
	}
	reading := gitCommand{limit: quickLimit, input: strings.Join(paths, "\x00"), options: []string{"-c", "core.attributesFile=/dev/null"}, env: []string{"GIT_ATTR_NOSYSTEM=1"}}
	output, err := reading.run(repoRoot, "check-attr", "--source="+commit, "--stdin", "-z", "linguist-generated")
	if err != nil {
		return nil, fmt.Errorf("reading the git attributes of %s: %w", commit, err)
	}
	fields := strings.Split(output, "\x00")
	for index := 0; index+2 < len(fields); index += 3 {
		values[fields[index]] = fields[index+2]
	}
	return values, nil
}

func RefExists(repoRoot, ref string) bool {
	_, err := quick.run(repoRoot, "show-ref", "--verify", "--quiet", ref)
	return err == nil
}

func CommitTime(repoRoot, ref string) (time.Time, error) {
	output, err := quick.run(repoRoot, "show", "--no-patch", "--no-show-signature", "--format=%ct", ref)
	if err != nil {
		return time.Time{}, fmt.Errorf("reading the time of %s: %w", ref, err)
	}
	seconds, err := strconv.ParseInt(strings.TrimSpace(output), 10, 64)
	return time.Unix(seconds, 0), err
}

func TreeID(repoRoot, rev string) (string, error) {
	output, err := quick.run(repoRoot, "rev-parse", "--verify", rev+"^{tree}")
	if err != nil {
		return "", fmt.Errorf("reading the tree of %s in %s: %w", rev, repoRoot, err)
	}
	return strings.TrimSpace(output), nil
}

func CommitTree(repoRoot, tree, parent, message string) (string, error) {
	asStile := gitCommand{limit: quickLimit, options: []string{"-c", "commit.gpgsign=false"}, env: []string{
		"GIT_AUTHOR_NAME=Stile", "GIT_AUTHOR_EMAIL=stile@localhost",
		"GIT_COMMITTER_NAME=Stile", "GIT_COMMITTER_EMAIL=stile@localhost",
	}}
	output, err := asStile.run(repoRoot, "commit-tree", tree, "-p", parent, "-m", message)
	return strings.TrimSpace(output), err
}

func UpdateRef(repoRoot, ref, commit string) error {
	_, err := quick.run(repoRoot, "update-ref", ref, commit)
	return err
}

func DeleteRef(repoRoot, ref, commit string) error {
	_, err := quick.run(repoRoot, "update-ref", "-d", ref, commit)
	return err
}

func CheckCommitter(repoRoot string) error {
	_, err := quick.run(repoRoot, "var", "GIT_COMMITTER_IDENT")
	return err
}

func IsAncestor(repoRoot, commit, ref string) bool {
	found, _ := Contains(repoRoot, commit, ref)
	return found
}

func Contains(repoRoot, commit, ref string) (bool, error) {
	_, err := quick.run(repoRoot, "merge-base", "--is-ancestor", commit, ref)
	if err == nil || foundNothing(err) {
		return err == nil, nil
	}
	return false, fmt.Errorf("looking for %s in %s: %w", commit, ref, err)
}

func FastForward(repoRoot, commit string) error {
	said, err := os.CreateTemp("", "stile-apply-*")
	if err != nil {
		return err
	}
	defer said.Close()
	os.Remove(said.Name())

	outlivingUs := gitCommand{limit: SlowLimit, output: said}
	_, err = outlivingUs.run(repoRoot, "merge", "--ff-only", "--no-autostash", "--no-overwrite-ignore", "--quiet", commit)
	if err == nil || errors.Is(err, ErrTooSlow) {
		return err
	}
	said.Seek(0, io.SeekStart)
	if words, _ := io.ReadAll(said); len(words) > 0 {
		return fmt.Errorf("git said: %s", strings.TrimSpace(string(words)))
	}
	return err
}

func ChangedFiles(repoRoot, from, to string) ([]string, error) {
	output, err := quick.run(repoRoot, "diff", "--name-only", "-z", "--no-renames", "--ignore-submodules=none", from, to, "--")
	if err != nil {
		return nil, fmt.Errorf("listing the files changed between %s and %s: %w", from, to, err)
	}
	return splitNUL(output), nil
}

func splitNUL(output string) []string {
	if output == "" {
		return []string{}
	}
	return strings.Split(strings.TrimSuffix(output, "\x00"), "\x00")
}

func DirtyPaths(repoRoot string, paths []string) ([]string, error) {
	dirty := []string{}
	if len(paths) == 0 {
		return dirty, nil
	}
	literalPaths := gitCommand{limit: quickLimit, options: []string{"--literal-pathspecs"}}
	output, err := literalPaths.run(repoRoot, "status", append([]string{"--porcelain", "-z", "--untracked-files=all", "--"}, paths...)...)
	if err != nil {
		return nil, fmt.Errorf("checking %s with git status: %w", repoRoot, err)
	}
	entries := strings.Split(output, "\x00")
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

func OperationInProgress(repoRoot string) (string, error) {
	paths, err := gitPaths(repoRoot, "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-merge", "rebase-apply", "sequencer")
	if err != nil {
		return "", err
	}
	names := []string{"a merge", "a cherry-pick", "a revert", "a rebase", "a rebase or git am", "a cherry-pick or revert"}
	for index, path := range paths {
		if _, err := os.Stat(path); err == nil {
			return names[index], nil
		}
	}
	return "", nil
}

func OperationOrBisect(worktree string) (string, error) {
	bisect, err := ExistingGitPath(worktree, "BISECT_LOG")
	if err != nil {
		return "", err
	}
	if bisect != "" {
		return "a bisect", nil
	}
	return OperationInProgress(worktree)
}

func ExistingGitPath(worktree, name string) (string, error) {
	paths, err := gitPaths(worktree, name)
	if err != nil {
		return "", err
	}
	if _, err := os.Stat(paths[0]); err != nil {
		return "", nil
	}
	return paths[0], nil
}

func gitPaths(worktree string, names ...string) ([]string, error) {
	args := []string{"--path-format=absolute"}
	for _, name := range names {
		args = append(args, "--git-path", name)
	}
	output, err := quick.run(worktree, "rev-parse", args...)
	if err != nil {
		return nil, fmt.Errorf("finding the git directory of %s: %w", worktree, err)
	}
	return strings.Split(strings.TrimSuffix(output, "\n"), "\n"), nil
}

func HasStagedChanges(repoRoot string) (bool, error) {
	output, err := quick.run(repoRoot, "diff", "--cached", "--name-only", "--ignore-submodules=none")
	if err != nil {
		return false, fmt.Errorf("reading the staged changes of %s: %w", repoRoot, err)
	}
	return output != "", nil
}

func HasCommit(repoRoot, rev, commit string) bool {
	if IsAncestor(repoRoot, commit, rev) {
		return true
	}
	output, err := quick.run(repoRoot, "cherry", rev, commit, commit+"^")
	return err == nil && strings.HasPrefix(output, "-")
}
