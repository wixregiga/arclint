package vocab

import (
	"fmt"
	"strconv"
	"strings"
)

func SkillOpenAIYAML() string {
	return `interface:
  display_name: "ArcLint Domain"
  short_description: "Interview the owner, classify domain concepts through ArcLint's workbench, and drive test-first domain implementation."
  default_prompt: "Use $arclint-domain to clarify requirements, evaluate and record domain rules through ArcLint's workbench, and drive the change test-first."
policy:
  allow_implicit_invocation: true
`
}

func SkillInterviewMarkdown() string {
	return `# Owner Interview and Provenance Guide

## Contents

- [Round Format](#round-format)
- [Persisting questions.md](#persisting-questionsmd)
- [Evidence Provenance Rules](#evidence-provenance-rules)
- [Handling Rough or Informal Input](#handling-rough-or-informal-input)
- [Round Report](#round-report)

## Round Format

1. Look up codebase facts yourself before asking the owner. Never ask what ` + "`arclint context`" + `, ` + "`domain_discover`" + `, or existing tests already answer.
2. Ask one compact round at a time, covering only the current decision frontier.
3. Number every question (` + "`1.`" + `, ` + "`2.`" + `, ...) and include a short recommended answer when one is clear.
4. Keep every owner-visible message in plain business language. Never mention DDD or engineering vocabulary (aggregate, entity, value object, invariant, assertion, domain event, domain service, repository, bounded context, single root, atomic transaction, mutex, lock).
5. Never ask the owner for ` + "`developer`" + ` / ` + "`solution_space`" + ` choices (storage layout, internal packages, method names, external libraries, or technical transaction boundaries).
6. Surface every conflict with verbatim stakeholder quotes and every cross-context homonym explicitly before asking the owner to choose.
7. Label any provisional inference ` + "`[INFERENCE]`" + ` whenever it affects ownership, public vocabulary, or what a passing check proves.

## Persisting questions.md

When running a spec under ` + "`.arclint/specs/`" + `, save each question to ` + "`questions.md`" + ` the moment you ask it and record the owner's answer verbatim when it arrives:

` + "```markdown" + `
Base: <root-recording-commit>

## Q1 · answered
Can a vehicle be assigned to a trip while a safety hold is active?

Answer: No, an active safety hold blocks every trip assignment until cleared.
` + "```" + `

Allowed statuses: ` + "`open`" + `, ` + "`answered`" + `, ` + "`declined`" + `. Keep undecided business choices as ` + "`claim: \"question\"`" + ` in the domain recording instead of guessing an entry.

## Evidence Provenance Rules

Separate business authority from developer design choices in every ` + "`domain_evaluate`" + ` call:

| ` + "`source_kind`" + ` | Allowed space | Use for |
|---|---|---|
| ` + "`owner_answer`" + `, ` + "`customer_quote`" + ` | ` + "`problem_space`" + ` | Direct business rules, terminology, continuity, exclusivity, and user goals stated by the owner or stakeholder |
| ` + "`developer_decision`" + ` | ` + "`solution_space`" + ` | Architectural boundaries, single-root cluster choices, atomic transactions, standalone service placement, operation guarantees |
| ` + "`code`" + `, ` + "`test`" + `, ` + "`recording`" + ` | Existing artifacts | Facts already present in the repository or current domain recording (never treat code alone as business approval) |

Never submit ` + "`assumption`" + `, never invent quotes, and never relabel provenance to work around ` + "`EVIDENCE_SOURCE_MISMATCH`" + `. Place transfer ` + "`links`" + ` (` + "`governs_boundary`" + `, ` + "`exclusivity_for`" + `, ` + "`root_candidate_of`" + `, ` + "`homonym_splits`" + `) inside evidence blocks whose ` + "`source_kind`" + ` owns the transferred predicate.

## Handling Rough or Informal Input

Keep the owner's exact words in ` + "`questions.md`" + ` and ` + "`evidence[].quote`" + ` as provenance when needed, and distill definitions and rule statements into clear, neutral, professional plain-English sentences before asking the owner to approve the exact recorded wording. State every rule directly as the rule itself in one plain sentence; never wrap it in meta-prose ("holds", "ensures that", "a promise X keeps").

## Round Report

End each round concisely with:

- Questions asked or resolved
- Answers saved
- Entries approved and recorded
- Current state (interviewing, draft, inprogress, or done)
`
}

func SkillSpecLifecycleMarkdown() string {
	return `# Spec Lifecycle and Fail-First Delivery

## Contents

- [Folder-as-State Layout](#folder-as-state-layout)
- [1. Draft: Start or Resume](#1-draft-start-or-resume)
- [2. Draft to Inprogress: Fail First](#2-draft-to-inprogress-fail-first)
- [3. Inprogress to Done: Pass](#3-inprogress-to-done-pass)

## Folder-as-State Layout

Specs live under ` + "`.arclint/specs/{draft,inprogress,done}/<name>/`" + `. The folder's location is its state; keep no separate status file. Business rules live only in the domain recording; spec files point to domain keys instead of restating rules as authority.

| File | Holds |
|---|---|
| ` + "`domain.arclint.yaml`" + ` | Working copy of the root recording (` + "`arclint domain`" + ` locates it), or a fresh recording when none exists |
| ` + "`rules.arclint.yaml`" + ` | Minimal ` + "`domain:\n  file: domain.arclint.yaml`" + ` so ` + "`arclint domain define`" + ` and ` + "`remove`" + ` run in the spec folder touch only the copy |
| ` + "`questions.md`" + ` | ` + "`Base: <commit>`" + ` (root recording's last commit), every Q&A round, and the ` + "`## Handoff`" + ` table |
| ` + "`<name>.ears.md`" + ` | EARS requirement lines referencing domain keys (` + "`Domain: <context> / <owner> / <kind> / <key>`" + `) |
| ` + "`<name>.feature`" + ` | Gherkin scenarios tagged ` + "`@<context>_<owner>_<key>`" + ` |

## 1. Draft: Start or Resume

1. Check ` + "`.arclint/specs/*/<name>/`" + `. If present, read ` + "`questions.md`" + ` and continue. Otherwise create ` + "`.arclint/specs/draft/<name>/`" + ` with the files above.
2. Run ` + "`arclint context . --format json`" + `. If ` + "`rules.arclint.yaml`" + ` is missing, offer ` + "`arclint init`" + ` and stop if the owner declines.
3. For each candidate term or rule, evaluate sourced evidence through ` + "`domain_evaluate`" + `, show the owner the exact plain-English wording, and record approved entries in the spec copy through ` + "`domain_define`" + ` / ` + "`arclint domain define`" + `.
4. Link each recorded entry from ` + "`<name>.ears.md`" + ` and ` + "`<name>.feature`" + ` by domain key without restating the rule as independent authority.

## 2. Draft to Inprogress: Fail First

Allowed only when ` + "`questions.md`" + ` has zero ` + "`open`" + ` questions and the owner approves moving forward.

1. **Handoff table.** Add ` + "`## Handoff`" + ` to ` + "`questions.md`" + ` for each code-changing slice (especially non-domain decisions excluded from ` + "`domain.arclint.yaml`" + `):

| Column | Captures |
|---|---|
| Owner & canonical home | Owning slice, delivery package, or true cross-context contract (never default to a root ` + "`shared/`" + ` folder) and its public entry point |
| Failure mode / nearest look-alike | Plausible mistake the next agent could ship (for example duplicating a parser or conflating empty with unobserved) |
| Control & unverified gap | Chosen control from the ladder, proving test or rule, and what stays in human review |

2. **Install approved structural rules first.** Apply any approved ` + "`rules.arclint.yaml`" + ` or ` + "`.arclint/extensions/`" + ` changes with passing and failing ` + "`.arclint/tests`" + ` fixtures and a green ` + "`arclint rules test`" + `.
3. **Three-way domain promotion.** Compare base (` + "`git show <Base>:<root domain file>`" + `), the current root recording, and the spec copy. Stop on any conflict where both root and copy changed the same entry. Show every addition, update, and removal; after approval apply them to the root recording via ` + "`domain_define`" + ` and ` + "`domain_remove`" + `, then re-read and verify.
4. **Write failing verifying tests.** Write failing tests for every promoted domain entry (attach ` + "`--verified-by <path>:<test>`" + `) and every handoff control, covering the nearest look-alike and every caller of a shared entry point.
5. **Confirm red before code.** Run ` + "`arclint check . --format json --no-baseline`" + ` (using a lockfile if parallel runs share the repo). Verify exit 0 or 1 with no ` + "`not_evaluated`" + `, expected findings for unimplemented entries/rules, and failing named tests.
6. Move the spec folder from ` + "`draft/`" + ` to ` + "`inprogress/`" + ` and report the red findings and failing tests.

## 3. Inprogress to Done: Pass

1. Implement one complete behavior path through the zones ` + "`arclint context`" + ` names.
2. Confirm ` + "`arclint check .`" + ` has zero findings for the spec, ` + "`arclint rules test`" + ` passes (when rules or extensions changed), and the full test suite passes including every named verifying test.
3. Move the spec folder from ` + "`inprogress/`" + ` to ` + "`done/`" + ` and report the passing check, passing tests, and any remaining open items separately.
`
}

func SkillTriageMarkdown() string {
	return `# Bug Triage, Ownership, and Architectural Protection

## Contents

- [Bug and Refactor Triage](#bug-and-refactor-triage)
- [Behavior Ownership](#behavior-ownership)
- [Control Ladder and Structural Protection](#control-ladder-and-structural-protection)
- [Workflow Hooks](#workflow-hooks)

## Bug and Refactor Triage

Before calling existing behavior a bug:

1. Inspect the relevant tests and the recorded domain (` + "`arclint domain show <name>`" + ` or ` + "`domain_discover`" + `).
2. Classify the finding explicitly as one of:
   - **Existing guarantee**: pinned by recorded domain rules and passing tests; keep intact unless the owner changes policy.
   - **Confirmed defect**: code violates an approved recorded rule or owner intent; add a failing test reproducing the defect (and record the missing invariant or assertion first if unrecorded) before fixing.
   - **Proposed policy change**: current behavior matches existing tests, so changing it requires plain-English owner approval and domain-recording updates first.
3. Remember: tests pin current behavior; they never override the owner as business-rule authority.

## Behavior Ownership

- Apply ` + "`application-service-holds-no-rule`" + `: if removing orchestration would also remove a business decision, move that decision into the owning aggregate, value object, or domain service.
- Keep contributor duties and host adapter mechanics separate from domain decisions; decisions delivered to a host must not live unowned inside adapters.
- Record a ` + "`domain_service`" + ` only when no aggregate, entity, or value object naturally owns the business decision, and pair it with at least one recorded ` + "`assertion`" + ` (` + "`on`" + ` naming the operation that enforces it).
- Record a ` + "`use_case`" + ` when naming an application-level user goal (` + "`started_by`" + `, ` + "`decided_by`" + `, ` + "`changes`" + `, ` + "`reads`" + `). Keep commands, queries, and raw application-service plumbing unrecorded.

## Control Ladder and Structural Protection

Choose the smallest control that holds:

` + "`API/code shape -> behavioral test -> built-in ArcLint rule -> universal custom extension -> human review`" + `

ArcLint checks observable structure, not runtime behavior. Do not let a green structural check imply behavioral coverage.

1. Inspect ` + "`rules.arclint.yaml`" + ` and ` + "`.arclint/extensions/`" + ` (including ` + "`arclint.d.ts`" + `) before proposing new rules.
2. When a slice needs a zone, layer, or dependency boundary, propose the ` + "`rules.arclint.yaml`" + ` edit with its rationale and apply it only after owner approval.
3. When a slice introduces or touches a repeatable architectural boundary that built-ins cannot express (for example shared observability, determinism, layering, or port discipline), check existing extensions or propose a **universal** extension (run ` + "`arclint sdk init`" + ` first if needed). Never write app-specific file or method wiring. State its scope, required fact classes verified against ` + "`arclint.d.ts`" + `, unavailable-facts behavior, and handling of pre-existing hits (fix now or baseline).
4. Land every approved rule or extension **before implementation**, backed by passing and failing fixtures under ` + "`.arclint/tests`" + ` and a green ` + "`arclint rules test`" + `.
5. Never weaken rules, baselines, or exclusions to silence a finding. If a rule refuses what a change genuinely needs, report the finding and propose the zone or rule change to the owner.

## Workflow Hooks

Install workflow hooks only when the user asks for them (` + "`arclint agents hooks install`" + `, verify with ` + "`arclint agents hooks status`" + `). Hooks advise once when observed edits skip context inspection, domain recording, or ` + "`arclint check .`" + `; they never block tool calls. A request to review or change a domain does not itself request hook installation.
`
}

func SkillProtocolReferenceMarkdown() string {
	model := DDD()
	defLimit, _ := WordLimitOf(TextDefinition)
	ctxLimit, _ := WordLimitOf(TextContextDefinition)
	stmtLimit, _ := WordLimitOf(TextStatement)
	descLimit, _ := WordLimitOf(TextProjectDescription)

	var b strings.Builder
	b.WriteString("# ArcLint Canonical Domain Protocol Reference\n\n")
	b.WriteString("Generated from ArcLint's canonical Clingo meta-model. Use `domain_discover` for live project terms and scoped predicates; load this file when checking word limits, recording fields, distillation rules, declined rules, or bibliography standing.\n\n")
	b.WriteString("## Contents\n\n")
	b.WriteString("- [Word Limits](#word-limits)\n")
	b.WriteString("- [Recording Shape](#recording-shape)\n")
	b.WriteString("- [Context Relation Kinds](#context-relation-kinds)\n")
	b.WriteString("- [Distillation Rules](#distillation-rules)\n")
	b.WriteString("- [Declined Rules](#declined-rules)\n")
	b.WriteString("- [Source Tiers and Bibliography](#source-tiers-and-bibliography)\n\n")

	b.WriteString("## Word Limits\n\n")
	b.WriteString("| Field | Max Words |\n|---|---|\n")
	fmt.Fprintf(&b, "| Entry definition (aggregate, entity, value object, event, service, specification, use case) | %d |\n", defLimit.Words())
	fmt.Fprintf(&b, "| Bounded context definition | %d |\n", ctxLimit.Words())
	fmt.Fprintf(&b, "| Invariant or assertion statement | %d |\n", stmtLimit.Words())
	fmt.Fprintf(&b, "| Project description | %d |\n\n", descLimit.Words())

	b.WriteString("## Recording Shape\n\n")
	b.WriteString("```yaml\n")
	b.WriteString("project: name and optional description\n")
	b.WriteString("contexts: named bounded contexts, each with a definition\n")
	b.WriteString("  aggregates: definition, identity, aliases?, repository?, factory?\n")
	b.WriteString("    entities: definition, identity?, aliases?\n")
	b.WriteString("    invariants: keyed statements enforced by the root, verified_by tests?\n")
	b.WriteString("    assertions: keyed guarantees with on naming the operation, statement, verified_by tests?\n")
	b.WriteString("  value_objects: definition, aliases?, keyed invariants with verified_by tests?\n")
	b.WriteString("  events: definition, raised_by aggregate?\n")
	b.WriteString("  services: definition, keyed assertions with on, statement, verified_by tests?\n")
	b.WriteString("  specifications: definition\n")
	b.WriteString("  usecases: definition, started_by?, decided_by?, changes?, reads?\n")
	b.WriteString("  questions: keyed unresolved decisions\n")
	b.WriteString("relations: from context, to context, kind, description?\n")
	b.WriteString("```\n\n")

	b.WriteString("## Context Relation Kinds\n\n")
	b.WriteString("| Kind | Meaning |\n|---|---|\n")
	for _, d := range RelationKindDocs() {
		fmt.Fprintf(&b, "| `%s` | %s |\n", d.Kind, escapeMDCell(d.Meaning))
	}
	b.WriteString("\n")

	b.WriteString("## Distillation Rules\n\n")
	b.WriteString("| ID | Rule | Example |\n|---|---|---|\n")
	for _, r := range DistillationRules() {
		fmt.Fprintf(&b, "| `%s` | %s | %s |\n", r.ID, escapeMDCell(r.Labelled()), escapeMDCell(r.Example))
	}
	b.WriteString("\n")

	b.WriteString("## Declined Rules\n\n")
	b.WriteString("Before proposing a rule about the model or checks, verify it is not listed below. New tier 1 or 2 literature or a new owner decision reopens an entry; a request alone does not.\n\n")
	b.WriteString("| ID | Declined Statement | Reason | Basis |\n|---|---|---|---|\n")
	for _, d := range model.Declined {
		fmt.Fprintf(&b, "| `%s` | %s | %s | %s |\n",
			d.ID, escapeMDCell(d.Statement), escapeMDCell(d.Reason), escapeMDCell(declinedRuleBasis(model, d)))
	}
	b.WriteString("\n")

	b.WriteString("## Source Tiers and Bibliography\n\n")
	b.WriteString("| Tier | Rule |\n|---|---|\n")
	for _, t := range Tiers() {
		fmt.Fprintf(&b, "| %d (%s) | %s |\n", int(t), t.Label(), escapeMDCell(t.Meaning()))
	}
	b.WriteString("\n")
	b.WriteString("| Key | Work | Tier | Standing |\n|---|---|---|---|\n")
	for _, w := range model.Works {
		title := w.Title
		if w.Year > 0 {
			title = fmt.Sprintf("%s (%d)", w.Title, w.Year)
		}
		if len(w.Authors) > 0 {
			title = strings.Join(w.Authors, ", ") + ", " + title
		}
		fmt.Fprintf(&b, "| `%s` | %s | %d | %s |\n", w.Key, escapeMDCell(title), int(w.Tier), string(w.Verification))
	}
	return b.String()
}

func escapeMDCell(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "|", "\\|"), "\n", " ")
}

func declinedRuleBasis(m MetaModel, d DeclinedRule) string {
	if d.Decision != "" {
		return "Owner decision: " + d.Decision
	}
	if len(d.Sources) == 0 {
		return ""
	}
	parts := make([]string, 0, len(d.Sources))
	for _, c := range d.Sources {
		entry := c.Work
		if w, ok := m.Work(c.Work); ok {
			entry += " (tier " + strconv.Itoa(int(w.Tier)) + ", " + string(w.Verification) + ")"
		}
		if c.Page != "" {
			entry += " p. " + c.Page
		}
		if c.Section != "" {
			entry += " " + c.Section
		}
		parts = append(parts, entry)
	}
	return strings.Join(parts, "; ")
}
