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
	tools := mcp.MetaTools(application.DiscoverDomain{}, application.EvaluateDomain{}, application.DefineClassifiedDomain{})
	if len(tools) != 3 {
		t.Fatalf("expected 3 frozen tools, got %d", len(tools))
	}
	wantNames := []string{"domain_discover", "domain_evaluate", "domain_define"}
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
	if len(payload) > 4800 {
		t.Fatalf("serialized 3-tool surface too large (%d bytes, target <= 4800 / ~1200 tokens):\n%s", len(payload), string(payload))
	}
}

func TestMetaToolsRejectUnknownFieldsAndMissingGuardFields(t *testing.T) {
	t.Parallel()
	tools := mcp.MetaTools(application.DiscoverDomain{}, application.EvaluateDomain{}, application.DefineClassifiedDomain{})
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
}
