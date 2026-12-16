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
