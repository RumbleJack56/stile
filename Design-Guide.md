# Stile design guide and audit

2026-12-20. Written after running Stile on a dummy todo app with a real agent (Claude Code, Haiku). The owner's complaint was that the screens show too much at once, the hierarchy is weak, and nothing ties a session's commits together. This file has three parts: the rules every screen follows from now on, what this round changed, and what is still open, in order.

## 1. The rules

### 1.1 What a reader needs first

A review page has to answer three questions, in this order, and the layout should follow the same order:

1. **What was this work for?** The session title and its brief.
2. **What is this step and why?** The commit subject and its body.
3. **What changed, line by line?** Hunks, each with its why.

Everything else, such as branch names, base commits, worktree paths, timestamps, sizes and key hints, is metadata. Metadata goes in an (i) popover, a `title` tooltip, or one muted line. It never gets its own heading, chip row or block.

### 1.2 Levels per screen

Give each screen at most four visual levels, and keep one element per level wherever you can.

| Level | Job | Style today |
|---|---|---|
| 1 | Page subject (session title, page heading) | 26 px / 700 |
| 2 | Context prose (brief, commit body) | 15 px / 400, text colour, at most 70ch |
| 3 | Section or step (commit subject, file name) | 20 px or 16 px / 650 |
| 4 | Metadata and controls | 13 px / 400–600, muted |

A group label that only sorts things, such as a folder name above its tiles, belongs on level 4, not level 1. The things inside the group carry the weight (Linear and the GitHub dashboard work this way).

### 1.3 Type

- One sans (Figtree) for text and one mono for code, paths and ids.
- **Sizes in use should shrink to six tokens:** 12, 13, 14, 15, 20 and 26 px. Today the CSS has 19 distinct sizes, and several pairs are near-twins: 0.72/0.75/0.78 rem, 0.85/0.86/0.875 rem and 0.9/0.9375/0.95 rem. Add `--text-xs … --text-xl` to `tokens.css` and fold the twins into them, one file per slice (see 3.2).
- **Weights:** 400 for text, 600 for emphasis, 700 for the h1 only. Today 450, 500, 550 and 650 also appear. 650 is used 13 times, so 650 and 600 should merge into one value.
- Show hierarchy through weight and colour before size, and do not lean on a label when the value explains itself ("3 of 3 explained", not "Explained: 3/3").

### 1.4 Colour

- Two text colours: `--text` and `--muted`. Nothing else for text, except a semantic colour that means a state.
- One accent (wood), used for the one filled button per view, focus rings, links, and the resize handle.
- Green (`--leaf`) means **alive or done**, and only that: the agent working, a comment addressed.
- Amber (`--warn-text`) only for a real warning: folder missing, oversized hunk, a hunk with no why.
- Red only for removed lines and errors.
- Status uses a small dot only for live agent state. Everything else is muted text. Do not write "Status:" before a dot.

### 1.5 Space

- Use a 4 px grid. The rem values in use are mostly 0.25, 0.5, 0.75, 1, 1.25, 2 and 2.25; add `--space-*` tokens when the type tokens land.
- Separate groups with space first. Use a hairline only where space alone fails, such as panel sections and the panel's key-hint footer.
- Keep 2 rem between the session header and the first commit, and about 2.25 rem between project groups on the home page.

### 1.6 Components

- **Tile** (`.tile`) is the only card. It holds a title (600, two lines at most), an optional muted brief (13 px, two lines at most) and a muted footer (time, plus the working mark). It has no chevrons, branch chips or ids. Hover changes the border only.
- **Popover** (`Popover.tsx`) uses the native `popover` attribute and is anchored with `position-area` behind `@supports` (Chrome and Safari; Firefox centres it). Use it for secondary detail that is optional and may hold a Copy button. Do not put essential information in it (Primer and NN/g guidance).
- **Tags and chips** only flag a state: folder not found, no why, large. An id in running text is plain `code`, not a chip, except the commit sha next to its subject.
- **Buttons:** one filled button per view (Submit for revision, New session); everything else is `secondary` or an icon button with a `title` that names its key.
- **Key hints** go in one footer line of the review panel and in `?`. They do not repeat on every control.

### 1.7 Onboarding and empty states

- "Start an agent" is the empty state of a session with no work. Once the agent has started, it is a terminal button beside the title (`y` copies the command).
- The review panel is not shown until there is something to navigate.
- An empty state has one heading, one sentence and at most one action (Primer blankslate, Geist).

### 1.8 Layout

- The review panel's toggle sits at the top left, next to the panel it moves (Apple HIG, VS Code, Notion and Linear do the same). The search box stays at the top right.
- Every screen works at 380 px without sideways scrolling. The diff scrolls inside its own box.

### 1.9 Words

- Plain words, sentence case, no eyebrows, no uppercase mono labels.
- The agent writes the brief and the commit bodies in plain prose, and Stile reflows hard-wrapped git bodies into paragraphs (`Prose.tsx`).

## 2. What this round changed

| Where | Before | After | Why |
|---|---|---|---|
| Home | One full-width card per project: bold name, full path, session count, last active and a chevron | The folder name is a quiet 13 px subheading, with its path on hover and an (i) popover (path, Copy, sessions, last active, New session). The 3 most recently active sessions are tiles, followed by an "N more" link. A project with no sessions gets a dashed New session tile. | The sessions are what you open, so they carry the weight and the folder only groups them. |
| Home and Sessions | Cards with a branch chip and a chevron | `SessionTile`: title, brief and time, sorted by last activity | The branch is metadata, and it is identical in form for every session. |
| Daemon | `/api/projects` returned counts only | Adds `recent` (top 3 by last activity); list items carry `last_active` | Tiles need the sessions and a "last active" time. |
| Session header | Title; "Created · branch chip · base sha"; "Agent idle since…" (650 weight); a "Get started with claude" disclosure, always present | Title + (i) details + terminal button; the brief; one 13 px agent line | It answers "what was this for" first, and the rest is on demand. |
| Context | Nothing tied the commits together | `stile brief "<what and why>"` (CLI, daemon, skill, manual); shown under the title and on tiles; commit bodies shown as prose above each diff; the guide asks for a body on every commit | The owner put it this way: "the context is what ties things together". |
| Review panel | Scope title, hunk count, Hunk ◀▶ and Commit ◀▶ rows, Step through, Refresh, "Updated 01:02:41 PM", a duplicate Stepping block, Commits, Hunks | Commits, Hunks, Reviews, and one key-hint line | Every control I removed was a second copy of something else: the main heading, the keys, the step bar, or the live updates. |
| Step through | Panel button | Secondary button beside Submit | It is an action on the diff, so it sits on the diff. |
| Panel toggle | Top right, far from the panel | Top left, next to the wordmark | The control is next to the thing it moves. |
| Empty session | Get started, an empty review panel, and "Nothing to review yet" | One "Start an agent" block, no panel | An empty state has one job. |
| Hunk why | A bordered "Why" chip on every hunk | A muted 600 label | A label is a last resort, and a box around it is a second one. |

**Verified:** the home page, the session page, an empty session and the Sessions page pass axe (wcag2a/aa, 21a/aa, 22aa, best-practice) in headless Firefox, in light and dark. 380 px has no sideways scroll. The popovers were clicked in Chrome. In a real Haiku run, the agent wrote the brief unprompted, made 2 commits with bodies, explained all 6 hunks, then addressed a submitted review in a fix-forward commit and closed the review. Its todo app works: it adds and completes items, the filters work, and the counter hides when the list is empty.

## 3. Still open, in order

### 3.1 Next slices (each small)

1. **Let the human edit the brief.** Add an inline edit on the session page, or an optional "What is it for?" line in the new-session composer. Today only the agent writes it.
2. **Make the Uncommitted row quieter.** When nothing is uncommitted, it still sits at the top of the commit list as "nothing yet". Move it to the end, or hide it until there are changes (`g u` still reaches it).
3. **Two wordmarks on project pages.** The rail shows the mark and the topbar shows the wordmark side by side. Pick one: either the rail mark goes home and the collapse moves to the rail edge, or the topbar drops the wordmark while the rail is shown.
4. **Commit list density.** Each row shows the subject, sha and +/−. The sha could move to the tooltip, leaving subject and size. Then add a per-commit "explained" or "viewed" mark, which is already in the TODO.
5. **Type and space tokens** (1.3, 1.5): fold the sizes and weights, one CSS file per slice, and check nothing moves visibly.
6. **Sessions page:** it lists the same titles as the rail. Either give its tiles more (commits, drafts, agent state) or drop the page and let "N more" expand in place.

### 3.2 Architecture items that touch the UI

From the read-only architecture audit (full report: `/tmp/claude-1000/s/570148754417/scratchpad/architecture-audit.html`):

- `saveSession` now writes atomically through `writeJSONFile` (done this round). Project `save` and `readAnnotations` still write and read by hand.
- `Info.Sessions` now decodes up to `maxReplyBody` (done this round, so long briefs cannot break every agent command). `Register` and `Project` still repeat what `sessionCall` does.
- `Review.tsx` is four modules in one: step walk, comment composer, URL sync and the diff. Extract `useStepWalk` and `useComposer` before review-loop slice 2 adds stage views.
- The keyboard and the panel find the current hunk with CSS selectors (`.hunk`, `.diff-scroll`), so a restyle can break navigation. Key it on a `data-hunk` attribute instead.
- Live events call `router.invalidate()` for everything, so every agent heartbeat refetches the full session diff. Scope it to the route the event concerns.
- `rangeText` in `Navigator.tsx` copies `rangeLabel`, and the panel rebuilds file groups instead of using `groupByFile`.

## 4. Sources

- Linear UI refreshes: https://linear.app/now/behind-the-latest-design-refresh, https://linear.app/blog/how-we-redesigned-the-linear-ui
- GitHub PR overview and Files changed (summary before detail): https://blog.github.com/changelog/2026-11-05-new-pull-request-overview-page-in-public-preview/, https://blog.github.com/changelog/2026-01-22-improved-pull-request-files-changed-page-on-by-default/
- Graphite PR page (stack, description, files): https://graphite.com/docs/pr-page-overview
- Google eng-practices, CL descriptions: https://google.github.io/eng-practices/review/developer/cl-descriptions.html
- Apple HIG sidebars and toolbars: https://developer.apple.com/design/human-interface-guidelines/sidebars, https://developer.apple.com/design/human-interface-guidelines/toolbars
- Primer typography, empty states, tooltips: https://primer.style/product/primitives/typography/, https://primer.style/product/ui-patterns/empty-states/, https://primer.style/product/components/tooltip/guidelines/
- Geist typography, colours, empty state, status dot: https://vercel.com/geist/typography, https://vercel.com/geist/colors, https://vercel.com/design/empty-state, https://vercel.com/design/status-dot
- NN/g on info tips: https://www.nngroup.com/articles/info-tips-bad/
- Refactoring UI, labels are a last resort: https://www.refactoringui.com/previews/labels-are-a-last-resort
