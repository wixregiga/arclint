package yamlvocab_test

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

const withUseCases = `version: 1
project: ticketing
contexts:
  sales:
    definition: Selling seats for events.
    aggregates:
      Order:
        definition: A customer's purchase of seats.
        identity: OrderID
        repository: Orders
      Cart:
        definition: The seats a customer holds before ordering.
        identity: CartID
    services:
      Pricing:
        definition: Prices an order against the event's tiers.
    use_cases:
      # Ordering starts here.
      PlaceOrder:
        definition: The customer turns a cart into an order.
        started_by: customer
        decided_by: Pricing
        changes: [Order]
        reads: [Cart]
`

// A use case is read with every property it records and the line it is
// written on.
func TestLoadReadsUseCases(t *testing.T) {
	lang := load(t, withUseCases)
	sales, _ := lang.Context("sales")
	u, ok := sales.UseCase("PlaceOrder")
	if !ok {
		t.Fatal("use case not read")
	}
	want := vocab.UseCase{
		Name: "PlaceOrder", Definition: "The customer turns a cart into an order.", StartedBy: "customer",
		DecidedBy: "Pricing", Changes: []string{"Order"}, Reads: []string{"Cart"}, Line: 19,
	}
	if !reflect.DeepEqual(u, want) {
		t.Errorf("use case = %+v, want %+v", u, want)
	}
}

// A use case may carry only the properties its building block records.
func TestLoadRejectsARuleOnAUseCase(t *testing.T) {
	content := strings.Replace(withUseCases, "        reads: [Cart]\n", "        reads: [Cart]\n        invariants:\n          x: y\n", 1)
	got := loadError(t, content)
	want := `use case "PlaceOrder": unknown key "invariants"; it records definition, started_by, decided_by, changes, reads`
	if !strings.Contains(got, want) {
		t.Errorf("error %q lacks %q", got, want)
	}
}

// Recording an edit to a use case keeps the comment above it, writes
// the changed properties in the meta-model's order, and reads back the
// same language.
func TestRecordEditsAUseCase(t *testing.T) {
	repo, _ := repository(t, withUseCases)
	lang, _, err := repo.RecordedLanguage()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	edited, _, err := lang.Define(vocab.ConceptApplicationService, vocab.Locator{Context: "sales", Name: "PlaceOrder"},
		vocab.Change{SetDecidedBy: true, SetReads: true, SetChanges: true, Changes: []string{"Order", "Cart"}})
	if err != nil {
		t.Fatalf("Define: %v", err)
	}
	edited, _, err = edited.Define(vocab.ConceptApplicationService, vocab.Locator{Context: "sales", Name: "ShowCart"},
		vocab.Change{SetDefinition: true, Definition: "The customer sees the held seats.", SetReads: true, Reads: []string{"Cart"}})
	if err != nil {
		t.Fatalf("Define: %v", err)
	}
	if err := repo.Record(edited); err != nil {
		t.Fatalf("Record: %v", err)
	}
	written, _ := os.ReadFile(repo.Path())
	want := `    use_cases:
      # Ordering starts here.
      PlaceOrder:
        definition: The customer turns a cart into an order.
        started_by: customer
        changes: [Order, Cart]
      ShowCart:
        definition: The customer sees the held seats.
        reads: [Cart]
`
	if !strings.HasSuffix(string(written), want) {
		t.Errorf("file does not end with:\n%s\nfile:\n%s", want, written)
	}
	again, _, err := repo.RecordedLanguage()
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if !reflect.DeepEqual(withoutLines(again), withoutLines(edited)) {
		t.Errorf("language changed across Record\n got: %+v\nwant: %+v", withoutLines(again), withoutLines(edited))
	}
}
