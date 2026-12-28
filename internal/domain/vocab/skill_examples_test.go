package vocab_test

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func TestSkillExamplesRespectEvalBudgetsAndMetaModelContracts(t *testing.T) {
	md := vocab.SkillExamplesMarkdown()
	model := vocab.DDD()

	repoBlock, ok := model.Block("repository")
	if !ok || strings.TrimSpace(repoBlock.Definition.Text) == "" {
		t.Fatal("repository block definition missing from meta-model")
	}
	if !strings.Contains(md, repoBlock.Definition.Text) {
		t.Errorf("SkillExamplesMarkdown missing lifted repository definition %q", repoBlock.Definition.Text)
	}
	for _, invID := range []string{"usecase/changes-and-reads-its-own-aggregates", "usecase/loaded-aggregates-have-repositories"} {
		inv, ok := model.Invariant(invID)
		if !ok || strings.TrimSpace(inv.Statement) == "" {
			t.Fatalf("meta-model missing invariant %q", invID)
		}
		stem := strings.TrimSuffix(inv.Statement, ".")
		if !strings.Contains(md, stem) {
			t.Errorf("SkillExamplesMarkdown missing lifted statement for %s: %q", invID, stem)
		}
	}

	section2 := extractMarkdownSection(t, md, "## 2. ")
	sec2Blocks := extractJSONFences(section2)
	if len(sec2Blocks) != 1 {
		t.Fatalf("Section 2 expected 1 JSON block, got %d", len(sec2Blocks))
	}
	var sec2Doc struct {
		Items []struct {
			Claim      string   `json:"claim"`
			Repository string   `json:"repository"`
			Reads      []string `json:"reads"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(sec2Blocks[0]), &sec2Doc); err != nil {
		t.Fatalf("unmarshal Section 2 JSON: %v", err)
	}
	if len(sec2Doc.Items) > 8 {
		t.Errorf("Section 2 starter batch grew to %d items (max 8 to avoid eval regression); place additional shapes in Section 6", len(sec2Doc.Items))
	}
	for _, it := range sec2Doc.Items {
		if it.Claim == "repository" {
			t.Error("Section 2 starter batch must not include claim: repository (belongs in Section 6)")
		}
		if it.Repository != "" {
			t.Error("Section 2 starter batch must not set inline repository on an aggregate")
		}
		if it.Claim == "use_case" && len(it.Reads) > 0 {
			t.Error("Section 2 starter batch must not include use_case.reads (belongs in Section 6)")
		}
	}

	allowedClaims := map[string]bool{"question": true}
	for _, c := range model.ClaimChooser {
		allowedClaims[c] = true
	}

	demonstrated := map[string]bool{}
	var hasUseCaseReads bool
	for idx, raw := range extractJSONFences(md) {
		var doc map[string]any
		if err := json.Unmarshal([]byte(raw), &doc); err != nil {
			t.Fatalf("fenced JSON block #%d invalid JSON: %v", idx+1, err)
		}
		items, ok := doc["items"].([]any)
		if !ok {
			continue
		}
		for _, itemRaw := range items {
			item, ok := itemRaw.(map[string]any)
			if !ok {
				continue
			}
			claim, _ := item["claim"].(string)
			if claim == "" {
				continue
			}
			if !allowedClaims[claim] {
				t.Errorf("examples.md uses unknown claim %q", claim)
			}
			demonstrated[claim] = true
			if claim == "use_case" {
				if reads, ok := item["reads"].([]any); ok && len(reads) > 0 {
					hasUseCaseReads = true
				}
			}
		}
	}
	if !hasUseCaseReads {
		t.Error("examples.md must demonstrate use_case.reads")
	}

	intentionalOmissions := map[string]string{
		"bounded_context":     "covered by Section 2 prerequisite and CLI define",
		"aggregate_root":      "recorded as aggregate; avoiding duplicate starter example",
		"value_object":        "simple name/definition shape omitted to keep examples compact",
		"specification":       "simple name/definition shape omitted to keep examples compact",
		"application_service": "non-recorded concept; excluded from domain recording",
		"factory":             "optional aggregate property with same separate-claim pattern as repository",
		"context_relation":    "uses from/to/kind relation shape rather than single-context item",
	}

	var chooserMissing, staleOmissions []string
	for _, c := range model.ClaimChooser {
		_, omitted := intentionalOmissions[c]
		if demonstrated[c] && omitted {
			staleOmissions = append(staleOmissions, c)
		}
		if !demonstrated[c] && !omitted {
			chooserMissing = append(chooserMissing, c)
		}
	}
	for c := range intentionalOmissions {
		if !slices.Contains(model.ClaimChooser, c) {
			staleOmissions = append(staleOmissions, c+" (not in ClaimChooser)")
		}
	}
	if len(chooserMissing) > 0 {
		t.Errorf("ClaimChooser concepts neither demonstrated in examples.md nor listed in intentionalOmissions: %v", chooserMissing)
	}
	if len(staleOmissions) > 0 {
		t.Errorf("stale intentionalOmissions entries in skill_examples_test.go: %v", staleOmissions)
	}
}

func extractMarkdownSection(t *testing.T, md, headingPrefix string) string {
	t.Helper()
	idx := strings.Index(md, headingPrefix)
	if idx < 0 {
		t.Fatalf("heading %q not found", headingPrefix)
	}
	rest := md[idx+len(headingPrefix):]
	if next := strings.Index(rest, "\n## "); next >= 0 {
		return rest[:next]
	}
	return rest
}

var jsonFencePattern = regexp.MustCompile("(?s)```json\\n(.*?)\\n```")

func extractJSONFences(md string) []string {
	matches := jsonFencePattern.FindAllStringSubmatch(md, -1)
	out := make([]string, 0, len(matches))
	for _, m := range matches {
		out = append(out, m[1])
	}
	return out
}
