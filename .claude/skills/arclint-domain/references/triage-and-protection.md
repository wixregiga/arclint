# Bug Triage, Ownership, and Architectural Protection

## Contents

- [Bug and Refactor Triage](#bug-and-refactor-triage)
- [Behavior Ownership](#behavior-ownership)
- [Control Ladder and Structural Protection](#control-ladder-and-structural-protection)
- [Workflow Hooks](#workflow-hooks)

## Bug and Refactor Triage

Before calling existing behavior a bug:

1. Inspect the relevant tests and the recorded domain (`arclint domain show <name>` or `domain_discover`).
2. Classify the finding explicitly as one of:
   - **Existing guarantee**: pinned by recorded domain rules and passing tests; keep intact unless the owner changes policy.
   - **Confirmed defect**: code violates an approved recorded rule or owner intent; add a failing test reproducing the defect (and record the missing invariant or assertion first if unrecorded) before fixing.
   - **Proposed policy change**: current behavior matches existing tests, so changing it requires plain-English owner approval and domain-recording updates first.
3. Remember: tests pin current behavior; they never override the owner as business-rule authority.

## Behavior Ownership

- Apply `application-service-holds-no-rule`: if removing orchestration would also remove a business decision, move that decision into the owning aggregate, value object, or domain service.
- Keep contributor duties and host adapter mechanics separate from domain decisions; decisions delivered to a host must not live unowned inside adapters.
- Record a `domain_service` only when no aggregate, entity, or value object naturally owns the business decision, and pair it with at least one recorded `assertion` (`on` naming the operation that enforces it).
- Record a `use_case` when naming an application-level user goal (`started_by`, `decided_by`, `changes`, `reads`). Keep commands, queries, and raw application-service plumbing unrecorded.

## Control Ladder and Structural Protection

Choose the smallest control that holds:

`API/code shape -> behavioral test -> built-in ArcLint rule -> universal custom extension -> human review`

ArcLint checks observable structure, not runtime behavior. Do not let a green structural check imply behavioral coverage.

1. Inspect `rules.arclint.yaml` and `.arclint/extensions/` (including `arclint.d.ts`) before proposing new rules.
2. When a slice needs a zone, layer, or dependency boundary, propose the `rules.arclint.yaml` edit with its rationale and apply it only after owner approval.
3. When a slice introduces or touches a repeatable architectural boundary that built-ins cannot express (for example shared observability, determinism, layering, or port discipline), check existing extensions or propose a **universal** extension (run `arclint sdk init` first if needed). Never write app-specific file or method wiring. State its scope, required fact classes verified against `arclint.d.ts`, unavailable-facts behavior, and handling of pre-existing hits (fix now or baseline).
4. Land every approved rule or extension **before implementation**, backed by passing and failing fixtures under `.arclint/tests` and a green `arclint rules test`.
5. Never weaken rules, baselines, or exclusions to silence a finding. If a rule refuses what a change genuinely needs, report the finding and propose the zone or rule change to the owner.

## Workflow Hooks

Install workflow hooks only when the user asks for them (`arclint agents hooks install`, verify with `arclint agents hooks status`). Hooks advise once when observed edits skip context inspection, domain recording, or `arclint check .`; they never block tool calls. A request to review or change a domain does not itself request hook installation.
