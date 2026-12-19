package gitx

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"strings"

	"stile/internal/core"
)

// Commit builds a commit whose tree is the worktree content, seeded from parent
// and with exclude left out (D13). It moves no ref. A commit that touches
// harness configuration is rejected (RS12); the commit object is left unreferenced.
func (w *Worktree) Commit(ctx context.Context, parent core.SHA, msg string, exclude []string, id core.Identity) (core.SHA, error) {
	if err := checkArg(string(parent)); err != nil {
		return "", err
	}
	tree, err := w.treeOf(ctx, parent, exclude)
	if err != nil {
		return "", err
	}
	commit, err := w.commitTree(ctx, tree, parent, msg, id)
	if err != nil {
		return "", err
	}
	changed, err := w.repo.ChangedFiles(ctx, parent, commit)
	if err != nil {
		return "", err
	}
	if err := checkProtectedPaths(changed); err != nil {
		return "", err
	}
	return commit, nil
}

// commitTree creates an unsigned commit with hooks off and identity id as author and committer.
func (w *Worktree) commitTree(ctx context.Context, tree, parent core.SHA, msg string, id core.Identity) (core.SHA, error) {
	env := []string{
		"GIT_AUTHOR_NAME=" + id.Name, "GIT_AUTHOR_EMAIL=" + id.Email,
		"GIT_COMMITTER_NAME=" + id.Name, "GIT_COMMITTER_EMAIL=" + id.Email,
	}
	out, err := w.git(ctx, env, []byte(msg), "commit-tree", "--no-gpg-sign", "-p", string(parent), "-F", "-", string(tree))
	if err != nil {
		return "", err
	}
	return core.SHA(strings.TrimSpace(string(out))), nil
}

// checkProtectedPaths rejects a change set that touches harness configuration (RS12).
func checkProtectedPaths(changed []string) error {
	for _, p := range changed {
		if protectedPath(p) {
			return core.E(core.ErrInvalid, "commit changes harness configuration: "+p, "undo that change; harness configuration is not reviewable work")
		}
	}
	return nil
}

// protectedPath matches lower-cased, segment by segment, at any depth: a base name
// .mcp.json, a .claude last segment, .claude/settings*.json, or anything under .claude/hooks/.
func protectedPath(p string) bool {
	segs := strings.Split(strings.ToLower(p), "/")
	last := len(segs) - 1
	if segs[last] == ".mcp.json" || segs[last] == ".claude" {
		return true
	}
	for i := 0; i < last; i++ {
		if segs[i] != ".claude" {
			continue
		}
		if i+1 == last {
			if ok, _ := path.Match("settings*.json", segs[last]); ok {
				return true
			}
		}
		if segs[i+1] == "hooks" && i+2 <= last {
			return true
		}
	}
	return false
}

// tempIn makes a fresh directory under adminDir and returns the path of a file
// named "index" inside it (not created). cleanup removes the directory.
func tempIn(adminDir, kind string) (string, func(), error) {
	dir, err := os.MkdirTemp(adminDir, "stile-"+kind+"-")
	if err != nil {
		return "", nil, core.Wrap(err, core.ErrInternal, "create temporary directory")
	}
	return filepath.Join(dir, "index"), func() { _ = os.RemoveAll(dir) }, nil
}

// writePathspecFile writes a NUL-separated pathspec file: "." then one literal
// exclude per entry.
func writePathspecFile(file string, exclude []string) error {
	var b strings.Builder
	b.WriteString(".\x00")
	for _, e := range exclude {
		b.WriteString(":(exclude,literal)" + e + "\x00")
	}
	return os.WriteFile(file, []byte(b.String()), 0o600)
}
