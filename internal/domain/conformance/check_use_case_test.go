package conformance_test

import (
	"fmt"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// useCaseLanguage records one context whose use cases exercise both
// file-only rules: PlaceOrder changes one aggregate that records a
// repository, MergeCarts changes two, and ShowCatalog reads one that
// records none.
func useCaseLanguage(t *testing.T) vocab.UbiquitousLanguage {
	t.Helper()
	knowledge, err := newRecordedLanguage("p", "", []vocab.BoundedContext{
		{
			Name: "ordering", Definition: "d", Line: 1,
			Aggregates: []vocab.Aggregate{
				{Name: "Order", Definition: "d", Identity: "OrderID", Repository: "Orders", Line: 3},
				{Name: "Cart", Definition: "d", Identity: "CartID", Repository: "Carts", Line: 5},
				{Name: "Catalog", Definition: "d", Identity: "CatalogID", Line: 7},
			},
			UseCases: []vocab.UseCase{
				{Name: "PlaceOrder", Definition: "d", Changes: []string{"Order"}, Reads: []string{"Cart"}, Line: 10},
				{Name: "MergeCarts", Definition: "d", Changes: []string{"Cart", "Order"}, Line: 12},
				{Name: "ShowCatalog", Definition: "d", Reads: []string{"Catalog"}, Line: 14},
			},
		},
		{Name: "billing", Definition: "d", Line: 20},
	}, nil)
	if err != nil {
		t.Fatalf("newRecordedLanguage: %v", err)
	}
	return knowledge
}

// A use case changes at most one aggregate. One that changes several is
// a warning anchored at its recording that asks whether the rule
// joining them is a true invariant; the rule reads the record alone.
func TestUseCaseChangingSeveralAggregatesIsAWarning(t *testing.T) {
	id := "application_service/changes-one-aggregate"
	r := builtInRule(t, id)
	if r.Severity() != rule.SeverityWarning {
		t.Fatalf("severity %s, want %s", r.Severity(), rule.SeverityWarning)
	}
	a := runOne(t, r, nil, nil, map[string]conformance.LanguageFacts{}, useCaseLanguage(t))
	outcomes := outcomesOf(a)
	for ctx, want := range map[string]conformance.Outcome{
		"ordering": conformance.OutcomeViolates,
		"billing":  conformance.OutcomeConforms,
	} {
		if got := outcomes[id+"|context:"+ctx]; got != want {
			t.Errorf("context %s: outcome %s, want %s", ctx, got, want)
		}
	}
	vs := a.Violations()
	if len(vs) != 1 {
		t.Fatalf("violations = %d, want 1: %v", len(vs), anchorsOf(a)[id])
	}
	v := vs[0]
	if got := fmt.Sprintf("%s:%d", v.Path(), v.Line()); got != testRecording+":12" {
		t.Errorf("anchor %s, want %s:12", got, testRecording)
	}
	if want := "use case MergeCarts of context ordering changes 2 aggregates (Cart, Order) in one run; one transaction changes one aggregate"; v.Message() != want {
		t.Errorf("message:\n got %q\nwant %q", v.Message(), want)
	}
	if v.FailsGate() {
		t.Errorf("a warning fails the gate")
	}
}

// Every aggregate a recorded use case changes or reads records a
// repository. An aggregate without one is an error anchored at the use
// case that loads it; the rule reads the record alone.
func TestUseCaseLoadingAnAggregateWithoutRepositoryIsAFinding(t *testing.T) {
	id := "application_service/aggregates-it-uses-have-repositories"
	r := builtInRule(t, id)
	if r.Severity() != rule.SeverityError {
		t.Fatalf("severity %s, want %s", r.Severity(), rule.SeverityError)
	}
	a := runOne(t, r, nil, nil, map[string]conformance.LanguageFacts{}, useCaseLanguage(t))
	vs := a.Violations()
	if len(vs) != 1 {
		t.Fatalf("violations = %d, want 1: %v", len(vs), anchorsOf(a)[id])
	}
	v := vs[0]
	if got := fmt.Sprintf("%s:%d", v.Path(), v.Line()); got != testRecording+":14" {
		t.Errorf("anchor %s, want %s:14", got, testRecording)
	}
	if want := "use case ShowCatalog of context ordering loads aggregate Catalog, which records no repository"; v.Message() != want {
		t.Errorf("message:\n got %q\nwant %q", v.Message(), want)
	}
	if want := "record the repository of Catalog: arclint domain define aggregate Catalog --repository <name> --context ordering"; v.Remediation() != want {
		t.Errorf("remediation:\n got %q\nwant %q", v.Remediation(), want)
	}
	if !v.FailsGate() {
		t.Errorf("an active error does not fail the gate")
	}
}
