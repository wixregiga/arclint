package jsonreport

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/delivery/cli"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func jsonFieldName(prop string) string {
	if prop == "usecases" {
		return "useCases"
	}
	if cased, err := rule.CaseTerm(prop, "camelCase"); err == nil {
		return cased
	}
	return prop
}

func structJSONFields(rt reflect.Type) map[string]bool {
	fields := map[string]bool{}
	for i := range rt.NumField() {
		tag, _, _ := strings.Cut(rt.Field(i).Tag.Get("json"), ",")
		if tag != "" && tag != "-" {
			fields[tag] = true
		}
	}
	return fields
}

func TestJSONStructsCoverMetaModelRecordings(t *testing.T) {
	t.Parallel()
	typeByTerm := map[string]reflect.Type{
		"bounded_context":  reflect.TypeOf(domainContextJSON{}),
		"context_relation": reflect.TypeOf(domainRelationJSON{}),
		"aggregate":        reflect.TypeOf(domainAggregateJSON{}),
		"entity":           reflect.TypeOf(domainEntityJSON{}),
		"value_object":     reflect.TypeOf(domainValueObjectJSON{}),
		"invariant":        reflect.TypeOf(domainInvariantJSON{}),
		"assertion":        reflect.TypeOf(domainAssertionJSON{}),
		"domain_event":     reflect.TypeOf(domainEventJSON{}),
		"domain_service":   reflect.TypeOf(domainServiceJSON{}),
		"specification":    reflect.TypeOf(domainTermJSON{}),
		"use_case":         reflect.TypeOf(domainUseCaseJSON{}),
		"question":         reflect.TypeOf(domainQuestionJSON{}),
	}
	for _, block := range vocab.DDD().Blocks {
		if len(block.Records.Properties) == 0 || block.Term == "domain" {
			continue
		}
		rt, ok := typeByTerm[block.Term]
		if !ok {
			t.Errorf("meta-model block %q has no JSON struct mapping", block.Term)
			continue
		}
		fields := structJSONFields(rt)
		for _, prop := range block.Records.Properties {
			want := jsonFieldName(prop.Name)
			if !fields[want] {
				t.Errorf("%s for block %q misses meta-model property %q (json %q)", rt.Name(), block.Term, prop.Name, want)
			}
		}
	}

	countsFields := structJSONFields(reflect.TypeOf(domainCountsJSON{}))
	for _, block := range vocab.DDD().Blocks {
		if len(block.Records.Properties) == 0 || block.Term == "domain" {
			continue
		}
		want := jsonFieldName(string(block.Records.Section))
		if !countsFields[want] {
			t.Errorf("domainCountsJSON misses section %q (json %q) for block %q", block.Records.Section, want, block.Term)
		}
	}
}

func TestJSONShowBoundedContextCoversMetaModelProperties(t *testing.T) {
	t.Parallel()
	ctx := vocab.BoundedContext{
		Name:           "ordering",
		Definition:     "Taking orders.",
		Aggregates:     []vocab.Aggregate{{Name: "Order", Definition: "An order.", Identity: "OrderID", Repository: "OrderRepository"}},
		ValueObjects:   []vocab.ValueObject{{Name: "Money", Definition: "An amount."}},
		Events:         []vocab.DomainEvent{{Name: "OrderPlaced", Definition: "An order was placed.", RaisedBy: "Order"}},
		Services:       []vocab.DomainService{{Name: "Pricing", Definition: "Prices orders."}},
		Specifications: []vocab.Specification{{Name: "Overdue", Definition: "Past due."}},
		UseCases:       []vocab.UseCase{{Name: "PlaceOrder", Definition: "Places an order.", StartedBy: "customer", DecidedBy: "Pricing", Changes: []string{"Order"}}},
		Questions:      []vocab.Question{{Key: "refund-window", Text: "How long?"}},
	}
	doc := showJSONDoc(application.DomainEntryView{
		Concept:        vocab.ConceptBoundedContext,
		Context:        ctx.Name,
		Name:           ctx.Name,
		BoundedContext: ctx,
	})
	block, ok := vocab.DDD().Block("bounded_context")
	if !ok {
		t.Fatal("bounded_context missing from meta-model")
	}
	for _, prop := range block.Records.Properties {
		key := jsonFieldName(prop.Name)
		if _, present := doc[key]; !present {
			t.Errorf("showJSONDoc(ConceptBoundedContext) misses meta-model property %q (json %q)", prop.Name, key)
		}
	}
	useCases, ok := doc["useCases"].([]string)
	if !ok || !slices.Equal(useCases, []string{"PlaceOrder"}) {
		t.Errorf("showJSONDoc(ConceptBoundedContext) useCases = %#v, want [PlaceOrder]", doc["useCases"])
	}
}

func TestJSONDefineCoversEveryChangePropertyDistinctAndCleared(t *testing.T) {
	t.Parallel()
	populated := vocab.Change{
		SetDefinition: true, Definition: "def-val",
		SetStatement: true, Statement: "stmt-val",
		SetOn: true, On: "OnOp",
		SetVerifiedBy: true, VerifiedBy: []string{"a_test.go:TestA"},
		SetText: true, Text: "text-val",
		SetIdentity: true, Identity: "IdentID",
		SetAliases: true, Aliases: []string{"AliasA", "AliasB"},
		SetRepository: true, Repository: "RepoName",
		SetFactory: true, Factory: "FactoryName",
		SetRaisedBy: true, RaisedBy: "RaiserAgg",
		SetStartedBy: true, StartedBy: "StarterActor",
		SetDecidedBy: true, DecidedBy: "DeciderSvc",
		SetChanges: true, Changes: []string{"ChangedAgg"},
		SetReads: true, Reads: []string{"ReadAgg"},
	}

	wantPopulated := map[string]any{
		"definition":  "def-val",
		"statement":   "stmt-val",
		"on":          "OnOp",
		"verified_by": []any{"a_test.go:TestA"},
		"text":        "text-val",
		"identity":    "IdentID",
		"aliases":     []any{"AliasA", "AliasB"},
		"repository":  "RepoName",
		"factory":     "FactoryName",
		"raised_by":   "RaiserAgg",
		"started_by":  "StarterActor",
		"decided_by":  "DeciderSvc",
		"changes":     []any{"ChangedAgg"},
		"reads":       []any{"ReadAgg"},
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
	if err := New().Render(&buf, cli.DomainDefineReport{
		Result: application.DomainDefineResult{
			Outcome: vocab.OutcomeUpdated,
			Concept: vocab.ConceptUseCase,
			Context: "ordering",
			Name:    "PlaceOrder",
			Changed: allProps,
		},
		Change: populated,
	}); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Values map[string]any `json:"values"`
	}
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	for _, prop := range allProps {
		want, ok := wantPopulated[prop]
		if !ok {
			t.Fatalf("test fixture missing meta-model property %q", prop)
		}
		got := doc.Values[prop]
		if !reflect.DeepEqual(got, want) {
			t.Errorf("define JSON populated value for %q = %#v, want %#v", prop, got, want)
		}
	}

	cleared := vocab.Change{
		SetDefinition: true, SetStatement: true, SetOn: true, SetVerifiedBy: true,
		SetText: true, SetIdentity: true, SetAliases: true, SetRepository: true,
		SetFactory: true, SetRaisedBy: true, SetStartedBy: true, SetDecidedBy: true,
		SetChanges: true, SetReads: true,
	}
	buf.Reset()
	if err := New().Render(&buf, cli.DomainDefineReport{
		Result: application.DomainDefineResult{
			Outcome: vocab.OutcomeUpdated,
			Concept: vocab.ConceptUseCase,
			Context: "ordering",
			Name:    "PlaceOrder",
			Changed: allProps,
		},
		Change: cleared,
	}); err != nil {
		t.Fatal(err)
	}
	var clearedDoc struct {
		Values map[string]any `json:"values"`
	}
	if err := json.Unmarshal(buf.Bytes(), &clearedDoc); err != nil {
		t.Fatal(err)
	}
	for _, prop := range allProps {
		got := clearedDoc.Values[prop]
		if got == nil {
			t.Errorf("define JSON cleared value for %q is nil; want empty string or empty slice", prop)
			continue
		}
		if _, isList := wantPopulated[prop].([]any); isList {
			if arr, ok := got.([]any); !ok || len(arr) != 0 {
				t.Errorf("define JSON cleared list %q = %#v, want []", prop, got)
			}
		} else if s, ok := got.(string); !ok || s != "" {
			t.Errorf("define JSON cleared scalar %q = %#v, want \"\"", prop, got)
		}
	}

	buf.Reset()
	if err := New().Render(&buf, cli.DomainDefineReport{
		Result: application.DomainDefineResult{
			Outcome: vocab.OutcomeUpdated,
			Concept: vocab.ConceptUseCase,
			Context: "ordering",
			Name:    "PlaceOrder",
			Changed: []string{"started_by", "changes"},
		},
		Change: vocab.Change{
			SetStartedBy: true, StartedBy: "   ",
			SetChanges: true, Changes: []string{" Order ", " Cart "},
		},
	}); err != nil {
		t.Fatal(err)
	}
	var normDoc struct {
		Values map[string]any `json:"values"`
	}
	if err := json.Unmarshal(buf.Bytes(), &normDoc); err != nil {
		t.Fatal(err)
	}
	if normDoc.Values["started_by"] != "" {
		t.Errorf("define JSON whitespace-only started_by = %#v, want \"\"", normDoc.Values["started_by"])
	}
	if !reflect.DeepEqual(normDoc.Values["changes"], []any{"Order", "Cart"}) {
		t.Errorf("define JSON padded changes = %#v, want [Order Cart]", normDoc.Values["changes"])
	}
}
