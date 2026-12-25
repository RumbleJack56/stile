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
| 3 | Section or step (commit subject, file name) | 20 px or 16 px / 600 |
| 4 | Metadata and controls | 13 px / 400–600, muted |

A group label that only sorts things belongs on level 4, not level 1.

### 1.3 Type

- One sans (Figtree) for text and one mono for code, paths and ids.
- **Sizes are six tokens in `tokens.css`:** `--text-xs` 12, `--text-sm` 13, `--text-md` 14, `--text-base` 15, `--text-lg` 20 and `--text-xl` 26 px. The near-twins (0.72/0.75/0.78, 0.85/0.86/0.875 and 0.9/0.9375/0.95 rem) are folded into them. A few one-off sizes remain: 1 rem, 1.0625 rem, 1.125 rem, the title `clamp()` and `em` units.
- **Weights are three tokens:** `--weight-regular` 400 for text, `--weight-strong` 600 for emphasis (it replaces 550, 600 and 650) and `--weight-heading` 700 for headings. A plain 500 remains on a few controls.
- Show hierarchy through weight and colour before size, and do not lean on a label when the value explains itself ("3 of 3 explained", not "Explained: 3/3").

### 1.4 Colour

- Two text colours: `--text` and `--muted`. Nothing else for text, except a semantic colour that means a state.
- One accent (wood), used for the one filled button per view, focus rings, links, and the resize handle.
- Green (`--leaf`) means **alive or done**, and only that: the agent working, a comment addressed.
- Amber (`--warn-text`) only for a real warning: folder missing, a large commit, a hunk with no why.
- Red only for removed lines and errors.
- Status uses a small dot only for live agent state. Everything else is muted text. Do not write "Status:" before a dot.
- Where a narrow screen has no room for the status words, the dot's shape tells the states apart, not its colour: disc working, pause bars quiet, stop sign stopped, dash idle, ring not started, two discs several agents.

### 1.5 Space

- Use a 4 px grid. The rem values in use are mostly 0.25, 0.5, 0.75, 1, 1.25, 2 and 2.25; add `--space-*` tokens when the type tokens land.
- Separate groups with space first. Use a hairline only where space alone fails, such as panel sections and the panel's key-hint footer.
- Keep 2 rem between the session header and the first commit.

### 1.6 Components

- **Home** is one screen without scrolling. The latest session leads with its note or brief and the one filled button; two more sessions are rows under it. Everything else is behind Open project: a modal over a darkened page that lists every project, each with a quiet New session.
- **Tile** (`.tile`) is the only session card, on the Sessions page. It holds a title (600, two lines at most), an optional muted brief (13 px, two lines at most) and a muted footer (time, plus the working mark). It has no chevrons, branch chips or ids. Hover changes the border only.
- **Popover** (`Popover.tsx`) uses the native `popover` attribute and is anchored with `position-area` behind `@supports` (Chrome and Safari; Firefox centres it). Use it for secondary detail that is optional and may hold a Copy button. Do not put essential information in it (Primer and NN/g guidance).
- **Tags and chips** only flag a state: folder not found, no why, large. An id in running text is plain `code`, not a chip, except the commit sha next to its subject.
- **Buttons:** one filled button per view (Submit for revision, New session); everything else is `secondary` or an icon button with a `title` that names its key.
- **Key hints** go in one footer line of the review panel and in the shortcuts list (`Ctrl` `/`). They do not repeat on every control.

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

1. **Let the human edit the brief.** Done: a pencil beside the brief edits it inline, and "Add a brief" appears once the agent has started.
2. **Make the Uncommitted row quieter.** Done: the row is hidden until there are changes (it stays while selected, and `g u` still reaches it).
3. **Two wordmarks on project pages.** Done: with the rail open, the wordmark sits in the rail head and the topbar drops it. The topbar keeps it on the home page, on narrow screens and when the rail is collapsed.
4. **Commit list density.** Sha part done: each row shows the subject and size, and the sha is in the tooltip. A per-commit "explained" or "viewed" mark is still open and is already in the TODO.
5. **Type tokens.** Done (1.3): sizes and weights use the new tokens in every CSS file. Space tokens (1.5) are still open.
6. **Sessions page:** it lists the same titles as the rail. Either give its tiles more (commits, drafts, agent state) or drop the page and let "N more" expand in place.

### 3.2 Architecture items that touch the UI

From the read-only architecture audit:

- Done: project, session and annotation files go through `readJSONFile`/`writeJSONFile`; `state.go` still writes by hand.
- Done: session requests from the client go through `Info.call`, and the HTTP helpers live in `internal/daemon/http.go`.
- Done: `Review.tsx` takes the step walk from `useWalk` (`steps.ts`) and the composer from `useComposer` (`Comments.tsx`).
- Done: the keyboard and the panel find hunks by `data-hunk` (`hunkElement(index)` in `reading.ts`), not by class.
- Done: `rangeText` is gone; the panel uses `capitalize(rangeLabel(...))`. The panel still builds its own file groups, because its rows carry extra data.
- Tried and dropped: scoping live refetches to the session route. With a zero stale time the router reloads every stale match anyway, and holding the project route back left the rail stale after creating a session. The extra project and list reads are cheap.

### 3.3 Round 2 (owner review of the session page)

Done:
- **Session overview** (`/s/<session>` without a commit): one Start review button (Enter), five tabular figures (subtasks, hunks in files, diff, explained, accepted), Copy as Markdown, then one card per subtask (oldest first, X/Y) with its description, what still needs attention (hunks without a why, draft comments) and a table of its hunks in the agent's order with their reasons; an accepted subtask with no open comment folds to one line.
- **Review step** follows the "spotlight" pattern: the subtask title with X/Y and its description, then the current hunk in full with the accent, two neighbours either side muted to their why and header, the rest behind Show all. Hunks and Steps are one switch (`s`). The summary line ("2 hunks in 2 files · …") is gone; those figures live on the overview.
- **Hunk card:** the why sits above the card. The header is one row: X/Y, path, lines, then size, Accept and Comment on the right, with the Hunks/Steps switch before them on the current hunk. The hunk id is in the size tooltip.
- **Agent status** sits at the right of the title row. On the review page the title, the status and Submit are in the top bar.
- **Keys:** Ctrl+K search, Ctrl+/ shortcuts, Ctrl+. settings (fixed chords); `/` and `?` are gone.
- **Home:** the logo with a random welcome line (one tells the time). **Rail:** Projects (5 most recent, More) above Sessions.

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
