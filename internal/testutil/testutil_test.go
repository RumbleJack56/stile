package testutil

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewRepoFromFIDeterministic(t *testing.T) {
	first := NewRepoFromFI(t, "repos/go-basic.fi")
	second := NewRepoFromFI(t, "repos/go-basic.fi")

	if a, b := Git(t, first, "rev-parse", "HEAD"), Git(t, second, "rev-parse", "HEAD"); a != b {
		t.Fatalf("HEAD differs between builds: %s != %s", a, b)
	}
	files := strings.Split(Git(t, first, "ls-files"), "\n")
	want := []string{"go.mod", "main.go", "util.go"}
	if strings.Join(files, ",") != strings.Join(want, ",") {
		t.Fatalf("ls-files = %v, want %v", files, want)
	}
}

func TestFixtureIsPinned(t *testing.T) {
	dir := NewRepoFromFI(t, "repos/go-basic.fi")

	const wantIdent = "Stile Test|test@example.com|1700000000|Stile Test|test@example.com|1700000000"
	if got := Git(t, dir, "log", "-1", "--format=%an|%ae|%at|%cn|%ce|%ct"); got != wantIdent {
		t.Fatalf("commit identity and dates = %q, want %q", got, wantIdent)
	}
	if got := Git(t, dir, "status", "--porcelain"); got != "" {
		t.Fatalf("work tree is not checked out:\n%s", got)
	}
	for _, name := range []string{"go.mod", "main.go", "util.go"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Error(err)
		}
	}
}

func TestGitHardeningFlags(t *testing.T) {
	dir := NewRepoFromFI(t, "repos/go-basic.fi")
	for key, want := range map[string]string{
		"core.autocrlf":  "false",
		"core.fsmonitor": "false",
		"core.hookspath": "/dev/null",
		"core.pager":     "cat",
		"core.quotepath": "false",
	} {
		if got := Git(t, dir, "config", "--get", key); got != want {
			t.Errorf("%s = %q, want %q", key, got, want)
		}
	}
}

func TestGitIgnoresUserHooks(t *testing.T) {
	dir := NewRepoFromFI(t, "repos/go-basic.fi")
	sentinel := filepath.Join(t.TempDir(), "hook-ran")
	for _, name := range []string{"pre-commit", "post-commit"} {
		hook := "#!/bin/sh\n: > \"" + sentinel + "\"\n"
		path := filepath.Join(dir, ".git", "hooks", name)
		if err := os.WriteFile(path, []byte(hook), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "change.txt"), []byte("change\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	Git(t, dir, "add", "change.txt")
	Git(t, dir, "commit", "-m", "change")

	if _, err := os.Stat(sentinel); err == nil {
		t.Fatal("a user hook ran during Git commit")
	}
}

func TestGitEnvIsolatedFromUserConfig(t *testing.T) {
	realHome := os.Getenv("HOME")
	for _, kv := range GitEnv() {
		if kv == "HOME="+realHome {
			t.Fatalf("GitEnv passes the real HOME %q", realHome)
		}
	}

	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, ".gitconfig"), []byte("[user]\n\tname = Leaky\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	dir := NewRepoFromFI(t, "repos/go-basic.fi")

	// `git config user.name` exits 1 when the key is unset, and Git fails the
	// test on a non-zero exit, so the whole config list is inspected instead.
	if out := Git(t, dir, "config", "--list"); strings.Contains(out, "Leaky") {
		t.Fatalf("user config leaked into git:\n%s", out)
	}
}
