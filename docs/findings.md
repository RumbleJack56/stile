# What real runs found

Evidence behind the roadmap. The order of work is in `ROADMAP.md`, the build list in `../TODO.md`.

## What the probes found (2026-12-24)

Run on a build of `5256ac4` with a scratch daemon and temporary repos in memory, so timings on a real disk will be slower.

| Area | Finding |
|---|---|
| Accept check | A commit with only a binary file, a mode change, an empty file or a file marked `-diff` has no hunks, so Apply is ready with nothing accepted, and it lands. In a mixed commit the binary lands with the accepted text. |
| Accept check | The same change in two commits shares one hunk id. Accepting the first accepts the later one too. |
| Apply | Killing the daemon during Apply can leave some of the commits on `main`. `git cherry-pick --abort`, which the page points to, then does not undo them. |
| Apply | An ordinary stop during Apply can land a commit that is never recorded. The session still says ready, and a second Apply fails. |
| Apply | A commit signing failure is reported as "the commits do not apply cleanly". |
| Locking | One lock covers every project and git has no time limit. While one Apply hung for 45 s, `stile status` and `stile work start` failed after 30 s in every other session. |
| Tabs | Firefox stops loading Stile at the sixth open tab, and the first five stop working too, because each tab holds a stream open. |
| Recovery | After an agent dies mid-turn, `stile status` says nothing about unexplained hunks, uncommitted files or the unfinished turn. |
| Damaged data | An empty `session.json` makes the session vanish without a message. A deleted worktree or branch, or an empty `accepted.json`, gives a 500. |
| Hunks | A new 281-line file with ten functions is one hunk. An import at line 3 and a function at line 9 are one hunk. A 200-line rename is 400 changed lines. |
| Generated files | `linguist-generated` is ignored. A lockfile bump with 100 edits is 100 hunks to accept. |
| Limits | `annotate --stdin` fails just under and over 64 KB. A `stile hunks` reply over 4 MB fails with "unexpected end of JSON input". |
| Speed | The overview takes 454 ms and 133 git processes for 40 commits. The session page takes 54 ms and 7. |
| Disk | Viewing a session with 20,000 untracked files wrote 81 MB of loose objects into the real repo. |

What held up: draft comments and working state survive `kill -9`, two `stile open` at once start one daemon, and an Apply that fails without a crash leaves `main` clean.

## Findings from the real-workflow run (2026-12-20, next iteration)

Run: HEAD build, a fresh Go repo (`shop`, about 1,000 lines), four sessions started from the UI, Sonnet agents via `claude -p` in each worktree, reviewed and applied in Chrome. Scenarios: large brownfield feature (multi-currency, 9 commits, 28 hunks), small feature with a bulky diff (SKUs: 40-line seed rewrite), small and small (`?customer=` filter), high-impact few-line change (`Round` truncation). Two review rounds on three sessions, three sessions applied. Not tested: narrow widths (the Chrome window stayed 635 px wide for the second tab), comments on uncommitted changes. None of these is fixed; propose each as a slice before building. "Milestone" and "Q" numbers below are from the older plan.
**Status of the 18 findings (2026-12-20).** 1 open: Milestone 1.1 (prediction, readable error), 1.3 and 1.4 (sync). 2 open: Milestone 2.1 and 2.3. 3 open: Milestone 3.2. 4, 6, 7, 8 open: Milestone 5. 5 partly fixed: commit bodies keep lists and code (Q9); the per-commit "Verified" field is open (Milestone 5). 9 fixed (`L` skips an empty Uncommitted view). 10 mostly fixed (`J` says how many hunks it left unaccepted; the queue is 3.1). 11 fixed (`v` on a hunk with an open comment asks to be pressed again; showing it on the overview is open). 12 fixed (panel oldest first; numbers not added). 13 fixed (brief folds while reviewing). 14 partly fixed: Accept all for the session is built; the mode chip and keys lost while loading are open (3.1). 15 fixed. 16 fixed (one sentence in the skill and the guide). 17 open: Milestone 1.2. 18 keep.


### Blocking (the review-to-Apply path breaks)

1. **A session cannot be brought up to date with a moved `main`.** Apply fails on a conflict with raw git output run into one paragraph (a stream of "[main abc] ..." lines, then the CONFLICT), and `applyCheck` (`internal/daemon/apply.go`) never predicts it although `status.Moved` is known. `base set` is refused once the branch has commits, the guide forbids merge and rebase, and a merge commit blocks Apply. When the owner overrode the guide and the agent rebased, every commit got a new sha: all annotations were lost (agent re-typed them), `base_commit` stayed stale so the overview then listed 19 subtasks including 7 already on `main`, replies cite dead shas, and Apply fails for good with "cherry-pick is now empty". Needs one supported path: a dry run (`git merge-tree --write-tree`) shown before Apply with the conflicting files; a "bring up to date" step (rebase or squash onto `main`) that carries annotations, accepts and replies by hunk id and moves the base; and a readable Apply error (which commit, which file, what to do next).
2. **Forward-only history makes "drop this" expensive and pollutes the real branch.** "Drop this commit" became a revert commit that left tests red on its own; "undo the renumbering" gave an 80-line change plus its 80-line revert, both to be reviewed and accepted, both now in `main`'s history. A conflict hit a commit that a later revert cancels. Options: a net whole-session diff (`range=whole`, already open above) as the thing you accept; Apply as one squashed commit per session or per subtask; let a revert pair be shown as cancelled and skipped. The guide's "never amend" rule is right for the agent mid-review; Apply is where the history should be cleaned.
3. **Round 2 has no orientation.** After a submit the overview is the same page: no marker for which commits are new since the review or which answer which comment (the replies exist, but only inside the review view, on the old hunk). The Reviews row in the panel is not clickable. A superseded commit (the reverted one) stays in the list as something to accept. This is slice 2's stage strip and "changes since this review", plus hiding superseded and accepted work.

### Review content (the agent's reasoning and the tests do not shine yet)

4. **A changed test expectation is not flagged.** The most important signal in the `Round` session was `19.12 -> 19.13` in `orders_test.go`, a one-line hunk that looks like noise. Flag hunks that edit an existing assertion or expected value, and show them with the why up front.
5. **Verification has no place.** Nothing records what the agent ran, what it showed, or whether a new test fails on the old code. The agent put the failing output in a commit body (good) but `Prose.tsx` joins every line of a paragraph with a space, so bullet lists and `--- FAIL` output become one blob. Render commit bodies with line breaks, lists and code blocks kept; consider a per-commit "Verified" field the agent fills (`stile annotate` or a new command) shown beside the why.
6. **A wrong why cannot be corrected where it is read.** The `Round` agent found its own root-cause claim was wrong; the correction went into a later commit body while hunk 1 of commit 1 still says the wrong thing in the overview and the review. Allow re-annotating an existing hunk and show "corrected in <commit>" or replace the text.
7. **No impact summary for few-line changes.** `Round` has six callers and moves money everywhere; the overview shows three small hunks. A "touches / callers" line (agent-written, or from `git grep`) would let the review start from the blast radius.
8. **Bulky mechanical diffs cannot be verified by eye.** The 40-line SKU rewrite is 40 red lines then 40 green lines, tagged `oversized`, with no changed-word highlight, so "only the SKU changed" is unverifiable. Intra-line (word) highlighting, interleaved pairs, or a "mechanical change" view that lists only what differs.

### Navigation and keys

9. `L` (Latest changes) goes to the Uncommitted view even when it is empty ("Nothing uncommitted") instead of the newest commit (`Commits.tsx:53`). Skip the empty view.
10. `J` (next file) skips every other hunk of the same file, so an `J`/`v` run silently left a hunk unaccepted. Either say how many hunks remain unaccepted in the commit, or step by hunk in the accept flow.
11. A hunk with an open comment can be accepted with `v` with no warning. Warn, or block, or show accepted-with-open-comment on the overview.
12. The review panel lists subtasks newest first while the overview numbers oldest first (`1/9` is at the bottom). Match one order.
13. The brief, title and subtask description take half the screen above every hunk, so the code starts at mid-page. Collapse the brief while reviewing.
14. No "Accept all" for the whole session (14 clicks on a 14-subtask session). The Hunks/Steps mode is a persisted toggle on `s`, so one stray `s` changes what `j` does. Keys sent while a page is still loading are lost (Enter on the overview did nothing, then `L` moved the wrong thing).
15. Rail link accessible name is the project path, not the project name.

### Agent behaviour (skill and guide)

16. **Scope.** The large-feature agent fixed `Round` unasked (and it conflicted with the dedicated session); the SKU agent found SKUs already existed and renumbered all 40 without asking. The skill should say: if the request looks already done, or the fix touches shared behaviour outside the ask, stop and ask in chat. Review comments caught both, but they should not have needed to.
17. **Cross-session overlap is invisible.** Two sessions touching `Round`, `orders.go`, `invoice.go` only collide at Apply. Show, on a session, other sessions' changed files that overlap (`apply.go` already knows the files a session touches).
18. **Good, keep:** agents annotate every hunk with a why and a rejected alternative, close reviews with replies, report what they could not verify, and said plainly when a revert commit leaves tests red. The "main moved" notice on the Apply panel was accurate.

## Mock test, 2026-12-25

One agent session (Haiku) built four features in a scratch project, one browser session (Sonnet) reviewed them as a first-time user, on version C2. The whole loop worked: 15 changes reviewed, 3 comments, all fixed, 9 commits applied. The agent was never told about Stile and followed the skill both times.

- The page does not say what comes next after a review, what is new after the answer, or where Apply is: U1 and U2.
- `j` can scroll instead of moving, fast presses get lost, and a fourth or fifth hunk can be hidden without a notice: C4.
- `stile annotate --stdin` with a heredoc was refused by Claude Code's own command check, so the agent used one call per hunk. `stile annotate` also failed twice for want of `--commit` after a newer commit. One reply named the wrong commit: I2.
