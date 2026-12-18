package vocab_test

import (
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func withUseCases(useCases ...vocab.UseCase) ([]vocab.BoundedContext, []vocab.ContextRelation) {
	contexts, relations := ticketing()
	contexts[0].UseCases = useCases
	return contexts, relations
}

func TestUseCaseIsATermOfItsContext(t *testing.T) {
	contexts, relations := withUseCases(vocab.UseCase{
		Name: "ConfirmOrder", Definition: "The customer confirms the order.",
		StartedBy: "customer", DecidedBy: "Pricing", Changes: []string{"Order"},
	})
	lang, err := vocab.NewUbiquitousLanguage("boxoffice", "", contexts, relations)
	if err != nil {
		t.Fatalf("NewUbiquitousLanguage: %v", err)
	}
	sales, _ := lang.Context("sales")
	u, ok := sales.UseCase("ConfirmOrder")
	if !ok || u.DecidedBy != "Pricing" || strings.Join(u.Changes, ",") != "Order" {
		t.Fatalf("use case = %+v, found %v", u, ok)
	}
	term, ok := sales.Term("ConfirmOrder")
	if !ok || term.Concept != vocab.ConceptUseCase || term.Definition != u.Definition {
		t.Errorf("term = %+v, found %v; want the use case recorded as a term of sales", term, ok)
	}
	if got := lang.Counts().UseCases; got != 1 {
		t.Errorf("Counts().UseCases = %d, want 1", got)
	}
}

func TestUseCaseChangesAndReadsItsOwnAggregates(t *testing.T) {
	const id = "usecase/changes-and-reads-its-own-aggregates"
	for _, tc := range []struct {
		name string
		uc   vocab.UseCase
		want string
	}{
		{
			"member entity",
			vocab.UseCase{Name: "U", Definition: "d", Changes: []string{"OrderLine"}},
			`use case "U" lists "OrderLine" under changes, which is recorded as an entity of Order`,
		},
		{
			"value object",
			vocab.UseCase{Name: "U", Definition: "d", Reads: []string{"Money"}},
			`use case "U" lists "Money" under reads, which is recorded as a value object`,
		},
		{
			"other context",
			vocab.UseCase{Name: "U", Definition: "d", Reads: []string{"Event"}},
			`use case "U" lists "Event" under reads, which is not an aggregate of context "sales"`,
		},
		{
			"listed twice",
			vocab.UseCase{Name: "U", Definition: "d", Changes: []string{"Order"}, Reads: []string{"Order"}},
			`use case "U" lists "Order" under changes and again under reads`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			contexts, relations := withUseCases(tc.uc)
			_, err := vocab.NewUbiquitousLanguage("boxoffice", "", contexts, relations)
			if err == nil || !strings.Contains(err.Error(), id) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want %s and %q", err, id, tc.want)
			}
		})
	}
}

func TestUseCaseDecidedByItsOwnService(t *testing.T) {
	const id = "usecase/decided-by-its-own-service"
	contexts, relations := withUseCases(vocab.UseCase{Name: "U", Definition: "d", DecidedBy: "Order"})
	_, err := vocab.NewUbiquitousLanguage("boxoffice", "", contexts, relations)
	want := `use case "U" is decided by "Order", which is not a domain service of context "sales"`
	if err == nil || !strings.Contains(err.Error(), id) || !strings.Contains(err.Error(), want) {
		t.Fatalf("err = %v, want %s and %q", err, id, want)
	}
}

func TestUseCaseCarriesADefinitionAndOneMeaning(t *testing.T) {
	for _, tc := range []struct {
		uc   vocab.UseCase
		want string
	}{
		{vocab.UseCase{Name: "U"}, `use case "U" carries no definition`},
		{vocab.UseCase{Name: "Pricing", Definition: "d"}, `"Pricing" is recorded as a service and again as a use case`},
	} {
		contexts, relations := withUseCases(tc.uc)
		_, err := vocab.NewUbiquitousLanguage("boxoffice", "", contexts, relations)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("err = %v, want %q", err, tc.want)
		}
	}
}

func TestDefineUseCase(t *testing.T) {
	lang := mustTicketing(t)
	at := vocab.Locator{Context: "sales", Name: "ConfirmOrder"}
	_, _, err := lang.Define(vocab.ConceptUseCase, at, vocab.Change{SetChanges: true, Changes: []string{"Order"}})
	if err == nil || !strings.Contains(err.Error(), "needs definition") {
		t.Fatalf("without a definition: err = %v", err)
	}
	next, res, err := lang.Define(vocab.ConceptUseCase, at, vocab.Change{
		SetDefinition: true, Definition: "The customer confirms the order.",
		SetStartedBy: true, StartedBy: "customer",
		SetDecidedBy: true, DecidedBy: "Pricing",
		SetChanges: true, Changes: []string{"Order"},
	})
	if err != nil || res.Outcome != vocab.OutcomeCreated || res.Concept != vocab.ConceptUseCase {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	next, res, err = next.Define(vocab.ConceptUseCase, at, vocab.Change{SetDecidedBy: true})
	if err != nil || strings.Join(res.Changed, ",") != "decided_by" {
		t.Fatalf("clearing decided_by: res = %+v, err = %v", res, err)
	}
	_, _, err = next.Define(vocab.ConceptUseCase, at, vocab.Change{SetReads: true, Reads: []string{"Event"}})
	if err == nil || !strings.Contains(err.Error(), "usecase/changes-and-reads-its-own-aggregates") {
		t.Fatalf("reads an aggregate of another context: err = %v", err)
	}
	_, _, err = next.Define(vocab.ConceptUseCase, at, vocab.Change{SetStatement: true, Statement: "x"})
	if err == nil || !strings.Contains(err.Error(), "records no statement") {
		t.Fatalf("a rule on a use case: err = %v", err)
	}
	sales, _ := next.Context("sales")
	u, _ := sales.UseCase("ConfirmOrder")
	if u.DecidedBy != "" || u.StartedBy != "customer" || strings.Join(u.Changes, ",") != "Order" {
		t.Errorf("use case = %+v", u)
	}
}

func TestRemovingANamedTermIsRefusedWhileAUseCaseNamesIt(t *testing.T) {
	contexts, relations := withUseCases(vocab.UseCase{
		Name: "ConfirmOrder", Definition: "The customer confirms the order.",
		DecidedBy: "Pricing", Changes: []string{"Order"},
	})
	lang, err := vocab.NewUbiquitousLanguage("boxoffice", "", contexts, relations)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		concept vocab.Concept
		name    string
		want    string
	}{
		{vocab.ConceptDomainService, "Pricing", `usecase/decided-by-its-own-service: use case "ConfirmOrder" is decided by "Pricing", which is not a domain service of context "sales"`},
		{vocab.ConceptAggregate, "Order", `usecase/changes-and-reads-its-own-aggregates: use case "ConfirmOrder" lists "Order" under changes, which is not an aggregate of context "sales"`},
	} {
		_, _, err := lang.Remove(c.concept, vocab.Locator{Context: "sales", Name: c.name})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("remove %s %s: err = %v, want %q", c.concept, c.name, err, c.want)
		}
	}
	sales, _ := lang.Context("sales")
	if u, _ := sales.UseCase("ConfirmOrder"); u.DecidedBy != "Pricing" || len(u.Changes) != 1 {
		t.Fatalf("a refused removal changed the use case: %+v", u)
	}
	next, _, err := lang.Remove(vocab.ConceptUseCase, vocab.Locator{Context: "sales", Name: "ConfirmOrder"})
	if err != nil {
		t.Fatal(err)
	}
	if next.Counts().UseCases != 0 {
		t.Error("use case still recorded")
	}
}

func TestUseCaseDefinitionWithinWordLimit(t *testing.T) {
	lang := mustTicketing(t)
	long := strings.Repeat("word ", 41)
	_, _, err := lang.Define(vocab.ConceptUseCase, vocab.Locator{Context: "sales", Name: "ConfirmOrder"}, def(long))
	if err == nil || !strings.Contains(err.Error(), `use case "ConfirmOrder"`) {
		t.Fatalf("err = %v", err)
	}
}
