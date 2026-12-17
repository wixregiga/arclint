package vocab

import (
	"slices"
	"testing"
)

func TestUbiquitousLanguageDiscoverExactAliasTokenHomonymsAndLevels(t *testing.T) {
	t.Parallel()
	lang := UbiquitousLanguage{
		Project: "library",
		Contexts: []BoundedContext{
			{
				Name:       "catalog",
				Definition: "Bibliographic records and copies.",
				ValueObjects: []ValueObject{{
					Name:       "Copy",
					Definition: "Physical shelf copy described by barcode.",
					Aliases:    []string{"BookCopy"},
				}},
			},
			{
				Name:       "lending",
				Definition: "Member loans and returns.",
				Aggregates: []Aggregate{{
					Name:       "Copy",
					Definition: "Tracked circulation copy checked out to a member.",
					Identity:   "CopyID",
					Repository: "CopyRepository",
					Invariants: []Invariant{{Key: "one-active-loan", Statement: "One copy has at most one active loan."}},
				}},
				Events:    []DomainEvent{{Name: "CopyReturned", Definition: "A borrowed copy returned.", RaisedBy: "Copy"}},
				Questions: []Question{{Key: "grace-period", Text: "Does a grace period apply to overdue copies?"}},
			},
		},
		Relations: []ContextRelation{{From: "catalog", To: "lending", Kind: RelationConformist, Description: "Lending adopts catalog."}},
	}

	res := lang.Discover(DiscoveryQuery{Terms: []string{"BookCopy"}, Level: 2})
	if len(res.Matches) == 0 || res.Matches[0].MatchKind != matchAlias || res.Matches[0].Name != "Copy" || res.Matches[0].Context != "catalog" {
		t.Fatalf("expected alias match catalog/Copy, got %+v", res.Matches)
	}
	if len(res.Homonyms) != 1 || res.Homonyms[0].Term != "copy" || !slices.Equal(res.Homonyms[0].Contexts, []string{"catalog", "lending"}) {
		t.Fatalf("expected cross-context homonym for copy, got %+v", res.Homonyms)
	}

	l1 := lang.Discover(DiscoveryQuery{Terms: []string{"Copy"}, Context: "lending", Level: 1})
	if len(l1.Matches) == 0 || l1.Matches[0].Definition != "" || len(l1.Matches[0].RelatedRefs) != 0 || len(l1.OpenQuestions) != 0 {
		t.Fatalf("level 1 should omit definitions, refs, and open questions: %+v", l1)
	}
	if len(l1.Homonyms) != 1 {
		t.Fatalf("level 1 with context filter must still alert cross-context homonym: %+v", l1.Homonyms)
	}

	l3 := lang.Discover(DiscoveryQuery{Terms: []string{"Copy"}, Context: "lending", Level: 3})
	if len(l3.Matches) == 0 || len(l3.Matches[0].RelatedRefs) == 0 || l3.Matches[0].Repository != "CopyRepository" {
		t.Fatalf("level 3 should include 1-hop related_refs and repository: %+v", l3.Matches)
	}
	if len(l3.OpenQuestions) != 1 || l3.OpenQuestions[0].Key != "grace-period" {
		t.Fatalf("expected matching open question, got %+v", l3.OpenQuestions)
	}

	l4 := lang.Discover(DiscoveryQuery{Context: "lending", Level: 4})
	if len(l4.Matches) < 4 {
		t.Fatalf("level 4 with empty terms should list context entries, got %+v", l4.Matches)
	}
}

func TestDiscoverIndexesAllRecordedBlockTypes(t *testing.T) {
	t.Parallel()
	lang := UbiquitousLanguage{
		Project: "library",
		Contexts: []BoundedContext{{
			Name:       "lending",
			Definition: "Loans and returns.",
			Aggregates: []Aggregate{{
				Name:       "Loan",
				Definition: "Active checkout.",
				Identity:   "LoanID",
				Entities:   []Entity{{Name: "LoanItem", Definition: "Loaned copy."}},
				Invariants: []Invariant{{Key: "one-active", Statement: "One active loan."}},
				Assertions: []Assertion{{Key: "check-return", On: "Return", Statement: "Marked returned."}},
			}},
			ValueObjects:   []ValueObject{{Name: "CallNumber", Definition: "Shelf code."}},
			Events:         []DomainEvent{{Name: "LoanReturned", Definition: "Copy returned."}},
			Services:       []DomainService{{Name: "FineCalculator", Definition: "Computes fines."}},
			Specifications: []Specification{{Name: "OverduePolicy", Definition: "Past due loans."}},
		}},
	}
	cases := map[string]string{
		"lending":        "bounded_context",
		"Loan":           "aggregate",
		"LoanItem":       "entity",
		"one-active":     "invariant",
		"check-return":   "assertion",
		"CallNumber":     "value_object",
		"LoanReturned":   "domain_event",
		"FineCalculator": "domain_service",
		"OverduePolicy":  "specification",
	}
	for term, wantConcept := range cases {
		res := lang.Discover(DiscoveryQuery{Terms: []string{term}, Level: 2})
		found := false
		for _, m := range res.Matches {
			if m.Name == term && m.Concept == wantConcept && m.MatchKind == matchExact {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("Discover(%q) missing exact match for concept %q: got %+v", term, wantConcept, res.Matches)
		}
	}
}

func TestScopeMatchesAndAliasCanonicalization(t *testing.T) {
	t.Parallel()
	matches := []DiscoveryMatch{
		{Concept: "invariant", Context: "lending", Owner: "Loan", Name: "non-empty", MatchKind: matchExact},
		{Concept: "repository", Context: "lending", Owner: "Loan", Name: "Repository", MatchKind: matchExact},
		{Concept: "factory", Context: "lending", Owner: "Loan", Name: "Factory", MatchKind: matchExact},
		{Concept: "value_object", Context: "lending", Name: "Copy", MatchKind: matchAlias},
	}
	if got := ScopeMatches(matches, "invariant", "lending", "Hold"); len(got) != 1 || got[0].Name != "Copy" {
		t.Fatalf("expected Hold owner to exclude Loan invariant, got %+v", got)
	}
	if got := ScopeMatches(matches, "repository", "lending", "Hold"); len(got) != 1 || got[0].Name != "Copy" {
		t.Fatalf("expected Hold owner to exclude Loan repository, got %+v", got)
	}
	if got := ScopeMatches(matches, "factory", "lending", "Hold"); len(got) != 1 || got[0].Name != "Copy" {
		t.Fatalf("expected Hold owner to exclude Loan factory, got %+v", got)
	}
	if got := ScopeMatches(matches, "invariant", "lending", "Loan"); len(got) != 4 {
		t.Fatalf("expected Loan owner to retain Loan matches, got %+v", got)
	}
	if got := CanonicalAliasName(matches, "value_object", "lending", ""); got != "Copy" {
		t.Fatalf("expected canonical alias Copy, got %q", got)
	}
}
