# Stile: Product Requirements Document

*Review the code before it crosses the fence.*

Version 1.2 · 2026-12-24 · Owner: Ujjwal

What Stile is and why it works this way. The order of work is in [`ROADMAP.md`](ROADMAP.md), the v1 build list in [`../TODO.md`](../TODO.md), and how the code is laid out in [`../handoff.md`](../handoff.md). 10.5 and the roadmap win over the rest of this file.

How to read it: plain text describes what is built. **v1** marks what is planned for v1, with its slice in `TODO.md`: "v1 (D2)" is slice D2, not a feature number. **After v1** marks what is wanted later. **Not scheduled** marks what is neither built nor on the roadmap.

---

## 1. Purpose

**The problem.** Agents write code faster than people can understand it. Large diffs get skimmed, redirecting an agent mid-task is costly, and the corrections a human makes are lost instead of improving the agent.

**What Stile is.** A local review tool between a coding agent and your codebase. The agent works in an isolated git worktree. Stile shows that work as small, explained changes that you step through, comment on like a GitHub pull request, and send back. Your real branch changes only when you press Apply.

**The loop**

1. You create a session with a title and describe the work to the agent in its own terminal.
2. The agent writes a short brief, commits in small steps in the session worktree, and explains every hunk.
3. You step through the hunks, comment, and submit one review.
4. The agent fixes forward in new commits, answers each comment and closes the review.
5. You accept every hunk and press Apply.

**What Stile is not.** It is not an agent or a harness and does not run one. It is not a chat UI, a code host, or a multi-user or hosted product. It does not run on Windows, does no language-aware analysis, and never changes a rule or skill without audit.

**Principles**

1. Comprehension is the bottleneck, so the unit of work is sized for a human.
2. The human's version of anything is ground truth.
3. Deterministic work (git, hunks, checks) is done by code, not by a model.
4. After v1: the event log is full and append-only. Selectivity belongs to self-improvement, never to the log.
5. Your working tree is touched only by an explicit Apply.
6. Small surface: no harness, no chat UI.
7. Review should feel fluid: keyboard-first, animated with purpose, usable in a full page or a narrow window.

**Goals**

- An explanation for every change, and step-through review.
- GitHub-style review that redirects the agent.
- Several concurrent sessions across several projects.
- One self-contained Go binary.
- After v1: capture of human corrections. Rules and skills change only from repeated, human-tagged mistakes.

**Success measures**

- Under 5 minutes from creating a session to the first reviewable commit.
- A step computes in under 16 ms and animates at 60 fps. The full review loop works at 360 px width.
- After v1, once there are stats: the share of hunks accepted without an edit trends up, and under 20% of added rules are reverted.

---

## 2. Assumptions

- A single user on a local machine, Linux first. macOS is checked after v1.
- The agent has a shell. v1 has to work with Claude Code; other agents come after v1.
- The agent edits files in the session worktree with its normal tools and commits with plain git. Stile derives the hunks. The agent never writes diffs.
- Session data lives under `~/.local` (XDG), not in the project.

---

## 3. Concepts

The agent reads the same words in `stile help terms`.

| Term | Definition |
|---|---|
| Project | A git repository, keyed by a random id kept in its git config (`stile.projectId`). The path can change. |
| Session | One task: a title, a brief, one worktree and one shadow branch. |
| Brief | What the human asked for and why, in one to three sentences written by the agent. The human can edit it on the page. |
| Shadow branch | `stile/<session>`: the branch the agent commits on. |
| Worktree | A separate checkout of the shadow branch, where the agent works. |
| Base commit | `base_commit`: the commit the shadow branch started from, HEAD of the main checkout when the session was created. `stile base set` moves it. |
| Subtask | One commit on the shadow branch, as the page calls it, numbered from the oldest. |
| Git hunk | One hunk of raw `git diff` output. |
| Hunk | One reviewable unit of change in one file, derived by Stile from a commit or from the uncommitted changes (R3.2). |
| Hunk id | 8 hex characters made from the file and its changed lines. An edited hunk is a new hunk. |
| Oversized, large | A hunk over 40 lines with no blank line to cut at; a commit over about 250 changed lines. Both are flags, never blocks. |
| Why, alternative rejected, order | The agent's explanation of a hunk, the real alternative it rejected, and the hunk's place in the reading order. |
| Step | The smallest change block inside a hunk. The unit you move through in step mode. |
| Comment | A direction from the human, written on a hunk or one line. It applies to the whole diff. |
| Review (round) | The drafted comments and an optional overall note, submitted together and numbered 1, 2, 3 per session. |
| Reply | The agent's answer to one comment: `addressed` (with a commit) or `wont_do`. |
| Accept | The human marks a hunk accepted. Apply needs every hunk accepted. |
| Apply | Copying the session's commits from the shadow branch onto your real branch. |
| Working, idle, quiet, stopped | The state of the agent. Quiet means working but silent for 15 minutes. Stopped means its process ended before it said it was done. |
| Handover | **v1 (D3).** What a new agent needs to continue a session whose agent has died. |
| Needs sync, bring up to date | **v1 (H2 to H4).** A session that would conflict with the moved `main`, and the rebase that fixes it, done by Stile at the human's click. |
| Archive | **v1 (G2).** Removing a session's worktree and branch after Apply, at the human's click. The review history and pins stay. |
| Check | **After v1.** A command from `stile.toml` that Stile runs in the worktree after each commit. |
| Event, tag, category | **After v1.** One record of the append-only log, and the human's labels on it. Tags: `mistake`, `preference`, `nit`. |
| Rule, evidence gate | **After v1.** An instruction file of the harness that Stile audits, and the check that a rule change cites enough tagged mistakes. |
| Skill | A harness instruction file. `stile-protocol` tells the agent how to use Stile. |

---

## 4. Dropped

| What | Why |
|---|---|
| Staleness: stale marks and their propagation (F13) | Work is forward only, so nothing earlier is rewritten under a later step (10.5 item 13). |
| Restack | Same reason. The one rebase left is "bring up to date", for a moved `main`. |
| Revisions of a subtask, and correction pairs | A fix is a new commit. Each review pins the code it was about. |
| Threads, anchors and the outdated flag | A comment applies to the whole diff, so it needs no position to follow. |
| Scopes (this hunk, this subtask, future) and directives | Same reason: every comment is a direction for the whole session. |
| Verdicts (approve, request changes, comment only) | Accepting hunks and submitting comments already say it. |
| The status queue and its actions (`address_review`, `replan`, `await_human` and so on) | `stile status` states the facts and the skill says what to do about them. |
| Plan review gate and adversarial plan report (F14) | Stile does not judge or drive the agent's plan (10.5 item 8). |
| Planner, plan reviewer, researcher and implementer agents, and the plugin package | Reasoning belongs to the harness. |
| Objective, tier and traceability check | A title and a brief are enough. |
| MCP server and the table of agent capabilities | The agent uses the CLI (F4). |
| Harness driver that starts agents (F16) | Stile never starts an agent (10.5 item 15). |
| Global config file (`~/.config/stile/config.toml`) | The browser keeps the UI settings and `STILE_PORT` sets the port. |

---

## 5. Detailed requirements

Missing numbers belong to requirements that were dropped.

### F1. Daemon and project registry

One daemon per machine serves all projects and sessions.

- R1.1 `stile open`, run inside a repo, registers it, starts the daemon if needed and opens `/p/<project>`. Outside a repo it opens the Projects page. Bare `stile` does the same as `stile open`. `stile init` registers and starts too, opens no browser, and writes `stile.toml` and the skill.
- R1.2 The project id is 16 random hex characters, created on first use and stored in the repo's local git config. A moved repo keeps its id, and its path is updated on the next `stile open`.
- R1.3 The daemon binds `127.0.0.1` only, with no authentication (10.5 item 7). It uses `$STILE_PORT`, else 4747, else a free port, and writes its pid and port to `~/.local/state/stile/daemon.json`.
- R1.4 The daemon reports its version, a hash of its executable, in the `Stile-Version` header of `GET /health`. `stile open` and `stile init` replace a daemon of another build. Agent commands start one when none is running, and never replace another build's: they fail with a message that says to run `stile open`.
- R1.5 **v1 (C1).** One stuck session or git command cannot block the others, and a normal stop lets running requests finish.

### F2. Sessions and worktrees

- R2.1 A session is created by typing a title on the page. It gets the id `<title-slug>-<6 hex>`, a shadow branch from HEAD of the main checkout, and a worktree under `~/.local/share/stile/projects/<project>/worktrees/<session>/`. `stile base set <ref>` moves the base, and refuses once the branch has commits of its own, when the worktree has uncommitted changes, or when it is not on the shadow branch.
- R2.2 Nothing locks a worktree. A second agent in a session is warned, told to ask the human, and then allowed.
- R2.3 **v1 (G2).** After Apply, Stile offers to archive the session: its worktree folder and branch go, the review stays readable. Never automatic. It refuses while anything in the folder or on the branch is not on the real branch, or an agent, draft or review is still open, and it names the git-ignored files that go too.
- R2.4 Several sessions can be open in several tabs. **v1 (C2):** a hidden tab closes its live stream, because browsers limit open connections.
- R2.5 **v1 (G1).** A session with a missing worktree, a missing branch or an unreadable file stays visible and says what is wrong.
- R2.6 **v1 (H1 to H4).** Sessions show which others touch the same files. When `main` moves, each says whether it still applies cleanly. The human brings one up to date with a click, only when its agent is done working.

### F3. Commits as hunks

- R3.1 Each subtask is one commit on the shadow branch. Any commit since the base can be opened on its own, whoever made it, and so can the uncommitted changes.
- R3.2 Stile derives the hunks from `git diff` with 4 lines of context, so changes at most 8 lines apart in one file form one group. A group is split where a section starts between two changes (a blank line, then an unindented line with an indented one below it), and between its change blocks when it is over 40 lines. A block over 40 lines is cut where a section starts, else at any blank line, and after 8 or more removed lines that something replaces; with no such place it stays whole and is flagged oversized. Each hunk shows the function or section it is in. Lockfiles and files the base commit's `.gitattributes` marks `linguist-generated` fold into one card with their line counts, which do not count towards a commit's size. A rename shows as a rename, with hunks only for the lines it edits.
- R3.3 A hunk's id is the first 8 hex characters of the sha256 of its file and changed lines, without context, line numbers or trailing whitespace, so it survives moving. Identical hunks in one commit get `-2`, `-3`.
- R3.4 A hunk with no why is flagged on the page. It blocks nothing.
- R3.5 Hunks are ordered for comprehension, not by path (10.5 items 10 and 12). `stile annotate` gives each an order number; those come first, and the rest follow in git's order.
- R3.7 A commit should stay under about 250 changed lines. That is advice to the agent and a flag on the page, never a block.
- R3.8 What no line shows is a file change: a rename, a binary file or one marked `-diff`, a mode change, a file added as an executable, symlink or submodule, and an empty file. Each is a card with its reason that you accept like a hunk, and it counts in every total.

### F4. Agent CLI

The agent drives Stile only through the `stile` command in its shell: no approval prompt, it works with any agent that has a shell, and the human can type the same commands.

- R4.1 The `stile-protocol` skill, installed in the repo by `stile init`, teaches the agent when and how to run `stile`.
- R4.2 Agent commands print data to stdout and offer `--json`. A failure is `stile <command>: <message>` on stderr with exit 1, and says what to do next.
- R4.3 The session is found from the current directory, because the agent works in its worktree.
- R4.4 The binary is the manual: `stile help` is the overview, `stile help <command>` one page per command, `stile help terms` the glossary, and `stile help guide` the rules for writing and delivering code. Help needs no repo and no daemon.
- R4.5 Wrong usage prints the problem, the usage and where to read more on stderr, with exit 2.

### F5. Setup and checks *(after v1)*

- R5.1 Configuration lives in `stile.toml` at the repo root (8.5) and is committed, because worktrees contain only committed files.
- R5.2 Setup commands run when the worktree is created, and again when a `retrigger` file such as a lockfile changes. `link` entries are symlinked from the main checkout, `copy` entries are copied.
- R5.3 **The config is code execution.** You approve a config, and any change to it, on the page before it first runs. Approval is pinned to the content hash. The agent can propose a config, never approve one.
- R5.4 Checks run in the worktree after each commit, each with its own timeout. Results are stored per commit.
- R5.5 A setup failure shows on the page and to the agent.

### F6. Web UI shell

- R6.1 What you look at is in the URL. Pages: `/` (projects), `/p/<project>` (new session), and under it `/sessions`, `/settings`, `/s/<session>` (the overview) and `/s/<session>?commit=<sha|uncommitted>&hunk=&step=` (the review).
- R6.2 New commits, worktree edits, explanations and reviews appear within about 2 seconds without a reload and without moving the reader's place.
- R6.3 The diff is unified. **After v1:** split diff.
- R6.4 The confirm step of Apply says whether your branch has moved since the base commit. **v1 (E1):** it also says whether the session applies cleanly, before the click.
- R6.5 The overview shows the brief, the next step (one sentence and at most one filled button, from submitting a review to Apply) and one card per subtask with its description and hunks. It can be copied as Markdown.

### F7. Step mode

- R7.1 A step is a contiguous change block; blocks at most 2 lines apart merge. Steps are derived in the browser and not stored.
- R7.2 Steps nest in hunks, and hunks in subtasks. Stepping past the end of a hunk goes to the next one.
- R7.3 The code shows the steps applied so far. Stepping back reverts them.
- R7.4 The current step is highlighted and scrolled into view, with the hunk's why above it and its position ("change 3/7", hunk 2/5, subtask 1/4).
- R7.5 Jumps go to the next and previous hunk, file and subtask. **v1 (I1):** and to the next undecided hunk.
- R7.7 A comment made while stepping attaches to the first line of the current step.

Not scheduled: a strip that shows visited steps, a whole-file view, comments on a range of lines, virtualized long files.

### F8. Keys

- R8.1 Every action in the review loop is reachable without a mouse.
- R8.2 One catalog (`web/src/keymap.ts`) drives the handlers, hints, shortcuts list and palette. Lowercase acts on the smallest unit and the capital on the next larger one. The README has the table.
- R8.3 `Ctrl` `/` lists the keys for the current page.
- R8.4 Single keys do nothing while you type in a field or a dialog is open.
- R8.5 Keys can be changed in Settings and are kept in the browser. `Enter`, `Esc` and the `Ctrl` chords are fixed.
- R8.6 Accepting a hunk takes effect at once and is not part of the draft review.

### F9. Motion and responsive layout

- R9.1 Motion shows a change of state, not decoration. Live updates never shift what you are reading.
- R9.2 Nothing over 300 ms on an action you repeat with a key.
- R9.3 `prefers-reduced-motion` is honoured, and Settings can reduce motion too.
- R9.7 Wide: rail, review panel and diff. Below 64 rem: one column, with the rail and the panel as drawers. Every page works down to 380 px.
- R9.8 All keys work at every width.
- R9.9 Light and dark themes, following the system unless you choose one.

### F10. Review

You review on the page, GitHub-style, and hand the comments to the agent with **Submit for revision** (10.5 item 13).

- R10.1 Drafts are kept by the daemon and survive a refresh or a restart. A draft comment can be edited and deleted until it is submitted.
- R10.2 A comment points at a hunk or at one line of it. It records the commit it was written on, or `uncommitted`, and quotes the line.
- R10.3 A comment is a direction. The agent checks every hunk since the base, plus its uncommitted changes, against every comment. When a comment is unclear it asks you in its own chat, not in Stile.
- R10.4 Submit creates review n and pins the code you reviewed at `refs/stile/<session>/review-<n>`: the branch tip, or a commit that also holds the uncommitted changes. An empty review is refused.
- R10.5 `stile status` shows pending reviews, `stile review` prints them, and `stile review done --summary` closes one.
- R10.6 The agent answers each comment with `stile review reply`, and the answer shows under the comment. **After v1:** what changed since a review. Not scheduled: replying to, resolving and reopening a comment.
- R10.7 You accept hunks one by one, per subtask or all at once. Acceptance follows the commit and the hunk id, so a reworked hunk is unaccepted by itself and the same change in two commits needs two accepts. Uncommitted hunks cannot be accepted.
- R10.8 **After v1:** a small edit on the page saved as your own commit, then suggestions that Stile applies. Both need a rule for who may write while the agent works.

### F11. Turn protocol

The agent never blocks waiting for you. It ends its turn.

- R11.1 Every turn starts with `stile status --json` and `stile work start`, and ends with `stile work done`. Unfinished work (`stile handover`) and then a pending review come before other work.
- R11.3 After you submit, you tell the agent to continue in its own terminal.
- R11.4 **v1 (D2 to D4).** When an agent has died, the page says so and offers commands to copy: continue the old chat, or start fresh from the handover (`stile handover`: what was left, and what to do first). Stile may name the dead agent's chat log, and never copies or parses it.

### F12. Forward-only work

- R12.1 The agent never rewrites history: no amend, squash, rebase or reset. It fixes something by committing after it. **v1 (H3):** only Stile rebases, at your click.
- R12.2 Each submitted review pins the code you reviewed, so it stays viewable in git.
- R12.3 The agent commits with plain git. Stile creates no commits on the shadow branch; its snapshots live under `refs/stile/`.

### F15. Apply

- R15.1 Apply takes the whole session. It needs every hunk accepted, no open review, no unsent draft, nothing uncommitted in the worktree and no merge commit. The page lists everything that blocks it. A session can be applied once. **v1 (H5):** later commits can be applied too.
- R15.2 It copies the session onto the branch your checkout is on, as one commit (the default) or commit by commit, skipping those that change nothing. A session of one commit keeps that commit. Not scheduled: leaving a rebased branch for a pull request.
- R15.3 Your checkout must be on a branch, with no merge or rebase in progress, and the files Apply touches must be clean. The result is built off the checkout and lands in one step, so a conflict or a crash leaves your branch untouched or fully applied.
- R15.4 The original author is kept and you are the committer. A commit copied on its own keeps its message, plus the `(cherry picked from commit …)` line that names the shadow commit. A single combined commit has the session's title, its brief and the subjects. No `Stile-` trailers.
- R15.5 Apply never pushes and never rewrites existing history.

### F17. Event log, tags and categories *(after v1)*

- R17.1 Every change to the work, the review state or the rules is one event in an append-only log. Nothing is filtered at write time, and moving around the page is not logged.
- R17.2 Tags come only from you. A category can go with a tag, because clustering mistakes into rules needs it.
- R17.3 Events carry enough context to cluster later: language, path, commit and the version of the skill.

### F18. Rules gate and feed *(after v1)*

Rules live in the harness, for example `CLAUDE.md`. Stile only gates and audits changes to them.

- R18.1 The agent changes a rule only through Stile, with a reason and the ids of its evidence. Stile writes the file, keeps a backup and logs it.
- R18.2 The evidence must be distinct events tagged `mistake`: at least 3, from at least 2 sessions. Otherwise the change is refused with the reason.
- R18.3 Stile cannot check that the evidence shows the same pattern. You review the feed.
- R18.4 Changes apply at once, and one click reverts them.
- R18.5 A rule file that changed outside Stile during a session is flagged.

### F19. Stats and retro *(after v1)*

- R19.1 Stats across projects: hunks accepted without an edit, comments by tag and category, review time per hunk, rules added and reverted.
- R19.2 A `stile-retro` skill reads the stats and selected logs and proposes changes to rules and skills. Nothing is applied automatically.
- R19.3 You run it by hand or on a schedule, every one to two weeks.
- R19.4 It acts only on repeated evidence, with the F18 thresholds. One-off preferences and nits stay in the log.

### F20. Skills

`stile-protocol` is the only skill. It holds short rules, a table of the commands and how to set up; the glossary and the code rules live in the binary. `stile init` writes it to `.agents/skills/stile-protocol/`, where other agents look, and links `.claude/skills/stile-protocol` to it. It never overwrites a copy: it says when one is older than the build or edited, and `stile init --update-skill` replaces it and keeps the old one in the git directory (`stile-replaced/`). **After v1:** skills for the retro (F19), for rule changes (F18) and for drafting a config (F5).

### F21. Privacy and retention

- R21.1 All data stays local. The daemon makes no outbound network calls.
- R21.2 **After v1:** old session logs and pins are pruned after a set time (180 days). A session that is neither applied nor archived is never pruned.
- R21.3 **After v1:** `stile purge` removes a project's data after confirmation.

---

## 6. Architecture

```
  browser tabs (React)                       your checkout
        │  HTTP /api, SSE /api/events              ▲
        ▼                                          │ Apply
┌────────────────────  stile daemon (Go)  ─────────┴────────┐
│ projects · sessions · hunks · reviews · accept · apply    │
└───▲──────────────────────────┬────────────────────────────┘
    │ HTTP /api                │ git CLI
┌───┴───────┐          ┌───────▼──────────────────────┐
│ stile CLI │◄─ shell ─│ session worktree             │
└───────────┘  (agent) │ + shadow branch stile/<id>   │
                       └──────────────────────────────┘
```

| Part | Responsibility | State it holds | When it fails |
|---|---|---|---|
| Daemon | Serves the page and the API | Locks and open streams only | A restart loses nothing saved, and a crash during Apply leaves your branch untouched or fully applied |
| Session files | Titles, explanations, reviews, accepts | JSON files (7.1) | The session stays listed and says what is wrong, with Repair or Remove |
| Git layer | Worktrees, diffs, pins, Apply | Repo objects and refs | git's message is passed on. There is no time limit yet (**v1**, C1) |
| CLI | Calls the daemon over HTTP | None | No daemon: it starts one. A daemon of another build: exit 1, and it says to run `stile open` |
| Agent and skill | All reasoning | The agent's own chat | Its state becomes stopped within seconds; if its process is unknown, the page shows it as quiet (**v1**, D3 and D4) |
| Page | Shows and collects input | Settings in the browser, drafts in the daemon | A refresh is safe |

---

## 7. Data design

### 7.1 Files

```
~/.local/share/stile/projects/<project>/
  project.json                  id, name, path, opened_at
  sessions/<session>/
    session.json                id, title, brief, branch, base_commit, worktree, created_at
    annotations/<sha>.json      hunk id → why, alt_rejected, order
    accepted.json               commit sha → accepted hunk and file change ids
    reviews/draft.json          unsent comments and overall note
    reviews/<n>.json            a submitted review, its replies and closing summary
    activity.json               working or idle, note, times, the agents at work
    applied.json                branch, its commit before, the new commits
  worktrees/<session>/          the git worktree
  removed/<session>/            a damaged session's files after Remove
~/.local/state/stile/
  daemon.json, daemon.log       pid and port; log
<repo>
  stile.toml, .agents/skills/stile-protocol/, .claude/skills/stile-protocol (link)
  .git: stile.projectId, stile/<session> branches, refs/stile/<session>/{review-<n>,crash}
```

`XDG_DATA_HOME` and `XDG_STATE_HOME` move the first two. Each JSON file under `projects/` is replaced whole, by a temporary file and a rename.

After v1, the event log (F17) adds one append-only file per session. Whether it needs an index is decided then.

### 7.2 Ids and invariants

- Session: `<title-slug>-<6 hex>`. Project: 16 hex. Hunk: 8 hex from its content. Comment: `c<n>`. Review: `<n>`.
- I2. Your working tree and branches change only through Apply. The agent writes only inside the session worktree.
- I4. Nothing is applied until every hunk and every file change is accepted.
- I5. A submitted review never changes, except for the agent's replies and its closing summary.

---

## 8. Interfaces

### 8.1 Agent commands

`stile help` has the full table and `stile help <command>` the details.

| Command | For |
|---|---|
| `stile status` | the project, the session, its brief, pending reviews, and whether work was left unfinished |
| `stile handover` | taking over from an agent that died or left work unfinished |
| `stile work start`, `stile work done` | telling the page the agent is working or idle, and learning of another live agent |
| `stile brief` | what the human asked for and why |
| `stile hunks`, `stile annotate` | a commit's hunks and their explanations |
| `stile review`, `stile review reply`, `stile review done` | reading, answering and closing a review |
| `stile base set` | starting the session from another commit |
| **v1:** `stile sync` (H3, H4) | finishing a rebase that Stile started. The name is a proposal |

### 8.2 HTTP API and live events

The page and the CLI use the same API. The routes and the event stream are in [`../handoff.md`](../handoff.md), "Daemon invariants".

### 8.4 Human commands

`stile init` sets up a repo, `stile open [--resume]` opens the page, `stile doctor` checks git, and `stile serve` is the daemon in the foreground. Creating a session, submitting a review and Apply are on the page only. There is no `stile new`, `stile apply` or `stile mcp`.

### 8.5 Configuration

`stile init` writes `stile.toml` with a `[project]` name and nothing else. After v1, F5 and F18 add:

```toml
[setup]
commands  = ["pnpm install --frozen-lockfile"]
link      = ["node_modules"]
copy      = [".env.local"]
retrigger = ["pnpm-lock.yaml"]
timeout   = "5m"

[[checks]]
name     = "typecheck"
cmd      = "pnpm tsc --noEmit"
timeout  = "2m"
required = true

[rules]
paths = ["CLAUDE.md", ".claude/rules/**"]
```

UI settings (theme, motion, code font, keys, layout) live in the browser. `STILE_PORT` sets the port.

---

## 9. Setup

Installing and the first run are in the [README](../README.md).

- Needs Go 1.26, git 2.40, and Node with pnpm to build the page.
- Go: the standard library only. Web: Vite, React, TypeScript and TanStack Router. A library is added when a screen needs it, after the owner has chosen it.
- `make web`, `make build` and `make install`. The page is embedded in the binary, so it is built first.
- After v1: prebuilt binaries and a macOS check.

---

## 10. Project

### 10.3 Security

The daemon binds `127.0.0.1` and has no authentication, so any program on the machine can call it. Requests with a body must be `application/json`, which stops a web page from posting with a simple cross-origin request. Project and session ids are checked before they become paths. Every request must name `127.0.0.1` or `localhost` as its Host, which stops DNS rebinding, and a request that another site's page makes (`Sec-Fetch-Site`) is refused unless it opens Stile as a page of its own, which stops framing. After v1, setup and check commands run only after you approve them (R5.3).

### 10.4 Risks

| Risk | Mitigation |
|---|---|
| The agent ignores the protocol | A short skill, errors that say what to do next, and flags on the page for what is missing |
| Review fatigue | Small hunks, step mode, reading order, and one accept per generated file (v1) |
| An agent dies mid-task | Handover (v1) |
| Parallel sessions clash | Overlaps and conflicts shown before Apply, and bring up to date (v1) |
| Two changes merge cleanly and are wrong together | The page says so (v1); checks after v1 |
| A fresh worktree lacks dependencies | The agent installs them; setup commands after v1 |
| Noisy tags | Only humans tag, plus the evidence gate and revert (after v1) |

### 10.5 Owner decisions and open questions

The numbers are fixed, because other files refer to them.

1. `stile.toml` is committed in the repo, because worktrees only contain committed files. Open: repos you do not own, where a per-user copy would need a way into the worktree.
2. Open: the grouping distance (8 lines) and the size cap (40) are guesses. Tune them from use.
3. Dropped with directives.
4. Open: should the agent be able to attach notes to single steps, or is the why per hunk enough?
5. Settled in the build: CSS and browser view transitions, no motion library.
6. (2026-12-20) `stile base set <ref>` refuses when the shadow branch has commits of its own, when the worktree has uncommitted changes (the move is a `reset --hard`), or when the worktree is not on the shadow branch.
7. (2026-12-20) No authentication and no token. Stile is a local-only tool; the daemon binds `127.0.0.1`, and the page and the agent commands call the API with no credentials.
8. (2026-12-20) The agent and its harness make the plan and the subtasks, taught by the skill, and add them to Stile with `stile` commands. Stile does nothing to them beyond create, read, update and delete. It shows them on the page so a human can understand the work, `stile status` returns them, and a further command reads them in full. A session with no plan still shows hunks. Not built, not scheduled.
9. (2026-12-20) Sessions start from HEAD of the main checkout. There is no `base_branch` setting.
10. (2026-12-20) Code is delivered for comprehension. The work is split into subtasks, each subtask is completed as hunks, the hunks are reviewable steps, and their order is the order in which the edits are most understandable. The skill and `stile help guide` follow this.
11. (2026-12-20) Stile is not loaded automatically, by design. A user who wants an agent to know about it without naming it adds a line to their own `CLAUDE.md`. Session creation writes no file for this. (Measured: with no skill, Haiku did not run `stile` in 10 of 11 runs.)
12. (2026-12-20) The agent sets the reading order of hunks. `stile annotate` can give each an order number, and hunks without one keep git's order. It takes flags for one hunk and a JSON array on stdin for many.
13. (2026-12-20) The review loop is simple and forward only. The human comments on a hunk or one line, plus an overall note, and presses Submit for revision. Every comment applies to the whole diff, with no anchors or scopes, and the agent asks its questions in its own session. Work is fix-forward commits only, and each submit pins the code reviewed as a git ref, so that the human can go back to each stage. The human can mark hunks accepted. Built, except moving through the stages on the page.
14. (2026-12-21) The page shows whether the agent is working. The agent reports it with `stile work start [--note]` and `stile work done`, and other agent commands count as a sign of life. An agent that stays silent for 15 minutes is shown as quiet, never changed by the daemon. With no project, the page shows every registered project, most recently active first. Automatic agent hooks for this are not wanted.
15. Resolved by the owner (2026-12-24), for v1; `docs/ROADMAP.md` has the order and `TODO.md` ticks what is built:
    - A stable v1 comes first. Pull request review, more agents, direct edits and checks are ordered only after it.
    - v1 has to work with Claude Code. The skill is also installed where other agents look, but testing them comes later.
    - Agent commands start the daemon when none is running. They never replace one of another build (R1.4).
    - Stile never starts an agent. When one has died, the page says so, gives commands to copy, and warns that continuing an old chat may cost more tokens than starting fresh.
    - A new agent may be pointed to the dead agent's chat log. Stile never copies or parses it.
    - A second agent in a session is warned, then allowed. Separate sessions are preferred.
    - A generated file or lockfile takes one accept per file.
    - Archiving after Apply is offered, never automatic.
    - A session behind `main` that still applies cleanly may be applied without a rebase. A rebase is one click per session, never automatic, and only when the agent is done working.
    - After a rebase the agent re-checks its work. Until it has, Apply warns but is not blocked.

### 10.6 Key decisions

| Decision | Choice | Reason |
|---|---|---|
| Name | stile | The gate between agent and codebase |
| Who writes code | The agent edits and commits in the worktree; Stile derives hunks | Agents are unreliable at writing diffs |
| Turn model | Turn-based, no blocking waits | Blocking calls time out and die with the terminal |
| Source of truth | JSON files per session, plus git. After v1, an append-only event log | Readable without Stile |
| Data location | `~/.local/share` and `~/.local/state` | No repo pollution, and later stats can span projects |
| Project identity | A random id in the repo's git config | Survives a move, works in a repo with no commits, and separate clones are separate projects |
| Agent interface | The `stile` CLI taught by the `stile-protocol` skill; no MCP | No approval prompt, works with any agent that has a shell, and the human types the same commands |
| Session | A title and an agent-written brief | The objective, tier and traceability check were over-engineering, but without the brief nothing tied the commits together |
| Step granularity | Change blocks merged within 2 lines | The smallest meaningful unit, computed in the browser |
| Rule changes (after v1) | The agent decides, with an evidence gate and revert | Autonomy with audit |
| Self-improvement (after v1) | Selective, from repeated human-tagged mistakes; the log stays full | Select when changing something, not when recording |
