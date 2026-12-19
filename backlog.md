# Stile Backlog & Noteworthy Design Notes

> Derived from the **LOCKED** [`Stile-PRD.md`](Stile-PRD.md) (v1.0, 2026-12-13) and [`Stile-Design-Spec.md`](Stile-Design-Spec.md) (2026-12-14).
> This file tracks noteworthy architectural refinements, open owner decisions, deferred scope, unverified external assumptions, environment setup notes, and beyond-PRD/post-v1 ideas. For the ordered implementation plan, see [`TODO.md`](TODO.md).

---

## 1. Binding Refinements Beyond the PRD (`D1`–`D17`, `RS1`–`RS27`)

Where [`Stile-Design-Spec.md`](Stile-Design-Spec.md) differs from [`Stile-PRD.md`](Stile-PRD.md), the Design Spec's deltas (`D1`–`D17`) and resolutions (`RS1`–`RS27`) win. Key items developers must not overlook:

- **Toolchain floors (`D1`):** Minimum **Go 1.26**, **git 2.40** (PRD said 2.38, but `git merge-tree --merge-base` landed in 2.40), **Node 22.12** (Node 20 is EOL), **pnpm 12**.
- **Off-tree git & suppressed hooks (`D2`, `D3`, `D11`, `D13`, `RS11`):**
  - Never use `git cherry-pick` or trust worktree `HEAD`/index.
  - All Stile git invocations pass `-c core.hooksPath=/dev/null` (since `--no-verify` still runs `prepare-commit-msg`, `post-commit`, and `reference-transaction`).
  - Restack and Apply chains are built off-tree via `git merge-tree --write-tree` + `git commit-tree` (with `-S` during Apply when `commit.gpgsign` is true, 60 s timeout), then published in a single `git update-ref --stdin` transaction (`start`/`prepare`/`commit`), followed by `git merge --ff-only` in the main checkout for `commits` mode.
  - `apply --branch` requires every non-dropped subtask to be approved (`D16`).
- **Two-plane security boundary (`D5`, `D6`, `D7`, `RS21`):**
  - HTTP UI auth uses `Bearer` tokens stored in `localStorage` (exchanged from a single-use 60 s `#k=<code>` URL fragment via `POST /api/auth/exchange`) + fetch-based SSE — **never cookies**.
  - The token lives only in `~/.local/state/stile/token` (`0600`), separate from `daemon.json`.
  - Unix socket (`stile.sock`, `0600`) exposes **only** the 19 agent MCP tools; mutating human actions (config approve, apply, rule revert, review submit, purge) are HTTP+token only, and CLI `apply`/`purge`/`archive` require a TTY.
- **Plugin & MCP naming (`D4`, `RS18`):**
  - `plugin/` ships **no `.mcp.json`** and **no `hooks/`**; the server is registered externally as `stile` (`claude mcp add -s user stile -- stile mcp`) so tool names stay uniformly `mcp__stile__*`.
  - `plugin/embed.go` materializes the embedded plugin into `~/.local/share/stile/plugin/<skill_version>/` (12-char SHA-256 prefix), never into `~/.local/state/stile/`.
- **Setup, rules, and review refinements (`D8`, `D9`, `D14`, `D15`, `RS4`, `RS13`, `RS14`, `RS26`):**
  - Setup execution order is strictly `copy` -> `commands` -> `link` (unlinking symlinked `link` entries before retrigger so commands never write through a symlink into the main checkout).
  - Rule files (`[rules].paths`) are never copied into worktrees; pending main-checkout edits are surfaced via `get_status.rules[]` (capped at 16,000 chars total).
  - `Rule writes` (`apply_rule_change`) are the single explicit exception (`I2a` / `RS15`) to invariant `I2`.
  - Hunks split only at step boundaries (`D8`). `Step.Parts` supports multi-part splicing; `Step.Index` is 0-based; URL `step` is the count of steps applied (`0` = base, current step = `step - 1`).
  - CodeMirror 6 (`@codemirror/merge`, `@codemirror/view`, `@codemirror/state`, `@codemirror/commands`) renders **all** code views (`step`, `diff`, `file`, `edit`) (`D15`). No `react-diff-view`, no Shiki, no `tinykeys`.
  - All wire JSON fields (Go `internal/wire` and TypeScript `web/src/api/types.gen.ts`) are `snake_case`, generated from `schemas/`.

---

## 2. Owner Decisions & Open Questions (Confirm Before/During Implementation)

Consolidated from Design Spec §5.1, PRD §10.5, and Part III open items:

1. **Go module path (`RS20`, §14):** Assumed to be `stile` for scaffolding/M0. Confirm final Go module path (e.g., `stile` vs VCS import path) before locking imports.
2. **Post-conflict restack for independent siblings (`RS6`, §06):** Currently follows F12 (after a restack conflict, *every* later subtask is marked stale). Decide whether to keep F12 or continue restacking later siblings with no `depends_on` or file overlap (R13.1).
3. **Retention of archived unapplied sessions (`RS16`, §10):** Currently prunes both applied and archived sessions after `retention_days` (deleting archived unapplied commits). Decide whether archived unapplied sessions should be kept until explicit `stile purge`.
4. **Apply skipping user git hooks (`D3`, §04):** `-c core.hooksPath=/dev/null` causes Apply's `git merge --ff-only` to skip user hooks (`post-merge`, etc.). Confirm keeping this vs running user hooks on Apply.
5. **Unsandboxed setup & checks by default (§07, §09):** Approved `stile.toml` setup/check commands run agent-written code unsandboxed by default (and checks could write through `link` symlinks into the main checkout). Decide whether to accept for v1 or default `[run] sandbox = "bwrap"` on Linux once tested.
6. **Planner vs Reviewer model differentiation (`RS20`, §14):** Currently uses frontmatter aliases `opus` and `sonnet`. If Claude Code's plugin loader ignores or falls back from aliases, F20's "different model" rule fails silently. Verify with real `claude` and pin model IDs if needed.
7. **PRD R6.1 URL state vs zustand layout chrome (`RS27`, §11):** `panelsOpen`, `zen`, `focusRegion`, and `selection` live in zustand (`localStorage`), keeping only navigation state in URL search params. Confirm updating R6.1 wording vs moving layout state to URL.
8. **Syntax highlighting (`§12`):** Intentionally omitted in v1 (no `@codemirror/lang-*` dependencies). Confirm before M1.
9. **Shadow commit author identity (`§04`):** Currently uses user git identity (`UserIdentity`). Decide whether to synthesize a Stile/agent author instead.
10. **Initial `stile.toml` "Draft config" UX (`§13`, §14):** PRD 9.5 mentions a "Draft config" button before any session exists, while `propose_config` requires a session (`stile-setup-draft` prints TOML for pasting when outside a session). Decide whether to add a pre-session server route or keep the copy-paste onboarding flow.
11. **Committed vs personal `stile.toml` & tuning constants (PRD §10.5):**
    - Confirm ergonomics of personal `stile.toml` in project data for repos the user does not own.
    - Tune `review.group_distance` (default 8) and `review.max_hunk_lines` (default 40) from M1 dogfooding.
    - Decide whether the agent can withdraw a future-scoped directive or only the human can.
    - Decide whether per-step notes are needed beyond hunk-level `why`.
    - Confirm CSS transitions + WAAPI vs a motion library via the M1 5,000-line frame-time benchmark.
12. **Minor web contract deltas (`§12`, `§13`, `RS27`):** Reconcile `plan.split` command ID usage and confirm `tinykeys` exclusion.
13. **Persistent interactive plugin install (`§14.8`):** Confirm exact user-scope `claude plugin install` / local marketplace command once tested so interactive mode (`adapter = "manual"`) does not require `--plugin-dir` on every invocation.
14. **M4 Headless driver `--setting-sources ""` & `--restricted` (`§09`, deferred M4):** Dropping user/project Claude settings omits `env`, `apiKeyHelper`, and `model` overrides; decide before enabling M4 whether `[driver]` needs explicit pass-through keys and probe `--restricted`.

---

## 3. Deferred Scope & Blocking Gates

### Deferred to M4 (Opt-In Automation)
- **Headless harness driver (`F16`, `[driver] adapter = "claude-code"`):** Core Stile (`M0`–`M3`, `M5`, `M6`) is complete and usable in interactive default mode (`adapter = "manual"`).
- **Blocking gate before enabling M4:** All **10 real-`claude` manual probes** in Design Spec §09 (`make test-claude` with `STILE_REAL_CLAUDE=1`), verifying:
  - Socket isolation from sandboxed Bash (`stile.sock` / `~/.local/state/stile` inaccessible)
  - Localhost network block even with `WebFetch` enabled
  - `git add` / token `cat` denials under `--permission-mode dontAsk`
  - `--setting-sources ""` ignoring user/project hooks
  - `Task` subagent inheritance of deny rules, MCP access, and `PreToolUse` guard hook (`stile hook guard`)

### Cross-Section Housekeeping for M0/M1 Codegen
- Ensure `schemas/api/*.json` and `schemas/agent/*.json` include every composite field referenced by §§11–13 (`SessionDetail`, `Tree`/`TreeNode`, `StepsOut.visited[]`, `PutDraftIn`, `VisitedIn`, `EditOut`/`RecordChangesOut`, `ApplyPreviewIn` vs `ApplyIn`, `RuleChangeView`, `UnreportedRuleChange`, `ConfigState`, `Settings`, `StatsOut` sub-records) and pass `TestCoreMatchesSchema` + `make gen-check`.

---

## 4. Unverified External Assumptions

Track and verify as each milestone hits these dependencies:

- **Git 2.40 floor (`§03`, `§04`):** `GIT_ATTR_SOURCE` requires git 2.41+ (committed `.gitattributes` ignored during derivation on 2.40); `merge-tree`, `check-ignore --stdin -z`, `add --pathspec-from-file`, and `fast-import` SHA determinism were tested only on git 2.56.1.
- **macOS parity (`§01`, `§02`, `§07`, `§09`, `§14`):** `syscall.Flock`, `os.File.Sync`, `Setpgid`, APFS `O_EXCL`/symlink/case-insensitivity, macOS sandbox behaviour, and Homebrew git version are untested.
- **Web/Node toolchain (`§11`–`§14`):**
  - `json-schema-to-typescript` `16.0.0` programmatic options and output type names.
  - Compatibility of exact pinned versions together: `react` 19.3.1, `vite` 8.4.2, `vitest` 5.1.2 + `jsdom` 26.1.0, `typescript` 7.0.2 (CLI only — no programmatic API), `react-markdown` 10.1.0, `@vitejs/plugin-react` 6.3.1, `oxlint` 1.97.0.
  - Playwright `reducedMotion` option name and 6-project matrix + iframe `host.html` behavior.
  - `CodeView` 60 fps / `<16 ms` step compute on the 5,000-line fixture.
- **Claude Code CLI & Plugin system (`§14`, Appendix §3):**
  - Plugin manifest fields beyond `name` (`version`, `description`).
  - Agent frontmatter fields (`model` aliases, `effort`, MCP names in `tools`).
  - Runtime availability of `WebFetch`, `Grep`, `Glob` and whether MCP tools work if `ToolSearch` is excluded.
  - Exact `claude mcp list` output format (so `stile doctor` only checks for name presence).
- **CI (`§14.7`):** GitHub Actions runner git version and repo commit-SHA pinning policy.

---

## 5. Environment & Scaffolding Notes (Observed 2026-12-14)

- Local environment checked: Go `1.27.4` (`linux/amd64`), git `2.56.1`, Node `v22.23.1`, npm `10.9.8`, GNU Make `4.4.1`, `pnpm` `12.29.0` (installed into `~/.local/bin/pnpm`).
- Go dependencies (`modernc.org/sqlite@v1.64.0`, `github.com/modelcontextprotocol/go-sdk@v1.9.1`, `github.com/fsnotify/fsnotify@v1.10.1`, `github.com/oklog/ulid/v2@v2.1.2`, `github.com/BurntSushi/toml@v1.6.0`, `github.com/bmatcuk/doublestar/v4@v4.10.7`, tool `github.com/atombender/go-jsonschema@v0.24.1`) are pinned in `go.mod`/`go.sum` and verified via `go mod verify`.
- Web dependencies are pinned in `web/package.json` and `web/pnpm-lock.yaml`. `web/.npmrc` includes `manage-package-manager-versions=false` and `verify-deps-before-run=false` (in addition to `save-exact=true` and `engine-strict=true`) so offline `pnpm` lint/test/typecheck runs do not hit the registry or wipe `web/node_modules`.
- Note from `pnpm` install: `@tanstack/react-router` has an unapproved `skills` lifecycle/config prompt (`pnpm approve`); keep an eye on it during M1 web setup if router skills are unwanted or unused.

---

## 6. Post-v1 / Beyond-PRD Ideas

- `go test -update` flag for regenerating restack golden expectations with a diff preview.
- Property-based testing of off-tree restack against `git rebase` on randomized edit sequences.
- Pinned/self-hosted CI runner for stable `make bench-frames` frame-time regression tracking.
- `claude plugin eval` in CI alongside `plugin/plugin_test.go`.
- Sparse checkout optimization for worktree creation on very large monorepos (PRD §10.4).
- Language-aware analysis, syntax highlighting (`@codemirror/lang-*`), and non-Claude harness adapters.

---

## 7. Build Log (Findings & Decisions Made While Building)

### Wave 1 (2026-12-19): `schemas`, `wire`, `core/interfaces`, `testutil`, `plugin.Materialize`

**Decisions (owner-approved architecture calls, applied):**
- **A1: one owner for stored-status transitions.** `turn.Next` has no caller in the spec (line 4710), so the table lives next to `ReviewOutcome` in `internal/core/rules.go` as `core.Transition` + `core.NextStatus(from, t) (SubtaskStatus, bool)`, shared by the projector and the engine guards. Named `Transition` because `core.Trigger` already exists (harness turn triggers). `EffectiveStatus` and `Designed` are NOT in core: they stay for the later `turn` package. The Guard column of the spec table is the caller's job. `TxRestacked` from `approved` returns `ready_for_review`; the caller keeps `approved` when the hunk fingerprint set is unchanged (RS5). `TxHardDelete` from `planned` returns `("", true)` (row removed). `stale` is not a stored status, so `NextStatus(stale, ·)` is always false. `review.CarryHunks` must be derived from `core.CarryHunks`, not re-written (M2.1).
- **A3: one "setup due" rule** (`ensureSetupCurrent`, spec 5817-5821): a failing setup is not re-run on every commit. `CommitSubtask` step 9 (3187) and `snapshot()` (4996) call it. Spec clarification, applies at M1.1.
- **`TurnRequest` fields:** Part II (line 709) and the driver (7147) carry `TurnTimeout time.Duration` (`turn_timeout`) and `BudgetUSD float64` (`budget_usd`); §02 (1747) omits them. Followed Part II. Field order matches neither section exactly (new fields appended after `Sandbox`); JSON is unaffected.
- **`testutil` API (parent-defined, the spec names only the package):** `RepoRoot()` (walks up from the cwd to the `module stile` go.mod, so it also works under `-trimpath`), `GitEnv()`, `Git(t, dir, args...)`, `NewRepoFromFI(t, recipe)`. `GitEnv` is an allowlist (PATH plus fixed identity/locale), not `os.Environ()`, so inherited `GIT_DIR` and similar cannot leak into test repos; `GIT_CONFIG_GLOBAL=/dev/null` (spec says "an empty file"), `HOME=/nonexistent`.
- **Dependency:** `github.com/google/jsonschema-go v0.4.3` added to `go.mod` as `// indirect` (the version go-sdk v1.9.1 requires). Never run `go mod tidy` until the importing code exists.

**Spec ambiguities hit (resolve before the milestone that depends on them):**
- **§05 open item 2 (line 4530) vs RS1, for M2.3 kickoff:** RS1 says refs first, then one append; §04 `commitView` appends first, then rolls refs forward. One must change. Default is RS1, which means re-deriving the crash-point table (3766-3781). Raise with the owner before any publisher is written.
- Spec 4707-4708 lists the transition constants without `TxRestacked`, but the table (4729) uses it. Added.
- B1 (`snapshot()` fold into `turn`, `stale`+`turn` merge) is decided at M2.2 kickoff; B2 (rule-write transaction into `rules`) at M5.1.

**Codegen findings:**
- `go generate ./internal/wire` prints 11 "Multiple types map to the name X" warnings (ItemID, HunkID, HunkKind, HunkStatus, ProjectID, ReviewID, SessionID, SubtaskID, SubtaskStatus, ThreadID, ThreadStatus). Output has no `_1` identifiers, each name is declared once, and it is byte-identical across runs. The warning reproduces with `common.schema.json` alone; exact generator trigger (`pkg/generator/output.go`, `uniqueTypeName`) not isolated. Noise unless the output ever changes.
- Generated structs tag 9 **optional** list fields `omitempty,omitzero` (`Action.subtask_ids`, `ConfigSource.warnings`, `ApplyPreviewIn.subtask_ids`, `AskIn.options`, `QueryEventsIn.categories/sessions/tags/types`, `SubmitForReviewIn.subtask_ids`). An empty optional list is therefore omitted, not `[]`; `Normalize` cannot change that. No **required** array carries an omit tag (verified for all 14 tested response types); `TestNormalizeNoNullArrays` now fails if one ever does.

**Known gaps accepted for now (found by the independent audits, not fixed):**
- `TestNormalizeNoNullArrays` checks the schema's top-level `required` keys, not full JSON Schema validation (spec 10638): full validation needs `jsonschema-go` as a direct dependency (parent `go get` when the validator is first needed, together with `TestCoreMatchesSchema`).
- `wire.Normalize` documents that its argument must be acyclic; it does not walk unexported embedded structs or `reflect.Array` (the generated types have neither).
- `schemas` enum tests cover the 23 enum `$defs` in both directions against `internal/core/types.go`. Not covered: `core.EventType`, `core.ErrCode`, and the inline enums in `agent/reply_thread.in.json`, `api/SessionDetail.json`, `api/Settings.json`, `api/OpenProjectOut.json`.
- `plugin.Materialize`: concurrent calls on one root can fail (the daemon lock serialises them in production, spec 1162/1167); an extra empty directory inside a version dir is not detected (spec says "regular files", 10276); a crash between `MkdirTemp` and `Rename` leaves `.tmp-*` directories nothing removes. Revisit in M6 (`stile doctor` / retention).
- `testutil` fixture determinism across git versions stays UNVERIFIED (spec §14.9; see section 4).

**Open follow-ups from this wave:** `TestCoreMatchesSchema` (needs `wire.Normalize` + `jsonschema-go`); the `mcp.AddTool` registration clause of `TestAgentToolsBundle` (needs go-sdk in `go.mod`, parent `go get` before Wave 3).
