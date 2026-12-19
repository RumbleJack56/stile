package gitx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"stile/internal/core"
)

// emptyTreeSHA is git's empty tree. Pointing GIT_ATTR_SOURCE at it makes git read no
// attributes, so no filter can be selected by a .gitattributes the agent wrote.
const emptyTreeSHA = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// firstErr returns the first non-nil error.
func firstErr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

// checkArg rejects a caller-supplied commit, ref, branch, dir or path that git could
// read as an option. Every exported entry point that passes one to git checks it.
func checkArg(v string) error {
	if v == "" || strings.HasPrefix(v, "-") {
		return core.E(core.ErrInvalid, fmt.Sprintf("%q is not a valid git argument", v), "")
	}
	return nil
}

// MinGitVersion is the oldest git this package supports (D1).
const MinGitVersion = "2.40"

// defaultDeadline bounds a git call whose context has no deadline.
const defaultDeadline = 2 * time.Minute

// globalArgs are prepended to every git invocation (D3, section 10).
var globalArgs = []string{
	"-c", "core.hooksPath=/dev/null",
	"-c", "core.fsmonitor=false",
	"-c", "core.quotePath=false",
	"-c", "core.autocrlf=false",
	"-c", "core.pager=cat",
}

// strippedEnv are inherited variables that would redirect git or change what
// pathspecs mean. HOME and the global config are kept: identity lives there.
var strippedEnv = map[string]bool{
	"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true,
	"GIT_OBJECT_DIRECTORY": true, "GIT_ALTERNATE_OBJECT_DIRECTORIES": true,
	"GIT_COMMON_DIR": true, "GIT_PREFIX": true, "GIT_NAMESPACE": true,
	"GIT_ATTR_SOURCE": true, "GIT_DIFF_OPTS": true, "GIT_EXTERNAL_DIFF": true,
	"GIT_LITERAL_PATHSPECS": true, "GIT_GLOB_PATHSPECS": true,
	"GIT_NOGLOB_PATHSPECS": true, "GIT_ICASE_PATHSPECS": true,
}

// cmdError is a git process that exited non-zero. It carries the exit code
// and stderr; callers reach it with errors.As through *core.Error.
type cmdError struct {
	exit   int
	stderr []byte
}

func (e *cmdError) Error() string {
	return fmt.Sprintf("exit status %d: %s", e.exit, strings.TrimSpace(string(e.stderr)))
}

// gitEnv starts from the process environment, drops strippedEnv, then adds the
// fixed variables and extra (the caller's).
func gitEnv(extra []string) []string {
	env := make([]string, 0, len(os.Environ())+len(extra)+3)
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if !strippedEnv[key] {
			env = append(env, kv)
		}
	}
	env = append(env, "LC_ALL=C", "GIT_TERMINAL_PROMPT=0", "GIT_OPTIONAL_LOCKS=0")
	return append(env, extra...)
}

// run starts git in dir with globalArgs prepended to args, returns stdout, and
// on failure returns a *core.Error whose Err is a *cmdError.
func run(ctx context.Context, dir string, env []string, stdin []byte, args ...string) ([]byte, error) {
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultDeadline)
		defer cancel()
	}
	full := append(append([]string{}, globalArgs...), args...)
	cmd := exec.CommandContext(ctx, "git", full...)
	// Own process group, so a deadline kills git's children (filters, aliases) too,
	// and WaitDelay stops a child that escaped the group from holding the pipes open.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		return nil
	}
	cmd.WaitDelay = 2 * time.Second
	cmd.Dir = dir
	cmd.Env = gitEnv(env)
	cmd.Stdin = bytes.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, core.Wrap(ctxErr, core.ErrInternal, "git "+subcommand(args)+" stopped")
		}
		code := -1
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		}
		return nil, gitFailure(subcommand(args), &cmdError{exit: code, stderr: stderr.Bytes()})
	}
	return stdout.Bytes(), nil
}

// subcommand returns the first argument that is neither a flag nor the value of -c.
func subcommand(args []string) string {
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "-c":
			i++
		case strings.HasPrefix(args[i], "-"):
		default:
			return args[i]
		}
	}
	return ""
}

// git runs git with args in the main checkout.
func (r *Repo) git(ctx context.Context, args ...string) ([]byte, error) {
	return run(ctx, r.MainDir, nil, nil, args...)
}

// git runs git against the session worktree, passing its recorded admin dir (D13).
func (w *Worktree) git(ctx context.Context, env []string, stdin []byte, args ...string) ([]byte, error) {
	// No attributes from the worktree or any tree, so no clean or smudge filter runs
	// (needs git 2.41: older git ignores GIT_ATTR_SOURCE; see the report).
	env = append([]string{"GIT_ATTR_SOURCE=" + emptyTreeSHA}, env...)
	full := append([]string{"--git-dir=" + w.AdminDir, "--work-tree=" + w.Dir}, args...)
	return run(ctx, w.Dir, env, stdin, full...)
}

// gitFailure maps a failed git call to an internal error. The hint is the first
// line of stderr (at most 200 characters); the full error stays in Err for the log.
func gitFailure(op string, err error) *core.Error {
	return &core.Error{
		Code: core.ErrInternal,
		Msg:  "git " + op + " failed",
		Hint: firstLine(stderrOf(err)),
		Err:  err,
	}
}

// stderrOf returns the stderr of a failed git call, or "".
func stderrOf(err error) string {
	var ce *cmdError
	if errors.As(err, &ce) {
		return string(ce.stderr)
	}
	return ""
}

// exitIs reports whether err is a git failure with the given exit code.
func exitIs(err error, code int) bool {
	var ce *cmdError
	return errors.As(err, &ce) && ce.exit == code
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(s), "\n")
	if r := []rune(line); len(r) > 200 {
		return string(r[:200])
	}
	return line
}

var gitVersionCheck struct {
	once sync.Once
	err  error
}

// checkGitVersion runs `git --version` once per process.
func checkGitVersion() error {
	gitVersionCheck.once.Do(func() {
		const hint = "install git 2.40 or newer (stile doctor)"
		out, err := run(context.Background(), "", nil, nil, "--version")
		if err != nil {
			gitVersionCheck.err = core.E(core.ErrUnavailable, "git is not installed or cannot run", hint)
			return
		}
		fields := strings.Fields(string(out))
		if len(fields) < 3 {
			gitVersionCheck.err = core.E(core.ErrUnavailable, "cannot read the git version", hint)
			return
		}
		if !versionAtLeast(fields[2], MinGitVersion) {
			gitVersionCheck.err = core.E(core.ErrUnavailable, "git "+fields[2]+" is older than "+MinGitVersion, hint)
		}
	})
	return gitVersionCheck.err
}

// versionAtLeast compares the major and minor numbers of v and min.
func versionAtLeast(v, want string) bool {
	vMajor, vMinor, ok := majorMinor(v)
	if !ok {
		return false
	}
	mMajor, mMinor, _ := majorMinor(want)
	return vMajor > mMajor || (vMajor == mMajor && vMinor >= mMinor)
}

func majorMinor(v string) (int, int, bool) {
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 {
		return 0, 0, false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	return major, minor, err1 == nil && err2 == nil
}
