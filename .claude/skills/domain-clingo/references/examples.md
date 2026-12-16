# Domain Clingo Executable Reference Examples

Use these shapes directly with the connected `arclint` MCP tools (`domain_discover`, `domain_evaluate`, `domain_define`) or the equivalent `arclint meta` CLI commands.

## 1. Discover Existing Model and Scoped Predicates

MCP `domain_discover`:

```json
{
  "terms": ["Loan", "CallNumber"],
  "claims": ["entity", "invariant"],
  "context": "lending",
  "level": 3
}
```

CLI equivalent:

```sh
arclint meta discover --terms Loan,CallNumber --claims entity,invariant --context lending --level 3 --format json
```

## 2. Evaluate Sourced Claims and Preview Impact

MCP `domain_evaluate` (or pipe the same JSON into `arclint meta evaluate - --format json`):

```json
{
  "expected_revision": "sha256:<revision-from-discover>",
  "audience": "owner",
  "items": [
    {
      "id": "lending/LoanItem",
      "context": "lending",
      "owner": "Loan",
      "name": "LoanItem",
      "evidence": [
        {
          "source_kind": "owner_answer",
          "source": "Operations Owner",
          "quote": "Each loaned copy is tracked individually by its barcode inside a loan.",
          "yes": ["identity", "continuity"]
        }
      ],
      "claim": "entity",
      "definition": "Tracked physical copy checked out under a Loan.",
      "identity": "CopyID"
    },
    {
      "id": "lending/one-active-loan",
      "context": "lending",
      "owner": "Loan",
      "name": "one-active-loan",
      "evidence": [
        {
          "source_kind": "owner_answer",
          "source": "Operations Owner",
          "quote": "A copy can never have two active loans in any valid state.",
          "yes": ["expert_rule", "observable"]
        }
      ],
      "claim": "invariant",
      "statement": "A copy has at most one active Loan at any time.",
      "verified_by": ["internal/domain/lending/loan_test.go:TestLoanRejectsDuplicateActiveCopy"]
    },
    {
      "id": "lending/FineCalculator",
      "context": "lending",
      "name": "FineCalculator",
      "evidence": [
        {
          "source_kind": "owner_answer",
          "source": "Operations Owner",
          "quote": "Computing overdue fines combines loan history and member tier rules; no single record owns it.",
          "yes": ["standalone", "business_decision"],
          "no": ["natural_owner", "use_case_flow"]
        }
      ],
      "claim": "domain_service",
      "definition": "Computes overdue fines from loan duration and member policy."
    },
    {
      "id": "lending/zero-fine-on-time",
      "context": "lending",
      "owner": "FineCalculator",
      "name": "zero-fine-on-time",
      "evidence": [
        {
          "source_kind": "owner_answer",
          "source": "Operations Owner",
          "quote": "CalculateFine guarantees on-time returns incur zero fine.",
          "yes": ["explicit_guarantee", "operation_guarantee"],
          "no": ["observable"]
        }
      ],
      "claim": "assertion",
      "on": "CalculateFine",
      "statement": "CalculateFine returns zero fine for returns on or before the due date.",
      "verified_by": ["internal/domain/lending/fine_test.go:TestCalculateFineOnTimeIsZero"]
    },
    {
      "id": "lending/LoanCheckedOut",
      "context": "lending",
      "name": "LoanCheckedOut",
      "evidence": [
        {
          "source_kind": "owner_answer",
          "source": "Operations Owner",
          "quote": "Notifications and analytics care that a Loan was checked out.",
          "yes": ["happened", "expert_interest"]
        }
      ],
      "claim": "domain_event",
      "definition": "A Loan was checked out to a member.",
      "raised_by": "Loan"
    },
    {
      "id": "lending/grace-period-days",
      "context": "lending",
      "name": "grace-period-days",
      "claim": "question",
      "text": "Does a three-day grace period apply before overdue fines accrue?"
    }
  ]
}
```

When `status` is `"ready_to_define"`, inspect `impact.diff` (`created`, `updated`, `removed`, `changes`) and `impact.affected_refs`, obtain owner approval, then pass `define_request` unmodified to `domain_define` (or `arclint meta define - --apply --format json`).

## 3. Pure Presentation or Technical Short-Circuit

```json
{
  "intent": "presentation"
}
```

Returns `status: "no_domain_change"` and `required_changes: []` without running classification solves.
