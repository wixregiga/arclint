# ArcLint Clingo-Out Single Source of Truth Plan

Status: approved-for-execution
Architecture: ONE upstream source of truth (`metamodel/clingo/`) generating every downstream Go table, enum, JSON Schema, MCP tool schema, CLI contract, Extension SDK check, agent skill, hook/AGENTS reference, and docs page. Zero dual-metamodel bridges.

## 1. Epic Baseline and Stacked PR Strategy

- **Epic / Baseline Branch (PR #218):** `feat/clingo-ddd-fast-auto` (based on `feat/clingo-ddd-classifier` / PR #217). Holds our verified beta wins plus this committed plan/state checkpoint. Left untouched as the clean, reversible baseline while PR-S1..PR-S4 build on top.
- **Stacked Draft PRs:** Each PR branches cleanly off the previous PR in the stack and opens as a tracked Draft PR on GitHub (`PR-S1 -> feat/clingo-ddd-fast-auto`, `PR-S2 -> PR-S1`, `PR-S3 -> PR-S2`, `PR-S4 -> PR-S3`). Every PR has an isolated diff, passes all CI gates independently, can be reverted or dropped without touching PR #218, and requires zero human merge intervention until the full stack is green and ready to demo.
- **Frozen Read-Only Surfaces:** `main`, `feat/clingo-ddd-classifier` (PR #217), `metamodel/clingo/canonical/*.lp`, `metamodel/clingo/AGENTS.md`, and external `bexporter`.

## 2. The Single-Source Chain (Clingo Outward)

```text
metamodel/clingo/canonical/*.lp     (FROZEN pure DDD canon: 38 concepts, criteria, roles, relations, works, verbatim citations)
        +
metamodel/clingo/conventions/*.lp   (Clingo interview conventions: 74 predicates, participants, spaces, bridges, deferral, verdicts)
        +
metamodel/clingo/arclint/*.lp       (ArcLint recording shapes, built-in code checks, milestones, declined rules, audited by Clingo over canonical concepts/works)
        |
        v   [tools/genmetamodel via go generate: runs Clingo projection + Clingo self-audit]
internal/domain/vocab/metamodel_gen.go   (ONE compiled Go authority; manual metamodel.arclint.yaml retired)
        |
        +---> internal/domain/vocab/               (enums, Classification, EvidenceSource, Schema(), Revision, SummaryDiff, Discover)
        +---> internal/infrastructure/metamodel/   (fail-closed projection, zero hardcoded roles/participants/aliases)
        +---> internal/delivery/mcp/               (agent-complete 4-tool MCP surface: domain_discover, domain_evaluate, domain_define, domain_remove + generated schemas)
        +---> internal/delivery/cli/               (meta schema/discover/evaluate/classify/intake/define + AGENTS.md + hooks)
        +---> internal/infrastructure/extension/   (DomainInfo incl. Description -> tools/gensdktypes -> arclint sdk init -> .arclint/extensions/arclint.d.ts)
        +---> arclint agents skill                 (ONE generated skill + CI-executed examples -> .agents/skills/ & .claude/skills/)
        +---> tools/genclassifying                 (docs/site/content/docs/classifying.md)
```

### Why `metamodel/clingo/arclint/*.lp` keeps `canonical/*.lp` 100% frozen and fast
- `metamodel/clingo/canonical/*.lp` is never edited; `mise run clingo-verify` runs unchanged on `canonical/*.lp` + `conventions/*.lp`.
- The hot per-candidate libclingo solver loads only `canonical/*.lp` + `conventions/*.lp` + `engine/*.lp` (zero latency regression).
- `metamodel/clingo/arclint/*.lp` sits beside `canonical/` and `conventions/` and is loaded by `tools/genmetamodel` (and its Clingo audit query `arclint/audit.lp`) to guarantee formally that every ArcLint recording block, built-in check, milestone, and declined rule references real canonical concepts/works with zero drift.

---

## 3. Exact File Change Map (PR-S1 through PR-S4)

| PR | File / Symbol | Current State | Required Change |
|---|---|---|---|
| **PR-S1** | `domain.arclint.yaml` (`vocabulary` context) | Misses 4 already-enforced invariants on `Classification` and `UbiquitousLanguage` | Record via `arclint domain define` BEFORE code edits: `aggregate-creation-requires-aggregate-support`, `aggregate-property-requires-independent-support`, `canonical-revision-ignores-layout`, `summary-diff-tracks-semantic-changes`; regenerate `domain.arclint.cml` and `AGENTS.md` |
| **PR-S1** | `internal/delivery/cli/adapters/meta/output.go:34,79` | Line 34 still carries bogus `no: [observable]` on `zero-fine-on-time`; line 79 omits `meta discover` and `meta evaluate` | Replace `no: [observable]` with `yes: [expert_rule]`; include `meta discover` and `meta evaluate` in the command summary |
| **PR-S1** | `internal/delivery/mcp/{tools,schema}.go`, `cmd/arclint/compose.go`, `internal/delivery/mcp/tools_test.go` | MCP exposes only 3 tools (`domain_discover`, `domain_evaluate`, `domain_define`); agents cannot remove obsolete terms or resolved open questions via MCP; `tools.go:39` mentions `"Clingo canon"` | Add `domain_remove` MCP tool wired to `application.RemoveDomainDefinition` (with `expected_revision` guard so removals fail closed on stale models, plus strict JSON Schema and structured diff response); replace `"Clingo canon"` with `"canonical DDD meta-model"`; update MCP tests and token budget check |
| **PR-S1** | `internal/application/publish_agents_context.go:54-74` + `cmd/arclint/e2e_agents_test.go:22-57` | `AgentCommandSurface` omits `meta discover`, `meta evaluate`, and `agents mcp`; test only checks root commands | Add `meta discover`, `meta evaluate`, and `agents mcp` to `AgentCommandSurface`; extend `TestAgentsCommandSurfaceMatchesCLI` to verify subcommands under `meta` and `agents`; refresh `AGENTS.md` via `make generate ONLY=agents-md` |
| **PR-S1** | `cmd/arclint/meta_e2e_test.go` | Executes `output.go` `schemaExamples`, never executes `.agents/skills/domain-clingo/references/examples.md` | Add `TestDomainClingoReferenceExamplesExecuteCleanly` running every JSON payload in `.agents/skills/domain-clingo/references/examples.md` through `arclint meta` + MCP and asserting exact statuses (`ready_to_define`, `deferred`, `no_domain_change`) and zero unexpected questions |
| **PR-S1** | `rules.arclint.yaml:240-287,363-369` + `.arclint/tests/` + `mise.toml:41` | Adapter-vocab rules omit `clingo`, `libclingo`, `purego`, `ebitengine`; no `adapter-folder-isolation` on `internal/infrastructure/metamodel/`; `mise.toml:41` omits `skill-copies` | Add all 4 vendor terms to `architecture/no-adapter-vocabulary-in-core` and `vocabulary/no-adapter-names-in-domain-recording`; add `infrastructure/sibling-metamodel-adapters-independent`; add positive/negative `.arclint/tests/` fixtures; add `skill-copies` to `mise.toml:41`; refresh `AGENTS.md` |
| **PR-S2** | `metamodel/clingo/arclint/*.lp` (new: `recording.lp`, `enforcement.lp`, `works.lp`, `declined.lp`, `projection.lp`, `audit.lp`) | Recording shapes, built-in checks, milestones, and declined rules live in a separate manual YAML file (`internal/domain/vocab/metamodel.arclint.yaml`) disconnected from Clingo | Express ArcLint's recording shapes, built-in code checks, milestones, and declined rules as Clingo ASP facts referencing `canonical/*.lp` `concept/5` and `work/6` directly; audit with `arclint/audit.lp` so zero dangling concepts, works, roles, participants, or spaces can exist; never touch `canonical/*.lp` or `metamodel/clingo/AGENTS.md` |
| **PR-S2** | `tools/genmetamodel/main.go` + `main_test.go` + `internal/domain/vocab/metamodel.go` + `metamodel_gen.go` + delete `internal/domain/vocab/metamodel.arclint.yaml` | `tools/genmetamodel` reads manual `metamodel.arclint.yaml` | Point `tools/genmetamodel` at Clingo (`metamodel/clingo/canonical/*.lp` + `conventions/*.lp` + `arclint/*.lp` + `arclint/projection.lp`) to generate `internal/domain/vocab/metamodel_gen.go` (including canonical concepts, criterion roles, participants, spaces, relation DAG, recording properties, built-in checks, milestones, works, and declined rules); retire `internal/domain/vocab/metamodel.arclint.yaml`; keep `TestGeneratedTableIsCurrent` regenerating from Clingo |
| **PR-S2** | `internal/domain/vocab/{evidence_source,classification,concept}.go`, `internal/infrastructure/metamodel/clingo/{rank,report}.go`, `internal/application/{classify,discover,evaluate,define_classified,intake}_domain.go`, `internal/delivery/cli/adapters/meta/decode.go`, `rules.arclint.yaml` | Hardcoded participant/space/role/audience strings, leaky `default: spec.Tests` in `rank.go:194`, duplicated `"relation"` alias (3x), hardcoded `ArclintKind`/`canonicalClaimChooser`/`defineOrder`, dead `Facts`/`Cues` on define inputs, unsealed `internal/delivery/cli/adapters/meta/` | Replace every hardcoded enum/list with the Clingo-generated `vocab` tables; fail closed in `rank.go` on unknown criterion roles; remove dead `Facts`/`Cues` on `DefineEntryInput`/`DefineRelationInput`; seal `meta_codec_adapter` zone in `rules.arclint.yaml` with `.arclint/tests/` fixtures |
| **PR-S3** | `internal/delivery/mcp/schema.go` + `tools_test.go` | Hand-written 162-line raw JSON strings duplicating `$defs`, `source_kind` (2x), `audience`, `intent`, and `item` fields | Build MCP JSON Schemas for all 4 tools (`domain_discover`, `domain_evaluate`, `domain_define`, `domain_remove`) programmatically from Clingo-generated `vocab` enums and recording properties (same builder pattern as `vocab/schema.go`); add `TestMCPSchemasMatchDomainContracts` |
| **PR-S3** | `internal/delivery/cli/adapters/meta/output.go` | Hand-written `Required Fields (meta define)` and hardcoded participant order | Render `Required Fields` and participant ordering directly from Clingo-generated `vocab.DDD()` |
| **PR-S3** | `internal/infrastructure/extension/sobek/{types.go,sdkinit.go,evaluator.go,sdkinit_contract_test.go}` + `.arclint/extensions/anti_slop.ts` | `DomainInfo` omits `UbiquitousLanguage.Description`; `anti_slop.ts` never checks `domain.description`; `Capability`/`TermCase` unions in `sdkinit.go` lack enum parity tests | Add `Description` to `DomainInfo` and `domainInfoFrom`; run `make generate ONLY="go sdk"`; check `domain.description` in `anti_slop.ts`; add `TestSDKDomainInfoCoversMetaModelRecordings` and `TestSDKAPIEnumsMatchDomain` |
| **PR-S3** | `internal/domain/vocab/{revision,discover}_test.go`, `internal/application/discover_evaluate_test.go` | No completeness test proves `Revision`, `SummaryDiff`, `Discover`, and `matchesExistingNoMutation` cover every Clingo-projected recording property | Add meta-model completeness tests failing CI if any recording property is omitted from any projection |
| **PR-S4** | `internal/domain/vocab/{skillfile,skill_markdown,vocabulary_yaml,clarification,distillation}.go`, `internal/delivery/cli/agents.go`, `internal/application/publish_agents_context.go`, `internal/infrastructure/agents/hooks/events.go`, `tools/genclassifying/`, `.agents/skills/`, `.claude/skills/` | `arclint agents skill`, `AGENTS.md`, hooks, `domain.arclint.schema.json`, and `genclassifying` still emit legacy `domain-librarian` + manual `clarification.go`/`distillation.go`, while `.agents/skills/domain-clingo/` is hand-authored | Generate ONE unified agent skill (including executable examples and Clingo-sourced vocabulary/questions) from `arclint agents skill` driven strictly by Clingo-generated `vocab.DDD()`; align `AGENTS.md` workflow step 3, workflow hooks (`events.go:255`), `domain.arclint.schema.json`, and `tools/genclassifying`; sync `.agents/skills/` -> `.claude/skills/` via `make generate`; verify `agnix --strict` (0 errors, 0 warnings) and full end-to-end demo |

---

## 4. Expected Domain Changes (`domain.arclint.yaml`)

Recorded via `arclint domain define` BEFORE production code in each PR.

| PR | Context | Kind | Entry Name | Exact Rule / Meaning | Verifying Test Target |
|---|---|---|---|---|---|
| PR-S1 | `vocabulary` | `invariant` | `aggregate-creation-requires-aggregate-support` (on `Classification`) | Creating a new aggregate requires a Supported `aggregate` classification; an `aggregate_root` classification alone cannot create one. | `internal/domain/vocab/classification_test.go:TestClassificationRefusesUnsupportedAndNonRecordableConcepts` |
| PR-S1 | `vocabulary` | `invariant` | `aggregate-property-requires-independent-support` (on `Classification`) | Setting or changing an aggregate's `repository` or `factory` requires an independent Supported classification for that property. | `internal/domain/vocab/classification_test.go:TestClassificationRefusesUnsupportedAndNonRecordableConcepts` |
| PR-S1 | `vocabulary` | `invariant` | `canonical-revision-ignores-layout` (on `UbiquitousLanguage`) | A UbiquitousLanguage revision hash is identical across recording paths, formats, and line-number shifts and changes on any semantic edit. | `internal/domain/vocab/revision_test.go:TestUbiquitousLanguageRevisionIgnoresLinesAndRecording` |
| PR-S1 | `vocabulary` | `invariant` | `summary-diff-tracks-semantic-changes` (on `UbiquitousLanguage`) | SummaryDiff reports every created, updated, and removed entry and field change without reporting line-number or format shifts. | `internal/domain/vocab/revision_test.go:TestUbiquitousLanguageSummaryDiff` |
| PR-S2 | `vocabulary` | `invariant` | `evidence-authority-matches-metamodel` (on `EvidenceSource`) | Every canonical participant and space accepted by `EvidenceSource` comes directly from the Clingo meta-model authority. | `internal/domain/vocab/evidence_source_test.go:TestEvidenceSourceAuthorityMatchesMetaModel` |
| PR-S2 | `vocabulary` | `invariant` | `lossless-criterion-roles` (on `MetaModel`) | Every canonical criterion role emitted by Clingo (`test`, `any`, `discuss`) projects faithfully without collapsing unknown roles into a default bucket. | `internal/infrastructure/metamodel/clingo/schema_audience_test.go:TestConceptSchemaPreservesCanonicalCriterionRoles` |
| PR-S4 | `agent` | `value_object` | `agent` context definition | Update `agent` context wording when unified Clingo-generated skill and MCP workflow take over from `domain-librarian`. | `internal/domain/agent/guide_test.go:TestDomainBeforeChangeRemindsOnce` |

---

## 5. Compaction-Resilient Orchestrator and Subagent Rules (D1-D6)

1. **Cold Reload After Compaction:** Read `.arclint/specs/in-progress/meta-v2/source-of-truth-state.json` and the active PR's rows in this file, then run `git status -sb`, `git log -n 5 --oneline`, and `arclint context <active-pr-paths>` before any edit. Never trust compaction prose for SHAs, paths, or PR state.
2. **State Persistence:** Update `.arclint/specs/in-progress/meta-v2/source-of-truth-state.json` after every completed PR or before delegating subagents.
3. **D1 (Domain Before Code):** Record every Section 4 entry for the active PR via `arclint domain define` before editing Go/TS files. Never hand-edit `domain.arclint.yaml` or `domain.arclint.cml`.
4. **D2 (Strict PR Scope Lock):** Touch only files in the active PR's Section 3 map (plus direct `*_test.go`, `make generate` outputs, and `.arclint/tests/` fixtures).
5. **D3 (Never Hand-Edit Generated Artifacts):** Regenerate via `make generate` / `go generate ./...`; never hand-edit `*_gen.go`, `*_gen.ts`, `arclint.d.ts`, `AGENTS.md` (between markers), `docs/schemas/*.json`, `.arclint/schemas/*.json`, `.claude/skills/*`, `classifying.md`, or `CATALOG.yaml`.
6. **D4 (Zero Silent Translation Fallbacks):** Never collapse unknown canonical roles, concepts, participants, spaces, or enums into a `default:` bucket; fail closed with an error and a negative test.
7. **D5 (Frozen Surface Lock):** Never modify `metamodel/clingo/canonical/*.lp`, `metamodel/clingo/AGENTS.md`, `main`, `feat/clingo-ddd-classifier` (PR #217), or `bexporter`.
8. **D6 (Uniform Finish Gate per PR):** Before pushing and opening each stacked Draft PR, pass all of:
   - `CGO_ENABLED=0 make build`
   - `golangci-lint run --fix=false ./...`
   - `go test -race ./...`
   - `./arclint check .` (`0 active finding(s)`)
   - `./arclint rules test`
   - `mise run clingo-verify`
   - `make lint-schema` (whenever schemas change)
   - `rm -f ./arclint` and clean `git status`
   Never use `--no-verify`.
9. **Delegation Packet Rule:** Keep `source-of-truth-state.json`, `domain.arclint.yaml` writes, `make generate`, final gates, git pushes, and PR creation in the orchestrator. When delegating disjoint lanes to subagents, inline the active PR ID, owned paths, frozen paths (D5), rules D1-D6, and exact test commands in the first message.
