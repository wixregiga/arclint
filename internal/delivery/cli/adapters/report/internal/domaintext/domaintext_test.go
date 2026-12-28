package domaintext

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/delivery/cli/adapters/report/internal/out"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func TestDefineRendersEveryMetaModelChangePropertyDistinctAndCleared(t *testing.T) {
	t.Parallel()
	populated := vocab.Change{
		SetDefinition: true, Definition: "A prose definition.",
		SetStatement: true, Statement: "A prose statement.",
		SetOn: true, On: "Confirm",
		SetVerifiedBy: true, VerifiedBy: []string{"a_test.go:TestOne", "b_test.go:TestTwo"},
		SetText: true, Text: "A question?",
		SetIdentity: true, Identity: "OrderID",
		SetAliases: true, Aliases: []string{"PO", "PurchaseOrder"},
		SetRepository: true, Repository: "OrderRepository",
		SetFactory: true, Factory: "OrderFactory",
		SetRaisedBy: true, RaisedBy: "Order",
		SetStartedBy: true, StartedBy: "customer",
		SetDecidedBy: true, DecidedBy: "Pricing",
		SetChanges: true, Changes: []string{"Order", "Inventory"},
		SetReads: true, Reads: []string{"Cart", "Catalog"},
	}

	wantPopulated := map[string]string{
		"definition":  "changed",
		"statement":   "changed",
		"text":        "changed",
		"on":          "Confirm",
		"identity":    "OrderID",
		"repository":  "OrderRepository",
		"factory":     "OrderFactory",
		"raised_by":   "Order",
		"started_by":  "customer",
		"decided_by":  "Pricing",
		"aliases":     "PO, PurchaseOrder",
		"verified_by": "a_test.go:TestOne, b_test.go:TestTwo",
		"changes":     "Order, Inventory",
		"reads":       "Cart, Catalog",
	}

	nonEntryBlocks := map[string]bool{"domain": true, "context_relation": true}
	keyProps := map[string]bool{"name": true, "key": true}
	containerProps := map[string]bool{
		"aggregates": true, "value_objects": true, "events": true, "services": true,
		"specifications": true, "usecases": true, "questions": true,
		"entities": true, "invariants": true, "assertions": true,
	}
	var allProps []string
	seen := map[string]bool{}
	for _, block := range vocab.DDD().Blocks {
		if len(block.Records.Properties) == 0 || nonEntryBlocks[block.Term] {
			continue
		}
		for _, prop := range block.Records.Properties {
			if keyProps[prop.Name] || containerProps[prop.Name] || seen[prop.Name] {
				continue
			}
			seen[prop.Name] = true
			allProps = append(allProps, prop.Name)
		}
	}
	slices.Sort(allProps)

	var buf bytes.Buffer
	Define(&out.Printer{W: &buf}, Plain(), application.DomainDefineResult{
		Outcome: vocab.OutcomeUpdated,
		Concept: vocab.ConceptUseCase,
		Context: "ordering",
		Name:    "PlaceOrder",
		Changed: allProps,
	}, populated)
	rendered := buf.String()
	for _, prop := range allProps {
		want, ok := wantPopulated[prop]
		if !ok {
			t.Fatalf("test fixture missing meta-model property %q", prop)
		}
		line := "  " + prop + ": " + want + "\n"
		if !strings.Contains(rendered, line) {
			t.Errorf("populated Define output missing %q\ngot:\n%s", line, rendered)
		}
	}

	cleared := vocab.Change{
		SetDefinition: true, SetStatement: true, SetOn: true, SetVerifiedBy: true,
		SetText: true, SetIdentity: true, SetAliases: true, SetRepository: true,
		SetFactory: true, SetRaisedBy: true, SetStartedBy: true, SetDecidedBy: true,
		SetChanges: true, SetReads: true,
	}
	buf.Reset()
	Define(&out.Printer{W: &buf}, Plain(), application.DomainDefineResult{
		Outcome: vocab.OutcomeUpdated,
		Concept: vocab.ConceptUseCase,
		Context: "ordering",
		Name:    "PlaceOrder",
		Changed: allProps,
	}, cleared)
	clearedRendered := buf.String()
	for _, prop := range allProps {
		line := "  " + prop + ": cleared\n"
		if !strings.Contains(clearedRendered, line) {
			t.Errorf("cleared Define output missing %q\ngot:\n%s", line, clearedRendered)
		}
	}

	buf.Reset()
	Define(&out.Printer{W: &buf}, Plain(), application.DomainDefineResult{
		Outcome: vocab.OutcomeUpdated,
		Concept: vocab.ConceptUseCase,
		Context: "ordering",
		Name:    "PlaceOrder",
		Changed: []string{"started_by", "changes"},
	}, vocab.Change{
		SetStartedBy: true, StartedBy: "   ",
		SetChanges: true, Changes: []string{" Order ", " Cart "},
	})
	normalized := buf.String()
	for _, want := range []string{"  started_by: cleared\n", "  changes: Order, Cart\n"} {
		if !strings.Contains(normalized, want) {
			t.Errorf("normalized Define output missing %q\ngot:\n%s", want, normalized)
		}
	}
}

func TestShowContextIncludesUseCases(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	Show(&out.Printer{W: &buf}, Plain(), application.DomainEntryView{
		Concept: vocab.ConceptBoundedContext,
		Context: "ordering",
		Name:    "ordering",
		BoundedContext: vocab.BoundedContext{
			Name:           "ordering",
			Definition:     "Taking orders.",
			Aggregates:     []vocab.Aggregate{{Name: "Order", Definition: "An order.", Identity: "OrderID", Repository: "OrderRepository"}},
			ValueObjects:   []vocab.ValueObject{{Name: "Money", Definition: "An amount."}},
			Events:         []vocab.DomainEvent{{Name: "OrderPlaced", Definition: "Placed."}},
			Services:       []vocab.DomainService{{Name: "Pricing", Definition: "Prices."}},
			Specifications: []vocab.Specification{{Name: "Overdue", Definition: "Past due."}},
			UseCases:       []vocab.UseCase{{Name: "PlaceOrder", Definition: "Places an order."}},
			Questions:      []vocab.Question{{Key: "refund", Text: "When?"}},
		},
	})
	got := buf.String()
	for _, want := range []string{
		"Aggregates: Order\n",
		"Value objects: Money\n",
		"Domain events: OrderPlaced\n",
		"Domain services: Pricing\n",
		"Specifications: Overdue\n",
		"Use cases: PlaceOrder\n",
		"Questions: refund\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("showContext missing %q\ngot:\n%s", want, got)
		}
	}
}
