# Owner Interview and Provenance Guide

## Contents

- [Round Format](#round-format)
- [Persisting questions.md](#persisting-questionsmd)
- [Evidence Provenance Rules](#evidence-provenance-rules)
- [Handling Rough or Informal Input](#handling-rough-or-informal-input)
- [Round Report](#round-report)

## Round Format

1. Look up codebase facts yourself before asking the owner. Never ask what `arclint context`, `domain_discover`, or existing tests already answer.
2. Ask one compact round at a time, covering only the current decision frontier.
3. Number every question (`1.`, `2.`, ...) and include a short recommended answer when one is clear.
4. Keep every owner-visible message in plain business language. Never mention DDD or engineering vocabulary (aggregate, entity, value object, invariant, assertion, domain event, domain service, repository, bounded context, single root, atomic transaction, mutex, lock).
5. Never ask the owner for `developer` / `solution_space` choices (storage layout, internal packages, method names, external libraries, or technical transaction boundaries).
6. Surface every conflict with verbatim stakeholder quotes and every cross-context homonym explicitly before asking the owner to choose.
7. Label any provisional inference `[INFERENCE]` whenever it affects ownership, public vocabulary, or what a passing check proves.

## Persisting questions.md

When running a spec under `.arclint/specs/`, save each question to `questions.md` the moment you ask it and record the owner's answer verbatim when it arrives:

```markdown
Base: <root-recording-commit>

## Q1 · answered
Can a vehicle be assigned to a trip while a safety hold is active?

Answer: No, an active safety hold blocks every trip assignment until cleared.
```

Allowed statuses: `open`, `answered`, `declined`. Keep undecided business choices as `claim: "question"` in the domain recording instead of guessing an entry.

## Evidence Provenance Rules

Separate business authority from developer design choices in every `domain_evaluate` call:

| `source_kind` | Allowed space | Use for |
|---|---|---|
| `owner_answer`, `customer_quote` | `problem_space` | Direct business rules, terminology, continuity, exclusivity, and user goals stated by the owner or stakeholder |
| `developer_decision` | `solution_space` | Architectural boundaries, single-root cluster choices, atomic transactions, standalone service placement, operation guarantees |
| `code`, `test`, `recording` | Existing artifacts | Facts already present in the repository or current domain recording (never treat code alone as business approval) |

Never submit `assumption`, never invent quotes, and never relabel provenance to work around `EVIDENCE_SOURCE_MISMATCH`. Place transfer `links` (`governs_boundary`, `exclusivity_for`, `root_candidate_of`, `homonym_splits`) inside evidence blocks whose `source_kind` owns the transferred predicate.

## Handling Rough or Informal Input

Keep the owner's exact words in `questions.md` and `evidence[].quote` as provenance when needed, and distill definitions and rule statements into clear, neutral, professional plain-English sentences before asking the owner to approve the exact recorded wording. State every rule directly as the rule itself in one plain sentence; never wrap it in meta-prose ("holds", "ensures that", "a promise X keeps").

## Round Report

End each round concisely with:

- Questions asked or resolved
- Answers saved
- Entries approved and recorded
- Current state (interviewing, draft, inprogress, or done)
