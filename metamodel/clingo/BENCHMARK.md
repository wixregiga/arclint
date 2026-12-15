# Clingo (ASP) vs Excel DDD Classifier — 52-Candidate PM Benchmark

## Aggregate Totals (52 Candidates / 108 Candidate–Concept Assessments)

| Engine | Supported | Plausible | Deferred | Open | Contradicted | Conflict |
|---|---:|---:|---:|---:|---:|---:|
| Excel (`classification.xlsx`) | 44 | — | — | 45 | 19 | — |
| Clingo (`metamodel/clingo/`) | 41 | 4 | 5 | 35 | 23 | 0 |

- **Matrix!F70 false Command explanations remaining:** `0` (was 3 in Excel: `Y16`, `S11`, `S17`).
- **Total classification / reason deltas vs Excel:** `17` across 108 assessments.

## Spotlight Failure & Key Cases

| ID | Candidate | Excel Result | Clingo Result | Top Next Question (Respondent) |
|---|---|---|---|---|
| Y02 | Serialized machine | Entity **Open** · Value Object **Contradicted** | Entity **Plausible** · Value Object **Contradicted** | `obs_same_thing_after_edits` (pm, score 4.062) |
| Y03 | Cord specification and quantity | Entity **Contradicted** · Value Object **Supported** | Entity **Contradicted** · Value Object **Supported** | — (settled) |
| Y06 | No overlapping promises | Business Rule **Supported** · Invariant **Supported** | Business Rule **Supported** (Adopted) · Invariant **Supported** (specializes business_rule) | — (settled) |
| Y07 | Machine and reservations as one change boundary | Aggregate **Open** · Aggregate Root **Open** | Aggregate **Deferred** · Aggregate Root **Deferred** | `one_root` (architect, score 0.357) |
| Y08 | Inspection hold on dispatch | Business Rule **Supported** · Invariant **Supported** · Specification **Supported** | Business Rule **Supported** (Adopted) · Invariant **Supported** (specializes business_rule) · Specification **Supported** (realizes business_rule,invariant) | — (settled) |
| Y10 | Proposed block or manager override | Business Rule **Supported** · Invariant **Open** | Business Rule **Supported** (Proposed) · Invariant **Deferred** | `obs_owner_signed_off_policy` (pm, score 2.812) |
| Y13 | One shared meaning of Site across teams | Ubiquitous Language **Contradicted** | Ubiquitous Language **Contradicted** | — (settled) |
| Y15 | Invoice translation to NetSuite | Anticorruption Layer **Open** · Conformist **Contradicted** · Separate Ways **Contradicted** | Anticorruption Layer **Supported** (specializes context_relation) · Conformist **Contradicted** · Separate Ways **Contradicted** | — (settled) |
| Y16 | Morning Yard Board display | Use Case **Supported** · Command **Contradicted** · Query **Open** | Use Case **Contradicted** · Command **Contradicted** · Query **Plausible** | `obs_changes_business_records` (pm, score 4.062) |
| Y17 | Delivery reminder request | Domain Event **Contradicted** · Use Case **Supported** | Domain Event **Contradicted** · Use Case **Contradicted** | — (settled) |
| C05 | Receipt duplicates | Entity **Open** · Value Object **Open** | Entity **Open** · Value Object **Open** | `obs_interchangeable_by_specs` (pm, score 6.875) |
| C13 | Senior approval and fraud review | Business Rule **Supported** · Invariant **Supported** · Specification **Supported** | Business Rule **Supported** (Adopted) · Invariant **Supported** (specializes business_rule) · Specification **Supported** (realizes business_rule,invariant) | — (settled) |
| C14 | Approval and payment as one change boundary | Aggregate **Open** | Aggregate **Open** | `obs_same_step_vs_batch` (pm, score 4.062) |
| S04 | Under-18 shift restrictions | Business Rule **Supported** · Invariant **Supported** · Specification **Supported** | Business Rule **Supported** (Adopted) · Invariant **Supported** (specializes business_rule) · Specification **Supported** (realizes business_rule,invariant) | — (settled) |
| S05 | Overtime approval exception | Business Rule **Supported** · Invariant **Supported** · Specification **Supported** | Business Rule **Supported** (Adopted) · Invariant **Supported** (specializes business_rule) · Specification **Supported** (realizes business_rule,invariant) | — (settled) |
| S06 | Employee schedule as a change boundary | Aggregate **Open** · Aggregate Root **Open** | Aggregate **Deferred** · Aggregate Root **Deferred** | `one_root` (architect, score 0.357) |
| S11 | Preview the split | Use Case **Supported** · Command **Contradicted** · Query **Open** | Use Case **Contradicted** · Command **Contradicted** · Query **Plausible** | `obs_changes_business_records` (pm, score 4.062) |
| S17 | Reliability display | Use Case **Supported** · Command **Contradicted** · Query **Open** | Use Case **Contradicted** · Command **Contradicted** · Query **Plausible** | `obs_changes_business_records` (pm, score 4.062) |

## All 52 Candidates

| ID | Project | Candidate | Excel | Clingo | Next Question |
|---|---|---|---|---|---|
| Y01 | YardDesk | Heavy-equipment rental | Domain Supported | Domain **Supported** | — |
| Y02 | YardDesk | Serialized machine | Entity Open · Value Object Contradicted | Entity **Plausible** · Value Object **Contradicted** | `obs_same_thing_after_edits` (pm) |
| Y03 | YardDesk | Cord specification and quantity | Entity Contradicted · Value Object Supported | Entity **Contradicted** · Value Object **Supported** | — |
| Y04 | YardDesk | Reserve equipment for a date range | Use Case Supported · Command Open · Query Contradicted | Use Case **Supported** · Command **Open** · Query **Contradicted** | `returns_information` (developer) |
| Y05 | YardDesk | Reservation date range | Entity Open · Value Object Open | Entity **Open** · Value Object **Open** | `obs_interchangeable_by_specs` (pm) |
| Y06 | YardDesk | No overlapping promises | Business Rule Supported · Invariant Supported | Business Rule **Supported** (Adopted) · Invariant **Supported** (specializes business_rule) | — |
| Y07 | YardDesk | Machine and reservations as one change boundary | Aggregate Open · Aggregate Root Open | Aggregate **Deferred** · Aggregate Root **Deferred** | `one_root` (architect) |
| Y08 | YardDesk | Inspection hold on dispatch | Business Rule Supported · Invariant Supported · Specification Supported | Business Rule **Supported** (Adopted) · Invariant **Supported** (specializes business_rule) · Specification **Supported** (realizes business_rule,invariant) | — |
| Y09 | YardDesk | Commercial credit cap and tiered deposit | Business Rule Supported | Business Rule **Supported** (Adopted) | — |
| Y10 | YardDesk | Proposed block or manager override | Business Rule Supported · Invariant Open | Business Rule **Supported** (Proposed) · Invariant **Deferred** | `obs_owner_signed_off_policy` (pm) |
| Y11 | YardDesk | Dispatch meaning of Site | Context Supported · Bounded Context Open | Context **Supported** · Bounded Context **Open** | `model_boundary` (architect) |
| Y12 | YardDesk | Sales meaning of Site | Context Supported · Bounded Context Open | Context **Supported** · Bounded Context **Open** | `model_boundary` (architect) |
| Y13 | YardDesk | One shared meaning of Site across teams | Ubiquitous Language Contradicted | Ubiquitous Language **Contradicted** | — |
| Y14 | YardDesk | Record damage on return | Use Case Supported · Command Open · Query Contradicted | Use Case **Supported** · Command **Open** · Query **Contradicted** | `returns_information` (developer) |
| Y15 | YardDesk | Invoice translation to NetSuite | Anticorruption Layer Open · Conformist Contradicted · Separate Ways Contradicted | Anticorruption Layer **Supported** (specializes context_relation) · Conformist **Contradicted** · Separate Ways **Contradicted** | — |
| Y16 | YardDesk | Morning Yard Board display | Use Case Supported · Command Contradicted · Query Open | Use Case **Contradicted** · Command **Contradicted** · Query **Plausible** | `obs_changes_business_records` (pm) |
| Y17 | YardDesk | Delivery reminder request | Domain Event Contradicted · Use Case Supported | Domain Event **Contradicted** · Use Case **Contradicted** | — |
| C01 | ClaimBench | Post-purchase appliance warranty | Domain Supported | Domain **Supported** | — |
| C02 | ClaimBench | Claim submission | Use Case Supported · Command Open · Query Contradicted | Use Case **Supported** · Command **Open** · Query **Contradicted** | `returns_information` (developer) |
| C03 | ClaimBench | Claim as a tracked object | Entity Open · Value Object Open | Entity **Open** · Value Object **Open** | `obs_interchangeable_by_specs` (pm) |
| C04 | ClaimBench | Appliance | Entity Open · Value Object Open | Entity **Open** · Value Object **Open** | `obs_interchangeable_by_specs` (pm) |
| C05 | ClaimBench | Receipt duplicates | Entity Open · Value Object Open | Entity **Open** · Value Object **Open** | `obs_interchangeable_by_specs` (pm) |
| C06 | ClaimBench | Residential warranty exclusion | Business Rule Supported · Specification Supported | Business Rule **Supported** (Adopted) · Specification **Supported** (realizes business_rule) | — |
| C07 | ClaimBench | Complete coverage policy | Business Rule Supported · Specification Open | Business Rule **Supported** (Adopted) · Specification **Open** | `obs_eligibility_matching_rule` (pm) |
| C08 | ClaimBench | Operation deciding coverage | Domain Service Open · Application Service Contradicted | Domain Service **Open** · Application Service **Contradicted** | `natural_owner` (developer) |
| C09 | ClaimBench | Assign an eligible claim to a repair shop | Command Open · Query Contradicted · Application Service Open | Command **Open** · Query **Contradicted** · Application Service **Open** | `business_decision` (shared) |
| C10 | ClaimBench | Distributor catalog and engineering BOM | Anticorruption Layer Open · Conformist Open · Published Language Open | Anticorruption Layer **Open** · Conformist **Open** · Published Language **Open** | `obs_external_schema_translation` (pm) |
| C11 | ClaimBench | Payout below $250 | Business Rule Supported · Specification Supported | Business Rule **Supported** (Adopted) · Specification **Supported** (realizes business_rule) | — |
| C12 | ClaimBench | Regional approval tier | Business Rule Supported · Specification Supported | Business Rule **Supported** (Adopted) · Specification **Supported** (realizes business_rule) | — |
| C13 | ClaimBench | Senior approval and fraud review | Business Rule Supported · Invariant Supported · Specification Supported | Business Rule **Supported** (Adopted) · Invariant **Supported** (specializes business_rule) · Specification **Supported** (realizes business_rule,invariant) | — |
| C14 | ClaimBench | Approval and payment as one change boundary | Aggregate Open | Aggregate **Open** | `obs_same_step_vs_batch` (pm) |
| C15 | ClaimBench | Claim approved | Domain Event Supported | Domain Event **Supported** | — |
| C16 | ClaimBench | Claim rejected | Domain Event Supported | Domain Event **Supported** | — |
| C17 | ClaimBench | Claim paid | Domain Event Supported | Domain Event **Supported** | — |
| C18 | ClaimBench | Fan-out of downstream notifications | Application Service Open · Open Host Service Open | Application Service **Open** · Open Host Service **Open** | `business_decision` (shared) |
| S01 | ShiftHand | Employee shift swap | Use Case Supported | Use Case **Supported** | — |
| S02 | ShiftHand | Manager decision on a swap | Command Open · Query Contradicted | Command **Open** · Query **Contradicted** | `returns_information` (developer) |
| S03 | ShiftHand | No overlapping shifts | Business Rule Supported · Invariant Supported | Business Rule **Supported** (Adopted) · Invariant **Supported** (specializes business_rule) | — |
| S04 | ShiftHand | Under-18 shift restrictions | Business Rule Supported · Invariant Supported · Specification Supported | Business Rule **Supported** (Adopted) · Invariant **Supported** (specializes business_rule) · Specification **Supported** (realizes business_rule,invariant) | — |
| S05 | ShiftHand | Overtime approval exception | Business Rule Supported · Invariant Supported · Specification Supported | Business Rule **Supported** (Adopted) · Invariant **Supported** (specializes business_rule) · Specification **Supported** (realizes business_rule,invariant) | — |
| S06 | ShiftHand | Employee schedule as a change boundary | Aggregate Open · Aggregate Root Open | Aggregate **Deferred** · Aggregate Root **Deferred** | `one_root` (architect) |
| S07 | ShiftHand | Candidate shift as a tracked object | Entity Open · Value Object Open | Entity **Open** · Value Object **Open** | `obs_interchangeable_by_specs` (pm) |
| S08 | ShiftHand | Tip allocation policy | Business Rule Supported | Business Rule **Supported** (Adopted) | — |
| S09 | ShiftHand | Compute payouts for the pool | Domain Service Open · Application Service Contradicted | Domain Service **Open** · Application Service **Contradicted** | `natural_owner` (developer) |
| S10 | ShiftHand | Payout as a monetary value | Entity Open · Value Object Open | Entity **Open** · Value Object **Open** | `obs_interchangeable_by_specs` (pm) |
| S11 | ShiftHand | Preview the split | Use Case Supported · Command Contradicted · Query Open | Use Case **Contradicted** · Command **Contradicted** · Query **Plausible** | `obs_changes_business_records` (pm) |
| S12 | ShiftHand | Lock the night | Command Open · Query Contradicted | Command **Open** · Query **Contradicted** | `returns_information` (developer) |
| S13 | ShiftHand | Complete the evening checklist | Use Case Supported · Command Open · Query Contradicted | Use Case **Supported** · Command **Open** · Query **Contradicted** | `returns_information` (developer) |
| S14 | ShiftHand | Checklist completion rule | Invariant Open · Specification Open | Invariant **Open** · Specification **Open** | `obs_eligibility_matching_rule` (pm) |
| S15 | ShiftHand | Finalized payroll export to Gusto | Separate Ways Contradicted · Anticorruption Layer Open · Conformist Open | Separate Ways **Contradicted** · Anticorruption Layer **Open** · Conformist **Open** | `obs_external_schema_translation` (pm) |
| S16 | ShiftHand | Weekend shift opened | Domain Event Supported | Domain Event **Supported** | — |
| S17 | ShiftHand | Reliability display | Use Case Supported · Command Contradicted · Query Open | Use Case **Contradicted** · Command **Contradicted** · Query **Plausible** | `obs_changes_business_records` (pm) |
