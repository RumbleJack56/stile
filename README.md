<p align="center">
  <img src="web/src/assets/logo.webp" alt="Stile" width="220">
</p>

<h3 align="center">Review the code before it crosses the fence.</h3>

<p align="center">
  A local review gate between your coding agent and your git repo.
</p>

---

Agents write code faster than you can understand it. Large diffs get skimmed, redirecting an agent mid-task is costly, and the corrections you make are lost.

Stile puts a fence between the agent and your branch. The agent works in an isolated git worktree on a shadow branch (`stile/<session>`). Stile turns each of its commits into small hunks, each with the agent's own explanation of why it changed, and you read them in a browser the way you would read a GitHub pull request. Comment, submit one review, and the agent fixes forward. Your real branch is not touched by the agent.

Stile is not an agent, a harness or a chat UI. It works with the agent you already use (Claude Code, agy, pi, omp), through a CLI and a small skill. It runs on your machine, as one Go binary with the web UI embedded.

## How it works

1. You type a session title in the web UI. Stile creates a worktree and a shadow branch from your current `HEAD`.
2. You start your agent inside that worktree. The `stile-protocol` skill teaches it to report when it is working, write a short brief (what you asked for and why), commit, and explain every hunk.
3. You step through the work in small pieces, forward and backward, with the keyboard. Uncommitted changes can be read too, and the page updates live as the agent writes.
4. You comment on a hunk or a single line and press **Submit for revision**. Stile pins the exact code you reviewed, so you can come back to it.
5. The agent reads your review with `stile review`, fixes forward in new commits (no amending), and closes the round.

## Status

Early and in daily development. Built:

- Projects and sessions, worktrees and shadow branches
- Commits and uncommitted changes as hunks, with the agent's why, rejected alternative and reading order
- Step mode, comments, Submit for revision, and the agent's live working state
- A keyboard-first UI with rebindable keys, light and dark themes, and a command palette

Not built yet: **Apply** (moving approved commits onto your real branch), replies to comments and accepting hunks, and setup and checks from `stile.toml`. Today the agent's branch is reviewed in Stile and merged with plain git. The open work is in [`TODO.md`](TODO.md); the destination is in [`Stile-PRD.md`](Stile-PRD.md).

## Install

You need Go 1.26 or newer, git 2.38 or newer, and Node with [pnpm](https://pnpm.io) (to build the web UI). Stile is developed on Linux.

```sh
git clone git@github.com:RumbleJack56/stile.git
cd stile
make install        # builds the web UI and the binary, copies it to ~/.local/bin/stile
```

Make sure `~/.local/bin` is on your `PATH`: agents run a bare `stile`. `make build` alone leaves the binary at `bin/stile`.

## Use it

In the repo you want an agent to work on:

```sh
stile init          # checks git, starts the daemon, writes stile.toml, installs the skill
```

`init` prints a ready `git` command for the files it wrote. Commit them: a session starts from the last commit, so the agent can only see the config and the skill once they are committed. Then:

```sh
stile open          # opens the review page; type a title to start a session
```

The page shows the worktree path and the command to start your agent in it. Press `?` on any page for the keyboard shortcuts.

## Commands

| Command | Who | What it does |
|---|---|---|
| `stile init` | either | Set Stile up in the current repo |
| `stile open [--resume]` | you | Open the review page in a browser |
| `stile status [--json]` | agent | Project, session and pending reviews |
| `stile work start` / `work done` | agent | Show the agent as working, then idle |
| `stile brief [<text>]` | agent | Save what you asked for and why |
| `stile hunks [--commit <ref>]` | agent | List a commit's hunks and their ids |
| `stile annotate` | agent | Give each hunk a why, an alternative and an order |
| `stile review` / `review done` | agent | Read your review and close it |
| `stile base set <ref>` | agent | Move the session's base commit |
| `stile doctor` | either | Check git and the environment |
| `stile serve` | internal | Run the daemon in the foreground |
| `stile help [command\|terms\|guide]` | either | The manual |

Data goes to stdout, `--json` is available wherever the output is structured, and every failure says what to do next. `stile help <command>` has the full page.

## Develop

```sh
make web            # pnpm install and build into web/dist (embedded by the binary)
make build          # go build -o bin/stile ./cmd/stile
cd web && pnpm dev  # Vite dev server for the UI
```

Backend: Go with no dependencies beyond the standard library. Web: Vite, React 19, TypeScript and TanStack Router. [`handoff.md`](handoff.md) has the code map and the invariants that must not break; [`Design-Guide.md`](Design-Guide.md) has the visual language.
