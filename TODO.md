# Stile TODO

Open work only. What is built is in `handoff.md`, the spec is `Stile-PRD.md` (decisions are in its section 10.5). Each step is one thin slice that runs when it is done. Keep this list to 3-4 steps.

Before any new feature: the owner's order is make sure what exists works, test it on a real workflow, then improve. That real-workflow test has not been done yet: in a real project (not a scratch repo) run `stile init`, commit the setup, `stile open`, create a session, start Claude Code in the worktree path, give it a real task and watch. Fix what breaks first. The lean skill is the piece to watch.

## Next steps

1. **Keyboard shortcuts, hint bar and an accessibility pass.** (Owner request, 2026-12-20: shortcuts, shortcut hints, accessibility; PRD F8, R8.1 to R8.5.) One keyboard layer, one registry that drives both the handlers and the hints. Keys that apply to the pages that exist, from the PRD keymap: `?` opens the shortcuts overlay (a native `<dialog>`, `Esc` closes), `g s` goes to the sessions page, `]`/`[` next and previous commit (a commit is a subtask), `}`/`{` next and previous file, `J`/`K` next and previous hunk (they move focus and scroll), plus a key for Refresh (the PRD's `r` is request changes, so propose `Shift+R`). A hint bar shows the keys for the current page (R8.3), single keys are inert while typing in a field (R8.4), browser-reserved combinations are never bound. The accessibility pass covers what the audit finds beyond what is already done (skip links, landmarks, labelled regions, a status region for refresh): focus after an in-page change, 200% zoom and reflow, touch target size, forced-colors, reduced motion, and an axe-core run with zero violations in light and dark. `j`/`k` (steps) are left for step 2 and will use this layer. Retrieve the matching `modern-web-guidance` guides first.
   *Done when:* `?` lists the shortcuts, `]` and `[` move between commits, `g s` opens the sessions page, the hint bar shows the page's keys, no key fires while typing in the new-session field, and axe reports no violations.

2. **Step mode.** (PRD F7 R7.1 to R7.4, F8 `j`/`k`.) Inside one hunk, move through its change blocks (runs of added or removed lines, merged within 2 lines) forward and backward. The shown code is the base plus steps 1..n computed in the browser, the current step's lines are highlighted, and progress reads "step 3 of 7 · hunk 2 of 5". Add `?hunk=&step=` search params here (the session route only has `?commit=`). No comments yet.
   *Done when:* pressing `j` three times on a hunk shows the code with three change blocks applied and the third highlighted, and `k` takes one back.

3. **Agent explains hunks.** (PRD R3.3, R3.4, capability `annotate_hunks`.) A `stile` command lets the agent attach a `why` and an optional `alt_rejected` to the hunks of a commit, and the session page shows them next to each hunk and flags hunks without one. Hunks have no stable id yet: this step needs the fingerprint (file plus a hash of the normalised changed lines). A session with no plan still shows hunks. Question 12 (my recommendation, unconfirmed): the same command lets the agent give each hunk an order number, so hunks show in the order that is easiest to understand; hunks without one keep git's order. Then rewrite the skill and `stile help guide` around comprehension-centric delivery (PRD 10.5 item 10).
   *Done when:* headless Claude Code in a worktree commits a change, annotates its hunks through the CLI, and the page shows each why.

4. **Settings menu.** (Owner request; PRD 8.5 `[ui]`, `[keys]`.) A dialog kept in the browser's `localStorage`: theme (system, light, dark), motion (`auto | full | reduced | off`), code font, and key bindings that rebind the step 1 registry. Retrieve the `dark-mode-toggle` guide first.
   *Done when:* switching the theme survives a reload and a rebound key works.

## Queued (decided, not steps yet; say which should move up)

- **Free ranges and "not yet on main".** (Owner: "the most flexible".) From and To pickers (session start or any commit, to any commit up to the latest or the uncommitted changes) and presets: "Uncommitted", "Newest commit", "Not yet on main" (merge base with the HEAD of the human's checkout to the tip, which is GitHub's PR rule, so code other people put on main and that was merged into the branch is left out without any marker). Commits already on main are greyed in the list. Sessions do not store the branch they started from, so "main" is the HEAD of the human's checkout at view time.
- **Plan and subtasks.** (PRD 10.5 item 8.) The agent and its harness make them and add them with `stile` commands; Stile only creates, reads, updates and deletes them, shows them on the session page, includes them in `stile status` and has a command to read them in full. The skill must not mention these commands before they exist. The PRD's F3 (`commit_subtask`), F14, F16 and the queue go further than this decision; trim them when this is built.
- **Comments and review.** (PRD F10.) Comment on a hunk or line, a draft review, submit with a verdict, and the agent reading the items through a `stile` command.
- **Direct edits of plaintext items.** (PRD R10.7.) Edit a worktree file in the page (CodeMirror 6; present the library choice first) and save it as a human revision.
- **Apply.** (PRD F15.) The button that moves approved work onto the human's branch.
- **Live updates.** Server-sent events instead of the Refresh button (PRD R6.2).

## Unconfirmed by the owner

- **Default view of a session:** the uncommitted changes if there are any, otherwise the newest commit (my reading of "newest commit as base, show what is uncommitted"; the fallback exists because the guide tells agents to leave the worktree clean). Built that way.
- **Project id:** a random 16-hex id in git config, not the root commit hash (my call). Changing it means `gitdeps.LoadOrCreateProjectID` and PRD R1.2, 7.1, 10.6.
- **Question 12:** who sets the comprehension order of hunks (step 3).
- PRD open questions 2 to 5 (section 10.5).
- Whether to commit the untracked `modern-web-guidance` skill files and the original `logo.webp` in the repo root.

## Follow-ups noticed while building (none is a step; the owner decides if and when)

- **The commit notice may overstate its reason.** Claude Code 2.1.353 loaded `stile-protocol` from the main checkout's `.claude/skills` even though that copy was uncommitted and absent from the worktree, so "the agent cannot see these files until you commit them" is not true for the skill (it still holds for `stile.toml` and for harnesses that do not look at the main checkout). The notice stays by owner decision; consider rewording.
- `stile status` could say whether the worktree is on its shadow branch (an agent once ran `git switch --detach` in a worktree and `base set` then refused with a 409).
- **Diff view gaps.** `\ No newline at end of file` markers are dropped, so a change that only adds or removes the final newline shows as an identical `-`/`+` pair. A diff is read whole into memory with no size cap, so a commit that adds a huge generated file makes a large response. A renamed file shows as a deletion plus an addition (`--no-renames`). The uncommitted view runs `git add -A` on a temporary index on every request (cheap here, revisit on big repos) and writes loose blob objects into the repo's object store (harmless, collected by `git gc`). A merge commit's size counts everything it brought in, so it is usually flagged large.
- The help system and the skill rules were measured only with Haiku. Try Sonnet on the same prompts before relying on them.
- The skill and `stile help guide` carry the same rules, so a skill already copied into a repo goes stale when the binary changes (`init` never overwrites it). If that bites, have `init` compare, or add `stile init --refresh-skill`.
- Two simultaneous `stile open` after a rebuild can leave two daemons (the concurrent-start race the owner accepted).

## Every slice

Update the docs with the code: the command's page in `internal/manual/pages/`, its `Usage` and `Who` in `cmd/stile/main.go`, one row in the skill's command table (the skill stays lean, about 3 KB, one-line rules), the glossary `internal/manual/pages/terms.txt`, `handoff.md`, this file, and the PRD only when a decision changed. Run `stile help <command>` as the agent would read it.
