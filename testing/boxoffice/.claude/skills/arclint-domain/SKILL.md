---
name: arclint-domain
description: Drive domain discovery, plain-English owner interviews, spec lifecycle, canonical DDD classification, Ubiquitous Language recording or removal, architectural protection, and test-first domain implementation with ArcLint's deterministic domain workbench (MCP tools domain_discover, domain_evaluate, domain_define, domain_remove or arclint domain CLI). Use when adding features, fixing bugs, refactoring, clarifying implicit requirements, or maintaining a project's domain model.
---

# ArcLint Domain

Interview the owner in plain English, classify domain concepts through ArcLint's deterministic workbench, record approved Ubiquitous Language entries, and drive every change test-first with ArcLint and named tests failing before code and passing after. Treat the classification engine as a black box: never guess tactical DDD kinds from prose, never read solver internals, and never hand-edit `domain.arclint.yaml` or `domain.arclint.cml`.

## Hard Gates

- Never hand-edit `domain.arclint.yaml` or `domain.arclint.cml`; write only through `domain_define` / `domain_remove` or `arclint domain define` / `remove`.
- Never guess tactical DDD kinds or read solver internals; evaluate sourced evidence through the workbench.
- Never use DDD or engineering jargon with the owner; never ask the owner for developer or solution-space choices.
- Never record an unapproved rule, and never write business rules as authority in READMEs, plans, comments, or spec prose; point to the domain key.
- Fail first before implementing: land approved rules, extensions, domain entries, and failing verifying tests first.

## Workbench (MCP First, CLI Fallback)

| Step | MCP Tool | CLI Equivalent | Key Inputs | Key Outputs |
|---|---|---|---|---|
| 1. Discover | `domain_discover` | `arclint domain discover --terms <csv> --claims <csv> --format json` | `terms[]`, `claims[]`, optional `context`, `level` (1..4) | `revision`, `matches[]`, `homonyms[]`, scoped `concepts[]`, scoped `predicates[]`, `suggested_items[]` |
| 2. Evaluate | `domain_evaluate` | `arclint domain evaluate - --format json` | `expected_revision`, optional `intent`, `audience`, `items[]`, `project`, `links` | `status`, `items[]`, grouped `questions[]`, `impact` (`diff`, `affected_refs`, `errors`), copy-ready `define_request` |
| 3. Define | `domain_define` | `arclint domain define - --apply --format json` | Exact `define_request` (`expected_revision`, `digest`, `items[]`, optional `project`/`links`) | `status`, `applied`, new `revision`, `diff` |
| 4. Remove | `domain_remove` | `arclint domain remove <concept> <name>` | `expected_revision`, `concept`, target (`context`/`owner`/`name` or `from`/`to`) | `status`, `removed`, new `revision`, `diff` |

## Phase Routing

Load only the reference file needed for your current phase:

| When you need to... | Load |
|---|---|
| Clarify requirements, run plain-English owner interview rounds, or persist `questions.md` | [references/interview.md](references/interview.md) |
| Run spec-driven delivery (`.arclint/specs/{draft,inprogress,done}/<name>/`), EARS, `.feature`, 3-way promotion, or fail-first handoff | [references/spec-lifecycle.md](references/spec-lifecycle.md) |
| Triage bugs or refactors, decide ownership, or add `rules.arclint.yaml` / `.arclint/extensions/` protection | [references/triage-and-protection.md](references/triage-and-protection.md) |
| Check canonical recording fields, word limits, distillation rules, declined rules, or bibliography tiers | [references/protocol.md](references/protocol.md) |
| Build MCP JSON or `arclint domain` CLI payloads (including `use_case`, deferred boundaries, removals, or short-circuits) | [references/examples.md](references/examples.md) |

## Protocol

1. **Orient and discover first.** Run `arclint context . --format json` (and `arclint context <paths>` before opening target files) to see owning zones, contracts, and the recording path. Call `domain_discover` with candidate `terms` and tentative canonical `claims` (`bounded_context`, `aggregate`, `aggregate_root`, `entity`, `value_object`, `invariant`, `assertion`, `specification`, `domain_event`, `domain_service`, `application_service`, `repository`, `factory`, `context_relation`, `use_case`; `relation` resolves to `context_relation`, `usecase` resolves to `use_case`) to inspect live `revision`, existing `matches`, `open_questions`, cross-context `homonyms`, and scoped `predicates` (`participant` and `space`).
2. **Evidence before claim, separated by provenance.** `claim` is a hypothesis to test; `evidence[].yes` and `evidence[].no` carry bare predicate names backed by exact quotes. Allowed `source_kind` values: `customer_quote`, `owner_answer`, `developer_decision`, `recording`, `code`, `test`. Use `owner_answer` or `customer_quote` only for `problem_space` facts stated directly by the owner or stakeholder, `developer_decision` only for `solution_space` design choices, and `code`, `test`, or `recording` for existing repository artifacts. Never submit `assumption`, never fabricate quotes, and never relabel provenance to bypass `EVIDENCE_SOURCE_MISMATCH`. Omit `evidence` on `claim: "question"` items.
3. **Short-circuit non-domain work.** For pure UI or infrastructure changes with no business-rule change, call `domain_evaluate` with `intent: "presentation"` or `intent: "technical"` (allowed intents: `domain`, `presentation`, `technical`) to obtain `status: "no_domain_change"` and `required_changes: []` without running classification solves.
4. **Plain-English owner interviews with zero jargon.** Call `domain_evaluate` with `expected_revision` and `audience: "owner"` (allowed audiences: `all`, `owner`, `team`, `developer`). Paraphrase unresolved `domain_expert` / `problem_space` prompts into concise numbered plain-English business questions with a recommended answer. Keep every owner-visible message completely free of DDD and engineering jargon (no aggregate, entity, value object, invariant, assertion, domain event, domain service, repository, bounded context, single root, atomic transaction, or lock/mutex terms) and never ask the owner for `developer` / `solution_space` decisions.
5. **Litmus discipline and honest recovery.** Re-test inherited labels against evidence, keep carried values as attributes unless independently justified, never treat existing code alone as business approval, and never read structural rules backwards as classification evidence. Recover honestly from workbench statuses: `stale_revision` reloads `domain_discover`; `review_changed` re-runs `domain_evaluate`; `needs_details` fills missing recording fields (`definition`, `statement`, `identity`, `owner`, `on`); `deferred` supplies genuine `developer_decision` or `code` evidence for remaining solution-space predicates without asking the owner; undecided business questions become `claim: "question"`.
6. **Invariant gate, use cases, and declined rules.** Record every distinct business rule explicitly as an `invariant` (every valid observable state), `assertion` (operation guarantee with `on`), or `specification` (when experts pass the predicate around as a thing); never fold rules into prose definitions or comments. Record `use_case` with `started_by`, `decided_by`, `changes`, and `reads` when naming a user goal; keep commands, queries, and application services unrecorded. Check `references/protocol.md` declined rules before proposing model checks, and keep business rules only in the domain recording.
7. **Atomic commit, removal, and wording limits.** After plain-English owner approval of exact meanings and rules, call `domain_define` with the unmodified `define_request` from `domain_evaluate`, and use `domain_remove` with `expected_revision` to delete obsolete entries. Keep definitions and statements as plain neutral sentences free of adapter/vendor names and em dashes, using exact code spellings (`TermCase`, `RuleID`). A definition holds at most 40 words (60 for a bounded context, 100 for the project description), and a statement holds at most 40; `arclint domain define` and `domain_define` refuse longer text and `arclint check` reports it.
8. **Fail-first implementation and honest verification.** Write failing verifying tests covering every new invariant, assertion, entity identity, value object, use case, and refusal edge case before production code, attach `verified_by` (`path/to/file_test.go:TestName`), and confirm `arclint check .` and the named tests fail before implementing. Enforce invariants from the aggregate root on every constructor and mutator, keep domain logic isolated from infrastructure and UI, run `arclint check .` (`0 active finding(s)`) and the full test suite, and report verified behavior and remaining open gaps separately.

## Economy

Prefer connected `arclint` MCP tools (`domain_discover`, `domain_evaluate`, `domain_define`, `domain_remove`) over shell calls; use `arclint domain` CLI only when no MCP server is connected. If an MCP tool returns an error or refusal, fix the input and retry through MCP instead of silently switching to CLI. Do not launch `arclint agents mcp` from a shell inside a session; configure it in the host (`command: arclint`, `args: ["agents", "mcp"]`). Never ask what the codebase or input already answers.
