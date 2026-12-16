package vocab

import (
	"slices"
	"strings"
	"testing"
)

func TestUbiquitousLanguageRevisionIgnoresLinesAndRecording(t *testing.T) {
	t.Parallel()
	base := UbiquitousLanguage{
		Project:         "library",
		Description:     "Catalog and loans.",
		DescriptionLine: 2,
		Contexts: []BoundedContext{{
			Name:       "lending",
			Definition: "Loans and returns.",
			Line:       4,
			Aggregates: []Aggregate{{
				Name:       "Loan",
				Definition: "Active checkout.",
				Identity:   "LoanID",
				Aliases:    []string{},
				Entities:   []Entity{},
				Invariants: []Invariant{{Key: "one-active", Statement: "One active loan per copy.", Line: 9, VerifiedBy: []string{}}},
				Line:       6,
			}},
		}},
	}
	shifted := UbiquitousLanguage{
		Project:         "library",
		Description:     "Catalog and loans.",
		DescriptionLine: 40,
		Contexts: []BoundedContext{{
			Name:       "lending",
			Definition: "Loans and returns.",
			Line:       44,
			Aggregates: []Aggregate{{
				Name:       "Loan",
				Definition: "Active checkout.",
				Identity:   "LoanID",
				Invariants: []Invariant{{Key: "one-active", Statement: "One active loan per copy.", Line: 99}},
				Line:       50,
			}},
		}},
	}
	r1 := base.Revision()
	r2 := shifted.Revision()
	if !strings.HasPrefix(r1, "sha256:") || len(r1) != len("sha256:")+64 {
		t.Fatalf("unexpected revision format: %q", r1)
	}
	if r1 != r2 {
		t.Fatalf("expected identical revisions across line shifts and nil/empty slices: %s != %s", r1, r2)
	}
	mutated := shifted
	mutated.Contexts = cloneContexts(shifted.Contexts)
	mutated.Contexts[0].Aggregates[0].Definition = "Updated checkout definition."
	if mutated.Revision() == r1 {
		t.Fatalf("expected revision to change after semantic edit")
	}
}

func TestUbiquitousLanguageSummaryDiff(t *testing.T) {
	t.Parallel()
	before := UbiquitousLanguage{
		Project:     "library",
		Description: "Catalog and loans.",
		Contexts: []BoundedContext{{
			Name:       "lending",
			Definition: "Loans and returns.",
			Aggregates: []Aggregate{{
				Name:       "Loan",
				Definition: "Active checkout.",
				Identity:   "LoanID",
			}},
			Events: []DomainEvent{{
				Name:       "LoanExpired",
				Definition: "Loan passed due date.",
			}},
		}},
	}
	after := UbiquitousLanguage{
		Project:     "library",
		Description: "Catalog and loans.",
		Contexts: []BoundedContext{{
			Name:       "lending",
			Definition: "Loans and returns.",
			Aggregates: []Aggregate{{
				Name:       "Loan",
				Definition: "Active checkout of a copy.",
				Identity:   "LoanID",
				Repository: "LoanRepository",
			}},
			ValueObjects: []ValueObject{{
				Name:       "CallNumber",
				Definition: "Shelf locator code.",
			}},
		}},
	}
	diff := before.SummaryDiff(after)
	if diff.Empty() {
		t.Fatalf("expected non-empty diff")
	}
	if !slices.Equal(diff.Created, []string{"value_object:lending/CallNumber"}) {
		t.Fatalf("Created = %v", diff.Created)
	}
	if !slices.Equal(diff.Updated, []string{"aggregate:lending/Loan"}) {
		t.Fatalf("Updated = %v", diff.Updated)
	}
	if !slices.Equal(diff.Removed, []string{"domain_event:lending/LoanExpired"}) {
		t.Fatalf("Removed = %v", diff.Removed)
	}
	if len(diff.Changes) != 2 {
		t.Fatalf("expected 2 field changes, got %+v", diff.Changes)
	}
	if !before.SummaryDiff(before).Empty() {
		t.Fatalf("expected identical languages to have empty diff")
	}
}
