# ArcLint Go Binary Execution Flow & Domain Contracts

This reference maps the actual deterministic execution path of the `arclint` binary (`cmd/arclint`) to its owning packages and domain contracts.

## Stage 1 — CLI Entry, Renderer Seal & Exit Codes
1. Entrypoint `cmd/arclint/main.go:15-17` delegates to `run(os.Args[1:])` and exits with the returned integer.
2. Exit codes are contracted in `internal/delivery/cli/cli.go:9-18`:
   - `0` (`ExitClean`): no error-severity active findings, operational errors, or unevaluated rules.
   - `1` (`ExitViolations`): at least one active error-severity violation or operational error (`internal/domain/conformance/assessment.go:210-222`, `internal/delivery/cli/conformance.go:61-63`).
   - `2` (`ExitConfigError`): invalid CLI flags/arguments, malformed `rules.arclint.yaml` or `domain.arclint.yaml`, unknown selector (`--only`/`--exclude`), or unreadable baseline (`cmd/arclint/compose.go:54-67,86-139`, `internal/delivery/cli/conformance.go:43-53`).
   - `3` (`ExitNotEvaluated`): report printed cleanly, but `!assessment.Complete()` because one or more rules were stopped by extension failure/timeout (`internal/delivery/cli/conformance.go:58-60`). **`3` takes precedence over `1`.**
3. Pre-command presentation selection (`resolvePresentation`) selects one sealed renderer (`plain`, `json`, or `lipgloss`) via `reportfactory.Select` (`cmd/arclint/compose.go:60-67`) before constructing repositories or hooks.

## Stage 2 — Domain Recording (`vocab`) & Ruleset Loading (`rule` + `distribution`)
1. `composeKnowledge` (`cmd/arclint/compose.go:98`) resolves `DomainRecording` (`domain.file` or YAML > YML > CML discovery), refusing missing/broken recordings on normal commands while preserving location info for hooks/help/domain diagnostics (`:100-118`).
2. `yaml.NewRepository` (`cmd/arclint/compose.go:136`) loads `rules.arclint.yaml`, validates `Rule`, `Scope`, `Glob`, `Enforcement`, and extends embedded (`embeddedpattern`) plus vendored `.arclint/patterns` (`filesystempattern`) sources.
3. Whole-ruleset checks (`yaml.go` + `extend.go` + `conformance/check.go`) enforce unique qualified `RuleID`s, unique `ZoneName`s, and declared `Zone` references via `rule.RulesetCheck.ValidateConfigured` (`AssertUniqueQualifiedID`, `AssertUniqueZoneNames`, `AssertReferencedZonesDeclared`), alongside `RuleTest` and `UnknownImportPolicy` invariants, while `adoption` owns Pattern bindings (`Binding`, `Bind`), `Installation`, and `Override` in its isolated bounded-context package (`internal/domain/adoption`).

## Stage 3 — Scoped Repository Observation (`application` + `language`)
1. `AssessConformance.Execute` (`internal/application/assess_conformance.go:84-150`) filters rules via strict selectors (`selectRules`, `:157`) rejecting empty or unmatched `--only`/`--exclude` filters.
2. `ObservationSource.Observe` (`:22-24,108`) collects normalized `Observations` (`internal/domain/conformance/observation.go:409-421`) across Go (`go/parser` + `go/types`), TypeScript (`gotreesitter` + `tsconfig`), Python (`gotreesitter` + C3 MRO), and Rust (`gotreesitter` + `Cargo.toml` + `#[cfg(test)]` omission).
3. `NamedTestsToRead` passes `verified_by` test files separately from production scans; `Observations` forbids overlap with production files and strips call/field-type facts from test files.

## Stage 4 — Conformance Evaluation, Evidence Matrix & Extension Sandbox
1. `conformance.Run` builds one shared `Facts` projection for both native checks and custom extensions.
2. **Evidence-strength to Outcome contract** (`internal/domain/conformance/check.go:200-247`, `outcome.go:8-28`):
   - `AssuranceExact`: violations -> `violates`; zero findings (with resolved refs) -> `conforms`.
   - `AssurancePartial`: violations -> **`violates`**; zero findings -> `undetermined` (`PermitsConformance() == false`).
   - `AssuranceHeuristic` / default: violations -> `suspected_violation`; zero findings -> `undetermined`.
   - Unresolved references when zero violations occur downgrade `conforms` -> `undetermined` with reasons (`judgedEvaluation`, `check.go:234-247`).
   - Missing facts/languages yield `unsupported`; excluded subjects yield `not_applicable`; stopped extensions yield `failed` + `DiagnosticNotEvaluated` (`diagnostic.go:79-97`).
3. Parse failures (`facts.ParseFailure != ""`) and unknown imports emit operational `Diagnostic`s (`check.go:292-310`); `ExtensionFailure` scope breaches discard all violations from that extension run and mark selected subjects failed.

## Stage 5 — Baseline Capture, Apply & Prune (`baseline`)
1. `baseline.Capture` (`internal/domain/baseline/snapshot.go:52-74`) hashes `(Rule.Qualified(), Subject.Identity(), Message)` via line-independent SHA-256 `Entry.Fingerprint()` (`entry.go:48-50`), refusing incomplete assessments (`!a.Complete()`).
2. `Snapshot.Apply` (`snapshot.go:118-152`) consumes at most one entry count per matching active finding, skips `NotEvaluatedRules` (rules stopped by extension failure/timeout) so findings hidden by stopped extensions do not become stale, and reports unused evaluated counts as stale.
3. `Snapshot.Prune` (`snapshot.go:157-199`) refuses pruning on incomplete assessments (`!a.Complete()`) or assessments containing any `OutcomeFailed` evaluation, drops resolved entries, reduces counts, and never adopts newly introduced violations; `RefreshBaseline.Execute` (`internal/application/refresh_baseline.go:47-78`) calls `Snapshot.Prune` and persists the pruned snapshot.

## Stage 6 — Agent Guidance, Hooks & Studio (`agent` + `delivery/mapserve`)
1. `GetArchitecturalContext`, `ScopeDomainKnowledge`, `ObserveDependencies`, and `GuideWorkflow` translate zones, rules, and recorded domain entries into contextual briefings and `AGENTS.md` sync checks (`TestAgentsBlockCurrent`).
2. Agent hooks exempt test files (`internal/infrastructure/agents/hooks/test_files.go:21-40`) and advise without blocking when context lookup, domain recording, or final verification was skipped.
3. `mapserve` (`internal/delivery/mapserve`) serves the embedded Studio web UI with file locking, SHA-256 revisions, and Origin/Host CSRF guards.
