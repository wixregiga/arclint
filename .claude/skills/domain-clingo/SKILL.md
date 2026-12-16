---
name: domain-clingo
description: Classify domain candidates and maintain a project's Ubiquitous Language using `arclint meta` backed by the canonical DDD meta-model. Use when discovering, reviewing, or recording bounded contexts, aggregates, entities, value objects, invariants, assertions, specifications, domain events, domain services, or context map relations.
---

# Domain Clingo

Classify domain concepts strictly through `arclint meta` as a black box. Never guess tactical kinds from prose, never read solver internals, and never hand-edit the domain file.

## Workflow

1. **Orient once per session.**
   - Run `arclint context . --format json` to inspect active zones, rules, and the domain file path.
   - Run `arclint meta schema` once to load the exact input shape, 4 link kinds, `arclint_kind` map, and canonical predicates.
   - If a domain recording already exists, run `arclint meta intake --classify` to list existing entries and their open verification criteria without treating recorded labels as proof.

2. **Encode only directly observed evidence.**
   - Pipe YAML or JSON batches to `arclint meta classify - --format md` (or use `--stream` for repeated interactive rounds).
   - Put only directly observed quotes into `facts` (`true`, `false`, `[bool, "quote"]`, or `[[true, "source A"], [false, "source B"]]` for conflicting sources). Put soft hints into `cues`. Leave anything unknown omitted.
   - Connect related candidates with `links`:
     - `governs_boundary` for cross-object invariants (never single-field scalar checks)
     - `exclusivity_for` for immediate exclusivity rules
     - `root_candidate_of` for aggregate root candidates
     - `homonym_splits` when two distinct contexts assign conflicting meanings to one term

3. **Interview the owner cleanly.**
   - Ask the owner ONLY `domain_expert` / `problem_space` questions ranked by `arclint meta`.
   - Ask one crisp round at a time. Never ask `developer` / `solution_space` questions to the owner (`Deferred` boundary design belongs to developers).
   - Surface every `Conflict` with both conflicting quotes and resolve it explicitly before classifying.
   - If the owner leaves a rule or decision unsettled, record it under `question` instead of guessing.

4. **Record only `Supported` entries through `arclint meta define`.**
   - Preview first with `arclint meta define - --dry-run`, then commit atomically with `arclint meta define - --apply`.
   - Never hand-edit `domain.arclint.yaml` or `domain.arclint.cml`.
   - Never record `application_service`, `use_case`, `command`, `query`, unresolved `business_rule`, or any `Open`, `Plausible`, `Deferred`, `Conflict`, or `Contradicted` entry.
   - Keep definitions and statements plain, concise, within word limits, free of adapter or vendor names, and free of em dashes.

5. **Verify.**
   - Run `arclint check .` and confirm `0 active finding(s)`.
   - Re-run `arclint meta intake --classify` to confirm the recorded language matches the verified model.
