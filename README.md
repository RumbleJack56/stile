<p align="center">
  <img src="web/src/assets/logo.webp" alt="Stile" width="200">
</p>

<h3 align="center">Review the code before it crosses the fence.</h3>

<p align="center">
  A local review gate between your coding agent and your git repo.<br>
  The agent works on a side branch. You read its work in small, explained pieces. Your branch stays yours.
</p>

<p align="center">
  <a href="https://go.dev"><img alt="Go 1.26+" src="https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white"></a>
  <a href="https://git-scm.com"><img alt="git 2.40+" src="https://img.shields.io/badge/git-2.40%2B-F05032?logo=git&logoColor=white"></a>
  <img alt="Platform: Linux" src="https://img.shields.io/badge/platform-linux-8a5a36">
  <img alt="Runs locally, no account" src="https://img.shields.io/badge/runs-locally-4c7a3a">
  <img alt="Status: early" src="https://img.shields.io/badge/status-early-d2a475">
</p>

<p align="center">
  <a href="#why-stile">Why</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="#how-it-works">How it works</a> ·
  <a href="#keyboard">Keyboard</a> ·
  <a href="#commands">Commands</a> ·
  <a href="#faq">FAQ</a> ·
  <a href="#status">Status</a>
</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/review-dark.webp">
    <img src="docs/review-light.webp" alt="The Stile review page: a commit's hunk with the agent's reason and rejected alternative above the diff, and a draft review comment under the line it is about" width="860">
  </picture>
</p>

## Why Stile

Agents write code faster than you can read it. Big diffs get skimmed, steering an agent mid-task is costly, and the corrections you make are lost. Stile makes the review the easy part.

- **Small pieces.** Every commit is cut into small hunks, and a long one is split where a function or section starts. You read one at a time, or step through a hunk change by change.
- **Explained.** The agent says why each hunk exists and which alternative it rejected, and puts the hunks in the order that is easiest to follow.
- **Safe.** The agent works in its own git worktree on a shadow branch, `stile/<session>`. Your checkout and your branch are never touched.
- **Like a pull request.** Comment on a hunk or a line, send one review, and the agent fixes forward in new commits. Stile pins the exact code you reviewed.
- **Live.** The page updates as the agent commits or edits. Uncommitted changes are readable too.
- **Local and keyboard-first.** One Go binary with the UI inside. No account, no cloud. Light and dark, rebindable keys.

Stile is not an agent, a harness or a chat UI. It works with the agent you already use, through a small CLI and a skill.

## Quick start

You need Go 1.26+, git 2.40+, and Node with [pnpm](https://pnpm.io) (only to build the web UI).

**1. Install**

```sh
git clone git@github.com:RumbleJack56/stile.git
cd stile
make install     # builds the UI and the binary, copies it to ~/.local/bin/stile
```

Keep `~/.local/bin` on your `PATH`: agents run a bare `stile`.

**2. Set up a repo**

```sh
cd your-repo
stile init       # checks git, starts the daemon, writes stile.toml, installs the agent skill
```

`init` prints a ready `git commit` command for the files it wrote. Run it: a session starts from the last commit, so the agent can only see the skill once it is committed. After you update Stile, run `stile init` again: it says when the repo's skill is older than your build.

**3. Review**

```sh
stile open       # opens the page in your browser
```

Type a title to start a session. The page shows the worktree and the command to start your agent in it, for example `cd '<worktree>' && claude`. Give the agent a task and **name Stile in the prompt** ("Using Stile, add ...") or the skill stays unloaded. To make that permanent, add a line about Stile to your own `CLAUDE.md`.

## How it works

```mermaid
flowchart LR
    A["You type a session title"] --> B["Stile makes a worktree and a shadow branch"]
    B --> C["Agent commits and explains each hunk"]
    C --> D["You read, step through, comment"]
    D -->|"Submit for revision"| E["Agent fixes forward"]
    E --> D
    D -->|"Accept every hunk, then Apply"| F["Your branch"]
```

1. **Start.** A session begins at your current `HEAD`, in a separate worktree. Nothing in your checkout changes.
2. **Work.** The agent reports that it is working, writes a short brief (what you asked for and why), commits, and explains every hunk.
3. **Read.** The session overview starts with your next step and lists every subtask (commit) with its description, size and a process map of its hunks and their reasons; Copy as Markdown (in the session details and the search) exports it. Press Enter to start the review: one subtask at a time, the current hunk in full with its neighbours muted, in hunk mode or step mode (one change at a time).
4. **Send back.** Your comments stay drafts until you press Submit for revision. The agent reads them with `stile review`, fixes forward (no amending, no rewriting history), answers each comment (addressed in a commit, or won't do and why) and closes the round. Its answer shows under your comment.
5. **Accept and apply.** Mark each hunk accepted (`v`, or Accept all on a subtask). A reworked hunk is a new hunk, so it needs accepting again. When every hunk is accepted, no review is open and no draft is unsent, the overview's Apply copies the session's commits onto your current branch, as one commit or one by one. Files the session touches must be clean in your checkout; a conflict is shown before you click, and nothing changes. The agent can keep committing: the next Apply copies only the new commits. If your branch moved on, Bring up to date replays the session's commits onto it, and the agent re-tests.

## Keyboard

Lowercase acts on the smallest unit, the capital on the next larger one. Press `Ctrl` `/` in the app for the full list, and rebind any key in Settings except `Enter`, `Esc` and the `Ctrl` chords.

| Key | Does | Key | Does |
|---|---|---|---|
| `Enter` | take the next step | `s` | hunk mode or step mode |
| `j` `k` | next, previous hunk (change in step mode) | `a` | show every hunk |
| `J` `K` | next, previous file | `c` | comment |
| `h` `l` | previous, next subtask | `S` | submit the review |
| `v` `u` | accept and move on, take it back | `g` `o` | session overview |
| `n` `N` | next, previous not accepted | | |
| `H` `L` | first subtask, latest changes | `r` | refresh |
| `Ctrl` `K` | search and commands | `t` | toggle theme |
| `Ctrl` `/` | keyboard shortcuts | `Ctrl` `.` | settings |

## Commands

Stile has few commands, and most are for the agent. This is the whole manual front page, exactly as an agent reads it. `stile help <command>` has the details of each.

```console
$ stile help
stile: a review gate between a coding agent and a git repo

Stile has you work in a git worktree on a shadow branch (stile/<session>). The
human reviews your commits in a browser, and their real branch changes only
when they press Apply.

  command                                                         who       what it does
  work start [--note <text>] [--json] | work done [--json]        agent     tell the page you started or stopped working (every turn)
  status [--json]                                                 agent     project and session here (every turn)
  handover [--json]                                               agent     what was left here and what to do first (when status shows unfinished)
  brief [--json] [<text>]                                         agent     say what the human asked for and why (first turn, and when the plan changes)
  hunks [--json] [--commit <ref>]                                 agent     list a commit's hunks and their ids (after each commit)
  annotate (--hunk <id> --why <text> | --stdin)                   agent     explain hunks: why, alternative, order (after each commit)
  review [--json] | review reply | review done                    agent     read the human's review and close it (when status shows one pending)
  sync --continue [--json] | sync done --summary <text> [--json]  agent     continue an update after a conflict, or report the re-test
  base set [--json] <ref>                                         agent     move the session's base (when asked)
  init [--update-skill]                                           either    set stile up here (when asked)
  doctor                                                          either    check git and the environment
  open [--resume]                                                 human     open the review page in a browser
  serve                                                           internal  run the daemon (started for you)
  help [command|terms|guide]                                      either    manual, one command, terms, guide

who: agent = you. human = only the person at the keyboard. either = whoever
needs it. internal = stile runs it.

rules:
  - Start every turn with `stile status`. "session: none" means this is the
    human's own checkout: do not work here, tell them to run `stile open`.
  - Then run `stile work start --note <text>`, and finish every turn with
    `stile work done`: the human's page shows you as working, then idle.
  - If status shows "unfinished", run `stile handover` before `work start` and
    finish what it lists before anything new.
  - If status shows no "brief", write one with `stile brief "<text>"` once
    you understand the task: what the human asked for and why. It is the first
    thing the human reads on the page.
  - If status shows "reviews: pending", run `stile review` and address it
    before any other work. Check again after each commit and its explanations.
  - Edit and commit only inside the session's "worktree", on its "branch", with
    plain git. There is no commit or plan command, and Apply is the human's
    button on the page, not a command.
  - A "sync" line in status says what happened to your branch: do what it
    says. "needed" means your work conflicts with the human's branch: name the
    files to them, do not rebase. When their update stopped on a conflict,
    status prints the steps, ending in `stile sync --continue`. That is the only
    rebase step you ever take.
  - After each commit, explain it: `stile hunks` lists its hunks and ids, then
    `stile annotate` gives every hunk a why.
  - Never switch, reset, rebase or delete the shadow branch, never push, never
    merge into the human's branch.
  - Data goes to stdout; --json gives it as structured data.
  - Exit 1: tell the human exactly what stderr said, then stop. The message
    says what to do next. Do not work around it. Only a refusal from
    `stile sync --continue` is yours to fix.
  - Exit 2: you called it wrongly. Read `stile help <command>`, call it again.
  - A pipeline hides stile's exit status, but its stderr message still prints:
    treat that message as a failure.
  - Never run bare `stile`: with no command it runs `open`, which launches the
    human's browser. Never invent a command or flag.

more:
  stile help <command>   usage, flags, output, errors and an example
  stile help terms       the words stile uses, and which are not built yet
  stile help guide       how to write and deliver code that reviews well
```

## FAQ

<details>
<summary><b>Does it change my branch or my working tree?</b></summary>

Not until you press Apply. The agent commits to `stile/<session>` in a separate worktree. Apply copies the session's commits onto the branch your checkout is on, as one commit or one by one, only once every hunk is accepted and the files it touches are clean. The result is built off your checkout and lands with one `git merge --ff-only`, so your branch is either untouched or fully applied. It never force-pushes or rewrites your branch's history.
</details>

<details>
<summary><b>What does it put in my repo, and where does it keep its data?</b></summary>

In the repo: `stile.toml`, the skill at `.agents/skills/stile-protocol` (linked from `.claude/skills`), a random project id in `.git/config`, and each session's shadow branch and review rounds, pinned as refs under `refs/stile/` so the code you reviewed is never lost. Everything else lives outside it, in `$XDG_DATA_HOME/stile` (sessions, worktrees, comments) and `$XDG_STATE_HOME/stile` (the daemon's pid and log).
</details>

<details>
<summary><b>Does anything leave my machine?</b></summary>

No. The daemon listens on `127.0.0.1` only, and the code's only network calls are to that daemon. There is no account, no login and no cloud service. Because it is local there is no authentication either, so run it on a machine you trust.
</details>

<details>
<summary><b>Which port does it use?</b></summary>

`127.0.0.1:4747` by default, so bookmarks and your saved settings keep working. To use another port, set `STILE_PORT`, for example `export STILE_PORT=8765` in your shell profile, then stop the old daemon (`kill $(jq .pid ~/.local/state/stile/daemon.json)`) and run `stile open`. If 4747 is taken and `STILE_PORT` is not set, Stile picks a free port and prints it.
</details>

<details>
<summary><b>Which agents work with it?</b></summary>

Claude Code is the one it has been tried with, and `init` installs the skill in `.agents/skills`, linked from `.claude/skills` for Claude Code. Other agents can follow `stile help` the same way, but that is untested.
</details>

<details>
<summary><b>Why the name?</b></summary>

A stile is the set of steps that lets people cross a fence while keeping the gate shut. Code gets across yours in small steps, and only when you say so.
</details>

## Status

Early and in active development.

- [x] Projects, sessions, worktrees and shadow branches
- [x] Commits and uncommitted changes as hunks, with the agent's why, rejected alternative and reading order
- [x] Step-through, comments, Submit for revision, live updates and the agent's working state
- [x] Keyboard layer with rebinding, light and dark themes, command palette
- [x] Agent replies to comments, and accepting hunks
- [x] **Apply**: land accepted commits on your real branch
- [ ] Review stages: step back to the code as it was at each review
- [ ] Setup commands and checks from `stile.toml`

The roadmap is [`docs/ROADMAP.md`](docs/ROADMAP.md), the product spec is [`docs/PRD.md`](docs/PRD.md), and the visual language is [`Design-Guide.md`](Design-Guide.md).

