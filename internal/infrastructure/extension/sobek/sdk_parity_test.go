package sobekextension

import (
	"fmt"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func TestSDKDomainInfoCoversMetaModelRecordings(t *testing.T) {
	t.Parallel()
	sdkTypes := map[string]reflect.Type{
		"domain":           reflect.TypeOf(DomainInfo{}),
		"bounded_context":  reflect.TypeOf(DomainContextInfo{}),
		"context_relation": reflect.TypeOf(DomainRelationInfo{}),
		"aggregate":        reflect.TypeOf(DomainAggregateInfo{}),
		"entity":           reflect.TypeOf(DomainEntityInfo{}),
		"value_object":     reflect.TypeOf(DomainValueObjectInfo{}),
		"invariant":        reflect.TypeOf(DomainInvariantInfo{}),
		"assertion":        reflect.TypeOf(DomainAssertionInfo{}),
		"domain_event":     reflect.TypeOf(DomainEventInfo{}),
		"domain_service":   reflect.TypeOf(DomainServiceInfo{}),
		"specification":    reflect.TypeOf(DomainTermInfo{}),
		"use_case":         reflect.TypeOf(DomainUseCaseInfo{}),
		"question":         reflect.TypeOf(DomainQuestionInfo{}),
	}
	for _, block := range vocab.DDD().Blocks {
		if len(block.Records.Properties) == 0 {
			continue
		}
		rt, ok := sdkTypes[block.Term]
		if !ok {
			t.Errorf("meta-model block %q has recorded properties but no SDK Domain*Info mapping", block.Term)
			continue
		}
		fields := map[string]bool{}
		for i := range rt.NumField() {
			tag, _, _ := strings.Cut(rt.Field(i).Tag.Get("json"), ",")
			if tag != "" && tag != "-" {
				fields[tag] = true
			}
		}
		for _, prop := range block.Records.Properties {
			want := prop.Name
			if prop.Name == "usecases" {
				want = "useCases"
			} else if cased, err := rule.CaseTerm(prop.Name, "camelCase"); err == nil {
				want = cased
			}
			if !fields[want] {
				t.Errorf("SDK type %s for block %q misses meta-model property %q (json %q)", rt.Name(), block.Term, prop.Name, want)
			}
		}
	}
	info := domainInfoFrom(vocab.UbiquitousLanguage{
		Project:     "shop",
		Description: "Order management.",
		Recording:   vocab.DomainRecording{},
	})
	if info.Description != "Order management." {
		t.Fatalf("domainInfoFrom lost Description: got %q", info.Description)
	}
}

func TestSDKAPIEnumsMatchDomain(t *testing.T) {
	t.Parallel()
	extractUnion := func(typeName string) []string {
		t.Helper()
		re := regexp.MustCompile(`(?s)export type ` + typeName + `\s*=\s*([^;]+);`)
		m := re.FindStringSubmatch(sdkAPIDecl)
		if len(m) < 2 {
			t.Fatalf("sdkAPIDecl missing union type %s", typeName)
		}
		var out []string
		for _, lit := range regexp.MustCompile(`"([^"]+)"`).FindAllStringSubmatch(m[1], -1) {
			out = append(out, lit[1])
		}
		slices.Sort(out)
		return out
	}

	gotCases := extractUnion("TermCase")
	wantCases := rule.TermCaseNames()
	if !slices.Equal(gotCases, wantCases) {
		t.Fatalf("SDK TermCase union = %v, want %v", gotCases, wantCases)
	}

	caps := extractUnion("Capability")
	if len(caps) == 0 {
		t.Fatalf("SDK Capability union is empty")
	}
	for _, capName := range caps {
		src := fmt.Sprintf(`import { defineRule } from "arclint"; export default defineRule({type: "cap-%s", description: "ok", capability: %q, check() {}});`, capName, capName)
		if _, err := Load(t.TempDir(), []SuppliedSource{{Name: "cap.ts", Source: src}}, Options{}); err != nil {
			t.Errorf("declared SDK capability %q rejected by runtime: %v", capName, err)
		}
	}
	badSrc := `import { defineRule } from "arclint"; export default defineRule({type: "cap-bad", description: "bad", capability: "partial", check() {}});`
	if _, err := Load(t.TempDir(), []SuppliedSource{{Name: "bad.ts", Source: badSrc}}, Options{}); err == nil {
		t.Fatalf("expected runtime to reject undeclared capability \"partial\"")
	}
}
