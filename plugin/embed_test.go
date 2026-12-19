package plugin

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"testing/fstest"
)

const (
	skillFile = "skills/stile-protocol/SKILL.md"
	agentFile = "agents/implementer.md"
)

var versionPattern = regexp.MustCompile(`^[0-9a-f]{12}$`)

// embeddedCopy returns an in-memory copy of the embedded plugin files.
func embeddedCopy(t *testing.T) fstest.MapFS {
	t.Helper()
	m := fstest.MapFS{}
	err := fs.WalkDir(files, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(files, p)
		if err != nil {
			return err
		}
		m[p] = &fstest.MapFile{Data: data}
		return nil
	})
	if err != nil {
		t.Fatalf("copy embedded files: %v", err)
	}
	return m
}

// digestOf hashes an in-memory file set, failing the test on error.
func digestOf(t *testing.T, m fstest.MapFS) string {
	t.Helper()
	v, err := digest(m)
	if err != nil {
		t.Fatalf("digest: %v", err)
	}
	return v
}

// flipFirstByte returns m with one byte of path changed.
func flipFirstByte(t *testing.T, m fstest.MapFS, path string) fstest.MapFS {
	t.Helper()
	data := append([]byte(nil), m[path].Data...)
	data[0] ^= 0xff
	out := fstest.MapFS{}
	for k, v := range m {
		out[k] = v
	}
	out[path] = &fstest.MapFile{Data: data}
	return out
}

func materialize(t *testing.T, root string) string {
	t.Helper()
	dir, err := Materialize(root)
	if err != nil {
		t.Fatalf("Materialize: %v", err)
	}
	return dir
}

// treeListing returns the sorted relative paths under dir, one per line.
func treeListing(t *testing.T, dir string) string {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		paths = append(paths, rel)
		return nil
	})
	if err != nil {
		t.Fatalf("list %s: %v", dir, err)
	}
	return strings.Join(paths, "\n")
}

func TestSkillVersionStable(t *testing.T) {
	first := filepath.Base(materialize(t, t.TempDir()))
	second := filepath.Base(materialize(t, t.TempDir()))
	if first != second {
		t.Fatalf("skill version changed between calls: %q then %q", first, second)
	}
	if !versionPattern.MatchString(first) {
		t.Fatalf("skill version = %q, want 12 lowercase hex characters", first)
	}
}

func TestSkillVersionChangesOnEdit(t *testing.T) {
	want := filepath.Base(materialize(t, t.TempDir()))

	m := embeddedCopy(t)
	if got := digestOf(t, m); got != want {
		t.Fatalf("digest of an untouched MapFS copy of the embedded files = %q, want embedded version %q", got, want)
	}
	if edited := digestOf(t, flipFirstByte(t, m, skillFile)); edited == want {
		t.Fatalf("one-byte edit to %s left version %q unchanged", skillFile, want)
	}
}

func TestSkillVersionChangesOnOtherFileEdit(t *testing.T) {
	m := embeddedCopy(t)
	want := digestOf(t, m)
	if edited := digestOf(t, flipFirstByte(t, m, agentFile)); edited == want {
		t.Fatalf("one-byte edit to %s left version %q unchanged", agentFile, want)
	}
}

func TestSkillVersionDependsOnPath(t *testing.T) {
	a := digestOf(t, fstest.MapFS{"a.txt": {Data: []byte("same")}})
	b := digestOf(t, fstest.MapFS{"b.txt": {Data: []byte("same")}})
	if a == b {
		t.Fatalf("same bytes under a different path hash to the same version %q", a)
	}
}

func TestSkillVersionDependsOnFileBoundaries(t *testing.T) {
	before := digestOf(t, fstest.MapFS{
		"a": {Data: []byte("abc")},
		"b": {Data: []byte("def")},
	})
	after := digestOf(t, fstest.MapFS{
		"a": {Data: []byte("abcd")},
		"b": {Data: []byte("ef")},
	})
	if before == after {
		t.Fatalf("moving a byte between adjacent files keeps version %q", before)
	}

	// The content repeats the separator bytes, so without the length prefix
	// some splits of it would share a hash input. Every split must differ.
	z := []byte("b\x000\x00b\x00\x00")
	seen := map[string]int{}
	for k := 0; k <= len(z); k++ {
		v := digestOf(t, fstest.MapFS{
			"a": {Data: z[:k]},
			"b": {Data: z[k:]},
		})
		if j, dup := seen[v]; dup {
			t.Fatalf("splits %d and %d of the same bytes hash to the same version %q", j, k, v)
		}
		seen[v] = k
	}
}

func TestMaterializeIdempotent(t *testing.T) {
	root := t.TempDir()
	dir := materialize(t, root)
	target := filepath.Join(dir, filepath.FromSlash(skillFile))
	before, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat materialized file: %v", err)
	}

	again := materialize(t, root)
	if again != dir {
		t.Fatalf("second Materialize returned %q, want %q", again, dir)
	}
	after, err := os.Stat(target)
	if err != nil {
		t.Fatalf("stat materialized file after second call: %v", err)
	}
	if !os.SameFile(before, after) || !before.ModTime().Equal(after.ModTime()) {
		t.Fatalf("second Materialize rewrote %s", skillFile)
	}
}

func TestMaterializeRepairsTamperedFile(t *testing.T) {
	root := t.TempDir()
	dir := materialize(t, root)
	target := filepath.Join(dir, filepath.FromSlash(skillFile))
	if err := os.Truncate(target, 0); err != nil {
		t.Fatalf("truncate: %v", err)
	}

	again := materialize(t, root)
	if again != dir {
		t.Fatalf("Materialize after tamper returned %q, want %q", again, dir)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read repaired file: %v", err)
	}
	want, err := fs.ReadFile(files, skillFile)
	if err != nil {
		t.Fatalf("read embedded file: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("repaired %s has %d bytes, want %d", skillFile, len(got), len(want))
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read root: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("root holds %d entries after repair, want only the version dir", len(entries))
	}
}

func TestMaterializeReplacesSymlink(t *testing.T) {
	root := t.TempDir()
	dir := materialize(t, root)
	if err := os.RemoveAll(dir); err != nil {
		t.Fatalf("remove version dir: %v", err)
	}

	// The target holds a complete plugin tree that hashes to the version, so a
	// regression that follows the symlink would judge it intact and keep the link.
	// The sentinel sits beside the target: a file inside it would change its hash.
	parent := t.TempDir()
	target := filepath.Join(parent, "copy")
	if err := os.Mkdir(target, 0755); err != nil {
		t.Fatalf("create symlink target: %v", err)
	}
	if err := writeTree(target); err != nil {
		t.Fatalf("populate symlink target: %v", err)
	}
	sentinel := filepath.Join(parent, "sentinel")
	if err := os.WriteFile(sentinel, []byte("keep"), 0644); err != nil {
		t.Fatalf("write sentinel: %v", err)
	}
	listing := treeListing(t, target)
	if err := os.Symlink(target, dir); err != nil {
		t.Fatalf("create symlink: %v", err)
	}

	again := materialize(t, root)
	if again != dir {
		t.Fatalf("Materialize returned %q, want %q", again, dir)
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		t.Fatalf("lstat version dir: %v", err)
	}
	if !fi.IsDir() {
		t.Fatalf("%s is not a real directory after Materialize (mode %v)", dir, fi.Mode())
	}
	if _, err := fs.Stat(os.DirFS(dir), filepath.ToSlash(skillFile)); err != nil {
		t.Fatalf("plugin files missing in replaced dir: %v", err)
	}

	got, err := os.ReadFile(sentinel)
	if err != nil {
		t.Fatalf("symlink target lost its sentinel: %v", err)
	}
	if string(got) != "keep" {
		t.Fatalf("sentinel = %q, want %q", got, "keep")
	}
	if after := treeListing(t, target); after != listing {
		t.Fatalf("symlink target tree changed:\nbefore:\n%s\nafter:\n%s", listing, after)
	}
}

func TestMaterializeModes(t *testing.T) {
	// The umask is process-wide, so this test must not run in parallel.
	old := syscall.Umask(0o077)
	defer syscall.Umask(old)

	dir := materialize(t, t.TempDir())
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		want := fs.FileMode(0644)
		if d.IsDir() {
			want = 0755
		}
		if got := fi.Mode().Perm(); got != want {
			t.Errorf("%s has mode %o, want %o", p, got, want)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk materialized dir: %v", err)
	}
}
