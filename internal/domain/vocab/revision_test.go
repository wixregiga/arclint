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

func TestRevisionAndSummaryDiffCoverAllRecordedFields(t *testing.T) {
	t.Parallel()
	makeBase := func() UbiquitousLanguage {
		return UbiquitousLanguage{
			Project:     "library",
			Description: "Catalog and loans.",
			Contexts: []BoundedContext{{
				Name:       "lending",
				Definition: "Loans and returns.",
				Aggregates: []Aggregate{{
					Name:       "Loan",
					Definition: "Active checkout.",
					Identity:   "LoanID",
					Aliases:    []string{"Checkout"},
					Repository: "LoanRepository",
					Factory:    "LoanFactory",
					Entities:   []Entity{{Name: "LoanItem", Definition: "Loaned copy.", Identity: "CopyID", Aliases: []string{"Item"}}},
					Invariants: []Invariant{{Key: "one-active", Statement: "One active loan.", VerifiedBy: []string{"loan_test.go:TestOne"}}},
					Assertions: []Assertion{{Key: "check-return", On: "Return", Statement: "Marked returned.", VerifiedBy: []string{"loan_test.go:TestReturn"}}},
				}},
				ValueObjects:   []ValueObject{{Name: "CallNumber", Definition: "Shelf code.", Aliases: []string{"ShelfCode"}, Invariants: []Invariant{{Key: "non-empty", Statement: "Non-empty code.", VerifiedBy: []string{"vo_test.go:TestCode"}}}}},
				Events:         []DomainEvent{{Name: "LoanReturned", Definition: "Copy returned.", RaisedBy: "Loan"}},
				Services:       []DomainService{{Name: "FineCalculator", Definition: "Computes fines.", Assertions: []Assertion{{Key: "zero-on-time", On: "Calc", Statement: "Zero on time.", VerifiedBy: []string{"fine_test.go:TestZero"}}}}},
				Specifications: []Specification{{Name: "OverduePolicy", Definition: "Past due loans."}},
				Questions:      []Question{{Key: "grace-days", Text: "Three day grace period?"}},
			}},
			Relations: []ContextRelation{{From: "catalog", To: "lending", Kind: RelationConformist, Description: "Adopts catalog."}},
		}
	}
	base := makeBase()
	baseRev := base.Revision()
	muts := []struct {
		name string
		fn   func(*UbiquitousLanguage)
	}{
		{"project", func(l *UbiquitousLanguage) { l.Project = "archive" }},
		{"description", func(l *UbiquitousLanguage) { l.Description = "Updated description." }},
		{"context.definition", func(l *UbiquitousLanguage) { l.Contexts[0].Definition = "Updated." }},
		{"aggregate.definition", func(l *UbiquitousLanguage) { l.Contexts[0].Aggregates[0].Definition = "Updated." }},
		{"aggregate.identity", func(l *UbiquitousLanguage) { l.Contexts[0].Aggregates[0].Identity = "NewLoanID" }},
		{"aggregate.aliases", func(l *UbiquitousLanguage) { l.Contexts[0].Aggregates[0].Aliases = []string{"Borrow"} }},
		{"aggregate.repository", func(l *UbiquitousLanguage) { l.Contexts[0].Aggregates[0].Repository = "LoanStore" }},
		{"aggregate.factory", func(l *UbiquitousLanguage) { l.Contexts[0].Aggregates[0].Factory = "LoanBuilder" }},
		{"entity.definition", func(l *UbiquitousLanguage) { l.Contexts[0].Aggregates[0].Entities[0].Definition = "Updated." }},
		{"entity.identity", func(l *UbiquitousLanguage) { l.Contexts[0].Aggregates[0].Entities[0].Identity = "ItemID" }},
		{"entity.aliases", func(l *UbiquitousLanguage) { l.Contexts[0].Aggregates[0].Entities[0].Aliases = []string{"Line"} }},
		{"aggregate.invariant.statement", func(l *UbiquitousLanguage) { l.Contexts[0].Aggregates[0].Invariants[0].Statement = "Updated." }},
		{"aggregate.invariant.verified_by", func(l *UbiquitousLanguage) { l.Contexts[0].Aggregates[0].Invariants[0].VerifiedBy = []string{"loan_test.go:TestTwo"} }},
		{"aggregate.assertion.on", func(l *UbiquitousLanguage) { l.Contexts[0].Aggregates[0].Assertions[0].On = "Close" }},
		{"aggregate.assertion.statement", func(l *UbiquitousLanguage) { l.Contexts[0].Aggregates[0].Assertions[0].Statement = "Updated." }},
		{"aggregate.assertion.verified_by", func(l *UbiquitousLanguage) { l.Contexts[0].Aggregates[0].Assertions[0].VerifiedBy = []string{"loan_test.go:TestClose"} }},
		{"vo.definition", func(l *UbiquitousLanguage) { l.Contexts[0].ValueObjects[0].Definition = "Updated." }},
		{"vo.aliases", func(l *UbiquitousLanguage) { l.Contexts[0].ValueObjects[0].Aliases = []string{"Code"} }},
		{"vo.invariant.statement", func(l *UbiquitousLanguage) { l.Contexts[0].ValueObjects[0].Invariants[0].Statement = "Updated." }},
		{"event.definition", func(l *UbiquitousLanguage) { l.Contexts[0].Events[0].Definition = "Updated." }},
		{"event.raised_by", func(l *UbiquitousLanguage) { l.Contexts[0].Events[0].RaisedBy = "Catalog" }},
		{"service.definition", func(l *UbiquitousLanguage) { l.Contexts[0].Services[0].Definition = "Updated." }},
		{"service.assertion.on", func(l *UbiquitousLanguage) { l.Contexts[0].Services[0].Assertions[0].On = "Assess" }},
		{"spec.definition", func(l *UbiquitousLanguage) { l.Contexts[0].Specifications[0].Definition = "Updated." }},
		{"question.text", func(l *UbiquitousLanguage) { l.Contexts[0].Questions[0].Text = "Five days?" }},
		{"relation.kind", func(l *UbiquitousLanguage) { l.Relations[0].Kind = RelationAnticorruptionLayer }},
		{"relation.description", func(l *UbiquitousLanguage) { l.Relations[0].Description = "Translates." }},
	}
	for _, tc := range muts {
		t.Run(tc.name, func(t *testing.T) {
			next := makeBase()
			tc.fn(&next)
			if next.Revision() == baseRev {
				t.Errorf("%s: Revision() did not change", tc.name)
			}
			if base.SummaryDiff(next).Empty() {
				t.Errorf("%s: SummaryDiff() was empty", tc.name)
			}
		})
	}
}
