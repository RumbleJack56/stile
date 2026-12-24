# Stile: Product Requirements Document

*Review the code before it crosses the fence.*

Status: **Revised** · Version 1.1 · 2026-12-20 · Owner: Ujjwal (v1.0 was locked on 2026-12-13)

**Changes in 1.1.** The owner made these decisions while building. They override the v1.0 wording, and the text below has been updated to match. `docs/ROADMAP.md` lists the next slices and `handoff.md` records what is built; this document stays the destination, not a task list.

- No objective and no tier: a session has a title (typed by the human) and a brief (one to three sentences the agent writes with `stile brief`: what was asked and why). There is no traceability check; the brief is context for the reader, and each commit body carries the why of its step (owner, 2026-12-20).
- No MCP server: the agent uses the `stile` CLI, taught by the `stile-protocol` skill.
- No `stile new` and no path argument on `stile open`: a session is created by typing a title in the web UI.
- Session ids are `<title-slug>-<6 hex>`. The project id is a random id kept in the repo's git config.
- The CLI is `stile`, `init`, `open`, `status`, `doctor`, `serve` and `help`. Apply is a button in the web UI, not a command.
- `stile.toml` and the skill are committed in the repo, because session worktrees only contain committed files.
- No authentication and no token: Stile is a local-only tool (10.5 item 7).
- The agent makes the plan and the subtasks and adds them through the CLI; Stile stores, shows and returns them and does nothing else to them (10.5 item 8).
- Sessions start from HEAD, and `base_branch` is gone from `stile.toml` (10.5 item 9).
- Code is delivered for comprehension: subtasks complete as hunks, in the order that is easiest to understand (10.5 item 10).
- Stile is not auto-loaded in an agent; users who want that add a line to their own `CLAUDE.md` (10.5 item 11).

---

## 1. Purpose

**The problem.** Agents write code faster than people can understand it. Large diffs get skimmed, redirecting an agent mid-task is costly, and the corrections a human makes are lost instead of improving the agent.

**What Stile is.** A local review tool between a coding agent and your codebase. The agent works in an isolated git worktree. Stile presents that work as a sequence of small, explained changes that you step through forward and backward, review like a GitHub PR (multiple comments, suggestions, direct edits), and send back to the agent. Your real branch changes only when you press Apply. Everything you change is logged, so rules and skills can later be improved from repeated mistakes.

**The loop**

1. You create a session with a title and describe the work to the agent in your harness. It researches, plans a subtask tree, and an adversarial reviewer challenges the plan.
2. You review and edit the plan.
3. For each subtask the agent writes code in the session worktree and explains every change.
4. You step through the changes in very small segments, then comment, suggest or edit directly, and submit one review.
5. The agent revises from that review, including direction changes for future subtasks.
6. You apply approved subtasks to your branch.
7. Everything you changed is logged. Periodically, rules and skills are improved, but only from repeated, human-confirmed mistakes.

**What Stile is not.** It is not an agent or a harness: agents, subagents, rules and skills run in your harness. It is not a chat UI, a code host, or a multi-user product.

**Principles**

1. Comprehension is the bottleneck, so the unit of work is sized for a human.
2. The human's version of anything is ground truth.
3. Deterministic work (git, checks, applying suggestions, stats) is done by code, not by a model.
4. The log is full and append-only, and live state is rebuildable from it plus git. Selectivity belongs to self-improvement, never to the log.
5. Your working tree is touched only by an explicit Apply.
6. Small surface: no harness, no chat UI.
7. Review should feel fluid: keyboard-first, animated with purpose, usable full page or in a narrow panel.

**Goals**

- Per-change explanation and step-through review of agent work.
- GitHub-style review that redirects the agent, including future direction.
- Several concurrent sessions across several projects.
- Capture of every human correction. Rules and skills change only from repeated, human-tagged mistakes.
- Keyboard-first, animated UI for full page and narrow side panel.
- One self-contained Go binary.

**Non-goals (v1):** running agents or a chat UI; multi-user or hosted mode; Windows; language-aware analysis; any automatic rule or skill change without audit.

**Success measures**

- Share of hunks approved without edit trends up.
- Stale false positives (cleared by you as "still valid") under 25%.
- Rules reverted after being added under 20%.
- Under 5 minutes from creating a session to the first reviewable subtask.
- Step transition computes in under 16 ms and animates at 60 fps. The full review loop works at 360 px container width.

---

## 2. Assumptions

- Single user, local machine, Linux and macOS.
- The harness is Claude Code behind an adapter. Every CLI flag and hook API named here must be verified against current docs before it is built on.
- The agent edits files in the session worktree with its normal tools and runs checks there. Stile commits each subtask and derives the hunks itself. The agent never hand-writes diffs.
- Session data lives under `~/.local` (XDG), not in the project.

---

## 3. Concepts

| Term | Definition |
|---|---|
| Project | A git repository, keyed by a random id kept in its git config (`stile.projectId`). The path is a mutable attribute. |
| Session | One task: a title, one worktree, one shadow branch, one event log. |
| Subtask | A step in the plan. Maps to exactly one commit on the shadow branch. |
| Revision | A new version of a subtask commit, made by the agent or the human. |
| Hunk | One reviewable unit of change in one file, with its why and alternatives rejected. Derived by Stile from the subtask commit, never written by the agent. Built from one or more git hunks: git hunks in the same file within 8 lines are grouped and groups over 40 lines are split (R3.2). |
| Step | The smallest change block inside a hunk (a `git diff -U0` block). The unit you move through in step mode. |
| Review | An atomic bundle of draft items, submitted once. |
| Item | One review entry: comment, suggestion or direct edit. |
| Thread | A conversation anchored to a hunk, a subtask or the plan. |
| Scope | What an item applies to: this hunk, this subtask, or future. |
| Tag, category | Human labels on an item. Tag: `mistake`, `preference`, `nit`. Category: naming, error-handling, structure, scope-creep, testing, performance, security, API design, style, other. |
| Directive | A future-scoped item that becomes standing context for the remaining subtasks. |
| Stale | A subtask whose inputs changed, so its commit may no longer be valid. |
| Event | One append-only log record. |
| Turn | One agent invocation. The agent ends its turn when it is waiting on you. |
| Apply | Moving approved subtasks from the shadow branch onto your real branch. |
| Shadow branch | `stile/<session>`: the branch the agent commits on. Your real branch changes only through Apply. |
| Worktree | A separate checkout of the shadow branch where the agent works, under `~/.local/share/stile/projects/<project>/worktrees/<session>/`. One writer at a time (worktree lock). |
| Base commit | `base_commit`: the commit the shadow branch started from, which is HEAD of the main checkout when the session was created. `stile base set` can move it. |
| Plan | The tree of subtasks with their `depends_on` links, reviewed at the plan review gate before code is written. |
| Plan review gate | The pause after planning where you edit and approve the plan (F14). |
| Git hunk | One hunk of raw `git diff` output. A hunk (above) is built from one or more of these. |
| Oversized | A single git hunk longer than `review.max_hunk_lines`. It must be split or waived with a logged reason. |
| Why, alt_rejected | The agent's explanation of a hunk, and the real alternative it rejected. A subtask is not reviewable until every hunk has a why. |
| Fingerprint | A stable id for a hunk (file plus a hash of its normalised changed lines), used to anchor threads across revisions. |
| Check | A command from `stile.toml` run in the worktree after each subtask commit, such as a typecheck or the tests. Results are stored per revision. |
| Queue | The ordered list of actions `stile status` returns for a turn: `fix_setup`, `address_review`, `replan`, `revise_stale`, `design_next`, `await_human`. The agent follows it and ends its turn when it is empty. |
| Capability | An action the agent needs from Stile (section 8.1). Each becomes a `stile` CLI command when built. |
| Anchor | Where an item attaches: subtask revision, file, line range and side. |
| Outdated | A thread flag: the lines it was anchored to changed in a later revision, so it stays tied to the old revision. |
| Restack | Re-applying later subtask commits on top of a rewritten earlier one, stopping at the first conflict. |
| Worktree lock | The rule that only one writer (the agent, you editing, or Stile) touches a worktree at a time. |
| Correction pair | For a human revision: the agent's version and the final version, kept as commit references. |
| Verdict | What you decide when you submit a review: approve, request changes or comment only. |
| Rule, evidence gate | **Rule**: an instruction file of the harness (`CLAUDE.md`, a rules directory) that Stile gates and audits. **Evidence gate**: the check that a rule change cites enough distinct, human-tagged `mistake` events across enough sessions. |
| Driver, adapter | The optional (M4) headless runner that starts agent turns automatically. The adapter is the harness it drives. |
| Archive | Removing a session's worktree and branch while keeping its log and shadow commits until retention expires. |
| Skill | A harness instruction file. `stile-protocol` tells the agent how to use Stile. |

---

## 4. Feature list

| ID | Feature | Milestone |
|---|---|---|
| F1 | Daemon and project registry | M0 |
| F2 | Sessions and worktrees | M0 |
| F3 | Change ledger: subtasks as commits, derived hunks, annotations | M0 |
| F4 | Agent CLI | M0 |
| F5 | Setup and checks | M1 |
| F6 | Web UI shell | M1 |
| F7 | Step mode | M1 |
| F8 | Keybinds | M1 |
| F9 | Motion and responsive layout | M1 |
| F10 | Review: comments, Submit for revision, replies, stages, accepted hunks (suggestions and direct edits queued) | M2 to M3 |
| F11 | Turn protocol | M2 |
| F12 | Forward-only work, pinned review stages | M2 |
| F13 | Staleness (dropped) | |
| F14 | Plan review gate | M2 |
| F15 | Apply | M3 |
| F16 | Harness driver *(opt-in, deferred)* | M4 *(opt-in)* |
| F17 | Event log, tags and categories | M0 (log), M5 (tags) |
| F18 | Rules gate and feed | M5 |
| F19 | Stats and retro | M5 |
| F20 | Plugin: agents and skills | M0 to M5 |
| F21 | Privacy and retention | M6 |

---

## 5. Detailed requirements

### F1. Daemon and project registry

One daemon per machine serves all projects and sessions.

- R1.1 `stile open`, run inside the repo, registers it, starts the daemon if it is not running, and opens the browser at `/p/<project>`. A running daemon is reused. Bare `stile` does the same; `stile init` does the same without opening a browser and also writes `stile.toml` and the skill.
- R1.2 Project identity is a random 16-hex id created on first use and stored in the repo's local git config (`stile.projectId`). A moved repo keeps its id and its path is updated on the next `stile open` (a confirmation is planned, not built).
- R1.3 Runtime info (pid, port) is written to `~/.local/state/stile/daemon.json`. The daemon binds `127.0.0.1` only and has no authentication and no token: Stile is a local-only tool (owner decision, 2026-12-20).
- R1.4 The daemon reports its version in the `Stile-Version` header of `GET /health`. The version is a hash of the stile executable, so every build has its own and identical copies share one. `stile open` and `stile init` replace a running daemon of a different version. Agent commands never start or stop a daemon: against one of a different version they fail with a message saying to run `stile open`.

### F2. Sessions and worktrees

- R2.1 Creating a session (a title typed in the web UI, `POST /api/projects/{id}/sessions`) creates the shadow branch `stile/<session>` from HEAD of the main checkout and a worktree under `~/.local/share/stile/projects/<pid>/worktrees/<session>/`. The session id is `<title-slug>-<6 hex>`. It records the title and `base_commit` in `session.json` (the skill-version hash and adapter come later), then runs setup (F5) once that exists. The agent can move `base_commit` with `stile base set <ref>` (built): the daemon resets the shadow branch and the worktree to that commit, and refuses when the shadow branch has commits of its own, when the worktree has uncommitted changes, or when the worktree is not on the shadow branch. The guard is confirmed by the owner.
- R2.2 One writer per worktree at a time: the agent during a turn, the human during a direct edit, Stile during restack or apply. UI edits are refused with a clear message while the agent holds the lock. Drafting comments and suggestions is always allowed.
- R2.3 Archiving removes the worktree and the visible branch, keeps the log, and keeps the shadow commits alive under `refs/stile/<session>/` until `retention_days` expires, so correction-pair references stay valid.
- R2.4 Several sessions can be open in several browser tabs. Each tab holds its own SSE stream.

### F3. Change ledger

- R3.1 Each subtask is one commit on the shadow branch, stacked in plan order.
- R3.2 On `commit_subtask`, Stile derives hunks from the commit diff. Git hunks in the same file within 8 lines are grouped. Groups over `review.max_hunk_lines` (default 40) are split at git-hunk boundaries. A single git hunk over the limit is flagged `oversized`. Built (`internal/ledger`): one `git show -U4` of the commit, because git itself merges changes at most 8 unchanged lines apart when it is given 4 lines of context; a hunk's size is its changed lines plus the unchanged lines between them, without the outer context; `review.max_hunk_lines` is not configurable yet.
- R3.3 Every hunk gets a stable fingerprint (file plus a hash of the normalised changed lines), used to anchor threads across revisions. Built (`internal/ledger`): the id is the first 8 hex characters of the sha256 of the file and the changed lines (a kind marker plus the text with trailing whitespace trimmed; context lines and line numbers are left out, so an id survives a hunk moving), with `-2`, `-3` added to the later ones when two hunks of one commit are identical.
- R3.4 A subtask cannot become `ready_for_review` until every hunk has a `why`, and every oversized hunk is split or waived with a logged reason.
- R3.5 Hunks within a subtask are ordered for comprehension: the order in which the edits are easiest to understand, and not by file path (owner decision, 2026-12-20; see 10.5 item 10). The agent sets that order (10.5 item 12, resolved): `stile annotate` gives each hunk an order number, hunks with one come first in ascending order and the rest follow in git's order. Built. The `review.order` globs (default: types and contracts, then logic, then wiring, then tests) remain only a possible fallback.
- R3.6 Revisions never overwrite earlier ones.
- R3.7 A commit (subtask) has a recommended size of about 250 changed lines (added plus removed), set by the owner on 2026-12-20 as a guess to tune. It is advice to the agent (in `stile help guide`) and a flag on the commit in the UI, never a block: a feature can need more, and the size of a commit is not known in advance. Any commit on the shadow branch can be opened on its own, with its hunks, whoever made it.

### F4. Agent CLI

The agent drives Stile only through the `stile` command in its shell. There is no MCP server (owner decision: no approval prompt, it works with any harness that has a shell, and the human types the same commands).

- R4.1 The `stile-protocol` skill, installed in the repo by `stile init`, teaches the agent when and how to run `stile`.
- R4.2 Every agent-facing command prints data to stdout, offers `--json` where the output is structured, and reports a failure as `stile <command>: <message>` on stderr with exit 1 (usage errors exit 2). Every error says what to do next. Pipes and combined commands are allowed.
- R4.3 The session is found from the current directory: the agent works in its worktree, so the path identifies it.
- R4.4 The binary is the manual. `stile help` prints a condensed overview: what Stile is, a table of the commands with who runs each one (agent, human, either, internal), how to start in a session, and the rules that hold for every command. `stile help <command>` and `stile <command> --help` print one command's page: usage, flags, output shapes, errors with exit codes, and an example. `stile help terms` prints the glossary and `stile help guide` the rules for writing and delivering code. They are embedded pages, read only when asked, so the always-loaded skill stays small. Help needs no repo and no daemon and changes nothing.
- R4.5 Wrong usage prints `stile <command>: <problem>`, then `usage: stile <usage>`, then `see: stile help <command>`, on stderr with exit 2. A command that takes no arguments (`init`, `open`, `serve`, `doctor`) rejects any.
- The capabilities the agent needs are listed in section 8.1. Each becomes a `stile` command when its slice is built, and the command name is decided then. Built so far: `stile status [--json]` (the project and, inside a session worktree, the session), `stile base set [--json] <ref>`, `stile hunks [--json] [--commit <ref>]` (the hunks of a commit, their ids and which still have no why), `stile annotate` (a why, an optional rejected alternative and an order for a hunk: `--hunk <id> --why <text> [--alt <text>] [--order <n>]`, or `--stdin` with a JSON array for many; all-or-nothing; explanations are stored per commit under the session), and the help system of R4.4.

### F5. Setup and checks

- R5.1 Configuration lives in `stile.toml` at the repo root (schema in 8.5). It is committed, because session worktrees are built from HEAD and only contain committed files; `stile init` prints the git command and the skill has the agent offer it.
- R5.2 Setup commands run at worktree creation and again when a `retrigger` file (such as a lockfile) changes in a subtask. `link` entries are symlinked from the main checkout and `copy` entries are copied into the worktree.
- R5.3 **The config is code execution.** You must approve a config, and any change to it, in the UI before it first runs. Approval is pinned to the content hash. The agent can only call `propose_config`.
- R5.4 Checks run in the worktree at the tip right after each `commit_subtask`, each with its own timeout. Results are stored per revision. After a restack, descendants show `unverified` until their checks are re-run at the new tip.
- R5.5 Setup failure queues a `fix_setup` action for the agent and shows in the UI.

### F6. Web UI shell

Layout at the wide tier (F9 defines the narrower tiers):

- Top bar: project switcher, session switcher with "open in new tab", agent status chip, pending-review count, Submit.
- Left: session title, research accordion, subtask tree with status chips (planned, in review, approved, changes requested, stale, applied, dropped), checks status.
- Center: the step or diff view with the hunk's why, alternatives rejected and check results.
- Right: threads, with a Rules feed tab.

Requirements

- R6.1 All view state is in the URL: `/p/:project/s/:session?subtask=&hunk=&step=&rev=`. Built so far: `/p/:project` (new session), `/p/:project/sessions` (the picker) and `/p/:project/s/:session` (the worktree path with a copy button, a list of the branch's commits and the uncommitted changes, and the chosen one's hunks as a diff; `?commit=<id>` or `?commit=uncommitted`; the hunks carry the agent's why, rejected alternative and order when it gave them). `GET /api/projects/{id}/sessions/{session}[?commit=]` returns the session, `commits_ahead`, the branch's own history since the base (`git log --first-parent`, newest first, each with its size and a `large` flag over R3.7's 250 lines), the uncommitted summary, the selected view (the uncommitted changes if there are any, otherwise the newest commit), that commit's message, its hunks and the files that have no line changes to show (binary files, mode changes, empty files). Uncommitted changes include untracked files and respect `.gitignore`; they are read through a temporary index, never the agent's own.
- R6.2 Live updates by SSE, with no reload. Built: new commits, worktree changes, annotations and review writes appear on the open session within about 2 seconds without moving the reader's place, step state or an open comment (see `handoff.md`, Live updates).
- R6.3 The diff view supports unified and split modes, collapsing unchanged context, and file navigation.
- R6.4 The UI shows whether your real branch has moved since `base_commit`.

### F7. Step mode

Review by moving through a change one very small segment at a time, forward or backward, with the code, the highlight and the explanation moving together.

- R7.1 A step is a contiguous change block derived from `git diff -U0`, with blocks no more than 2 lines apart merged. Steps are derived deterministically and are not stored.
- R7.2 Steps nest: subtask, file, hunk, step. Order follows hunk order (R3.5), top to bottom within a file.
- R7.3 Stepping forward applies the next step to the displayed code. Stepping backward reverts it. The displayed file is base content plus steps 1..n, computed in the browser with no server round trip.
- R7.4 The view shows the code at the current state with the step's lines highlighted and scrolled into view, the hunk's why and alternatives rejected pinned in view, and progress ("step 3 of 7 · hunk 2 of 5 · subtask 1 of 4").
- R7.5 Jumps: next and previous hunk, file and subtask; first unvisited step; click any mark in a gutter strip that shows every step and which ones you have visited. Visiting is display only and does not gate anything.
- R7.6 Three view modes, cycled with one key: **step** (current step focused, the rest dimmed), **diff** (unified or split), **file** (whole file at the current state).
- R7.7 Comments and suggestions anchor to the current step, a range of steps, or any selected lines.
- R7.8 A revision picker steps through what changed between revision n and n+1. Stale and outdated revisions are steppable read-only, with a banner.
- R7.9 A hunk's step data loads in one request. Long files are virtualized. Stepping stays responsive on 5,000-line files, with computation under 16 ms and rapid key repeat coalescing to the final position.

Built so far (R7.1 to R7.4, step view only): steps are derived in the browser from a hunk's lines, `j` and `k` step forward and backward (across hunks), a step bar shows "Step 3 of 7 · Hunk 2 of 5", the current step's lines are highlighted and scrolled into view, and `?hunk=&step=` (the hunk as a position for now) restores the state. Not built: R7.5's gutter strip and unvisited jumps, R7.6's diff and file modes, R7.7 anchoring, R7.8 revisions, R7.9 virtualization.

### F8. Keybinds

- R8.1 Every action in the review loop is reachable without a mouse.
- R8.2 Default keymap:

| Action | Keys |
|---|---|
| Next / previous step | `j` / `k` (also `→` / `←`) |
| Next / previous hunk | `J` / `K` (also `Shift+→` / `Shift+←`) |
| Next / previous file | `}` / `{` |
| Next / previous subtask | `]` / `[` |
| First unvisited step | `u` |
| Next / previous thread | `t` / `T` |
| Cycle view mode | `v` |
| Compare with earlier revision | `d` |
| Comment on current step or selection | `c` |
| Suggest a change | `s` |
| Direct edit (needs the worktree lock) | `e` |
| Approve / request changes on current hunk | `a` / `r` |
| Focus tree / diff / threads / rules feed / sessions | `g t` / `g d` / `g c` / `g r` / `g s` |
| Toggle side panels / zen mode | `\` / `z` |
| Search | `/` |
| Submit review | `Ctrl/Cmd+Enter` |
| Undo / redo draft item | `Ctrl/Cmd+Z` / `Ctrl/Cmd+Shift+Z` |
| Help overlay | `?` |
| Close / back | `Esc` |

- R8.3 A hint bar shows the keys available in the current context. `?` shows the full overlay.
- R8.4 Single-key shortcuts are inert while focus is in a text input or the editor, except `Esc` and `Ctrl/Cmd+Enter`.
- R8.5 Keys are configurable in `[keys]`. Browser-reserved combinations (Ctrl/Cmd+T, W, N, L, R, Tab) are never bound.
- R8.6 Marking a hunk accepted is immediate and is not part of the draft (F10 R10.7, planned).

Built (R8.1 to R8.5; the owner replaced the keymap above on 2026-12-21, so the table is the plan and this is what exists): one catalog of actions that drives the handlers, the hints, the `?` overlay and the palette; `j` `k` hunks (steps while stepping), `J` `K` files, `h` `l` commits with `H` `L` for the oldest commit and the latest changes, `s` step mode, `c` comment, `S` submit, `r` refresh, `b` `B` sidebars, `t` theme, `y` copy the start command, `g` plus `p` `n` `s` `,` `u` to go places, `/` search, `?` help; every key but `Esc` can be changed in Settings (stored in the browser, not in `[keys]`); single keys are inert while typing, while a modal is open and with Ctrl, Meta or Alt held. Commits stand in for subtasks, and `l` goes to a newer commit.

### F9. Motion and responsive layout

Motion

- R9.1 Motion communicates state change, not decoration: added lines expand and fade in, removed lines collapse, focus moves with eased scroll, panels slide and resize, SSE updates arrive without shifting what you are looking at.
- R9.2 Durations 120 to 250 ms, ease-out entering and ease-in leaving. Nothing over 300 ms on a keyboard-repeatable action.
- R9.3 `prefers-reduced-motion` is honoured. `[ui] motion = full | reduced | off` overrides it.
- R9.4 60 fps on a mid-range laptop. Animate transform and opacity only, avoid layout thrash, virtualize long lists.
- R9.5 Drafts and tags update optimistically. No spinners for waits under 200 ms.

Layout

- R9.6 Layout responds to **container** width (CSS container queries), so it works in a narrow window, a docked panel or an iframe.
- R9.7 Three tiers:
  - **Wide (1100 px and up):** three panes (tree, diff, threads).
  - **Medium (700 to 1099 px):** two panes. The tree is a collapsible drawer and threads open as a side sheet.
  - **Panel (below 700 px, down to 320 px):** a single column with a compact header (session, step progress, agent status dot, pending thread count), the step view with the why pinned above the code, tree and threads as slide-over sheets, unified view only, larger touch targets.
- R9.8 Changing tiers animates and never jumps. All keybinds work in every tier.
- R9.9 Light and dark themes, following the system setting.

### F10. Review

You review in the web page, GitHub-style, and hand the comments to the agent with **Submit for revision**. This is the model the owner chose on 2026-12-20 (10.5 item 13). It replaces the earlier threads, scopes, directives, verdicts, suggestions and anchors.

- R10.1 Drafts (comments and an optional overall note) persist server-side and survive refresh and daemon restart. A draft comment can be edited and deleted until it is submitted.
- R10.2 A comment points at a hunk or at one line of a hunk (the new side for added and context lines, the old side for removed lines). It records the commit it was written on, or `uncommitted`, and a quote of that line. No ranges and no tags yet.
- R10.3 A comment is a direction. It applies to the whole diff: the agent checks every hunk of every commit since the base, plus its uncommitted changes, against every comment. There is no scope, no anchor mapping and no outdated state. When a comment is unclear the agent asks you in its own session, not in Stile.
- R10.4 Submit creates review n (numbered 1, 2, 3 per session) atomically. It pins the code you reviewed at `refs/stile/<session>/review-<n>`: the shadow branch tip, or a commit holding your uncommitted changes with the tip as its parent when the worktree was dirty. It stores the comments with the review and empties the draft. A submit with no comments and no overall note is refused. The review is pending until the agent closes it.
- R10.5 The agent reads a pending review with `stile review` (`stile status` shows `reviews_pending`) and closes it with `stile review done --summary <text>`. Built.
- R10.6 Planned, not built (slice 2): the agent replies under each comment (`addressed` with the fixing commit, or `wont_do` with a reason), you reply, resolve and reopen, and you move through the stages (Review 1 ... Now) with `<` and `>`, seeing the code, the comments and the replies as they were at each submit, and "changes since" a review.
- R10.7 Planned, not built (slice 3): you mark a hunk accepted. Acceptance is keyed by the hunk id, so a reworked hunk is unaccepted by itself. A whole-session view (base to tip) shows how many hunks are accepted; Apply later judges that view.
- R10.8 Queued: suggestions (replacement text applied by Stile) and **direct edits** (a CodeMirror 6 editor on a worktree file, saved as a human commit; edits made elsewhere in the worktree are detected and offered as "record this"). Present the library choice first.

### F11. Turn protocol

The agent never blocks waiting for you. It ends its turn when it is waiting.

- R11.1 At the start of every turn the agent runs `stile status --json`. Stile returns `queue`, an ordered list of actions computed deterministically (today it returns only the project; the queue is planned):
  1. `fix_setup`
  2. `address_review <review_id>` (today `stile status` shows `reviews_pending`)
  3. `replan <subtask_ids>` (you edited the plan)
  4. `revise_stale <subtask_ids>`
  5. `design_next <subtask_id>`
  6. `await_human` (queue empty: end the turn)
- R11.2 Directives are included in every `get_status` until withdrawn.
- R11.3 Without the driver, you type a short continue message in the harness after submitting. With the driver (F16), submit starts the next turn automatically.

### F12. Forward-only work

- R12.1 The agent never rewrites history: no amend, squash, rebase or reset. To change something it made, it commits a new change after it (the guide and the skill say so). A changed hunk has a new id, so it needs a new why, and an earlier annotation is never disturbed.
- R12.2 Each submitted review pins the code you reviewed (R10.4), so every stage of the work stays viewable and diffable in git. This replaces `begin_revision`, restack and anchor mapping.
- R12.3 Shadow commits are made by the agent with plain git. Stile never creates commits on the shadow branch, except the pinned snapshot commits under `refs/stile/`, which are not on the branch.

### F13. Staleness *(dropped)*

Dropped by the owner on 2026-12-20 (10.5 item 13). With forward-only work there is no rewrite to restack and no thread to mark outdated or stale. The agent checks the whole diff against each comment (R10.3). A change on the human's real branch after `base_commit` is still shown by Apply (F15), which is the only place it matters.

### F14. Plan review gate

- R14.1 After the planner and the adversarial reviewer finish, the session pauses at `plan_review`.
- R14.2 You can edit the tree: add, delete, reorder, split, rename, change dependencies, and comment on nodes. Submitting yields `replan` actions in the queue.
- R14.3 The adversarial report (reuse misses, speculative abstractions, the smaller alternative) and Stile's deterministic metrics (planned files, estimated new dependencies) display above the tree.

### F15. Apply

- R15.1 Apply works on approved subtasks whose dependencies are applied or included, in plan order. Stale subtasks cannot be applied.
- R15.2 Two modes: **commits** (cherry-pick onto the current branch of the main checkout) and **branch** (leave `stile/<session>` rebased onto the target for a PR).
- R15.3 Preconditions: the files touched must be clean in the main working tree. If your branch moved, Stile rebases first. A conflict aborts cleanly and marks the affected subtasks stale.
- R15.4 Decided 2026-12-20: Apply keeps each commit's own message and uses `git cherry-pick -x`, which names the shadow commit; no `Stile-Session` or `Stile-Subtask` trailers (subtasks are commits now).
- R15.5 Apply never force-pushes and never rewrites existing history. Git hook behaviour on the apply path is verified in M3, not assumed.

### F16. Harness driver *(opt-in, non-default; deferred to M4)*

By default (`adapter = "manual"`), Stile connects to your interactive Claude Code harness in the session worktree (`F4`, `F11`). The headless driver (`adapter = "claude-code"`) is an optional automation mode deferred to M4:

- R16.1 The driver spawns the harness headless per session, with resume, structured streaming output, the session worktree as its working directory (which identifies the session to `stile` commands), and a fixed tool allowlist. Flags are verified against current docs.
- R16.2 A new turn starts on `review.submitted`, on a submitted plan, or on a free-text nudge from you (stored as a future-scoped directive). One turn runs per session at a time; triggers during a turn are queued.
- R16.3 Adapter interface: `Start`, `Resume`, `Stream`, `Cancel`. One adapter in v1.
- R16.4 The UI shows working, awaiting review or errored, a Cancel button, and a collapsed log tail. There is no chat UI.
- R16.5 The allowlist is: read tools; edit and shell tools restricted to the session worktree; web access for research; the `stile` command.

### F17. Event log, tags and categories

The log is **full and append-only**. Nothing is filtered at write time. Selection happens later, in self-improvement (F18, F19).

- R17.1 Every change to the work, the plan, the review state or the rules produces an event. Human edits carry before and after commit references, not duplicated text. UI-only state (navigation, keypresses, visited marks, undrafted drafts) is not a change and is not logged.
- R17.2 Tags come only from you: `mistake`, `preference`, `nit`. Stile never infers them. An optional category accompanies a tag, because clustering mistakes into rules needs it.
- R17.3 Events include the skill-version hash active in the session, and enough context to cluster later: language, path, subtask id.
- R17.4 `hunk.reviewed` events record your verdict and dwell time.

### F18. Rules gate and feed

Rules live in the harness (for example `CLAUDE.md` or a rules directory). Stile only gates and audits changes.

- R18.1 The agent may change rules at its own discretion, but only through `apply_rule_change(path, content_or_patch, rationale, evidence_event_ids)`. Stile writes the file (only inside `[rules].paths`), saves a backup, and logs `rule.applied`.
- R18.2 **Gate:** the evidence ids must exist, be distinct, be tagged `mistake`, and span at least `evidence_min_tasks` sessions with at least `evidence_min_events` events (defaults 2 and 3). Otherwise the call is rejected with the reason.
- R18.3 Stile cannot check that the evidence shows the same pattern. You review the feed.
- R18.4 Changes apply immediately and are reviewable afterwards in the Rules feed, with one-click revert (restores the backup and logs `rule.reverted`).
- R18.5 Stile hashes rule paths at session start and end and flags any change not matching a logged `rule.applied` as an unreported rule change.

### F19. Stats and retro

- R19.1 `stile stats --since 14d --json [--project]` aggregates across projects: hunks approved without edit, edit distance between proposed and final, comments by tag and category, adversarial findings you overrode, stale rate and false-positive rate, median review time per hunk, rules added and reverted.
- R19.2 The `stile-retro` skill reads the stats plus selected raw logs and writes a proposal: suggested diffs to the plugin's agents and skills. Nothing is auto-applied.
- R19.3 Run it manually or as a scheduled task every one to two weeks.
- R19.4 **Selectivity lives here.** The retro and rule changes act only on patterns with repeated evidence from human-tagged `mistake` items, using the F18 thresholds. One-off preferences, untagged corrections and nits stay in the log and in stats but never trigger a modification.

### F20. Plugin: agents and skills

All of these run in the harness.

| File | Role | Contract |
|---|---|---|
| `skills/stile-protocol` | The protocol | Rules below |
| `agents/researcher` | Parallel research | A brief of at most 10 rules, each with source and confidence. For each rule, find at least one precedent in the repo, or state there is none. Repo precedent wins over web advice unless you override it |
| `agents/planner` | Subtask tree | Each subtask lists `depends_on`. About 8 subtasks at most |
| `agents/plan-reviewer` | Adversarial review | A different model from the planner. Checks reuse (must search the repo), speculative generality and new dependencies. Must propose a smaller alternative and say why the plan beats it. Reports via `post_plan_review` |
| `agents/implementer` | Subtask execution | Edits only in the worktree, one concern per subtask, runs checks, annotates every hunk |
| `skills/stile-rules` | Rule steward | When and how to call `apply_rule_change`; threshold awareness |
| `skills/stile-setup-draft` | Config drafting | Inspect lockfiles, Makefile and CI config, then propose `stile.toml` |
| `skills/stile-retro` | Periodic improvement | F19 |

Protocol rules

1. Run `stile status --json` first on every turn and follow `queue` in order once it exists.
2. Never edit outside the session worktree.
3. Treat your revision of anything as ground truth and never revert it.
4. One concern per subtask. Every hunk gets a `why`, and an `alt_rejected` where a real alternative existed.
5. End the turn on `await_human`.
6. Propose a rule change only when the F18 gate would pass.

Built so far: only `stile-protocol` exists. It is lean (about 3 KB, owner request): a short list of one-line rules, a table of the commands, a few one-line rules for writing and delivering code, and how to set up. The glossary and the full code rules live in the binary (`stile help terms`, `stile help guide`). `stile init` copies it into the repo's `.claude/skills/stile-protocol/` (never overwriting an existing copy). There is no plugin package and no user-level install, and the agents and the other skills are deferred.

### F21. Privacy and retention

- R21.1 All data stays local. The daemon makes no outbound network calls.
- R21.2 `retention_days` (default 180) prunes old session logs and archived shadow refs on daemon start. Sessions not yet applied or archived are never pruned.
- R21.3 Logs contain code deltas and review text. `stile purge <project>` removes all of a project's data after confirmation.

---

## 6. Architecture and moving parts

### 6.1 Components

```
                  ┌────────────────────────── browser tabs ───────────────────────────┐
                  │  React SPA (Vite): tree · step/diff · threads · editor · rules     │
                  └───────────────┬──────────────────────────────▲───────────────────┘
                            HTTP /api                          SSE /api/events
                                  ▼                              │
┌─────────────────────────────────────────  stile daemon (Go)  ──────────────────────────────────────────┐
│  http server │ event bus │ ledger (jsonl + sqlite index) │ gitx (worktree, restack, apply) │ checks    │
│  setup runner │ staleness engine │ review engine │ driver │ rules gate │ stats │ fsnotify watcher      │
└───────▲───────────────────────────────▲──────────────────────────────────────────┬──────────────────┘
        │ HTTP /api                     │ spawns / resumes                          │ git CLI
┌───────┴────────┐              ┌───────┴────────┐                         ┌────────▼─────────┐
│ stile CLI      │◄── shell ────│  agent harness │ edits files in ────────►│ session worktree │
│ (per agent)    │              │  (Claude Code) │                         │ + shadow branch  │
└────────────────┘              └────────────────┘                         └──────────────────┘
```

### 6.2 Moving parts

| Part | Owner | Responsibility | State it holds | Failure behaviour |
|---|---|---|---|---|
| Daemon | stile | Serves everything and owns locks | Locks, SSE clients | Restart is safe: state reloads from JSONL and git; locks reset; a running driver turn is reported `errored` |
| Event log | stile | Source of truth | `events.jsonl` per session | A torn last line is truncated on load |
| SQLite index | stile | Fast queries | Derived tables | Corrupt: delete and rebuild from logs and git |
| Git layer | stile | Worktrees, commits, restack, apply | Repo objects | Error surfaces as session `errored` with git stderr; mutating commands are never auto-retried |
| Setup and checks runner | stile | Prepare worktree, run checks | Run results per revision | A timeout marks the check `timed_out`, not failed |
| Staleness engine | stile | Mark and clear stale | Stale marks | Heuristic false positives are cleared by you |
| Agent CLI | stile | `stile` commands call the daemon over HTTP | None | Daemon down: the command exits 1 and says to ask the human to run `stile open` |
| Driver | stile | Spawn and resume the harness | Child process, turn state | Crash: session `errored`, resume available |
| Agents and skills | harness (plugin) | All reasoning | None in stile | Protocol breaks are caught by validation in `submit_for_review` |
| UI | browser | Render and collect input | Drafts live server-side | Refresh is safe |

### 6.3 Session lifecycle

```
created   ─► researching ─► planning ─► plan_review ─► implementing ─► awaiting_review ─► done
                │                            ▲  ▲            │   ▲              │
                │                            │  └─ replan ───┘   └ agent_working ◄─ review.submitted
                └───────────────────── errored (any failure) ─► resume
```

### 6.4 One turn

1. Submit (or creating a session) triggers a turn (driver) or you type continue (manual).
2. The agent runs `stile status --json` and follows `queue`.
3. For `address_review`: `get_review`, edit the worktree (using `begin_revision` where needed), then `reply_thread` for every thread.
4. For `design_next`: `begin_subtask`, edit the worktree, run checks, `commit_subtask`, `annotate_hunks`, `submit_for_review`.
5. Stile validates (annotations, oversized hunks, checks), sets the subtask `ready_for_review`, and the UI updates over SSE.
6. When the queue is empty the agent ends its turn.

The names in steps 3 and 4 are capabilities from 8.1; each becomes a `stile` command when built.

### 6.5 State machines

- Subtask: `planned → designing → ready_for_review → in_review → (approved | changes_requested) → applied`. Any state can go to `stale`, which returns to `designing`; any state can go to `dropped`.
- Hunk: `proposed → approved | changes_requested | superseded (new revision) | applied`.
- Thread: `open → addressed | wont_do | needs_input → resolved | reopened`. `outdated` is a flag, not a state.

---

## 7. Data design

### 7.1 Filesystem layout

```
~/.local/share/stile/
  projects/<project-id>/            # project-id = random id from git config
    project.json                    # id, name, path (mutable)
    sessions/<session-id>/
      session.json                  # id, title, branch, base_commit, worktree, created_at (later: skill_version, adapter)
      events.jsonl                  # full, append-only
      reviews/<n>.json              # submitted bundles
      drafts/review.json            # current draft
      research.md
      plan.json                     # derived snapshot, rebuildable
    worktrees/<session-id>/         # git worktree (removed at archive)
    config.approved.json            # approved stile.toml hash(es)
  index.db                          # SQLite, derived, rebuildable from events.jsonl and git
  rules-backups/<ts>-<name>         # before each rule change
~/.local/state/stile/
  daemon.json                       # pid, port
  daemon.log
~/.config/stile/config.toml         # global config
<repo>/stile.toml                   # project config
```

### 7.2 Event envelope

```json
{"id":"01J...","seq":142,"ts":"2026-12-13T09:41:00Z","session":"login-rate-limiting-3fa9c1",
 "actor":"agent|human|stile","type":"review.submitted","payload":{},
 "skill_version":"a1b2c3"}
```

Event types

- Session: `session.created`, `session.status_changed`, `session.archived`
- Plan: `research.set`, `subtask.upserted`, `subtask.deleted`, `plan.review_posted`, `plan.submitted`
- Code: `subtask.begun`, `subtask.revision_created` (actor, commit, parent), `hunks.derived`, `hunks.annotated`, `subtask.ready`, `restack.completed`, `restack.conflict`
- Checks: `check.started`, `check.finished`
- Review: `review.submitted`, `hunk.reviewed` (verdict, dwell time), `thread.replied`, `thread.resolved`, `thread.reopened`, `suggestion.applied`, `suggestion.rejected`
- Human edits: `human.edit_recorded` (before and after commit refs, tag, category, reason)
- Stale: `stale.marked` (cause, kind), `stale.cleared`, `stale.cleared_by_human`
- Rules: `rule.applied`, `rule.rejected`, `rule.reverted`, `rule.unreported_change`
- Apply: `apply.started`, `apply.completed`, `apply.aborted`
- Agent: `agent.turn_started`, `agent.turn_ended`, `agent.errored`
- Setup: `config.proposed`, `config.approved`, `setup.finished`

### 7.3 SQLite tables (derived)

`projects`, `sessions`, `subtasks` (id, session, parent, order, title, status), `subtask_deps`, `subtask_revisions` (id, subtask, n, commit_sha, parent_sha, actor), `hunks` (id, revision, file, start, end, fingerprint, oversized, why, alt_rejected, status), `threads` (id, anchor_revision, anchor_hunk, file, range, scope, status, outdated), `thread_items` (id, thread, kind, text, tag, category, author), `reviews` (id, status, verdict, submitted_at), `check_runs`, `stale_marks`, `rules_changes`, `config_proposals`, `events_index` (id, session, type, ts, tag, category), `visited_steps` (transient UI state).

### 7.4 IDs and invariants

- Session ids are `<title-slug>-<6 hex>`. Other ids are ULIDs with prefixes: `st_`, `h_`, `th_`, `rv_`.
- I1. Events are append-only. The index and plan snapshot are rebuildable from events plus git.
- I2. Your working tree and branches change only through Apply. The agent writes only inside the session worktree.
- I3. One writer per session worktree at any time.
- I4. Every `ready_for_review` subtask has all hunks annotated.
- I5. A thread is anchored to a specific revision. It is mapped forward or marked outdated, never silently re-pointed.
- I6. Stale propagates only through `depends_on`, file overlap and mechanical conflict.

---

## 8. Interfaces

### 8.1 Agent capabilities (agent-facing)

There is no MCP server. These are the capabilities the agent needs. Each becomes a `stile` CLI command (F4) when its slice is built, and the names below are capability names, not command names. Built so far: `stile status` and `stile base set`.

| Tool | Input (key fields) | Returns |
|---|---|---|
| `get_status` | none | phase, `queue[]`, tree summary, stale list, open threads, directives |
| `get_review` | `review_id?` | The submitted bundle: items, anchors, scopes, tags |
| `set_research_brief` | markdown, `rules[{text, source, confidence, applies_to, precedent?}]` | ok |
| `upsert_subtask` | `id?`, `parent_id`, title, `depends_on[]`, `files_hint[]`, order | subtask |
| `delete_subtask` | id | ok |
| `post_plan_review` | `findings[{type, subtask_id?, severity, text}]`, `smaller_alternative` | ok |
| `request_plan_review` | none | ok (moves to plan_review) |
| `begin_subtask` | id | worktree path, lock acquired |
| `begin_revision` | id | worktree path at that revision, lock acquired |
| `commit_subtask` | id, message | revision, derived `hunks[{id, file, range, +/-, oversized}]`, check results, validation errors |
| `annotate_hunks` | subtask_id, `annotations[{hunk_id, why, alt_rejected?, breaks_if?}]` | missing hunks, ok. Built as `stile annotate` on a commit (no subtask id), with `order` added and `breaks_if` not built |
| `submit_for_review` | `subtask_ids[]?` | validation result, new status |
| `reply_thread` | thread_id, `status`, text, `revision?` | ok |
| `ask` | question, `options[]?` | thread id (a `needs_input` thread shown to you) |
| `apply_rule_change` | path, content or patch, rationale, `evidence_event_ids[]` | applied, or the rejection reason |
| `query_events` | filter (types, tags, categories, since, sessions, limit) | events |
| `get_check_results` | subtask_id? | results |
| `propose_config` | toml, rationale | proposal id (needs your approval) |

### 8.2 HTTP API (UI-facing, under `/api`)

- `POST /projects` (register or update a project, built), `GET /projects/:p` (built), `GET /projects` (planned)
- `POST /projects/:p/sessions` (built: body `{"title"}`, answers 201 with the session), `GET /projects/:p/sessions` (built: a JSON array of the project's sessions, newest first by `created_at`, sessions without one last), `POST /projects/:p/sessions/:s/base` (built: body `{"ref"}`, answers the updated session; 400 for an unknown ref, 409 when the guard refuses)
- `GET /sessions/:s`, `GET /sessions/:s/tree`
- `GET /sessions/:s/subtasks/:id/diff?rev=`, `GET /sessions/:s/subtasks/:id/steps?rev=`, `GET /sessions/:s/file?path=&rev=`
- `GET|PUT /sessions/:s/review/draft`, `POST /sessions/:s/review/submit`
- `POST /threads/:id/resolve|reopen`
- `POST /sessions/:s/edit`, `POST /sessions/:s/record-worktree-changes`
- `POST /sessions/:s/stale/:subtask/clear`
- `POST /sessions/:s/apply` (mode, subtask ids)
- `POST /sessions/:s/agent/cancel|resume`
- `GET /rules/feed`, `POST /rules/:id/revert`
- `GET /config/proposals`, `POST /config/proposals/:id/approve|reject`
- `GET /stats?since=`

### 8.3 SSE

`GET /api/events?session=` streams `session.updated`, `subtask.updated`, `hunks.updated`, `thread.updated`, `check.progress`, `agent.status`, `stale.changed`, `rule.changed`, `lock.changed`. Clients resume with `Last-Event-ID`.

### 8.4 CLI

```
stile                           same as `stile open`
stile init                      set up the current repo: daemon, project, stile.toml, skill
stile open                      register the project, start the daemon, open the web UI
stile status [--json]           show the Stile project and, inside a session worktree, the session
stile base set [--json] <ref>   move the session's base commit (inside a session worktree)
stile serve                     run the daemon in the foreground
stile doctor                    check git >= 2.38 and whether you are in a repo
stile help [command|terms|guide]  the manual, one command's page, the glossary, or the code rules
stile <command> --help          same as `stile help <command>`
```

Built: `stile open --resume` opens `/p/<id>/sessions`, the picker of the project's earlier sessions. Planned, not built: `stile archive <session>`, `stile stats --since 14d --json`, `stile purge <project>`, and one agent command per capability in 8.1. There is no `stile new` and no `stile mcp`. Apply is a button in the web UI, not a command. `doctor` will later also check config validity.

### 8.5 Configuration

`stile.toml` (project)

```toml
[project]
name = "myrepo"

[setup]
commands  = ["pnpm install --frozen-lockfile"]
link      = ["node_modules"]
copy      = [".env.local"]
retrigger = ["pnpm-lock.yaml", "go.sum"]
timeout   = "5m"

[[checks]]
name = "typecheck"
cmd  = "pnpm tsc --noEmit"
timeout = "2m"
required = true

[[checks]]
name = "test"
cmd  = "pnpm test --run"
timeout = "5m"
required = true

[review]
max_hunk_lines = 40
order = ["**/types/**", "**/*.proto", "internal/**", "**/*_test.*"]

[rules]
paths = ["CLAUDE.md", ".claude/rules/**"]
evidence_min_events = 3
evidence_min_tasks  = 2

[driver]
adapter = "manual"          # default interactive harness; "claude-code" is opt-in (M4)
turn_timeout = "30m"
max_budget_usd = 10
allowed_domains = []
```

Built so far: `stile init` writes only `[project]` with `name`. There is no base branch setting: a session starts from HEAD of the main checkout (owner decision, 2026-12-20).

`~/.config/stile/config.toml` (global): `port` (0 = random), `retention_days` (default 180), `default_adapter` (default `"manual"`), `open_browser`, `[ui]` (`motion = auto | full | reduced | off`, `code_font`) and `[keys]` (action to key overrides).

---

## 9. Exact setup

### 9.1 Prerequisites

Go 1.26 or later; Node 22.12 or later (24 LTS recommended) with pnpm 12; git 2.38 or later (for `merge-tree --write-tree`); make; a harness with skill support (Claude Code), already authenticated (headless `-p` mode and Linux `bubblewrap`/`socat` only needed if opting into the M4 headless driver or `[run] sandbox = "bwrap"`).

### 9.2 Repository layout

```
stile/
  cmd/stile/main.go     builds the cli.CLI command table
  internal/
    cli/                command dispatch and help
    commands/           one file per command (init, open, serve, status, doctor)
    daemon/             http server, project and session stores, UI handler, client
    gitdeps/            every call to the git binary
    config/             stile.toml
    browser/            xdg-open / open
    skills/             the embedded stile-protocol skill and its installer
    (planned)           ledger/ review/ stale/ checks/ driver/ rules/ stats/
  web/                  vite + react + typescript (dist/ is embedded)
  Makefile
```

### 9.3 Stack and build

- Go: standard `net/http` (1.22 routing). Planned: `modernc.org/sqlite` (pure Go, no CGO) and `fsnotify`. No MCP SDK.
- Web: Vite, React, TypeScript, TanStack Query + Router + Virtual, CodeMirror 6 (`@codemirror/merge`, replacing `react-diff-view`), Tailwind 4, zustand, CSS transitions plus Web Animations API. Built so far: Vite, React, TypeScript and TanStack Router (code-based routes with loaders); each other library is added when a screen needs it.
- Types: generate Go structs and TS types from `schemas/`, with one pinned generator per language.

```
make web      # cd web && pnpm install && pnpm build  → web/dist
make build    # make web && CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=$(VERSION)" -o bin/stile ./cmd/stile
make dev      # `stile serve --dev` plus `pnpm dev` (Vite proxies /api to the daemon)
make test     # go test ./... && pnpm test
make e2e      # playwright against a built binary and a fixture repo
make gen      # regenerate types from schemas/
make release  # cross-compile linux/darwin × amd64/arm64
```

Build notes

- Built so far: `make web`, `make build` and `make install`. `dev`, `test`, `e2e`, `gen` and `release` do not exist, and the build has no tests by owner decision.
- `go:embed` fails if `web/dist` does not exist at compile time. Commit a placeholder `web/dist/.gitkeep` and build the web app first.
- The server must serve `index.html` for unknown non-API routes (SPA fallback).

### 9.4 Install and skill

1. `make install` (builds, then copies `bin/stile` to `~/.local/bin/stile`; the skill runs the bare command `stile`, so it must be on `PATH`), then `stile doctor`.
2. In each repo, `stile init` installs the `stile-protocol` skill into `.claude/skills/`. There is no MCP registration and no plugin package yet.

### 9.5 First run

1. `cd ~/code/myrepo && stile init` starts the daemon, registers the project, writes a minimal `stile.toml` and installs the skill. If it prints a `commit:` notice, commit those files (session worktrees only contain committed files). Then run `stile open` to open the UI.
2. Drafting setup commands and approving them (F5) is planned; `stile init` writes only the minimal `stile.toml` today.
3. In the UI, type a title such as "add rate limiting to login" and create the session. It makes the worktree (and, once F5 exists, runs setup).
4. Open Claude Code in the worktree path the UI shows and tell it what to work on (interactive default). If you opt into the headless driver (`M4`), the first turn starts automatically.
5. Review the plan tree and submit. Step through the hunks, comment, suggest or edit, and submit. Repeat.
6. Apply, as commits or as a branch.

---

## 10. Project plan

### 10.1 Milestones

| M | Scope | Exit criteria |
|---|---|---|
| M0 Spike | Daemon skeleton, project registry, title-only sessions created in the UI, worktree and shadow branch, the agent CLI for `begin_subtask`, `commit_subtask` and `annotate_hunks`, event log | A real agent session produces annotated subtasks that can be read from the CLI |
| M1 Read-only UI | Routing, tree, step mode, keybinds, motion, responsive layout, diff view with why, SSE, setup and checks with approval | You can step through a real task by keyboard, forward and back, in full page and in a narrow panel, with several sessions in tabs |
| M2 Review loop | Drafts, comments, submit, threads, `get_status` queue, plan gate, revisions, restack, outdated anchors, manual continue | The loop works end to end: comment, agent revises, thread outdated or addressed |
| M3 Edit, stale, apply | Direct edits, suggestions, staleness, Apply | You can correct code in the UI, descendants restack or go stale correctly, and approved work lands on a branch |
| M4 Driver *(opt-in, deferred)* | Headless adapter (`adapter = "claude-code"`), automatic turns, cancel, allowlist | Submit starts the next turn with no terminal interaction (core M0–M3, M5, M6 work interactively without M4) |
| M5 Learning | Tags and categories, rules feed and gate, stats, retro skill | One weekly retro run produces a reviewable proposal from real logs |
| M6 Polish | Purge and retention, `doctor`, release builds | Daily-drivable on two projects for a week |

Status: the daemon, project registry, `init`, `open`, `status`, `doctor`, title-only session creation with its worktree and shadow branch, `stile base set`, finding the session from the current directory, the daemon version in `/health`, the help system and the `stile-protocol` skill are built (part of M0). `docs/ROADMAP.md` has the next slices.

### 10.2 Tests

By owner decision the build has no tests for now; the gate is `gofmt`, `go vet`, `make build` and running the binary. The plan below is the destination.

- **gitx:** table tests on temporary repos, and golden restack scenarios (clean, conflict in the middle, rename, binary file, mode change, CRLF). Restack with no change is a no-op.
- **Steps:** applying all steps equals the final file; applying then reverting n steps returns the base.
- **Anchors:** line mapping across insert, delete and rewrite.
- **Driver:** a scripted fake harness (edits the worktree and runs `stile` commands) for integration tests with no model.
- **Log and gate:** append-only, nothing dropped at write time; stats and retro read only from the log; evidence gate accept and reject cases.
- **UI:** Playwright at 1400, 900 and 360 px container widths, with reduced motion on and off; frame-time benchmark for stepping on a 5,000-line file; keymap has no duplicates, no browser-reserved combos, and keys are inert while typing.
- **Security:** Host and Origin rejection, path traversal.

### 10.3 Security

Bind to `127.0.0.1`. There is no authentication and no token (owner decision, 2026-12-20: Stile is a local-only tool), so the UI and the agent commands call the same HTTP API with no credentials. Today a `POST` must carry `Content-Type: application/json`, which stops a web page from posting to the daemon with a simple cross-origin request. Checking the Host header and the Origin on mutating requests is planned. The file API is restricted to the worktree and the main repo. Setup and check commands run only after you approve their hash.

### 10.4 Risks

| Risk | Mitigation |
|---|---|
| Agent ignores the protocol | Deterministic `queue` in `get_status`, validation in `submit_for_review`, skill rules, tool allowlist |
| Review fatigue | Small hunks and step mode |
| Frequent restack conflicts | Prefer independent subtasks; restack stops at the first conflict; clear stale UX |
| Worktree setup in monorepos or native builds | Declarative config, link and copy, retrigger on lockfile change, `doctor` |
| Headless harness flags or permissions change | The adapter isolates it; flags verified per version |
| Stale false positives | One-click clear, logged and measured, tuned from stats |
| Noisy tags | Human-only tags, evidence gate, audit and revert |
| Animation jank on large diffs | Virtualization, transform and opacity only, benchmark gate in M1, motion can be turned off |
| Daemon crash mid-restack | The restack is written as a plan and then executed; on restart it aborts and resets to the last logged revisions |
| Slow worktree creation on large repos | Measure in M0; consider sparse checkout later |

### 10.5 Open questions

1. `stile.toml` is committed in the repo, because worktrees only contain committed files. For repos you do not own, a per-user copy would need a way into the worktree: open.
2. The hunk grouping distance (8 lines) and size cap (40) are guesses. Tune from M1 use.
3. Can the agent withdraw a future-scoped directive when it judges it satisfied? Currently only you can.
4. Should the agent be able to attach optional notes to individual steps, or is the hunk-level why enough?
5. Motion library or CSS view transitions? Decide in M1 by bundle size and frame times.
6. Resolved by the owner (2026-12-20): `stile base set <ref>` refuses when the shadow branch has commits of its own, when the worktree has uncommitted changes (the move is a `reset --hard`), or when the worktree is not on the shadow branch.
7. Resolved by the owner (2026-12-20): no authentication and no token. Stile is a local-only tool; the daemon binds `127.0.0.1` and the UI and the agent commands call the API with no credentials.
8. Resolved by the owner (2026-12-20): the agent and its harness make the plan and the subtasks, taught by the skill, and add them to Stile with `stile` commands run in bash. Stile does nothing to them beyond create, read, update and delete, shows them in the UI so a human can understand the work, and answers the agent when it asks for session data. `stile status` returns the plan and subtask details, and the agent can read them in full with a further command. Since Stile does nothing to the plan, a session with no plan still shows hunks. Where F3 (`commit_subtask`), F14 (the plan review gate), F16 and 8.1 (the queue) have Stile validating, queuing or driving the plan, this decision wins; those sections are trimmed when the plan slice is built.
9. Resolved by the owner (2026-12-20): sessions start from HEAD of the main checkout. `base_branch` is removed from `stile.toml`, the glossary and the config example.
10. Resolved by the owner (2026-12-20) as a principle: code is delivered for comprehension. The work is split into subtasks, each subtask is completed as hunks, the hunks are reviewable steps, and their order is the order in which the edits are most understandable. The skill and `stile help guide` keep my earlier defaults until the subtask commands exist (one concern per commit, no drive-by changes or reformatting, the why in the commit body as a stopgap, no amend, squash or rebase, never push or touch the human's branch, leave the worktree clean, end with a message saying what changed, why, how it was verified and what is left); they are then rewritten around this principle.
11. Resolved by the owner (2026-12-20): Stile is not loaded automatically, by design. A user who wants an agent to know about Stile without naming it adds a line to their own `CLAUDE.md`. Session creation writes no file for this. (Measured background: with no skill, Haiku did not run `stile` in 10 of 11 runs.)
12. Resolved by the owner (2026-12-20): the agent sets the comprehension order of hunks (R3.5, item 10). `stile annotate` can give each hunk an order number, and hunks without one keep git's order. It takes flags for one hunk and a JSON array on stdin for many. Built, with `stile hunks` to list a commit's hunk ids.

13. Resolved by the owner (2026-12-20): the review loop is simple and forward only. The human comments in the web page (a hunk or one line, plus an overall note) and presses Submit for revision. Every comment applies to the whole diff, with no anchors or scopes, and the agent asks its questions in its own session. Work is fix-forward commits only, and each submit pins the code reviewed as a git ref so the human can see the state at each stage and move through the stages. The human can mark hunks accepted. This supersedes the threads, scopes, directives, verdicts, `needs_input`, rewrite, restack and staleness text in F10 to F13, R11.1 and section 3, which are trimmed as the slices are built. Slice 1 (comment, submit, `stile review`, `stile review done`) is built; replies and stage viewing (slice 2) and accepted hunks (slice 3) are planned.
14. Resolved by the owner (2026-12-21): the web UI shows whether the agent is working. The agent reports it with `stile work start [--note]` and `stile work done`; the daemon keeps one state per session (working or idle, with a note and times), pushes changes to open pages over server-sent events, and treats other agent commands as a sign of life. A working agent that stays silent for 15 minutes is shown as quiet, never flipped by the daemon. Opening the web UI with no project shows every registered project, most recently active first, with its directory, session count and any working agents. Both are built; automating `work start` and `work done` through agent hooks is not.
15. Resolved by the owner (2026-12-24), for v1; none of it is built yet, and `docs/ROADMAP.md` has the order:
    - A stable v1 comes first. Pull request review, more agents, direct edits and checks are ordered only after it.
    - v1 has to work with Claude Code. The skill is also installed where other agents look, but testing them comes later.
    - Agent commands may start the daemon when none is running. They never replace one of another build. This changes R1.4 once built.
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
| Who writes code | The agent edits the worktree; Stile derives hunks | Agents are unreliable at authoring diffs |
| Turn model | Turn-based, no blocking waits | Blocking calls time out and die with the terminal |
| Source of truth | Append-only JSONL plus git | Rebuildable, greppable, readable by the harness |
| Data location | `~/.local/share` and `~/.local/state` | Global, so retro spans projects; no repo pollution |
| Project identity | Random id in the repo's git config | Stable across moves, works in a repo with no commits, one mechanism for `init` and `open`; separate clones are separate projects |
| Suggestions | Applied by Stile | Deterministic, no tokens |
| Rule changes | Agent discretion with evidence gate and revert | Autonomy with audit |
| Self-improvement | Selective, from repeated human-tagged mistakes; the log stays full | Selectivity at modification time, not write time |
| Step granularity | `git diff -U0` blocks merged within 2 lines | Smallest meaningful unit, deterministic, steppable in the browser |
| Layout | Container queries, three tiers | Works full page and in a narrow panel or iframe |
| Agent interface | The `stile` CLI taught by the `stile-protocol` skill; no MCP | No approval prompt, works with any harness that has a shell, and the human types the same commands |
| Session | A title and an agent-written brief; id `<title-slug>-<6 hex>` | The objective, tier and traceability check were over-engineering, but without the brief nothing on the page tied the commits together |
| Setup files | `stile.toml` and the skill are committed | Worktrees are built from HEAD |
| Authentication | None; the daemon binds `127.0.0.1` | A local-only tool, so a token adds work and nothing else |
| Plan and subtasks | Made by the agent, added through the CLI; Stile stores, shows and returns them | Planning is the agent's work; Stile is the place a human reads it |
| Session base | HEAD of the main checkout; no `base_branch` setting | One mechanism, and `stile base set` covers the exceptions |
| Review model | Comments on a hunk or a line, each applying to the whole diff; one Submit for revision; forward-only fixes; each submit pins the reviewed code in git | The owner wanted the GitHub review habit without anchors, rewrites or restacking, and still to see every stage |
| Hunk order | The order in which the edits are most understandable | Review is for comprehension, and path order is not |
| Discovery | Stile is not auto-loaded; users add a line to their own `CLAUDE.md` | The skill loads when Stile is named, by design |
