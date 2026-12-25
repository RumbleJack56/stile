# Design: the page, element by element

Result of the product pass of 2026-12-25 over 202 elements: 118 stay, the rest go, merge, move, show later or change. The rule behind it: every visible element earns its place, the next step and the code get the space, information sits at the side, and not everything is visible all the time.

A mock test the day before had shown why it is needed: code and reasons are shown well, but not whose turn it is, what is new, what is left and what comes next.

## Decided by the owner, 2026-12-25

- U1 to U4 are built in this order, directly after group D.
- In hunk view `j` and `k` always move to the next or previous hunk (C4).
- A subtask with everything accepted folds to one line on the overview. It never folds with an open comment or an unaccepted change in it.
- The start command is offered for `claude` only until the other agents are tested, after v1.
- The home page is one screen without scrolling (U5): a greeting, the three latest sessions with Continue on the first, Start new session, Open project, and help for a project that is not listed.

Still to ask, when U1 and U4 start: "Accept all" for the whole session (proposed: keep it at the side and say what it skips), and the home page (proposed: keep the fence and the greeting, drop the second logo and "Welcome back").

## The four slices

Order is value to the human. Build them after C3, which is changing the same files. They add seven small things (progress bar, "tell the agent" sentence, accepted marks, "new since" divider, reply links, a plus for line comments, a "Stile has stopped" strip) and remove, merge, move or fold seventy.

### U1. One next step (overview)

The top of the overview becomes one sentence and one button that follow the state. Apply lives there, not at the end.

| State, first match wins | Sentence | Filled button |
|---|---|---|
| Applied | ✓ Applied to main, 2 commits, 5 minutes ago | none; "Read it again" as a quiet link |
| Drafts not sent | 2 comments not sent yet | Submit for revision (2) |
| Review open, agent not working | Review 1 is sent. Tell the agent in its terminal: "Address review 1." with a copy icon | none |
| Review open, agent working | The agent is working on review 1 | none |
| New commits since an answered review | Review 1 answered: 3 new subtasks | Review what is new |
| Changes left to accept | Progress bar, 5 of 15 accepted | Start review, or Continue review |
| All accepted, blocked | The blocker, in the daemon's words | none |
| Ready | Copies 2 commits onto main. Nothing has reached main yet | Apply to main |

- **Goes:** the five labelled figures, the Apply card and its place at the end, "review N" lines on the cards, "The session's branch and worktree are unchanged".
- **Moves:** Apply, its blockers, its error and its success to the top. Accept all to the right end of the progress line, as a small button that says what it skips ("Accept 9 without comments"). Copy as Markdown into (i) and the palette. "main has new commits" and how the copy is made into the confirm step.
- **Added:** the progress bar (replaces three figures) and the "tell the agent" sentence (the loop breaks without it). Submitting from a review returns to the overview, so the state change is the feedback.
- **Start or Continue review** opens the first change that is not accepted.
- **Files:** `Overview.tsx`, `subtasks.ts`, `Review.tsx` (after submit), `Comments.tsx` (the dialog opens from both pages), `overview.css`. The browser has all the data; no daemon change.
- **Done when:** at 1440 x 900 and 900 x 900, in all eight states, the sentence and its button are visible without scrolling and there is at most one filled button; Continue review never opens an accepted hunk while an open one exists; a draft can be sent from the overview; after a submit the page names the agent's terminal.
- **Must not get lost:** every blocker (R15.1). While a different step comes first, all of them stay behind "What Apply still needs". The confirm step stays. The Enter key follows the button, but never applies directly: on Apply it opens the confirm step. E1 later fills the same place.

### U2. See what is new and what is left (review loop)

- **Goes:** "c1" ids, "Session start c7c5a2d", count badges, the state tags of the Reviews section.
- **Moves:** the latest round, with your overall note and the agent's summary, from the bottom of the side panel to the overview under the next step. Older rounds stay in the panel and open on click.
- **Added:** a check on accepted hunk and subtask rows in the panel; one divider, "New since review 1", above the commits made after the reviewed tip; the reply's commit id becomes a link, "Fixed in subtask 8".
- **Why it earns its place:** without it a fixed comment looks unfixed, and the only way to find what is left is to open everything.
- **Files:** `Navigator.tsx`, `Commits.tsx`, `Comments.tsx`, `Overview.tsx`, `panel.css`, `comments.css`. Hunk rows have the data. For a check on a subtask row, `CommitSummary` needs an accepted count: one small field from the daemon (`sessions.go`, `api.ts`). Check its cost first, because it needs each commit's hunks; until F5, marking only the open subtask is acceptable.
- **Done when:** after an answered review, the human reaches each fix in one click from the comment it answers; the panel shows which hunks are accepted without opening them; the overall note can be read after sending.
- **Must not get lost:** replies stay under the original comment too. Uncommitted work is never marked accepted. A review whose tip is no longer on the branch shows no divider instead of a wrong one.

### U3. Room for the code (review page and cards)

- **Goes, review page:** the brief line, "Full brief", pencil, terminal and (i) buttons, "2 hunks hidden", "oversized", the second "no reason" line, the uncommitted explanation. **Goes, cards:** "every hunk explained", "3 changes · 1 file", visible table headers, "No description", seven "No reason given" rows (one amber line instead), every "−0".
- **Moves:** the session title and agent status into the empty top bar, the title as the link back to the overview. Submit into the top bar, so it is always in reach: quiet with no drafts, filled with drafts. Hunks and Steps into the head of the current hunk. Sizes onto the row's own line in the panel.
- **Folds:** accepted subtasks on the overview, to one line with a check. The whole card head and each table row open what they describe.
- **Without words:** a check and a comment icon on folded neighbours; a plus beside the line you point at, for a line comment.
- **Files:** `SessionPage.tsx`, `Topbar.tsx`, `Review.tsx`, `HunkView.tsx`, `Navigator.tsx`, `Overview.tsx`, `review.css`, `topbar.css`, `overview.css`.
- **Done when:** at 1440 x 900 the first code line of the example starts at 420 px or higher up, from 540; the 8-subtask overview is under half of its 3,315 px; the review page has one filled button at most, and none without drafts; 380 px still has no sideways scroll.
- **Must not get lost:** anything not accepted is never folded, file changes included. A folded card says how many changes it holds. An accepted card with an open comment stays open. The agent's working note stays visible or in the tooltip. Every icon has a name.

### U4. Quiet the frame, honest when broken

- **Goes:** the second logo on the home page, "N projects · N sessions", the project popover, the plus beside Sessions, "Use the plus to start one", the spinner on the current project, the dashed frame around Start an agent, branch names and the key footer in the palette, the sidebar reset setting.
- **Moves or shrinks:** search becomes an icon with one key hint. New session becomes a plus beside each project name. The Change buttons in Settings appear on hover or focus. The way out of "Folder not found" stands beside the chip, with no New session there. Sidebar names wrap to two lines.
- **Words:** Start an agent says "Run this in a terminal, then tell the agent the task. Nothing reaches your branch until you press Apply." Copy is the filled button. The new session page keeps one explanation.
- **Added:** one strip when the live stream is lost: "Stile has stopped. Run `stile open`. What you see may be old." It earns its place because a page that looks live and is not costs trust.
- **Fixed:** "Session not found" and "Page not found" appear; the error message is the heading; a warning toast stays as long as it is valid; a quiet agent is not counted as working.
- **Files:** `Home.tsx`, `Topbar.tsx`, `Rail.tsx`, `GetStarted.tsx`, `NewSession.tsx`, `Palette.tsx`, `Settings.tsx`, `KeyBindings.tsx`, `Fallbacks.tsx`, `Announcer.tsx`, `activity.ts`, `routes.tsx`, `projects.go`, `ui.go`. If it is too big for one pull request, split off "honest when broken".
- **Done when:** the home page shows one logo; stopping the daemon shows the strip within 5 seconds and starting it removes the strip; a wrong session link offers the project's sessions; New session is one click from every project on the home page.
- **Must not get lost:** the folder path (tooltip and Settings), reset by double-click on the edge, keyboard access to the hidden Change buttons.

## Tempting, but leave it alone

- **A filled Accept button.** It would push toward yes. Accept and Comment with equal weight keep the decision honest.
- **The why above every hunk.** It costs two or three lines and is the reason Stile exists.
- **Two folded neighbours on each side.** They look like clutter, but they give the reading order and context.
- **The confirm step before Apply.** One more click, on the only action that changes the human's branch.
- **Accept without moving on.** The jump to the next open hunk belongs to I1, with undo. Without undo it would be a trap.
- **State marks on tiles and sidebar rows.** The home page needs them most, but D2 and H2 already build one marker per session. Two systems would be worse than waiting. Make sure that marker includes "your turn" (answered, ready to apply), not only problems.
- **Amber for a missing why.** It is a real exception and should stay loud, once.
- **The skeletons and the agent spinner.** Both speak without words and only when needed.
- **A tour, tips or a help panel.** The next-step sentence does that job where the question arises.
