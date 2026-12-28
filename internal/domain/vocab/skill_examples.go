package vocab

import "strings"

const invariantUseCaseLoadedRepos = "usecase/loaded-aggregates-have-repositories"

func skillExampleCanonicalText() (repoDef, useCaseOwnAggregates, useCaseLoadedRepos string) {
	model := DDD()
	if b, ok := model.Block("repository"); ok {
		repoDef = b.Definition.Text
	}
	if b, ok := model.Block(string(ConceptUseCase)); ok {
		for _, inv := range b.Invariants {
			switch inv.ID {
			case invariantUseCaseOwnAggregates:
				useCaseOwnAggregates = inv.Statement
			case invariantUseCaseLoadedRepos:
				useCaseLoadedRepos = inv.Statement
			}
		}
	}
	return repoDef, useCaseOwnAggregates, useCaseLoadedRepos
}

func SkillExamplesMarkdown() string {
	repoDef, useCaseRule, useCaseLoadedRepos := skillExampleCanonicalText()
	useCaseRuleStem := strings.TrimSuffix(useCaseRule, ".")
	useCaseLoadedReposStem := strings.TrimSuffix(useCaseLoadedRepos, ".")

	return `# ArcLint Domain Executable Reference Examples

Use these shapes directly with the connected ` + "`arclint`" + ` MCP tools (` + "`domain_discover`" + `, ` + "`domain_evaluate`" + `, ` + "`domain_define`" + `, ` + "`domain_remove`" + `) or the equivalent ` + "`arclint domain`" + ` CLI commands.

## 1. Discover Existing Model and Scoped Predicates

MCP ` + "`domain_discover`" + `:

` + "```json" + `
{
  "terms": ["Loan", "CallNumber"],
  "claims": ["entity", "invariant", "use_case"],
  "context": "lending",
  "level": 3
}
` + "```" + `

CLI equivalent:

` + "```sh" + `
arclint domain discover --terms Loan,CallNumber --claims entity,invariant,use_case --context lending --level 3 --format json
` + "```" + `

## 2. Evaluate Sourced Claims and Preview Impact

Prerequisite: the target bounded context (` + "`lending`" + `) already exists in the domain recording (or is included as a ` + "`bounded_context`" + ` item in the same batch), and ` + "`expected_revision`" + ` comes from ` + "`domain_discover`" + `.

MCP ` + "`domain_evaluate`" + ` (or pipe the same JSON into ` + "`arclint domain evaluate - --format json`" + `):

` + "```json" + `
{
  "expected_revision": "sha256:<revision-from-discover>",
  "audience": "owner",
  "items": [
    {
      "id": "lending/Loan",
      "context": "lending",
      "name": "Loan",
      "evidence": [
        {
          "source_kind": "owner_answer",
          "source": "Operations Owner",
          "quote": "A loan tracks its checked-out copies together and conflicting checkouts must be blocked immediately.",
          "yes": ["invariant_boundary", "immediate_exclusivity_required"]
        },
        {
          "source_kind": "developer_decision",
          "source": "Domain design",
          "quote": "Loan is the sole root enforcing checkout consistency in one transaction.",
          "yes": ["cluster", "atomic_change", "one_root"]
        }
      ],
      "claim": "aggregate",
      "definition": "Active checkout of one or more copies to a member.",
      "identity": "LoanID"
    },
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
          "quote": "Computing overdue fines decides the fee from loan duration and member tier rules.",
          "yes": ["business_decision"]
        },
        {
          "source_kind": "developer_decision",
          "source": "Domain design",
          "quote": "Standalone calculation spanning Loan and Member; neither object owns it and it does not orchestrate a use case.",
          "yes": ["standalone"],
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
          "quote": "On-time returns always incur zero fine.",
          "yes": ["expert_rule"]
        },
        {
          "source_kind": "developer_decision",
          "source": "Domain design",
          "quote": "CalculateFine states an explicit post-condition guarantee on the service operation.",
          "yes": ["explicit_guarantee", "operation_guarantee"]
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
      "id": "lending/CheckoutCopies",
      "context": "lending",
      "name": "CheckoutCopies",
      "evidence": [
        {
          "source_kind": "owner_answer",
          "source": "Operations Owner",
          "quote": "A member checks out copies through the checkout flow to borrow books.",
          "yes": ["user_goal"]
        }
      ],
      "claim": "use_case",
      "definition": "Check out one or more copies to a member.",
      "started_by": "member",
      "decided_by": "FineCalculator",
      "changes": ["Loan"]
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
` + "```" + `

On a ` + "`use_case`" + `, ` + "`changes`" + ` and ` + "`reads`" + ` follow ` + "`" + invariantUseCaseOwnAggregates + "`" + ` (` + useCaseRuleStem + `) and ` + "`" + invariantUseCaseLoadedRepos + "`" + ` (` + useCaseLoadedReposStem + `; see Section 6 for the ` + "`claim: \"repository\"`" + ` item).

When ` + "`status`" + ` is ` + "`\"ready_to_define\"`" + `, inspect ` + "`impact.diff`" + ` (` + "`created`" + `, ` + "`updated`" + `, ` + "`removed`" + `, ` + "`changes`" + `) and ` + "`impact.affected_refs`" + `, obtain owner approval, then pass ` + "`define_request`" + ` unmodified to ` + "`domain_define`" + ` (or ` + "`arclint domain define - --apply --format json`" + `).

## 3. Deferred Technical Boundary and Transfer Links

When business evidence proves immediate exclusivity but developer boundary/root choices remain open, ` + "`domain_evaluate`" + ` returns ` + "`status: \"deferred\"`" + ` without guessing:

` + "```json" + `
{
  "expected_revision": "sha256:<revision-from-discover>",
  "audience": "owner",
  "items": [
    {
      "id": "lending/one-active-loan",
      "context": "lending",
      "owner": "Loan",
      "name": "one-active-loan",
      "evidence": [
        {
          "source_kind": "owner_answer",
          "source": "Operations Owner",
          "quote": "Conflicting checkouts on one copy must be blocked immediately.",
          "yes": ["expert_rule", "observable", "immediate_exclusivity_required"],
          "links": [
            {"kind": "governs_boundary", "to": "lending/Loan"},
            {"kind": "exclusivity_for", "to": "lending/Loan"}
          ]
        }
      ],
      "claim": "invariant",
      "statement": "A copy has at most one active Loan at any time."
    },
    {
      "id": "lending/Loan",
      "context": "lending",
      "name": "Loan",
      "claim": "aggregate",
      "definition": "Active checkout of copies to a member.",
      "identity": "LoanID"
    }
  ]
}
` + "```" + `

## 4. Revision-Guarded Removal

MCP ` + "`domain_remove`" + `:

` + "```json" + `
{
  "expected_revision": "sha256:<revision-from-discover>",
  "concept": "question",
  "context": "lending",
  "name": "grace-period-days"
}
` + "```" + `

CLI equivalent:

` + "```sh" + `
arclint domain remove question grace-period-days --context lending
` + "```" + `

## 5. Pure Presentation or Technical Short-Circuit

` + "```json" + `
{
  "intent": "presentation"
}
` + "```" + `

Returns ` + "`status: \"no_domain_change\"`" + ` and ` + "`required_changes: []`" + ` without running classification solves.

## 6. Aggregate Repository and Use-Case Reads

### Aggregate Repository (When Direct Lookup or a Use Case Needs One)

` + repoDef + ` ` + useCaseLoadedReposStem + ` (` + "`" + invariantUseCaseLoadedRepos + "`" + `), while aggregates with no direct lookup need none. When an aggregate needs a repository, submit a separate ` + "`claim: \"repository\"`" + ` item naming ` + "`owner: \"<Aggregate>\"`" + ` (` + "`aggregate-property-requires-independent-support`" + `) instead of setting ` + "`repository`" + ` inline on the ` + "`aggregate`" + ` item:

` + "```json" + `
{
  "expected_revision": "sha256:<revision-from-discover>",
  "audience": "owner",
  "items": [
    {
      "id": "lending/LoanRepository",
      "context": "lending",
      "owner": "Loan",
      "name": "LoanRepository",
      "evidence": [
        {
          "source_kind": "developer_decision",
          "source": "Domain design",
          "quote": "Callers load and store Loan roots through a collection-like interface that hides storage details.",
          "yes": ["collection", "root_access", "storage_hidden"]
        }
      ],
      "claim": "repository"
    }
  ]
}
` + "```" + `

### Use-Case ` + "`reads`" + ` (Aggregates of the Same Context Only)

` + useCaseRuleStem + ` (` + "`" + invariantUseCaseOwnAggregates + "`" + `). Never list value objects, member entities, or aggregates from another context in ` + "`changes`" + ` or ` + "`reads`" + `:

` + "```json" + `
{
  "expected_revision": "sha256:<revision-from-discover>",
  "audience": "owner",
  "items": [
    {
      "id": "lending/AssessOverdueFine",
      "context": "lending",
      "name": "AssessOverdueFine",
      "evidence": [
        {
          "source_kind": "owner_answer",
          "source": "Operations Owner",
          "quote": "A librarian assesses the overdue fine on a member's active loans before waiving or collecting fees.",
          "yes": ["user_goal"]
        }
      ],
      "claim": "use_case",
      "definition": "Calculate overdue fines for a member's active loans.",
      "started_by": "librarian",
      "decided_by": "FineCalculator",
      "reads": ["Loan"]
    }
  ]
}
` + "```" + `
`
}
