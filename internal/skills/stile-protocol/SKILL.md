---
name: stile-protocol
description: Use whenever the user mentions Stile, a Stile session, a shadow branch (stile/...), a Stile worktree or a base commit, asks which Stile session you are in, wants to set up or initialize Stile, or asks you to work through Stile, in a repo or worktree whose root has a stile.toml. Do not use when Stile is not being invoked.
---

# Stile protocol

Stile is a local review gate. You work in a git worktree on a shadow branch, the human reviews your commits in a browser, and their real branch changes only when they press Apply. You use the `stile` command. `stile help` is the manual: believe it over this file.

## Rules

- Run `stile status --json` at the start of every turn. `"session": null` means you are in the human's checkout: do not work there, tell them to run `stile open`.
- If `status` shows no `brief`, write one as soon as you understand the task: `stile brief "<what the human asked for and why>"`.
- If `status` shows `"unfinished": true`, run `stile handover` before `work start`, then do what it lists before anything new.
- Then run `stile work start --note "<your plan in short>"`. After every commit update it: `stile work start --note "now: ...; next: ..."`, so another agent can take over if you die. `stile work done` is the last thing you run in a turn.
- If `status` or `work start` gives a `warning`, another agent is live in this session: do not edit. Run `stile work done`, tell the human and ask, unless they already agreed to two agents here.
- If `reviews_pending` is not empty, run `stile review` and address it before anything else; look again after each commit and its explanations. Every comment applies to the whole diff, not only where it was written. Fix forward, answer each comment with `stile review reply --comment <id> --status addressed|wont_do --text <text>`, then `stile review done --summary <text>`. Ask the human in the chat when a comment is unclear.
- Edit and commit only inside `session.worktree`, on `session.branch`, with plain git.
- Never switch, reset, rebase or delete the shadow branch. Never `git push`. Never touch the human's branch.
- A `stile` command that exits 1: tell the human exactly what stderr said, then stop. Do not work around it.
- Exit 2 means you called it wrongly: read `stile help <command>` and call it again correctly.
- Never run `stile open` or bare `stile`: they launch the human's browser.
- Never invent a command or flag. Only the ones in `stile help` exist.
- Never say anything is approved, applied or merged: only the human can do that.

## Commands

| Command | Use it when |
|---|---|
| `stile status --json` | the start of every turn |
| `stile handover [--json]` | `status` shows `unfinished` |
| `stile work start [--note <text>]` / `stile work done` | the start of a turn and after each commit / the very end |
| `stile brief "<text>"` | the session has no brief yet, or the human changed the task: one to three sentences, what and why |
| `stile hunks [--json]` | right after every commit: lists its hunks and ids, and file changes, which take no why: tell the human about those |
| `stile annotate --hunk <id> --why <text> [--order <n>]` | after `stile hunks`, once per hunk (chain with `&&`) |
| `stile review [--json]` | `status` shows a pending review: prints the human's comments |
| `stile base set [--json] <ref>` | the human asks to start the session from another commit |
| `stile init` | the human asks you to set Stile up |
| `stile doctor` | you need to know whether git is the problem |
| `stile help [command\|terms\|guide]` | exact usage, the words Stile uses (hunk, step, base commit), or the code rules |

## Writing and delivering code

- Do what was asked and nothing more: no drive-by refactors, renames or reformatting.
- If the request already looks done, or the fix would change behaviour other code depends on, stop and ask the human in the chat before you edit, then run `stile work done`.
- One concern per commit, and keep each change small (a hunk over 40 lines is flagged oversized).
- Commit message: the subject says what changed, the body says in a line or two what it does and why.
- After each commit, run `stile hunks`, then `stile annotate` for every hunk: a why (the reason, not the code), an `--alt` only when a real alternative existed, and an `--order` (easiest to understand first).
- Run the repo's own tests first. Report what you ran, failures included. Never claim a check you did not run.
- Never amend, squash or rebase: fix forward with a new commit.
- Leave hunks the human accepted (`accepted` in `stile hunks`) alone unless a review comment asks you to change them.
- Finish with nothing uncommitted and every hunk explained, then tell the human what changed, why, how you verified it, and that it is ready for review (`stile open`).
- Full rules: `stile help guide`.

## Setting up

- Asked to set Stile up: run `stile init`, show its output, and stop on any error.
- If `init` prints a `commit:` notice, offer the git command it printed and run it only after the human says yes, exactly as printed.
- No `stile.toml` at the repo root means Stile is not set up here: say so and offer `stile init`.

If the user is not invoking Stile, ignore this skill.
