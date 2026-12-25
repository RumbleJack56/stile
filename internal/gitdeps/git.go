package gitdeps

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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

type BranchCommit struct {
	ID      string      `json:"id"`
	Subject string      `json:"subject"`
	Merge   bool        `json:"merge"`
	Body    string      `json:"-"`
	Files   []FileLines `json:"-"`
}

func (c BranchCommit) Commit() Commit {
	return Commit{ID: c.ID, Subject: c.Subject, Body: c.Body}
}

type FileLines struct {
	Path    string
	Added   int
	Removed int
	NoLines bool
}

func BranchCommits(repoRoot, base, ref string) ([]BranchCommit, error) {
	output, err := quick.run(repoRoot, "log", "--first-parent", "-m", "--numstat", "-z", "-M", "--ignore-submodules=none", "--no-show-signature",
		"--format=%x00%x01%H%x00%P%x00%s%x00 %b", base+".."+ref, "--")
	if err != nil {
		return nil, fmt.Errorf("listing the commits of %s since %s: %w", ref, base, err)
	}

	commits := []BranchCommit{}
	for _, record := range logRecords(output) {
		fields := strings.SplitN(record, "\x00", 5)
		if len(fields) < 4 {
			return nil, fmt.Errorf("cannot read the commit record %q", record)
		}
		commits = append(commits, BranchCommit{ID: fields[0], Subject: fields[2], Merge: strings.Contains(fields[1], " "), Body: strings.TrimSpace(fields[3]), Files: parseNumstat(strings.TrimPrefix(strings.Join(fields[4:], ""), "\n"))})
	}
	return commits, nil
}

func logRecords(output string) []string {
	return strings.Split("\x00"+output, "\x00\x00\x01")[1:]
}

func parseNumstat(numstat string) []FileLines {
	var files []FileLines
	records := strings.Split(numstat, "\x00")
	for index := 0; index < len(records); index++ {
		columns := strings.SplitN(records[index], "\t", 3)
		if len(columns) < 3 {
			continue
		}
		added, _ := strconv.Atoi(columns[0])
		removed, _ := strconv.Atoi(columns[1])
		path := columns[2]
		if path == "" {
			index += 2
			path = records[index]
		}
		files = append(files, FileLines{Path: path, Added: added, Removed: removed, NoLines: columns[0] == "-"})
	}
	return files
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

type SourceCommit struct {
	Commit
	Message     string
	AuthorName  string
	AuthorEmail string
	AuthorDate  string
}

func SourceCommits(repoRoot, base, tip string) ([]SourceCommit, error) {
	output, err := quick.run(repoRoot, "log", "--reverse", "--no-show-signature", "-z", "--format=%x00%x01%H%x00%s%x00%an%x00%ae%x00%aI%x00%B", base+".."+tip, "--")
	if err != nil {
		return nil, fmt.Errorf("reading the commits since %s: %w", base, err)
	}
	commits := []SourceCommit{}
	for _, record := range logRecords(output) {
		fields := strings.Split(record, "\x00")
		commits = append(commits, SourceCommit{Commit: Commit{ID: fields[0], Subject: fields[1]}, AuthorName: fields[2], AuthorEmail: fields[3], AuthorDate: fields[4], Message: fields[5]})
	}
	return commits, nil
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
