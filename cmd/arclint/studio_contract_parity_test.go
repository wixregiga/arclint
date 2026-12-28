package main

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/delivery/cli"
	"github.com/wixregiga/arclint/internal/delivery/cli/reportfactory"
	"github.com/wixregiga/arclint/internal/delivery/mapserve"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
	yamlvocab "github.com/wixregiga/arclint/internal/infrastructure/vocab/yaml"
)

type studioContract struct {
	Concepts          []string                       `json:"concepts"`
	ContextConcepts   []string                       `json:"contextConcepts"`
	OwnerConcepts     map[string][]string            `json:"ownerConcepts"`
	MemberConcepts    map[string][]string            `json:"memberConcepts"`
	CountsFields      []string                       `json:"countsFields"`
	ContextFields     []string                       `json:"contextFields"`
	ChangeProperties  []studioChangeProperty         `json:"changeProperties"`
	ConceptProperties map[string][]studioConceptProp `json:"conceptProperties"`
}

type studioChangeProperty struct {
	Domain string `json:"domain"`
	Wire   string `json:"wire"`
	Kind   string `json:"kind"`
}

type studioConceptProp struct {
	Wire     string `json:"wire"`
	Required bool   `json:"required"`
	Kind     string `json:"kind"`
}

func contractWireName(prop string) string {
	if prop == "usecases" {
		return "useCases"
	}
	if cased, err := rule.CaseTerm(prop, "camelCase"); err == nil {
		return cased
	}
	return prop
}

func TestStudioContractMatchesMetaModelReportsAndMapServe(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), "web", "tests", "contract", "metamodel-contract.json"))
	if err != nil {
		t.Fatalf("read metamodel-contract.json: %v", err)
	}
	var contract studioContract
	if err := json.Unmarshal(raw, &contract); err != nil {
		t.Fatalf("unmarshal metamodel-contract.json: %v", err)
	}

	model := vocab.DDD()
	nonEntryBlocks := map[string]bool{"domain": true, "context_relation": true}
	keyProps := map[string]bool{"name": true, "key": true}
	containerProps := map[string]bool{
		"aggregates": true, "value_objects": true, "events": true, "services": true,
		"specifications": true, "usecases": true, "questions": true,
		"entities": true, "invariants": true, "assertions": true,
	}

	var wantConcepts []string
	blockBySection := map[vocab.Section]string{}
	for _, block := range model.Blocks {
		if len(block.Records.Properties) == 0 || nonEntryBlocks[block.Term] {
			continue
		}
		wantConcepts = append(wantConcepts, block.Term)
		blockBySection[block.Records.Section] = block.Term
	}
	gotConcepts := slices.Clone(contract.Concepts)
	slices.Sort(gotConcepts)
	slices.Sort(wantConcepts)
	if !slices.Equal(gotConcepts, wantConcepts) {
		t.Errorf("contract.concepts = %v, want %v", gotConcepts, wantConcepts)
	}

	ctxBlock, ok := model.Block("bounded_context")
	if !ok {
		t.Fatal("bounded_context missing from meta-model")
	}
	var wantContextConcepts []string
	var wantContextFields []string
	for _, prop := range ctxBlock.Records.Properties {
		wantContextFields = append(wantContextFields, contractWireName(prop.Name))
		if term, isSection := blockBySection[vocab.Section(prop.Name)]; isSection {
			wantContextConcepts = append(wantContextConcepts, term)
		}
	}
	if !slices.Equal(contract.ContextConcepts, wantContextConcepts) {
		t.Errorf("contract.contextConcepts = %v, want %v", contract.ContextConcepts, wantContextConcepts)
	}
	if !slices.Equal(contract.ContextFields, wantContextFields) {
		t.Errorf("contract.contextFields = %v, want %v", contract.ContextFields, wantContextFields)
	}

	wantMemberConcepts := map[string][]string{}
	wantOwnerConcepts := map[string][]string{}
	for _, concept := range contract.Concepts {
		if concept == "bounded_context" {
			continue
		}
		block, ok := model.Block(concept)
		if !ok {
			continue
		}
		for _, prop := range block.Records.Properties {
			if memberTerm, isSection := blockBySection[vocab.Section(prop.Name)]; isSection {
				wantMemberConcepts[concept] = append(wantMemberConcepts[concept], memberTerm)
				wantOwnerConcepts[memberTerm] = append(wantOwnerConcepts[memberTerm], concept)
			}
		}
	}
	if !reflect.DeepEqual(contract.MemberConcepts, wantMemberConcepts) {
		t.Errorf("contract.memberConcepts = %v, want %v", contract.MemberConcepts, wantMemberConcepts)
	}
	if !reflect.DeepEqual(contract.OwnerConcepts, wantOwnerConcepts) {
		t.Errorf("contract.ownerConcepts = %v, want %v", contract.OwnerConcepts, wantOwnerConcepts)
	}

	chType := reflect.TypeOf(vocab.Change{})
	kindByDomain := map[string]string{}
	wireByDomain := map[string]string{}
	for i := range chType.NumField() {
		f := chType.Field(i)
		if strings.HasPrefix(f.Name, "Set") {
			continue
		}
		var snake strings.Builder
		for idx, r := range f.Name {
			if idx > 0 && r >= 'A' && r <= 'Z' {
				snake.WriteByte('_')
			}
			if r >= 'A' && r <= 'Z' {
				snake.WriteByte(byte(r - 'A' + 'a'))
			} else {
				snake.WriteRune(r)
			}
		}
		domainName := snake.String()
		kind := "scalar"
		if f.Type.Kind() == reflect.Slice {
			kind = "list"
		}
		kindByDomain[domainName] = kind
		wireByDomain[domainName] = contractWireName(domainName)
	}

	if len(contract.ChangeProperties) != len(kindByDomain) {
		t.Errorf("contract.changeProperties has %d entries, vocab.Change has %d", len(contract.ChangeProperties), len(kindByDomain))
	}
	seenChange := map[string]bool{}
	for _, cp := range contract.ChangeProperties {
		seenChange[cp.Domain] = true
		wantKind, ok := kindByDomain[cp.Domain]
		if !ok {
			t.Errorf("contract.changeProperties names unknown vocab.Change property %q", cp.Domain)
			continue
		}
		if cp.Kind != wantKind {
			t.Errorf("contract.changeProperties[%q].kind = %q, want %q", cp.Domain, cp.Kind, wantKind)
		}
		if cp.Wire != wireByDomain[cp.Domain] {
			t.Errorf("contract.changeProperties[%q].wire = %q, want %q", cp.Domain, cp.Wire, wireByDomain[cp.Domain])
		}
	}
	for domainName := range kindByDomain {
		if !seenChange[domainName] {
			t.Errorf("contract.changeProperties omits vocab.Change property %q", domainName)
		}
	}

	for _, concept := range contract.Concepts {
		block, ok := model.Block(concept)
		if !ok {
			t.Errorf("contract concept %q missing from meta-model", concept)
			continue
		}
		var wantProps []studioConceptProp
		for _, prop := range block.Records.Properties {
			if keyProps[prop.Name] || containerProps[prop.Name] {
				continue
			}
			wantProps = append(wantProps, studioConceptProp{
				Wire:     contractWireName(prop.Name),
				Required: prop.Required,
				Kind:     kindByDomain[prop.Name],
			})
		}
		gotProps := contract.ConceptProperties[concept]
		if !slices.Equal(gotProps, wantProps) {
			t.Errorf("contract.conceptProperties[%q] = %+v, want %+v", concept, gotProps, wantProps)
		}
	}

	lang, err := vocab.NewUbiquitousLanguage("shop", "Shop domain.", []vocab.BoundedContext{
		{
			Name:       "sales",
			Definition: "Selling goods.",
			Aggregates: []vocab.Aggregate{{
				Name:       "Order",
				Definition: "A purchase order.",
				Identity:   "OrderID",
				Aliases:    []string{"PO"},
				Repository: "OrderRepository",
				Factory:    "OrderFactory",
				Entities:   []vocab.Entity{{Name: "OrderLine", Definition: "One item.", Identity: "LineID"}},
				Invariants: []vocab.Invariant{{Key: "has-lines", Statement: "An order has lines."}},
				Assertions: []vocab.Assertion{{Key: "total-matches", On: "Place", Statement: "Total matches lines."}},
			}},
			ValueObjects:   []vocab.ValueObject{{Name: "Money", Definition: "An amount."}},
			Events:         []vocab.DomainEvent{{Name: "OrderPlaced", Definition: "Placed.", RaisedBy: "Order"}},
			Services:       []vocab.DomainService{{Name: "Pricing", Definition: "Prices orders."}},
			Specifications: []vocab.Specification{{Name: "Overdue", Definition: "Past due."}},
			UseCases:       []vocab.UseCase{{Name: "PlaceOrder", Definition: "Places an order.", StartedBy: "customer", DecidedBy: "Pricing", Changes: []string{"Order"}}},
			Questions:      []vocab.Question{{Key: "refund-window", Text: "How long?"}},
		},
		{Name: "billing", Definition: "Billing customers."},
	}, []vocab.ContextRelation{{From: "sales", To: "billing", Kind: vocab.RelationConformist}})
	if err != nil {
		t.Fatal(err)
	}
	renderer, err := reportfactory.Select(cli.RendererJSON)
	if err != nil {
		t.Fatal(err)
	}
	var overviewBuf bytes.Buffer
	if err := renderer.Render(&overviewBuf, cli.DomainOverviewReport{
		Overview: application.DomainOverview{
			Found:    true,
			Source:   "domain.arclint.yaml",
			Language: lang,
			Counts:   lang.Counts(),
		},
	}); err != nil {
		t.Fatal(err)
	}
	var overviewDoc struct {
		Counts   map[string]int   `json:"counts"`
		Contexts []map[string]any `json:"contexts"`
	}
	if err := json.Unmarshal(overviewBuf.Bytes(), &overviewDoc); err != nil {
		t.Fatal(err)
	}
	gotCountsKeys := make([]string, 0, len(overviewDoc.Counts))
	for k := range overviewDoc.Counts {
		gotCountsKeys = append(gotCountsKeys, k)
	}
	wantCountsKeys := slices.Clone(contract.CountsFields)
	slices.Sort(gotCountsKeys)
	slices.Sort(wantCountsKeys)
	if !slices.Equal(gotCountsKeys, wantCountsKeys) {
		t.Errorf("rendered overview counts keys = %v, contract.countsFields = %v", gotCountsKeys, wantCountsKeys)
	}
	gotCtxKeys := make([]string, 0, len(overviewDoc.Contexts[0]))
	for k := range overviewDoc.Contexts[0] {
		gotCtxKeys = append(gotCtxKeys, k)
	}
	wantCtxKeys := slices.Clone(contract.ContextFields)
	slices.Sort(gotCtxKeys)
	slices.Sort(wantCtxKeys)
	if !slices.Equal(gotCtxKeys, wantCtxKeys) {
		t.Errorf("rendered overview context keys = %v, contract.contextFields = %v", gotCtxKeys, wantCtxKeys)
	}

	root := t.TempDir()
	recording, err := vocab.NewDomainRecording(vocab.DefaultDomainRecordingPath)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := yamlvocab.NewRepository(root, recording)
	if err != nil {
		t.Fatal(err)
	}
	if err := repo.Record(lang); err != nil {
		t.Fatal(err)
	}
	overviewUC, err := application.NewGetDomainOverview(repo)
	if err != nil {
		t.Fatal(err)
	}
	defineUC, err := application.NewDefineDomainDefinition(repo, root)
	if err != nil {
		t.Fatal(err)
	}
	removeUC, err := application.NewRemoveDomainDefinition(repo)
	if err != nil {
		t.Fatal(err)
	}
	h, err := (mapserve.Server{
		Reports: mapserve.Reports{
			Overview: func(w io.Writer, o application.DomainOverview) error {
				return renderer.Render(w, cli.DomainOverviewReport{Overview: o})
			},
			Defined: func(w io.Writer, r application.DomainDefineResult, req application.DefineDomainRequest) error {
				return renderer.Render(w, cli.NewDomainDefineReport(r, req))
			},
			Removed: func(w io.Writer, r application.DomainRemoveResult) error {
				return renderer.Render(w, cli.DomainRemoveReport{Result: r})
			},
		},
		Overview: overviewUC,
		Define:   defineUC,
		Remove:   removeUC,
	}).Handler()
	if err != nil {
		t.Fatal(err)
	}
	for _, cp := range contract.ChangeProperties {
		var val any = "x"
		if cp.Kind == "list" {
			val = []string{"x"}
		}
		body, err := json.Marshal(map[string]any{
			"concept": "use_case",
			"context": "sales",
			"name":    "PlaceOrder",
			"change":  map[string]any{cp.Wire: val},
		})
		if err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, mapserve.DefinePath, bytes.NewReader(body))
		req.Host = "127.0.0.1:7380"
		req.Header.Set("Content-Type", "application/json")
		h.ServeHTTP(rec, req)
		if strings.Contains(rec.Body.String(), "unknown field") {
			t.Errorf("mapserve rejected contract change wire property %q (%s) as unknown field: %s", cp.Wire, cp.Domain, rec.Body.String())
		}
	}
}
