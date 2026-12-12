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

func TestRulesetCheckRejectsDuplicateZoneNames(t *testing.T) {
	domainZone, err := rule.NewZone("domain", "Core domain.", []rule.Glob{mustGlob(t, "internal/domain/**")})
	if err != nil {
		t.Fatalf("NewZone domain: %v", err)
	}
	appZone, err := rule.NewZone("application", "Use cases.", []rule.Glob{mustGlob(t, "internal/application/**")})
	if err != nil {
		t.Fatalf("NewZone application: %v", err)
	}

	var check rule.RulesetCheck
	if err := check.AssertUniqueZoneNames([]rule.Zone{domainZone, appZone}); err != nil {
		t.Fatalf("distinct zones rejected: %v", err)
	}
	if err := check.ValidateConfigured(nil, []rule.Zone{domainZone, appZone}); err != nil {
		t.Fatalf("ValidateConfigured distinct zones rejected: %v", err)
	}
	if err := check.AssertUniqueZoneNames([]rule.Zone{domainZone, domainZone}); err == nil {
		t.Fatal("duplicate ZoneName accepted by AssertUniqueZoneNames")
	}
	if err := check.ValidateConfigured(nil, []rule.Zone{domainZone, domainZone}); err == nil {
		t.Fatal("duplicate ZoneName accepted by ValidateConfigured")
	}
	if err := check.AssertUniqueZoneNames([]rule.Zone{{}}); err == nil {
		t.Fatal("zero-value Zone accepted")
	}
}

func TestRulesetCheckRejectsUndeclaredReferencedZones(t *testing.T) {
	domainZone, err := rule.NewZone("domain", "Core domain.", []rule.Glob{mustGlob(t, "internal/domain/**")})
	if err != nil {
		t.Fatalf("NewZone domain: %v", err)
	}
	appZone, err := rule.NewZone("application", "Use cases.", []rule.Glob{mustGlob(t, "internal/application/**")})
	if err != nil {
		t.Fatalf("NewZone application: %v", err)
	}

	allowDomain, err := rule.NewAllowList("domain")
	if err != nil {
		t.Fatalf("NewAllowList: %v", err)
	}
	scopedRule, err := rule.New(rule.Spec{
		ID:     "application/imports",
		Type:   rule.TypeConsumes,
		Params: rule.ConsumesParams{Internal: &allowDomain},
		Scope:  mustZoneScope(t, "application"),
	})
	if err != nil {
		t.Fatalf("scopedRule: %v", err)
	}
	layersRule, err := rule.New(rule.Spec{
		ID:     "layers/arch",
		Type:   rule.TypeLayers,
		Params: rule.LayersParams{Layers: []rule.ZoneName{"application", "missing"}},
		Scope:  mustRepoScope(t),
	})
	if err != nil {
		t.Fatalf("layersRule: %v", err)
	}

	var check rule.RulesetCheck
	zones := []rule.Zone{domainZone, appZone}
	if err := check.AssertReferencedZonesDeclared([]rule.Rule{scopedRule}, zones); err != nil {
		t.Fatalf("declared zones rejected: %v", err)
	}
	if err := check.ValidateConfigured([]rule.Rule{scopedRule}, zones); err != nil {
		t.Fatalf("ValidateConfigured rejected valid configuration: %v", err)
	}
	if err := check.AssertReferencedZonesDeclared([]rule.Rule{scopedRule}, []rule.Zone{appZone}); err == nil {
		t.Fatal("undeclared allow-list zone accepted by AssertReferencedZonesDeclared")
	}
	if err := check.ValidateConfigured([]rule.Rule{scopedRule}, []rule.Zone{domainZone}); err == nil {
		t.Fatal("undeclared scope zone accepted by ValidateConfigured")
	}
	if err := check.ValidateConfigured([]rule.Rule{layersRule}, zones); err == nil {
		t.Fatal("undeclared layers zone accepted by ValidateConfigured")
	}
	if err := check.ValidateConfigured([]rule.Rule{{}}, zones); err == nil {
		t.Fatal("zero-value Rule accepted by ValidateConfigured")
	}
}

func TestParseUnknownImportPolicy(t *testing.T) {
	cases := []struct {
		raw  string
		want rule.UnknownImportPolicy
	}{
		{"", rule.UnknownImportsWarn},
		{"error", rule.UnknownImportsError},
		{"warn", rule.UnknownImportsWarn},
		{"ignore", rule.UnknownImportsIgnore},
	}
	for _, tc := range cases {
		got, err := rule.ParseUnknownImportPolicy(tc.raw)
		if err != nil {
			t.Fatalf("ParseUnknownImportPolicy(%q): unexpected error: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Errorf("ParseUnknownImportPolicy(%q) = %q, want %q", tc.raw, got, tc.want)
		}
	}
	for _, bad := range []string{"WARN", "fail", "strict", " warn "} {
		if _, err := rule.ParseUnknownImportPolicy(bad); err == nil {
			t.Errorf("ParseUnknownImportPolicy(%q): expected error, got nil", bad)
		}
	}
}
