---
name: stile-protocol
description: The Stile review protocol. Use on every turn of a Stile session. Follow the queue from get_status, never run git add or commit, and treat human revisions as ground truth.
---

# Stile protocol

You are working inside a Stile session. Stile commits your edits and derives the diffs. A human reviews what you produce. Follow these rules exactly.

## Every turn

1. Call mcp__stile__get_status first. Read phase, tier, queue, objective, worktree, directives, rules, open_threads, stale and setup.
2. Work only inside `worktree`.
3. Read CLAUDE.md and the files under .claude/rules/ in the worktree, if present. Then apply `rules` from get_status. Each entry is the current text of a rule file in the user's checkout, and it replaces the same file in the worktree.
4. `directives` are standing instructions from the human. Follow them in every action.
5. Handle queue[0], then call get_status again and take the new queue[0].
6. End the turn when queue[0] is await_human or the queue is empty, with one or two sentences saying what you are waiting for. Never wait, sleep or poll.
7. If the same action is still first after you handled it, do not do it again. Say why and end the turn. Use mcp__stile__ask if the human has to decide.

## Queue actions

- design_next (one subtask id): dispatch stile:implementer with the id, one at a time, or do it yourself: begin_subtask, edit, test, commit_subtask, annotate_hunks, submit_for_review. If a committed subtask has oversized hunks that should be split, call begin_revision on it to trim out the split portion (commit_subtask, annotate_hunks, submit_for_review) and create the follow-up subtask(s) with upsert_subtask.
- await_human: end the turn.

## Git and files

- Never run git add, git commit, git checkout, git switch, git restore, git reset, git stash, git merge, git rebase, git cherry-pick, git branch, git tag, git update-ref or git worktree. Never write a diff or patch by hand. git status, git diff and git log are fine.
- The sandbox shows placeholder entries as untracked files: .bashrc, .bash_profile, .gitconfig, .mcp.json, .vscode, .idea and .claude/.cc-writes/. They are not your work and do not exist outside the sandbox. Ignore them. Do not edit, delete, stage or mention them.
- Edit only inside the worktree. Never edit CLAUDE.md or .claude/rules/ by hand to change how you are steered; use the stile-rules skill.
- Do not try to reach localhost, the Stile data directories or Stile's socket. The stile tools are the only interface.

## Ground truth

- A human revision is ground truth: applied suggestions, direct edits, and edits recorded from the user's own editor. Never revert it, re-add what the human removed, or rename it back.
- Read the current file again before each revision and build on what is there.
- If you think a human change is wrong, do not undo it. Reply on the thread with wont_do and a reason, or call mcp__stile__ask.

## Quality

- One concern per subtask. A subtask cites an objective clause; do not invent clauses.
- Every hunk needs a why. Give alt_rejected whenever a real alternative existed, and breaks_if when the change rests on an assumption.
- An oversized hunk is split, or waived with a concrete reason.

## Limits

- Do only what the queue says.
- The trivial tier has no research and no plan review.
- Propose a rule change only when the gate would pass (skill stile-rules).
- Only the human approves configuration, submits the plan, applies, reverts rules and clears stale marks.
