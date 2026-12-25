# Stile roadmap

What is built, what v1 needs, and what comes after. Decided by the owner on 2026-12-24. This file owns the order; `TODO.md` is the build list for v1, `findings.md` the evidence, `PRD.md` the spec, and `../handoff.md` how the code is laid out.

**Current focus: a stable, working v1.** Nothing from "After v1" starts before it.

## What v1 means

1. Nothing reaches your branch that you did not accept.
2. No crash, restart or stuck command loses work or leaves an Apply half done.
3. One session never blocks another.
4. When an agent dies, a new one can take over from where it stopped.
5. A session that fell behind `main` can be brought up to date without losing its review.
6. Large new files, lockfiles and generated files do not make a review unreadable.

It has to work with Claude Code. Other agents get the skill where they look for it, but testing them comes later.

## What is built

- Projects, sessions, worktrees and shadow branches.
- Commits and uncommitted changes as hunks, with the agent's why, rejected alternative and order. Step mode.
- Comments, Submit for revision, agent replies, pinned review rounds.
- Accepting hunks, and Apply by cherry-pick.
- Archive after Apply: the worktree and branch go, the review stays.
- Sessions that share files, with the predicted conflicts, on the overview and in `stile status`.
- Live updates, the agent's working state, the brief, the session overview.
- Keyboard layer with rebinding, palette, themes, settings.
- The CLI, the manual in the binary and the `stile-protocol` skill.

All use so far was in scratch repos. The owner's own Stile data has no sessions yet.

## The road to v1

Groups in build order. The owner approves a group, its slices are built and shown one by one, and work stops at the end of the group.

| Group | What you get | Why here |
|---|---|---|
| **A. Housekeeping** | One current document per question, no leftovers | The docs contradict each other and the code |
| **B. Honest accept** | Every change needs your accept, including binaries | Today some changes land unaccepted |
| **C. Stays up** | One stuck session cannot block others; many tabs work | Every later group runs several sessions |
| **D. Crash recovery** | You see that an agent died, and a new one can take over | The most common real failure |
| **U. The page** | One clear next step per session, what is new and what is left at a glance, more room for the code, a quieter frame | The mock test and the product pass of 2026-12-25 showed that every review runs into these gaps. Details in `design-page.md` |
| **E. Safe Apply** | Conflicts show before the click; Apply lands fully or not at all | Syncing builds on it |
| **F. Better hunks** | Sensible splits, folded lockfiles, renames, a faster overview | Changes hunk ids, so it comes before H and before real use |
| **G. Damaged and finished sessions** | Broken sessions stay visible; applied ones can be archived | Needed for daily use |
| **H. Several sessions at once** | See overlaps, bring a session up to date, Apply again | Needs E and F |
| **I. Review flow and skill** | Jump between undecided hunks; a tuned skill | Tuned last, once the commands are settled |
| **J. v1 check** | Proof, then real use | |

### J. The v1 check

1. The four-session acceptance test passes.
2. The failure probes pass, or a row is accepted as is.
3. A couple of complex tasks chosen by the owner go through the full loop.
4. The owner uses it on one real project for a couple of days. What that finds is fixed before any new feature.

## After v1

Not ordered. The owner decides once v1 is done.

- **Review a pull request.** `stile pr <n>` opens a GitHub PR as a session. (1) Fetch it with `gh` and show the whole diff, which is a new view. (2) A read-only agent writes the guide: what it does, reading order, a why per hunk marked as inferred, what to check closely. (3) Your comments go back as one GitHub review, only on your click. (4) What changed since your last review, across force-pushes. (5) Optional automatic guides, which would need decisions on network use and running agents. Setup and checks never run on PR code.
- **More agents: Codex, pi, omp, agy and T3 Code.** Start and continue commands for each, one real task through the loop, and a support table. No per-agent plugins.
  - *Codex:* reads `.agents/skills`. Check first whether its sandbox lets `stile` reach the daemon and git commit in a worktree. Not installed here.
  - *pi:* reads `.agents/skills`, once the project is trusted.
  - *omp:* seems to read both skill locations; check that the skill does not load twice.
  - *agy:* reads `.agents/skills`.
  - *T3 Code:* an app that runs other agents. Open it on the session worktree. Telling whether an agent is alive is harder there.
- **Edit the code yourself.** A small edit in the page saved as your own commit, then suggestions. Needs a rule for who may write while the agent works.
- **Setup and checks.** Install dependencies in a new worktree, run checks per commit. Commands need your approval first.
- **Review content.** Flag a changed test expectation, highlight changed words, list callers, show what the agent verified.
- **Round 2 and overview.** Changes since a review, cancelled commit pairs, a "needs you" list with a suggested Apply order.
- **Hand-rewritten branches.** Keep explanations when commits were rebased outside Stile.
- **Learning.** Event log, tags, rules, stats and the retro skill.
- **Release.** macOS check, prebuilt binaries, retention and purge.

Not planned: a hosted version, a chat UI, Windows, language-aware analysis, Stile starting agents by itself.
