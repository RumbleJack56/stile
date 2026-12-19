# Stile handoff

Read this first. It covers what Stile is, where the code stands, and how the owner wants to work.

## What Stile is
A local review gate between a coding agent (Claude Code) and your repo. The agent works in an isolated git worktree on a shadow branch. Stile turns each subtask commit into small, explained hunks that you step through in a browser, review GitHub-style, and send back to the agent. The real branch changes only on Apply.

- Reference: `Stile-PRD.md` (the only spec). The owner called the old 11k-line Design Spec bloated; it is deleted.
- The PRD is a destination, not a task list. Never implement a whole section at once.

## Current state (as of commit 33459d8, plus an uncommitted TODO.md edit)
Code lives in `cmd/stile/main.go` (one file, about 215 lines) and `internal/daemon/` (3 files, about 210 lines). No comments in the code, by request. No tests, by request.

| Command | Status |
|---|---|
| `stile help`, `-h`, `--help` | Works. Help is generated from the command table. |
| `stile doctor` | Works. Checks git is 2.38+ and whether you are in a repo. Exit 1 on failure. |
| `stile init` | Works. Runs doctor first and stops if it fails. Then starts the daemon (only if not running), writes a minimal `stile.toml` (name, base_branch), and prints a "skills not implemented yet" stub. |
| `stile serve` | Works. Runs the daemon in the foreground. Added because `init` needs an entry point to spawn. |
| `stile` (bare) | Same as `stile open`. |
| `stile open`, `stile mcp` | Stubs. Print "not implemented yet", exit 1. |

### Daemon (`internal/daemon`)
- `server.go`: `Serve()` listens on `127.0.0.1:0`, serves `GET /health` (body `stile\n`), writes pid and port to `daemon.json`, shuts down on SIGINT or SIGTERM and removes the file.
- `client.go`: `EnsureRunning()` reuses a healthy daemon or spawns `stile serve` detached (Setsid, output to `daemon.log`). "Running" means the `/health` reply matches, not that the file exists. This survives stale files and another program on the recorded port.
- `state.go`: `state` struct owns the daemon.json lifecycle with `read()`, `write()`, `remove()` and holds `Info` (pid, port) as a field. `Info` is exported because `cmd/stile` prints `info.Addr()` and `info.PID`.
- State dir: `$XDG_STATE_HOME/stile`, else `~/.local/state/stile`. Files: `daemon.json`, `daemon.log`.
- Accepted known issue: two `init` runs at the same instant can start two daemons (no lock, no exclusive create). The owner said the fix is not needed. Do not add it unless asked.

### Files that exist
`cmd/stile/main.go`, `internal/daemon/{server,client,state}.go`, `Stile-PRD.md`, `TODO.md`, `Makefile` (one target: `make build` gives `bin/stile`), `go.mod` (module `stile`, go 1.26.0, no dependencies), `.gitignore`, and the skill `improve-codebase-architecture` under `.agents/skills/` (linked from `.claude/skills/`).

### History
Everything before commit 2d4e10f was thrown away on purpose (about 28k lines built layer by layer with nothing runnable). The old state is the git tag `pre-reset`. Do not restore anything from it unless asked.
Leftover: 10 stale git worktree registrations and 10 `worktree-agent-*` branches from the old setup (folders are gone, git marks them prunable). The owner has not asked to clean them up.

## Product decisions made
- **No objective or goal.** A session has only a **title**. The user describes the work to the agent directly in Claude Code. Drop `objective`, `objective_clause`, the "cites an objective clause" validation and the traceability check from the PRD. If `stile new` exists it takes a title only: `stile new "login rate limiting"`.
- **CLI surface:** `stile` (bare), `init`, `open`, `mcp`, `help`, `doctor`, plus `serve` (daemon entry point).
- **`stile init` does:** doctor first; start the daemon if not running; create a raw `stile.toml`; add skills if missing.

## Next steps (also in TODO.md; keep it to 3-4 steps, no more)
1. **`stile open`.** Ensure the daemon runs; get the project id from local git config (`git config --local --get stile.projectId`; if missing, generate an id and save it with `git config --local stile.projectId <id>`; this replaces the PRD's root-commit-hash id); register with `POST /projects`; the daemon serves a plain HTML page at `/p/<id>` naming the project; open the browser (`xdg-open` on Linux, `open` on macOS) and always print the URL. Proposed and not yet approved: keep the project list in memory only; name = repo folder name (do not read `stile.toml`); current directory only, no `[path]` argument. *Done when:* `stile open` opens the browser on a page naming the project.
2. **Skills.** Embed one skill file (`stile-protocol`) and have `init` copy it into place if missing. Decide the install location first (project `.claude/skills/` or `~/.claude/skills/`). Goes in `internal/skills` because `//go:embed` cannot reach above its package directory.
3. **`stile mcp`.** Stdio MCP server with one tool, `get_status`, which asks the daemon and returns the project name.

## How to work with this owner (the most important part)
The owner nearly cancelled over the old approach. These rules came from that and are binding.

1. **Thin vertical slices.** Every change leaves the project in a state where `make build && ./bin/stile <something>` does something real. Never implement a whole spec section, layer, or milestone up front. Stub what the slice does not need.
2. **Slice loop.** Propose the next stage in 2-3 lines (what it does, how the owner will see it work, any decisions with a recommendation). Wait for a yes. Build only that. Run it and show real output. Then commit when asked.
3. **Show diffs in plain terms.** After each change, give a short "why" per change and the alternative rejected where there was one. This is the manual version of Stile's own review loop.
4. **No tests.** Do not write test files, mutation tests, audits or hardening rounds. The gate is `gofmt -l`, `go vet ./...`, `make build`, and actually running the binary.
5. **No subagent fleets.** Work inline. Only spawn a subagent when the owner explicitly asks (they asked once for a haiku at medium effort to research Go argument parsers). Give a subagent a verbose, specific, read-only brief, and make the decision yourself.
6. **No comments in the code.** The owner asked for all comments removed. Names carry the meaning. Do not add comments.
7. **Lean and consistent.** Every design decision needs a real reason; if there is none, change it. One mechanism per job (for example one "not implemented" helper). No wrapper functions that only forward or join paths. No packages, interfaces, or config knobs that a running slice does not use. Splitting files later is free in one Go package, so do not pre-split. `cmd/stile` stays one file until it is hard to read. Real logic goes in `internal/<name>/` when a step creates it.
8. **Clear Go style.** Descriptive variable names (`installedGit`, `repoRoot`, `gitRequirement`). Struct methods over loose helper functions (`state.read()`, `write()`, `remove()`). Commands are `func runX(args []string) int` returning an exit code; only `main` calls `os.Exit`. Short receiver names (`s *state`) are fine.
9. **Verify with throwaway repos.** Test in temp repos under the session scratchpad, never in this project, so no stray `stile.toml` appears. Point `XDG_STATE_HOME` at a scratch folder so the real `~/.local/state/stile` is untouched. Stop only the daemons you started, by pid or `pkill -f "bin/stile serve"` after checking none ran before. Test failure paths (old git via a fake `git` script on PATH, no git via `PATH=/nonexistent`, outside a repo, stale files, `kill -9`).
10. **Commits.** Only commit when asked. Never add a Co-Authored-By trailer or any attribution line (standing owner rule, in memory). Stage explicit paths or `git add -u`; keep `.agents/` and `.claude/` deliberate. Use plain descriptive messages. Never push unprompted.
11. **Do not read the old spec material.** Use `Stile-PRD.md` only.
12. **Be honest about results.** Report failures, half-finished work, and edge cases found (for example the concurrent-`init` race). Do not claim something works until it has been run.
13. **Do not over-ask.** Make small reversible calls yourself and state them. Ask only for decisions that change what gets built, and give a recommendation.
14. **If a file changes under you** (the owner edits too), re-read it, treat it as current, and do not fight it. Say what you saw.

## Gotchas worth remembering
- `commands` in `main.go` is assigned inside `main()` on purpose: `runHelp` reads it, and a package-level initializer would be an initialization cycle.
- `stile init` calls `runDoctor(nil)` first and passes its exit code on; doctor reporting "not in a git repo" as `info` (exit 0) is deliberate, `init` then checks the repo itself.
- `os.Executable()` is what `spawn()` re-runs as `serve`, so the daemon needs the built binary, not `go run`.
- The state dir is created `0700`, since the PRD plans a token and socket there later.
- The PRD has more than is built: sessions, worktrees, the ledger, steps, the review loop, staleness, apply, and the web UI. None exists. Build only what the next step needs.

## Memory
The owner's feedback is also saved in `~/.claude/projects/-home-rumblejack-main-code-stile/memory/` (thin vertical slices, no tests, no co-author trailers, title-only sessions). Keep it in step with this file.
