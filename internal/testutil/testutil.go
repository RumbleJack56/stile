package testutil

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// hardening are the global flags every Stile git call carries (D3, section 10).
var hardening = []string{
	"-c", "core.hooksPath=/dev/null",
	"-c", "core.fsmonitor=false",
	"-c", "core.quotePath=false",
	"-c", "core.autocrlf=false",
	"-c", "core.pager=cat",
}

// RepoRoot returns the Stile repository root: the nearest ancestor of the
// working directory whose go.mod declares module stile. Tests run in their
// package directory, which lies inside the repository.
func RepoRoot() string {
	dir, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	for {
		if data, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil && declaresStile(data) {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			panic("testutil: no go.mod declaring module stile above the working directory")
		}
		dir = parent
	}
}

func declaresStile(gomod []byte) bool {
	for _, line := range strings.Split(string(gomod), "\n") {
		if f := strings.Fields(line); len(f) >= 2 && f[0] == "module" && f[1] == "stile" {
			return true
		}
	}
	return false
}

// GitEnv returns the environment for every git subprocess started by tests.
// Only these variables are passed, so no inherited GIT_* variable or user
// configuration can reach a test. /dev/null and /nonexistent hold no config.
func GitEnv() []string {
	return []string{
		"PATH=" + os.Getenv("PATH"),
		"HOME=/nonexistent",
		"XDG_CONFIG_HOME=/nonexistent",
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_SYSTEM=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"LC_ALL=C",
		"GIT_TERMINAL_PROMPT=0",
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_AUTHOR_NAME=Stile Test",
		"GIT_AUTHOR_EMAIL=test@example.com",
		"GIT_COMMITTER_NAME=Stile Test",
		"GIT_COMMITTER_EMAIL=test@example.com",
	}
}

// Git runs git in dir with the hardening flags and GitEnv, fails the test on
// a non-zero exit, and returns trimmed stdout.
func Git(t testing.TB, dir string, args ...string) string {
	t.Helper()
	return runGit(t, dir, nil, args...)
}

// NewRepoFromFI creates a repository in t.TempDir() from the fast-import
// recipe at testdata/<recipe>, checks out main, and returns its directory.
func NewRepoFromFI(t testing.TB, recipe string) string {
	t.Helper()
	stream, err := os.ReadFile(filepath.Join(RepoRoot(), "testdata", recipe))
	if err != nil {
		t.Fatalf("read recipe %s: %v", recipe, err)
	}
	dir := t.TempDir()
	Git(t, dir, "init", "-b", "main")
	runGit(t, dir, stream, "fast-import", "--date-format=raw")
	Git(t, dir, "reset", "--hard")
	return dir
}

func runGit(t testing.TB, dir string, stdin []byte, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append(append([]string{}, hardening...), args...)...)
	cmd.Dir = dir
	cmd.Env = GitEnv()
	cmd.Stdin = bytes.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, stderr.String())
	}
	return strings.TrimSpace(stdout.String())
}
