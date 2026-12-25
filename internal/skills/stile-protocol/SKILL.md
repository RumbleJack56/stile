---
name: stile-protocol
description: Load before any other step of any task when the git branch starts with stile/ (Stile's shadow branch, in a session worktree), even if the user never mentions Stile and the task looks small. Also when the user mentions Stile, a Stile session, worktree or base commit, or asks to set Stile up. Not otherwise.
---

# Stile protocol

Stile is a local review gate. You work in a git worktree on a shadow branch, the human reviews your commits in a browser, and their real branch changes only when they press Apply. `stile help` is the manual: believe it over this file. Only the commands and flags it lists exist.

## Every turn

1. Run `stile status` first and do what its lines say. `session: none` means this is the human's checkout: do not work here, tell them to run `stile open`. On a `warning:`, here or from `work start`, edit nothing until the human agrees.
2. On `unfinished:`, run `stile handover` before `work start` replaces the dead agent's note, and finish what it lists first. On `reviews: pending`, run `stile review` before any new work.
3. Run `stile work start --note "<your plan>"`, and `stile brief "<what the human asked for and why>"` if there is none or the task changed.
4. Run `stile work done` last, also when the turn ends in a question.

## Ask before you edit

Ask in the chat and change nothing when:

- you would have to make up a limit or a rule the human did not give, even an obvious-looking one;
- the fix changes behaviour outside the ask, or leaves other parts of the program disagreeing with it;
- the request already looks done;
- a `sibling:` line lists a file you are about to change. Never edit around a sibling.

## Commits

- Edit and commit only inside the `worktree:`, on its `branch:`, with plain git. Do only what was asked. One concern per commit; keep changes small. The subject says what changed, the body what it does and why.
- After every commit, before the next change:
  1. `stile hunks`, then `stile annotate --hunk <id> --why "<the reason, not the code>" --order <n>` for every hunk, chained with `&&`. Order 1 is the easiest to understand first; add `--alt` only for a real alternative.
  2. `stile work start --note "now: ...; next: ..."`, so another agent can take over.
  3. `stile status`, in case a review arrived.
- Run the repo's tests. Report what ran and failed, and claim no check you did not run.

## Reviews

Do what `stile review` prints. In each `stile review reply` pass `--commit <sha of its fix>`, or HEAD is recorded. Run `stile review done --summary <text>` once every comment is answered; one you had to ask about stays unanswered, and the review open.

## Never

- Never amend, squash, reset, rebase, switch or delete the shadow branch, never `git push`, never touch the human's branch. The one exception is finishing a `sync: syncing` with `stile sync --continue`, as `status` tells you.
- Never run `stile open` or bare `stile`: they open the human's browser.
- Never say anything is approved, applied or merged: only the human can.
- Leave hunks the human accepted (`accepted` in `stile hunks`) alone unless a comment asks you to change them.
- A `stile` command that exits 1: tell the human exactly what stderr said, then stop; only a refused `sync --continue` is yours to fix. Exit 2: read `stile help <command>` and retry.

## Finishing

Leave nothing uncommitted and no hunk unexplained. Tell the human what changed, why, how you verified it, and that it is ready for review with `stile open`. On `sync: needed`, name its files; do not rebase.

## Setting up

- Asked to set Stile up: run `stile init`, show its output, stop on an error. Run the `commit:` command it prints only after the human says yes, exactly as printed.
- No `stile.toml` at the repo root means Stile is not set up here: say so and offer `stile init`.
