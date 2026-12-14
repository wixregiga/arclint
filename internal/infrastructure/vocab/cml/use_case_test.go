package cmlvocab

import (
	"os"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// A CML recording has no construct for a use case yet, so rendering or
// recording a language that records one is refused with the context
// named, and an existing file is left as it was; nothing is dropped in
// silence.
func TestCMLRefusesUseCases(t *testing.T) {
	lang, err := vocab.NewUbiquitousLanguage("p", "", []vocab.BoundedContext{{
		Name: "sales", Definition: "Selling seats.",
		Aggregates: []vocab.Aggregate{{Name: "Order", Definition: "A purchase.", Identity: "OrderID"}},
		UseCases:   []vocab.UseCase{{Name: "PlaceOrder", Definition: "The customer orders.", Changes: []string{"Order"}}},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	const want = `context "sales" records use cases, which a CML recording does not carry yet`
	if _, err := Render(lang); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Render: err = %v", err)
	}
	repo, err := NewRepository(t.TempDir(), recording(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Record(lang); err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("Record: err = %v", err)
	}
	if _, err := os.Stat(repo.Path()); !os.IsNotExist(err) {
		t.Errorf("a refused recording wrote %s: %v", repo.Path(), err)
	}
}
