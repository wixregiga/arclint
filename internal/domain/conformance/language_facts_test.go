package conformance_test

import (
	"testing"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
)

func TestLanguageFactsWholeFileFailureInvalidatesAllFacts(t *testing.T) {
	base := conformance.NewLanguageFacts(rule.LanguageGo)
	withPkg := base.WithPackage("ordering")
	if base.Package != "" || withPkg.Package != "ordering" {
		t.Fatalf("WithPackage mutated receiver or lost package: base=%+v withPkg=%+v", base, withPkg)
	}

	withImports := withPkg.WithImports([]conformance.Import{{Path: "fmt", Line: 3}})
	if withPkg.ImportsAvailable || !withImports.ImportsAvailable || len(withImports.Imports) != 1 {
		t.Fatalf("WithImports state invalid: pkg=%+v imports=%+v", withPkg, withImports)
	}

	withDecls := withImports.WithDeclarations([]conformance.Declaration{{Kind: "struct", Name: "Order", Exported: true, StartLine: 5}})
	if withImports.DeclarationsAvailable || !withDecls.DeclarationsAvailable || withDecls.FieldTypesAvailable {
		t.Fatalf("WithDeclarations state invalid: prev=%+v next=%+v", withImports, withDecls)
	}

	withFieldTypes := withDecls.WithFieldTypes([]conformance.Declaration{{Kind: "struct", Name: "Order", Exported: true, StartLine: 5}})
	if withDecls.FieldTypesAvailable || !withFieldTypes.DeclarationsAvailable || !withFieldTypes.FieldTypesAvailable {
		t.Fatalf("WithFieldTypes state invalid: prev=%+v next=%+v", withDecls, withFieldTypes)
	}

	withCalls := withFieldTypes.WithCalls([]conformance.Call{{Callee: "Save", Line: 9}})
	if withFieldTypes.CallsAvailable || !withCalls.CallsAvailable || withCalls.ResolvedCallsAvailable {
		t.Fatalf("WithCalls state invalid: prev=%+v next=%+v", withFieldTypes, withCalls)
	}

	withResolved := withCalls.WithResolvedCalls([]conformance.Call{{Callee: "Save", Line: 9}})
	if withCalls.ResolvedCallsAvailable || !withResolved.CallsAvailable || !withResolved.ResolvedCallsAvailable {
		t.Fatalf("WithResolvedCalls state invalid: prev=%+v next=%+v", withCalls, withResolved)
	}

	withAll := withResolved.WithDeclaredTests([]conformance.DeclaredTest{{Name: "TestOrder", StartLine: 20}})
	if len(withResolved.DeclaredTests) != 0 || len(withAll.DeclaredTests) != 1 {
		t.Fatalf("WithDeclaredTests state invalid: prev=%+v next=%+v", withResolved, withAll)
	}

	for _, f := range []rule.Fact{
		rule.FactImports,
		rule.FactDeclarations,
		rule.FactCalls,
		rule.FactResolvedCalls,
		rule.FactFieldTypes,
	} {
		if !withAll.Supports(f) {
			t.Errorf("withAll.Supports(%s) = false before WithParseFailure, want true", f)
		}
	}

	failed := withAll.WithParseFailure("syntax error")
	if withAll.ParseFailure != "" || failed.ParseFailure != "syntax error" {
		t.Fatalf("WithParseFailure mutated receiver or lost failure: orig=%+v failed=%+v", withAll, failed)
	}
	for _, f := range []rule.Fact{
		rule.FactImports,
		rule.FactDeclarations,
		rule.FactCalls,
		rule.FactResolvedCalls,
		rule.FactFieldTypes,
	} {
		if !withAll.Supports(f) {
			t.Errorf("original withAll.Supports(%s) = false after WithParseFailure", f)
		}
		if failed.Supports(f) {
			t.Errorf("failed.Supports(%s) = true after WithParseFailure, want false", f)
		}
	}
}

func TestLanguageFactsUnavailableDeclarationsPreserveImports(t *testing.T) {
	facts := conformance.NewLanguageFacts(rule.LanguageTypeScript).WithImports([]conformance.Import{
		{Path: "node:fs", Line: 1, Class: conformance.ImportStdlib},
	})
	if facts.ParseFailure != "" {
		t.Fatalf("ParseFailure = %q, want empty", facts.ParseFailure)
	}
	if !facts.Supports(rule.FactImports) {
		t.Fatal("Supports(FactImports) = false, want true")
	}
	for _, f := range []rule.Fact{
		rule.FactDeclarations,
		rule.FactCalls,
		rule.FactResolvedCalls,
		rule.FactFieldTypes,
	} {
		if facts.Supports(f) {
			t.Errorf("Supports(%s) = true, want false when declarations and calls were not supplied", f)
		}
	}

	obs, err := conformance.NewObservations([]conformance.ObservedFile{{Path: "src/app.ts"}}, map[string]conformance.LanguageFacts{
		"src/app.ts": facts,
	})
	if err != nil {
		t.Fatalf("NewObservations: %v", err)
	}
	got, ok := obs.FactsFor("src/app.ts")
	if !ok || got.ParseFailure != "" || !got.Supports(rule.FactImports) || got.Supports(rule.FactDeclarations) || got.Supports(rule.FactCalls) {
		t.Fatalf("FactsFor(src/app.ts) = %+v (ok=%v), want empty ParseFailure with imports supported and declarations/calls unavailable", got, ok)
	}
}
