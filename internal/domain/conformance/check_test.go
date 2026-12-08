package conformance_test

import (
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
)

func mustGlob(t *testing.T, pattern string) rule.Glob {
	t.Helper()
	g, err := rule.NewGlob(pattern)
	if err != nil {
		t.Fatalf("NewGlob(%q): %v", pattern, err)
	}
	return g
}

func mustZone(t *testing.T, name, glob string) rule.Zone {
	t.Helper()
	m, err := rule.NewZone(rule.ZoneName(name), "", []rule.Glob{mustGlob(t, glob)})
	if err != nil {
		t.Fatalf("NewZone(%q): %v", name, err)
	}
	return m
}

func mustRule(t *testing.T, spec rule.Spec) rule.Rule {
	t.Helper()
	r, err := rule.New(spec)
	if err != nil {
		t.Fatalf("rule.New(%s): %v", spec.ID, err)
	}
	return r
}

func zoneScope(t *testing.T, names ...rule.ZoneName) rule.Scope {
	t.Helper()
	a, err := rule.ZoneScope(names)
	if err != nil {
		t.Fatalf("ZoneScope(%v): %v", names, err)
	}
	return a
}

func repoScope(t *testing.T) rule.Scope {
	t.Helper()
	a, err := rule.RepositoryScope()
	if err != nil {
		t.Fatalf("RepositoryScope: %v", err)
	}
	return a
}

// scenario: Zones alpha and beta import each other; alpha restricts
// its imports; one file breaks naming; one file is forbidden by
// structure; one file fails analysis; one import is unknown; expr
// enforcement is not implemented in this build.
func scenarioRequest(t *testing.T, policy rule.UnknownImportPolicy) conformance.Request {
	t.Helper()
	zones := []rule.Zone{
		mustZone(t, "alpha", "alpha/**"),
		mustZone(t, "beta", "beta/**"),
	}
	files := []conformance.ObservedFile{
		{Path: "alpha/broken.go"},
		{Path: "alpha/service.go"},
		{Path: "beta/BadName.go"},
		{Path: "beta/data.yaml"},
		{Path: "beta/root.go"},
	}
	facts := map[string]conformance.LanguageFacts{
		"alpha/service.go": {Language: rule.LanguageGo, ImportsAvailable: true, Imports: []conformance.Import{
			{Path: "fmt", Line: 3, Class: conformance.ImportStdlib},
			{Path: "example.com/mod/beta", Line: 4, Class: conformance.ImportInternal, TargetDir: "beta"},
			{Path: "github.com/x/y", Line: 5, Class: conformance.ImportExternal},
			{Path: "mystery", Line: 6, Class: conformance.ImportUnknown},
		}},
		"alpha/broken.go": {Language: rule.LanguageGo, ImportsAvailable: true, ParseFailure: "parse: bad syntax"},
		"beta/BadName.go": {Language: rule.LanguageGo, ImportsAvailable: true},
		"beta/root.go": {Language: rule.LanguageGo, ImportsAvailable: true, Imports: []conformance.Import{
			{Path: "example.com/mod/alpha", Line: 3, Class: conformance.ImportInternal, TargetDir: "alpha"},
		}},
	}
	obs, err := conformance.NewObservations(files, facts)
	if err != nil {
		t.Fatalf("NewObservations: %v", err)
	}

	emptyAllow, err := rule.NewAllowList()
	if err != nil {
		t.Fatalf("NewAllowList: %v", err)
	}
	snake, err := rule.NewCaseSpec("snake_case")
	if err != nil {
		t.Fatalf("NewCaseSpec: %v", err)
	}
	suppression, err := rule.NewSuppression([]rule.Glob{mustGlob(t, "alpha/**")}, "adopted legacy import")
	if err != nil {
		t.Fatalf("NewSuppression: %v", err)
	}
	disablement, err := rule.NewDisablement("migration in progress")
	if err != nil {
		t.Fatalf("NewDisablement: %v", err)
	}

	rules := []rule.Rule{
		mustRule(t, rule.Spec{
			ID:     "t/p:alpha/imports",
			Type:   rule.TypeConsumes,
			Params: rule.ConsumesParams{Internal: &emptyAllow},
			Scope:  zoneScope(t, "alpha"),
		}),
		mustRule(t, rule.Spec{
			ID:   "t/p:beta/shape",
			Type: rule.TypeStructure,
			Params: rule.StructureParams{
				Require: []rule.Glob{mustGlob(t, "beta/root.go")},
				Forbid:  []rule.Glob{mustGlob(t, "**/*.yaml")},
			},
			Scope: zoneScope(t, "beta"),
		}),
		mustRule(t, rule.Spec{
			ID:     "t/p:src/snake",
			Type:   rule.TypeNaming,
			Params: rule.NamingParams{Case: snake},
			Scope:  zoneScope(t, "alpha", "beta"),
		}),
		mustRule(t, rule.Spec{
			ID:     "t/p:deps/layers",
			Type:   rule.TypeLayers,
			Params: rule.LayersParams{Layers: []rule.ZoneName{"alpha", "beta"}},
			Scope:  repoScope(t),
		}),
		mustRule(t, rule.Spec{
			ID:     "t/p:deps/protected-beta",
			Type:   rule.TypeProtected,
			Params: rule.ProtectedParams{Zone: "beta"},
			Scope:  repoScope(t),
		}).Suppress(suppression),
		mustRule(t, rule.Spec{
			ID:     "t/p:deps/acyclic",
			Type:   rule.TypeAcyclic,
			Params: rule.AcyclicParams{},
			Scope:  repoScope(t),
		}),
		mustRule(t, rule.Spec{
			ID:     "t/p:src/disabled",
			Type:   rule.TypeNaming,
			Params: rule.NamingParams{Case: snake},
			Scope:  zoneScope(t, "alpha"),
		}).Disable(disablement),
	}
	return conformance.Request{
		Rules:          rules,
		Zones:          zones,
		Observations:   obs,
		UnknownImports: policy,
	}
}

func violationKeys(vs []conformance.Violation) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		out = append(out, v.Rule().Qualified()+"|"+v.Path())
	}
	return out
}

func TestConformanceCheckScenario(t *testing.T) {
	a, err := conformance.Run(scenarioRequest(t, rule.UnknownImportsError))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}

	wantActive := []string{
		"t/p:alpha/imports|alpha/service.go",
		"t/p:beta/shape|beta/data.yaml",
		"t/p:deps/acyclic|alpha/service.go",
		"t/p:deps/acyclic|beta/root.go",
		"t/p:deps/layers|beta/root.go",
		"t/p:src/snake|beta/BadName.go",
	}
	active := sortedCopy(violationKeys(a.ActiveViolations()))
	if strings.Join(active, "\n") != strings.Join(wantActive, "\n") {
		t.Errorf("active violations:\n%s\nwant:\n%s",
			strings.Join(active, "\n"), strings.Join(wantActive, "\n"))
	}

	suppressed := a.SuppressedViolations()
	if len(suppressed) != 1 || suppressed[0].Rule().Qualified() != "t/p:deps/protected-beta" {
		t.Fatalf("suppressed = %v, want the protected finding", violationKeys(suppressed))
	}
	if suppressed[0].SuppressionReason() != "adopted legacy import" {
		t.Errorf("suppression reason = %q", suppressed[0].SuppressionReason())
	}
	if suppressed[0].FailsGate() {
		t.Errorf("a suppressed violation must not gate")
	}

	if !a.HasErrors() {
		t.Errorf("HasErrors = false with active error violations")
	}

	outcomes := map[conformance.Outcome]int{}
	for _, e := range a.Evaluations() {
		outcomes[e.Outcome()]++
	}
	if outcomes[conformance.OutcomeFailed] != 1 {
		t.Errorf("failed evaluations = %d, want 1 (unparseable file)", outcomes[conformance.OutcomeFailed])
	}

	for _, id := range a.AppliedRules() {
		if id == "t/p:src/disabled" {
			t.Errorf("disabled rule listed as applied")
		}
	}
	var sawDisabled, sawUnknownImport, sawParseFailure bool
	for _, d := range a.Diagnostics() {
		switch {
		case d.Kind() == conformance.DiagnosticCoverage && strings.Contains(d.Message(), "t/p:src/disabled"):
			sawDisabled = true
		case d.Kind() == conformance.DiagnosticOperational && strings.Contains(d.Message(), `import "mystery"`):
			sawUnknownImport = true
			if d.Severity() != rule.SeverityError {
				t.Errorf("unknown import severity = %q under error policy", d.Severity())
			}
		case d.Kind() == conformance.DiagnosticOperational && strings.Contains(d.Message(), "analysis failed"):
			sawParseFailure = true
		}
	}
	for name, saw := range map[string]bool{
		"disabled coverage": sawDisabled,
		"unknown import":    sawUnknownImport,
		"parse failure":     sawParseFailure,
	} {
		if !saw {
			t.Errorf("missing diagnostic: %s", name)
		}
	}
}

func TestConformanceCheckIsDeterministic(t *testing.T) {
	first, err := conformance.Run(scenarioRequest(t, rule.UnknownImportsWarn))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	second, err := conformance.Run(scenarioRequest(t, rule.UnknownImportsWarn))
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	render := func(a conformance.Assessment) string {
		var b strings.Builder
		for _, d := range a.Diagnostics() {
			b.WriteString(d.RuleID())
			b.WriteString("|")
			b.WriteString(d.Path())
			b.WriteString("|")
			b.WriteString(d.Message())
			b.WriteString("\n")
		}
		return b.String()
	}
	if render(first) != render(second) {
		t.Errorf("two identical checks rendered differently")
	}
}

func TestIndependenceForbidsSiblingImports(t *testing.T) {
	zones := []rule.Zone{
		mustZone(t, "app", "internal/app/**"),
	}
	files := []conformance.ObservedFile{
		{Path: "internal/order/application/create.go"},
		{Path: "internal/customer/domain/customer.go"},
		{Path: "internal/app/app.go"},
	}
	facts := map[string]conformance.LanguageFacts{
		"internal/order/application/create.go": {
			Language: rule.LanguageGo, ImportsAvailable: true,
			Imports: []conformance.Import{
				{Path: "example.com/shop/internal/customer/domain", Line: 3, Class: conformance.ImportInternal, TargetDir: "internal/customer/domain"},
			},
		},
		"internal/customer/domain/customer.go": {Language: rule.LanguageGo, ImportsAvailable: true},
		"internal/app/app.go": {
			Language: rule.LanguageGo, ImportsAvailable: true,
			Imports: []conformance.Import{
				{Path: "example.com/shop/internal/customer/domain", Line: 3, Class: conformance.ImportInternal, TargetDir: "internal/customer/domain"},
			},
		},
	}
	obs, err := conformance.NewObservations(files, facts)
	if err != nil {
		t.Fatalf("NewObservations: %v", err)
	}
	r := mustRule(t, rule.Spec{
		ID:     "t/p:features/independent",
		Type:   rule.TypeIndependence,
		Params: rule.IndependenceParams{Folders: []rule.Glob{mustGlob(t, "internal/*")}},
		Scope:  repoScope(t),
	})
	a, err := conformance.Run(conformance.Request{
		Rules: []rule.Rule{r}, Zones: zones, Observations: obs,
		UnknownImports: rule.UnknownImportsWarn,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	active := violationKeys(a.ActiveViolations())
	if len(active) != 1 || active[0] != "t/p:features/independent|internal/order/application/create.go" {
		t.Fatalf("active = %v, want one order→customer independence violation", active)
	}
	msg := a.ActiveViolations()[0].Message()
	want := `Folder "internal/order" is independent of sibling Folder "internal/customer": import of "example.com/shop/internal/customer/domain"`
	if msg != want {
		t.Errorf("message = %q, want %q", msg, want)
	}
	for _, v := range a.ActiveViolations() {
		if strings.Contains(v.Path(), "internal/app") {
			t.Errorf("zone-owned folder produced a violation: %s", v.Path())
		}
	}
	for _, d := range a.Diagnostics() {
		if d.Kind() == conformance.DiagnosticCoverage && d.RuleID() == "t/p:features/independent" {
			t.Errorf("evaluated independence emitted unexpected coverage diagnostic: %+v", d)
		}
	}
}

func TestIndependenceIsNotApplicableWithFewerThanTwoMembers(t *testing.T) {
	assertNotApplicable := func(t *testing.T, name string, zones []rule.Zone, files []conformance.ObservedFile, glob, wantMsg string) {
		t.Helper()
		t.Run(name, func(t *testing.T) {
			facts := make(map[string]conformance.LanguageFacts, len(files))
			for _, f := range files {
				facts[f.Path] = conformance.LanguageFacts{Language: rule.LanguageGo, ImportsAvailable: true}
			}
			obs, err := conformance.NewObservations(files, facts)
			if err != nil {
				t.Fatalf("NewObservations: %v", err)
			}
			r := mustRule(t, rule.Spec{
				ID:     "t/p:features/independent",
				Type:   rule.TypeIndependence,
				Params: rule.IndependenceParams{Folders: []rule.Glob{mustGlob(t, glob)}},
				Scope:  repoScope(t),
			})
			a, err := conformance.Run(conformance.Request{
				Rules: []rule.Rule{r}, Zones: zones, Observations: obs, UnknownImports: rule.UnknownImportsWarn,
			})
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if len(a.ActiveViolations()) != 0 {
				t.Errorf("unevaluated independence produced violations %v", violationKeys(a.ActiveViolations()))
			}
			if len(a.Evaluations()) != 1 || a.Evaluations()[0].Outcome() != conformance.OutcomeNotApplicable {
				t.Errorf("unevaluated independence must emit one not_applicable evaluation, got %+v", a.Evaluations())
			}
			var coverage []string
			for _, d := range a.Diagnostics() {
				if d.Kind() == conformance.DiagnosticCoverage && d.RuleID() == "t/p:features/independent" {
					coverage = append(coverage, d.Message())
				}
			}
			if len(coverage) != 1 || coverage[0] != wantMsg {
				t.Errorf("coverage diagnostics = %q, want [%q]", coverage, wantMsg)
			}
		})
	}

	assertNotApplicable(t, "one member and no skipped zones",
		nil,
		[]conformance.ObservedFile{{Path: "internal/order/application/create.go"}},
		"internal/*",
		"rule t/p:features/independent: not evaluated: matched 1 sibling folder(s); at least 2 are required",
	)

	assertNotApplicable(t, "zero members when glob matches nothing",
		nil,
		[]conformance.ObservedFile{{Path: "src/order/create.go"}},
		"internal/*",
		"rule t/p:features/independent: not evaluated: matched 0 sibling folder(s); at least 2 are required",
	)

	assertNotApplicable(t, "zero members because single declared zone owns all candidates",
		[]rule.Zone{mustZone(t, "outbound", "src/adapters/outbound/**")},
		[]conformance.ObservedFile{
			{Path: "src/adapters/outbound/sources/simplex/adapter.go"},
			{Path: "src/adapters/outbound/sources/directory/adapter.go"},
		},
		"src/adapters/outbound/sources/*",
		`rule t/p:features/independent: not evaluated: matched 0 sibling folder(s) (at least 2 required); 2 candidate folder(s) skipped because declared Zone(s) ["outbound"] own them`,
	)

	assertNotApplicable(t, "zero members skipped by multiple overlapping zones sorted deterministically",
		[]rule.Zone{
			mustZone(t, "source", "src/adapters/outbound/sources/**"),
			mustZone(t, "outbound", "src/adapters/outbound/**"),
		},
		[]conformance.ObservedFile{
			{Path: "src/adapters/outbound/sources/simplex/adapter.go"},
			{Path: "src/adapters/outbound/sources/directory/adapter.go"},
		},
		"src/adapters/outbound/sources/*",
		`rule t/p:features/independent: not evaluated: matched 0 sibling folder(s) (at least 2 required); 2 candidate folder(s) skipped because declared Zone(s) ["outbound", "source"] own them`,
	)

	assertNotApplicable(t, "one member remaining and one skipped by zone",
		[]rule.Zone{mustZone(t, "shared", "internal/shared/**")},
		[]conformance.ObservedFile{
			{Path: "internal/order/create.go"},
			{Path: "internal/shared/log.go"},
		},
		"internal/*",
		`rule t/p:features/independent: not evaluated: matched 1 sibling folder(s) (at least 2 required); 1 candidate folder(s) skipped because declared Zone(s) ["shared"] own them`,
	)
}

func TestFingerprintIsLineIndependent(t *testing.T) {
	subject, err := rule.FileSubject("alpha/service.go")
	if err != nil {
		t.Fatalf("FileSubject: %v", err)
	}
	id, err := rule.NewID("t/p:alpha/imports")
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	build := func(line int) conformance.Violation {
		v, err := conformance.NewViolation(conformance.ViolationSpec{
			Rule: id, Subject: subject, Outcome: conformance.OutcomeViolates,
			Severity: rule.SeverityError, Assurance: rule.AssuranceExact,
			Evidence: "static import classification", Message: "same finding", Line: line,
		})
		if err != nil {
			t.Fatalf("NewViolation: %v", err)
		}
		return v
	}
	if build(4).Fingerprint() != build(99).Fingerprint() {
		t.Errorf("fingerprint changed when the finding moved lines")
	}
}

func TestRunRejectsUndeclaredZones(t *testing.T) {
	req := scenarioRequest(t, rule.UnknownImportsWarn)
	req.Zones = req.Zones[:1] // drop beta while rules still reference it
	if _, err := conformance.Run(req); err == nil {
		t.Errorf("expected an error for rules referencing undeclared zones")
	}
}

func sortedCopy(in []string) []string {
	out := append([]string(nil), in...)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

func TestViolationCarriesRuleProvenance(t *testing.T) {
	subject, err := rule.FileSubject("alpha/service.go")
	if err != nil {
		t.Fatalf("FileSubject: %v", err)
	}
	id, err := rule.NewID("acme/hex:alpha/imports")
	if err != nil {
		t.Fatalf("NewID: %v", err)
	}
	ref, err := rule.ParsePatternReference("acme/hex@1.0.0")
	if err != nil {
		t.Fatalf("ParsePatternReference: %v", err)
	}
	spec := conformance.ViolationSpec{
		Rule: id, Subject: subject, Outcome: conformance.OutcomeViolates,
		Severity: rule.SeverityError, Assurance: rule.AssuranceExact,
		Evidence: "static import classification", Message: "finding", Provenance: &ref,
	}
	v, err := conformance.NewViolation(spec)
	if err != nil {
		t.Fatalf("NewViolation: %v", err)
	}
	if got, ok := v.Provenance(); !ok || got != ref {
		t.Errorf("Provenance() = (%s, %v), want %s", got, ok, ref)
	}
	spec.Provenance = nil
	local, err := conformance.NewViolation(spec)
	if err != nil {
		t.Fatalf("NewViolation: %v", err)
	}
	if _, ok := local.Provenance(); ok {
		t.Error("local violation reported provenance")
	}
	foreign, _ := rule.ParsePatternReference("other/hex@1.0.0")
	spec.Provenance = &foreign
	if _, err := conformance.NewViolation(spec); err == nil {
		t.Error("provenance that does not qualify the rule id accepted")
	}
	spec.Provenance = &rule.PatternReference{}
	if _, err := conformance.NewViolation(spec); err == nil {
		t.Error("unconstructed provenance accepted")
	}
}

// TestRunNamesThePatternBoundRules proves the Assessment names every
// applied content Rule as exact for its pattern only, leaves disabled
// and other Rules out, and adds no Diagnostic a Rule Test would see.
func TestRunNamesThePatternBoundRules(t *testing.T) {
	disablement, err := rule.NewDisablement("retired here")
	if err != nil {
		t.Fatalf("NewDisablement: %v", err)
	}
	snake, err := rule.NewCaseSpec("snake_case")
	if err != nil {
		t.Fatalf("NewCaseSpec: %v", err)
	}
	content := func(id string) rule.Rule {
		return mustRule(t, rule.Spec{
			ID: id, Type: rule.TypeContent,
			Params: rule.ContentParams{Forbid: `\bpanic\(`},
			Scope:  zoneScope(t, "alpha"),
		})
	}
	obs, err := conformance.NewObservations([]conformance.ObservedFile{{Path: "alpha/a.go"}}, nil)
	if err != nil {
		t.Fatalf("NewObservations: %v", err)
	}
	obs = obs.WithContent(conformance.NewMapContent(map[string]string{"alpha/a.go": "package alpha\n"}))
	a, err := conformance.Run(conformance.Request{
		Rules: []rule.Rule{
			content("alpha/no-panic"),
			content("alpha/retired").Disable(disablement),
			mustRule(t, rule.Spec{
				ID: "alpha/snake", Type: rule.TypeNaming,
				Params: rule.NamingParams{Case: snake},
				Scope:  zoneScope(t, "alpha"),
			}),
		},
		Zones:        []rule.Zone{mustZone(t, "alpha", "alpha/**")},
		Observations: obs,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got := a.PatternBoundRules(); len(got) != 1 || got[0] != "alpha/no-panic" {
		t.Fatalf("PatternBoundRules() = %v, want [alpha/no-panic]", got)
	}
	for _, d := range a.Diagnostics() {
		if d.RuleID() == "alpha/no-panic" {
			t.Errorf("a pattern-bound Rule adds no Diagnostic: %s", d.Message())
		}
	}
	relabeled, err := a.RelabelViolations(func(conformance.Violation) (conformance.Status, string, bool) {
		return "", "", false
	})
	if err != nil {
		t.Fatalf("RelabelViolations: %v", err)
	}
	if got := relabeled.PatternBoundRules(); len(got) != 1 || got[0] != "alpha/no-panic" {
		t.Errorf("relabeling keeps the pattern-bound Rules: %v", got)
	}
}
