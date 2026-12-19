# Stile handoff

Read this first. It covers what Stile is, where the code stands, and how the owner wants to work.

## What Stile is
A local review gate between a coding agent (Claude Code) and your repo. The agent works in an isolated git worktree on a shadow branch. Stile turns each subtask commit into small, explained hunks that you step through in a browser, review GitHub-style, and send back to the agent. The real branch changes only on Apply.

- Reference: `Stile-PRD.md` (the only spec). The owner called the old 11k-line Design Spec bloated; it is deleted.
- The PRD is a destination, not a task list. Never implement a whole section at once.

## Current state (as of commit 4a9581c, plus uncommitted `stile open`)
Layout: `cmd/stile/main.go` (24 lines) only builds a `cli.CLI` (name, description, default command, list of `cli.Command{Name, Summary, Run}`) and calls `app.Run(os.Args[1:])`. `internal/cli` is that object: it dispatches, owns `help`/`-h`/`--help` (built in, listed last in usage), and prints the unknown-command error with exit 2. No real argument parsing exists yet; commands ignore their args. `internal/commands` has one file per command (`Init`, `Open`, `Serve`, `MCP`, `Doctor`; they print, return an exit code, and call the logic packages). The logic packages are `daemon`, `gitdeps` (every call to the `git` binary: `DetectVersion`, `FindRepoRoot`, `CurrentBranch`, `LoadOrCreateProjectID`), `config` (writes `stile.toml`) `browser` (`xdg-open` / `open`), `mcp` (the server and the `.mcp.json` installer) and `skills` (embeds `stile-protocol`, installs it into the repo). `main.go` never shells out or touches files; new commands go in `internal/commands` and get one line in `main.go`, new git calls go in `internal/gitdeps`. No comments in the code, by request. No tests, by request.

| Command | Status |
|---|---|
| `stile help`, `-h`, `--help` | Works. Help is generated from the command table. |
| `stile doctor` | Works. Checks git is 2.38+ and whether you are in a repo. Exit 1 on failure. |
| `stile init` | Works. Runs doctor first and stops if it fails. Then starts the daemon (only if not running), writes a minimal `stile.toml` (name, base_branch), installs the `stile-protocol` skill into the repo's `.claude/skills/` if missing (left alone if the directory exists, even if edited), and writes a project `.mcp.json` with a `stile` server (`stile mcp`), merging into an existing file and never touching an existing `stile` entry or invalid JSON. Steps are not atomic: if skills fail after config was written, rerun `init`; every step is idempotent. |
| `stile serve` | Works. Runs the daemon in the foreground. Added because `init` needs an entry point to spawn. |
| `stile` (bare) | Same as `stile open`. |
| `stile open` | Works. Needs a git repo. Loads or creates the project id (`git config --local stile.projectId`, 16 hex chars), starts the daemon if needed, registers the project, prints the URL and opens it with `xdg-open` (Linux) or `open` (macOS). If no browser can be launched it still prints the URL and exits 0. |
| `stile mcp` | Works. Stdio MCP server (official go-sdk) with one tool, `get_status`: resolves the repo from the current directory, reads the project id from git config (read-only, never creates one), asks the daemon, returns `{"project": <name>}`. Failures are tool errors that say to run `stile open`: no id, daemon down, project not registered, not in a git repo. Stdout is protocol only; nothing else may print there. It does not start the daemon. |

### Daemon (`internal/daemon`)
- `server.go`: `Serve()` listens on `127.0.0.1:0`, serves `GET /health` (body `stile\n`), writes pid and port to `daemon.json`, shuts down on SIGINT or SIGTERM and removes the file.
- `client.go`: `EnsureRunning()` reuses a healthy daemon or spawns `stile serve` detached (Setsid, output to `daemon.log`). "Running" means the `/health` reply matches, not that the file exists. This survives stale files and another program on the recorded port.
- `state.go`: `state` struct owns the daemon.json lifecycle with `read()`, `write()`, `remove()` and holds `Info` (pid, port) as a field. `Info` is exported because `internal/commands` prints `info.Addr()` and `info.PID`.
- `projects.go`: disk-backed `projectStore` of `Project{ID, Name, Path}`, one file per project at `$XDG_DATA_HOME/stile/projects/<id>/project.json` (default `~/.local/share/stile/...`; dirs 0700, file 0600). This is the PRD §7.1 project directory; sessions, `session.json` and worktrees go in the same `<id>/` directory. There is no in-memory copy: disk is the single source of truth, so projects survive daemon restarts and `get_status` works after one without `stile open` (a project must have been opened once). `POST /projects` upserts (204). It requires `Content-Type: application/json` (415 otherwise, so a web page cannot POST to the daemon with a simple cross-origin request), rejects a missing name (400) and rejects ids that do not match `^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$` (400 with the rule in the body). The id is a directory name, so that check is a path-traversal guard and must stay. `GET /p/{id}` serves a plain `html/template` page and `GET /projects/{id}` the project as JSON; both give 404 for an unknown or invalid id and 500 for a corrupt `project.json` (the next `stile open` rewrites it). Name is the repo folder name; `stile.toml` is not read. A moved repo keeps its id and gets its path updated on the next `open`, silently (the PRD wants a confirmation, not built). `Info.Register` (prints the daemon's reason on rejection), `Info.Project`, `Info.ProjectURL` and `daemon.Find()` (finds a running daemon without starting one; `ErrNotRunning`, `ErrProjectNotFound`) are the client side, in `client.go`. `created_at` from the PRD is not stored because nothing reads it.
- Version skew: a daemon started by an older binary keeps running after a rebuild. One from before `GET /projects/{id}` makes `get_status` wrongly say to run `stile open`, and an older one also does not persist projects. Fix: kill it (pid in `daemon.json`) and run any command that starts the daemon. Nothing detects a stale daemon automatically; a version in `/health` would, if that ever becomes annoying.
- State dir: `$XDG_STATE_HOME/stile`, else `~/.local/state/stile`. Files: `daemon.json`, `daemon.log`. Data dir: `$XDG_DATA_HOME/stile`, else `~/.local/share/stile` (see `projects.go` above). One `stileDir(envName, homeRelative)` helper in `state.go` resolves both.
- Accepted known issue: two `init` runs at the same instant can start two daemons (no lock, no exclusive create). The owner said the fix is not needed. Do not add it unless asked.

### Files that exist
`cmd/stile/main.go`, `internal/cli/cli.go`, `internal/commands/{init,open,serve,mcp,doctor}.go`, `internal/mcp/{server,config}.go`, `internal/daemon/{server,client,state,projects}.go`, `internal/gitdeps/git.go`, `internal/config/config.go`, `internal/browser/browser.go`, `internal/skills/{skills.go,stile-protocol/SKILL.md}`, `Stile-PRD.md`, `TODO.md`, `Makefile` (`make build` gives `bin/stile`; `make install` also copies it to `~/.local/bin/stile`, which `.mcp.json` needs because it runs the bare command `stile` from `PATH`), `go.mod` (module `stile`, go 1.26.0, no dependencies), `.gitignore`, and the skill `improve-codebase-architecture` under `.agents/skills/` (linked from `.claude/skills/`).

### History
Everything before commit 2d4e10f was thrown away on purpose (about 28k lines built layer by layer with nothing runnable). The old state is the git tag `pre-reset`. Do not restore anything from it unless asked.
Leftover: 10 stale git worktree registrations and 10 `worktree-agent-*` branches from the old setup (folders are gone, git marks them prunable). The owner has not asked to clean them up.

## Product decisions made
- **No objective or goal.** A session has only a **title**. The user describes the work to the agent directly in Claude Code. Drop `objective`, `objective_clause`, the "cites an objective clause" validation and the traceability check from the PRD. If `stile new` exists it takes a title only: `stile new "login rate limiting"`.
- **MCP:** use the official `modelcontextprotocol/go-sdk` (owner chose it over mark3labs/mcp-go and hand-writing; PRD R4.3 wants structured JSON). `stile init` registers it for Claude Code through a project `.mcp.json`; Claude Code asks the user to approve it once. A `--user` flag (`claude mcp add -s user stile -- stile mcp`) was suggested for later, not built.
- **CLI surface:** `stile` (bare), `init`, `open`, `mcp`, `help`, `doctor`, plus `serve` (daemon entry point).
- **`stile init` does:** doctor first; start the daemon if not running; create a raw `stile.toml`; add skills if missing.

## Next steps (also in TODO.md; keep it to 3-4 steps, no more)
1. **`stile mcp`.** Stdio MCP server with one tool, `get_status`, which asks the daemon and returns the project name.
2. **`stile new "<title>"`.** Shadow branch `stile/<session>` plus a worktree under `~/.local/share/stile/projects/<project-id>/worktrees/<session>/`, a `session.json` (title, base_commit), sessions listed on the project page. Title only, no tier. Git calls in `internal/gitdeps`.
3. **Hunks from a commit.** Derive hunks from the newest commit on a session branch (group within 8 lines, split over 40, flag oversized) and show them on `/p/<id>/s/<session>`. Grouping in a new `internal/ledger`. No annotations yet.

## How to work with this owner (the most important part)
The owner nearly cancelled over the old approach. These rules came from that and are binding.

1. **Thin vertical slices.** Every change leaves the project in a state where `make build && ./bin/stile <something>` does something real. Never implement a whole spec section, layer, or milestone up front. Stub what the slice does not need.
2. **Slice loop.** Propose the next stage in 2-3 lines (what it does, how the owner will see it work, any decisions with a recommendation). Wait for a yes. Build only that. Run it and show real output. Then commit when asked.
3. **Show diffs in plain terms.** After each change, give a short "why" per change and the alternative rejected where there was one. This is the manual version of Stile's own review loop.
4. **No tests.** Do not write test files, mutation tests, audits or hardening rounds. The gate is `gofmt -l`, `go vet ./...`, `make build`, and actually running the binary.
5. **No subagent fleets.** Work inline. Only spawn a subagent when the owner explicitly asks (they asked once for a haiku at medium effort to research Go argument parsers). Give a subagent a verbose, specific, read-only brief, and make the decision yourself.
6. **No comments in the code.** The owner asked for all comments removed. Names carry the meaning. Do not add comments.
7. **Lean and consistent.** Every design decision needs a real reason; if there is none, change it. One mechanism per job. No wrapper functions that only forward or join paths. No packages, interfaces, or config knobs that a running slice does not use. Splitting files later is free in one Go package, so do not pre-split. `cmd/stile/main.go` only wires commands into the `cli.CLI` object. Real logic goes in `internal/<name>/` when a step creates it.
8. **Clear Go style.** Descriptive variable names (`installedGit`, `repoRoot`, `gitRequirement`). Struct methods over loose helper functions (`state.read()`, `write()`, `remove()`). Commands are exported `func X(args []string) int` in `internal/commands`, returning an exit code; only `main` calls `os.Exit`. Short receiver names (`s *state`) are fine.
9. **Verify with throwaway repos.** Test in temp repos under the session scratchpad, never in this project, so no stray `stile.toml` appears. Point both `XDG_STATE_HOME` and `XDG_DATA_HOME` at scratch folders so the real `~/.local/state/stile` and `~/.local/share/stile` are untouched (the data dir now holds real project files). Stop only the daemons you started, by pid or `pkill -f "bin/stile serve"` after checking none ran before. Test failure paths (old git via a fake `git` script on PATH, no git via `PATH=/nonexistent`, outside a repo, stale files, `kill -9`).
10. **Commits.** Only commit when asked. Never add a Co-Authored-By trailer or any attribution line (standing owner rule, in memory). Stage explicit paths or `git add -u`; keep `.agents/` and `.claude/` deliberate. Use plain descriptive messages. Never push unprompted.
11. **Do not read the old spec material.** Use `Stile-PRD.md` only.
12. **Be honest about results.** Report failures, half-finished work, and edge cases found (for example the concurrent-`init` race). Do not claim something works until it has been run.
13. **Do not over-ask.** Make small reversible calls yourself and state them. Ask only for decisions that change what gets built, and give a recommendation.
14. **If a file changes under you** (the owner edits too), re-read it, treat it as current, and do not fight it. Say what you saw.

## Gotchas worth remembering
- `stile init` calls `commands.Doctor(nil)` first and passes its exit code on; doctor reporting "not in a git repo" as `info` (exit 0) is deliberate, `init` then checks the repo itself.
- `os.Executable()` is what `spawn()` re-runs as `serve`, so the daemon needs the built binary, not `go run`.
- The state dir is created `0700`, since the PRD plans a token and socket there later.
- The PRD has more than is built: sessions, worktrees, the ledger, steps, the review loop, staleness, apply, and the web UI. None exists. Build only what the next step needs.

## Memory
The owner's feedback is also saved in `~/.claude/projects/-home-rumblejack-main-code-stile/memory/` (thin vertical slices, no tests, no co-author trailers, title-only sessions). Keep it in step with this file.
