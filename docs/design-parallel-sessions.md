# Design notes: parallel sessions, Apply, review identity (2026-12-20)

2026-12-24: since B2, accepts are kept per commit and comments are placed in their own commit, so a sync has to copy accepts to the new shas.

Where this file cites PRD requirement ids, they are from an older version: `docs/PRD.md` wins.

Three designs written by read-only agents after the real-workflow run (see TODO.md, "Findings" and "Plan of action"). They are inputs, not decisions: where they disagree, "Plan of action" at the end of this file says which way the plan goes. The current order and slice names are in `ROADMAP.md`; "TODO" below means the TODO of 2026-12-20. Nothing here is built. Verify every git command in a scratch repo before relying on it; none was run.

## DESIGN (sonnet): sync a session with moved main
**Corrections to the brief (from the code)**
- A stale session whose changes do not clash already applies: `apply()` cherry-picks onto HEAD. `applyStatus.Moved` is only `head != session.BaseCommit`, with no ancestry test, and nothing predicts a conflict.
- `accepted.json` is keyed by hunk id for the whole session. Hunk ids hash the file and the changed lines only, so they already survive a clean rebase. What a rebase loses is the per-sha `annotations/<sha>.json`, the `commit:<sha>` comment contexts, `Reply.Commit`, and `base_commit`.
- `sessionMu` is one global mutex. Never hold it while waiting for an agent.
- `doctor` checks git 2.38. The dry run needs `merge-tree --merge-base`, which is 2.40.

**1. Flow**
Human, on the overview's Apply section (`Overview.tsx`):
- The 2 s poll in `watch.go` also fingerprints the main checkout's HEAD, so "main moved" appears live.
- The card reads: "main is 7 commits ahead. 2 of 12 commits are already on main and will be dropped. Predicted: conflict at commit 4 (orders.go, invoice.go)."
- "Bring up to date" is disabled with a reason if the worktree is dirty or main is mid-operation.
- A clean run happens at once. The card then reads "On top of main 3f2a1c9: 9 unchanged, 1 changed, 2 dropped". Hunks of changed commits get a Re-check chip and lose their tick.
- On conflict the card reads "Waiting for the agent: orders.go". It offers a copyable "tell the agent: run stile sync" and a Cancel button.

Agent: new `stile sync [--check] [--continue|--abort] [--json]`.
- The daemon does all the git work. The agent only edits conflicted files, runs `git add`, then `stile sync --continue`.
- `status --json` gains `sync`. The skill rule is: if `sync` is present, run `stile sync`.
- A conflict prints `state: conflict` plus files on stdout and exits 0. Exit 1 would trigger the skill's "report and stop".
- The agent starts a sync only when the human asked in chat.

**2. Git mechanism**
Preconditions, each refused with `requestError` 409:
- no sync in progress;
- the main checkout is on a branch, with `OperationInProgress` empty;
- the old base is an ancestor of HEAD (`merge-base --is-ancestor`);
- the worktree is on the shadow branch and clean;
- the session has no merge commit.

Prediction runs in the main repo and touches no checkout:
- Per session commit `c`, oldest first, run `merge-tree --write-tree --name-only -z --merge-base=c^ <cur> c`. `cur` starts at HEAD and advances through `gitdeps.CommitTree` of each result tree.
- Exit 1 gives the files and stops the replay. A result tree equal to `cur` means the commit is empty and gets dropped.
- `git cherry HEAD <tip> <oldBase>` lists commits already on main.

Run, under `sessionMu` for the short steps only:
1. Write `sync.json` `current`.
2. `update-ref refs/stile/<sid>/pre-sync-<n> <tip>`.
3. In the worktree: `git -c rebase.autoStash=false -c rebase.updateRefs=false -c commit.gpgsign=false rebase <HEAD>`.

I use the plain upstream form, not `--onto`. Git then drops patch-equivalent commits itself, including `cherry-pick -x` copies from an earlier Apply, and the ancestor check makes the merge-base equal the old base. The branch ref stays at the old tip until the rebase finishes, so the overview keeps showing the old state during a conflict.

Continue and abort:
- Continue is `git -c core.editor=true rebase --continue`, and it may stop again.
- Abort is `git rebase --abort`. It changes nothing.

Settle is idempotent and runs at the top of `sessionRequest` when `current` exists, so a crash, or an agent that ran `git rebase --continue` itself, still finishes cleanly:
- When no rebase is in progress and the tip differs from the pin, run `git range-diff --no-color <oldBase>..<pin> <HEAD>..<tip>`.
- Parse it by ordinal into old→new pairs marked `=`, `!` or `<` (dropped).
- Set `BaseCommit` to the target and move `current` into `history`.

**3. Stored review data**
- **Annotations:** per pair, write `annotations/<new>.json` from old entries whose hunk id exists in the new commit. A `=` pair copies as is.
  - In a `!` pair the id ignores context, so I also compare a hash of the full hunk text. A mismatch is copied but marked `context_changed`; a hunk touched by the conflict is marked `conflict_resolved`.
  - Ids that no longer exist get no why. `stile sync` lists them for re-annotating.
  - Old files stay.
- **recheck.json:** hunk id → reason, like `accepted.json`. Accepting the hunk or re-annotating it clears the mark. Sync removes marked ids from `accepted.json`, so a wrong carry-over shows up as unaccepted and Apply stays blocked.
- **Submitted comments, replies, reviews:** never rewritten. `commitNow(sha)` follows the pair chains in `sync.json` history, and the page and `stile review` use it for `Context` and `Reply.Commit`.
  - Dropped means "already on main".
  - `!` shows "changed by an update".
  - An unknown sha shows as dead. Nothing is guessed.
- **Drafts:** `Context` is rewritten only for `=` pairs. Otherwise the draft is kept with a note, and its `Quote` remains.
- **Pins:** `review-<n>` stays as is. `pre-sync-<n>` keeps the old objects alive.

**4. Touch list**
- `daemon/sync.go` (new): state, plan, start/continue/abort/settle, carry-over, `commitNow`.
- `gitdeps/git.go`: `IsAncestor`, `MergeTreeReplay`, `Cherry`, `Rebase`, `RebaseContinue`, `RebaseAbort`, `RangeDiff`, `UnmergedFiles`.
- `daemon/server.go` routes, all wrapped in `announcing`:
  - `GET .../sync` returns the plan, `current` and history.
  - `POST .../sync`, `POST .../sync/continue` and `POST .../sync/abort`.
- `overview.go` and `apply.go`: the overview gets a `sync` field and a `recheck` field on hunks. `Moved` becomes `behind` plus `diverged`. A predicted conflict becomes a readable blocker, and the Apply failure message is built from structured data.
- `accepted.go`, `annotations.go`: clear recheck marks; `reviewHunk` gains a `Recheck` field.
- `sessions.go`: the `moveBase` refusal text points to `stile sync`.
- `client.go`, `commands/sync.go` and a line in `main.go`, `commands/status.go`, `commands/doctor.go` (2.40).
- Docs: `manual/pages/sync.txt`, `base.txt`, `guide.txt` (items "Fix forward" and 5), `overview.txt` line 25, `terms.txt`, `SKILL.md` (one table row and the rebase rule), `handoff.md`, `TODO.md`.
- Web: `api.ts`, `Overview.tsx`, `HunkView.tsx`, a new `SyncPanel.tsx`.

**5. Invariants**
- **Forward only:** relaxed. History is rewritten only by Stile, at the human's request, onto current main, with the old tip pinned. The agent still never amends or rebases.
- **No merge:** kept. Rebase keeps the branch linear, so Apply's cherry-pick works. I rejected merging main in because Apply refuses merges and the first-parent listing would show main's diff.
- **`base set` refusal:** kept. It still refuses once there are commits, but now says "use `stile sync`".
- **Git only:** no markers. State lives in Stile's data dir and in `refs/stile/*`, as before.

**6. Failure modes**
- **Conflict the agent cannot resolve:** `--abort`, or the Cancel button. The branch never moved.
- **Human edits in the worktree:** the clean check blocks the start. Mid-conflict, the human's edits become part of the agent's resolution, and the `!` marks cover them.
- **Two syncs at once:** the second gets 409 (`current` exists plus the lock).
- **Main checkout dirty:** irrelevant to sync, because only HEAD is read. Apply keeps its dirty-files blocker.
- **Session partly applied:** the patch-id drop handles it. If everything drops, the card says "all on main".
- **Squash-merged on main:** patch-ids differ, so it conflicts or duplicates. The human aborts.
- **Main rewound or on another branch:** refused.
- **Agent working:** the card warns. A dirty worktree blocks.

**7. Slices**
1. **See it.** `GET .../sync`, the overview card (`behind`, drops, predicted conflict), `stile sync --check`, and a readable Apply blocker. The owner runs two scratch sessions, applies one, and sees the prediction on the other. Left out: any rewriting.
2. **Clean sync.** Button and `stile sync` for the no-conflict case: pin, rebase, base move, range-diff pairs, annotation carry, `recheck.json`. A predicted conflict refuses. The owner sees annotations kept and dropped commits gone, and Apply passes. Left out: conflicts and comments.
3. **Conflict handoff.** The conflict state, `--continue` and `--abort`, `status.sync`, the skill and guide text, and the waiting card. The owner runs a real agent through a conflict. Left out: review-data translation.
4. **Review data.** `commitNow` for comments, replies and drafts, and the "changed by an update" display. Optionally a per-pair diff of what the update changed.
5. **Adopt a hand-rebased session.** `stile sync --repair` sets the base from the merge-base. It salvages old annotations by `git patch-id` from `annotations/*.json` shas that still exist.

**8. Open decisions**
- Rebase, not merge. Recommended.
- Target is the main checkout's HEAD, not a named ref. Recommended.
- Refuse when the base is not an ancestor. Recommended.
- Conflict exits 0. Recommended.
- Minimum git moves to 2.40. Recommended.
- An undo from `pre-sync-<n>`. Defer.
- Name the main commit that replaces a dropped commit. Skip it.
- Verify in slice 2 on a scratch repo that `=` in `range-diff` implies identical context, and that `merge-tree` accepts the synthetic commits. I could not run git here.


## DESIGN (sonnet): Apply v2 and parallel sessions
DESIGN: Apply v2 and parallel sessions. Read-only work; nothing was changed.

Checks against the brief, from the code:
- `ChangedFiles` in apply.go is only the dirty-files check, from base to tip of one session. Nothing compares sessions.
- `CherryPick` passes `--allow-empty`, which only keeps originally empty commits. A commit already on main still fails (c).
- A second Apply is impossible today. `applyCheck` blocks on `applied != nil`, and `applied.json` is one object.
- `sessionMu` is one mutex for the whole daemon, not per session. Apply holds it during the whole cherry-pick, so heartbeats and annotation writes wait.
- ledger `Hunk` has no function heading, so function-level overlap needs a new git call.

## 1. Apply v2 as the human sees it
- **Prediction.** The Apply section opens with a verdict computed against the current HEAD of the checkout, before any click.
  - Clean: "Will apply cleanly to main: 3 commits, 2 already on main (skipped)."
  - Conflict: a table of file, lines, the session commit that touches it, and the main commit (sha, author, subject) that changed it too.
- **Strategies.** A two-way choice, remembered per project.
  - Replay: one commit per session commit, as today.
  - Squash: one commit per session, built from the net diff, so reverts vanish.
- **Recommendation: Squash by default.** Forward-only sessions produce noisy history, and Apply is where it should be cleaned (TODO 2). Replay stays for people who want the history.
- **Squash message.** Title is the session title. Body is the brief, then one line per live subtask (`- <subject>`). Trailers: `Stile-Session: <id>` and `Stile-Range: <merge-base7>..<tip7>`. No Co-Authored-By.
- **Replay message.** The original message plus the `(cherry picked from commit <sha>)` line, which `-x` writes today.
- **Skipped commits.** A "Already on main" list shows each skipped commit with its reason: applied before, or an equivalent patch is on main. A commit that would produce no change is skipped too.
- **Failure report.** Replaces the raw git text:
  - "Cannot apply: abc1234 'Add currency' conflicts with main in orders.go lines 40-52 (main changed it in def5678, 'Round fix')."
  - Next step: "Ask the session's agent to update from main, or edit on main first." (see section 9, decision 1).
  - The raw git output sits behind a "git said" disclosure.

## 2. The git mechanism
Everything is built off the checkout. Only the last step touches it.

1. Pin `tip` (shadow ref) and `head` (checkout HEAD) once, and use those shas throughout.
2. Merge base is `git merge-base head tip`. This replaces the stale recorded `base_commit` and fixes (c) after a rebase. With no common history it is a blocker.
3. Squash prediction: `git merge-tree --write-tree -z --name-only --merge-base=<mb> <head> <tip>`. Exit 1 means conflicts, and the output lists the conflicted files.
4. Replay prediction: for each commit c, oldest first, run `merge-tree --write-tree --merge-base=<c^> <ours> <c>`. Make `ours` for the next step with the existing `gitdeps.CommitTree`.
   - If the result tree equals the current tree, skip c as empty.
   - The first failing c is the culprit.
   - For a conflicted file, `git log <mb>..<head> -- <file>` gives the main-side commits.
5. `git cherry <head> <tip> <mb>` marks patch-equivalent commits, "already on main".
6. Real Apply, under a new per-project `applyMu`, not `sessionMu`:
   - Re-run the prediction, then `commit-tree` the result. Replay keeps the original author and uses the human's committer identity. `CommitTree` today forces the Stile identity, so it needs an author-preserving variant.
   - Then run `git -C <checkout> merge --ff-only <newtip>`.
   - It is atomic. It refuses if HEAD moved or if a dirty file overlaps. The `cherry-pick --abort` dance goes away. The reflog says "merge: Fast-forward".
7. The POST carries `{tip, head, strategy}` as the human saw them. If any has changed, return 409 "changed since you looked, refresh".
8. Dirty checkout: `DirtyPaths` is checked against the files that differ between HEAD and the result tree. Unrelated dirty files are fine.
9. Detached HEAD or an operation in progress stays a blocker.
10. Target is the checked-out branch. Applying to another branch is deferred (decision 3).
11. A later Apply:
    - `applied.json` becomes `{"applications":[{at, branch, from, strategy, tip, sources:[shadow shas], created:[shas], skipped:[{sha, reason}]}]}`.
    - Pending equals the commits after the last `tip`.
    - A squash Apply uses `--merge-base=<last tip>`, so only later work lands.
    - A legacy object is read by taking sources from the `-x` lines.
    - The "already applied" blocker becomes "no new commits".
12. Hooks do not run, as with cherry-pick. Commits are unsigned (unverified; check).

## 3. Parallel sessions
- **`overlap.go`.** New `siblings(project, session)`.
  - Tier 1: file sets from `ChangedFiles(mb, tip)`, plus uncommitted paths from a new `gitdeps.StatusPaths(worktree)` (`status --porcelain`, no snapshot).
  - Tier 2: for each pair that shares files, `git merge-tree --write-tree --name-only <tipA> <tipB>`. Exit 1 gives real textual conflicts and the files.
  - Tier 3, optional: hunk headings from `git diff -U0` give "both touch `Round`".
  - Semantic clashes are not detectable. Say so on the page.
- **Session overview.** A "Shares files with" block per sibling: files, a conflict badge, and whether the sibling is working or applied.
- **Project page.** In `Home.tsx` and the project route, a Queue panel with suggested apply order.
  - Order: ready sessions first; fewest overlaps with unapplied siblings first; then smallest net diff.
  - Each row shows its prediction against the current HEAD, which updates after every Apply.
  - Computed, not stored (decision 2).
- **Locks.**
  - Predictions take no lock, because they only write objects.
  - Apply takes `applyMu` for its whole run.
  - Two Applies serialize, and the second re-predicts.
  - The pinned `tip` means agent commits during an Apply wait for the next Apply.
  - The compare-and-swap in `--ff-only` covers the human committing at the same time.

## 4. What an agent sees
`stile status` gains a `siblings` list, in both text and `--json`:
`[{session, title, state, files_shared, conflicts_predicted, uncommitted_files}]`. The text form prints "siblings: 2 share files: orders.go (fix-round-1a2b3c, working)". The data comes from a new `GET .../siblings`.

Skill text, which also covers TODO 16:
- "If `siblings` lists a file you are about to change, or the fix reaches shared behaviour outside the ask, stop and ask the human in chat before editing. Never edit around a sibling."
- Update the `stile status` page and `terms.txt`.

## 5. Files
- **Data:**
  - `applied.json`, as above.
  - `project.json` gains `apply_strategy`.
- **Routes:**
  - `GET .../sessions/{s}/apply` returns the prediction.
  - `POST .../apply` takes `{tip, head, strategy}`.
  - `GET .../sessions/{s}/siblings`.
  - `GET /api/projects/{id}/queue`.
- **CLI:** `internal/commands/status.go`.
- **Daemon:**
  - `daemon/apply.go` is split into `apply.go` (execute), `predict.go` (new) and `overlap.go` (new).
  - `overview.go` carries the prediction.
  - `server.go` registers the routes.
- **gitdeps:** `MergeTree`, `MergeBase`, `Cherry`, `CommitTreeAs`, `MergeFFOnly`, `StatusPaths`.
- **Web:** `Overview.tsx` (`ApplySection`), `Home.tsx` (Queue), `api.ts`, `SessionPage.tsx`.
- **Manual:** `status.txt` and the skill.

## 6. Invariants
- "Copies commits with -x": kept for Replay. Squash records `Stile-Range`, so nothing becomes untraceable.
- "No merge commit": kept. Apply uses `--ff-only` and never creates a merge.
- "Apply re-checks under the session lock": changed to `applyMu` plus the pinned shas.
- "Never merge main into the shadow branch": stays for now (decision 1).
- "The checkout is protected": stronger, because the working tree is never in a half state.

## 7. Failure modes
- Checkout moved between viewing and pressing: 409.
- Dirty files that overlap the result: blocker with the file names.
- Detached HEAD: blocker.
- Empty result: "nothing to apply".
- A binary file conflict shows its path only.
- Rename detection: `--no-renames` is used throughout today, so a renamed file may show as a conflict. Say so.
- `merge-tree` needs git 2.38, which `doctor` already requires.
- Orphaned scratch objects are collected by gc.
- A daemon killed mid-Apply: `--ff-only` leaves nothing half done.

## 8. Slices
1. **Prediction and a readable report.** Squash and replay predictions, the culprit commit and main-side commit, `git cherry` skipping, and (c) fixed in the old cherry-pick path. Owner: open an overview and see "will apply cleanly" or the table. Left out: any new apply.
2. **Squash Apply.** The `commit-tree` plus `--ff-only` engine, the message, the `{tip, head}` check and `applyMu`. A strategy toggle with Replay on the same engine. `applied.json` as a list, second Apply works. Owner: apply, add a commit, apply again. Left out: siblings.
3. **Overlap on the page.** `overlap.go`, "Shares files with" on the overview, conflict badges. Owner: open two sessions on one file. Left out: queue, function tier.
4. **Agent view.** The `status` siblings field, `status.txt`, the skill row, `terms.txt`. Owner: run `stile status` in a worktree. Left out: nothing else.
5. **Queue and superseded work.**
   - Queue panel and computed order on the project page.
   - Detect a revert pair by patch-id (`git diff -R C^ C | git patch-id --stable` against the revert's patch-id).
   - Hide cancelled pairs and exempt them from the accept rule.

## 9. Open decisions
1. **Let an agent merge main into its shadow branch when the human asks?** Recommend yes, but only under Squash, because the merge base then moves and the net diff stays clean. This changes a guide rule and the "no merge commit" blocker (`BranchCommits` is first-parent). It is the real path for conflicts (TODO 1). Until decided, the report says "ask the agent".
2. **Persist a queue (`queue.json`)?** Recommend no. Compute it.
3. **Apply to a branch other than the checked-out one** (`update-ref`, working tree untouched)? Recommend later.
4. **Accept rule under Squash.** Recommend keeping "every commit hunk accepted" until slice 5 exempts cancelled pairs.
5. **Per-subtask squash.** Recommend no. A subtask is a commit today, so it is just Replay.


## DESIGN (sonnet): stable identity and since-my-last-review
STILE DESIGN: stable identity and "since my last review"

Where the code differs from the brief
- Only the sha-keyed data breaks on a rewrite. Four things are keyed by sha: `annotations/<sha>.json`, `Comment.Context` ("commit:<sha>"), `Reply.Commit`, and `statusOf` in `Overview.tsx`, which matches `comment.context === "commit:"+id`.
- Accepted flags are one session-wide map keyed by bare hunk id (`accepted.json`). Comments are placed by hunk id alone (`placeComments`). Both therefore already survive a rebase when the hunk content is unchanged, and that matches what you saw.
- Replies are built, but as a single `Reply` per comment, not the `Thread []Reply` that TODO slice 2 describes. The `reply.commit` is printed as plain `<code>`, not a link.
- `refs/stile/<sid>/review-<n>` keeps the old objects alive, so the pre-rewrite code can still be read.
- `base_commit` goes stale after a rebase (TODO finding 1), and lineage has to repair it.

## 1. Identity model

Commit identity is a change id that the daemon mints. It is the first sha the daemon saw for that commit, so every existing `annotations/<sha>.json` is already a valid change id and nothing needs migrating.
- I rejected a Change-Id trailer. The agent forgets it, Claude Code adds its own trailers, a squash loses it, and it breaks the "git only, no marker" rule.
- I rejected `git patch-id`. The set of hunk ids already is a content patch-id, and it matches our hunk model.

New file `daemon/lineage.go` has `reconcile(project, session)`. It runs from `describeSession`, `describeOverview`, `annotate`, `hunks` and the poll fingerprint. It acts only when the recorded tip is not an ancestor of the live tip, or the old base is not an ancestor of the tip. It maps each new commit in this order:
1. A `(cherry picked from commit X)` line naming a known sha. This is read from the message and is only a hint.
2. The same hunk-id set and the same subject gives `exact`.
3. `git range-diff oldBase..oldTip newBase..newTip`. A `=` pair is `exact` and a `!` pair is `carried`. The new base is `merge-base(main HEAD, tip)`, and `base_commit` is repaired to it.
4. Hunk-id overlap for the rest. Hunks from several old changes mean a squash, and a change that scatters across new commits means a split. Both are `look`.
5. Anything else is `new`.

Hunk identity keeps the content-hash id, so an edited hunk still gets a new id. A new `ledger/match.go` adds `Similarity`, `Match(old, new []Hunk)` and `InverseID`. `Match` pairs hunks within one mapped commit and file by changed-line overlap:
- 0.6 or more, unique both ways: `carried`.
- 0.3 to 0.6, or ambiguous: `look`.
- Below that: new.

Marks and what each carries:
- `exact`: the annotation and the accepted flag move over silently.
- `carried`: the annotation shows with a "carried from abc1234" tag. Accepted is dropped and the hunk shows "was accepted".
- `look`: the annotation is greyed as "may be out of date". Accepted is dropped.
- An acceptance never crosses a changed hunk.

Where the data lives
- Old `annotations/<sha>.json`, review files and `accepted.json` are never rewritten or deleted.
- The new `lineage.json` in the session dir holds the tip, the base, a sha-to-change map with subject and hunk ids, and an events list. Each event has old and new tip, the pairs with their marks, and a hunk map `newID -> {from, mark}`.
- Carry-over is resolved when read. A fresh `annotate` writes under the new id and overrides what was carried.
- Each rewrite pins the old tip at `refs/stile/<sid>/before-<k>`.
- Comments stay immutable. Their anchor is resolved through lineage when read.
- `Reply` gains `Change`, set at reply time.
- `branchCommit` maps a dead sha through lineage, so an old `--commit` still works.

## 2. Since my last review

Route: `GET /sessions/{s}/since?review=<n>`, defaulting to the latest review.

Baseline: `Review.Seen` is written in `submitReview`. It lists each commit's change id, sha, hunk ids and changed-line sets, plus the uncommitted snapshot. For old reviews it is built lazily from the pinned ref.

Tags for every live hunk, including the uncommitted snapshot:
- `unchanged`: its id is in the baseline for the same change.
- `changed`: no id match, but `Match` pairs it with a baseline hunk of the same change. The response carries the old hunk's why and the comments that were on it.
- `new`: everything else.

A commit is `new` (its change is not in the baseline), `changed`, or `unchanged`. Baseline hunks found nowhere live are listed as `gone`. The response also gives the net diff from the review's stage to the live tip, as one diff.

Replies and fix commits
- For each comment the response gives {comment, reply, fix commit as a current sha, the fix commit's hunks in the same file, anchor hunk or gone}.
- Each commit gets `answers: [c2, c5]`.
- A new commit that answers nothing is flagged "not asked for".

Superseded commits (`cancelled.go`)
- A hunk is cancelled when a later commit holds a hunk whose id equals `InverseID(a)`. That is the same fingerprint with the + and - signs swapped.
- "This reverts commit <sha>" is only a hint and cancels nothing alone.
- A commit is cancelled when all its hunks are. The pair shows as "cancelled by B" and "reverts A".
- A partial cancel is `look` and is not hidden.
- Cancelled commits are skipped by `h l H L`, the Next link and the step walk. They are excluded from accept-all, and `applyCheck` drops them from its total.
- Apply still cherry-picks both commits. Squashing at Apply (finding 2) is out of scope.

## 3. What the page shows

- The overview gets a round-end card under the brief after a submit. It reads, for example, "Review 1 · agent closed it: <summary> · 3 new commits, 2 changed hunks, 14 unchanged · 4 of 5 comments answered". It has a "Review what changed" button.
- Commit cards get tags: new, changed, unchanged, cancelled, and "answers c2, c5". `ReviewsList` rows become links to `?since=<n>`.
- Stage strip in `SessionPage.tsx`: Now, Since Review n, and earlier reviews in a menu. I keep the strip, the banner and the clickable Reviews rows from the old slice 2.
- The strip now selects a lens, not a time-travelled page. The lens is the URL `?since=n`. Unchanged hunks fold into an "N unchanged" row, and the hunk list and process map carry new and changed chips.
- Comments get a thread with a "Fixed in 3fa9c1" link to that commit and its hunks.
- Past-stage view: the read-only code-as-it-was (`review=<n>`) moves to the last slice.
- Dropped for now: the `<` and `>` keys, `Thread[]` and Resolve/Reopen. Resolved becomes a derived state, and a human reply is a new next-round comment.
- Keys go into `keymap.ts` first, in a new group "Rounds":
  - `d` toggles the lens. It acts at the hunk level, like `s`.
  - `D` is the coarser one: it moves the baseline to an earlier review.
  - `g r` goes to the round card.
  - In the lens, `h l` skip unchanged commits and `j k` skip folded hunks.

## 4. Files and functions

Go:
- `gitdeps`: `IsAncestor`, `MergeBase`, `RangeDiff`, `ObjectExists`.
- `ledger/match.go`: as above.
- `daemon/lineage.go`, `since.go`, `cancelled.go`: new.
- `annotations.go`: `annotationsPath`, `readAnnotations` and `commitHunks` go through change and hunk mapping, and `branchCommit` resolves old shas.
- `accepted.go`: keys become `change/hunk` with the bare id as a legacy fallback. This also fixes the same hunk id appearing in two commits (a change, its revert, then the change again).
- `reviews.go`: `Review.Seen` and `Reply.Change`.
- `overview.go` and `sessions.go`: add `change`, `tag`, `mark`, `answers` and `cancelled_by`.
- `apply.go`: `applyCheck` skips cancelled hunks.
- `server.go`: the new route.

CLI and skill:
- `stile annotate` is unchanged.
- `stile hunks` prints a mark column. `stile review` prints each comment's current state and the earlier replies.
- The guide gets one line: hunks marked carried or look need a fresh why.
- The skill table is unchanged.

Web:
- `api.ts`, a new `SinceCard.tsx`, `SessionPage.tsx` (strip), `Navigator.tsx` (chips on `HunkRow`) and `Comments.tsx` (`ReviewsList` links, `CommentBlock` thread).
- `Review.tsx` (the `visible` filter) and `Commits.tsx` (`useCommitMoves` skips).
- `Overview.tsx` (`statusOf` uses the change id) and `keymap.ts`.

## 5. Handoff invariants

- Storage: adds `lineage.json`, `Review.Seen`, `before-<k>` refs and `change/hunk` accept keys. The rules stay: `writeJSONFile`, `sessionMu`, no in-memory copies.
- Hunk ids: kept. The fuzzy map is an overlay that never reuses an id and never carries acceptance.
- "Git only, no marker" and "forward only": kept for the agent. A human rewrite is now tolerated.
- Routes list and the apply count: updated. Cancelled hunks are excluded from the count.
- The guide's claim "annotations are never disturbed" becomes true only after slice 4.

## 6. Failure modes

- Wrong match: marks fail safe. Accepts never carry over a changed hunk, and `look` is always visible.
- Split or merged commit: the `look` mark. The hunk-id overlap still carries exact hunks.
- Squash: the new change takes the oldest change id. The others are recorded as `merged_into`, so their old replies and comments still resolve.
- Cherry-pick into another session: no lineage exists there, so everything is `new`. Nothing crosses sessions, which is deliberate.
- Agent forgets a trailer: nothing depends on one.
- Old objects gone from git: matching falls back to the hunk-id overlap only, which is today's behaviour, and is marked `look`.
- Identical repeated hunks (`-2` ids): ordinal pairing, marked `look`.
- Rewrite while no stream is open: `reconcile` also runs on read.
- Revert detection is exact-inverse only, so a partial revert is never hidden.

## 7. Slices

1. **Round-end card and tags** (change id equals sha, no lineage). The `Review.Seen` snapshot, the since route, the card, commit tags, the replies "answers" link, and clickable Reviews rows.
   - The owner submits a review, then reads a card that says what is new and which comments are answered.
   - Left out: hunk lens, keys, rewrites.
2. **The lens.** `?since=`, the stage strip, chips, folded unchanged hunks, `d D g r`, and `Match` for changed hunks.
   - The owner presses `d` and walks only what changed.
   - Left out: cancelled commits and rewrites.
3. **Cancelled commits.** `InverseID`, skipping in the walk and in accept-all, the `applyCheck` count, and the Cancelled row.
   - The owner reverts a commit and it greys out.
4. **Rebase keeps my notes.** `lineage.go`, `reconcile`, annotation carry, marks, and the `hunks` column.
   - The owner rebases a scratch session and the notes, replies and accepts reappear tagged.
   - Left out: the second-look UI polish.
5. **Past stage and threads** (optional). The read-only `review=<n>` view, Resolve/Reopen, and `Thread[]`.

Why this order: item 3 hurts every round. Rewrites only happen when the owner overrides the guide. The since logic keys on `changeOf(sha)`, which is the identity until slice 4.

## 8. Open decisions

- Trailer: no (recommended).
- `change/hunk` accepted keys from slice 1: yes.
- Keep one `Reply` and derive the resolved state: yes, until slice 5.
- Thresholds 0.6 and 0.3: tune on a real run.
- Default baseline: the latest review, and the lens opens by itself when that review is closed.
- Past-stage view last: yes.
- Cancel only on an exact inverse: yes.
- Cross-session carry through a cherry-pick `-x` line: not now.
- Exact `git range-diff` flags and output parsing: verify on the installed git (2.56) while building. I did not run it.

---

## Plan of action (2026-12-20, from ten navigation ideators, six parallel-flow ideators, three design agents and one deliberation pass)

Status: decided. Milestone 0 and the quick wins are done; Milestones 1 to 5 are not built. Details of the three designs are in `docs/design-parallel-sessions.md`. Propose each slice and wait for a yes (handoff rule 2). Parallel and multi-agent work is the normal case, so Milestone 1 comes first.

**Diagnosis (six root causes).** (1) Review data is keyed by commit sha and shas die on any rewrite; hunk ids are content-keyed and survive, which is why accepts survived the hand rebase. (2) `base_commit` is a fixed fact nothing moves. (3) Apply replays every commit blindly: no prediction, no skip of what main has (`--allow-empty` does not help; a commit that becomes empty still fails), one-shot (`applied.json` is one object, so a second Apply is blocked). (4) Sessions cannot see each other or main moving (the poll fingerprint ignores main's HEAD). (5) Forward-only is enforced at the wrong layer: the shape of history belongs to Apply, not to the agent's commits. (6) Review state is not tied to rounds and navigation has no single "what is left". Mapping: 1 to 3 = findings 1, 2, 3; 4 = 16, 17; 5 = 2; 6 = 3, 9 to 14; review content = 4 to 8; 15 is a one-liner; 18 is "keep".

**Checked in code while planning:** `sessionMu` is one mutex for the whole `projectStore` (projects.go:37), held by every writer including the agent heartbeat and by Apply for its whole cherry-pick, so Apply blocks heartbeats (the multi-agent ideator wrongly said "per session"); `CherryPick` passes `-x --allow-empty` (git.go:409); `keymap.ts` `isKey` rejects Space and multi-character keys; Overview hunk rows are plain cells; `annotate --commit` already overwrites an existing why; the skill is 4.7 KB against its 3 KB target; no code calls `merge-tree` yet.

**Decisions the plan recommends** (alternatives rejected in brackets):
- **Bring a stale session up to date: Stile rebases it on the human's click**, in the session worktree, old tip pinned at `refs/stile/<sid>/pre-sync-<n>`, hooks/autostash/signing off by `-c`, `sessionMu` held only for short state writes. Plain `git rebase <HEAD>` when never applied (git drops patch-equivalent commits, including `-x` copies); `git rebase --onto <HEAD> <last applied tip>` after an Apply. The agent still never amends or rebases; only Stile does, once, at the human's request. [Merge main into the branch: Apply refuses merges, the list is first-parent, a conflict resolution lives only in the merge. Fresh-branch reseat: splits rounds and replies across two sessions.]
- **Conflict during sync:** the worktree is left mid-rebase, the shadow ref stays at the old tip, `stile status --json` gains `sync: {state, files}`, the agent resolves, `git add`, `stile sync --continue` (or `--abort`). A conflict exits 0 (exit 1 triggers the skill's "report and stop"). Starting a sync is human-only (the page). A prediction card shows the conflicting files and both sides' commits before any click.
- **One carry-over mechanism**, used by the sync settle step and by repair of a hand rewrite: match old and new commits by author date, author email and subject (rebase keeps all three), check by hunk-id sets, copy annotations to `annotations/<new>.json`, move `base_commit`, write `sync.json`. No match = "new", needs a fresh why. Comments, replies and review pins are never rewritten; a reader resolves a dead sha through the map. Drafts and an open round block a sync. [Fuzzy hunk matching and exact/carried/look marks: wrong matches are worse than none.]
- **Accepts are strict after a sync:** an accept survives only if the hunk's full text, context included, is identical and its commit did not conflict; anything else drops out of `accepted.json` and shows "changed by update". Apply stays blocked on any unaccepted hunk, so a wrong carry-over cannot send unreviewed code to main.
- **Apply v2: built off the checkout.** Pin `tip` and `head`, `merge-tree --write-tree` for the result, `commit-tree` keeping the original author, one `git merge --ff-only` as the only step that touches the checkout (atomic, refuses if HEAD moved or overlapping files are dirty). The POST carries `{tip, head, strategy}`; a change returns 409 "refresh". **Squash is the default** (net diff, one commit per session, body = brief plus one line per commit, a `Stile-Session` trailer; reverts vanish); **Replay stays as a toggle** (today's `-x` behaviour). A per-project `applyMu` for Apply and sync; `sessionMu` only for short writes. `applied.json` becomes a list of applications so a second Apply lands only later commits. Dry-run verdict on every overview, cached by (HEAD, tip), with a "git said" disclosure instead of raw text. [Hide cancelled pairs but still cherry-pick both: does not stop 80 lines plus their 80-line revert landing in main.]
- **Sibling awareness, computed not stored:** tier 1 the changed files of every unapplied sibling (including uncommitted); tier 2 `merge-tree --write-tree tipA tipB` for pairs that share files, cached by the pair of tips. Shown as "Shares files with" on the overview and as `siblings` in `stile status`/`--json`. Skill rule: if a listed file is one you are about to change, or the fix reaches shared behaviour outside the ask, stop and ask in chat. The page says plainly that meaning clashes (two sessions changing `Round` in ways that merge cleanly) are not detected.
- **Multi-agent: the human's "needs you" view**, one derived state per session (waiting on you, waiting on the agent, working, quiet 15 min, blocked: stale or predicted conflict, ready), plus a suggested apply order (ready first, fewest overlaps, smallest net diff), recomputed after each Apply; after Apply publish `changed` to sibling sessions and add main's HEAD to the poll fingerprint. Not built: `--as` author names, a baton, soft locks (add only if a real run shows two agents in one session).
- **Navigation: one idea, the queue of undecided hunks** (not accepted, not part of a cancelled pair, not already applied), walked in commit order. `n`/`N` next/previous undecided hunk (new, changes nothing existing). `v` accepts and advances, `u` undoes (the one key retraining; if refused ship `V` as the advancing accept). `v` on a hunk with an open or draft comment refuses and says so; pressing `v` again within about 4 s accepts anyway. One sticky line: "Commit 3/9 · hunk 2/4 · 14/37 accepted · 2 drafts", brief and description folded to one line while reviewing, the "N left" count is a link doing what `n` does, panel and overview both oldest first with the same numbers, overview process-map rows link to their hunk. Space and arrows are not used (focused buttons, scrolling). Round 2 needs no baseline machinery to start: after the agent's fixes the undecided hunks are exactly the new or changed ones; the round card and `d` lens are computed lazily from `refs/stile/<sid>/review-<n>`.
- **Cancelled pairs:** a hunk whose exact inverse (same file, add/remove swapped) is in a later commit shows as cancelled, skipped in the walk and exempt from the accept gate, only under Squash (under Replay both land, so both must be accepted).


**Quick wins: done.** Q1 to Q5, Q7 to Q11 and the session-level Accept all from Q6 are built, audited and pushed (`41b83c2` to `5bc4692`). Not done from Q6: keys lost while a page loads, and a stronger step-mode chip.


**Milestone 0 result (2026-12-20, git 2.56.1, scratch repos, script `m0.sh`).** Verified: plain `rebase main` drops a commit already on main as a `cherry-pick -x` copy and keeps the rest with author, email and author date intact; `rebase --onto main <last applied tip>` after a squash replays only the later commits; `merge-tree --write-tree` exits 0 clean and 1 on conflict (prints the tree, then conflicted file names with `--name-only`), accepts `--merge-base` and synthetic `commit-tree` commits; `merge --ff-only` refuses on an overlapping dirty file and on a moved HEAD (exit 128), and keeps an unrelated dirty file; `commit-tree` keeps the agent as author with the human as committer; in a linked worktree a conflicted rebase leaves the shadow ref at the old tip until `--continue`, `--abort` restores it, a commit mid-conflict fails safe ("unmerged files", exit 128); `core.hooksPath=/dev/null` stops hooks (they do run otherwise); `git range-diff old.. new..` pairs the surviving commits and shows `<` for the dropped one; `git cherry` marks the copied commit `-`. Caught: a plain rebase after a squash Apply with no `--onto` replays the already-applied commits and conflicts, so slice 2.2 must always use `--onto <last applied tip>`. Not run: git 2.38 (only 2.56 installed), so `merge-tree --merge-base` on 2.40 is untested on the minimum version.

**Milestone 1: the four-session scenario survives.**
- 1.1 Apply prediction and readable failure (M): read-only dry run on the overview, "will apply cleanly: 3 commits, 2 already on main (skipped)" or a conflict table (file, session commits, main commits), skip list so cherry-pick stops failing on commits main has, failure card with git output behind a disclosure. Files: `apply.go`, new `predict.go`, `gitdeps` (`MergeTree`, `Cherry`, `MergeBase`), `overview.go`, `Overview.tsx`. Fixes 1 (part).
- 1.2 Siblings (M): "Shares files with" block, `siblings` in `stile status`, the skill rule. Files: new `overlap.go`, `status.go`, `SKILL.md`, `pages/status.txt`, `terms.txt`. Fixes 16, 17.
- 1.3 Sync, no conflict (L): "Bring up to date" card and button, pin, rebase, settle with the commit map, annotation copy, strict accepts, base move, "changed by update" chips; refuses on a predicted conflict. Files: new `sync.go`, `gitdeps` (`Rebase`, `IsAncestor`, `UnmergedFiles`), `sessions.go` (the `base set` refusal says "use the page"), `server.go`, new `SyncPanel.tsx`. Fixes 1.
- 1.4 Sync with a conflict (M): conflict state, `stile sync [--continue|--abort]`, `status.sync`, skill row, waiting card with a copyable "tell the agent" line and Cancel, guide exception for the rebase rule. Fixes 1.
- 1.5 Live staleness (S): main's HEAD in the poll fingerprint, `changed` to siblings after Apply, a small separate lock for the heartbeat so Apply does not block it.

**Milestone 2: Apply that fits real work.** 2.1 engine: `merge-tree`, `commit-tree`, `ff-only`, `applyMu`, the `{tip, head, strategy}` check, Replay and Squash, `doctor` minimum git 2.40 (L; fixes 2, 1). 2.2 second Apply: `applied.json` as a list, "apply the rest", sync `--onto` the last applied tip (M). 2.3 cancelled pairs: `ledger` `InverseID`, hidden in lists, skipped in the walk, exempt under Squash (M; fixes 2, 3).

**Milestone 3: moving through a review and round 2.** 3.1 the undecided queue: `n`/`N`, the "N left" link, sticky position line, accept-and-advance with `u`, warnings (M; fixes 10, 11, 14). 3.2 round card and lens: `since` computed from the pinned ref, new/changed/changed-by-update chips, folded unchanged hunks, `d`, clickable Reviews rows, "fixed in <commit>" links (M/L; fixes 3). 3.3 needs-you view and apply order (M).

**Milestone 4: identity across hand rewrites.** 4.1 reconcile on read and repair `base_commit` with the 1.3 matcher (M). 4.2 dead-sha resolver for comments, replies and pins (S).

**Milestone 5: review content (findings 4, 6, 7, 8).** Flag a changed test expectation; "corrected in <commit>" display; callers line; word diff and pattern step for mechanical hunks. Each its own later slice.

**Acceptance test (re-run the same scenario).** Four sessions from one base with Sonnet agents (multi-currency, SKU renumber, orders filter, `Round` fix), reviewed and applied in the browser. (1) Before any Apply each overview lists siblings sharing files and `stile status` shows the same. (2) Four rows with a state and a suggested order. (3) Apply the filter session; heartbeats keep flowing; the other three show "main moved" without a refresh. (4) Stale case: the SKU session predicts clean or names the conflict; "Bring up to date" keeps annotations and clean accepts; hunks main touched nearby show "changed by update" and are unaccepted; commits already on main are gone from the list. (5) Conflict: the `Round` clash names files and both sides' commits; the agent's `stile status` shows `sync`; it resolves and continues; resolution hunks show for review; Cancel leaves the branch where it was. (6) Round 2: round card, `n` visits only undecided hunks, the revert pair is skipped, `v` on a commented hunk warns, the Reviews row opens. (7) Agent adds a commit after the first Apply; "Apply the rest" lands only that commit. (8) Apply with an unaccepted hunk stays blocked; after a sync no hunk whose context changed is accepted.

**Not building yet:** merge-sync; fresh-branch reseat; fuzzy hunk matching; `--as` identities and a baton; a persisted apply queue; an integration branch that runs project code; review by concern, narrative tours, claim checklists, agent tournaments; read-only past-stage view; applying to another branch; per-step accept state; progress minimap, filter chips, a "viewed" third state, typed comments.

**The seven decisions (all accepted by the owner, 2026-12-20).** 1. Stile, not the agent, rebases a session onto main at the human's click; the sync UI always shows when a rebase is needed, offers it as one click, and hands conflicts or concerns (hunks whose context changed, annotations that no longer match) to the agent through the same channel as review comments; the agent never starts a rebase. 2. Squash by default at Apply, Replay as a toggle. 3. `v` becomes accept-and-advance with `u` to undo (blocks 3.1; else `V` advances). 4. Panel oldest first like the overview (done, no key change). 5. Strict accept carry after a sync: any context change drops the accept. 6. Minimum git 2.40 in the replay-engine slice. 7. Skill size: allow about 5 KB and move older text into the guide (it is 4.95 KB now). Build order: Milestone 0 (done), quick wins (done), Milestone 1.


**Risks.** Each git behaviour above needs the Milestone 0 script before its slice is shown. Wrong carry-over of an accept must fail safe (identical full hunk text only, never for a conflicted commit). Bare hunk ids are shared across commits, so an identical hunk re-added later counts as accepted (existing weakness, revisit with the net-diff gate). Squash lands main's code and any conflict resolution nobody reviewed as such: show the prediction tree as what will land and keep the `{tip, head}` check. Guards that call `CurrentBranch` (`base set`, the poll) must treat a sync in flight as normal. Cache the prediction by (HEAD, tip) before adding `merge-tree` to every poll; sibling prediction is O(n squared), limit it to pairs sharing files. The no-tests rule is a real risk for the sync engine: each slice ships with its scratch-repo script run and its output shown.

## Older design notes: parked steps (older plan; not scheduled)

These came before the real-workflow run. Slice 1 of the review loop (comments, Submit for revision, `stile review`, `stile review done`, pins at `refs/stile/<sid>/review-<n>`), agent replies (`stile review reply`), live updates, accepting hunks and Apply in commits mode are built; what is still open is listed here. Ask before each.

### Review loop, what is still open

- **Slice 2: the agent answers, you move through the stages.** Agent replies are built; the stage strip, past stages and Resolve are not.
  - CLI: `stile review reply --comment <id> --status addressed|wont_do --text <text> [--commit <ref>] [--json]` (`--commit` defaults to HEAD; `stile review` then also prints earlier replies and resolved marks so a second round shows the history).
  - Daemon: a comment gains `Resolved` and `Thread []Reply{Author, Status, Text, Commit, At}`; a human reply is a new comment in the next round with `InReplyTo` set to the root; `POST .../comments/{c}/replies` (agent, only on submitted rounds) and `PUT .../comments/{c}/resolved` (human). `describeSession` becomes a view: `live`, `review=<n>` (commits up to that round's tip, plus its uncommitted snapshot as the last entry) and `range=since-<n>` (one diff from that round's pinned code to the live end, each hunk's why looked up by id). Past stages are read-only (comments refused).
  - Web: a stage strip (Now, Review n ... Review 1), a banner in a stage view ("The code as it was when you submitted Review 2", with "Changes since this review" and "Back to now"), `<` and `>` added to the key catalog, threads with the fix commit as a link, Reply, Resolve and Reopen, Reviews rows that open their stage.
  - *Done when:* the agent's reply shows under its comment, and you can step back to Review 1 and see the old uncommitted changes.
- **Slice 3: accept hunks.** Built (2026-12-20): `accepted.json`, `PUT .../accepted`, Accept toggle on `v`, Accept all per subtask, accepted counts on the overview, an `accepted` column in `stile hunks`, the guide clause. Still open: `range=whole` (one base-to-tip diff) and hiding accepted hunks.
- Real-workflow check (haiku in a scratch Vite and React todo app, 2026-12-21): the agent read the skill, reported work, committed twice, explained every hunk, then addressed a submitted review in three fix-forward commits and closed it. Frictions: a fresh worktree has no `node_modules` (the agent ran `pnpm install` itself; step 3 should do it), and the agent annotated its three fix commits in one batch at the end, not after each (`annotate`'s error named the right `--commit` flag and it recovered).

### Apply (PRD F15, R6.4): built in commits mode; Milestones 1 and 2 supersede its open items

Built: the overview's Apply section lists every blocker, says whether the branch moved since `base_commit`, and cherry-picks (`-x`) oldest first; a conflict aborts and changes nothing (checked on a scratch repo, with a clashing session too). Agent replies (`stile review reply`) are built from slice 2. Still open below: branch mode, applying commits added after an Apply, and the stage strip of slice 2.

Original plan:

A button that moves approved commits onto the human's branch, as commits (cherry-pick) or as a branch, only when the files touched are clean in the main checkout; the page says whether the real branch moved since `base_commit`; a conflict aborts cleanly and says what to do. Needs a decision on R15.4's `Stile-Subtask` trailer now that subtasks are gone. Readiness rule (F15): every hunk of the whole-session diff accepted. *Done when:* Apply lands an approved commit on a scratch repo's branch, and a conflicting one changes nothing and says why.

### Setup and checks (PRD F5)

`stile.toml` gains `[setup]` and `[[checks]]`. Config is code execution, so the page asks for approval pinned to the config's content hash before anything runs. Setup runs when the worktree is created; checks run after each new commit with a timeout; results show per commit and in `stile status`. *Done when:* a repo whose setup is `pnpm install` runs it after approval, and a failing check shows red on its commit.

**Later (not steps yet, expand when they come up):** suggestions and direct edits (F10; CodeMirror 6, present the library choice first), event log, tags and categories (F17), rules gate and feed, stats and retro (F18, F19), archive, purge and retention (F21), worktree lock (R2.2), Host and Origin check (10.3), split diff and container-query tiers (F9), moved-repo confirmation, headless driver (F16, opt-in).

## Older design notes: queued (decided, not steps yet; say which should move up)

- **Free ranges and "not yet on main".** From and To pickers (session start or any commit, up to the latest or the uncommitted changes) and presets "Uncommitted", "Newest commit", "Not yet on main" (merge base with the human's HEAD to the tip, GitHub's PR rule, so code others merged is left out without a marker). Commits already on main are greyed. Sessions do not store their starting branch, so "main" is the HEAD of the human's checkout at view time.
- **Plan and subtasks (PRD 10.5 item 8).** The agent adds them with `stile` commands; Stile only stores and shows them, includes them in `stile status` and has a command to read them. The skill must not mention them before they exist. Trim PRD F3, F14, F16 when built.
- **Design review leftovers** (UI critique of 2026-12-21; the rest was applied): a sticky bottom "Send review" bar when drafts exist; the Sessions page showing commit count, size and drafts on its tiles; auto-collapse the rail below 1280 px and the panel below 1100 px; one line-number column on the diff below 600 px; 44 px touch targets on coarse pointers; a per-hunk "viewed" mark with a progress count; palette default row and match highlighting; the shortcuts overlay in columns.
- **Project switcher** in the rail (today: the wordmark, `g p` or the palette).
