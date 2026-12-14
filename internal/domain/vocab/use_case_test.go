package vocab_test

import (
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// withUseCases returns the ticketing domain with the use cases given
// recorded in its sales context.
func withUseCases(useCases ...vocab.UseCase) ([]vocab.BoundedContext, []vocab.ContextRelation) {
	contexts, relations := ticketing()
	contexts[0].UseCases = useCases
	return contexts, relations
}

// A use case names recorded aggregates and one recorded domain service
// of its own context; the loader admits it and keeps it apart from the
// model's terms.
func TestUseCaseNamingRecordedTermsIsAdmitted(t *testing.T) {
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
	if _, isTerm := sales.Term("ConfirmOrder"); isTerm {
		t.Error("a use case is not a term of the model")
	}
	if got := lang.Counts().UseCases; got != 1 {
		t.Errorf("Counts().UseCases = %d, want 1", got)
	}
}

// The loader refuses a use case that names anything but an aggregate of
// its own context under changes or reads, lists one aggregate twice, is
// decided by anything but a domain service of its context, or carries
// no definition; and a use case's name has one meaning in its context.
func TestUseCaseLoaderInvariants(t *testing.T) {
	for _, tc := range []struct {
		name string
		uc   vocab.UseCase
		want string
	}{
		{"member entity", vocab.UseCase{Name: "U", Definition: "d", Changes: []string{"OrderLine"}},
			`use case "U" lists "OrderLine" under changes, which is recorded as an entity of Order; a use case names aggregates only`},
		{"value object", vocab.UseCase{Name: "U", Definition: "d", Reads: []string{"Money"}},
			`use case "U" lists "Money" under reads, which is recorded as a value_object`},
		{"other context", vocab.UseCase{Name: "U", Definition: "d", Reads: []string{"Event"}},
			`use case "U" lists "Event" under reads, which is not an aggregate of the context`},
		{"listed twice", vocab.UseCase{Name: "U", Definition: "d", Changes: []string{"Order"}, Reads: []string{"Order"}},
			`use case "U" lists aggregate "Order" under changes and again under reads`},
		{"decided by an aggregate", vocab.UseCase{Name: "U", Definition: "d", DecidedBy: "Order"},
			`use case "U" is decided by "Order", which is not a domain service of the context`},
		{"no definition", vocab.UseCase{Name: "U"}, `use case "U" carries no definition`},
		{"name of a term", vocab.UseCase{Name: "Pricing", Definition: "d"},
			`"Pricing" is recorded as a service and again as a use case`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			contexts, relations := withUseCases(tc.uc)
			_, err := vocab.NewUbiquitousLanguage("boxoffice", "", contexts, relations)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
		})
	}
}

// Define records a use case with its definition and the terms it names,
// changes only the properties passed, and refuses one whose names the
// context does not record as an aggregate or a service.
func TestDefineUseCase(t *testing.T) {
	lang := mustTicketing(t)
	at := vocab.Locator{Context: "sales", Name: "ConfirmOrder"}
	_, _, err := lang.Define(vocab.ConceptApplicationService, at, vocab.Change{SetChanges: true, Changes: []string{"Order"}})
	if err == nil || !strings.Contains(err.Error(), "needs definition") {
		t.Fatalf("without a definition: err = %v", err)
	}
	next, res, err := lang.Define(vocab.ConceptApplicationService, at, vocab.Change{
		SetDefinition: true, Definition: "The customer confirms the order.",
		SetStartedBy: true, StartedBy: "customer",
		SetDecidedBy: true, DecidedBy: "Pricing",
		SetChanges: true, Changes: []string{"Order"},
	})
	if err != nil || res.Outcome != vocab.OutcomeCreated || res.Concept != vocab.ConceptApplicationService {
		t.Fatalf("res = %+v, err = %v", res, err)
	}
	next, res, err = next.Define(vocab.ConceptApplicationService, at, vocab.Change{SetDecidedBy: true})
	if err != nil || strings.Join(res.Changed, ",") != "decided_by" {
		t.Fatalf("clearing decided_by: res = %+v, err = %v", res, err)
	}
	_, _, err = next.Define(vocab.ConceptApplicationService, at, vocab.Change{SetReads: true, Reads: []string{"Event"}})
	if err == nil || !strings.Contains(err.Error(), "application_service/names-recorded-terms") {
		t.Fatalf("reads an aggregate of another context: err = %v", err)
	}
	_, _, err = next.Define(vocab.ConceptApplicationService, at, vocab.Change{SetStatement: true, Statement: "x"})
	if err == nil || !strings.Contains(err.Error(), "records no statement") {
		t.Fatalf("a rule on a use case: err = %v", err)
	}
	sales, _ := next.Context("sales")
	u, _ := sales.UseCase("ConfirmOrder")
	if u.DecidedBy != "" || u.StartedBy != "customer" || strings.Join(u.Changes, ",") != "Order" {
		t.Errorf("use case = %+v", u)
	}
}

// Removing an aggregate or a domain service a use case names leaves the
// use case recorded without the name, and says so; removing the use
// case removes only it.
func TestRemoveKeepsUseCasesConsistent(t *testing.T) {
	contexts, relations := withUseCases(vocab.UseCase{
		Name: "ConfirmOrder", Definition: "The customer confirms the order.",
		DecidedBy: "Pricing", Changes: []string{"Order"},
	})
	lang, err := vocab.NewUbiquitousLanguage("boxoffice", "", contexts, relations)
	if err != nil {
		t.Fatal(err)
	}
	next, res, err := lang.Remove(vocab.ConceptDomainService, vocab.Locator{Context: "sales", Name: "Pricing"})
	if err != nil || !strings.Contains(strings.Join(res.Also, "\n"), "use case ConfirmOrder no longer names what decides for it") {
		t.Fatalf("remove service: res = %+v, err = %v", res, err)
	}
	next, res, err = next.Remove(vocab.ConceptAggregate, vocab.Locator{Context: "sales", Name: "Order"})
	if err != nil || !strings.Contains(strings.Join(res.Also, "\n"), "use case ConfirmOrder no longer names Order") {
		t.Fatalf("remove aggregate: res = %+v, err = %v", res, err)
	}
	sales, _ := next.Context("sales")
	u, ok := sales.UseCase("ConfirmOrder")
	if !ok || u.DecidedBy != "" || len(u.Changes) != 0 {
		t.Fatalf("use case = %+v, found %v", u, ok)
	}
	next, _, err = next.Remove(vocab.ConceptApplicationService, vocab.Locator{Context: "sales", Name: "ConfirmOrder"})
	if err != nil {
		t.Fatal(err)
	}
	if next.Counts().UseCases != 0 {
		t.Error("use case still recorded")
	}
}

// A use case's definition is bounded like every other definition.
func TestUseCaseDefinitionWithinWordLimit(t *testing.T) {
	lang := mustTicketing(t)
	long := strings.Repeat("word ", 41)
	_, _, err := lang.Define(vocab.ConceptApplicationService, vocab.Locator{Context: "sales", Name: "ConfirmOrder"}, def(long))
	if err == nil || !strings.Contains(err.Error(), "application service \"ConfirmOrder\"") {
		t.Fatalf("err = %v", err)
	}
}
