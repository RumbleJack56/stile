# Stile: next steps

Each step is one small slice that runs when it's done. Reference: `Stile-PRD.md`.

No `stile new`: the CLI only launches the web UI, and sessions are created in the UI by typing a title. Bare `stile` and `stile open` do the same thing; `stile open --resume` lands on the session picker instead of the new-session page.

1. **Create a session.** (PRD F2, R2.1.) The new-session page has a title field. Submitting it calls `POST /api/projects/{id}/sessions`; the daemon creates the shadow branch `stile/<session>` from HEAD of the main checkout (recorded as `base_commit`), a git worktree under `~/.local/share/stile/projects/<id>/worktrees/<session>/`, and `sessions/<session>/session.json` (title, base_commit), then the UI shows the session. Title only: no objective, no tier. Git calls go in `internal/gitdeps`. The session id is `<title-slug>-<6 hex>`, for example `login-rate-limiting-3fa9c1`, and the branch is `stile/<id>`.
   *Done when:* creating a session in the UI makes `git worktree list` show it on branch `stile/<session>`, and the UI shows that session.

2. **Agent CLI in a session.** (Owner: the CLI is the agent's interface and must be mature.) `stile status` run from inside a session worktree also prints the session (id, title, branch, base_commit), found from the current directory (`--json` has the same fields). `stile base set <ref>` moves the base while the shadow branch has no commits of its own, and refuses after that with a message saying why. The `stile-protocol` skill teaches both.
   *Done when:* headless Claude Code started inside a session worktree runs `stile status --json` and reports its session, and `stile base set` changes `base_commit` and is refused once the branch has a commit.

3. **Resume.** `stile open --resume` opens the UI on a picker of the project's previous sessions (`GET /api/projects/{id}/sessions`); picking one opens it.
   *Done when:* after creating two sessions, `stile open --resume` lists both and picking one opens its page.

4. **Hunks from a commit.** (PRD F3, R3.2.) Derive reviewable hunks deterministically from the newest commit on a session's shadow branch: git hunks in the same file within 8 lines are grouped, groups over 40 lines are split at git-hunk boundaries, and a single git hunk over the limit is flagged oversized. Show them on the session page, `/p/<id>/s/<session>` (PRD R6.1), as file, line range, size and flags. No `why` annotations yet; those arrive with the agent CLI later. The diff call goes in `internal/gitdeps`; the grouping goes in a new `internal/ledger`.
   *Done when:* after committing a change by hand in a session worktree, the session page lists that commit's hunks with file and line ranges.

## Done

- [x] **Daemon.** `internal/daemon`; `stile init` starts it only if it is not already running (33459d8). Accepted known issue: two `init` runs at the same instant can start two daemons.
- [x] **`stile open` (first version).** Reshaped by the steps above. Project id from `git config --local stile.projectId` (generated on first use), registered with the daemon, browser opened on `/p/<id>` (e2ad367).
- [x] **Skills.** `internal/skills` embeds `stile-protocol`; `stile init` copies it to `.claude/skills/stile-protocol/` in the repo if that directory is missing, never overwriting (4bca69f; scope reworked afterwards, uncommitted). The skill applies only when the user wants to create or initialize Stile (it runs `stile init`), or invokes Stile in a repo with `stile.toml` (it runs `stile status --json` first); otherwise it is ignored.
- [x] **MCP dropped, `stile status` instead.** Owner decision: the agent uses the CLI only. `stile mcp`, `internal/mcp`, the `.mcp.json` step in `init` and the go-sdk dependency are removed (the code is in `4bca69f`). `stile status [--json]` replaces `get_status`: project name, id and path, errors on stderr with exit 1, usage errors exit 2. The `stile-protocol` skill now teaches the CLI contract and runs `stile status --json` each turn (uncommitted). `stile init` also registers the project, so `stile status` works right after it (uncommitted). Verified with real headless Claude Code.
- [x] **Persisted projects.** Projects are stored at `~/.local/share/stile/projects/<id>/project.json` (disk only, no in-memory copy), ids validated, `POST` requires JSON content type, `make install` added (fdd74af).
- [x] **Web UI shell.** `web/` is a Vite + React + TypeScript app built by `pnpm` into `web/dist`, embedded with `go:embed` (`web/embed.go`) and served by the daemon with an `index.html` fallback (`internal/daemon/ui.go`). Project routes moved under `/api`. `make web` builds the UI and `make build` depends on it. `stile open` and bare `stile` open a React page at `/p/<id>` showing the project (uncommitted). Verified in headless Firefox from a binary run alone in an empty folder.
