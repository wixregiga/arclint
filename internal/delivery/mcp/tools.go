package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/wixregiga/arclint/internal/application"
)

// DomainTools builds the 4-tool DDD workbench surface over application use cases.
func DomainTools(discover application.DiscoverDomain, evaluate application.EvaluateDomain, define application.DefineClassifiedDomain, remove application.RemoveDomainDefinition) []Tool {
	return []Tool{
		{
			Name:        "domain_discover",
			Description: "Inspect domain terms, homonyms, open questions, and canonical DDD criteria. Call first for revision and predicates.",
			InputSchema: discoverInputSchema,
			Hints:       ToolHints{ReadOnly: true, Idempotent: true},
			Handler: func(_ context.Context, raw json.RawMessage) ToolResult {
				var req application.DiscoverRequest
				if err := decodeStrictJSON(raw, &req, true); err != nil {
					return errorResult(err)
				}
				if req.Level != 0 && (req.Level < 1 || req.Level > 4) {
					return errorResult(fmt.Errorf("level must be 1..4, got %d", req.Level))
				}
				res, err := discover.Execute(req)
				if err != nil {
					return errorResult(err)
				}
				return jsonResult(res, false)
			},
		},
		{
			Name:        "domain_evaluate",
			Description: "Evaluate candidate DDD claims with sourced evidence against the domain model and canonical DDD meta-model. Returns statuses, questions, impact, and define_request; read-only.",
			InputSchema: evaluateInputSchema,
			Hints:       ToolHints{ReadOnly: true, Idempotent: true},
			Handler: func(_ context.Context, raw json.RawMessage) ToolResult {
				var req application.EvaluateRequest
				if err := decodeStrictJSON(raw, &req, false); err != nil {
					return errorResult(err)
				}
				res, err := evaluate.Execute(req)
				if err != nil {
					return errorResult(err)
				}
				return jsonResult(res, res.Status == "stale_revision")
			},
		},
		{
			Name:        "domain_define",
			Description: "Commit Supported domain changes using expected_revision, digest, and items from domain_evaluate. Fails closed on stale revision, digest mismatch, or errors.",
			InputSchema: defineInputSchema,
			Hints:       ToolHints{ReadOnly: false, Destructive: false, Idempotent: true},
			Handler: func(_ context.Context, raw json.RawMessage) ToolResult {
				var req application.ReadyDefineRequest
				if err := decodeStrictJSON(raw, &req, false); err != nil {
					return errorResult(err)
				}
				if strings.TrimSpace(req.ExpectedRevision) == "" || strings.TrimSpace(req.Digest) == "" {
					return errorResult(fmt.Errorf("domain_define requires expected_revision and digest from domain_evaluate"))
				}
				batch, err := application.EvaluateItemsToDefineBatch(req.Project, req.Items, req.Links, req.ExpectedRevision, req.Digest)
				if err != nil {
					return errorResult(err)
				}
				res, err := define.Execute(batch, true)
				if err != nil {
					return errorResult(err)
				}
				return jsonResult(res, !res.Applied || len(res.Refusals) > 0 || len(res.Errors) > 0)
			},
		},
		{
			Name:        "domain_remove",
			Description: "Remove an obsolete domain entry, resolved open question, or context relation when expected_revision matches the live recording. Fails closed on stale revision.",
			InputSchema: removeInputSchema,
			Hints:       ToolHints{ReadOnly: false, Destructive: true, Idempotent: false},
			Handler: func(_ context.Context, raw json.RawMessage) ToolResult {
				var req application.GuardedRemoveRequest
				if err := decodeStrictJSON(raw, &req, false); err != nil {
					return errorResult(err)
				}
				if strings.TrimSpace(req.ExpectedRevision) == "" || strings.TrimSpace(req.Concept) == "" {
					return errorResult(fmt.Errorf("domain_remove requires expected_revision and concept"))
				}
				res, err := remove.ExecuteGuarded(req)
				if err != nil {
					return errorResult(err)
				}
				return jsonResult(res, !res.Removed || len(res.Errors) > 0)
			},
		},
	}
}

func decodeStrictJSON(raw json.RawMessage, dst any, allowEmpty bool) error {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		if allowEmpty {
			return nil
		}
		return fmt.Errorf("missing JSON arguments object")
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("invalid arguments: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return fmt.Errorf("unexpected trailing JSON input")
	}
	return nil
}

func jsonResult(v any, isErr bool) ToolResult {
	raw, err := json.Marshal(v)
	if err != nil {
		return errorResult(err)
	}
	return ToolResult{Text: string(raw), IsError: isErr}
}

func errorResult(err error) ToolResult {
	raw, _ := json.Marshal(map[string]string{"error": err.Error()})
	return ToolResult{Text: string(raw), IsError: true}
}
