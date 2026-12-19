# Stile: Product Requirements Document

*Review the code before it crosses the fence.*

Status: **LOCKED** · Version 1.0 · 2026-12-13 · Owner: Ujjwal

---

## 1. Purpose

**The problem.** Agents write code faster than people can understand it. Large diffs get skimmed, redirecting an agent mid-task is costly, and the corrections a human makes are lost instead of improving the agent.

**What Stile is.** A local review tool between a coding agent and your codebase. The agent works in an isolated git worktree. Stile presents that work as a sequence of small, explained changes that you step through forward and backward, review like a GitHub PR (multiple comments, suggestions, direct edits), and send back to the agent. Your real branch changes only when you press Apply. Everything you change is logged, so rules and skills can later be improved from repeated mistakes.

**The loop**

1. You give the agent an objective. It researches, plans a subtask tree, and an adversarial reviewer challenges the plan.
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
- Under 5 minutes from `stile new` to the first reviewable subtask (standard tier).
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
| Project | A git repository, keyed by its root commit hash. The path is a mutable attribute. |
| Session | One task: objective, one worktree, one shadow branch, one event log. |
| Tier | **trivial**: one file, about 30 lines or fewer, no new dependency; skips research and plan review. **standard**: the default. **heavy**: new dependency, schema or migration change, auth or payments, or cross-cutting change; plan review is mandatory. The agent proposes the tier and you can override it. |
| Subtask | A step in the plan. Maps to exactly one commit on the shadow branch. |
| Revision | A new version of a subtask commit, made by the agent or the human. |
| Hunk | One reviewable unit of change in one file, with its why and alternatives rejected. Derived by Stile from the subtask commit. |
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

---

## 4. Feature list

| ID | Feature | Milestone |
|---|---|---|
| F1 | Daemon and project registry | M0 |
| F2 | Sessions and worktrees | M0 |
| F3 | Change ledger: subtasks as commits, derived hunks, annotations | M0 |
| F4 | MCP server | M0 |
| F5 | Setup and checks | M1 |
| F6 | Web UI shell | M1 |
| F7 | Step mode | M1 |
| F8 | Keybinds | M1 |
| F9 | Motion and responsive layout | M1 |
| F10 | Review: drafts, comments, suggestions, direct edits, submit | M2 to M3 |
| F11 | Turn protocol | M2 |
| F12 | Revisions, restack, anchors | M2 |
| F13 | Staleness | M3 |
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

- R1.1 `stile open <path>` registers the repo, starts the daemon if it is not running, and opens the browser at `/p/<project>`. A running daemon is reused.
- R1.2 Project identity is the root commit hash (the smallest hash if there are several roots). A moved repo is re-identified by hash and its path updated after confirmation.
- R1.3 Runtime info (pid, port, token) is written to `~/.local/state/stile/daemon.json`. The daemon binds `127.0.0.1` only.

### F2. Sessions and worktrees

- R2.1 `stile new "<objective>" [--tier]` creates the shadow branch `stile/<session>` from the base branch HEAD and a worktree under `~/.local/share/stile/projects/<pid>/worktrees/<session>/`. It records `base_commit`, objective, tier, skill-version hash and adapter, then runs setup (F5).
- R2.2 One writer per worktree at a time: the agent during a turn, the human during a direct edit, Stile during restack or apply. UI edits are refused with a clear message while the agent holds the lock. Drafting comments and suggestions is always allowed.
- R2.3 Archiving removes the worktree and the visible branch, keeps the log, and keeps the shadow commits alive under `refs/stile/<session>/` until `retention_days` expires, so correction-pair references stay valid.
- R2.4 Several sessions can be open in several browser tabs. Each tab holds its own SSE stream.

### F3. Change ledger

- R3.1 Each subtask is one commit on the shadow branch, stacked in plan order.
- R3.2 On `commit_subtask`, Stile derives hunks from the commit diff. Git hunks in the same file within 8 lines are grouped. Groups over `review.max_hunk_lines` (default 40) are split at git-hunk boundaries. A single git hunk over the limit is flagged `oversized`.
- R3.3 Every hunk gets a stable fingerprint (file plus a hash of the normalised changed lines), used to anchor threads across revisions.
- R3.4 A subtask cannot become `ready_for_review` until every hunk has a `why`, the subtask cites an objective clause, and every oversized hunk is split or waived with a logged reason.
- R3.5 Hunks within a subtask are ordered by `review.order` globs (default: types and contracts, then logic, then wiring, then tests).
- R3.6 Revisions never overwrite earlier ones.

### F4. MCP server

- R4.1 `stile mcp` is a stdio shim that forwards to the daemon over a Unix socket (`~/.local/state/stile/stile.sock`, mode 0600).
- R4.2 Session resolution order: env `STILE_SESSION`, then the current directory matching a session worktree, then an explicit `session_id`.
- R4.3 Every tool returns structured JSON. Failures include an actionable message, for example "hunk 3 is oversized, split the subtask".
- The tool list is in section 8.1.

### F5. Setup and checks

- R5.1 Configuration lives in `stile.toml` (schema in 8.5), committed in the repo or kept in project data if personal.
- R5.2 Setup commands run at worktree creation and again when a `retrigger` file (such as a lockfile) changes in a subtask. `link` entries are symlinked from the main checkout and `copy` entries are copied into the worktree.
- R5.3 **The config is code execution.** You must approve a config, and any change to it, in the UI before it first runs. Approval is pinned to the content hash. The agent can only call `propose_config`.
- R5.4 Checks run in the worktree at the tip right after each `commit_subtask`, each with its own timeout. Results are stored per revision. After a restack, descendants show `unverified` until their checks are re-run at the new tip.
- R5.5 Setup failure queues a `fix_setup` action for the agent and shows in the UI.

### F6. Web UI shell

Layout at the wide tier (F9 defines the narrower tiers):

- Top bar: project switcher, session switcher with "open in new tab", agent status chip, pending-review count, Submit.
- Left: objective, research accordion, subtask tree with status chips (planned, in review, approved, changes requested, stale, applied, dropped), checks status.
- Center: the step or diff view with the hunk's why, alternatives rejected and check results.
- Right: threads, with a Rules feed tab.

Requirements

- R6.1 All view state is in the URL: `/p/:project/s/:session?subtask=&hunk=&step=&rev=`.
- R6.2 Live updates by SSE, with no reload. Hunks of an in-progress subtask stream in as they are annotated.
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
- R8.6 Per-hunk approve and request-changes are draft items. They take effect on submit (F10).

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

A review is a bundle of items that stays a draft until you submit it once.

| Item | Content | Applied by |
|---|---|---|
| Comment | text, anchor | the agent, which reasons and replies |
| Suggestion | replacement text for an anchored line range | Stile, deterministically |
| Direct edit | your code change | recorded as a human revision |

- R10.1 Drafts persist server-side and survive refresh and daemon restart.
- R10.2 Each item has an anchor (subtask revision, file, line range, side), a **scope** (hunk, subtask, future), and an optional tag and category (F17). Per-hunk approve and request-changes are part of the draft.
- R10.3 Future-scoped items become directives: standing context for the remaining subtasks, returned by `get_status` until withdrawn. This is how you change the agent's direction.
- R10.4 Submit takes a verdict (approve, request changes, comment only) and emits one atomic `review.submitted` event. Approve is allowed only when no blocking threads are open on the selection.
- R10.5 The agent replies to each thread with `addressed`, `wont_do` (reason required) or `needs_input`. You can resolve or reopen.
- R10.6 **Suggestions** are applied by Stile on submit, verbatim, with no model call, producing a human revision of that subtask. A suggestion whose anchor text no longer matches becomes a plain comment with a notice. Overlapping suggestions apply in document order and the later one is returned as a comment.
- R10.7 **Direct edits** use a CodeMirror 6 editor on any worktree file at the selected subtask's state. Saving requires the worktree lock and creates a human revision. Before saving you can add a tag, category and one-line reason. Edits made in your own editor inside the worktree are detected by fsnotify and offered as "record as revision".

### F11. Turn protocol

The agent never blocks waiting for you. It ends its turn when it is waiting.

- R11.1 At the start of every turn the agent calls `get_status`. Stile returns `queue`, an ordered list of actions computed deterministically:
  1. `fix_setup`
  2. `address_review <review_id>`
  3. `replan <subtask_ids>` (you edited the plan)
  4. `revise_stale <subtask_ids>`
  5. `design_next <subtask_id>`
  6. `await_human` (queue empty: end the turn)
- R11.2 Directives are included in every `get_status` until withdrawn.
- R11.3 Without the driver, you type a short continue message in the harness after submitting. With the driver (F16), submit starts the next turn automatically.

### F12. Revisions, restack, anchors

- R12.1 To revise subtask k, the agent calls `begin_revision(k)`. Stile takes the lock and checks out commit k; later commits stay on the shadow branch ref. The agent edits and calls `commit_subtask(k)`, creating revision k′.
- R12.2 Stile then restacks descendants: for each later subtask in order, it re-applies the commit on top of the rewritten previous commit, detecting conflicts with `git merge-tree --write-tree` (no checkout needed). The first conflict stops the restack. That subtask and all later ones become stale (mechanical) and keep their last good commits. Requires git 2.38 or later.
- R12.3 Threads attached to revision n are mapped to revision n+1 by line mapping between the two file versions. If the anchored lines changed, the thread is marked **outdated** and stays tied to the old revision, as on GitHub.
- R12.4 Each revision records its actor (agent or human). For human revisions Stile stores the **correction pair**: the agent's revision and the final revision, as commit references.
- R12.5 Shadow commits are created with `--no-verify`.

### F13. Staleness

A subtask is stale when something it was derived from changed. It means "re-check me", not "wrong".

| Cause | Detection | Kind |
|---|---|---|
| Restack conflict | `merge-tree` reports a conflict | mechanical |
| An upstream dependency got a new revision | `depends_on` graph | heuristic |
| A later subtask touches a file changed by the new revision | file overlap | heuristic |
| Your real branch moved after `base_commit` and the change overlaps session files | `git diff base..HEAD` against session files | mechanical or heuristic |
| A plan edit changed a subtask's title, objective clause or dependencies | plan events | heuristic |

- R13.1 Independent siblings (no `depends_on` link, no file overlap, no conflict) are never marked stale.
- R13.2 A new revision clears the mark automatically. You can also click "still valid", which is logged as `stale.cleared_by_human` (a false-positive signal for stats).
- R13.3 Stale subtasks appear in the queue as `revise_stale` and cannot be applied.

### F14. Plan review gate

- R14.1 After the planner and the adversarial reviewer finish, standard and heavy tiers pause at `plan_review`. Heavy always requires it. Trivial skips it.
- R14.2 You can edit the tree: add, delete, reorder, split, rename, change dependencies, and comment on nodes. Submitting yields `replan` actions in the queue.
- R14.3 The adversarial report (traceability gaps, reuse misses, speculative abstractions, the smaller alternative) and Stile's deterministic metrics (planned files, estimated new dependencies) display above the tree.

### F15. Apply

- R15.1 Apply works on approved subtasks whose dependencies are applied or included, in plan order. Stale subtasks cannot be applied.
- R15.2 Two modes: **commits** (cherry-pick onto the current branch of the main checkout) and **branch** (leave `stile/<session>` rebased onto the target for a PR).
- R15.3 Preconditions: the files touched must be clean in the main working tree. If your branch moved, Stile rebases first. A conflict aborts cleanly and marks the affected subtasks stale.
- R15.4 Commit messages come from the subtask message plus a short why, with trailers `Stile-Session` and `Stile-Subtask`.
- R15.5 Apply never force-pushes and never rewrites existing history. Git hook behaviour on the apply path is verified in M3, not assumed.

### F16. Harness driver *(opt-in, non-default; deferred to M4)*

By default (`adapter = "manual"`), Stile connects to your interactive Claude Code harness in the session worktree (`F4`, `F11`). The headless driver (`adapter = "claude-code"`) is an optional automation mode deferred to M4:

- R16.1 The driver spawns the harness headless per session, with resume, structured streaming output, the stile MCP config, env `STILE_SESSION`, and a fixed tool allowlist. Flags are verified against current docs.
- R16.2 A new turn starts on `review.submitted`, on a submitted plan, or on a free-text nudge from you (stored as a future-scoped directive). One turn runs per session at a time; triggers during a turn are queued.
- R16.3 Adapter interface: `Start`, `Resume`, `Stream`, `Cancel`. One adapter in v1.
- R16.4 The UI shows working, awaiting review or errored, a Cancel button, and a collapsed log tail. There is no chat UI.
- R16.5 The allowlist is: read tools; edit and shell tools restricted to the session worktree; web access for research; the stile MCP tools.

### F17. Event log, tags and categories

The log is **full and append-only**. Nothing is filtered at write time. Selection happens later, in self-improvement (F18, F19).

- R17.1 Every change to the work, the plan, the review state or the rules produces an event. Human edits carry before and after commit references, not duplicated text. UI-only state (navigation, keypresses, visited marks, undrafted drafts) is not a change and is not logged.
- R17.2 Tags come only from you: `mistake`, `preference`, `nit`. Stile never infers them. An optional category accompanies a tag, because clustering mistakes into rules needs it.
- R17.3 Events include the skill-version hash active in the session, and enough context to cluster later: language, path, tier, subtask id.
- R17.4 `hunk.reviewed` events record your verdict and dwell time.

### F18. Rules gate and feed

Rules live in the harness (for example `CLAUDE.md` or a rules directory). Stile only gates and audits changes.

- R18.1 The agent may change rules at its own discretion, but only through `apply_rule_change(path, content_or_patch, rationale, evidence_event_ids)`. Stile writes the file (only inside `[rules].paths`), saves a backup, and logs `rule.applied`.
- R18.2 **Gate:** the evidence ids must exist, be distinct, be tagged `mistake`, and span at least `evidence_min_tasks` sessions with at least `evidence_min_events` events (defaults 2 and 3). Otherwise the call is rejected with the reason.
- R18.3 Stile cannot check that the evidence shows the same pattern. You review the feed.
- R18.4 Changes apply immediately and are reviewable afterwards in the Rules feed, with one-click revert (restores the backup and logs `rule.reverted`).
- R18.5 Stile hashes rule paths at session start and end and flags any change not matching a logged `rule.applied` as an unreported rule change.

### F19. Stats and retro

- R19.1 `stile stats --since 14d --json [--project]` aggregates across projects: hunks approved without edit, edit distance between proposed and final, comments by tag and category, adversarial findings you overrode, stale rate and false-positive rate, median review time per hunk, rules added and reverted, sessions by tier.
- R19.2 The `stile-retro` skill reads the stats plus selected raw logs and writes a proposal: suggested diffs to the plugin's agents and skills. Nothing is auto-applied.
- R19.3 Run it manually or as a scheduled task every one to two weeks.
- R19.4 **Selectivity lives here.** The retro and rule changes act only on patterns with repeated evidence from human-tagged `mistake` items, using the F18 thresholds. One-off preferences, untagged corrections and nits stay in the log and in stats but never trigger a modification.

### F20. Plugin: agents and skills

All of these run in the harness.

| File | Role | Contract |
|---|---|---|
| `skills/stile-protocol` | The protocol | Rules below |
| `agents/researcher` | Parallel research | A brief of at most 10 rules, each with source and confidence. For each rule, find at least one precedent in the repo, or state there is none. Repo precedent wins over web advice unless you override it |
| `agents/planner` | Subtask tree | Each subtask cites an objective clause and lists `depends_on`. About 8 subtasks at most on standard tier |
| `agents/plan-reviewer` | Adversarial review | A different model from the planner. Checks traceability, reuse (must search the repo), speculative generality and new dependencies. Must propose a smaller alternative and say why the plan beats it. Reports via `post_plan_review` |
| `agents/implementer` | Subtask execution | Edits only in the worktree, one concern per subtask, runs checks, annotates every hunk |
| `skills/stile-rules` | Rule steward | When and how to call `apply_rule_change`; threshold awareness |
| `skills/stile-setup-draft` | Config drafting | Inspect lockfiles, Makefile and CI config, then propose `stile.toml` |
| `skills/stile-retro` | Periodic improvement | F19 |
| `.mcp.json` | MCP config | `command: stile`, `args: ["mcp"]` |

Protocol rules

1. Call `get_status` first on every turn and follow `queue` in order.
2. Never edit outside the session worktree.
3. Treat your revision of anything as ground truth and never revert it.
4. One concern per subtask. Every hunk gets a `why`, and an `alt_rejected` where a real alternative existed.
5. The trivial tier skips research and plan review.
6. End the turn on `await_human`.
7. Propose a rule change only when the F18 gate would pass.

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
                            HTTP /api (token)                  SSE /api/events
                                  ▼                              │
┌─────────────────────────────────────────  stile daemon (Go)  ──────────────────────────────────────────┐
│  http server │ event bus │ ledger (jsonl + sqlite index) │ gitx (worktree, restack, apply) │ checks    │
│  setup runner │ staleness engine │ review engine │ driver │ rules gate │ stats │ fsnotify watcher      │
└───────▲───────────────────────────────▲──────────────────────────────────────────┬──────────────────┘
        │ unix socket                   │ spawns / resumes                          │ git CLI
┌───────┴────────┐              ┌───────┴────────┐                         ┌────────▼─────────┐
│ stile mcp shim │◄── stdio ────│  agent harness │ edits files in ────────►│ session worktree │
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
| MCP shim | stile | Stdio to socket | None | Daemon down: tool errors say "run `stile open`" |
| Driver | stile | Spawn and resume the harness | Child process, turn state | Crash: session `errored`, resume available |
| Agents and skills | harness (plugin) | All reasoning | None in stile | Protocol breaks are caught by validation in `submit_for_review` |
| UI | browser | Render and collect input | Drafts live server-side | Refresh is safe |

### 6.3 Session lifecycle

```
stile new ─► researching ─► planning ─► plan_review ─► implementing ─► awaiting_review ─► done
                │ (trivial skips)            ▲  ▲            │   ▲              │
                │                            │  └─ replan ───┘   └ agent_working ◄─ review.submitted
                └───────────────────── errored (any failure) ─► resume
```

### 6.4 One turn

1. Submit (or `stile new`) triggers a turn (driver) or you type continue (manual).
2. The agent calls `get_status` and follows `queue`.
3. For `address_review`: `get_review`, edit the worktree (using `begin_revision` where needed), then `reply_thread` for every thread.
4. For `design_next`: `begin_subtask`, edit the worktree, run checks, `commit_subtask`, `annotate_hunks`, `submit_for_review`.
5. Stile validates (annotations, oversized hunks, checks), sets the subtask `ready_for_review`, and the UI updates over SSE.
6. When the queue is empty the agent ends its turn.

### 6.5 State machines

- Subtask: `planned → designing → ready_for_review → in_review → (approved | changes_requested) → applied`. Any state can go to `stale`, which returns to `designing`; any state can go to `dropped`.
- Hunk: `proposed → approved | changes_requested | superseded (new revision) | applied`.
- Thread: `open → addressed | wont_do | needs_input → resolved | reopened`. `outdated` is a flag, not a state.

---

## 7. Data design

### 7.1 Filesystem layout

```
~/.local/share/stile/
  projects/<project-id>/            # project-id = root commit hash
    project.json                    # path (mutable), name, created_at
    sessions/<session-id>/
      session.json                  # objective, tier, base_commit, skill_version, adapter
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
  daemon.json                       # pid, port, token
  stile.sock
  logs/daemon.log
~/.config/stile/config.toml         # global config
<repo>/stile.toml                   # project config
```

### 7.2 Event envelope

```json
{"id":"01J...","seq":142,"ts":"2026-12-13T09:41:00Z","session":"s_01J...",
 "actor":"agent|human|stile","type":"review.submitted","payload":{},
 "skill_version":"a1b2c3"}
```

Event types

- Session: `session.created`, `session.status_changed`, `session.archived`
- Plan: `research.set`, `tier.set`, `subtask.upserted`, `subtask.deleted`, `plan.review_posted`, `plan.submitted`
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

`projects`, `sessions`, `subtasks` (id, session, parent, order, title, objective_clause, status), `subtask_deps`, `subtask_revisions` (id, subtask, n, commit_sha, parent_sha, actor), `hunks` (id, revision, file, start, end, fingerprint, oversized, why, alt_rejected, status), `threads` (id, anchor_revision, anchor_hunk, file, range, scope, status, outdated), `thread_items` (id, thread, kind, text, tag, category, author), `reviews` (id, status, verdict, submitted_at), `check_runs`, `stale_marks`, `rules_changes`, `config_proposals`, `events_index` (id, session, type, ts, tag, category), `visited_steps` (transient UI state).

### 7.4 IDs and invariants

- IDs are ULIDs with prefixes: `s_`, `st_`, `h_`, `th_`, `rv_`.
- I1. Events are append-only. The index and plan snapshot are rebuildable from events plus git.
- I2. Your working tree and branches change only through Apply. The agent writes only inside the session worktree.
- I3. One writer per session worktree at any time.
- I4. Every `ready_for_review` subtask has all hunks annotated and cites an objective clause.
- I5. A thread is anchored to a specific revision. It is mapped forward or marked outdated, never silently re-pointed.
- I6. Stale propagates only through `depends_on`, file overlap and mechanical conflict.

---

## 8. Interfaces

### 8.1 MCP tools (agent-facing)

| Tool | Input (key fields) | Returns |
|---|---|---|
| `get_status` | none | phase, tier, `queue[]`, tree summary, stale list, open threads, directives |
| `get_review` | `review_id?` | The submitted bundle: items, anchors, scopes, tags |
| `set_tier` | `tier` | ok |
| `set_research_brief` | markdown, `rules[{text, source, confidence, applies_to, precedent?}]` | ok |
| `upsert_subtask` | `id?`, `parent_id`, title, `objective_clause`, `depends_on[]`, `files_hint[]`, order | subtask |
| `delete_subtask` | id | ok |
| `post_plan_review` | `findings[{type, subtask_id?, severity, text}]`, `smaller_alternative` | ok |
| `request_plan_review` | none | ok (moves to plan_review) |
| `begin_subtask` | id | worktree path, lock acquired |
| `begin_revision` | id | worktree path at that revision, lock acquired |
| `commit_subtask` | id, message | revision, derived `hunks[{id, file, range, +/-, oversized}]`, check results, validation errors |
| `annotate_hunks` | subtask_id, `annotations[{hunk_id, why, alt_rejected?, breaks_if?}]` | missing hunks, ok |
| `submit_for_review` | `subtask_ids[]?` | validation result, new status |
| `reply_thread` | thread_id, `status`, text, `revision?` | ok |
| `ask` | question, `options[]?` | thread id (a `needs_input` thread shown to you) |
| `apply_rule_change` | path, content or patch, rationale, `evidence_event_ids[]` | applied, or the rejection reason |
| `query_events` | filter (types, tags, categories, since, sessions, limit) | events |
| `get_check_results` | subtask_id? | results |
| `propose_config` | toml, rationale | proposal id (needs your approval) |

### 8.2 HTTP API (UI-facing, under `/api`, token required)

- `GET /projects`, `POST /projects/open`
- `GET /projects/:p/sessions`, `POST /projects/:p/sessions`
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
stile open [path]               register, start daemon, open browser
stile new "<objective>" [--tier trivial|standard|heavy]
stile serve [--dev]             run the daemon in the foreground
stile mcp                       stdio MCP shim
stile sessions [--project]
stile apply <session> [--branch]
stile archive <session>
stile stats --since 14d --json
stile purge <project>
stile doctor                    check git >= 2.38, socket, config validity
```

### 8.5 Configuration

`stile.toml` (project)

```toml
[project]
name = "myrepo"
base_branch = "main"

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

`~/.config/stile/config.toml` (global): `port` (0 = random), `retention_days` (default 180), `default_adapter` (default `"manual"`), `open_browser`, `[ui]` (`motion = auto | full | reduced | off`, `code_font`) and `[keys]` (action to key overrides).

---

## 9. Exact setup

### 9.1 Prerequisites

Go 1.26 or later; Node 22.12 or later (24 LTS recommended) with pnpm 12; git 2.40 or later; make; a harness with MCP and plugin support (Claude Code), already authenticated (headless `-p` mode and Linux `bubblewrap`/`socat` only needed if opting into the M4 headless driver or `[run] sandbox = "bwrap"`).

### 9.2 Repository layout

```
stile/
  cmd/stile/main.go
  internal/
    daemon/        http server, sse, auth, static serving
    ledger/        event log, index, rebuild
    gitx/          worktree, commit, restack, apply, merge-tree wrappers
    review/        drafts, threads, anchors, suggestions
    stale/         staleness engine
    checks/        setup and check runner
    driver/        adapter interface and claude-code adapter
    rules/         evidence gate, backups, audit
    stats/
    mcp/           tool handlers and stdio shim
    config/
  schemas/         JSON Schema: single source for API and MCP types
  web/             vite + react + typescript (dist/ is embedded)
  plugin/
    .claude-plugin/plugin.json
    agents/        researcher, planner, plan-reviewer, implementer
    skills/        stile-protocol, stile-rules, stile-setup-draft, stile-retro
  testdata/        fixture repos and golden restack scenarios
  Makefile
```

### 9.3 Stack and build

- Go: standard `net/http` (1.22 routing), `modernc.org/sqlite` (pure Go, no CGO), `fsnotify`, an MCP Go SDK (verify the current official one first).
- Web: Vite, React, TypeScript, TanStack Query + Router + Virtual, CodeMirror 6 (`@codemirror/merge`, replacing `react-diff-view`), Tailwind 4, zustand, CSS transitions plus Web Animations API.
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

- `go:embed` fails if `web/dist` does not exist at compile time. Commit a placeholder `web/dist/.gitkeep` and build the web app first.
- The server must serve `index.html` for unknown non-API routes (SPA fallback).

### 9.4 Install and plugin

1. `make build && install -m 0755 bin/stile ~/.local/bin/stile && stile doctor`.
2. Register the MCP server (`claude mcp add -s user stile -- stile mcp`) and install `plugin/` into Claude Code (or pass `--plugin-dir` until user-scope install is verified). The plugin ships no `.mcp.json` so tool names stay `mcp__stile__*` across modes.

### 9.5 First run

1. `cd ~/code/myrepo && stile open .` registers the project and opens the UI.
2. The UI says "No stile.toml". Click "Draft config" (or write `stile.toml` / run `stile-setup-draft` in Claude Code). Review the commands and approve it.
3. `stile new "add rate limiting to login" --tier standard` creates the session and worktree and runs setup.
4. Open Claude Code in the printed worktree path and tell it what to work on (interactive default). If you opt into the headless driver (`M4`), the first turn starts automatically.
5. Review the plan tree and submit. Step through the hunks, comment, suggest or edit, and submit. Repeat.
6. Apply, as commits or as a branch.

---

## 10. Project plan

### 10.1 Milestones

| M | Scope | Exit criteria |
|---|---|---|
| M0 Spike | Daemon skeleton, project registry, `stile new`, worktree and shadow branch, MCP shim with `begin_subtask`, `commit_subtask`, `annotate_hunks`, event log, `stile show` in the terminal | A real agent session produces annotated subtasks that can be printed from the CLI |
| M1 Read-only UI | Routing, tree, step mode, keybinds, motion, responsive layout, diff view with why, SSE, setup and checks with approval | You can step through a real task by keyboard, forward and back, in full page and in a narrow panel, with several sessions in tabs |
| M2 Review loop | Drafts, comments, submit, threads, `get_status` queue, plan gate, revisions, restack, outdated anchors, manual continue | The loop works end to end: comment, agent revises, thread outdated or addressed |
| M3 Edit, stale, apply | Direct edits, suggestions, staleness, Apply | You can correct code in the UI, descendants restack or go stale correctly, and approved work lands on a branch |
| M4 Driver *(opt-in, deferred)* | Headless adapter (`adapter = "claude-code"`), automatic turns, cancel, allowlist | Submit starts the next turn with no terminal interaction (core M0–M3, M5, M6 work interactively without M4) |
| M5 Learning | Tags and categories, rules feed and gate, stats, retro skill | One weekly retro run produces a reviewable proposal from real logs |
| M6 Polish | Purge and retention, `doctor`, release builds | Daily-drivable on two projects for a week |

### 10.2 Tests

- **gitx:** table tests on temporary repos, and golden restack scenarios (clean, conflict in the middle, rename, binary file, mode change, CRLF). Restack with no change is a no-op.
- **Steps:** applying all steps equals the final file; applying then reverting n steps returns the base.
- **Staleness:** one test per cause in F13, including "sibling is not stale".
- **Anchors:** line mapping across insert, delete and rewrite.
- **Driver:** a scripted fake harness (edits the worktree and calls MCP) for integration tests with no model.
- **Log and gate:** append-only, nothing dropped at write time; stats and retro read only from the log; evidence gate accept and reject cases.
- **UI:** Playwright at 1400, 900 and 360 px container widths, with reduced motion on and off; frame-time benchmark for stepping on a 5,000-line file; keymap has no duplicates, no browser-reserved combos, and keys are inert while typing.
- **Security:** Host and Origin rejection, path traversal, missing token.

### 10.3 Security

Bind to `127.0.0.1`. Auth uses a bearer token exchanged from a single-use `#k=<code>` URL fragment and stored in `localStorage` (no cookies, preventing cross-port leaks to local dev servers). Check the Host header and the Origin on mutating requests. The Unix socket is mode 0600 (serving only the 19 agent tools). The file API is restricted to the worktree and the main repo. Setup and check commands run only after you approve their hash.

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

1. Should `stile.toml` always be committed, or live per user for repos you do not own?
2. The hunk grouping distance (8 lines) and size cap (40) are guesses. Tune from M1 use.
3. Can the agent withdraw a future-scoped directive when it judges it satisfied? Currently only you can.
4. Should the agent be able to attach optional notes to individual steps, or is the hunk-level why enough?
5. Motion library or CSS view transitions? Decide in M1 by bundle size and frame times.

### 10.6 Key decisions

| Decision | Choice | Reason |
|---|---|---|
| Name | stile | The gate between agent and codebase |
| Who writes code | The agent edits the worktree; Stile derives hunks | Agents are unreliable at authoring diffs |
| Turn model | Turn-based, no blocking waits | Blocking calls time out and die with the terminal |
| Source of truth | Append-only JSONL plus git | Rebuildable, greppable, readable by the harness |
| Data location | `~/.local/share` and `~/.local/state` | Global, so retro spans projects; no repo pollution |
| Project identity | Root commit hash | Stable across moves |
| Suggestions | Applied by Stile | Deterministic, no tokens |
| Rule changes | Agent discretion with evidence gate and revert | Autonomy with audit |
| Self-improvement | Selective, from repeated human-tagged mistakes; the log stays full | Selectivity at modification time, not write time |
| Step granularity | `git diff -U0` blocks merged within 2 lines | Smallest meaningful unit, deterministic, steppable in the browser |
| Layout | Container queries, three tiers | Works full page and in a narrow panel or iframe |
