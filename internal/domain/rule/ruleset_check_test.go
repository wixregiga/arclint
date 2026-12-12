package rule_test

import (
	"testing"

	"github.com/wixregiga/arclint/internal/domain/rule"
)

func TestRulesetCheckRejectsDuplicateQualifiedID(t *testing.T) {
	first, err := rule.New(rule.Spec{
		ID:     "domain/no-panic",
		Type:   rule.TypeContent,
		Params: rule.ContentParams{Forbid: `panic\(`},
		Scope:  mustRepoScope(t),
	})
	if err != nil {
		t.Fatalf("first Rule: %v", err)
	}
	second, err := rule.New(rule.Spec{
		ID:     "application/no-panic",
		Type:   rule.TypeContent,
		Params: rule.ContentParams{Forbid: `panic\(`},
		Scope:  mustRepoScope(t),
	})
	if err != nil {
		t.Fatalf("second Rule: %v", err)
	}

	var check rule.RulesetCheck
	if err := check.ValidateRuleset([]rule.Rule{first, second}); err != nil {
		t.Fatalf("distinct RuleIDs rejected: %v", err)
	}
	if err := check.ValidateRuleset([]rule.Rule{first, first}); err == nil {
		t.Fatal("duplicate local RuleID accepted")
	}

	ref, err := rule.NewPatternReference("acme", "hex", "1.0.0")
	if err != nil {
		t.Fatalf("NewPatternReference: %v", err)
	}
	distributed, err := rule.New(rule.Spec{
		ID:         "acme/hex:domain/no-panic",
		Type:       rule.TypeContent,
		Params:     rule.ContentParams{Forbid: `panic\(`},
		Scope:      mustRepoScope(t),
		Provenance: &ref,
	})
	if err != nil {
		t.Fatalf("distributed Rule: %v", err)
	}
	if err := check.AssertUniqueQualifiedID([]rule.Rule{distributed, distributed}); err == nil {
		t.Fatal("duplicate qualified RuleID accepted")
	}
}
