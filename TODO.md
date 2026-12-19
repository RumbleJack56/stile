# Stile: next steps

Each step is one small slice that runs when it's done. Reference: `Stile-PRD.md`.

1. **`stile open`.** Replace the stub. Get the project id from the repo's local git config: read `git config --local --get stile.projectId`, and if it is missing, generate an id and save it with `git config --local stile.projectId <id>` (pick the id format when building; random hex from the standard library needs no dependency). Register the repo with the daemon under that id, then open the browser at `/p/<project>`, which can be a bare placeholder page.
   *Done when:* `stile open` in a repo opens the browser on a page naming the project.

2. **Skills.** Replace the skills stub in `init`. Embed one skill file (`stile-protocol`) in the binary, and have `stile init` copy it into place if missing. Decide the install location first (project `.claude/skills/` or `~/.claude/skills/`).
   *Done when:* after `stile init`, Claude Code in the repo can see the skill.

3. **`stile mcp`.** Replace the stub. A stdio MCP server with one tool, `get_status`, which asks the daemon and returns the project name.
   *Done when:* Claude Code calls `get_status` and gets the project name back.

## Done

- [x] **Daemon.** `internal/daemon`; `stile init` starts it only if it is not already running (33459d8). Accepted known issue: two `init` runs at the same instant can start two daemons.
