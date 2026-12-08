package rule_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func mustZoneScope(t *testing.T, names ...string) rule.Scope {
	t.Helper()
	zones := make([]rule.ZoneName, 0, len(names))
	for _, n := range names {
		m, err := rule.NewZoneName(n)
		if err != nil {
			t.Fatalf("NewZoneName(%q): %v", n, err)
		}
		zones = append(zones, m)
	}
	a, err := rule.ZoneScope(zones)
	if err != nil {
		t.Fatalf("ZoneScope(%v): %v", names, err)
	}
	return a
}

func mustRepoScope(t *testing.T) rule.Scope {
	t.Helper()
	a, err := rule.RepositoryScope()
	if err != nil {
		t.Fatalf("RepositoryScope: %v", err)
	}
	return a
}

func emptyAllowList(t *testing.T) *rule.AllowList {
	t.Helper()
	l, err := rule.NewAllowList()
	if err != nil {
		t.Fatalf("NewAllowList: %v", err)
	}
	return &l
}

func validConsumesSpec(t *testing.T) rule.Spec {
	t.Helper()
	return rule.Spec{
		ID:     "arclint/ddd-flat:domain/stdlib-only",
		Type:   rule.TypeConsumes,
		Params: rule.ConsumesParams{Internal: emptyAllowList(t), External: rule.ImportForbid},
		Scope:  mustZoneScope(t, "domain"),
	}
}

func TestInvalidRulesCannotBeConstructed(t *testing.T) {
	snake, err := rule.NewCaseSpec("snake_case")
	if err != nil {
		t.Fatalf("NewCaseSpec: %v", err)
	}
	cases := []struct {
		name string
		spec rule.Spec
	}{
		{"empty id", func() rule.Spec { s := validConsumesSpec(t); s.ID = ""; return s }()},
		{"unpublished type", func() rule.Spec { s := validConsumesSpec(t); s.Type = "correspondence"; return s }()},
		{"params mismatch", func() rule.Spec {
			s := validConsumesSpec(t)
			s.Params = rule.NamingParams{Case: snake}
			return s
		}()},
		{"invalid severity", func() rule.Spec { s := validConsumesSpec(t); s.Severity = "warn"; return s }()},
		{"provenance that does not qualify the id", func() rule.Spec {
			s := validConsumesSpec(t)
			ref, err := rule.ParsePatternReference("arclint/other@1.0.0")
			if err != nil {
				t.Fatalf("ParsePatternReference: %v", err)
			}
			s.Provenance = &ref
			return s
		}()},
		{"consumes without restriction", func() rule.Spec {
			s := validConsumesSpec(t)
			s.Params = rule.ConsumesParams{}
			return s
		}()},
		{"consumes without zone scope", func() rule.Spec {
			s := validConsumesSpec(t)
			s.Scope = mustRepoScope(t)
			return s
		}()},
		{"layers with one layer", rule.Spec{
			ID:     "t/p:one-layer",
			Type:   rule.TypeLayers,
			Params: rule.LayersParams{Layers: []rule.ZoneName{"a"}},
			Scope:  mustRepoScope(t),
		}},
		{"layers with zone scope", rule.Spec{
			ID:     "t/p:layers-scope",
			Type:   rule.TypeLayers,
			Params: rule.LayersParams{Layers: []rule.ZoneName{"a", "b"}},
			Scope:  mustZoneScope(t, "a"),
		}},
		{"structure without globs", rule.Spec{
			ID:     "t/p:structure-empty",
			Type:   rule.TypeStructure,
			Params: rule.StructureParams{},
			Scope:  mustZoneScope(t, "a"),
		}},
		{"naming without case", rule.Spec{
			ID:     "t/p:naming-empty",
			Type:   rule.TypeNaming,
			Params: rule.NamingParams{},
			Scope:  mustZoneScope(t, "a"),
		}},
		{"independence without folders", rule.Spec{
			ID:     "t/p:independence-empty",
			Type:   rule.TypeIndependence,
			Params: rule.IndependenceParams{},
			Scope:  mustRepoScope(t),
		}},
		{"independence with duplicate folders", rule.Spec{
			ID:     "t/p:independence-dup",
			Type:   rule.TypeIndependence,
			Params: rule.IndependenceParams{Folders: []rule.Glob{mustGlob(t, "internal/*"), mustGlob(t, "internal/*")}},
			Scope:  mustRepoScope(t),
		}},
		{"independence with zone scope", rule.Spec{
			ID:     "t/p:independence-scope",
			Type:   rule.TypeIndependence,
			Params: rule.IndependenceParams{Folders: []rule.Glob{mustGlob(t, "internal/*")}},
			Scope:  mustZoneScope(t, "a"),
		}},
	}
	for _, c := range cases {
		if _, err := rule.New(c.spec); err == nil {
			t.Errorf("%s: expected construction error", c.name)
		}
	}
}

func TestDerivedProposition(t *testing.T) {
	r, err := rule.New(validConsumesSpec(t))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	proposition := r.Proposition()
	for _, want := range []string{`Zone "domain"`, "no other declared Zone", "no external imports"} {
		if !strings.Contains(proposition, want) {
			t.Errorf("derived proposition %q lacks %q", proposition, want)
		}
	}
	if r.Severity() != rule.SeverityError {
		t.Errorf("default severity = %q, want error", r.Severity())
	}
	if !r.Enforcement().CanEvaluate() {
		t.Errorf("builtin consumes enforcement must be evaluable")
	}
}

func TestConfigurationPreservesIdentity(t *testing.T) {
	r, err := rule.New(validConsumesSpec(t))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	configured, err := r.WithSeverity(rule.SeverityWarning)
	if err != nil {
		t.Fatalf("WithSeverity: %v", err)
	}
	if !configured.ID().Equals(r.ID()) {
		t.Errorf("configuration changed identity")
	}
	if r.Severity() != rule.SeverityError {
		t.Errorf("original rule mutated: immutability broken")
	}

	glob, err := rule.NewGlob("internal/domain/legacy/**")
	if err != nil {
		t.Fatalf("NewGlob: %v", err)
	}
	exclusion, err := rule.NewExclusion([]rule.Glob{glob}, nil, "legacy code adopted as-is")
	if err != nil {
		t.Fatalf("NewExclusion: %v", err)
	}
	excluded, err := r.Exclude(exclusion)
	if err != nil {
		t.Fatal(err)
	}
	member := []rule.ZoneName{"domain"}
	if excluded.AppliesToFile("internal/domain/legacy/x.go", member) {
		t.Errorf("excluded subject still selected")
	}
	if !excluded.AppliesToFile("internal/domain/rule/root.go", member) {
		t.Errorf("exclusion removed an unselected subject")
	}
	if r.AppliesToFile("internal/domain/legacy/x.go", member) != true {
		t.Errorf("original rule mutated by Exclude")
	}

	suppression, err := rule.NewSuppression([]rule.Glob{glob}, "known debt")
	if err != nil {
		t.Fatalf("NewSuppression: %v", err)
	}
	suppressed := r.Suppress(suppression)
	if reason, ok := suppressed.SuppressionFor("internal/domain/legacy/x.go"); !ok || reason != "known debt" {
		t.Errorf("SuppressionFor = (%q, %v), want (known debt, true)", reason, ok)
	}

	disablement, err := rule.NewDisablement("rule retired for this repository")
	if err != nil {
		t.Fatalf("NewDisablement: %v", err)
	}
	disabled := r.Disable(disablement)
	if !disabled.Disabled() || r.Disabled() {
		t.Errorf("Disable must produce a disabled copy and leave the original enabled")
	}
}

func TestIDQualification(t *testing.T) {
	id, err := rule.NewID("arclint/ddd-flat:domain/stdlib-only")
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	if id.Namespace() != "arclint" || id.PatternName() != "ddd-flat" || id.Local() != "domain/stdlib-only" {
		t.Errorf("parsed id = %q/%q:%q", id.Namespace(), id.PatternName(), id.Local())
	}
	if id.Qualifier() != "arclint/ddd-flat" || id.Qualified() != "arclint/ddd-flat:domain/stdlib-only" {
		t.Errorf("Qualifier = %q, Qualified = %q", id.Qualifier(), id.Qualified())
	}
	ref, err := rule.ParsePatternReference("arclint/ddd-flat@1.0.0")
	if err != nil {
		t.Fatalf("ParsePatternReference: %v", err)
	}
	built, err := rule.QualifiedID(ref, "domain/stdlib-only")
	if err != nil || !built.Equals(id) {
		t.Errorf("QualifiedID = %s, %v; want %s", built, err, id)
	}
	// Two Patterns sharing a namespace distribute the same local
	// identity under distinct RuleIDs.
	sibling, err := rule.NewID("arclint/other:domain/stdlib-only")
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	if sibling.Equals(id) || sibling.Local() != id.Local() {
		t.Errorf("%s and %s must share a local identity and differ as RuleIDs", sibling, id)
	}
	local, err := rule.NewID("repo-rule")
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	if local.Qualifier() != "" || local.Qualified() != "repo-rule" {
		t.Errorf("local Qualifier = %q, Qualified = %q", local.Qualifier(), local.Qualified())
	}
	for _, bad := range []string{"", ":x", "a:", "a:b:c", "a:b", "a/b/c:d", "/b:x", "a/:x", "UPPER", "a b", ".start"} {
		if _, err := rule.NewID(bad); err == nil {
			t.Errorf("NewID(%q): expected error", bad)
		}
	}
}

func TestCaseSpec(t *testing.T) {
	spec, err := rule.NewCaseSpec("snake_case|regex:^v[0-9]+$")
	if err != nil {
		t.Fatalf("NewCaseSpec: %v", err)
	}
	for stem, want := range map[string]bool{
		"good_name": true,
		"v12":       true,
		"BadName":   false,
	} {
		if spec.Matches(stem) != want {
			t.Errorf("Matches(%q) = %v, want %v", stem, !want, want)
		}
	}
	for _, bad := range []string{"", "SCREAMING_CASE", "regex:("} {
		if _, err := rule.NewCaseSpec(bad); err == nil {
			t.Errorf("NewCaseSpec(%q): expected error", bad)
		}
	}
}

func mustPatternZone(t *testing.T, name, description string, paths ...string) rule.PatternZone {
	t.Helper()
	n, err := rule.NewZoneName(name)
	if err != nil {
		t.Fatalf("NewZoneName(%q): %v", name, err)
	}
	globs, err := rule.NewGlobs(paths)
	if err != nil {
		t.Fatalf("NewGlobs(%v): %v", paths, err)
	}
	m, err := rule.NewPatternZone(n, description, globs)
	if err != nil {
		t.Fatalf("NewPatternZone(%q): %v", name, err)
	}
	return m
}

func mustBinding(t *testing.T, name string, paths ...string) rule.Binding {
	t.Helper()
	n, err := rule.NewZoneName(name)
	if err != nil {
		t.Fatalf("NewZoneName(%q): %v", name, err)
	}
	globs, err := rule.NewGlobs(paths)
	if err != nil {
		t.Fatalf("NewGlobs(%v): %v", paths, err)
	}
	b, err := rule.NewBinding(n, globs)
	if err != nil {
		t.Fatalf("NewBinding(%q): %v", name, err)
	}
	return b
}

func validPatternSpec(t *testing.T) rule.PatternSpec {
	t.Helper()
	r, err := rule.New(validConsumesSpec(t))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return rule.PatternSpec{
		Namespace: "arclint",
		Name:      "ddd-flat",
		Version:   "1.0.0",
		Coverage:  []rule.Language{rule.LanguageGo},
		Zones:     []rule.PatternZone{mustPatternZone(t, "domain", "The model.", "internal/domain/**")},
		Rules:     []rule.Rule{r},
	}
}

func TestPatternReferenceParsing(t *testing.T) {
	ref, err := rule.ParsePatternReference(" arclint/ddd-flat@1.2.3-rc.1 ")
	if err != nil {
		t.Fatalf("ParsePatternReference: %v", err)
	}
	if ref.Namespace() != "arclint" || ref.Name() != "ddd-flat" || ref.Version() != "1.2.3-rc.1" ||
		ref.String() != "arclint/ddd-flat@1.2.3-rc.1" || ref.IsZero() {
		t.Errorf("reference = %+v", ref)
	}
	for _, bad := range []string{
		"", "ddd-flat", "ddd-flat@1.0.0", "arclint/ddd-flat", "arclint/ddd-flat@latest",
		"arclint/ddd-flat@1", "a/b/c@1.0.0", "Arclint/ddd-flat@1.0.0", "/ddd-flat@1.0.0",
	} {
		if _, err := rule.ParsePatternReference(bad); err == nil {
			t.Errorf("ParsePatternReference(%q): expected error", bad)
		}
	}
	if !(rule.PatternReference{}).IsZero() {
		t.Errorf("zero reference must report IsZero")
	}
}

func TestPatternZoneAndBinding(t *testing.T) {
	m := mustPatternZone(t, "domain", "  The model.  ", "internal/domain/**")
	if m.Name().String() != "domain" || m.Description() != "The model." {
		t.Errorf("zone = %+v", m)
	}
	if paths := m.SuggestedPaths(); len(paths) != 1 || paths[0].String() != "internal/domain/**" {
		t.Errorf("suggested paths = %v", paths)
	}
	paths := m.SuggestedPaths()
	paths[0] = rule.Glob{}
	if again := m.SuggestedPaths(); again[0].IsZero() {
		t.Errorf("SuggestedPaths must return a copy")
	}
	if _, err := rule.NewPatternZone("domain", "   ", nil); err == nil {
		t.Errorf("a pattern zone without a description must be rejected")
	}
	if _, err := rule.NewPatternZone("Bad Name", "desc", nil); err == nil {
		t.Errorf("an invalid zone name must be rejected")
	}
	if _, err := rule.NewPatternZone("domain", "desc", []rule.Glob{{}}); err == nil {
		t.Errorf("an unconstructed suggested path must be rejected")
	}
	b := mustBinding(t, "domain", "src/domain/**", "lib/domain/**")
	if b.Zone().String() != "domain" || len(b.Paths()) != 2 {
		t.Errorf("binding = %+v", b)
	}
	if _, err := rule.NewBinding("domain", nil); err == nil {
		t.Errorf("a binding without paths must be rejected")
	}
	if _, err := rule.NewBinding("domain", []rule.Glob{{}}); err == nil {
		t.Errorf("an unconstructed bound path must be rejected")
	}
}

func TestPatternStampsProvenance(t *testing.T) {
	spec := validPatternSpec(t)
	spec.Documentation = "  https://example.test/ddd-flat  "
	p, err := rule.NewPattern(spec)
	if err != nil {
		t.Fatalf("NewPattern: %v", err)
	}
	carried := p.Rules()[0]
	ref, ok := carried.Provenance()
	if !ok || ref.String() != "arclint/ddd-flat@1.0.0" {
		t.Errorf("provenance = %v %v", ref, ok)
	}
	if p.Documentation() != "https://example.test/ddd-flat" {
		t.Errorf("documentation = %q", p.Documentation())
	}
	if mods := p.Zones(); len(mods) != 1 || mods[0].Name().String() != "domain" {
		t.Errorf("zones = %+v", mods)
	}
	if cov := p.Coverage(); len(cov) != 1 || cov[0] != rule.LanguageGo {
		t.Errorf("coverage = %v", cov)
	}
}

func TestPatternRejectsMalformedSpecs(t *testing.T) {
	r, err := rule.New(validConsumesSpec(t))
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	foreign, err := rule.New(rule.Spec{
		ID:     "other/ddd-flat:domain/stdlib-only",
		Type:   rule.TypeConsumes,
		Params: rule.ConsumesParams{Internal: emptyAllowList(t), External: rule.ImportForbid},
		Scope:  mustZoneScope(t, "domain"),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	sibling, err := rule.New(rule.Spec{
		ID:     "arclint/other:domain/stdlib-only",
		Type:   rule.TypeConsumes,
		Params: rule.ConsumesParams{Internal: emptyAllowList(t), External: rule.ImportForbid},
		Scope:  mustZoneScope(t, "domain"),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	cases := map[string]func(*rule.PatternSpec){
		"duplicate rule ids":           func(s *rule.PatternSpec) { s.Rules = []rule.Rule{r, r} },
		"inexact version":              func(s *rule.PatternSpec) { s.Version = "latest" },
		"no rules":                     func(s *rule.PatternSpec) { s.Rules = nil },
		"unconstructed rule":           func(s *rule.PatternSpec) { s.Rules = []rule.Rule{{}} },
		"rule outside the namespace":   func(s *rule.PatternSpec) { s.Rules = []rule.Rule{foreign} },
		"rule of a sibling pattern":    func(s *rule.PatternSpec) { s.Rules = []rule.Rule{sibling} },
		"rule naming an unlisted zone": func(s *rule.PatternSpec) { s.Zones = nil },
		"duplicate zone":               func(s *rule.PatternSpec) { s.Zones = append(s.Zones, s.Zones[0]) },
		"unconstructed zone":           func(s *rule.PatternSpec) { s.Zones = []rule.PatternZone{{}} },
		"invalid coverage":             func(s *rule.PatternSpec) { s.Coverage = []rule.Language{"cobol"} },
		"unconstructed extension":      func(s *rule.PatternSpec) { s.Extensions = []rule.PatternExtension{{}} },
	}
	for name, mutate := range cases {
		spec := validPatternSpec(t)
		mutate(&spec)
		if _, err := rule.NewPattern(spec); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestPatternBind(t *testing.T) {
	spec := validPatternSpec(t)
	spec.Zones = append(spec.Zones, mustPatternZone(t, "application", "Use cases."))
	p, err := rule.NewPattern(spec)
	if err != nil {
		t.Fatalf("NewPattern: %v", err)
	}
	bound, err := p.Bind([]rule.Binding{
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
	if _, err := p.Bind([]rule.Binding{mustBinding(t, "domain", "internal/domain/**")}); err == nil ||
		!strings.Contains(err.Error(), "unbound zones application") {
		t.Errorf("unbound zone: got %v", err)
	}
	if _, err := p.Bind([]rule.Binding{
		mustBinding(t, "domain", "a/**"), mustBinding(t, "application", "b/**"), mustBinding(t, "shared", "c/**"),
	}); err == nil || !strings.Contains(err.Error(), "does not list: shared") {
		t.Errorf("unknown binding: got %v", err)
	}
	if _, err := p.Bind([]rule.Binding{
		mustBinding(t, "domain", "a/**"), mustBinding(t, "domain", "b/**"), mustBinding(t, "application", "c/**"),
	}); err == nil || !strings.Contains(err.Error(), "bound twice") {
		t.Errorf("double binding: got %v", err)
	}
}

func TestPatternExtensionValidation(t *testing.T) {
	if _, err := rule.NewPatternExtension("", "export default {}"); err == nil {
		t.Errorf("empty file name must be rejected")
	}
	for _, name := range []string{"a/b.ts", `a\b.ts`, ".", "..", ".hidden.ts", "types.d.ts", "readme.md"} {
		if _, err := rule.NewPatternExtension(name, "export default {}"); err == nil {
			t.Errorf("NewPatternExtension(%q): expected error", name)
		}
	}
	if _, err := rule.NewPatternExtension("ok.ts", ""); err == nil {
		t.Errorf("blank source must be rejected")
	}
	if _, err := rule.NewPatternExtension("ok.ts", "   \n"); err == nil {
		t.Errorf("whitespace-only source must be rejected")
	}
	e, err := rule.NewPatternExtension("ok.ts", "export default {}")
	if err != nil {
		t.Fatalf("NewPatternExtension: %v", err)
	}
	if e.FileName() != "ok.ts" || e.Source() != "export default {}" {
		t.Errorf("extension = %+v", e)
	}
}

func TestPatternRejectsDuplicateExtensions(t *testing.T) {
	e, err := rule.NewPatternExtension("ok.ts", "export default {}")
	if err != nil {
		t.Fatalf("NewPatternExtension: %v", err)
	}
	spec := validPatternSpec(t)
	spec.Extensions = []rule.PatternExtension{e, e}
	if _, err := rule.NewPattern(spec); err == nil {
		t.Errorf("duplicate extension filenames in a pattern must be rejected")
	}
}

func TestPatternExtensionsReturnsCopy(t *testing.T) {
	e, err := rule.NewPatternExtension("ok.ts", "export default {}")
	if err != nil {
		t.Fatalf("NewPatternExtension: %v", err)
	}
	spec := validPatternSpec(t)
	spec.Extensions = []rule.PatternExtension{e}
	p, err := rule.NewPattern(spec)
	if err != nil {
		t.Fatalf("NewPattern: %v", err)
	}
	got := p.Extensions()
	if len(got) != 1 || got[0].FileName() != "ok.ts" {
		t.Fatalf("Extensions = %+v", got)
	}
	got[0] = rule.PatternExtension{}
	again := p.Extensions()
	if len(again) != 1 || again[0].FileName() != "ok.ts" {
		t.Errorf("Extensions must return a copy; got %+v", again)
	}
}

func TestConstraintKinds(t *testing.T) {
	kinds := rule.ConstraintKinds()
	if len(kinds) != 11 {
		t.Fatalf("ConstraintKinds() returned %d kinds, want 11", len(kinds))
	}
	for _, k := range kinds {
		parsed, err := rule.ParseConstraintKind(string(k))
		if err != nil || parsed != k {
			t.Errorf("ParseConstraintKind(%q) = %v, err: %v", k, parsed, err)
		}
	}
	if _, err := rule.ParseConstraintKind("nonexistent"); err == nil {
		t.Errorf("ParseConstraintKind(nonexistent) expected error, got nil")
	}
}

func TestAssertionKeysSpellEveryType(t *testing.T) {
	keys := rule.AssertionKeys()
	if len(keys) != len(rule.AuthoredTypes()) {
		t.Fatalf("AssertionKeys = %v, want one per authored Type", keys)
	}
	if rule.TypeDomain.Authored() || rule.ConstraintKindWordLimit.Authored() || len(rule.AuthoredTypes()) != len(rule.Types())-2 {
		t.Errorf("the domain and word_limit Types are built in, never authored; AuthoredTypes = %v", rule.AuthoredTypes())
	}
	for i, typ := range rule.AuthoredTypes() {
		if typ.AssertionKey() != keys[i] {
			t.Errorf("%s: AssertionKey %q != AssertionKeys()[%d] %q", typ, typ.AssertionKey(), i, keys[i])
		}
		back, ok := rule.TypeOfAssertionKey(keys[i])
		if !ok || back != typ {
			t.Errorf("TypeOfAssertionKey(%q) = %v %v, want %s", keys[i], back, ok, typ)
		}
	}
	for key, want := range map[string]rule.Type{
		"imports": rule.TypeConsumes, "imported_by": rule.TypeProtected,
		"independent": rule.TypeIndependence, "uses": rule.TypeExtension, "content": rule.TypeContent,
	} {
		if got, ok := rule.TypeOfAssertionKey(key); !ok || got != want {
			t.Errorf("TypeOfAssertionKey(%q) = %v %v, want %s", key, got, ok, want)
		}
	}
	if _, ok := rule.TypeOfAssertionKey("kind"); ok {
		t.Errorf("a retired key must not resolve to a Type")
	}
}

func TestTypeAcceptsFiles(t *testing.T) {
	for typ, want := range map[rule.Type]bool{
		rule.TypeNaming: true, rule.TypeContent: true, rule.TypeExtension: true,
		rule.TypeConsumes: false, rule.TypeStructure: false, rule.TypeLayers: false,
	} {
		if got := typ.AcceptsFiles(); got != want {
			t.Errorf("%s.AcceptsFiles() = %v, want %v", typ, got, want)
		}
	}
}

func TestContentParams(t *testing.T) {
	r, err := rule.New(rule.Spec{
		ID:     "domain/no-panic",
		Type:   rule.TypeContent,
		Params: rule.ContentParams{Forbid: `\bpanic\(`},
		Scope:  mustZoneScope(t, "domain"),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if !strings.Contains(r.Proposition(), `contains no line matching /\bpanic\(/`) {
		t.Errorf("proposition = %q", r.Proposition())
	}
	re, err := r.Params().(rule.ContentParams).Regexp()
	if err != nil || !re.MatchString("\tpanic(\"boom\")") || re.MatchString("// no panics here") {
		t.Errorf("Regexp = %v, %v", re, err)
	}
	for name, forbid := range map[string]string{"blank": "  ", "invalid": "("} {
		if _, err := rule.New(rule.Spec{
			ID:     "domain/no-panic",
			Type:   rule.TypeContent,
			Params: rule.ContentParams{Forbid: forbid},
			Scope:  mustZoneScope(t, "domain"),
		}); err == nil {
			t.Errorf("%s forbid: expected error", name)
		}
	}
	repoWide, err := rule.New(rule.Spec{
		ID:     "repo/no-todo",
		Type:   rule.TypeContent,
		Params: rule.ContentParams{Forbid: "TODO"},
		Scope:  mustRepoScope(t),
	})
	if err != nil {
		t.Fatalf("a content Rule ranges over the repository when on is omitted: %v", err)
	}
	if len(repoWide.ReferencedZones()) != 0 {
		t.Errorf("a repository-wide content Rule names no Zone")
	}
}

func TestReferencedZones(t *testing.T) {
	allow, err := rule.NewAllowList("domain", "shared")
	if err != nil {
		t.Fatalf("NewAllowList: %v", err)
	}
	consumes, err := rule.New(rule.Spec{
		ID:     "application/imports",
		Type:   rule.TypeConsumes,
		Params: rule.ConsumesParams{Internal: &allow, External: rule.ImportAllow},
		Scope:  mustZoneScope(t, "application", "domain"),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if got := names(consumes.ReferencedZones()); got != "application,domain,shared" {
		t.Errorf("consumes ReferencedZones = %s", got)
	}
	protected, err := rule.New(rule.Spec{
		ID:     "infra/only-composition",
		Type:   rule.TypeProtected,
		Params: rule.ProtectedParams{Zone: "infra", Allow: []rule.ZoneName{"composition", "infra"}},
		Scope:  mustRepoScope(t),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if got := names(protected.ReferencedZones()); got != "infra,composition" {
		t.Errorf("protected ReferencedZones = %s", got)
	}
	layers, err := rule.New(rule.Spec{
		ID:     "deps/inward",
		Type:   rule.TypeLayers,
		Params: rule.LayersParams{Layers: []rule.ZoneName{"app", "domain"}},
		Scope:  mustRepoScope(t),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if got := names(layers.ReferencedZones()); got != "app,domain" {
		t.Errorf("layers ReferencedZones = %s", got)
	}
	acyclic, err := rule.New(rule.Spec{
		ID:     "deps/acyclic",
		Type:   rule.TypeAcyclic,
		Params: rule.AcyclicParams{Zones: []rule.ZoneName{"a", "b"}},
		Scope:  mustRepoScope(t),
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if got := names(acyclic.ReferencedZones()); got != "a,b" {
		t.Errorf("acyclic ReferencedZones = %s", got)
	}
}

func names(zones []rule.ZoneName) string {
	parts := make([]string, 0, len(zones))
	for _, m := range zones {
		parts = append(parts, m.String())
	}
	return strings.Join(parts, ",")
}

func TestRuleTestCompare(t *testing.T) {
	files := []rule.TestFile{{Path: "a/x.go", Content: "package a"}}
	// The vocabulary's duplicate-Diagnostics concern is settled at
	// construction: an expectation listed twice is unconstructible.
	if _, err := rule.NewTest("duplicates", "t/p:a/b", files, []rule.ExpectedFinding{
		{Path: "a/x.go", Message: "broken"},
		{Path: "a/x.go", Message: "broken"},
	}); err == nil {
		t.Errorf("duplicate expected findings must be unconstructible")
	}
	rt, err := rule.NewTest("compare", "t/p:a/b", files, []rule.ExpectedFinding{
		{Path: "a/x.go", Line: 3, Message: "broken"},
	})
	if err != nil {
		t.Fatalf("NewTest: %v", err)
	}
	cmp := rt.Compare([]rule.Finding{
		{Kind: rule.FindingViolation, Path: "a/y.go", Message: "surprise"},
	})
	if cmp.Clean() {
		t.Fatalf("mismatched result compared clean")
	}
	if len(cmp.Missing) != 1 || cmp.Missing[0].Message != "broken" {
		t.Errorf("missing = %v, want the unmet expectation", cmp.Missing)
	}
	if len(cmp.Unexpected) != 1 || cmp.Unexpected[0].Path != "a/y.go" {
		t.Errorf("unexpected = %v", cmp.Unexpected)
	}
}

func TestZoneContextAffiliationAndValidation(t *testing.T) {
	glob, err := rule.NewGlob("internal/skill/app/**")
	if err != nil {
		t.Fatalf("NewGlob: %v", err)
	}
	z, err := rule.NewZone("skill_app", "application layer", []rule.Glob{glob})
	if err != nil {
		t.Fatalf("NewZone: %v", err)
	}
	if z.Context() != "" {
		t.Fatalf("default Context() = %q, want empty", z.Context())
	}
	for _, bad := range []string{"", "Skill", "1bad", "skill/app", " skill"} {
		if _, err := z.WithContext(bad); err == nil {
			t.Errorf("WithContext(%q): expected error", bad)
		}
	}
	affiliated, err := z.WithContext("skill")
	if err != nil {
		t.Fatalf("WithContext(skill): %v", err)
	}
	if affiliated.Context() != "skill" || z.Context() != "" {
		t.Fatalf("WithContext mutated receiver or lost context: got %q, orig %q", affiliated.Context(), z.Context())
	}
	// When no domain recording is present, context affiliation is not rejected.
	if err := affiliated.ValidateContext(vocab.UbiquitousLanguage{}); err != nil {
		t.Errorf("ValidateContext on empty language = %v, want nil", err)
	}
	// An initialized domain recording with no contexts rejects unknown context ids.
	emptyLang, err := vocab.NewUbiquitousLanguage("proj", "", nil, nil)
	if err != nil {
		t.Fatalf("NewUbiquitousLanguage: %v", err)
	}
	if err := affiliated.ValidateContext(emptyLang); err == nil || !strings.Contains(err.Error(), "none recorded yet") {
		t.Errorf("ValidateContext on initialized recording without contexts = %v", err)
	}
	lang, err := vocab.NewUbiquitousLanguage("proj", "", []vocab.BoundedContext{
		{Name: "skill", Definition: "Skills."},
		{Name: "catalog", Definition: "Catalog."},
		{Name: "order-line", Definition: "Order lines."},
	}, nil)
	if err != nil {
		t.Fatalf("NewUbiquitousLanguage: %v", err)
	}
	if err := affiliated.ValidateContext(lang); err != nil {
		t.Errorf("ValidateContext(skill) = %v, want nil", err)
	}
	badCtx, err := z.WithContext("ghost")
	if err != nil {
		t.Fatalf("WithContext(ghost): %v", err)
	}
	if err := badCtx.ValidateContext(lang); err == nil || !strings.Contains(err.Error(), "not a recorded bounded context") {
		t.Errorf("ValidateContext(ghost) = %v", err)
	}
	// A Zone named for a context confirms it or contradicts another.
	skillZone, err := rule.NewZone("skill", "skill domain", []rule.Glob{glob})
	if err != nil {
		t.Fatalf("NewZone: %v", err)
	}
	if same, err := skillZone.WithContext("skill"); err != nil || same.ValidateContext(lang) != nil {
		t.Errorf("same-name confirmation failed: %v", err)
	}
	if contra, err := skillZone.WithContext("catalog"); err != nil {
		t.Fatal(err)
	} else if err := contra.ValidateContext(lang); err == nil || !strings.Contains(err.Error(), "matches bounded context") {
		t.Errorf("exact contradiction = %v", err)
	}
	orderLineZone, err := rule.NewZone("order_line", "order line domain", []rule.Glob{glob})
	if err != nil {
		t.Fatalf("NewZone: %v", err)
	}
	if contra, err := orderLineZone.WithContext("catalog"); err != nil {
		t.Fatal(err)
	} else if err := contra.ValidateContext(lang); err == nil || !strings.Contains(err.Error(), "spells bounded context") {
		t.Errorf("flatcase contradiction = %v", err)
	}
}

func TestExtensionEnforcementAndWithExtensionFacts(t *testing.T) {
	defaultEnf, err := rule.ExtensionEnforcement(nil)
	if err != nil {
		t.Fatalf("ExtensionEnforcement(nil) unexpected error: %v", err)
	}
	if !reflect.DeepEqual(defaultEnf.Facts(), rule.Facts()) {
		t.Errorf("ExtensionEnforcement(nil).Facts() = %v, want %v", defaultEnf.Facts(), rule.Facts())
	}
	if defaultEnf.Assurance() != rule.AssuranceHeuristic {
		t.Errorf("Assurance = %q, want %q", defaultEnf.Assurance(), rule.AssuranceHeuristic)
	}

	narrowEnf, err := rule.ExtensionEnforcement([]rule.Fact{rule.FactImports, rule.FactFileTree})
	if err != nil {
		t.Fatalf("ExtensionEnforcement(imports, file_tree): %v", err)
	}
	wantNarrow := []rule.Fact{rule.FactFileTree, rule.FactImports}
	if !reflect.DeepEqual(narrowEnf.Facts(), wantNarrow) {
		t.Errorf("canonical facts = %v, want %v", narrowEnf.Facts(), wantNarrow)
	}
	if narrowEnf.Assurance() != rule.AssuranceHeuristic {
		t.Errorf("narrowed assurance = %q, want %q", narrowEnf.Assurance(), rule.AssuranceHeuristic)
	}

	for name, bad := range map[string][]rule.Fact{
		"empty slice":             {},
		"unknown fact":            {rule.Fact("bogus")},
		"duplicate fact":          {rule.FactImports, rule.FactImports},
		"resolved_calls no calls": {rule.FactResolvedCalls},
		"field_types no decls":    {rule.FactFieldTypes},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := rule.ExtensionEnforcement(bad); err == nil {
				t.Fatalf("ExtensionEnforcement(%v) expected error, got nil", bad)
			}
		})
	}

	extRule, err := rule.New(rule.Spec{
		ID:     "m/ext",
		Type:   rule.TypeExtension,
		Params: rule.ExtensionConstraint{Uses: "probe"},
		Scope:  mustZoneScope(t, "m"),
	})
	if err != nil {
		t.Fatalf("rule.New extension: %v", err)
	}
	narrowed, err := extRule.WithExtensionFacts([]rule.Fact{rule.FactImports, rule.FactFileTree})
	if err != nil {
		t.Fatalf("WithExtensionFacts: %v", err)
	}
	if !reflect.DeepEqual(narrowed.Enforcement().Facts(), wantNarrow) {
		t.Errorf("narrowed.Enforcement().Facts() = %v, want %v", narrowed.Enforcement().Facts(), wantNarrow)
	}
	if !reflect.DeepEqual(extRule.Enforcement().Facts(), rule.Facts()) {
		t.Errorf("WithExtensionFacts mutated original rule: got %v", extRule.Enforcement().Facts())
	}

	snake, err := rule.NewCaseSpec("snake_case")
	if err != nil {
		t.Fatal(err)
	}
	namingRule, err := rule.New(rule.Spec{
		ID:     "m/snake",
		Type:   rule.TypeNaming,
		Params: rule.NamingConstraint{Case: snake},
		Scope:  mustZoneScope(t, "m"),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := namingRule.WithExtensionFacts([]rule.Fact{rule.FactFileTree}); err == nil {
		t.Errorf("WithExtensionFacts on non-extension rule expected error, got nil")
	}
}
