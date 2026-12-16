package application_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

type trackingClassifier struct {
	calls     int
	schemas   map[string]application.SchemaDocument
	reports   map[string]application.ItemReport
	lastBatch application.ClassificationBatch
}

func (t *trackingClassifier) Schema() (application.SchemaDocument, error) {
	return application.SchemaDocument{
		Predicates: []application.SchemaPredicate{
			{Key: "identity", Participant: "domain_expert", Space: "problem_space"},
			{Key: "continuity", Participant: "domain_expert", Space: "problem_space"},
			{Key: "value_equality", Participant: "domain_expert", Space: "problem_space"},
			{Key: "characteristic", Participant: "team", Space: "problem_space"},
			{Key: "one_root", Participant: "developer", Space: "solution_space"},
		},
	}, nil
}

func (t *trackingClassifier) ConceptSchema(concepts []string) (application.SchemaDocument, error) {
	if doc, ok := t.schemas[strings.Join(concepts, ",")]; ok {
		return doc, nil
	}
	var out []application.ConceptSpec
	for _, c := range concepts {
		out = append(out, application.ConceptSpec{Key: c, ArclintKind: application.ArclintKind(c)})
	}
	return application.SchemaDocument{Concepts: slices.Clone(concepts), ConceptsDetail: out}, nil
}

func (t *trackingClassifier) Classify(batch application.ClassificationBatch) (application.ClassificationReport, error) {
	t.calls++
	t.lastBatch = batch
	items := make([]application.ItemReport, len(batch.Items))
	for i, it := range batch.Items {
		if rep, ok := t.reports[it.ID]; ok {
			items[i] = rep
			continue
		}
		items[i] = application.ItemReport{ID: it.ID}
	}
	return application.ClassificationReport{Items: items}, nil
}

func (t *trackingClassifier) NewSession() (application.ClassificationSession, error) {
	return nil, nil
}

func TestDiscoverDomainReturnsRevisionHomonymsAndScopedCriteria(t *testing.T) {
	t.Parallel()
	repo := &memoryKnowledge{
		found: true,
		lang: vocab.UbiquitousLanguage{
			Project: "library",
			Contexts: []vocab.BoundedContext{
				{Name: "catalog", Definition: "Titles.", ValueObjects: []vocab.ValueObject{{Name: "Copy", Definition: "Shelf copy.", Aliases: []string{"BookCopy"}}}},
				{Name: "lending", Definition: "Loans.", Aggregates: []vocab.Aggregate{{Name: "Copy", Definition: "Loaned copy.", Identity: "CopyID"}}},
			},
		},
	}
	cls := &trackingClassifier{
		schemas: map[string]application.SchemaDocument{
			"entity": {
				Concepts: []string{"entity", "value_object"},
				ConceptsDetail: []application.ConceptSpec{
					{Key: "entity", ArclintKind: "entity", Tests: []string{"continuity=yes", "identity=yes"}, Incompatible: []string{"value_object"}},
					{Key: "value_object", ArclintKind: "value_object", Tests: []string{"identity=no", "value_equality=yes"}, Incompatible: []string{"entity"}},
				},
				Predicates: []application.SchemaPredicate{{Key: "identity", Prompt: "Tracked by identity?", Participant: "domain_expert", Space: "problem_space"}},
			},
		},
	}
	uc, err := application.NewDiscoverDomain(repo, cls)
	if err != nil {
		t.Fatalf("new discover: %v", err)
	}
	res, err := uc.Execute(application.DiscoverRequest{Terms: []string{"BookCopy"}, Claims: []string{"entity"}, Level: 2})
	if err != nil {
		t.Fatalf("discover: %v", err)
	}
	if !res.Found || res.Revision == "" || len(res.Homonyms) != 1 || len(res.Concepts) != 2 || len(res.Predicates) != 1 || len(res.SuggestedItems) != 1 {
		t.Fatalf("unexpected discover result: %+v", res)
	}
	if cls.calls != 0 {
		t.Fatalf("discover must not run ASP classification solves, got %d calls", cls.calls)
	}
}

func TestEvaluateDomainShortCircuitsValidatesGroupsAndCommitsViaDigest(t *testing.T) {
	t.Parallel()
	repo := &memoryKnowledge{
		found: true,
		lang: vocab.UbiquitousLanguage{
			Project: "library",
			Contexts: []vocab.BoundedContext{{
				Name:       "lending",
				Definition: "Loans and returns.",
				ValueObjects: []vocab.ValueObject{{
					Name:       "Copy",
					Definition: "Physical shelf copy.",
				}},
			}},
		},
	}
	cls := &trackingClassifier{
		reports: map[string]application.ItemReport{
			"lending/Loan": {
				ID:       "lending/Loan",
				Verdicts: []application.ConceptVerdict{{Concept: "entity", Status: vocab.VerdictOpen}},
				NextQuestions: []application.RankedQuestion{
					{Key: "identity", Participant: "domain_expert", Space: "problem_space", Score: 4.5, Prompt: "Distinguished by identity?"},
					{Key: "continuity", Participant: "domain_expert", Space: "problem_space", Score: 3.0, Prompt: "Persists across change?"},
				},
			},
			"lending/Hold": {
				ID:       "lending/Hold",
				Verdicts: []application.ConceptVerdict{{Concept: "entity", Status: vocab.VerdictOpen}},
				NextQuestions: []application.RankedQuestion{
					{Key: "identity", Participant: "domain_expert", Space: "problem_space", Score: 4.0, Prompt: "Distinguished by identity?"},
				},
			},
			"lending/Copy": {
				ID:       "lending/Copy",
				Verdicts: []application.ConceptVerdict{{Concept: "entity", Status: vocab.VerdictSupported}},
			},
			"lending/CallNumber": {
				ID:       "lending/CallNumber",
				Verdicts: []application.ConceptVerdict{{Concept: "value_object", Status: vocab.VerdictSupported}},
			},
		},
	}
	def, err := application.NewDefineClassifiedDomain(repo, t.TempDir(), cls, nil, nil)
	if err != nil {
		t.Fatalf("new define: %v", err)
	}
	eval, err := application.NewEvaluateDomain(repo, cls, def)
	if err != nil {
		t.Fatalf("new evaluate: %v", err)
	}

	pres, err := eval.Execute(application.EvaluateRequest{Intent: "presentation"})
	if err != nil || pres.Status != "no_domain_change" || len(pres.RequiredChanges) != 0 || cls.calls != 0 {
		t.Fatalf("presentation short-circuit failed: res=%+v err=%v calls=%d", pres, err, cls.calls)
	}

	focus, err := eval.Execute(application.EvaluateRequest{Items: []application.EvaluateItem{{ID: "lending/Copy", Context: "lending", Name: "Copy"}}})
	if err != nil || focus.Status != "needs_focus" || len(focus.CanonicalClaims) == 0 || len(focus.Items[0].ExistingMatches) != 1 || cls.calls != 0 {
		t.Fatalf("needs_focus failed: res=%+v err=%v calls=%d", focus, err, cls.calls)
	}

	for name, ev := range map[string]application.EvidenceBlock{
		"assumption":    {SourceKind: "assumption", Source: "guess", Quote: "probably", Yes: []string{"identity"}},
		"unknown-kind":  {SourceKind: "rumor", Source: "chat", Quote: "heard it", Yes: []string{"identity"}},
		"empty-quote":   {SourceKind: "owner_answer", Source: "Owner", Quote: " ", Yes: []string{"identity"}},
		"empty-payload": {SourceKind: "owner_answer", Source: "Owner", Quote: "Yes."},
		"self-conflict": {SourceKind: "owner_answer", Source: "Owner", Quote: "Both.", Yes: []string{"identity"}, No: []string{"identity"}},
	} {
		_, evErr := eval.Execute(application.EvaluateRequest{Items: []application.EvaluateItem{{
			ID: "lending/Loan", Context: "lending", Claim: "entity", Evidence: []application.EvidenceBlock{ev},
		}}})
		if evErr == nil || (name == "assumption" && !strings.Contains(evErr.Error(), "UNSUPPORTED_BUSINESS_VALUE")) {
			t.Fatalf("%s: expected rejection, got %v", name, evErr)
		}
	}
	if cls.calls != 0 {
		t.Fatalf("rejected evidence must not invoke Clingo, got %d calls", cls.calls)
	}

	grouped, err := eval.Execute(application.EvaluateRequest{Items: []application.EvaluateItem{
		{ID: "lending/Loan", Context: "lending", Claim: "entity"},
		{ID: "lending/Hold", Context: "lending", Claim: "entity"},
	}})
	if err != nil || grouped.Status != "unresolved" || len(grouped.Questions) != 2 {
		t.Fatalf("expected 2 grouped questions, got res=%+v err=%v", grouped, err)
	}
	if grouped.Questions[0].Key != "identity" || len(grouped.Questions[0].Targets) != 2 ||
		grouped.Questions[0].Targets[0].Rank != 1 || grouped.Questions[0].Targets[0].Score != 4.5 ||
		grouped.Questions[0].Targets[1].Rank != 1 || grouped.Questions[0].Targets[1].Score != 4.0 {
		t.Fatalf("grouped question must preserve individual rank/score without summing: %+v", grouped.Questions[0])
	}

	disagree, err := eval.Execute(application.EvaluateRequest{Items: []application.EvaluateItem{{
		ID: "lending/Copy", Context: "lending", Name: "Copy", Claim: "entity",
		Evidence: []application.EvidenceBlock{{SourceKind: "owner_answer", Source: "Owner", Quote: "Tracked per barcode.", Yes: []string{"identity", "continuity"}}},
	}}})
	if err != nil || disagree.Status != "classification_disagreement" || disagree.DefineRequest != nil {
		t.Fatalf("expected classification_disagreement without define_request, got %+v err=%v", disagree, err)
	}

	ready, err := eval.Execute(application.EvaluateRequest{
		ExpectedRevision: repo.lang.Revision(),
		Items: []application.EvaluateItem{{
			ID: "lending/CallNumber", Context: "lending", Name: "CallNumber", Claim: "value_object",
			Definition: "Shelf locator code.",
			Evidence:   []application.EvidenceBlock{{SourceKind: "owner_answer", Source: "Owner", Quote: "Equal by code text.", Yes: []string{"value_equality"}, No: []string{"identity"}}},
		}},
	})
	if err != nil || ready.Status != "ready_to_define" || ready.DefineRequest == nil || ready.Impact == nil || len(ready.Impact.Diff.Created) != 1 {
		t.Fatalf("expected ready_to_define with impact and define_request, got %+v err=%v", ready, err)
	}

	tamperedItems := slices.Clone(ready.DefineRequest.Items)
	tamperedItems[0].Definition = "Tampered definition."
	tamperedBatch, err := application.EvaluateItemsToDefineBatch(ready.DefineRequest.Project, tamperedItems, ready.DefineRequest.Links, ready.DefineRequest.ExpectedRevision, ready.DefineRequest.Digest)
	if err != nil {
		t.Fatalf("convert tampered: %v", err)
	}
	tamperedRes, err := def.Execute(tamperedBatch, true)
	if err != nil || tamperedRes.Status != "review_changed" || tamperedRes.Applied || repo.saves != 0 {
		t.Fatalf("tampered define must fail closed with review_changed, got %+v err=%v saves=%d", tamperedRes, err, repo.saves)
	}

	validBatch, err := application.EvaluateItemsToDefineBatch(ready.DefineRequest.Project, ready.DefineRequest.Items, ready.DefineRequest.Links, ready.DefineRequest.ExpectedRevision, ready.DefineRequest.Digest)
	if err != nil {
		t.Fatalf("convert valid: %v", err)
	}
	applied, err := def.Execute(validBatch, true)
	if err != nil || applied.Status != "applied" || !applied.Applied || repo.saves != 1 {
		t.Fatalf("expected atomic apply via evaluate define_request, got %+v err=%v saves=%d", applied, err, repo.saves)
	}

	satisfied, err := eval.Execute(application.EvaluateRequest{
		ExpectedRevision: applied.Revision,
		Items: []application.EvaluateItem{{
			ID: "lending/CallNumber", Context: "lending", Name: "CallNumber", Claim: "value_object",
			Definition: "Shelf locator code.",
			Evidence:   []application.EvidenceBlock{{SourceKind: "owner_answer", Source: "Owner", Quote: "Equal by code text.", Yes: []string{"value_equality"}, No: []string{"identity"}}},
		}},
	})
	if err != nil || satisfied.Status != "already_satisfied" || satisfied.DefineRequest != nil {
		t.Fatalf("expected already_satisfied on identical existing entry, got %+v err=%v", satisfied, err)
	}
}
