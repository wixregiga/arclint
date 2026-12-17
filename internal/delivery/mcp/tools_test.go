package mcp_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/delivery/mcp"
)

func TestMetaToolsSchemasCompileAndStayWithinTokenBudget(t *testing.T) {
	t.Parallel()
	tools := mcp.MetaTools(application.DiscoverDomain{}, application.EvaluateDomain{}, application.DefineClassifiedDomain{}, application.RemoveDomainDefinition{})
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
	if len(payload) > 5400 {
		t.Fatalf("serialized 4-tool surface too large (%d bytes, target <= 5400 / ~1350 tokens):\n%s", len(payload), string(payload))
	}
}

func TestMetaToolsRejectUnknownFieldsAndMissingGuardFields(t *testing.T) {
	t.Parallel()
	tools := mcp.MetaTools(application.DiscoverDomain{}, application.EvaluateDomain{}, application.DefineClassifiedDomain{}, application.RemoveDomainDefinition{})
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
