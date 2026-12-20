# Stile TODO

Open work only. What is built is in `handoff.md`, the spec is `Stile-PRD.md` (decisions are in its section 10.5). Each step is one thin slice that runs when it is done. Steps 1 and 2 are next, in order; step 3 (the review loop) is in progress, slice 1 built; steps 4 and 5 are the major steps after them, written shorter on purpose and expanded when they come up. "Remaining" at the end of the steps is everything else in the PRD, in one line. Built: the web UI restyle (two-level sidebar, search palette, Settings page with theme and motion, green accent, pill composer; uncommitted), the keyboard layer (registry, `?` overlay, accessibility pass), step mode (`j`/`k`, `?hunk=&step=`) and the agent's hunk explanations (`stile hunks`, `stile annotate`, hunk ids, the agent's order).

Before any new feature: the owner's order is make sure what exists works, test it on a real workflow, then improve. That real-workflow test has not been done yet: in a real project (not a scratch repo) run `stile init`, commit the setup, `stile open`, create a session, start Claude Code in the worktree path, give it a real task and watch. Fix what breaks first. The lean skill is the piece to watch.

## Next steps

1. **Settings: code font and key rebinding.** (Owner request; PRD 8.5 `[ui]`, `[keys]`.) The Settings page exists (theme and motion, in `localStorage`, plus the keyboard and project panels). Still open: a code font choice and key bindings that rebind the keyboard registry (`web/src/keys.ts`; a layout that needs AltGr or Option for `[`, `{` or `}` has no way to type them until this exists).
   *Done when:* a rebound key works and survives a reload.

2. **Live updates for the code.** (PRD R6.2, R9.1.) The server-sent-events stream exists (`GET /api/events`, built with the agent activity state: it carries `activity` events and the page refreshes when a session starts or stops working). Still open: events for what the agent changes, so a new commit, a change in the worktree or an agent's annotation appears on the open session page without Refresh and without moving what you are looking at. Present the choice for detecting worktree changes first (fsnotify as in the PRD, or polling git). Refresh stays as the fallback.
   *Done when:* the agent commits in the worktree and the commit shows in the open page's list within a couple of seconds, with no reload and no jump.

3. **Review loop** (owner, 2026-12-20; PRD F10, 10.5 item 13). Three slices, each one thin and run end to end; ask the owner before each next one.
   - **Slice 1, comment and submit for revision. Built.** Comments on a hunk or a line, an overall note, drafts on the server, Submit for revision pins the reviewed code at `refs/stile/<sid>/review-<n>`, `stile review` and `stile review done`, the reviews list on the page.
   - **Slice 2, the agent answers and you move through stages.** `stile review reply --comment <id> --status addressed|wont_do --text ... [--commit <ref>]`; human replies, resolve and reopen; a stage strip (Now, Review n ... Review 1), `?review=n` to see the code, comments and replies as they were, `?range=since-n` for the changes since a review, keys `<` and `>`; `describeSession` becomes a view. *Done when:* the agent's reply shows under its comment, and you can step back to Review 1 and see the old uncommitted changes.
   - **Slice 3, accept hunks and the whole-session view.** `accepted.json` keyed by hunk id (a reworked hunk is unaccepted by itself), `PUT .../accepted`, `a` key and an Accept toggle, an `accepted` column in `stile hunks`, `?range=whole` (base to tip) with "n of m accepted". Not included: hiding accepted hunks, Apply, a per-commit rollup. *Done when:* an accepted hunk stays accepted over a reload and drops when the agent changes it.
   Live updates (step 2) should come before or right after slice 2, so the agent's replies appear without Refresh. Not built: the real-Claude check of slice 1 (a haiku run that reads a review, fixes forward and closes it) was done only in scratch; do it on a real workflow.
4. **Apply.** (PRD F15, R6.4.) A button that moves approved commits onto the human's branch, as commits (cherry-pick) or as a branch, only when the files touched are clean in the main checkout; the page also says whether the real branch moved since `base_commit`. A conflict aborts cleanly and says what to do. R15.4's `Stile-Subtask` trailer needs a decision now that subtasks are gone.
   *Done when:* Apply lands an approved commit on a scratch repo's branch, and a conflicting one changes nothing and says why.

5. **Setup and checks.** (PRD F5.) `stile.toml` gains `[setup]` and `[[checks]]`. The config is code execution, so the page asks for approval pinned to the content hash before anything runs. Setup runs when the worktree is created (link, copy, retrigger on a lockfile change), checks run after each new commit with a timeout, and results show per commit and in `stile status`.
   *Done when:* a session in a repo whose setup is `pnpm install` runs it after approval, and a failing check shows red on its commit.

**Remaining (not steps yet, expand later):** suggestions and direct edits (F10), event log, tags and categories (F17), rules gate and feed, stats and retro (F18, F19), archive, purge and retention (F21), worktree lock (R2.2), Host and Origin check (10.3), motion, container-query tiers and split diff (F9, R6.3), `GET /projects` and moved-repo confirmation, headless driver (F16, opt-in).

## Queued (decided, not steps yet; say which should move up)

- **Free ranges and "not yet on main".** (Owner: "the most flexible".) From and To pickers (session start or any commit, to any commit up to the latest or the uncommitted changes) and presets: "Uncommitted", "Newest commit", "Not yet on main" (merge base with the HEAD of the human's checkout to the tip, which is GitHub's PR rule, so code other people put on main and that was merged into the branch is left out without any marker). Commits already on main are greyed in the list. Sessions do not store the branch they started from, so "main" is the HEAD of the human's checkout at view time.
- **Plan and subtasks.** (PRD 10.5 item 8.) The agent and its harness make them and add them with `stile` commands; Stile only creates, reads, updates and deletes them, shows them on the session page, includes them in `stile status` and has a command to read them in full. The skill must not mention these commands before they exist. The PRD's F3 (`commit_subtask`), F14, F16 and the queue go further than this decision; trim them when this is built.
- **Direct edits of plaintext items.** (PRD R10.7.) Edit a worktree file in the page (CodeMirror 6; present the library choice first) and save it as a human revision.

## Unconfirmed by the owner

- **Default view of a session:** the uncommitted changes if there are any, otherwise the newest commit (my reading of "newest commit as base, show what is uncommitted"; the fallback exists because the guide tells agents to leave the worktree clean). Built that way.
- **Project id:** a random 16-hex id in git config, not the root commit hash (my call). Changing it means `gitdeps.LoadOrCreateProjectID` and PRD R1.2, 7.1, 10.6.
- PRD open questions 2 to 5 (section 10.5).
- The installed skills (`modern-web-guidance`, `design-taste-frontend`, `taste-copywriting`, `.taste-skill/`, `skills-lock.json`) are gitignored "for now" (owner, 2026-12-21); decide later whether to commit any of them, strip the `design-taste-frontend` Stop hook, or remove it (about 120 MB). The original `logo.webp` in the repo root is still untracked.
- Whether the hand-built search palette should become `cmdk` (check-libraries-first rule; the native `<dialog>` version works and passes axe).

## Follow-ups noticed while building (none is a step; the owner decides if and when)

- **Automate the agent's working state.** `stile work start` and `stile work done` rely on the agent following the skill. Claude Code hooks (`UserPromptSubmit` and `Stop`) could call them without the agent remembering; `stile init` would have to write hooks into the repo's `.claude/settings.json`, which edits a file the human owns, so it needs the owner's yes. Other agents (agy, pi, omp) have their own hook systems.
- **Project switcher.** The rail shows only the current project's sessions; the way to another project is the wordmark (Projects page), `g p` or the palette.

- **The commit notice may overstate its reason.** Claude Code 2.1.353 loaded `stile-protocol` from the main checkout's `.claude/skills` even though that copy was uncommitted and absent from the worktree, so "the agent cannot see these files until you commit them" is not true for the skill (it still holds for `stile.toml` and for harnesses that do not look at the main checkout). The notice stays by owner decision; consider rewording.
- `stile status` could say whether the worktree is on its shadow branch (an agent once ran `git switch --detach` in a worktree and `base set` then refused with a 409).
- **Diff view gaps.** `\ No newline at end of file` markers are dropped, so a change that only adds or removes the final newline shows as an identical `-`/`+` pair. A diff is read whole into memory with no size cap, so a commit that adds a huge generated file makes a large response. A renamed file shows as a deletion plus an addition (`--no-renames`). The uncommitted view runs `git add -A` on a temporary index on every request (cheap here, revisit on big repos) and writes loose blob objects into the repo's object store (harmless, collected by `git gc`). A merge commit's size counts everything it brought in, so it is usually flagged large.
- **Annotation gaps.** Explanations are stored per commit sha, so a commit the agent rewrites (amend, rebase, which the guide forbids) loses them; the uncommitted changes cannot be explained (they have no commit); a hunk keeps its explanation only while its changed lines stay identical (an edit changes the id on purpose); the `--stdin` JSON form works, but Claude Code in headless mode with an allowlist refuses the heredoc ("a quote after an opening brace ... can't be checked") and also refuses reading a file outside the working directory, so the manual and skill make one `--hunk` call per hunk the default. Nothing checks that a `why` is a reason rather than a description of the code; the page just shows it.
- The help system and the skill rules were measured only with Haiku. Try Sonnet on the same prompts before relying on them.
- The skill and `stile help guide` carry the same rules, so a skill already copied into a repo goes stale when the binary changes (`init` never overwrites it). If that bites, have `init` compare, or add `stile init --refresh-skill`.
- Two simultaneous `stile open` after a rebuild can leave two daemons (the concurrent-start race the owner accepted).

## Every slice

Update the docs with the code: the command's page in `internal/manual/pages/`, its `Usage` and `Who` in `cmd/stile/main.go`, one row in the skill's command table (the skill stays lean, about 3 KB, one-line rules), the glossary `internal/manual/pages/terms.txt`, `handoff.md`, this file, and the PRD only when a decision changed. Run `stile help <command>` as the agent would read it.
