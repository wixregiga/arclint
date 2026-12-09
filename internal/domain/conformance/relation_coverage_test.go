package conformance_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func TestCodeLessContextRelationsEmitCoverageAndNotViolations(t *testing.T) {
	knowledge, err := newRecordedLanguage("shop", "", []vocab.BoundedContext{
		{Name: "external_upstream", Definition: "External upstream product outside this repo.", Line: 2},
		{Name: "external_peer", Definition: "Second external product outside this repo.", Line: 4},
		{
			Name:       "core",
			Definition: "Core domain translating upstream concepts.",
			Line:       6,
			Aggregates: []vocab.Aggregate{{Name: "Order", Definition: "An order.", Identity: "OrderID", Line: 8}},
		},
		{Name: "external_downstream", Definition: "External downstream consumer outside this repo.", Line: 12},
	}, []vocab.ContextRelation{
		{From: "external_upstream", To: "core", Kind: vocab.RelationAnticorruptionLayer, Line: 15},
		{From: "core", To: "external_downstream", Kind: vocab.RelationCustomerSupplier, Line: 17},
		{From: "external_upstream", To: "external_peer", Kind: vocab.RelationConformist, Line: 19},
	})
	if err != nil {
		t.Fatalf("newRecordedLanguage: %v", err)
	}
	zones := []rule.Zone{mustZone(t, "core", "internal/core/**")}
	files := observed("internal/core/order.go")
	facts := map[string]conformance.LanguageFacts{
		"internal/core/order.go": {
			Language: rule.LanguageGo, Package: "core",
			ImportsAvailable: true, DeclarationsAvailable: true,
			Declarations: []conformance.Declaration{
				{Kind: "struct", Name: "Order", Exported: true, StartLine: 5},
			},
		},
	}

	r := builtInRule(t, conformance.RelationCoverageRuleID)
	a := runOne(t, r, zones, files, facts, knowledge)

	if len(a.ActiveViolations()) != 0 {
		t.Fatalf("code-less external contexts produced violations: %+v", a.ActiveViolations())
	}

	outcomes := outcomesOf(a)
	for _, tc := range []struct {
		context string
		want    conformance.Outcome
	}{
		{"external_upstream", conformance.OutcomeNotApplicable},
		{"external_peer", conformance.OutcomeNotApplicable},
		{"external_downstream", conformance.OutcomeNotApplicable},
		{"core", conformance.OutcomeConforms},
	} {
		if got := outcomes[conformance.RelationCoverageRuleID+"|context:"+tc.context]; got != tc.want {
			t.Errorf("context %s outcome = %s, want %s", tc.context, got, tc.want)
		}
	}

	wantMessages := []string{
		"relation core -> external_downstream (customer_supplier) is not evaluated: context external_downstream holds no code in this repository",
		"relation external_upstream -> core (anticorruption_layer) is not evaluated: context external_upstream holds no code in this repository",
		"relation external_upstream -> external_peer (conformist) is not evaluated: contexts external_upstream and external_peer hold no code in this repository",
	}
	var gotMessages []string
	for _, d := range a.Diagnostics() {
		if d.Kind() == conformance.DiagnosticCoverage && d.RuleID() == conformance.RelationCoverageRuleID {
			gotMessages = append(gotMessages, d.Message())
		}
	}
	if !reflect.DeepEqual(gotMessages, wantMessages) {
		t.Errorf("coverage diagnostics:\n got %q\nwant %q", gotMessages, wantMessages)
	}

	wantCodeLess := []string{"external_downstream", "external_peer", "external_upstream"}
	if got := a.CodeLessContexts(); !reflect.DeepEqual(got, wantCodeLess) {
		t.Errorf("CodeLessContexts() = %v, want %v", got, wantCodeLess)
	}
	if !a.ContextHoldsNoCode("external_upstream") || a.ContextHoldsNoCode("core") {
		t.Errorf("ContextHoldsNoCode mismatch: upstream=%v core=%v",
			a.ContextHoldsNoCode("external_upstream"), a.ContextHoldsNoCode("core"))
	}

	urs := a.UnevaluatedRelations()
	if len(urs) != 3 {
		t.Fatalf("UnevaluatedRelations() = %+v, want 3", urs)
	}
	// Defensive copies on Assessment and UnevaluatedRelation slices.
	gotMissing := urs[0].MissingContexts()
	gotMissing[0] = "mutated"
	if a.UnevaluatedRelations()[0].MissingContexts()[0] == "mutated" {
		t.Error("Assessment.UnevaluatedRelations mutated internal slice")
	}

	obs, err := conformance.NewObservations(files, facts)
	if err != nil {
		t.Fatal(err)
	}
	inspFacts, err := conformance.NewInspectionFacts(zones, obs, rule.FactFileTree, rule.FactDeclarations)
	if err != nil {
		t.Fatal(err)
	}
	carriers, err := conformance.NewCarriers(inspFacts, knowledge)
	if err != nil {
		t.Fatal(err)
	}
	if !carriers.ContextHoldsNoCode("external_upstream") || carriers.ContextHoldsNoCode("core") {
		t.Errorf("Carriers.ContextHoldsNoCode mismatch")
	}
	if got := carriers.UnevaluatedRelations(); !reflect.DeepEqual(got, a.UnevaluatedRelations()) {
		t.Errorf("Carriers.UnevaluatedRelations() = %+v, want %+v", got, a.UnevaluatedRelations())
	}
}

func TestCodeHoldingRelationsBehaveUnchanged(t *testing.T) {
	knowledge, err := newRecordedLanguage("shop", "", []vocab.BoundedContext{
		{Name: "catalog", Definition: "Catalog.", Line: 1},
		{Name: "ordering", Definition: "Ordering.", Line: 2},
	}, []vocab.ContextRelation{
		{From: "catalog", To: "ordering", Kind: vocab.RelationConformist, Line: 5},
	})
	if err != nil {
		t.Fatal(err)
	}
	zones := []rule.Zone{mustZone(t, "catalog", "internal/catalog/**"), mustZone(t, "ordering", "internal/ordering/**")}
	files := observed("internal/catalog/item.go", "internal/ordering/order.go")
	r := builtInRule(t, conformance.RelationCoverageRuleID)

	// Valid direction: downstream ordering imports upstream catalog.
	cleanFacts := map[string]conformance.LanguageFacts{
		"internal/catalog/item.go": {Language: rule.LanguageGo, ImportsAvailable: true, DeclarationsAvailable: true},
		"internal/ordering/order.go": {
			Language: rule.LanguageGo, ImportsAvailable: true, DeclarationsAvailable: true,
			Imports: []conformance.Import{{Path: "example.com/shop/internal/catalog", Line: 3, Class: conformance.ImportInternal, TargetDir: "internal/catalog"}},
		},
	}
	clean := runOne(t, r, zones, files, cleanFacts, knowledge)
	if len(clean.ActiveViolations()) != 0 || len(clean.UnevaluatedRelations()) != 0 || len(clean.CodeLessContexts()) != 0 {
		t.Fatalf("clean code-holding relation unexpected state: violations=%v uneval=%v codeless=%v",
			clean.ActiveViolations(), clean.UnevaluatedRelations(), clean.CodeLessContexts())
	}
	for _, d := range clean.Diagnostics() {
		if d.RuleID() == conformance.RelationCoverageRuleID {
			t.Errorf("unexpected coverage diagnostic on code-holding relation: %+v", d)
		}
	}

	// Reverse direction: upstream catalog imports downstream ordering -> Violation, no coverage gap.
	badFacts := map[string]conformance.LanguageFacts{
		"internal/catalog/item.go": {
			Language: rule.LanguageGo, ImportsAvailable: true, DeclarationsAvailable: true,
			Imports: []conformance.Import{{Path: "example.com/shop/internal/ordering", Line: 4, Class: conformance.ImportInternal, TargetDir: "internal/ordering"}},
		},
		"internal/ordering/order.go": {Language: rule.LanguageGo, ImportsAvailable: true, DeclarationsAvailable: true},
	}
	bad := runOne(t, r, zones, files, badFacts, knowledge)
	if got := anchorsOf(bad)[conformance.RelationCoverageRuleID]; strings.Join(got, ",") != "internal/catalog/item.go:4" {
		t.Errorf("reverse import violations = %v, want internal/catalog/item.go:4", got)
	}
	if len(bad.UnevaluatedRelations()) != 0 {
		t.Errorf("code-holding violation produced unevaluated relation: %+v", bad.UnevaluatedRelations())
	}
}

func TestCodeLessDistinguishesEmptyZoneFromUnsupportedOrExcluded(t *testing.T) {
	knowledge, err := newRecordedLanguage("shop", "", []vocab.BoundedContext{
		{Name: "empty_zone", Definition: "Zone with zero files.", Line: 1},
		{Name: "unobserved_lang", Definition: "Zone with non-analyzed files.", Line: 2},
		{Name: "excluded_ctx", Definition: "Zone whose files were excluded from the rule.", Line: 3},
		{Name: "core", Definition: "Core.", Line: 4},
	}, []vocab.ContextRelation{
		{From: "empty_zone", To: "core", Kind: vocab.RelationConformist, Line: 6},
		{From: "unobserved_lang", To: "core", Kind: vocab.RelationConformist, Line: 7},
		{From: "excluded_ctx", To: "core", Kind: vocab.RelationConformist, Line: 8},
	})
	if err != nil {
		t.Fatal(err)
	}
	zones := []rule.Zone{
		mustZone(t, "empty_zone", "internal/empty/**"),
		mustZone(t, "unobserved_lang", "internal/ruby/**"),
		mustZone(t, "excluded_ctx", "internal/excluded/**"),
		mustZone(t, "core", "internal/core/**"),
	}
	files := observed("internal/ruby/model.rb", "internal/excluded/ext.go", "internal/core/core.go")
	facts := map[string]conformance.LanguageFacts{
		"internal/excluded/ext.go": {Language: rule.LanguageGo, ImportsAvailable: true, DeclarationsAvailable: true},
		"internal/core/core.go":    {Language: rule.LanguageGo, ImportsAvailable: true, DeclarationsAvailable: true},
	}
	exGlob, err := rule.NewGlob("internal/excluded/**")
	if err != nil {
		t.Fatal(err)
	}
	ex, err := rule.NewExclusion([]rule.Glob{exGlob}, nil, "excluded for test")
	if err != nil {
		t.Fatal(err)
	}
	r, err := builtInRule(t, conformance.RelationCoverageRuleID).Exclude(ex)
	if err != nil {
		t.Fatal(err)
	}
	a := runOne(t, r, zones, files, facts, knowledge)

	outcomes := outcomesOf(a)
	if outcomes[conformance.RelationCoverageRuleID+"|context:unobserved_lang"] != conformance.OutcomeUnsupported {
		t.Errorf("unobserved_lang outcome = %s, want unsupported", outcomes[conformance.RelationCoverageRuleID+"|context:unobserved_lang"])
	}
	if outcomes[conformance.RelationCoverageRuleID+"|context:excluded_ctx"] != conformance.OutcomeNotApplicable {
		t.Errorf("excluded_ctx outcome = %s, want not_applicable", outcomes[conformance.RelationCoverageRuleID+"|context:excluded_ctx"])
	}
	if !a.ContextHoldsNoCode("empty_zone") {
		t.Error("empty_zone with 0 matched files should hold no code")
	}
	if a.ContextHoldsNoCode("unobserved_lang") || a.ContextHoldsNoCode("excluded_ctx") {
		t.Errorf("unobserved_lang or excluded_ctx falsely marked code-less: %v", a.CodeLessContexts())
	}
	if len(a.UnevaluatedRelations()) != 1 || a.UnevaluatedRelations()[0].From() != "empty_zone" {
		t.Errorf("UnevaluatedRelations() = %+v, want only empty_zone", a.UnevaluatedRelations())
	}
}

func TestCodeLessNotReportedWhenDeclarationsWereNotObserved(t *testing.T) {
	knowledge, err := newRecordedLanguage("shop", "", []vocab.BoundedContext{
		{
			Name:       "ordering",
			Definition: "Ordering.",
			Aggregates: []vocab.Aggregate{{Name: "Order", Definition: "Order.", Identity: "OrderID"}},
		},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	r := builtInRule(t, "aggregate/protects-an-invariant")
	a := runOne(t, r, nil, observed("order.go"), map[string]conformance.LanguageFacts{
		"order.go": {Language: rule.LanguageGo}, // DeclarationsAvailable is false
	}, knowledge)
	if a.ContextHoldsNoCode("ordering") {
		t.Errorf("ordering falsely marked code-less when declarations were not observed: %v", a.CodeLessContexts())
	}
}

func TestNewUnevaluatedRelationEnforcesInvariants(t *testing.T) {
	t.Run("validates endpoints, kind, and missing contexts", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			from    string
			to      string
			kind    vocab.RelationKind
			missing []string
		}{
			{"blank from", "  ", "core", vocab.RelationConformist, []string{"core"}},
			{"blank to", "upstream", "\t", vocab.RelationConformist, []string{"upstream"}},
			{"invalid kind", "upstream", "core", vocab.RelationKind("unknown"), []string{"upstream"}},
			{"empty missing", "upstream", "core", vocab.RelationConformist, nil},
			{"context outside relation", "upstream", "core", vocab.RelationConformist, []string{"other"}},
			{"blank missing beside valid", "upstream", "core", vocab.RelationConformist, []string{"upstream", ""}},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if got, err := conformance.NewUnevaluatedRelation(tc.from, tc.to, tc.kind, tc.missing); err == nil {
					t.Fatalf("expected error, got %+v", got)
				}
			})
		}
	})

	t.Run("deduplicates, orders upstream then downstream, and isolates slices", func(t *testing.T) {
		input := []string{"core", "upstream", "core"}
		ur, err := conformance.NewUnevaluatedRelation("upstream", "core", vocab.RelationConformist, input)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		input[0] = "tampered"

		if ur.From() != "upstream" || ur.To() != "core" || ur.Kind() != vocab.RelationConformist {
			t.Fatalf("unexpected fields: from=%q to=%q kind=%q", ur.From(), ur.To(), ur.Kind())
		}
		wantMissing := []string{"upstream", "core"}
		if got := ur.MissingContexts(); !reflect.DeepEqual(got, wantMissing) {
			t.Fatalf("MissingContexts() = %v, want %v", got, wantMissing)
		}
		got := ur.MissingContexts()
		got[0] = "mutated"
		if !reflect.DeepEqual(ur.MissingContexts(), wantMissing) {
			t.Fatalf("MissingContexts() was mutated through returned slice: %v", ur.MissingContexts())
		}
		wantMsg := "relation upstream -> core (conformist) is not evaluated: contexts upstream and core hold no code in this repository"
		if ur.Message() != wantMsg {
			t.Errorf("Message() = %q, want %q", ur.Message(), wantMsg)
		}

		downstreamOnly, err := conformance.NewUnevaluatedRelation("core", "downstream", vocab.RelationCustomerSupplier, []string{"downstream"})
		if err != nil {
			t.Fatalf("downstream-only error: %v", err)
		}
		if got := downstreamOnly.Message(); got != "relation core -> downstream (customer_supplier) is not evaluated: context downstream holds no code in this repository" {
			t.Errorf("downstream-only Message() = %q", got)
		}

		selfRel, err := conformance.NewUnevaluatedRelation("ext", "ext", vocab.RelationPartnership, []string{"ext", "ext"})
		if err != nil {
			t.Fatalf("self-relation error: %v", err)
		}
		if !reflect.DeepEqual(selfRel.MissingContexts(), []string{"ext"}) {
			t.Errorf("self-relation MissingContexts() = %v, want [ext]", selfRel.MissingContexts())
		}
		if got := selfRel.Message(); got != "relation ext -> ext (partnership) is not evaluated: context ext holds no code in this repository" {
			t.Errorf("self-relation Message() = %q", got)
		}
	})
}
