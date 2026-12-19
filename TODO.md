# Stile: next steps

Each step is one small slice that runs when it's done. Reference: `Stile-PRD.md`.

1. **`stile new "<title>"`.** (PRD F2, R2.1.) Create a session: a shadow branch `stile/<session>` from the base branch HEAD, plus a git worktree for it under `~/.local/share/stile/projects/<project-id>/worktrees/<session>/`, using the project id from git config. Title only: no objective, no tier. Write `sessions/<session>/session.json` (title, base_commit) next to it so sessions survive a daemon restart, and list them on the `/p/<id>` page. The git calls go in `internal/gitdeps`. Pick the session id format when building.
   *Done when:* `stile new "login rate limiting"` prints the worktree path, `git worktree list` shows it on branch `stile/<session>`, and the project page lists the session.

2. **Hunks from a commit.** (PRD F3, R3.2.) Derive reviewable hunks deterministically from the newest commit on a session's shadow branch: git hunks in the same file within 8 lines are grouped, groups over 40 lines are split at git-hunk boundaries, and a single git hunk over the limit is flagged oversized. Show them on a session page, `/p/<id>/s/<session>` (PRD R6.1), as file, line range, size and flags. No `why` annotations yet; those arrive with the MCP tools later. The diff call goes in `internal/gitdeps`; the grouping goes in a new `internal/ledger`.
   *Done when:* after committing a change by hand in a session worktree, the session page lists that commit's hunks with file and line ranges.

## Done

- [x] **Daemon.** `internal/daemon`; `stile init` starts it only if it is not already running (33459d8). Accepted known issue: two `init` runs at the same instant can start two daemons.
- [x] **`stile open`.** Project id from `git config --local stile.projectId` (generated on first use), registered with the daemon, browser opened on `/p/<id>` (e2ad367).
- [x] **Skills.** `internal/skills` embeds `stile-protocol`; `stile init` copies it to `.claude/skills/stile-protocol/` in the repo if that directory is missing, never overwriting (uncommitted). Its text only says to call `get_status` first, since that is the only tool planned.
- [x] **`stile mcp`.** Stdio MCP server on the official `modelcontextprotocol/go-sdk` v1.9.1 with one tool, `get_status`, which asks the daemon (`GET /projects/{id}`) and returns the project name as structured JSON. `stile init` writes or merges a project `.mcp.json` (uncommitted). A `--user` flag for `claude mcp add -s user` is possible later, not built.
