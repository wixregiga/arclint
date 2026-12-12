package rule

import "fmt"

// RulesetCheck enforces ruleset-wide invariants across assembled Rules.
type RulesetCheck struct{}

// ValidateRuleset checks that an assembled set of Rules satisfies ruleset-level
// invariants, including unique qualified RuleIDs.
func (c RulesetCheck) ValidateRuleset(rules []Rule) error {
	return c.AssertUniqueQualifiedID(rules)
}

// AssertUniqueQualifiedID enforces that no two Rules in the repository carry
// the same qualified RuleID.
func (RulesetCheck) AssertUniqueQualifiedID(rules []Rule) error {
	seen := make(map[string]bool, len(rules))
	for _, r := range rules {
		q := r.ID().Qualified()
		if seen[q] {
			return fmt.Errorf("ruleset: duplicate rule id %q", q)
		}
		seen[q] = true
	}
	return nil
}
