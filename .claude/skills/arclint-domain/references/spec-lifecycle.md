# Spec Lifecycle and Fail-First Delivery

## Contents

- [Folder-as-State Layout](#folder-as-state-layout)
- [1. Draft: Start or Resume](#1-draft-start-or-resume)
- [2. Draft to Inprogress: Fail First](#2-draft-to-inprogress-fail-first)
- [3. Inprogress to Done: Pass](#3-inprogress-to-done-pass)

## Folder-as-State Layout

Specs live under `.arclint/specs/{draft,inprogress,done}/<name>/`. The folder's location is its state; keep no separate status file. Business rules live only in the domain recording; spec files point to domain keys instead of restating rules as authority.

| File | Holds |
|---|---|
| `domain.arclint.yaml` | Working copy of the root recording (`arclint domain` locates it), or a fresh recording when none exists |
| `rules.arclint.yaml` | Minimal `domain:
  file: domain.arclint.yaml` so `arclint domain define` and `remove` run in the spec folder touch only the copy |
| `questions.md` | `Base: <commit>` (root recording's last commit), every Q&A round, and the `## Handoff` table |
| `<name>.ears.md` | EARS requirement lines referencing domain keys (`Domain: <context> / <owner> / <kind> / <key>`) |
| `<name>.feature` | Gherkin scenarios tagged `@<context>_<owner>_<key>` |

## 1. Draft: Start or Resume

1. Check `.arclint/specs/*/<name>/`. If present, read `questions.md` and continue. Otherwise create `.arclint/specs/draft/<name>/` with the files above.
2. Run `arclint context . --format json`. If `rules.arclint.yaml` is missing, offer `arclint init` and stop if the owner declines.
3. For each candidate term or rule, evaluate sourced evidence through `domain_evaluate`, show the owner the exact plain-English wording, and record approved entries in the spec copy through `domain_define` / `arclint domain define`.
4. Link each recorded entry from `<name>.ears.md` and `<name>.feature` by domain key without restating the rule as independent authority.

## 2. Draft to Inprogress: Fail First

Allowed only when `questions.md` has zero `open` questions and the owner approves moving forward.

1. **Handoff table.** Add `## Handoff` to `questions.md` for each code-changing slice (especially non-domain decisions excluded from `domain.arclint.yaml`):

| Column | Captures |
|---|---|
| Owner & canonical home | Owning slice, delivery package, or true cross-context contract (never default to a root `shared/` folder) and its public entry point |
| Failure mode / nearest look-alike | Plausible mistake the next agent could ship (for example duplicating a parser or conflating empty with unobserved) |
| Control & unverified gap | Chosen control from the ladder, proving test or rule, and what stays in human review |

2. **Install approved structural rules first.** Apply any approved `rules.arclint.yaml` or `.arclint/extensions/` changes with passing and failing `.arclint/tests` fixtures and a green `arclint rules test`.
3. **Three-way domain promotion.** Compare base (`git show <Base>:<root domain file>`), the current root recording, and the spec copy. Stop on any conflict where both root and copy changed the same entry. Show every addition, update, and removal; after approval apply them to the root recording via `domain_define` and `domain_remove`, then re-read and verify.
4. **Write failing verifying tests.** Write failing tests for every promoted domain entry (attach `--verified-by <path>:<test>`) and every handoff control, covering the nearest look-alike and every caller of a shared entry point.
5. **Confirm red before code.** Run `arclint check . --format json --no-baseline` (using a lockfile if parallel runs share the repo). Verify exit 0 or 1 with no `not_evaluated`, expected findings for unimplemented entries/rules, and failing named tests.
6. Move the spec folder from `draft/` to `inprogress/` and report the red findings and failing tests.

## 3. Inprogress to Done: Pass

1. Implement one complete behavior path through the zones `arclint context` names.
2. Confirm `arclint check .` has zero findings for the spec, `arclint rules test` passes (when rules or extensions changed), and the full test suite passes including every named verifying test.
3. Move the spec folder from `inprogress/` to `done/` and report the passing check, passing tests, and any remaining open items separately.
