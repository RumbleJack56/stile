package gitx

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"stile/internal/core"
)

// Worktree is a session worktree. Every git call passes its admin dir (D13).
// Branch is the short branch name.
type Worktree struct {
	Dir, AdminDir, Branch string
	Exclude               []string
	repo                  *Repo
}

// Pos is what a worktree holds: the commit it was set up at and that commit's tree.
type Pos struct{ Commit, Tree core.SHA }

// HeadTarget is where HEAD goes. Exactly one field is set. Branch is a full ref.
type HeadTarget struct {
	Branch string
	Commit core.SHA
}

// DirtyError reports uncommitted worktree edits that block a Move.
type DirtyError struct{ Files []string }

func (e *DirtyError) Error() string {
	return "uncommitted edits in " + strings.Join(e.Files, ", ")
}

// AddWorktree creates a worktree at dir on a new branch at base, then records
// its admin dir and disables sparse checkout. On failure it removes both.
func (r *Repo) AddWorktree(ctx context.Context, dir, branch string, base core.SHA) (*Worktree, error) {
	if err := firstErr(checkArg(dir), checkArg(branch), checkArg(string(base))); err != nil {
		return nil, err
	}
	if _, err := os.Lstat(dir); err == nil {
		return nil, core.E(core.ErrConflict, dir+" already exists", "choose another directory")
	}
	if _, err := r.git(ctx, "worktree", "add", "-b", branch, dir, string(base)); err != nil {
		if strings.Contains(stderrOf(err), "already exists") {
			return nil, core.E(core.ErrConflict, "branch "+branch+" already exists", "choose another branch name")
		}
		return nil, err
	}
	w, err := r.setUpWorktree(ctx, dir, branch)
	if err != nil {
		rmErr := r.RemoveWorktree(ctx, dir)
		_, brErr := r.git(ctx, "update-ref", "-d", "refs/heads/"+branch, string(base))
		return nil, errors.Join(err, rmErr, brErr)
	}
	return w, nil
}

// setUpWorktree records the admin dir of a fresh worktree and disables its sparse checkout.
func (r *Repo) setUpWorktree(ctx context.Context, dir, branch string) (*Worktree, error) {
	out, err := run(ctx, dir, nil, nil, "rev-parse", "--path-format=absolute", "--git-dir")
	if err != nil {
		return nil, err
	}
	sparse, err := run(ctx, dir, nil, nil, "config", "--bool", "core.sparseCheckout")
	if err != nil && !exitIs(err, 1) {
		return nil, err
	}
	if strings.TrimSpace(string(sparse)) == "true" {
		if _, err := run(ctx, dir, nil, nil, "sparse-checkout", "disable"); err != nil {
			return nil, err
		}
	}
	return &Worktree{Dir: dir, AdminDir: strings.TrimSpace(string(out)), Branch: branch, repo: r}, nil
}

// OpenWorktree returns the worktree for an existing session. It calls no git.
func (r *Repo) OpenWorktree(dir, adminDir, branch string) *Worktree {
	return &Worktree{Dir: dir, AdminDir: adminDir, Branch: branch, repo: r}
}

// RemoveWorktree removes the worktree at dir and its admin entry. It never prunes:
// another worktree may be missing only because its disk is unmounted.
func (r *Repo) RemoveWorktree(ctx context.Context, dir string) error {
	if err := checkArg(dir); err != nil {
		return err
	}
	_, err := r.git(ctx, "worktree", "remove", "--force", dir)
	if err != nil && strings.Contains(stderrOf(err), "is not a working tree") {
		return nil
	}
	return err
}

// SnapshotTree returns the tree the worktree holds, with w.Exclude left out, built
// in a temporary index seeded from seed.
func (w *Worktree) SnapshotTree(ctx context.Context, seed core.SHA) (core.SHA, error) {
	if err := checkArg(string(seed)); err != nil {
		return "", err
	}
	return w.treeOf(ctx, seed, w.Exclude)
}

// Status returns the raw entries between base and the worktree content.
func (w *Worktree) Status(ctx context.Context, base core.SHA, exclude []string) ([]core.RawEntry, error) {
	if err := checkArg(string(base)); err != nil {
		return nil, err
	}
	idx, cleanup, err := tempIn(w.AdminDir, "status")
	if err != nil {
		return nil, err
	}
	defer cleanup()
	if err := w.snapshot(ctx, idx, base, exclude); err != nil {
		return nil, err
	}
	out, err := w.git(ctx, indexEnv(idx), nil, "diff-index", "--cached", "--raw", "-z", "-M",
		"--no-abbrev", "--no-color", "--no-ext-diff", "--no-textconv", string(base))
	if err != nil {
		return nil, err
	}
	return parseRaw(out)
}

// Untracked lists untracked, not ignored files in the worktree (real index).
func (w *Worktree) Untracked(ctx context.Context) ([]string, error) {
	out, err := w.git(ctx, nil, nil, "ls-files", "-z", "--others", "--exclude-standard")
	if err != nil {
		return nil, err
	}
	return splitNUL(out), nil
}

// Move makes the worktree hold to and points HEAD at head. It moves only when the
// worktree holds from exactly. Otherwise it returns *DirtyError and changes nothing.
func (w *Worktree) Move(ctx context.Context, from Pos, to core.SHA, head HeadTarget) error {
	if (head.Branch == "") == (head.Commit == "") {
		return core.E(core.ErrInternal, "HeadTarget needs exactly one of Branch and Commit", "")
	}
	headRef := head.Branch + string(head.Commit) // exactly one is set
	if err := firstErr(checkArg(string(from.Tree)), checkArg(string(to)), checkArg(headRef)); err != nil {
		return err
	}
	held, err := w.SnapshotTree(ctx, from.Tree)
	if err != nil {
		return err
	}
	tree, err := w.git(ctx, nil, nil, "rev-parse", string(to)+"^{tree}")
	if err != nil {
		return err
	}
	target := core.SHA(strings.TrimSpace(string(tree)))
	switch {
	case held == target:
		if err := w.indexCmd(ctx, "read-tree", string(to)); err != nil {
			return err
		}
		if err := w.refresh(ctx); err != nil {
			return err
		}
	case held != from.Tree:
		files, err := w.git(ctx, nil, nil, "diff-tree", "-r", "--name-only", "-z", string(from.Tree), string(held))
		if err != nil {
			return err
		}
		return &DirtyError{Files: splitNUL(files)}
	default:
		if err := w.indexCmd(ctx, "read-tree", string(from.Tree)); err != nil {
			return err
		}
		if err := w.refresh(ctx); err != nil {
			return err
		}
		if err := w.refuseUntrackedOverwrite(ctx, to); err != nil {
			return err
		}
		if err := w.indexCmd(ctx, "read-tree", "-m", "-u", string(from.Tree), string(to)); err != nil {
			return err
		}
	}
	if head.Branch != "" {
		_, err = w.git(ctx, nil, nil, "symbolic-ref", "HEAD", head.Branch)
	} else {
		_, err = w.git(ctx, nil, nil, "update-ref", "--no-deref", "HEAD", string(head.Commit))
	}
	return err
}

// indexCmd runs a command that writes the worktree index. A leftover index.lock
// is reported with the file to remove.
func (w *Worktree) indexCmd(ctx context.Context, args ...string) error {
	_, err := w.git(ctx, nil, nil, args...)
	if strings.Contains(stderrOf(err), "index.lock") {
		return core.E(core.ErrInternal, "worktree index is locked", "remove "+w.AdminDir+"/index.lock")
	}
	return err
}

// refresh refreshes the index stat data. Exit 1 only means entries needed refreshing.
func (w *Worktree) refresh(ctx context.Context) error {
	err := w.indexCmd(ctx, "update-index", "-q", "--refresh")
	if exitIs(err, 1) {
		return nil
	}
	return err
}

// refuseUntrackedOverwrite fails when an untracked, not ignored file sits at a path
// that the target commit adds. git would refuse the merge later with less detail.
func (w *Worktree) refuseUntrackedOverwrite(ctx context.Context, to core.SHA) error {
	untracked, err := w.Untracked(ctx)
	if err != nil || len(untracked) == 0 {
		return err
	}
	inWay := map[string]bool{}
	for _, p := range untracked {
		inWay[p] = true
	}
	entries, err := w.repo.TreeFiles(ctx, to)
	if err != nil {
		return err
	}
	var clash []string
	for _, e := range entries {
		if inWay[e.Path] {
			clash = append(clash, e.Path)
		}
	}
	if len(clash) > 0 {
		return core.E(core.ErrPrecondition, "untracked files would be overwritten: "+strings.Join(clash, ", "), "move or delete them first")
	}
	return nil
}

// treeOf builds the worktree tree with exclude left out, seeded from seed.
func (w *Worktree) treeOf(ctx context.Context, seed core.SHA, exclude []string) (core.SHA, error) {
	idx, cleanup, err := tempIn(w.AdminDir, "snapshot")
	if err != nil {
		return "", err
	}
	defer cleanup()
	if err := w.snapshot(ctx, idx, seed, exclude); err != nil {
		return "", err
	}
	out, err := w.git(ctx, indexEnv(idx), nil, "write-tree")
	if err != nil {
		return "", err
	}
	return core.SHA(strings.TrimSpace(string(out))), nil
}

// snapshot fills idx with seed and then the worktree content, except the excluded
// entries, which keep the seed's entry. It never reads the worktree index or HEAD.
func (w *Worktree) snapshot(ctx context.Context, idx string, seed core.SHA, exclude []string) error {
	env := indexEnv(idx)
	if _, err := w.git(ctx, env, nil, "read-tree", string(seed)); err != nil {
		return err
	}
	ignored, err := w.git(ctx, env, nulJoin(exclude), "check-ignore", "-z", "--stdin")
	if err != nil && !exitIs(err, 1) {
		return err
	}
	drop := map[string]bool{}
	for _, p := range splitNUL(ignored) {
		drop[p] = true
	}
	var keep []string
	for _, p := range exclude {
		if !drop[p] {
			keep = append(keep, p)
		}
	}
	pf := filepath.Join(filepath.Dir(idx), "pathspec")
	if err := writePathspecFile(pf, keep); err != nil {
		return core.Wrap(err, core.ErrInternal, "write pathspec file")
	}
	addCtx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	_, err = w.git(addCtx, env, nil, "add", "-A", "--pathspec-from-file="+pf, "--pathspec-file-nul")
	if strings.Contains(stderrOf(err), "does not have a commit checked out") {
		return core.E(core.ErrInvalid, "a nested git repository has no commit", "remove its .git directory or add it as a submodule")
	}
	return err
}

// indexEnv points git at a temporary index.
func indexEnv(idx string) []string {
	return []string{"GIT_INDEX_FILE=" + idx}
}

// nulJoin encodes paths as NUL-terminated records.
func nulJoin(paths []string) []byte {
	var b []byte
	for _, p := range paths {
		b = append(append(b, p...), 0)
	}
	return b
}
