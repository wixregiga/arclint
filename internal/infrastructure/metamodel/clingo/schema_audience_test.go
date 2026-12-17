package clingo

import (
	"slices"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func TestConceptSchemaFiltersConceptsAndNeighbors(t *testing.T) {
	t.Parallel()
	c := NewClassifier()
	doc, err := c.ConceptSchema([]string{"entity", "invariant"})
	if err != nil {
		t.Fatalf("concept schema: %v", err)
	}
	wantConcepts := []string{"assertion", "entity", "invariant", "specification", "value_object"}
	if !slices.Equal(doc.Concepts, wantConcepts) {
		t.Fatalf("concepts = %v, want %v", doc.Concepts, wantConcepts)
	}
	if len(doc.ConceptsDetail) != len(wantConcepts) {
		t.Fatalf("concepts_detail len = %d, want %d", len(doc.ConceptsDetail), len(wantConcepts))
	}
	if len(doc.LinkKinds) != 0 {
		t.Fatalf("expected scoped concept schema to omit link_kinds, got %v", doc.LinkKinds)
	}
	if len(doc.Predicates) == 0 || len(doc.Predicates) > 15 {
		t.Fatalf("expected narrow predicate set, got %d", len(doc.Predicates))
	}
	relDoc, err := c.ConceptSchema([]string{"relation"})
	if err != nil {
		t.Fatalf("relation alias schema: %v", err)
	}
	if !slices.Contains(relDoc.Concepts, "context_relation") || !slices.Contains(relDoc.Concepts, "conformist") || !slices.Contains(relDoc.Concepts, "anticorruption_layer") {
		t.Fatalf("expected relation alias to expand context_relation specializations, got %v", relDoc.Concepts)
	}
	if _, err := c.ConceptSchema([]string{"not_a_concept"}); err == nil {
		t.Fatalf("expected unknown concept error")
	}
}

func TestAudienceFilteringPreservesDeferredVerdict(t *testing.T) {
	t.Parallel()
	c := NewClassifier()
	base := application.ClassificationBatch{
		Rank: true,
		Items: []application.CandidateInput{{
			ID:    "order-boundary",
			Check: []string{"aggregate"},
			Facts: []application.Evidence{
				{Predicate: "invariant_boundary", Value: true, Source: "owner"},
				{Predicate: "immediate_exclusivity_required", Value: true, Source: "owner"},
			},
		}},
	}
	ownerBatch := base
	ownerBatch.Audience = "owner"
	ownerRep, err := c.Classify(ownerBatch)
	if err != nil {
		t.Fatalf("classify owner audience: %v", err)
	}
	v, ok := ownerRep.Items[0].Verdict("aggregate")
	if !ok || v.Status != vocab.VerdictDeferred {
		t.Fatalf("expected Deferred aggregate verdict preserved under owner audience, got %+v", v)
	}
	if len(ownerRep.Items[0].NextQuestions) != 0 {
		t.Fatalf("expected zero developer questions under owner audience, got %+v", ownerRep.Items[0].NextQuestions)
	}
	devBatch := base
	devBatch.Audience = "developer"
	devRep, err := c.Classify(devBatch)
	if err != nil {
		t.Fatalf("classify developer audience: %v", err)
	}
	if len(devRep.Items[0].NextQuestions) == 0 {
		t.Fatalf("expected developer boundary questions under developer audience")
	}
	for _, q := range devRep.Items[0].NextQuestions {
		if q.Participant != "developer" {
			t.Fatalf("expected only developer questions, got %+v", q)
		}
	}
	badBatch := base
	badBatch.Audience = "stranger"
	if _, err := c.Classify(badBatch); err == nil {
		t.Fatalf("expected invalid audience error")
	}
}

func TestConceptSchemaRejectsUnknownCriterionRole(t *testing.T) {
	t.Parallel()
	m := parseMetamodel([]string{
		`concept(entity,"Entity","Identity and values",tactical,"An object.")`,
		`effective_criterion(entity,identity,unsupported_role,yes)`,
		`formal_question(identity,"Distinguished by identity?",domain_expert,10)`,
		`space(identity,problem_space)`,
	})
	_, err := m.conceptSchema([]string{"entity"})
	if err == nil || !strings.Contains(err.Error(), "unknown criterion role") {
		t.Fatalf("expected fail-closed unknown criterion role error, got %v", err)
	}
}
