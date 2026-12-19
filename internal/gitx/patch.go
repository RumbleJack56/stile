package gitx

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"stile/internal/core"
)

// dfFlags is the shared flag set of every -z listing (DF, section 03).
func dfFlags(extra ...string) []string {
	return append([]string{"-r", "-M", "-z", "--no-abbrev", "--no-color", "--no-ext-diff", "--no-textconv", "--ignore-submodules=none"}, extra...)
}

// diffArgs returns a diff-tree invocation for two commits.
func diffArgs(from, to core.SHA, flags ...string) []string {
	return append(append([]string{"diff-tree"}, flags...), string(from), string(to))
}

// derive runs a diff command in a neutral directory, so the main checkout's
// working or staged .gitattributes cannot change the result. Attributes come
// only from <to> (GIT_ATTR_SOURCE, section 03).
func (r *Repo) derive(ctx context.Context, to core.SHA, args ...string) ([]byte, error) {
	neutral := filepath.Join(r.CommonDir, "stile-neutral")
	if err := os.MkdirAll(neutral, 0o700); err != nil {
		return nil, core.Wrap(err, core.ErrInternal, "prepare neutral directory")
	}
	full := append([]string{"-c", "core.attributesFile=/dev/null", "--git-dir=" + r.CommonDir, "--work-tree=" + neutral}, args...)
	env := []string{
		"GIT_INDEX_FILE=" + filepath.Join(neutral, "no-index"),
		"GIT_ATTR_NOSYSTEM=1",
		"GIT_ATTR_SOURCE=" + string(to),
	}
	return run(ctx, neutral, env, nil, full...)
}

// RawDiff returns the raw entries from from to to.
func (r *Repo) RawDiff(ctx context.Context, from, to core.SHA) ([]core.RawEntry, error) {
	if err := firstErr(checkArg(string(from)), checkArg(string(to))); err != nil {
		return nil, err
	}
	out, err := r.derive(ctx, to, diffArgs(from, to, dfFlags("--raw")...)...)
	if err != nil {
		return nil, err
	}
	return parseRaw(out)
}

// Patch returns the -U0 patch and the raw entries from from to to. Each raw
// entry's Binary flag comes from numstat; a pure rename is never binary.
func (r *Repo) Patch(ctx context.Context, from, to core.SHA) ([]byte, []core.RawEntry, error) {
	if err := firstErr(checkArg(string(from)), checkArg(string(to))); err != nil {
		return nil, nil, err
	}
	raw, err := r.RawDiff(ctx, from, to)
	if err != nil {
		return nil, nil, err
	}
	numstat, err := r.derive(ctx, to, diffArgs(from, to, dfFlags("--numstat")...)...)
	if err != nil {
		return nil, nil, err
	}
	binary, err := parseBinaryPaths(numstat)
	if err != nil {
		return nil, nil, err
	}
	patch, err := r.derive(ctx, to, diffArgs(from, to,
		"-p", "-r", "-M", "-U0", "--no-color", "--no-ext-diff", "--no-textconv",
		"--ignore-submodules=none", "--diff-algorithm=histogram", "--indent-heuristic",
		"--src-prefix=a/", "--dst-prefix=b/")...)
	if err != nil {
		return nil, nil, err
	}
	for i := range raw {
		e := &raw[i]
		e.Binary = binary[e.Path] && !(e.Status[0] == 'R' && e.OldOID == e.NewOID)
	}
	return patch, raw, nil
}

// ChangedFiles returns the sorted paths changed from from to to. Both names of
// a rename are returned, because --no-renames is used.
func (r *Repo) ChangedFiles(ctx context.Context, from, to core.SHA) ([]string, error) {
	if err := firstErr(checkArg(string(from)), checkArg(string(to))); err != nil {
		return nil, err
	}
	out, err := r.derive(ctx, to, diffArgs(from, to, "-r", "--name-only", "-z", "--no-renames")...)
	if err != nil {
		return nil, err
	}
	files := splitNUL(out)
	sort.Strings(files)
	return files, nil
}

// parseRaw reads `--raw -z` output: a ":" header, then the path, or the old and
// new paths for R and C entries.
func parseRaw(z []byte) ([]core.RawEntry, error) {
	toks := splitNUL(z)
	var out []core.RawEntry
	for i := 0; i < len(toks); {
		hdr := toks[i]
		fields := strings.Fields(strings.TrimPrefix(hdr, ":"))
		if !strings.HasPrefix(hdr, ":") || len(fields) != 5 {
			return nil, core.E(core.ErrInternal, "unparseable diff output", "")
		}
		e := core.RawEntry{
			OldMode: fields[0],
			NewMode: fields[1],
			OldOID:  core.SHA(fields[2]),
			NewOID:  core.SHA(fields[3]),
			Status:  fields[4],
		}
		i++
		if i >= len(toks) {
			return nil, core.E(core.ErrInternal, "unparseable diff output", "")
		}
		if e.Status[0] == 'R' || e.Status[0] == 'C' {
			if i+1 >= len(toks) {
				return nil, core.E(core.ErrInternal, "unparseable diff output", "")
			}
			e.OldPath, e.Path = toks[i], toks[i+1]
			i += 2
		} else {
			e.Path = toks[i]
			i++
		}
		out = append(out, e)
	}
	return out, nil
}

// parseBinaryPaths reads `--numstat -z`. A record is add TAB del TAB path, or
// for a rename add TAB del TAB followed by the old and new paths as two tokens.
// Binary files show "-" for both counts. The result is keyed by the new path.
func parseBinaryPaths(z []byte) (map[string]bool, error) {
	toks := splitNUL(z)
	binary := map[string]bool{}
	for i := 0; i < len(toks); {
		add, rest, ok1 := strings.Cut(toks[i], "\t")
		del, path, ok2 := strings.Cut(rest, "\t")
		if !ok1 || !ok2 {
			return nil, core.E(core.ErrInternal, "unparseable numstat output", "")
		}
		isBinary := add == "-" && del == "-"
		i++
		if path == "" {
			if i+1 >= len(toks) {
				return nil, core.E(core.ErrInternal, "unparseable numstat output", "")
			}
			path = toks[i+1]
			i += 2
		}
		binary[path] = isBinary
	}
	return binary, nil
}
