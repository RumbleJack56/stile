# Stile TODO

The build list for v1, in order. Why this order, and what comes after v1: `docs/ROADMAP.md`. Evidence: `docs/findings.md`. Older designs: `docs/design-parallel-sessions.md`.

Groups A to I are approved. Each slice is one pull request, stacked on the one before (`handoff.md`, "How to work with this owner"). Stop before J.

A ticked box is in `main`. "Built, in #12" is finished and waits in that pull request; tick it when the pull request is merged. "In work" is being built now. An open box with neither is not started.

## A. Housekeeping

- [x] Move the PRD to `docs/PRD.md`, write `docs/ROADMAP.md`, rewrite this file, move old findings and designs into `docs/`.
- [x] Delete the merged `worktree-agent-*` branches and their worktrees. Ignore `.claude/worktrees/` and `web/.taste-skill/`.
- [x] **A1 (S). Trim the PRD.** Replace staleness, restack, revisions, threads, directives, the queue and the MCP-style capability table with one "Dropped" list. Replace its milestones with a link to the roadmap.
- [x] **A2 (S). Correct old statements.** `handoff.md` (Apply "not built", port `127.0.0.1:0`, breadcrumbs), `overview.txt` ("no apply command yet"), `status.txt` (no `brief` in the JSON).
- [x] **A3 (S). Remove code comments.** The rule is none, and there are about 30 comment lines. Rename where a comment carried the meaning.

Then run `make install`: the installed `stile` is older than the last fixes.

## B. Honest accept

- [x] **B1 (S). Accept what has no hunks.** Binary files, mode changes, empty files and `-diff` files become cards you accept.
  - An id from the path, the reason, and the old and new mode and blob. `ledger.go` parses these from the patch header, so `DiffPatch` needs full blob ids.
  - They count in "N of M accepted", in Accept all, and in what blocks Apply. A `-diff` text file is no longer called binary.
  - Files: `ledger.go`, `annotations.go`, `apply.go`, `overview.go`, `Overview.tsx`, `Review.tsx`.
  - *Done when:* a session with only a binary, only a `chmod` or only an empty file stays blocked until its card is accepted.
- [x] **B2 (S). Accept per commit.** `accepted.json` keeps the hunk id under its commit. The request names the commit. No migration: there is no real data.
  - Files: `accepted.go`, `annotations.go`, `api.ts` and its callers.
  - *Done when:* adding a line, reverting it and adding it again asks for three accepts.

## C. Stays up

- [x] **C1 (M). Locks, time limits and a clean stop.**
  - One lock per session, one Apply lock per project, a separate one for the heartbeat.
  - All git calls go through one helper with a time limit that kills git and its children. The error names the command and the limit.
  - `Serve` waits for running requests before it returns, so a stop or an upgrade cannot cut an Apply short.
  - Files: `git.go`, `projects.go`, `sessions.go`, `reviews.go`, `activity.go`, `apply.go`, `server.go`.
  - *Done when:* with one Apply hung on a signing prompt, `stile status` in another session answers at once, and a normal stop mid-Apply leaves it finished and recorded.
- [x] **C2 (S). Many tabs.** A hidden tab closes its live stream. When shown again it refreshes and reconnects. Browser Back shows current data.
  - Files: `activity.ts`, `server.go`.
  - *Done when:* eight tabs all load in Firefox, and a tab you return to is current.
- [x] **C3 (S). Keep a typed comment when its commit is rewritten.** When the agent amends or drops the commit you are reading, the page is replaced by an error and a half-typed comment is lost. Keep the text and say that the commit changed.
  - *Done when:* amending the commit you are commenting on keeps the text, and you can still send it.

- [ ] **C4 (S), built, in #12. Keys and hidden hunks you can trust.** In hunk view `j` and `k` always move one hunk; step view keeps reading to the end first. Fast presses are never lost, `h` and `l` included. The page always says when hunks are hidden.
  - *Done when:* `j` four times at 50 ms moves four hunks, and a subtask with 4 or 5 hunks says how many are hidden.

## D. Crash recovery

- [x] **D1 (S). Skill where agents look, and kept fresh.** Install it in `.agents/skills` and link it from `.claude/skills`. `stile init` says when a repo's copy is old and offers the update; it never overwrites an edited copy silently.
  - First in this group, because the slices below change the skill, and today no change reaches a repo that is already set up.
  - Files: `skills.go`, `init.go`, `init.txt`.
- [ ] **D2 (M), built, in #11. Know whether the agent is alive.** `stile work start` records the agent's process id, its start time and the chat id.
  - Claude Code gives commands `CLAUDE_PID` and `CLAUDE_CODE_SESSION_ID` (seen in 2.1.358). For others, walk up from the command to the first process that is not a shell. If nothing can be seen, keep the 15-minute rule.
  - States: working, quiet (alive but silent), stopped (process gone). Stopped shows as a marker on the session wherever it is listed; later slices reuse that marker for other issues.
  - A second agent is warned, not refused: it is told another agent is live here, that two agents in one session overwrite each other, and that a separate session is preferred. The skill has it stop and ask the human first. The page shows both.
  - Files: `work.go`, `activity.go`, `activity.ts`, `Activity.tsx`, `SKILL.md`, `work.txt`.
  - *Done when:* killing the agent shows "stopped" within seconds, and a second agent beside a live one asks before it edits.
- [ ] **D3 (M), built, in #15. Hand over.** A new command (proposed name `stile handover`) prints what a new agent needs: brief, commits with their whys, open comments, unexplained hunks, uncommitted files, a leftover git lock or half-done git operation, the last note, and when the last agent was heard.
  - `stile status` says when there is unfinished work, and points to it. The skill: finish leftovers first, save the plan at the start, and update a "now / next" note at every commit.
  - Agent commands start the daemon when none is running. They never replace one of another build.
  - When the agent has stopped, the page says so and shows two commands to copy: continue that exact chat, or start fresh from the handover. It says that continuing an old chat re-reads all of it and may cost more tokens. Stile never runs the agent.
  - Files: new `handover.go`, `status.go`, `client.go`, `workspace.go`, `GetStarted.tsx`, `SKILL.md`, manual pages.
  - *Done when:* an agent killed after a commit is replaced, and the new one explains the missing hunks and deals with leftover files unprompted.
- [ ] **D4 (M), built, in #18. Crash context.** Nothing may depend on the dead agent's last words.
  - The handover names the dead agent's chat log and says to read only its end. Stile never copies or parses it.
  - Before a new agent takes over, uncommitted files are pinned under `refs/stile/<session>/`. The handover marks them as possibly half-written: read the diff and run the tests before building on it.
  - Each `stile` call is logged with its time.
  - Files: `handover.go`, `activity.go`, `reviews.go` (the pinning), `SKILL.md`.
  - *Done when:* after `kill -9` mid-edit, with no note since the last commit, a fresh agent says what was being done, checks the half-written files and finishes the task.

## U. The page

Details, and what must not get lost: `docs/design-page.md`.

- [ ] **U1 (M), built, in #16. One next step.** The top of the overview is one sentence and one button that follow the state. Apply and Submit live there.
- [ ] **U2 (M), built, in #19. What is new, what is left.** Accepted marks in the panel, "new since review", replies linked to their fixes, your overall note readable after sending.
- [ ] **U3 (M), built, in #28. Room for the code.** Title and Submit in the top bar, accepted subtasks fold.
- [ ] **U4 (M), built, in #21 and #22. Quiet frame, honest when broken.** One logo, smaller search, `claude` only, a strip when Stile has stopped, working error pages. Split it if it is too big.
- [ ] **U5 (S), built, in #30. Home on one screen.** A greeting, the three latest sessions with Continue on the first, Open project (a modal, with New session on each project), and help for a missing project.

## E. Safe Apply

- [ ] **E1 (M), built, in #23. See it before the click.** The overview says "applies cleanly: 3 commits, 2 already on main" or lists the conflicting files with the commits on each side.
  - A failed Apply is one sentence with the real cause, and git's output behind a disclosure. A signing failure is not called a conflict.
  - Read-only: `merge-tree --write-tree`, `git cherry`, `merge-base`. Cache by the two tips.
  - Files: new `predict.go`, `git.go`, `apply.go`, `overview.go`, `Overview.tsx`.
- [ ] **E2 (L), built, in #24. Apply in one step.** Build the result off the checkout with `merge-tree` and `commit-tree`, then `git merge --ff-only`.
  - Squash by default, Replay as a toggle. The request carries the tips the human saw; if either moved, ask to refresh.
  - Record the intent before the last step, and settle it when the daemon starts.
  - After any failure or time-out too, not only at daemon start, Stile checks whether the branch already is at the target and records it as applied (a hanging post-merge hook proved this).
  - `doctor` asks for git 2.40.
  - *Done when:* `kill -9` at any point leaves `main` either untouched or fully applied and recorded.

## F. Better hunks

- [ ] **F1 (M), built, in #14. Split where a reader would.** A block over 40 lines is cut where a section starts (a blank line, then an unindented line with an indented one below it), else at any blank line, and between long removed code and what replaces it. A group is also cut where a section starts between two changes. Show the enclosing heading. No language parsing.
  - *Done when:* a new file with ten functions gives about ten hunks, and an import edit no longer merges with the function below it.
- [ ] **F2 (M), built, in #17. Generated files.** `linguist-generated` in `.gitattributes`, plus a short list of known lockfiles, folds a file into one card with its size. One accept per file, no why needed. Read the attributes from the session's base commit, so an agent cannot hide its own code.
- [ ] **F3 (S), built, in #25 and #29. Renames.** A rename shows as a rename plus its real edits.
- [ ] **F4 (S), built, in #26. Limits.** A request is at most 32 MB, with a clear error past it, and replies are read whole, so `annotate`, `hunks` and Accept all work for 20,000 hunks. A snapshot of the worktree takes at most 2,000 new files and 64 MB of them; the page and `handover` name what was left out.
- [ ] **F5 (M), built, in #27. Speed and disk.** Derived hunks are kept per commit and per build, in memory and in a state folder that can be deleted. Viewing writes no object into the repo. A page's stream opens after the first fingerprint of its session. Every accepted subtask has a check.
  - *Done when:* the overview of 40 commits runs a handful of git processes instead of 138, and deleting the cache changes nothing but the first load.

## G. Damaged and finished sessions

- [ ] **G1 (M), built, in #20. Damaged sessions stay visible.** A missing worktree or branch, or an unreadable file, shows a card that says what is wrong, with Repair or Remove. A damaged `accepted.json` is set aside and counts as nothing accepted. Files are synced to disk before the rename.
- [ ] **G2 (S), built, in #31. Archive.** After Apply, offer to remove the worktree and branch. The review history and pins stay. Never automatic.
- [ ] **G3 (S), built, in #13. Refuse other sites,** so a web page cannot reach the daemon: the Host must be local, and another site cannot call Stile or show it in a frame.

## H. Several sessions at once

Designs: `docs/design-parallel-sessions.md` ("Plan of action"). That file calls these 1.2, 1.5, 1.3, 1.4 and 2.2.

Rules that hold for the whole group (owner, 2026-12-24):

- A session that is behind `main` but still applies cleanly can be applied as it is, with a note. A rebase is needed only for a conflict, or when the human wants one.
- Only Stile starts a rebase, only at the human's click, one session at a time. Applying one session never changes another.
- "Bring up to date" works only when the agent is done: no turn running, nothing uncommitted. Otherwise the button is off and says why. Nothing is queued.
- Drafts and an open review also block it, because they point at commits that are about to change.

- [ ] **H1 (M), built, in #32. Siblings.** Which other sessions touch the same files, and which would conflict, on the overview and in `stile status`. The skill has the agent ask before editing a shared file. The page says that two changes can merge cleanly and still be wrong together.
- [ ] **H2 (M). Sessions say when they need a sync.** When `main` moves, by an Apply or by hand, every session is checked again and says where it stands, without a refresh.
  - *Needs sync:* it would conflict. Shown as a marker with words, not colour alone, on the rail, the home and Sessions tiles, the overview and while reviewing. It names the clashing files and links to "Bring up to date".
  - *Behind, applies cleanly:* a quiet line on the overview only. It is not an issue, so it gets no marker.
  - *Syncing:* waiting on the agent to resolve files. *Not re-tested:* updated, but not checked by the agent yet.
  - The agent says it too: `stile status` carries `sync: needed` with the files. The agent mentions it when it ends its turn, and never rebases by itself.
  - One marker per session, showing the most urgent issue: damaged, agent stopped, needs sync, syncing, not re-tested, review waiting. D2 builds the marker for "agent stopped"; G1 and this slice add to it.
  - The check is the E1 prediction, cached by the two tips, so it runs only when one of them moves. Two Applies at once run one after the other, and the second is predicted again first.
  - *Done when:* applying one of four sessions marks exactly the sessions that now conflict, on every open page, within a few seconds.
- [ ] **H3 (L). Bring up to date, no conflict.**
  - Pin the old tip at `refs/stile/<session>/pre-sync-<n>`, then rebase in the session's worktree with hooks, autostash and signing off. After an earlier Apply, use `--onto` from the last applied tip. Commits already on `main` drop out.
  - Match old and new commits by author date, author and subject. Move the base. Copy explanations by hunk id. An accept carries only when the hunk and its context are unchanged; the rest show "changed by update".
  - Comments and pinned reviews are not rewritten. Old commit ids are looked up through the saved map.
  - The agent's chat still remembers the old files. Its next `stile status` says the branch was updated and which files `main` changed: read them again, run the tests, then report (proposed: `stile sync done --summary`). Until then Apply warns "not re-tested since the update" but still works.
  - *Done when:* a session behind by three commits, one of them its own, updates in one click, keeps its explanations and clean accepts, and its agent re-checks it unprompted.
- [ ] **H4 (M). Bring up to date, with a conflict.**
  - The page names the files and both sides' commits before the click. After it, the worktree is left mid-rebase and the branch stays at the old tip until the end.
  - `stile status` tells the agent. It edits the files, runs `git add`, then `stile sync --continue`, which may stop at the next commit. A conflict is not an error exit. If both sides changed the same behaviour, the agent asks the human first.
  - Cancel puts everything back. Every hunk from a conflicted commit needs a new accept.
  - If the agent dies halfway, the handover (D3) says a rebase is in progress, and Cancel still works.
  - *Done when:* the `Round` clash from the acceptance test is resolved by the agent, and a second run is cancelled with the branch unchanged.
- [ ] **H5 (M). Apply again.** Only the commits added since the last Apply.

## I. Review flow and skill

- [ ] **I1 (M), in work. The undecided queue.** `n` and `N` move between undecided hunks, `v` accepts and advances, `u` undoes. Review rows open their round. Keys pressed while a page loads are kept.
- [ ] **I2 (M). Tune the skill.** Trim it back to about 5 KB, then compare Sonnet and Opus on the same tasks. Watch: explaining after each commit, stopping when the ask is unclear, closing reviews.

## J. v1 check

- [ ] The four-session acceptance test (`docs/design-parallel-sessions.md`).
- [ ] The failure probes (`docs/findings.md`), run by one subagent.
- [ ] A couple of complex tasks from the owner.
- [ ] A couple of days of real use on one project.

## Known gaps (fix when they bite)

- A generated file shows only its size on the card: to look inside, run `git show <commit> -- <file>`.
- `\ No newline at end of file` is dropped. A merge commit's size counts everything it brought in.
- Uncommitted changes cannot be explained. An edited hunk loses its explanation, on purpose. Edits typed into a saved draft comment are lost when its hunk changes.
- `Prose` turns any line starting `- ` or `* ` into a list item, and a blank line splits an indented code block.
- `FilePath` (HunkView) and `splitPath` (Navigator) split a path separately.
- Scrolling inside a tall step is silent for screen readers.
- Leftovers from the design review: a sticky "Send review" bar, tile details on the Sessions page, automatic collapse at mid widths, larger touch targets.

## Every slice

Update the docs with the code: the command's page in `internal/manual/pages/`, its `Usage` and `Who` in `cmd/stile/main.go`, one row in the skill's command table, `terms.txt`, `handoff.md` (standing facts only), this file, and the PRD only when a decision changed. Run `stile help <command>` as the agent would read it. The gate is `gofmt`, `go vet`, `tsc`, `make build` and running it; no tests. Split `reviews.go` and `git.go` when a slice next touches them.
