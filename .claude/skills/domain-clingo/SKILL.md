---
name: domain-clingo
description: Use when adding or changing domain features, fixing domain bugs, interviewing a product owner about unclear or implicit requirements, classifying DDD concepts (bounded_context, aggregate, entity, value_object, invariant, assertion, specification, domain_event, domain_service, context_relation), or maintaining a project's Ubiquitous Language with ArcLint's deterministic Clingo engine via the arclint MCP server or arclint meta CLI.
---

# Domain Clingo

Drive domain discovery, owner interviews, Ubiquitous Language recording, and test-first feature implementation through ArcLint's deterministic Clingo workbench. Treat the engine as a black box: never guess tactical DDD kinds from prose, never read solver internals, and never hand-edit `domain.arclint.yaml` or `domain.arclint.cml`.

## Tool Surface (MCP First, CLI Fallback)

Use the **Hands + Playbook** boundary:

- Prefer the connected `arclint` MCP tools (`domain_discover`, `domain_evaluate`, `domain_define`, loading them via tool search if deferred by your host under a server prefix such as `mcp__arclint__*`).
- Fall back to the identical `arclint meta` CLI commands only when no `arclint` MCP server is connected. Distinguish an unavailable MCP server from a failed MCP tool call: if an MCP tool call returns an error or refusal, fix the input or workflow error and retry through MCP rather than silently switching to CLI after a failed call.
- Do not start `arclint agents mcp` from a shell inside a session; configure it in the host (`command: arclint`, `args: ["agents", "mcp"]`).
- See [references/examples.md](references/examples.md) for executable MCP JSON and CLI payloads (including `evidence` blocks, `statement`, `on`, `identity`, `owner`, `raised_by`, `verified_by`, and `impact.diff`).

| Step | MCP Tool | CLI Equivalent | Key Inputs | Key Outputs |
|---|---|---|---|---|
| 1. Discover | `domain_discover` | `arclint meta discover --terms <csv> --claims <csv> --format json` | `terms[]`, `claims[]`, optional `context`, `level` (1..4) | `revision`, `matches[]`, `homonyms[]`, scoped `concepts[]` (`tests`, `any_of`, `discuss`, typed neighbors), scoped `predicates[]`, `suggested_items[]` |
| 2. Evaluate | `domain_evaluate` | `arclint meta evaluate - --format json` | `expected_revision`, optional `intent` (`domain\|presentation\|technical`), `audience` (`owner\|team\|developer\|all`), `items[]`, optional `project`/`links` | `status` (`no_domain_change`, `needs_focus`, `unresolved`, `conflict`, `classification_disagreement`, `already_satisfied`, `deferred`, `needs_details`, `ready_to_define`), `items[]`, grouped `questions[]`, `impact` (`diff.created`, `diff.updated`, `diff.removed`, `affected_refs`, `errors`), copy-ready `define_request` |
| 3. Define | `domain_define` | `arclint meta define - --apply --format json` | Exact `define_request` from `domain_evaluate` (`expected_revision`, `digest`, `items[]`, optional `project`/`links`) | `status` (`applied`, `stale_revision`, `review_changed`, `not_recordable`, `validation_failed`), `applied`, new `revision`, `diff` |

### Evidence, Claims, and Error Recovery

- `claim` is a hypothesis to test; `evidence[].yes` and `evidence[].no` are asserted facts backed by exact quotes. Omit unsupported predicates rather than guessing, and omit `evidence` on `claim: "question"` items.
- Place sourced `evidence` blocks before `claim` on each item: `{source_kind, source, quote, yes[], no[], links[{kind, to}]}`. Put bare predicate names from `predicates` into `yes[]` or `no[]` (for example `"yes": ["identity"]`, never `"identity=yes"`).
- Separate evidence by provenance (`source_kind`):
  - `owner_answer`, `customer_quote`: business/problem-space facts stated directly by the owner or stakeholder.
  - `developer_decision`: pre-code solution-space design choices (`one_root`, `cluster`, `atomic_change`, `standalone`, `natural_owner`, `explicit_guarantee`, `operation_guarantee`, `model_boundary`, etc.).
  - `code`, `test`, `recording`: existing codebase files, tests, or recorded domain entries.
  - Never submit `assumption`, never relabel an owner answer as `developer_decision` or `code`, and never fabricate quotes, code, or tests.
- Set concept-specific recording fields whenever observed: `identity` (on `aggregate`/`entity`), `owner` (on `entity`/`invariant`/`assertion`), `on` (operation name on `assertion`), `raised_by` (raising concept on `domain_event`), `statement` and `verified_by` (on `invariant`/`assertion`), and `text` (on `question`).
- Use canonical DDD claims directly (`bounded_context`, `aggregate`, `aggregate_root`, `entity`, `value_object`, `invariant`, `assertion`, `specification`, `domain_event`, `domain_service`, `application_service`, `repository`, `factory`, `context_relation`, or concrete relation kinds; `relation` resolves to `context_relation`).
- Use `links` (`governs_boundary`, `exclusivity_for`, `root_candidate_of`, `homonym_splits`) for cross-candidate evidence inside blocks whose `source_kind` matches the transferred predicate's authority.
- For pure UI or infrastructure changes with no business-rule change, call `domain_evaluate` with `intent: "presentation"` or `intent: "technical"` to short-circuit cleanly with `required_changes: []`.
- Error and status recovery:
  - `EVIDENCE_SOURCE_MISMATCH`: fix provenance honestly by separating business quotes (`owner_answer`/`customer_quote`) from solution-space design choices (`developer_decision`) or existing `code`/`test` citations, or remove unsupported predicates and ask the right participant; never relabel a quote to bypass validation.
  - `stale_revision`: reload live `revision` with `domain_discover` and re-run `domain_evaluate`.
  - `review_changed`: re-run `domain_evaluate` on the updated items to obtain a fresh `define_request` and `digest`.
  - `needs_details`: fill missing recording fields listed under `impact.errors` (`definition`, `statement`, `identity`, `owner`, `on`) and re-run `domain_evaluate`.
  - `deferred`: business evidence is proven; supply genuine `developer_decision` or `code` evidence for remaining solution-space predicates (`cluster`, `atomic_change`, `one_root`), or report the unresolved technical choice honestly without asking the owner. Empty `questions` under `audience: "owner"` only means no `domain_expert` questions remain; inspect item verdicts and unresolved predicates (including `team` or `developer` predicates) rather than assuming business evidence is complete, and honor explicitly undecided answers with `claim: "question"`.

## Workflow

1. **Orient to the repository.**
   - Run `arclint context . --format json` to inspect active zones, architectural contracts, and the domain recording path. If `rules.arclint.yaml` is missing, offer `arclint init`.
   - Call `domain_discover` with candidate terms and tentative canonical claims. Capture `revision`, inspect existing `matches`, `open_questions`, and cross-context `homonyms`, and read the scoped `predicates` (`participant` and `space`).
   - Sequencing: when the prompt lacks enough sourced facts to form initial predicates, `domain_discover` alone is sufficient before asking the first round of plain-language owner questions. Call `domain_evaluate` first whenever the prompt or repo already supplies sourced quotes/code to test, conflicts to surface, or a pure `presentation`/`technical` short-circuit.

2. **Evaluate observed evidence and interview the owner in plain business language.**
   - Call `domain_evaluate` with `expected_revision`, `audience: "owner"`, and only directly observed evidence.
   - Paraphrase unresolved `domain_expert` / `problem_space` prompts from grouped `questions` into plain business English with zero DDD or engineering jargon. Throughout every owner-visible message (interviews, approval summaries, and final completion summaries), avoid DDD and engineering terminology ("aggregate", "entity", "value object", "invariant", "assertion", "domain event", "domain service", "repository", "bounded context", "single root", "atomic transaction", or lock/mutex internals) and never append a developer/technical section inside an owner-facing reply.
   - Ask any necessary business-behavior edge cases in the same concise numbered round. Never ask what the input already answers, and never ask a business owner to choose `developer` / `solution_space` decisions (external infrastructure or vendor integration choices, file/package layout, or internal method names).
   - Surface every `conflict` with both stakeholder quotes verbatim, and surface every `classification_disagreement` or cross-context homonym explicitly before deciding.
   - Re-evaluate after each owner reply by adding `source_kind: "owner_answer"` blocks quoting the exact words supporting those predicates (only predicates genuinely entailed by that quote). Keep developer design choices in separate `developer_decision` or `code` blocks. Record every distinct business rule explicitly as an `invariant` or `assertion` rather than folding it only into a concept definition, include an identity invariant when a new aggregate has no other confirmed rule yet, and record undecided business rules as `claim: "question"` (lowercase kebab-case `name` + `text`) rather than guessing.

3. **Separate owner business approval from technical classification and commit atomically.**
   - Once `domain_evaluate` returns `status: "ready_to_define"`, present a plain-English owner approval summary (business meanings, business rules, open questions, and what changes) free of DDD jargon; keep tactical classifications, `impact.diff` details, and developer choices strictly in code, tests, or separate developer-only channels.
   - Include planned verifying test targets in `verified_by` (`path/to/file_test.go:TestName`) on invariants and assertions when known, or run a clean second `domain_discover -> domain_evaluate -> domain_define` pass immediately after writing tests to attach `verified_by`.
   - After owner approval, call `domain_define` with the exact unmodified `define_request` (`expected_revision`, `digest`, `items`). Never hand-edit `domain.arclint.yaml`.
   - Leave non-domain concepts (`application_service`, `command`, `query`, `use_case`, unresolved `business_rule`) unrecorded. Keep definitions and statements concise, within word limits, free of adapter or vendor names, and free of em dashes.

4. **Implement test-first through owning zones.**
   - Run `arclint context <target-paths>` on every path you will create or edit.
   - Write failing tests covering every new invariant, assertion, value object, entity identity, and refusal edge case before implementing production code; confirm tests fail first (and `arclint check .` reports missing declarations or enforcement where applicable).
   - Implement one complete behavior path through the owning zones: enforce every aggregate invariant from the aggregate root (`Ensure<Key>` methods called on every constructor and mutator), keep domain logic isolated from infrastructure and UI, and keep application orchestration thin.

5. **Verify contracts and report honestly.**
   - Run `arclint check .` and confirm `0 active finding(s)` with complete contract coverage (`contracts:`), and run the full test suite (`go test -race ./...` or project equivalent).
   - Keep owner-facing completion reports in plain business language (what behaviors now work, what rules are checked by automated tests, and what business questions remain open); save technical diagnostics (recorded concept kinds, structural check disclaimers, and code-level gaps) for developer reports or code artifacts.
