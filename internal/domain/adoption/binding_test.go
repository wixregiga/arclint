package adoption_test

import (
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/adoption"
	"github.com/wixregiga/arclint/internal/domain/rule"
)

func mustBinding(t *testing.T, name string, paths ...string) adoption.Binding {
	t.Helper()
	n, err := rule.NewZoneName(name)
	if err != nil {
		t.Fatalf("NewZoneName(%q): %v", name, err)
	}
	globs, err := rule.NewGlobs(paths)
	if err != nil {
		t.Fatalf("NewGlobs(%v): %v", paths, err)
	}
	b, err := adoption.NewBinding(n, globs)
	if err != nil {
		t.Fatalf("NewBinding(%q): %v", name, err)
	}
	return b
}

func mustPatternZone(t *testing.T, name, desc string, paths ...string) rule.PatternZone {
	t.Helper()
	n, err := rule.NewZoneName(name)
	if err != nil {
		t.Fatalf("NewZoneName(%q): %v", name, err)
	}
	globs, err := rule.NewGlobs(paths)
	if err != nil {
		t.Fatalf("NewGlobs(%v): %v", paths, err)
	}
	m, err := rule.NewPatternZone(n, desc, globs)
	if err != nil {
		t.Fatalf("NewPatternZone(%q): %v", name, err)
	}
	return m
}

func TestBindingValidation(t *testing.T) {
	b := mustBinding(t, "domain", "src/domain/**", "lib/domain/**")
	if b.Zone().String() != "domain" || len(b.Paths()) != 2 {
		t.Errorf("binding = %+v", b)
	}
	if _, err := adoption.NewBinding("domain", nil); err == nil {
		t.Errorf("a binding without paths must be rejected")
	}
	if _, err := adoption.NewBinding("domain", []rule.Glob{{}}); err == nil {
		t.Errorf("an unconstructed bound path must be rejected")
	}
	if _, err := adoption.NewBinding("Bad Name", b.Paths()); err == nil || !strings.Contains(err.Error(), "zone name") {
		t.Errorf("an invalid zone name must be rejected with zone name error; got %v", err)
	}
}

func TestBindPattern(t *testing.T) {
	scope, err := rule.ZoneScope([]rule.ZoneName{"domain"})
	if err != nil {
		t.Fatalf("ZoneScope: %v", err)
	}
	internal := rule.AllowList{}
	r, err := rule.New(rule.Spec{
		ID:     "arclint/ddd-flat:domain/stdlib-only",
		Type:   rule.TypeConsumes,
		Params: rule.ConsumesParams{Internal: &internal, External: rule.ImportForbid},
		Scope:  scope,
	})
	if err != nil {
		t.Fatalf("New Rule: %v", err)
	}
	p, err := rule.NewPattern(rule.PatternSpec{
		Namespace: "arclint",
		Name:      "ddd-flat",
		Version:   "1.0.0",
		Coverage:  []rule.Language{rule.LanguageGo},
		Zones: []rule.PatternZone{
			mustPatternZone(t, "domain", "The model.", "internal/domain/**"),
			mustPatternZone(t, "application", "Use cases."),
		},
		Rules: []rule.Rule{r},
	})
	if err != nil {
		t.Fatalf("NewPattern: %v", err)
	}
	bound, err := adoption.Bind(p, []adoption.Binding{
		mustBinding(t, "application", "internal/application/**"),
		mustBinding(t, "domain", "internal/domain/**", "pkg/model/**"),
	})
	if err != nil {
		t.Fatalf("Bind: %v", err)
	}
	if len(bound) != 2 || bound[0].Name().String() != "domain" || bound[1].Name().String() != "application" {
		t.Fatalf("Bind must follow the pattern's declared order; got %+v", bound)
	}
	if bound[0].Description() != "The model." || len(bound[0].Paths()) != 2 || !bound[0].Contains("pkg/model/x.go") {
		t.Errorf("bound domain = %+v", bound[0])
	}
	if _, err := adoption.Bind(rule.Pattern{}, nil); err == nil {
		t.Errorf("unconstructed pattern must be rejected")
	}
	if _, err := adoption.Bind(p, []adoption.Binding{mustBinding(t, "domain", "internal/domain/**")}); err == nil ||
		!strings.Contains(err.Error(), "unbound zones application") {
		t.Errorf("unbound zone: got %v", err)
	}
	if _, err := adoption.Bind(p, []adoption.Binding{
		mustBinding(t, "domain", "a/**"), mustBinding(t, "application", "b/**"), mustBinding(t, "shared", "c/**"),
	}); err == nil || !strings.Contains(err.Error(), "does not list: shared") {
		t.Errorf("unknown binding: got %v", err)
	}
	if _, err := adoption.Bind(p, []adoption.Binding{
		mustBinding(t, "domain", "a/**"), mustBinding(t, "domain", "b/**"), mustBinding(t, "application", "c/**"),
	}); err == nil || !strings.Contains(err.Error(), "bound twice") {
		t.Errorf("double binding: got %v", err)
	}
}
