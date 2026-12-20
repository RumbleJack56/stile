# Stile TODO

Open work only. What exists is in `handoff.md` and `git log`; the spec is `Stile-PRD.md` (decisions in its section 10.5). Each step is one thin slice that runs when it is done; propose it and wait for a yes before building (handoff rule 2).

**Before any new feature (owner's order: make it work, test it on a real workflow, then improve):** run the real-workflow test that has not been done. In a real project, not a scratch repo: `stile init`, commit the setup, `stile open`, create a session, start Claude Code in the worktree path, give it a real task and watch. Fix what breaks first. The lean skill is the piece to watch; also try Sonnet, since the help text was measured only on Haiku.

## Next steps

### 1. Live updates for the code (PRD R6.2, R9.1)

The SSE stream exists (`GET /api/events`) but carries only `activity`. Make a new commit, a worktree change and a new annotation appear on the open session page within about 2 seconds, with no reload, no scroll jump, and without touching an open comment box, the selected commit or step mode.

**Decision for the owner first (check-libraries-first):** how to notice changes. Recommendation: poll git, no new dependency. While at least one page is subscribed to a session, the daemon checks every 2 s a fingerprint of that session (branch tip sha, plus a hash of `git status --porcelain=v2 -z` for the worktree) and publishes a `changed` event when it differs; nothing runs when no page is open. The alternative is fsnotify (instant, but a recursive watch with ignore rules for `.git` and `node_modules`, and inotify limits on big repos). Annotation, comment and review writes publish `changed` directly, so they need no polling.

Plan: a `changed` event `{project, session}` on the existing hub; a subscriber count per session so the poller starts and stops with the pages; the web store calls `router.invalidate()` on it for the open session only (it already does this for `activity`); keep what the human is doing (scroll position, `?commit=`, `?hunk=&step=`, an open composer) and show a small "N new commits" cue instead of jumping when the human is viewing an older commit. The Refresh button stays as the fallback.

*Done when:* the agent commits in a scratch worktree and the commit shows in the open page's list within a couple of seconds, an annotation shows on its hunk, and neither moves what the reader is looking at.

### 2. Review loop, slices 2 and 3 (owner, 2026-12-20; PRD F10, 10.5 item 13)

Slice 1 (comments, Submit for revision, `stile review`, `stile review done`) is built; each submit is pinned at `refs/stile/<sid>/review-<n>`. Do live updates (step 1) before or right after slice 2 so the agent's replies appear without Refresh. Ask before each slice.

- **Slice 2: the agent answers, you move through the stages.**
  - CLI: `stile review reply --comment <id> --status addressed|wont_do --text <text> [--commit <ref>] [--json]` (`--commit` defaults to HEAD; `stile review` then also prints earlier replies and resolved marks so a second round shows the history).
  - Daemon: a comment gains `Resolved` and `Thread []Reply{Author, Status, Text, Commit, At}`; a human reply is a new comment in the next round with `InReplyTo` set to the root; `POST .../comments/{c}/replies` (agent, only on submitted rounds) and `PUT .../comments/{c}/resolved` (human). `describeSession` becomes a view: `live`, `review=<n>` (commits up to that round's tip, plus its uncommitted snapshot as the last entry) and `range=since-<n>` (one diff from that round's pinned code to the live end, each hunk's why looked up by id). Past stages are read-only (comments refused).
  - Web: a stage strip (Now, Review n ... Review 1), a banner in a stage view ("The code as it was when you submitted Review 2", with "Changes since this review" and "Back to now"), `<` and `>` added to the key catalog, threads with the fix commit as a link, Reply, Resolve and Reopen, Reviews rows that open their stage.
  - *Done when:* the agent's reply shows under its comment, and you can step back to Review 1 and see the old uncommitted changes.
- **Slice 3: accept hunks, whole-session view.** `accepted.json` keyed by hunk id (a reworked hunk gets a new id, so it is unaccepted by itself), `PUT .../accepted`, an Accept toggle and the `a` key, an `accepted` column in `stile hunks` and its JSON (plus one clause in the guide: leave accepted hunks alone unless a comment requires it), `range=whole` (base to tip) with "n of m accepted". Not included: hiding accepted hunks (it interacts with the position-based `?hunk=`), Apply, a per-commit rollup. *Done when:* an accepted hunk stays accepted over a reload and drops when the agent changes it.
- Not yet done: the real-Claude check of slice 1 (a haiku run that reads a review, fixes forward and closes it) was only run in a scratch repo; do it in the real workflow test.

### 3. Apply (PRD F15, R6.4)

A button that moves approved commits onto the human's branch, as commits (cherry-pick) or as a branch, only when the files touched are clean in the main checkout; the page says whether the real branch moved since `base_commit`; a conflict aborts cleanly and says what to do. Needs a decision on R15.4's `Stile-Subtask` trailer now that subtasks are gone. Readiness rule (F15): every hunk of the whole-session diff accepted. *Done when:* Apply lands an approved commit on a scratch repo's branch, and a conflicting one changes nothing and says why.

### 4. Setup and checks (PRD F5)

`stile.toml` gains `[setup]` and `[[checks]]`. Config is code execution, so the page asks for approval pinned to the config's content hash before anything runs. Setup runs when the worktree is created; checks run after each new commit with a timeout; results show per commit and in `stile status`. *Done when:* a repo whose setup is `pnpm install` runs it after approval, and a failing check shows red on its commit.

**Later (not steps yet, expand when they come up):** suggestions and direct edits (F10; CodeMirror 6, present the library choice first), event log, tags and categories (F17), rules gate and feed, stats and retro (F18, F19), archive, purge and retention (F21), worktree lock (R2.2), Host and Origin check (10.3), split diff and container-query tiers (F9), moved-repo confirmation, headless driver (F16, opt-in).

## Queued (decided, not steps yet; say which should move up)

- **Free ranges and "not yet on main".** From and To pickers (session start or any commit, up to the latest or the uncommitted changes) and presets "Uncommitted", "Newest commit", "Not yet on main" (merge base with the human's HEAD to the tip, GitHub's PR rule, so code others merged is left out without a marker). Commits already on main are greyed. Sessions do not store their starting branch, so "main" is the HEAD of the human's checkout at view time.
- **Plan and subtasks (PRD 10.5 item 8).** The agent adds them with `stile` commands; Stile only stores and shows them, includes them in `stile status` and has a command to read them. The skill must not mention them before they exist. Trim PRD F3, F14, F16 when built.
- **Design review leftovers** (UI critique of 2026-12-21; the rest was applied): a sticky bottom "Send review" bar when drafts exist; the Sessions page showing commit count, size, drafts and agent state (or removing it, since the rail lists the same titles); Projects cards showing the latest session and its state; auto-collapse the rail below 1280 px and the panel below 1100 px; one line-number column on the diff below 600 px; 44 px touch targets on coarse pointers; a per-hunk "viewed" mark with a progress count; drop the panel's duplicate Stepping block and Commit move row; palette default row and match highlighting; the shortcuts overlay in columns.
- **Project switcher** in the rail (today: the wordmark, `g p` or the palette).

## Open decisions

- Default session view (uncommitted changes if any, else the newest commit) is my reading of the owner's words; built that way.
- Project id is a random 16-hex id in git config, not the root commit hash (my call; changing it touches `gitdeps.LoadOrCreateProjectID` and PRD R1.2, 7.1, 10.6).
- PRD open questions 2 to 5 (section 10.5).
- The gitignored skills (`modern-web-guidance`, `design-taste-frontend` with its inert Stop hook and about 120 MB, `taste-copywriting`, `.taste-skill/`, `skills-lock.json`): decide whether to commit, trim or remove any.
- Whether the hand-built search palette should become `cmdk` (it works and passes axe).

## Known gaps (fix when they bite)

- Diff view: `\ No newline at end of file` markers are dropped; a diff is read whole into memory with no size cap; a rename shows as delete plus add; a merge commit's size counts everything it brought in.
- Annotations are per commit sha, so a rewritten commit loses its explanations; the uncommitted changes cannot be explained; an edited hunk loses its explanation (new id, on purpose).
- `stile status` could say whether the worktree is on its shadow branch. The `commit:` notice overstates its reason for the skill (Claude Code reads it from the main checkout) but stays by owner decision; consider rewording.
- A skill already copied into a repo goes stale when the binary changes (`init` never overwrites); if that bites, have `init` compare or add `init --refresh-skill`.

## Every slice

Update the docs with the code: the command's page in `internal/manual/pages/`, its `Usage` and `Who` in `cmd/stile/main.go`, one row in the skill's command table (the skill stays lean, about 3 KB), `terms.txt`, `handoff.md` (standing facts only, no history), this file, and the PRD only when a decision changed. Run `stile help <command>` as the agent would read it.
