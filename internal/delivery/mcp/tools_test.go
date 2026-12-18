package mcp_test

import (
	"context"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/delivery/mcp"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func TestDomainToolsSchemasCompileAndStayWithinTokenBudget(t *testing.T) {
	t.Parallel()
	tools := mcp.DomainTools(application.DiscoverDomain{}, application.EvaluateDomain{}, application.DefineClassifiedDomain{}, application.RemoveDomainDefinition{})
	if len(tools) != 4 {
		t.Fatalf("expected 4 tools, got %d", len(tools))
	}
	wantNames := []string{"domain_discover", "domain_evaluate", "domain_define", "domain_remove"}
	type wireTool struct {
		Name        string          `json:"name"`
		Description string          `json:"description"`
		InputSchema json.RawMessage `json:"inputSchema"`
	}
	wire := make([]wireTool, len(tools))
	for i, tool := range tools {
		if tool.Name != wantNames[i] {
			t.Fatalf("tool[%d] name = %q, want %q", i, tool.Name, wantNames[i])
		}
		if strings.Contains(strings.ToLower(tool.Description), "clingo") {
			t.Fatalf("tool %s description leaks vendor name: %q", tool.Name, tool.Description)
		}
		var doc any
		if err := json.Unmarshal(tool.InputSchema, &doc); err != nil {
			t.Fatalf("unmarshal schema %s: %v", tool.Name, err)
		}
		c := jsonschema.NewCompiler()
		uri := "mem:///" + tool.Name + ".schema.json"
		if err := c.AddResource(uri, doc); err != nil {
			t.Fatalf("add schema resource %s: %v", tool.Name, err)
		}
		if _, err := c.Compile(uri); err != nil {
			t.Fatalf("compile schema %s: %v", tool.Name, err)
		}
		compact, err := json.Marshal(doc)
		if err != nil {
			t.Fatalf("compact schema %s: %v", tool.Name, err)
		}
		wire[i] = wireTool{Name: tool.Name, Description: tool.Description, InputSchema: compact}
	}
	payload, err := json.Marshal(wire)
	if err != nil {
		t.Fatalf("marshal tools list: %v", err)
	}
	if len(payload) > 5800 {
		t.Fatalf("serialized 4-tool surface too large (%d bytes, target <= 5800 / ~1450 tokens):\n%s", len(payload), string(payload))
	}
}

func TestDomainToolsRejectUnknownFieldsAndMissingGuardFields(t *testing.T) {
	t.Parallel()
	tools := mcp.DomainTools(application.DiscoverDomain{}, application.EvaluateDomain{}, application.DefineClassifiedDomain{}, application.RemoveDomainDefinition{})
	ctx := context.Background()

	if res := tools[0].Handler(ctx, json.RawMessage(`{"bogus":true}`)); !res.IsError || !strings.Contains(res.Text, "invalid arguments") {
		t.Fatalf("expected unknown-field rejection on domain_discover, got %+v", res)
	}
	if res := tools[1].Handler(ctx, json.RawMessage(`{"bogus":true}`)); !res.IsError || !strings.Contains(res.Text, "invalid arguments") {
		t.Fatalf("expected unknown-field rejection on domain_evaluate, got %+v", res)
	}
	if res := tools[2].Handler(ctx, json.RawMessage(`{"items":[]}`)); !res.IsError || !strings.Contains(res.Text, "expected_revision") {
		t.Fatalf("expected expected_revision/digest guard on domain_define, got %+v", res)
	}
	if res := tools[3].Handler(ctx, json.RawMessage(`{"bogus":true}`)); !res.IsError || !strings.Contains(res.Text, "invalid arguments") {
		t.Fatalf("expected unknown-field rejection on domain_remove, got %+v", res)
	}
	if res := tools[3].Handler(ctx, json.RawMessage(`{"concept":"entity","name":"Loan"}`)); !res.IsError || !strings.Contains(res.Text, "expected_revision") {
		t.Fatalf("expected expected_revision guard on domain_remove, got %+v", res)
	}
}

func TestMCPSchemasMatchDomainContracts(t *testing.T) {
	t.Parallel()
	tools := mcp.DomainTools(application.DiscoverDomain{}, application.EvaluateDomain{}, application.DefineClassifiedDomain{}, application.RemoveDomainDefinition{})
	parseObj := func(raw json.RawMessage) map[string]any {
		t.Helper()
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("unmarshal schema: %v", err)
		}
		return out
	}
	enumStrings := func(prop map[string]any) []string {
		raw, _ := prop["enum"].([]any)
		out := make([]string, len(raw))
		for i, v := range raw {
			out[i], _ = v.(string)
		}
		return out
	}
	jsonFields := func(sample any) []string {
		rt := reflect.TypeOf(sample)
		var names []string
		for i := range rt.NumField() {
			tag := rt.Field(i).Tag.Get("json")
			name, _, _ := strings.Cut(tag, ",")
			if name != "" && name != "-" {
				names = append(names, name)
			}
		}
		slices.Sort(names)
		return names
	}
	schemaProps := func(obj map[string]any) []string {
		props, _ := obj["properties"].(map[string]any)
		return slices.Sorted(maps.Keys(props))
	}

	disc := parseObj(tools[0].InputSchema)
	if got, want := schemaProps(disc), jsonFields(application.DiscoverRequest{}); !slices.Equal(got, want) {
		t.Errorf("domain_discover props = %v, want %v", got, want)
	}

	eval := parseObj(tools[1].InputSchema)
	if got, want := schemaProps(eval), jsonFields(application.EvaluateRequest{}); !slices.Equal(got, want) {
		t.Errorf("domain_evaluate props = %v, want %v", got, want)
	}
	evalProps := eval["properties"].(map[string]any)
	if got, want := enumStrings(evalProps["intent"].(map[string]any)), vocab.ClassificationIntents(); !slices.Equal(got, want) {
		t.Errorf("intent enum = %v, want %v", got, want)
	}
	if got, want := enumStrings(evalProps["audience"].(map[string]any)), vocab.Audiences(); !slices.Equal(got, want) {
		t.Errorf("audience enum = %v, want %v", got, want)
	}
	wantSources := make([]string, len(vocab.EvidenceSources()))
	for i, s := range vocab.EvidenceSources() {
		wantSources[i] = string(s)
	}
	for idx, name := range []string{"domain_evaluate", "domain_define"} {
		doc := parseObj(tools[idx+1].InputSchema)
		defs := doc["$defs"].(map[string]any)
		itemDef := defs["item"].(map[string]any)
		if got, want := schemaProps(itemDef), jsonFields(application.EvaluateItem{}); !slices.Equal(got, want) {
			t.Errorf("%s item props = %v, want %v", name, got, want)
		}
		itemProps := itemDef["properties"].(map[string]any)
		rt := reflect.TypeOf(application.EvaluateItem{})
		for i := range rt.NumField() {
			field := rt.Field(i)
			propName, _, _ := strings.Cut(field.Tag.Get("json"), ",")
			if propName == "" || propName == "-" {
				continue
			}
			propSchema, _ := itemProps[propName].(map[string]any)
			gotType, _ := propSchema["type"].(string)
			switch field.Type.Kind() {
			case reflect.String:
				if gotType != "string" {
					t.Errorf("%s item.%s type = %q, want string", name, propName, gotType)
				}
			case reflect.Bool:
				if gotType != "boolean" {
					t.Errorf("%s item.%s type = %q, want boolean", name, propName, gotType)
				}
			case reflect.Slice:
				if gotType != "array" {
					t.Errorf("%s item.%s type = %q, want array", name, propName, gotType)
				}
				if field.Type.Elem().Kind() == reflect.String {
					itemsObj, _ := propSchema["items"].(map[string]any)
					if elemType, _ := itemsObj["type"].(string); elemType != "string" {
						t.Errorf("%s item.%s items.type = %q, want string", name, propName, elemType)
					}
				}
			}
		}
		evDef := defs["evidence"].(map[string]any)
		evProps := evDef["properties"].(map[string]any)
		if got := enumStrings(evProps["source_kind"].(map[string]any)); !slices.Equal(got, wantSources) {
			t.Errorf("%s source_kind enum = %v, want %v", name, got, wantSources)
		}
	}

	def := parseObj(tools[2].InputSchema)
	if got, want := schemaProps(def), jsonFields(application.ReadyDefineRequest{}); !slices.Equal(got, want) {
		t.Errorf("domain_define props = %v, want %v", got, want)
	}

	rem := parseObj(tools[3].InputSchema)
	if got, want := schemaProps(rem), jsonFields(application.GuardedRemoveRequest{}); !slices.Equal(got, want) {
		t.Errorf("domain_remove props = %v, want %v", got, want)
	}
}
