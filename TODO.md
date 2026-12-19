# Stile Development TODO

> Master task and subtask list derived from the **LOCKED** [`Stile-PRD.md`](Stile-PRD.md) and [`Stile-Design-Spec.md`](Stile-Design-Spec.md).
> For open owner decisions, PRD deltas (`D1`–`D17`), resolutions (`RS1`–`RS27`), unverified assumptions, and deferred items, see [`backlog.md`](backlog.md).

---

## Parallel Build Lanes (Dependency Order)

- **Lane A (No internal deps):** `go.mod`, `Makefile`, `.gitignore`, `web/embed.go`, `web/dist/.gitkeep`, `schemas/` drafts, `plugin/` drafts, `testdata/` recipes.
- **Lane B (After Lane A schemas & core types):** `make gen` (`internal/wire` + `web/src/api/types.gen.ts`), `plugin/embed.go`.
- **Lane C (After `gitx` §§03–04):** `testdata/restack/` golden runner and scenarios.
- **Lane D (Independent of Go; uses fixture JSON until daemon exists):** `web/` toolchain, keymap tests, `host.html`, Playwright matrix, frame benchmark.
- **Lane E (After daemon §01 and MCP §08):** `testdata/fakeharness`, driver/harness integration tests.

---

## Pre-Flight & Repository Scaffolding (Lane A)

- [x] **Repo skeleton & build plumbing**
  - [x] Create `.gitignore` matching Design Spec §14.5 (`/bin/`, `/dist/`, `/web/dist/*`, `!/web/dist/.gitkeep`, `/web/node_modules/`, `/web/coverage/`, `/web/playwright-report/`, `/web/test-results/`, `.claude/.cc-writes/`, `.claude/settings.local.json`, etc.)
  - [x] Create `Makefile` with targets (`web-install`, `web`, `build`, `dev`, `test-go`, `test-web`, `test`, `test-int`, `test-claude`, `e2e`, `bench-frames`, `fakeharness`, `gen`, `gen-check`, `lint-go`, `lint-web`, `lint`, `release`, `clean`)
  - [x] Initialize `go.mod` (`go 1.26`, module `stile` — confirm final path in `backlog.md`)
  - [x] Create `web/embed.go` (`package webui`, `//go:embed all:dist`) and `web/dist/.gitkeep`
  - [x] Create package directories per the DAG (`cmd/stile`, `internal/{core,wire,agentapi,config,diff,gitx,ledger,checks,review,stale,turn,rules,stats,driver,engine,client,mcp,daemon,testutil}`, `schemas/{agent,api}`, `plugin/{.claude-plugin,agents,skills/*}`, `testdata/{repos,restack,diffs,steps,logs,purge,fakeharness/scripts,e2e}`, `web/{scripts,e2e/fixtures,bench,src/...}`, `.github/workflows`)
- [x] **Install & pin dependencies (requires network)**
  - [x] Pin Go dependencies in `go.mod`/`go.sum`: `github.com/modelcontextprotocol/go-sdk@v1.9.1`, `modernc.org/sqlite@v1.64.0`, `github.com/fsnotify/fsnotify@v1.10.1`, `github.com/oklog/ulid/v2@v2.1.2`, `github.com/BurntSushi/toml@v1.6.0`, `github.com/bmatcuk/doublestar/v4@v4.10.7`, and tool `github.com/atombender/go-jsonschema@v0.24.1`
  - [x] Install `pnpm@12` (`npm i -g --prefix ~/.local pnpm@12` -> `12.29.0`) and generate `web/pnpm-lock.yaml` (`pnpm -C web install`) with pinned packages from §14.6

---

## Milestone 0 — Spike (`M0`)

**Goal:** Daemon skeleton, project registry, `stile new`, worktree + shadow branch, MCP shim (`get_status`, `begin_subtask`, `commit_subtask`, `annotate_hunks`, `submit_for_review`), JSONL+SQLite ledger, `stile show` in terminal.
**Exit criteria:** `TestM0FakeHarnessProducesAnnotatedSubtasks` (`//go:build integration`) drives `begin_subtask` -> `commit_subtask` -> `annotate_hunks` against a daemon in a temp XDG tree, and `stile show` prints annotated hunks.

- [ ] **M0.1 Schemas & Wire Codegen (`schemas/`, `internal/wire/`)**
  - [ ] Author `schemas/common.schema.json` (Draft 2020-12 `$defs`: IDs with ULID prefix regexes, enums matching §02, shared records including `RuleFile`, `Problem`, `AnnotationIn`, `StatusStaleMark`, `StatusThread`, `StepHunk`, `DiffHunk`, `TreeNode`, `PlanMetrics`, `PlanNode`, `PlanOp`, `Stats*`, `ConfigSource`, `ActiveConfig`)
  - [ ] Author all 19 pairs in `schemas/agent/<tool>.{in,out}.json` (`get_status`, `get_review`, `set_tier`, `set_research_brief`, `upsert_subtask`, `delete_subtask`, `post_plan_review`, `request_plan_review`, `begin_subtask`, `begin_revision`, `commit_subtask`, `annotate_hunks`, `submit_for_review`, `reply_thread`, `ask`, `apply_rule_change`, `query_events`, `get_check_results`, `propose_config`)
  - [ ] Author `schemas/api/*.json` (M0/shared types: `HealthOut`, `AuthCodeOut`, `AuthExchangeIn/Out`, `Caller`, `ErrorBody`, `OKOut`, `OpenProjectIn/Out`, `CreateSessionIn`, `SessionDetail`, etc.)
  - [x] Implement `schemas/embed.go` (`AgentTool(name)` rewriting `../common.schema.json#/$defs/X` -> `#/$defs/X`, stripping `goJSONSchema`)
  - [ ] Implement `schemas/schemas_test.go` (`TestAgentToolsBundle`, `TestSchemaEnumsMatchCore`, `TestCoreMatchesSchema`) — _status: first two done (plus `TestSchemaEnumsCoverEveryCoreConstant`); `TestCoreMatchesSchema` and the `mcp.AddTool` clause of `TestAgentToolsBundle` still open (need `wire.Normalize` + jsonschema-go, and go-sdk in go.mod)_
  - [x] Implement `internal/wire/generate.go`, `alias.go`, `normalize.go` (`Normalize` deep-copy turning nil slices/maps into empty except `[]byte`, `json.RawMessage`, `replacement`, `base`) and run `go generate ./internal/wire`
  - [x] Write `internal/wire` tests (`TestNormalizeNoNullArrays`, `TestNormalizeKeepsReplacementNil`, `TestNormalizeDoesNotMutate`)
- [ ] **M0.2 Core Types (`internal/core/`)**
  - [ ] `internal/core/ids.go`: prefixed ULIDs (`s_`, `st_`, `rev_`, `h_`, `th_`, `rv_`, `it_`, `dr_`, `cp_`, `rc_`, `ck_`) and `NewID`
  - [ ] `internal/core/errors.go`: `ErrCode`, `Error`, `E`, `Wrap`, `ErrHarnessNoInit`
  - [ ] `internal/core/types.go`: all domain structs (`Project`, `Session`, `Subtask`, `Revision`, `Hunk`, `StepPart`, `Step`, `Anchor`, `Item`, `HunkDecision`, `Draft`, `Review`, `Thread`, `ThreadItem`, `Directive`, `StaleMark`, `CheckResult`, `CheckRecord`, `ResearchRule`, `Finding`, `PlanReview`, `Annotation`, `RuleChange`, `Proposal`, `RawEntry`, `Action`, `RefUpdate`, `Identity`, `LineRange`, `TreeEntry`) and enums
  - [ ] `internal/core/rules.go`: pure helpers (`IsBlocking`, `HasCommit`, `ReviewOutcome`, `EventTags`)
  - [ ] `internal/core/events.go` & `internal/core/payloads.go`: `Event`, `EventFilter`, `EventType`, `SSEType`, and all §6 event payload structs
  - [x] `internal/core/interfaces.go`: `Publisher`, `Adapter`, `Turn`, `TurnRequest`, `AgentEvent`, `TurnResult` (also holds the stored-status transition table `core.NextStatus`/`core.Transition`, relocated from `turn.Next`; see backlog A1)
- [ ] **M0.3 Ledger & Engine Core (`internal/ledger/`, `internal/engine/`)**
  - [ ] `internal/ledger/frame.go`: JSONL framing, scan, torn last-line truncation on load (`TestScanTornLastLine`)
  - [ ] `internal/ledger/log.go`: atomic `Append` with fsync (`TestAppendBatchIsOneWrite`, `TestAppendRollsBackShortWrite`)
  - [ ] `internal/ledger/schema.go`: SQLite DDL (`projects`, `sessions`, `subtasks`, `subtask_deps`, `subtask_revisions`, `hunks`, `threads`, `thread_items`, `reviews`, `check_runs`, `stale_marks`, `rules_changes`, `config_proposals`, `events_index`, `visited_steps`) and WAL/FK pragmas
  - [ ] `internal/ledger/project.go`: event projector (with per-event `SAVEPOINT` quarantine)
  - [ ] `internal/ledger/store.go`: `Open` (`ledger.lock`), `Close`, `Events`, `EventsByID`, all read methods, `MarkVisited`/`Visited`, `DeleteSession`/`DeleteProject`
  - [ ] `internal/ledger/rebuild.go`: startup verification, catch-up, full `Rebuild` from JSONL + git
  - [ ] `internal/engine/engine.go`: `Deps`, `New`, `Close`, `emit`, `emitBatch`, `repo`, `EventsByID`, `sessionMu`, `mainMu`
  - [ ] `internal/engine/lock.go`: re-entrant counted `LockTable` (`Acquire`, `Hold`, `Unhold`, `Release`, `ForceRelease`, `Info`, `Holder`)
- [ ] **M0.4 Git Layer & Diff Derivation (`internal/gitx/`, `internal/diff/`, `internal/engine/{session,commit}.go`)**
  - [ ] `internal/gitx/exec.go`: git CLI wrapper enforcing `-c core.hooksPath=/dev/null`, `core.fsmonitor=false`, `core.quotePath=false`, `core.autocrlf=false`, `core.pager=cat`, `LC_ALL=C`, `GIT_TERMINAL_PROMPT=0`
  - [ ] `internal/gitx/repo.go`: `Open` (resolves linked worktrees to main), `RootCommit`, `MainHead`, `IsShallow`, `TreeFiles`, `PathClean`, `ReadBlob`, `ChangedFiles`, `UserIdentity`
  - [ ] `internal/gitx/patch.go`: `Patch` (`diff-tree -p -r -M -U0 --diff-algorithm=histogram --indent-heuristic`) + `--raw --numstat -z` parsing
  - [ ] `internal/gitx/worktree.go`: `AddWorktree`, `OpenWorktree`, `RemoveWorktree`, `RepairWorktrees`, `Worktree.Move`, `Worktree.Status`
  - [ ] `internal/gitx/commit.go`: `Worktree.Commit` using temporary index onto expected parent (`D13`), commit excludes (links, copies, `.claude/.cc-writes`, `.claude/settings.local.json`, post-setup untracked baseline), `RS12` path rejections
  - [ ] `internal/diff/parse.go`: parse `-U0` patches + `RawEntry` into `[]FileDiff` (handling `@@ -a,0 +b @@`, renames, binary, mode changes, CRLF)
  - [ ] `internal/diff/build.go`: `Build` with `StepGap=2`, `HunkGap=8`, `MaxLines=40`, splitting at step boundaries only (`D8`), flagging `oversized`
  - [ ] `internal/diff/fingerprint.go`: stable `Fingerprint(path, removed, added)` + `nonTextLines`
  - [ ] `internal/diff/order.go`: glob ordering via `doublestar` (`review.order`)
  - [ ] `internal/diff/steps.go`: deterministic `ApplySteps(base, steps, n)` (`TestApplyAllStepsEqualsFinalFile`, `TestApplyThenRevertReturnsBase`)
  - [ ] `internal/engine/session.go`: `CreateSession`, `ListSessions`, `GetSession`, `ArchiveSession`
  - [ ] `internal/engine/commit.go`: `BeginSubtask`, `CommitSubtask`, `Diff`, `Steps`, `FileContent`, `deriveHunks`
- [ ] **M0.5 Agent API, MCP Server & Annotations (`internal/agentapi/`, `internal/mcp/`, `internal/engine/annotate.go`)**
  - [ ] `internal/agentapi/service.go` & `dispatch.go`: `Service` interface (19 tools) + `ToolNames` map
  - [ ] `internal/engine/agentapi.go`: `AgentAPI` adapter implementing `agentapi.Service`
  - [ ] `internal/mcp/server.go`, `tools.go`, `schemas.go`, `caller.go`, `errors.go`, `limit.go`, `instructions.go`: stdio MCP server (`go-sdk`), `CallerFromEnv`, structured error + hints, 40,000-char `fitOutput` truncation (`RS19`), M0 stub responses (`internal` + hint `"not in M0"`) for post-M0 tools
  - [ ] `internal/engine/annotate.go`: `AnnotateHunks`, `SubmitForReview` (`checkSubtask`, `checkAnnotations`, `findConflictMarkers`, `I4`)
- [ ] **M0.6 Daemon, Client, CLI & Project Registry (`internal/daemon/`, `internal/client/`, `internal/engine/project.go`, `cmd/stile/`)**
  - [ ] `internal/engine/project.go`: `OpenProject` (root commit hash, `<hash>-2` second clone `D17`, reject shallow clones), `ConfirmProjectMove`, `ListProjects`, `ResolveCaller` (`R4.2`)
  - [ ] `internal/client/runtime.go`, `discover.go`, `human.go`, `agent.go`: XDG paths, `daemon.json` + `State/token` (`0600`), `EnsureDaemon`, loopback HTTP client, Unix-socket agent client
  - [ ] `internal/daemon/lifecycle.go`, `server.go`, `middleware.go`, `auth.go`, `bus.go`, `sse.go`, `static.go`, `agent_socket.go`, `routes_*.go`: `127.0.0.1` HTTP server, Host/Origin/Bearer security middleware (`RS21`), `0600` Unix socket `/agent/v1/{tool}`, SSE ring-buffer bus, `web/embed.go` static fallback (503 when empty)
  - [ ] `cmd/stile/`: `main.go`, `cli_common.go`, `cli_open.go` (`stile open`), `cli_session.go` (`stile new`, `stile sessions`, `stile show`), `cli_serve.go` (`stile serve`, `stile mcp`, `stile version`)
- [ ] **M0.7 Plugin Draft, Fixtures, CI & M0 Integration Test**
  - [ ] `plugin/.claude-plugin/plugin.json` (no `.mcp.json`, no `hooks/`)
  - [x] `plugin/embed.go` (`Materialize` + 12-char `skill_version` SHA-256, tamper repair, symlink safety)
  - [ ] `plugin/agents/implementer.md` and M0 `plugin/skills/stile-protocol/SKILL.md`
  - [ ] `internal/testutil/` standard-library fixture helpers + `testdata/repos/go-basic.fi`, `testdata/restack/{clean,no-op}/`, `testdata/fakeharness/main.go` + `scripts/review-loop.json` — _status: `internal/testutil` and `go-basic.fi` done; restack fixtures and fakeharness open (Wave 5)_
  - [ ] `.github/workflows/ci.yml` (`go` job) + `TestGitignoreKeepsGitkeep` + `TestEmbedCompilesWithPlaceholder`
  - [ ] `TestM0FakeHarnessProducesAnnotatedSubtasks` (`//go:build integration`)

---

## Milestone 1 — Read-Only UI, Step Mode, Keybinds, Layout, Setup & Checks (`M1`)

**Goal:** Full read-only web UI with URL-driven navigation, live SSE, step/diff/file CodeMirror 6 views, keyboard navigation, motion policy, 3-tier container-query layout, and `stile.toml` setup/check runner with UI hash approval.
**Exit criteria:** `make e2e` green across all 6 Playwright projects (`1400/900/360` x `full/reduced`, page + iframe); `make bench-frames` `<16 ms` on 5,000-line fixture; manual keyboard stepping in full page & narrow panel.

- [ ] **M1.1 Config, Setup & Checks (`internal/config/`, `internal/checks/`, `internal/engine/config.go`)**
  - [ ] `internal/config/config.go`, `parse.go`, `global.go`, `paths.go`, `snapshot.go`: `stile.toml` & `~/.config/stile/config.toml` parsing with unknown-key warnings, `Hash`, `PersonalConfig`, `WriteApproved`
  - [ ] `internal/checks/env.go`, `runner.go`, `setup.go`: `Setup` in strict `copy -> commands -> link` order (`RS13`, unlink symlinks before retrigger), check `Runner` with per-check timeouts & optional `bwrap` sandbox, log tails
  - [ ] `internal/engine/config.go`: `ScanSources`, `ProposeConfig`, `DraftConfig`, `ApproveConfig`, `RejectConfig`, `ConfigState`, `ListProposals`, `runSetup`, `RunSetup`, `ensureSetupCurrent`, `runChecks`, `RunChecksAtTip`, `RecoverChecks`, `GetCheckResults`
  - [ ] `plugin/skills/stile-setup-draft/SKILL.md`
- [ ] **M1.2 Read-Only & Config HTTP Schemas + Daemon Routes**
  - [ ] Add `schemas/api/*.json` for read endpoints (`Projects`, `Sessions`, `Tree`, `DiffOut`, `StepsOut`, `FileOut`, `CheckRecord`, `Settings`, `SSEFrame`) and config endpoints (`ConfigState`, `Proposal`, `DraftConfigIn`, `ProposeConfigOut`, `ApproveConfigIn`, `RejectConfigIn`), plus `steps.visited[]` (`RS26`), `POST sessions/{s}/visited` (`VisitedIn`), `POST sessions/{s}/setup/run`, `POST sessions/{s}/checks/run`
  - [ ] Run `make gen` and verify `make gen-check`
  - [ ] Wire handlers in `internal/daemon/routes_*.go`
- [ ] **M1.3 Web Toolchain & Codegen (`web/`)**
  - [ ] Finalize `web/.npmrc`, `web/package.json`, `web/tsconfig.json`, `web/vite.config.ts`, `web/index.html`, `web/vitest.config.ts`, `web/playwright.config.ts`
  - [ ] Implement `web/scripts/gen-types.mjs` (`json-schema-to-typescript` 16.0.0 -> `web/src/api/types.gen.ts` + ID aliases)
  - [ ] Implement `web/src/main.tsx`, `app/router.tsx` (`/`, `/p/$project`, `/p/$project/s/$session`), `app/search.ts` (`subtask`, `hunk`, `step`, `rev`, `from`, `view`, `split`, `panel`), `app/boundaries.tsx`, `app/pages.tsx`
  - [ ] Implement `web/src/api/client.ts`, `auth.ts` (`#k=<code>` exchange -> `localStorage` Bearer), `sse.ts` (fetch SSE + `Last-Event-ID`), `live.ts` (`SSE_EFFECTS`, `createInvalidator`), `queries.ts` (`qk.*`, `keepPreviousData`)
  - [ ] Implement `web/src/state/ui.ts` (zustand: `panelsOpen`, `zen`, `focusRegion`, `selection`, `visited`), `state/connection.ts`
- [ ] **M1.4 Web Shell (`web/src/shell/`)**
  - [ ] `Shell.tsx`, `useCanonicalView.ts`, `SearchDialog.tsx`
  - [ ] `TopBar.tsx` (`ProjectSwitcher`, `SessionSwitcher` with "open in new tab", `AgentStatusChip`, `AgentPopover`, `PendingCount`, `ApplyLink`, `ConnectionDot`)
  - [ ] `LeftPane.tsx`, `ObjectiveBlock.tsx`, `ResearchAccordion.tsx`, `TreePane.tsx`, `SubtaskTree.tsx`, `TreeRow.tsx`, `StatusChip.tsx`, `ChecksStatus.tsx`
  - [ ] `Banners.tsx` (`BaseMovedBanner`, setup failed, config approval, unverified checks), `EmptyStates.tsx`
- [ ] **M1.5 Step Mode, CodeMirror 6 Views, Keybinds, Motion & Container Layout**
  - [ ] `web/src/steps/model.ts`: pure `applyChanges`, `revertChanges`, `runChanges`, `materialize`, `minimalChange`, `lineMap`, `FileTrack`, `stepKey`, `stepFingerprint` (verify against `testdata/steps/golden.json`)
  - [ ] `web/src/steps/cursor.ts`: `StepCursorProvider`, `useStepCursor`, `CursorController` with key-repeat coalescing and URL sync (`step` = applied count)
  - [ ] `web/src/steps/decorations.ts`, `theme.ts`, `CodeView.tsx` (virtualized CM6 step/diff/file modes), `StepHeader.tsx`, `GutterStrip.tsx`, `FileNav.tsx`, `RevisionPicker.tsx`, `ReadOnlyBanner.tsx`
  - [ ] `web/src/diffview/chunks.ts`, `unified.ts`, `split.ts` (`@codemirror/merge` `unifiedMergeView` + `MergeView`)
  - [ ] `web/src/keys/registry.ts`, `keymap.ts` (`DEFAULT_KEYMAP`, browser-reserved validation, `[keys]` overrides), `dispatcher.ts` (inert in inputs except `Esc` and `Mod+Enter`), `HintBar.tsx`, `HelpOverlay.tsx` + `keymap.test.ts`
  - [ ] `web/src/motion/policy.ts`, `animate.ts` (120–250 ms, `transform`/`opacity` only, honours `prefers-reduced-motion` + `[ui] motion`)
  - [ ] `web/src/layout/tiers.ts`, `useTier.ts`, `layout.css`, `theme.css` (CSS container queries: Wide `>=1100`, Medium `700–1099`, Panel `<700` down to `320`, light/dark themes)
  - [ ] `web/src/config/{ConfigPanel,ConfigApproval,ConfigDiff,ProposalList}.tsx` & `web/src/onboarding/NoConfig.tsx` (read-only verbatim TOML approval, warning acknowledgement, reject)
- [ ] **M1.6 Benchmarks, Playwright Matrix & CI**
  - [ ] `testdata/repos/node-pnpm.fi`, `testdata/repos/big-5000.gen.go`, `testdata/steps/golden.json`, `testdata/e2e/`
  - [ ] `web/bench/step.bench.ts` (`<16 ms` compute on 5,000-line file)
  - [ ] `web/e2e/fixtures/host.html` + `web/e2e/{layout-tiers,step-nav,motion,sse}.spec.ts` across all 6 Playwright projects
  - [ ] `.github/workflows/ci.yml` (`web` and `e2e` jobs)

---

## Milestone 2 — Review Loop, Plan Gate, Revisions, Restack & Anchors (`M2`)

**Goal:** End-to-end review loop: drafts, comments, atomic submit, threads, deterministic `get_status` queue, plan review gate, revisions, off-tree restack, thread line-mapping, and interactive continue.
**Exit criteria:** `TestM2ReviewLoopScenario` passes comment -> revise -> thread outdated/addressed, plan gate, and interactive continue (`fakeharness` sequential turns); `review-loop.spec.ts` & `keys-inert.spec.ts` green across all 6 Playwright projects.

- [ ] **M2.1 Review Store, Threads & Anchor Mapping (`internal/review/`, `internal/diff/linemap.go`, `internal/engine/review.go`)**
  - [ ] `internal/review/drafts.go`: server-side persistent `DraftStore` (`Load`, `Save` with optimistic `Version`, `Clear`)
  - [ ] `internal/review/validate.go`: validate draft items, scopes, verdicts, blocking-thread gate on approve
  - [ ] `internal/review/threads.go`: thread state machine (`Transition`: `open` -> `addressed`/`wont_do`/`needs_input` -> `resolved`/`reopened`)
  - [ ] `internal/diff/linemap.go`: `MapRange` across `[]Block` (insert, delete, rewrite)
  - [ ] `internal/review/anchor.go`: `RemapAnchor` (lines changed -> `outdated = true`, stays pinned to old revision `I5`)
  - [ ] `internal/engine/review.go`: `GetDraft`, `PutDraft`, `SubmitReview`, `GetReview`, `ReplyThread`, `Ask`, `ListThreads`, `HumanReply` (`needs_input` only, `RS23`), `ResolveThread`, `ReopenThread`, `remapPlan`, `remapThreads`, `MarkVisited`
- [ ] **M2.2 Turn Queue, Session Phase & Plan Gate (`internal/turn/`, `internal/engine/{status,plan}.go`)**
  - [ ] `internal/turn/status.go`: `EffectiveStatus`, `Next`
  - [ ] `internal/turn/queue.go`: deterministic `Queue` (`fix_setup > address_review > replan > revise_stale > research > plan > review_plan > design_next > await_human`, `[review] lookahead`, `D9`, `D14`, `RS4`)
  - [ ] `internal/turn/phase.go`: `Phase` computation
  - [ ] `internal/turn/plan.go`: `Floor`, `TrivialFits`, `ValidateGraph`, `UnackedEdits`, `PlanMetrics` (`planned_files`, `estimated_new_deps`, `max_depth`, `heavy_reasons`)
  - [ ] `internal/engine/status.go`: `GetStatus` (with pending `rules[]` capped at 16 KB per `RS14`, `directives[]`, `queue[]`), `snapshot`, `WithdrawDirective`
  - [ ] `internal/engine/plan.go`: `SetTier`, `SetTierHuman`, `enforceTierFloor`, `SetResearchBrief`, `UpsertSubtask`, `DeleteSubtask`, `PostPlanReview`, `RequestPlanReview`, `Tree`, `PlanReview`, `EditPlan`, `SubmitPlan`
- [ ] **M2.3 Revisions & Off-Tree Restack (`internal/gitx/{mergetree,refs}.go`, `internal/engine/revision.go`)**
  - [ ] `internal/gitx/mergetree.go`: `MergeTree(ctx, base, ours, theirs)` (`git merge-tree --write-tree --merge-base=...`, `-z` conflict path extraction)
  - [ ] `internal/gitx/refs.go`: `CommitTree`, `CommitTreeAs`, `UpdateRefs` (atomic `git update-ref --stdin` `start`/`prepare`/`commit`), `ReadRef`
  - [ ] `internal/engine/revision.go`: `BeginRevision` (`Worktree.Move` detached at `R_k`), `planRestack` (off-tree descendant replay, stops at first conflict, no-op reuse if parent unchanged, `RS5` fingerprint-based approval preservation), `commitView` (single `UpdateRefs` + `emitBatch`), `ReleaseLock`
- [ ] **M2.4 Schemas, HTTP Routes & Web Review/Plan UI**
  - [ ] Add `schemas/api/*.json` for review, threads, directives, tier, plan review/edits/submit, lock release; regenerate (`make gen-check`) and wire `internal/daemon/routes_*.go`
  - [ ] `web/src/review/`: `draftModel.ts`, `draftMerge.ts`, `draftStore.ts`, `undo.ts`, `useDraft.ts`, `anchors.ts`, `markers.ts`, `useReviewExtensions.ts`, `codemirror/{threadMarkers,selectionAnchor}.ts`, `composerStore.ts`, `composer/{Composer,TagCategoryPicker}.tsx`, `ReviewDock.tsx`, `HunkDecisionBar.tsx`, `threadModel.ts`, `ThreadsPanel.tsx`, `ThreadsPane.tsx`, `ThreadCard.tsx`, `DirectivesPanel.tsx`, `SubmitButton.tsx`, `SubmitDialog.tsx`, `submitModel.ts`, `directivePreview.ts`, `useReviewCommands.ts`
  - [ ] `web/src/plan/`: `planModel.ts`, `planSync.ts`, `PlanReview.tsx`, `PlanTree.tsx`, `PlanNodeForm.tsx`, `DependencyPicker.tsx`, `SplitDialog.tsx`, `PlanFindings.tsx`, `PlanSubmitDialog.tsx`
- [ ] **M2.5 Full Plugin, Restack Conflict Fixtures & Tests**
  - [ ] Author `plugin/agents/{researcher,planner,plan-reviewer}.md` and full `plugin/skills/stile-protocol/SKILL.md`
  - [ ] `plugin/plugin_test.go` (`TestManifestName`, `TestNoMcpJson`, `TestNoHooksDir`, `TestProtocolMentionsEveryAction`, `TestProtocolForbidsGitWrites`, `TestToolNamesExist`, `TestFindingEnumsMatch`, `TestSkillFrontmatterParses`, planner/reviewer model difference check)
  - [ ] `testdata/restack/conflict-in-middle/` + `testdata/fakeharness/scripts/{plan-gate,review-loop-2,setup-fail}.json`
  - [ ] `TestM2ReviewLoopScenario` (`//go:build integration`) + `web/e2e/{review-loop,keys-inert}.spec.ts`

---

## Milestone 3 — Direct Edits, Suggestions, Staleness & Apply (`M3`)

**Goal:** Human direct edits (CodeMirror 6 + fsnotify worktree detection), deterministic suggestion application, full 5-cause staleness engine, and off-tree Apply (`commits` and `branch` modes + GPG signing).
**Exit criteria:** All 8 golden restack scenarios green (`clean`, `conflict-in-middle`, `rename`, `binary`, `mode-change`, `crlf`, `no-op`, `hooks-fail`); `TestApplyCommitsOffTree`, `TestApplyBranchRequiresApproved` (`D16`), `TestHooksNotRun` (`D3`).

- [ ] **M3.1 Suggestions & Human Revisions (`internal/review/suggest.go`, `internal/engine/revision.go`, `internal/daemon/watch.go`)**
  - [ ] `internal/review/suggest.go`: `ApplySuggestions` verbatim replacement, mismatch/overlap fallback to plain comment + notice (`R10.6`), `on_locked=as_comments` handling (`RS25`)
  - [ ] `internal/engine/revision.go`: `planHumanRevision`, `planHumanTree`, `HumanEdit`, `RecordWorktreeChanges`, `DiscardWorktree`, correction pairs (`Before`, `After` commit refs)
  - [ ] `internal/engine/review.go`: `AppendEditItem` (`RS24`)
  - [ ] `internal/daemon/watch.go`: `fsnotify` watcher for external worktree edits (`worktree.changed` SSE) and rule file changes
- [ ] **M3.2 Staleness Engine (`internal/stale/`, `internal/engine/status.go`)**
  - [ ] `internal/stale/stale.go`: `Evaluate` covering all F13 causes (`restack_conflict`, `upstream_revision`, `file_overlap`, `base_moved`, `plan_edit`), ensuring independent siblings stay clean (`TestSiblingNeverStale`, `TestRestackClearsOnlyRestackCause`)
  - [ ] `internal/stale/base.go`: `BaseCheck` comparing `base_commit..HEAD` against session files
  - [ ] `internal/engine/status.go`: `evaluateStale`, `ClearStale` (`stale.cleared_by_human`), `CheckBaseMoved`
- [ ] **M3.3 Off-Tree Apply & Recovery (`internal/gitx/apply.go`, `internal/engine/apply.go`, `cmd/stile/cli_guarded.go`)**
  - [ ] `internal/gitx/apply.go`: `DirtyPaths`, `FastForward` (`git merge --ff-only`)
  - [ ] `internal/engine/apply.go`: `ApplyPreview`, `Apply` (`commits` and `branch` modes, `D2`, `D16`, `RS11` `commit.gpgsign` `-S` with 60 s timeout, `Stile-Session`/`Stile-Subtask` trailers, clean abort marking affected subtasks stale), `Reconcile` (crash recovery from git + log)
  - [ ] `cmd/stile/cli_guarded.go`: TTY-gated `stile apply`, `stile archive` (`D7`)
- [ ] **M3.4 Schemas, Web Editor / Stale / Apply UI & M3 Golden Tests**
  - [ ] Add `schemas/api/*.json` for `EditIn/Out`, `RecordChangesIn/Out`, `ApplyPreviewIn/Out`, `ApplyIn/Out`, `Discard`, `ClearStale`; run `make gen-check` and wire daemon routes
  - [ ] `web/src/editor/`: `EditView.tsx`, `SaveBar.tsx`, `editStore.ts`, `WorktreeChanges.tsx`, `lockMessages.ts`
  - [ ] `web/src/review/`: `StaleBanner.tsx`, `ApplyDialog.tsx`, `applyModel.ts`
  - [ ] `testdata/restack/{rename,binary,mode-change,crlf}/`, `testdata/repos/hooks-fail.fi`, `testdata/diffs/*`
  - [ ] `internal/engine/restack_golden_test.go` (all 8 scenarios), `TestApplyCommitsOffTree`, `TestApplyBranchRequiresApproved`, `TestHooksNotRun`, staleness per-cause table tests

---

## Milestone 4 — Headless Harness Driver *(Deferred / Opt-In Automation)* (`M4`)

**Note:** Core interactive Stile (`M0`–`M3`, `M5`, `M6`) is complete and daily-drivable with `[driver] adapter = "manual"`. Do **not** enable `adapter = "claude-code"` until all 10 blocking manual probes (`§09`) pass.

- [ ] **M4.1 Driver Package & Guard Hook (`internal/driver/`)**
  - [ ] `internal/driver/adapter.go`: `ClaudeAdapter` (`Start`, `Resume`, `Stream`, `Cancel`)
  - [ ] `internal/driver/argv.go`: `BuildArgv`, fixed `AllowRules` & `BuiltinTools` (`RS17`), `--setting-sources ""`, `--permission-mode dontAsk`, `--tools`, `--strict-mcp-config`
  - [ ] `internal/driver/files.go`: `WriteTurnFiles`, `RenderSettings`, `mcp.json`, sandbox `denyWrite` / `denyRead` (`~/.local/state/stile`, plugin dir, `.git/{refs,packed-refs,config,HEAD,hooks}`, ensuring `packed-refs` exists)
  - [ ] `internal/driver/hook.go`: `GuardMain` (`stile hook guard` hidden CLI subcommand)
  - [ ] `internal/driver/stream.go`, `turn.go`, `proc.go`: `stream-json` parser (`validateInit`, unknown-type tolerant), pgid process-group tracking & cancel
- [ ] **M4.2 Engine Turn Loop & UI Controls (`internal/engine/turns.go`, `cmd/stile/cli_tools.go`)**
  - [ ] `internal/engine/turns.go`: `OnTrigger` (`session_created`, `review_submitted`, `plan_submitted`, `thread_answered`, `nudge`, `resume`), `runTurns` coalescing, `runOneTurn` (outer `agent` lock), `planDeny`, `CancelTurn`, `ResumeTurn`, `Nudge`, `ShutdownTurns`, `RecoverTurns`, `AgentLog`
  - [ ] Add `schemas/api/` & daemon routes for `POST agent/cancel|resume|nudge`, `GET agent/log`
- [ ] **M4.3 Driver Tests & Mandatory Real-`claude` Probe Gate**
  - [ ] Fake-harness unit/integration tests: `TestFirstTurnArgvGolden`, `TestResumeDiffersOnlyInSessionFlag`, `TestSettingsGolden`, `TestNoBareReadEditWrite`, `TestSettingSourcesEmptyElement`, `TestGuard*`, `TestDenyMirrorsSandbox`, `TestM4SubmitStartsNextTurn`
  - [ ] **Blocking manual probe gate (`STILE_REAL_CLAUDE=1 make test-claude`):** run and verify all 10 probes in Design Spec §09 against real `claude` CLI

---

## Milestone 5 — Tags, Rules Gate, Stats & Retro (`M5`)

**Goal:** Human-only tags & categories, evidence-gated rule updates with backups and one-click revert, unreported rule change detection, `stile stats`, and `stile-retro`.
**Exit criteria:** `TestRetroProposalFromFixtureLogs` passes (only repeated `mistake` patterns survive); one manual weekly `stile-retro` run produces a reviewable proposal from real logs.

- [ ] **M5.1 Rules Gate & Audit (`internal/rules/`, `internal/engine/rules.go`)**
  - [ ] `internal/rules/paths.go`: `ValidatePath` (`[rules].paths`, denylist, path traversal safety)
  - [ ] `internal/rules/gate.go`: `Gate` (existing distinct `mistake`-tagged events >= `evidence_min_events` across >= `evidence_min_tasks` sessions; `TestM9_GateThresholds`)
  - [ ] `internal/rules/files.go`: `Backup`, `ReadBackup`, `WriteAtomic` (in-flight `pending/` recovery marker)
  - [ ] `internal/rules/unreported.go`: `Detect` via start/turn-end/archive hashing (`R18.5`)
  - [ ] `internal/engine/rules.go`: `ApplyRuleChange` (`I2a`), `RulesFeed`, `RevertRule` (`expected_after_hash`), `pendingRules` (`RS14`), `snapshotRules`, `checkUnreportedRules`, `recoverPending`
- [ ] **M5.2 Stats & Retro (`internal/stats/`, `internal/engine/stats.go`, `cmd/stile/cli_tools.go`)**
  - [ ] `internal/stats/input.go` & `metrics.go`: `Compute` over JSONL events (M1–M9: approval without edit, edit distance, tags/categories, overridden adversarial findings, stale rate & false-positive rate, median review dwell time, rules added/reverted, sessions by tier, `by_skill_version`)
  - [ ] `internal/engine/stats.go`: `QueryEvents` (cursor pagination), `Stats`, `editSamples`
  - [ ] `cmd/stile/`: `stile stats --since 14d --json [--project]`
- [ ] **M5.3 Schemas, Rules Feed UI, Skills & Tests**
  - [ ] Add `schemas/api/` & daemon routes for `GET rules/feed`, `POST rules/{id}/revert`, `GET stats`, `GET events/lookup`
  - [ ] `web/src/rules/`: `RulesFeed.tsx`, `RuleCard.tsx`, `RevertDialog.tsx`, `rulesModel.ts`
  - [ ] Author full `plugin/skills/stile-rules/SKILL.md` and `plugin/skills/stile-retro/SKILL.md`
  - [ ] `testdata/logs/*.jsonl` golden fixtures + `TestRetroProposalFromFixtureLogs` + `TestApply_NoGateNoWrite`

---

## Milestone 6 — Retention, Purge, Doctor & Release Builds (`M6`)

**Goal:** Local data hygiene (`retention_days` pruning, `stile purge`), diagnostics (`stile doctor`), and reproducible cross-compiled static release artifacts.
**Exit criteria:** `make release` builds 4 `CGO_ENABLED=0` binaries (`linux/darwin` x `amd64/arm64`) + plugin tarball + `SHA256SUMS`; `TestDoctorGitFloor` green; daily-driven across two projects for a week.

- [ ] **M6.1 Retention & Purge (`internal/engine/retention.go`, `cmd/stile/cli_guarded.go`)**
  - [ ] `internal/engine/retention.go`: `Eligible`, `Applied`, `Prune` (on daemon start, `PRUNING` marker, removes old applied/archived logs + `refs/stile/<sid>/`), `Purge` (`confirm`, `acknowledge_unapplied`)
  - [ ] `cmd/stile/cli_guarded.go`: TTY-gated `stile purge <project>` + daemon `POST projects/{p}/purge`
  - [ ] `testdata/purge/` fixture + retention/purge unit & integration tests
- [ ] **M6.2 Diagnostics (`cmd/stile/cli_tools.go` / `cli_doctor.go`)**
  - [ ] `stile doctor`: verify git `>= 2.40` (`TestDoctorGitFloor`), `stile.sock`, `stile.toml` validity, `web/embed` asset check (warn 503 if missing), `bubblewrap`/`socat` check on Linux (`TestDoctorWarnsWithoutBubblewrap`), `claude mcp list` check for `stile`
- [ ] **M6.3 Release Automation (`.github/workflows/release.yml`, `Makefile`)**
  - [ ] Verify `make release` builds `linux/darwin` x `amd64/arm64` with `CGO_ENABLED=0`, packages `stile-plugin_$(VERSION).tar.gz`, generates `SHA256SUMS`, and verifies `go version -m` shows `CGO_ENABLED=0`
  - [ ] Author `.github/workflows/release.yml` triggered on `v*` tags
