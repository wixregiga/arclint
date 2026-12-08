package conformance_test

import (
	"reflect"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
)

func TestFactsEnforcesTheDomainBoundary(t *testing.T) {
	zones := []rule.Zone{mustZone(t, "src", "src/**"), mustZone(t, "target", "target/**")}
	exclusion, err := rule.NewExclusion([]rule.Glob{mustGlob(t, "src/excluded.go")}, nil, "not selected")
	if err != nil {
		t.Fatal(err)
	}
	r := mustRule(t, rule.Spec{
		ID: "test/facts", Type: rule.TypeExtension,
		Params: rule.ExtensionParams{Uses: "probe"},
		Scope:  zoneScope(t, "src").Excluding(exclusion),
	})
	facts := conformance.LanguageFacts{
		Language: rule.LanguageGo, ImportsAvailable: true, DeclarationsAvailable: true, CallsAvailable: true,
		Imports: []conformance.Import{{Path: "example.test/target", Class: conformance.ImportInternal, TargetDir: "target"}},
		Declarations: []conformance.Declaration{{
			Kind: "func", Name: "Selected", Params: []conformance.DeclarationParam{{Name: "x"}}, Results: []string{"int"},
		}},
		Calls: []conformance.Call{{Callee: "collectedForAnotherRule"}},
	}
	obs, err := conformance.NewObservations([]conformance.ObservedFile{
		{Path: "src/selected.go"}, {Path: "src/excluded.go"}, {Path: "target/target.go"},
	}, map[string]conformance.LanguageFacts{
		"src/selected.go": facts, "src/excluded.go": facts, "target/target.go": facts,
	})
	if err != nil {
		t.Fatal(err)
	}
	obs = obs.WithContent(conformance.NewMapContent(map[string]string{
		"src/selected.go": "selected", "src/excluded.go": "excluded", "target/target.go": "target",
	}))
	supplied, err := conformance.NewFacts(r, zones, obs)
	if err != nil {
		t.Fatal(err)
	}
	if got := supplied.Files(); len(got) != 1 || got[0].Path != "src/selected.go" {
		t.Fatalf("files outside Scope or Exclusions escaped: %+v", got)
	}
	for _, path := range []string{"src/excluded.go", "target/target.go", "src/../target/target.go"} {
		if _, ok := supplied.FactsFor(path); ok {
			t.Fatalf("facts escaped for %s", path)
		}
		if _, err := supplied.Read(path); err == nil {
			t.Fatalf("content escaped for %s", path)
		}
		if len(supplied.ZoneOf(path)) != 0 || len(supplied.ImportsFor(path)) != 0 {
			t.Fatalf("membership escaped for %s", path)
		}
	}
	if content, err := supplied.Read("src/selected.go"); err != nil || content != "selected" {
		t.Fatalf("selected content: %q, %v", content, err)
	}
	selected, ok := supplied.FactsFor("src/selected.go")
	if !ok || !selected.ImportsAvailable || !selected.DeclarationsAvailable {
		t.Fatalf("required facts missing: %+v", selected)
	}
	if !selected.CallsAvailable || len(selected.Calls) != 1 {
		t.Fatalf("an extension sees the calls built-in rules see: %+v", selected)
	}
	allow, err := rule.NewAllowList()
	if err != nil {
		t.Fatal(err)
	}
	importsOnly, err := conformance.NewFacts(mustRule(t, rule.Spec{
		ID: "test/imports", Type: rule.TypeConsumes, Params: rule.ConsumesParams{Internal: &allow}, Scope: zoneScope(t, "src"),
	}), zones, obs)
	if err != nil {
		t.Fatal(err)
	}
	if narrow, _ := importsOnly.FactsFor("src/selected.go"); narrow.CallsAvailable || len(narrow.Calls) != 0 || narrow.DeclarationsAvailable || len(narrow.Declarations) != 0 {
		t.Fatalf("facts required by another Rule escaped: %+v", narrow)
	}
	if got := supplied.ImportsFor("src/selected.go")[0].TargetZones; !reflect.DeepEqual(got, []rule.ZoneName{"target"}) {
		t.Fatalf("observed import membership = %v", got)
	}
	// Neither a recipient nor the original observation's owner can mutate
	// the value, including nested declaration signature data.
	selected.Imports[0].Path = "changed"
	selected.Declarations[0].Params[0].Name = "changed"
	selected.Declarations[0].Results[0] = "changed"
	observed, _ := obs.FactsFor("src/selected.go")
	observed.Declarations[0].Results[0] = "changed at source"
	again, _ := supplied.FactsFor("src/selected.go")
	if again.Imports[0].Path != "example.test/target" || again.Declarations[0].Params[0].Name != "x" || again.Declarations[0].Results[0] != "int" {
		t.Fatalf("Facts was mutated: %+v", again)
	}
	members := supplied.Zones()
	members["src"][0] = "changed"
	if supplied.Zones()["src"][0] != "src/selected.go" || len(supplied.Zones()["target"]) != 0 {
		t.Fatal("Zone membership was mutated or widened")
	}
}

func TestUnconstructedFactsGrantsNoAccess(t *testing.T) {
	var facts conformance.Facts
	if len(facts.Files()) != 0 || len(facts.Zones()) != 0 {
		t.Fatal("unconstructed value exposes files or Zones")
	}
	if _, ok := facts.FactsFor("any.go"); ok {
		t.Fatal("unconstructed value exposes facts")
	}
	if _, err := facts.Read("any.go"); err == nil {
		t.Fatal("unconstructed value permits reading")
	}
	if _, err := conformance.NewFacts(rule.Rule{}, nil, conformance.Observations{}); err == nil {
		t.Fatal("unconstructed Rule accepted")
	}
}

func TestFactsGatesZonesAndClassesWhenOmittedFromExtensionFacts(t *testing.T) {
	zones := []rule.Zone{mustZone(t, "src", "src/**")}
	langFacts := conformance.LanguageFacts{
		Language: rule.LanguageGo, ImportsAvailable: true, DeclarationsAvailable: true,
		CallsAvailable: true, ResolvedCallsAvailable: true, FieldTypesAvailable: true,
		Imports:      []conformance.Import{{Path: "fmt", Line: 2, Class: conformance.ImportStdlib}},
		Declarations: []conformance.Declaration{{Kind: "func", Name: "Run"}},
		Calls: []conformance.Call{{
			Callee: "Println", Line: 3, Enclosing: "Run",
			Target: conformance.Reference{Resolution: conformance.ResolutionExternal, Package: "fmt", Name: "Println"},
		}},
	}
	obs, err := conformance.NewObservations([]conformance.ObservedFile{{Path: "src/run.go"}}, map[string]conformance.LanguageFacts{
		"src/run.go": langFacts,
	})
	if err != nil {
		t.Fatal(err)
	}
	baseRule := mustRule(t, rule.Spec{
		ID: "test/narrow", Type: rule.TypeExtension,
		Params: rule.ExtensionParams{Uses: "probe"},
		Scope:  zoneScope(t, "src"),
	})

	importsOnlyRule, err := baseRule.WithExtensionFacts([]rule.Fact{rule.FactImports})
	if err != nil {
		t.Fatal(err)
	}
	importsFacts, err := conformance.NewFacts(importsOnlyRule, zones, obs)
	if err != nil {
		t.Fatal(err)
	}
	if files := importsFacts.Files(); len(files) != 0 {
		t.Errorf("Files() without file_tree = %v, want empty", files)
	}
	if z := importsFacts.Zones(); len(z) != 0 {
		t.Errorf("Zones() without file_tree = %v, want empty map", z)
	}
	got, ok := importsFacts.FactsFor("src/run.go")
	if !ok || !got.ImportsAvailable || len(got.Imports) != 1 {
		t.Fatalf("imports should be available: ok=%v %+v", ok, got)
	}
	if got.DeclarationsAvailable || got.CallsAvailable || got.ResolvedCallsAvailable || got.FieldTypesAvailable ||
		len(got.Declarations) != 0 || len(got.Calls) != 0 {
		t.Errorf("undeclared fact classes leaked: %+v", got)
	}

	fileTreeOnlyRule, err := baseRule.WithExtensionFacts([]rule.Fact{rule.FactFileTree})
	if err != nil {
		t.Fatal(err)
	}
	treeFacts, err := conformance.NewFacts(fileTreeOnlyRule, zones, obs)
	if err != nil {
		t.Fatal(err)
	}
	if files := treeFacts.Files(); len(files) != 1 || files[0].Path != "src/run.go" {
		t.Errorf("Files() with file_tree = %v, want [src/run.go]", files)
	}
	if z := treeFacts.Zones(); len(z["src"]) != 1 || z["src"][0] != "src/run.go" {
		t.Errorf("Zones() with file_tree = %v, want src:[src/run.go]", z)
	}
	if imps := treeFacts.ImportsFor("src/run.go"); len(imps) != 0 {
		t.Errorf("ImportsFor without imports = %v, want empty", imps)
	}
	if deps := treeFacts.DependenciesFor("src/run.go"); len(deps) != 0 {
		t.Errorf("DependenciesFor without imports = %v, want empty", deps)
	}
	gotTree, _ := treeFacts.FactsFor("src/run.go")
	if gotTree.ImportsAvailable || len(gotTree.Imports) != 0 {
		t.Errorf("imports leaked without FactImports: %+v", gotTree)
	}
}
