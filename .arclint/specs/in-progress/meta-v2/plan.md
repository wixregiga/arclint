# ArcLint Meta v2 Living Implementation Plan

Status: in-progress
Epic branch: `feat/clingo-ddd-fast-auto` (per-phase branches rebase-merged here; never squash, never merge to `main`, never touch `feat/clingo-ddd-classifier` / PR #217)
Frozen canon: `metamodel/clingo/canonical/*.lp` and `metamodel/clingo/AGENTS.md` (zero edits)
Stop gate: Stop immediately after Phase 3 Product Slice; do not run benchmarks or LLM-in-loop eval until live demo and review are presented.

## 1. First-Principles Cold-LLM Critique & Plan Evolution

Before writing code, we stress-tested the initial draft contract against a cold LLM caller (independent audit by Codex `gpt-6.3-astra` high + live native `libclingo 5.8.3` probes). Six concrete flaws were corrected:

1. **Removed private taxonomies (`families`, `kind_group`):** Cold LLMs should not memorize invented categories like `thing` or `action` (aggregates are both objects and boundaries; specifications are both rules and operations). Instead, `discover` and `evaluate` accept **canonical DDD claims** (`entity`, `value_object`, `aggregate`, `invariant`, `assertion`, `specification`, `domain_event`, `domain_service`, `application_service`, `bounded_context`, `repository`, `factory`, `context_relation`, concrete relation kinds, plus `relation` alias resolving to `context_relation`). Missing `claim` in `evaluate` returns `needs_focus` plus compact canonical choices instead of running unrestricted 38-concept ranking that asks irrelevant questions (e.g., whether an entity "already happened").
2. **Derived typed neighbors directly from `canonical/relations.lp` via `projection.lp`:** `projection.lp` already exposes `concept/5`, `effective_criterion/4`, `incompatible/2`, `specializes/2`, `can_realize/2`, and `can_contain/2`. Crucially, `assertion` and `specification` are `can_realize` realizations of `invariant` (not exclusive rivals; all three can be simultaneously `Supported`), whereas `entity`/`value_object` and `domain_service`/`application_service` are `incompatible`. Discovery exposes expected polarity, mandatory `tests` vs advisory `discuss` criteria, and typed neighbors directly from Clingo.
3. **Consolidated 4 verbs into 3 unequivocal tools (`domain_discover`, `domain_evaluate`, `domain_define`):** Merging structural `impact` preview into `domain_evaluate` (and `meta define --dry-run`) eliminates overlap between `evaluate`, `impact`, and `define --dry-run`, keeping one unequivocal write tool (`domain_define`). Complete expanded MCP tool definitions fit in ~1,159 tokens (`o200k_base`) / ~1,145 tokens (`cl100k_base`).
4. **Replaced server-side `proposal_id` and `idempotency_key` with stateless canonical `digest` + `expected_revision`:** Server-side proposal registries break across CLI processes and MCP restarts; disk registries add temp-file clutter and lifecycle bugs. Instead, `evaluate` returns a copy-ready `define_request` (`items`, `expected_revision`, `digest`), where `digest` is a deterministic SHA-256 bound to normalized batch + live model revision + staged diff. `define` reloads the live recording, verifies `expected_revision`, re-evaluates and re-stages, verifies `digest`, and commits atomically (returning `stale_revision`, `review_changed`, `not_recordable`, or `validation_failed` without writing).
5. **Grouped evidence by source passage instead of per-predicate boilerplate:** Each candidate carries an `evidence` list placed before `claim` in schema order:
   `{source_kind, source, quote, yes[], no[], links[{kind, to}]}`
   with closed `source_kind` enum (`customer_quote | owner_answer | recording | code | test`). `assumption` and fabricated kinds are rejected. Contradictory polarity within one block is rejected; opposing blocks from distinct sources surface `Conflict` with both quotes. Omission means unknown. Legacy CLI `facts:` syntax remains supported on `meta classify` and `meta define`.
6. **Renamed `grouped_owner_questions` to `questions` with strict rank preservation:** Post-classification grouping merges identical `(predicate, participant, space, prompt)` questions across candidates in round-robin rank order while preserving each target `{id, rank, score}`, never summing scores or reranking by group size, and preserving developer routing for `Deferred` aggregate decisions. `--audience owner|team|developer|all` filters displayed prompts without altering canonical verdicts.

## 2. Shared Contract Overview

### Three Primary Operations (CLI + Sealed MCP)
- **`domain_discover`** (`arclint meta discover`): Read-only lookup by `terms`, optional `claims`, optional `context`, optional `level` (1..4). Returns `revision`, `matches` (exact/alias/token with definitions, owners, rules), cross-context `homonyms`, scoped `concepts` (`tests`, `discuss`, `incompatible`, `specializes`, `can_realize`, `can_contain`, `arclint_kind`), scoped `predicates` (`prompt`, `participant`, `space`), `open_questions`, and copy-ready `suggested_items`.
- **`domain_evaluate`** (`arclint meta evaluate`): Read-only claim testing and change preview. Accepts optional `intent` (`domain|presentation|technical`; `presentation`/`technical` short-circuit with zero Clingo calls and `required_changes: []`), `items` (shared shape with `evidence` before `claim` + optional recording fields), and optional `expected_revision`. Handles `needs_focus` when `claim` is omitted, checks existing matches/homonyms/`supported_change`/`already_satisfied`/`classification_disagreement`, runs native `libclingo 5.8.3`, returns per-item verdicts + grouped `questions`, and when all recordable items are ready and definition fields are supplied, stages through `DefineClassifiedDomain` dry-run to emit `impact` (`created`, `updated`, `unchanged`, `removed`, `affected`, `warnings`, `diff`) and `define_request` (`items`, `expected_revision`, `digest`).
- **`domain_define`** (`arclint meta define`): Fail-closed atomic commit. CLI defaults to dry-run (`--dry-run` / `--apply`); MCP `domain_define` is write-only requiring `items`, `expected_revision`, and `digest` from `domain_evaluate`. Re-reads live recording, checks `expected_revision` and recomputed `digest`, enforces `vocab.Classification` gates + word limits + zero em dashes + `conformance.Run` (`anti_slop.ts`), and commits atomically with structured `created`/`updated`/`unchanged`/`removed` summary.

### Backward-Compatible CLI Subcommands Preserved
- `arclint meta schema [--concepts <csv>] [--format md|json]` (filtered progressive schema reading cached `c.meta`, plus concept relationships and JSON Schema output)
- `arclint meta classify [file|-] [--compact] [--audience all|owner|team|developer] [--all] [--no-rank] [--stream] [--format md|json|yaml]`
- `arclint meta intake [--classify] [--all] [--format md|json]` (includes `revision`)

## 3. Phased Execution Plan & Acceptance Criteria

### Phase 1: Quick Wins, Progressive Schema, Revision & Diff (`feat/meta-v2-phase-1`)
- **Owned files:**
  - `internal/domain/vocab/revision.go` (new): `(UbiquitousLanguage).Revision() string` (canonical SHA-256 over line-stripped language) and `SummaryDiff(other UbiquitousLanguage) LanguageDiff` (`Created`, `Updated`, `Removed`, `Changes []FieldDiff`).
  - `internal/domain/vocab/revision_test.go` (new): line/format invariance, mutation sensitivity, structured summary diff tests.
  - `internal/infrastructure/metamodel/clingo/rank.go` & `classify.go`: parse `concept/5`, `incompatible/2`, `specializes/2`, `can_realize/2`, `can_contain/2` from already-projected `projection.lp`; implement `ConceptSchema(concepts []string)` (zero extra solves, canonical neighbor expansion); support `Audience` filtering in `rankQuestions` (preserving `Deferred` verdicts).
  - `internal/application/classify_domain.go` & `define_classified_domain.go` & `intake_domain.go`: add `Audience` on `ClassificationBatch`, `ConceptSchema` + `ConceptGraph` metadata on `SchemaDocument`, `ExpectedRevision` + `Digest` + `Revision` + `Diff` (`Created`/`Updated`/`Removed`/`Impact`) on `DefineBatch`/`DefineResult`, and `Revision` on `IntakeResult`.
  - `internal/delivery/cli/meta.go`, `internal/delivery/cli/adapters/meta/decode.go`, `output.go`: expose `--compact` and `--audience` on `meta classify`; add `--concepts` on `meta schema`; add `--expected-revision` and `--digest` on `meta define` with fail-closed `stale_revision` / `review_changed` errors.
- **Acceptance criteria:**
  1. `arclint meta schema --concepts entity,invariant --format json` returns only scoped concepts, canonical neighbors, and their predicates (<= 700 tokens, 0 extra ASP solves).
  2. `arclint meta classify --compact --audience owner` omits developer prompts while keeping `Deferred` status/reasons and returns concise output.
  3. `UbiquitousLanguage.Revision()` is identical across YAML/CML/line shifts and changes on any semantic edit.
  4. `arclint meta define --expected-revision <wrong> --apply` fails closed without touching disk; valid dry-run/apply prints `created`/`updated`/`removed`.
  5. All repo gates pass, redundant tests pruned, rebase-merged into `feat/clingo-ddd-fast-auto`.

### Phase 2: Model-Aware Discovery & Claim-First Evaluation (`feat/meta-v2-phase-2`)
- **Owned files:**
  - `internal/domain/vocab/discover.go` (new) + `discover_test.go`: `(UbiquitousLanguage).Discover(DiscoveryQuery)` returning exact/alias/token matches, cross-context homonyms, rules, open questions, and 1-hop structural references.
  - `internal/application/discover_domain.go` (new): `DiscoverDomain` combining `vocab.Repository` + `ConceptClassifier.ConceptSchema` with 4-level projections and copy-ready `SuggestedItems`.
  - `internal/application/evaluate_domain.go` (new): `EvaluateDomain` with coarse `intent` short-circuit (`presentation`/`technical` -> zero Clingo calls, `required_changes: []`), strict source-grouped `EvidenceBlock` validation (closed `source_kind` enum, rejects `assumption` and same-block contradictions), `needs_focus` when `claim` omitted, canonical neighbor expansion, model-aware statuses (`supported_change`, `already_satisfied`, `classification_disagreement`, `conflict`, `unresolved`), round-robin grouped `Questions` (preserving per-candidate rank/score), staged dry-run `Impact` preview, and deterministic canonical `Digest` + `DefineRequest`.
  - `internal/application/define_classified_domain.go`: accept unified `DefineRequest` items (supporting both legacy `facts` and strict source-grouped `evidence`) and verify `ExpectedRevision` + recomputed `Digest` atomically before commit.
  - `internal/delivery/cli/meta.go`, `adapters/meta/decode.go`, `output.go`, `cmd/arclint/compose.go`: wire `arclint meta discover` and `arclint meta evaluate`, plus `repositoryPath` support for `meta discover`.
- **Acceptance criteria:**
  1. `arclint meta discover --terms ... --claims ...` returns `revision`, exact/alias matches, cross-context `homonyms`, scoped `concepts` (`tests`, `discuss`, typed neighbors), scoped `predicates`, and `suggested_items`.
  2. `arclint meta evaluate` rejects `assumption` / unsourced evidence, returns `needs_focus` when `claim` omitted (zero off-stratum questions), detects `supported_change`, `already_satisfied`, and `classification_disagreement`, groups shared questions preserving original ranks, and emits `impact` + `define_request` (`digest`) when ready.
  3. Tampering with any field between `evaluate` and `define` fails closed (`review_changed`); concurrent edits fail closed (`stale_revision`); disk stays untouched on any failure.
  4. All repo gates pass, redundant tests pruned, rebase-merged into `feat/clingo-ddd-fast-auto`.

### Phase 3 Product Slice: Sealed `arclint agents mcp`, JSON Schemas & Skill Sync (`feat/meta-v2-phase-3-mcp`)
- **Owned files:**
  - `internal/delivery/mcp/mcp.go` + `tools.go` + `schema.go` (new, zone `mcp_interface`, stdlib + `application` + `domain` only, `external: forbid`): framework-neutral `ServerName`, `Server`, `Tool`, `Invocation`, strict JSON Schema definitions for `domain_discover`, `domain_evaluate`, `domain_define` (<1,200 tokens serialized), and handlers delegating strictly to `DiscoverDomain`, `EvaluateDomain`, `DefineClassifiedDomain` (with stdout isolation: zero non-JSON-RPC output).
  - `internal/delivery/mcp/factory/factory.go` (new, zone `mcp_factory`, `external: forbid`): sealed factory selecting the MCP adapter by ArcLint-owned identity.
  - `internal/delivery/mcp/adapters/gosdk/gosdk.go` (new, zone `mcp_sdk_adapter`, `imported_by: [mcp_factory]`): sole package permitted to import `github.com/modelcontextprotocol/go-sdk/mcp`; supports stdio and testable in-memory `io.Reader`/`io.Writer` transport.
  - `internal/delivery/cli/agent_mcp.go` (new, zone `cli_interface`, `external: forbid`): `NewMCPCommand` exposing `arclint agents mcp [path]` wired via `cli.NewAgentsCommand(..., hooksCommand, mcpCommand)`.
  - `cmd/arclint/compose.go`: wire `mcpfactory.Select(mcp.ServerGoSDK)` into `arclint agents mcp`, add `agents mcp` to `runsWithoutRuleset` and `repositoryPath`.
  - `rules.arclint.yaml` + `AGENTS.md` (via `arclint agents md --write`) + `.arclint/tests/mcp-seal-*.yaml`: declare `mcp_interface`, `mcp_factory`, `mcp_sdk_adapter` zones, `delivery/mcp-seal-present`, `delivery/mcp-interface-dependencies`, `delivery/mcp-factory-dependencies`, `delivery/mcp-sdk-sealed`, `delivery/mcp-sdk-factory-only`, update `composition/selects-adapters` to allow `mcp_interface` and `mcp_factory` (NOT `mcp_sdk_adapter`), and add `modelcontextprotocol` / `gosdk` to adapter-vocab rules.
  - `.agents/skills/domain-clingo/SKILL.md` + `.claude/skills/domain-clingo/SKILL.md` (via `make generate ONLY=skill-copies`): concise contract matching the final 3-verb CLI/MCP workflow, zero em dashes, zero example-domain leaks.
- **Acceptance criteria:**
  1. `arclint agents mcp` serves `initialize`, `tools/list` (<1,200 tokens across the 3 tools), `domain_discover`, `domain_evaluate`, and `domain_define` over stdio JSON-RPC cleanly without corrupting stdout.
  2. `arclint rules test` passes positive and negative fixtures proving `mcp_sdk_adapter` cannot be imported outside `mcp_factory` and `mcp_interface` cannot import external packages.
  3. `CGO_ENABLED=0` builds (`linux/amd64`, `linux/arm64`, `darwin/arm64`), `golangci-lint run ./...`, `./arclint check .` (0 findings), `./arclint rules test`, `mise run clingo-verify`, and `go test -race ./...` all pass.
  4. Rebase-merged into `feat/clingo-ddd-fast-auto`; stop before benchmarks; present live CLI + MCP demo.

## 4. Non-Negotiable Hygiene Rules (All Agents)
- Run `arclint context <owned-paths>` before reading or editing code.
- Zero inline, explanatory, or descriptive comments in production or test Go code. Allow only compiler directives (`//go:build`, `//go:embed`), structural section dividers, and terse one-line Go doc comments strictly where `revive` requires them on exported symbols. Keep exported API minimal.
- Zero example-domain leakage (never mention song/capo/guitar/music or benchmark domains in production code, schemas, or skills).
- Zero em dashes anywhere in authored files or commit messages.
- Zero `panic(` in production Go code.
- Zero additional hand-written markdown files beyond this plan file (except `AGENTS.md` / generated skill mirrors).
- Never weaken `rules.arclint.yaml`, `.golangci.yml`, baselines, or exclusions; never use `--no-verify`.
