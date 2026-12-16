---
name: domain-clingo
description: Classify domain candidates and maintain a project's Ubiquitous Language using `arclint meta` backed by the canonical DDD meta-model. Use when discovering, reviewing, or recording bounded contexts, aggregates, entities, value objects, invariants, assertions, specifications, domain events, domain services, or context map relations.
---

# Domain Clingo

Classify domain concepts strictly through `arclint meta` as a black box. Never guess tactical kinds from prose, never read solver internals, and never hand-edit the domain file.

## Workflow

1. **Orient once per session.**
   - Run `arclint context . --format json` to inspect active zones, rules, and the domain file path.
   - Run `arclint meta schema` once to load the executable `classify` and `define` YAML examples, required fields, canonical link kinds, `arclint_kind` map, and canonical predicates.
   - If a domain recording already exists, run `arclint meta intake --classify` to inspect recorded entries and open questions. Remember `intake` reconstructs recording structure only; it never carries forward prior factual testimony, so keep your evidence across rounds.

2. **Encode only directly observed evidence.**
   - Follow the exact YAML shape published by `arclint meta schema` (`items`, `links`). Use unique context-qualified `id` values (e.g. `lending/Loan`) plus explicit `name` whenever terms collide across bounded contexts.
   - Pipe YAML or JSON to `arclint meta classify - --format md` (or `--stream` for repeated interactive rounds).
   - Put only directly observed quotes into `facts` and soft hints into `cues`. Never invent evidence to force a verdict; leave unknown predicates omitted.
   - Link related candidates with `governs_boundary` (cross-object invariants only, never single-field checks), `exclusivity_for`, `root_candidate_of`, and `homonym_splits`.

3. **Interview the owner cleanly.**
   - Ask the owner ONLY `domain_expert` / `problem_space` questions ranked by `arclint meta`, one crisp round at a time. Never ask `developer` / `solution_space` questions to the owner (`Deferred` boundary design belongs to developers).
   - Surface every `Conflict` with both quotes and resolve it explicitly before classifying.
   - Keep unresolved decisions as `question` entries (lowercase kebab-case `name` + `text`; no tactical classification required) rather than forcing unsupported entries.

4. **Record only `Supported` entries through `arclint meta define`.**
   - Provide independent evidence for every bounded context, aggregate boundary, aggregate root, repository, factory, entity, value object, invariant, assertion (`owner` + `on`), event, domain service, specification, and context relation (`relations[].facts`). A standalone `aggregate_root` cannot create an unverified aggregate, and `repository`/`factory` require their own `Supported` items.
   - Preview with `arclint meta define - --dry-run`, then commit atomically with `arclint meta define - --apply`. Never hand-edit `domain.arclint.yaml` or `domain.arclint.cml`.
   - Leave unsupported items and non-domain items (`application_service`, `use_case`, `command`, `query`, unresolved `business_rule`) unrecorded. Keep text concise, within word limits, free of adapter or vendor names, and free of em dashes.

5. **Verify findings and contract coverage.**
   - Run `arclint check .` and confirm `0 active finding(s)`. Inspect the `contracts:` coverage output and report any unchecked or unsupported invariants and assertions explicitly.
   - Re-run `arclint meta intake --classify` to confirm the recorded language and open questions match the verified model.
