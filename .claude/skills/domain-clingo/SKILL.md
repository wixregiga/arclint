---
name: domain-clingo
description: Classify domain candidates and maintain a project's Ubiquitous Language using `arclint meta` or the `arclint agents mcp` server backed by the canonical DDD meta-model. Use when discovering, reviewing, or recording bounded contexts, aggregates, entities, value objects, invariants, assertions, specifications, domain events, domain services, or context map relations.
---

# Domain Clingo

Classify domain concepts strictly through the deterministic 3-verb workbench (`domain_discover`, `domain_evaluate`, `domain_define` via `arclint agents mcp`, or `arclint meta discover`, `arclint meta evaluate`, `arclint meta define` on the CLI). Never guess tactical kinds from prose, never read solver internals, and never hand-edit the domain file.

## Workflow

1. **Discover existing terms, revision, and canonical criteria.**
   - Call `domain_discover` (or `arclint meta discover --terms <csv> --claims <csv> --format json`) first.
   - Read the returned `revision`, exact/alias `matches`, cross-context `homonyms`, scoped `concepts` (`tests`, `discuss`, `incompatible`, `specializes`, `can_realize`, `can_contain`), and scoped `predicates`.
   - Use canonical DDD claims directly (`bounded_context`, `aggregate`, `aggregate_root`, `entity`, `value_object`, `invariant`, `assertion`, `specification`, `domain_event`, `domain_service`, `application_service`, `repository`, `factory`, `context_relation`, or concrete relation kinds; `relation` resolves to `context_relation`).

2. **Evaluate sourced claims without writing disk.**
   - Call `domain_evaluate` (or `arclint meta evaluate - --format json`) with `expected_revision` and `items`.
   - For pure UI or infrastructure changes, pass `intent: "presentation"` or `intent: "technical"` to short-circuit with zero solver calls and `required_changes: []`.
   - Place sourced `evidence` blocks (`source_kind`, `source`, `quote`, `yes`, `no`, `links`) before `claim`. Allowed `source_kind` values are `customer_quote`, `owner_answer`, `recording`, `code`, and `test`. Never pass `assumption` or fabricated quotes; leave unknown predicates omitted.
   - Use `links` (`governs_boundary`, `exclusivity_for`, `root_candidate_of`, `homonym_splits`) for cross-candidate evidence.

3. **Interview the owner and resolve disagreements cleanly.**
   - Use the rank-preserving grouped `questions` returned by `domain_evaluate` (filter with `audience: "owner"` when interviewing business owners). Never ask `developer` / `solution_space` questions to business owners (`Deferred` aggregate boundaries belong to developers).
   - Surface every `conflict` with both quotes and every `classification_disagreement` or cross-context homonym explicitly before deciding.
   - Record open decisions as `claim: "question"` (lowercase kebab-case `name` + `text`) rather than forcing unsupported entries.

4. **Commit atomically with revision and digest verification.**
   - When `domain_evaluate` returns `status: "ready_to_define"`, review `impact` (`diff.created`, `diff.updated`, `diff.removed`, `affected_refs`) and pass the exact `define_request` (`expected_revision`, `digest`, `items`, optional `project`/`links`) to `domain_define` (or `arclint meta define - --apply`).
   - Independent `Supported` evidence is required for every bounded context, aggregate, aggregate root, repository, factory, entity, value object, invariant, assertion, event, domain service, specification, and context relation. Non-domain concepts (`application_service`, `command`, `query`, `use_case`, unresolved `business_rule`) remain unrecorded.
   - Keep text within word limits, free of adapter or vendor names, and free of em dashes.

5. **Verify contracts.**
   - Run `arclint check .` and confirm `0 active finding(s)`. Inspect `contracts:` coverage and report any unchecked invariants or assertions explicitly.
