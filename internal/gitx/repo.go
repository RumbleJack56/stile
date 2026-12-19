package gitx

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"stile/internal/core"
)

// maxBlobBytes is the largest file ReadBlob returns.
const maxBlobBytes = 5 << 20

// Repo is a main checkout and its common git dir.
type Repo struct{ MainDir, CommonDir string }

// Open resolves path to its main checkout. A linked worktree resolves to the
// main repository because its common dir is the main .git (D17).
func Open(ctx context.Context, path string) (*Repo, error) {
	if err := checkGitVersion(); err != nil {
		return nil, err
	}
	out, err := run(ctx, path, nil, nil, "rev-parse", "--path-format=absolute",
		"--git-common-dir", "--is-bare-repository", "--is-shallow-repository")
	if err != nil {
		return nil, core.E(core.ErrInvalid, "not a git repository", "run stile inside a git checkout")
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	if len(lines) != 3 {
		return nil, core.E(core.ErrInternal, "unexpected output from git rev-parse", "")
	}
	commonDir, bare, shallow := lines[0], lines[1] == "true", lines[2] == "true"
	switch {
	case bare:
		return nil, core.E(core.ErrInvalid, "bare repository", "stile needs a checkout with a working tree")
	case shallow:
		return nil, core.E(core.ErrPrecondition, "repository is a shallow clone", "git fetch --unshallow")
	case filepath.Base(commonDir) != ".git":
		return nil, core.E(core.ErrInvalid, "git directory is not .git", "use a normal clone")
	}
	return &Repo{MainDir: filepath.Dir(commonDir), CommonDir: commonDir}, nil
}

// RootCommit returns the smallest root commit reachable from HEAD.
func (r *Repo) RootCommit(ctx context.Context) (core.SHA, error) {
	out, err := r.git(ctx, "rev-list", "--max-parents=0", "HEAD")
	if exitIs(err, 128) && strings.Contains(stderrOf(err), "ambiguous argument") {
		return "", core.E(core.ErrInvalid, "repository has no commits", "make a first commit")
	}
	if err != nil {
		return "", err
	}
	roots := splitLines(out)
	if len(roots) == 0 {
		return "", core.E(core.ErrInvalid, "repository has no commits", "make a first commit")
	}
	sort.Strings(roots)
	return core.SHA(roots[0]), nil
}

// IsShallow reports whether the repository is a shallow clone.
func (r *Repo) IsShallow(ctx context.Context) (bool, error) {
	out, err := r.git(ctx, "rev-parse", "--is-shallow-repository")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(string(out)) == "true", nil
}

// ReadBlob returns the content of path at commit, at most 5 MiB. A symlink
// returns its target text.
func (r *Repo) ReadBlob(ctx context.Context, commit core.SHA, path string) ([]byte, error) {
	if err := firstErr(checkArg(string(commit)), checkArg(path)); err != nil {
		return nil, err
	}
	spec := string(commit) + ":" + path
	typ, err := r.git(ctx, "cat-file", "-t", spec)
	if err != nil {
		return nil, core.E(core.ErrNotFound, "file is not in that commit", "")
	}
	switch strings.TrimSpace(string(typ)) {
	case "commit":
		return nil, core.E(core.ErrInvalid, "submodule has no file content", "")
	case "tree":
		return nil, core.E(core.ErrInvalid, "path is a directory", "")
	}
	size, err := r.git(ctx, "cat-file", "-s", spec)
	if err != nil {
		return nil, err
	}
	if n, perr := strconv.ParseInt(strings.TrimSpace(string(size)), 10, 64); perr != nil {
		return nil, core.Wrap(perr, core.ErrInternal, "read blob size")
	} else if n > maxBlobBytes {
		return nil, core.E(core.ErrInvalid, "file too large to show", "open it in your editor")
	}
	return r.git(ctx, "cat-file", "blob", spec)
}

// TreeFiles lists the entries of commit under the pathspecs (path prefixes).
// With no pathspecs it lists the whole tree.
func (r *Repo) TreeFiles(ctx context.Context, commit core.SHA, pathspecs ...string) ([]core.TreeEntry, error) {
	if err := checkArg(string(commit)); err != nil {
		return nil, err
	}
	for _, p := range pathspecs {
		if err := checkArg(p); err != nil {
			return nil, err
		}
	}
	args := append([]string{"ls-tree", "-r", "-z", "--full-tree", string(commit), "--"}, pathspecs...)
	out, err := r.git(ctx, args...)
	if err != nil {
		return nil, err
	}
	var entries []core.TreeEntry
	for _, rec := range splitNUL(out) {
		meta, path, ok := strings.Cut(rec, "\t")
		fields := strings.Fields(meta)
		if !ok || len(fields) != 3 {
			return nil, core.E(core.ErrInternal, "unparseable ls-tree output", "")
		}
		entries = append(entries, core.TreeEntry{Path: path, BlobSHA: core.SHA(fields[2]), Mode: fields[0]})
	}
	return entries, nil
}

// UserIdentity returns the configured git user.name and user.email.
func (r *Repo) UserIdentity(ctx context.Context) (core.Identity, error) {
	name, err := r.configValue(ctx, "user.name")
	if err != nil {
		return core.Identity{}, err
	}
	email, err := r.configValue(ctx, "user.email")
	if err != nil {
		return core.Identity{}, err
	}
	if name == "" || email == "" {
		return core.Identity{}, core.E(core.ErrPrecondition, "git user.name and user.email are not set", "set them with git config")
	}
	return core.Identity{Name: name, Email: email}, nil
}

// configValue returns a config key, or "" when it is unset (exit 1).
func (r *Repo) configValue(ctx context.Context, key string) (string, error) {
	out, err := r.git(ctx, "config", key)
	if exitIs(err, 1) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

// PathClean reports whether path has no tracked changes, untracked files or
// ignored files in the main checkout.
func (r *Repo) PathClean(ctx context.Context, path string) (bool, error) {
	if err := checkArg(path); err != nil {
		return false, err
	}
	out, err := r.git(ctx, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignored", "--", ":(literal)"+path)
	if err != nil {
		return false, err
	}
	return len(out) == 0, nil
}

// RepairWorktrees repairs the links of worktrees whose main repository moved,
// and returns each dir's admin dir under CommonDir/worktrees.
func (r *Repo) RepairWorktrees(ctx context.Context, dirs []string) (map[string]string, error) {
	for _, d := range dirs {
		if err := checkArg(d); err != nil {
			return nil, err
		}
	}
	adminDirs := map[string]string{}
	if len(dirs) == 0 {
		return adminDirs, nil
	}
	if _, err := r.git(ctx, append([]string{"worktree", "repair"}, dirs...)...); err != nil {
		return nil, err
	}
	base := filepath.Join(r.CommonDir, "worktrees") + string(filepath.Separator)
	var broken []string
	for _, dir := range dirs {
		out, err := run(ctx, dir, nil, nil, "rev-parse", "--path-format=absolute", "--git-dir")
		admin := strings.TrimSpace(string(out))
		if err != nil || !strings.HasPrefix(admin, base) {
			broken = append(broken, dir)
			continue
		}
		adminDirs[dir] = admin
	}
	if len(broken) > 0 {
		return adminDirs, core.E(core.ErrInternal, fmt.Sprintf("worktrees still broken: %s", strings.Join(broken, ", ")), "remove and recreate them")
	}
	return adminDirs, nil
}

// splitNUL splits -z output into records, dropping the final terminator.
func splitNUL(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	return strings.Split(strings.TrimSuffix(string(b), "\x00"), "\x00")
}

// splitLines splits newline-terminated output into non-empty lines.
func splitLines(b []byte) []string {
	var out []string
	for _, line := range strings.Split(string(b), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			out = append(out, line)
		}
	}
	return out
}
