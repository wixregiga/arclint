package rule

import "fmt"

// RulesetCheck enforces ruleset-wide invariants across assembled Rules and Zones.
type RulesetCheck struct{}

// ValidateRuleset checks that an assembled set of Rules satisfies ruleset-level
// invariants, including unique qualified RuleIDs.
func (c RulesetCheck) ValidateRuleset(rules []Rule) error {
	return c.AssertUniqueQualifiedID(rules)
}

// ValidateConfigured checks every Zone and Rule together: ZoneNames are unique,
// each Rule satisfies its own invariants, qualified RuleIDs are unique, and
// every referenced Zone is declared.
func (c RulesetCheck) ValidateConfigured(rules []Rule, zones []Zone) error {
	if err := c.AssertUniqueZoneNames(zones); err != nil {
		return err
	}
	for _, r := range rules {
		if err := r.Validate(); err != nil {
			return err
		}
	}
	if err := c.ValidateRuleset(rules); err != nil {
		return err
	}
	return c.AssertReferencedZonesDeclared(rules, zones)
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

// AssertUniqueZoneNames enforces that every Zone is constructed and no two
// Zones carry the same ZoneName.
func (RulesetCheck) AssertUniqueZoneNames(zones []Zone) error {
	seen := make(map[ZoneName]bool, len(zones))
	for _, z := range zones {
		if z.Name() == "" {
			return fmt.Errorf("ruleset: unconstructed zone")
		}
		if seen[z.Name()] {
			return fmt.Errorf("ruleset: duplicate zone %q", z.Name())
		}
		seen[z.Name()] = true
	}
	return nil
}

// AssertReferencedZonesDeclared enforces that every Zone a Rule selects or names
// in its Constraint exists among the declared Zones.
func (RulesetCheck) AssertReferencedZonesDeclared(rules []Rule, zones []Zone) error {
	declared := make(map[ZoneName]bool, len(zones))
	for _, z := range zones {
		declared[z.Name()] = true
	}
	for _, r := range rules {
		for _, m := range r.ReferencedZones() {
			if !declared[m] {
				return fmt.Errorf("ruleset: rule %s references undeclared zone %q", r.ID(), m)
			}
		}
	}
	return nil
}
