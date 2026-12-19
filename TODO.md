# Stile: next steps

Each step is one small slice that runs when it's done. Reference: `Stile-PRD.md`.

1. **Daemon.** Replace the `startDaemon` stub. A minimal daemon listens on 127.0.0.1, writes pid and port to `~/.local/state/stile/daemon.json`, and answers `GET /health`. `stile init` starts it only if it isn't already running.
   *Done when:* `stile init` twice starts the daemon once, and `curl` on its port returns ok.

2. **`stile open`.** Replace the stub. Register the repo with the daemon (project id = root commit hash), then open the browser at `/p/<project>`, which can be a bare placeholder page.
   *Done when:* `stile open` in a repo opens the browser on a page naming the project.

3. **Skills.** Replace the `installSkills` stub. Embed one skill file (`stile-protocol`) in the binary, and have `stile init` copy it into place if missing. Decide the install location first (project `.claude/skills/` or `~/.claude/skills/`).
   *Done when:* after `stile init`, Claude Code in the repo can see the skill.

4. **`stile mcp`.** Replace the stub. A stdio MCP server with one tool, `get_status`, which asks the daemon and returns the project name.
   *Done when:* Claude Code calls `get_status` and gets the project name back.
