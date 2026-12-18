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
		LinkKinds: map[string][]string{"exclusivity_for": {"forward: (immediate_exclusivity_required=yes) -> immediate_exclusivity_required=yes"}},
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

func TestEvaluateOwnerScopingAliasCanonicalizationAndLinkedEvidenceOnly(t *testing.T) {
	t.Parallel()
	repo := &memoryKnowledge{
		found: true,
		lang: vocab.UbiquitousLanguage{
			Project: "library",
			Contexts: []vocab.BoundedContext{{
				Name:       "lending",
				Definition: "Loans and returns.",
				Aggregates: []vocab.Aggregate{
					{
						Name:       "Loan",
						Definition: "Active checkout.",
						Identity:   "LoanID",
						Repository: "Repository",
						Factory:    "Factory",
						Invariants: []vocab.Invariant{{Key: "non-empty", Statement: "Must be non-empty."}},
					},
					{
						Name:       "Hold",
						Definition: "Reservation hold.",
						Identity:   "HoldID",
					},
				},
				ValueObjects: []vocab.ValueObject{{
					Name:       "Copy",
					Definition: "Physical shelf copy.",
					Aliases:    []string{"BookCopy"},
				}},
			}},
		},
	}
	cls := &trackingClassifier{
		reports: map[string]application.ItemReport{
			"lending/non-empty":  {ID: "lending/non-empty", Verdicts: []application.ConceptVerdict{{Concept: "invariant", Status: vocab.VerdictSupported}}},
			"lending/Repository": {ID: "lending/Repository", Verdicts: []application.ConceptVerdict{{Concept: "repository", Status: vocab.VerdictSupported}}},
			"lending/Factory":    {ID: "lending/Factory", Verdicts: []application.ConceptVerdict{{Concept: "factory", Status: vocab.VerdictSupported}}},
			"lending/BookCopy":   {ID: "lending/BookCopy", Verdicts: []application.ConceptVerdict{{Concept: "value_object", Status: vocab.VerdictSupported}}},
			"lending/no-double":  {ID: "lending/no-double", Verdicts: []application.ConceptVerdict{{Concept: "business_rule", Status: vocab.VerdictSupported}}},
			"lending/Booking":    {ID: "lending/Booking", Verdicts: []application.ConceptVerdict{{Concept: "aggregate", Status: vocab.VerdictSupported}}},
		},
	}
	def, err := application.NewDefineClassifiedDomain(repo, t.TempDir(), cls, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	eval, err := application.NewEvaluateDomain(repo, cls, def)
	if err != nil {
		t.Fatal(err)
	}

	nestedRes, err := eval.Execute(application.EvaluateRequest{
		ExpectedRevision: repo.lang.Revision(),
		Items: []application.EvaluateItem{{
			ID: "lending/non-empty", Context: "lending", Owner: "Hold", Name: "non-empty", Claim: "invariant",
			Statement: "Must be non-empty.",
		}},
	})
	if err != nil || nestedRes.Status != "ready_to_define" || nestedRes.Items[0].Verdict != vocab.VerdictSupported || nestedRes.Items[0].Handoff != "supported_change" || nestedRes.DefineRequest == nil {
		t.Fatalf("same invariant key under different owner must be supported_change/ready_to_define, got %+v err=%v", nestedRes, err)
	}

	repoRes, err := eval.Execute(application.EvaluateRequest{
		ExpectedRevision: repo.lang.Revision(),
		Items: []application.EvaluateItem{
			{ID: "lending/Repository", Context: "lending", Owner: "Hold", Name: "Repository", Claim: "repository"},
			{ID: "lending/Factory", Context: "lending", Owner: "Hold", Name: "Factory", Claim: "factory"},
		},
	})
	if err != nil || repoRes.Status != "ready_to_define" || repoRes.Items[0].Handoff != "supported_change" || repoRes.Items[1].Handoff != "supported_change" || repoRes.DefineRequest == nil {
		t.Fatalf("same repository/factory name under different aggregate must be supported_change/ready_to_define, got %+v err=%v", repoRes, err)
	}

	aliasRes, err := eval.Execute(application.EvaluateRequest{
		ExpectedRevision: repo.lang.Revision(),
		Items: []application.EvaluateItem{{
			ID: "lending/BookCopy", Context: "lending", Name: "BookCopy", Claim: "value_object",
			Definition: "Updated shelf copy.",
		}},
	})
	if err != nil || aliasRes.Status != "ready_to_define" || aliasRes.Impact == nil || len(aliasRes.Impact.Diff.Created) != 0 || len(aliasRes.Impact.Diff.Updated) != 1 || aliasRes.Impact.Diff.Updated[0] != "value_object:lending/Copy" {
		t.Fatalf("editing via alias must update canonical Copy instead of creating BookCopy, got %+v err=%v", aliasRes, err)
	}

	linkedRes, err := eval.Execute(application.EvaluateRequest{
		ExpectedRevision: repo.lang.Revision(),
		Items: []application.EvaluateItem{
			{ID: "lending/no-double", Context: "lending", Claim: "business_rule"},
			{ID: "lending/Booking", Context: "lending", Name: "Booking", Claim: "aggregate", Definition: "Booked machine.", Identity: "BookingID"},
		},
		Links: []application.CandidateLink{{From: "lending/no-double", Kind: "exclusivity_for", To: "lending/Booking"}},
	})
	if err != nil || linkedRes.Status != "ready_to_define" || linkedRes.DefineRequest == nil || len(linkedRes.DefineRequest.Items) != 2 || !linkedRes.DefineRequest.Items[0].EvidenceOnly {
		t.Fatalf("linked business_rule must remain evidence_only in define_request, got %+v err=%v", linkedRes, err)
	}
	batch, err := application.EvaluateItemsToDefineBatch(linkedRes.DefineRequest.Project, linkedRes.DefineRequest.Items, linkedRes.DefineRequest.Links, linkedRes.DefineRequest.ExpectedRevision, linkedRes.DefineRequest.Digest)
	if err != nil {
		t.Fatal(err)
	}
	applied, err := def.Execute(batch, true)
	if err != nil || !applied.Applied || len(applied.Diff.Created) != 1 || applied.Diff.Created[0] != "aggregate:lending/Booking" {
		t.Fatalf("linked evidence_only apply failed: %+v err=%v", applied, err)
	}
}

func TestEvaluateUnclassifiedContextRelationStaysUnresolved(t *testing.T) {
	t.Parallel()
	repo := &memoryKnowledge{
		found: true,
		lang: vocab.UbiquitousLanguage{
			Project: "library",
			Contexts: []vocab.BoundedContext{
				{Name: "catalog", Definition: "Bibliographic catalog."},
				{Name: "lending", Definition: "Book loans."},
			},
		},
	}
	cls := &trackingClassifier{
		reports: map[string]application.ItemReport{
			"catalog->lending": {
				ID: "catalog->lending",
				Verdicts: []application.ConceptVerdict{
					{Concept: "context_relation", Status: vocab.VerdictSupported},
					{Concept: "conformist", Status: vocab.VerdictOpen},
				},
				NextQuestions: []application.RankedQuestion{{
					Key:         "connected",
					Prompt:      "Do the two contexts integrate directly?",
					Participant: "developer",
					Space:       "solution",
				}},
			},
		},
	}
	def, err := application.NewDefineClassifiedDomain(repo, t.TempDir(), cls, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	eval, err := application.NewEvaluateDomain(repo, cls, def)
	if err != nil {
		t.Fatal(err)
	}
	res, err := eval.Execute(application.EvaluateRequest{
		ExpectedRevision: repo.lang.Revision(),
		Items: []application.EvaluateItem{{
			ID: "catalog->lending", Claim: "context_relation", From: "catalog", To: "lending",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "unresolved" || len(res.Items) != 1 || res.Items[0].Verdict != vocab.VerdictSupported || res.Items[0].Handoff != "needs_resolution" || len(res.Questions) == 0 {
		t.Fatalf("unclassified context_relation must remain unresolved with questions, got %+v", res)
	}
}

func TestEvaluateSeparatesVerdictFromHandoff(t *testing.T) {
	t.Parallel()
	lang, err := vocab.NewUbiquitousLanguage("shop", "", []vocab.BoundedContext{{
		Name: "orders", Definition: "Order processing.",
		ValueObjects: []vocab.ValueObject{{Name: "Money", Definition: "Monetary amount."}},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	repo := &memoryKnowledge{lang: lang, found: true}
	cls := stubClassifier{verdicts: map[string]map[string]vocab.VerdictStatus{
		"orders/Money":   {"value_object": vocab.VerdictSupported},
		"orders/AppFlow": {"application_service": vocab.VerdictSupported},
		"orders/BadAgg":  {"aggregate": vocab.VerdictDeferred},
	}}
	def, err := application.NewDefineClassifiedDomain(repo, t.TempDir(), cls, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	eval, err := application.NewEvaluateDomain(repo, cls, def)
	if err != nil {
		t.Fatal(err)
	}
	res, err := eval.Execute(application.EvaluateRequest{
		ExpectedRevision: lang.Revision(),
		Items: []application.EvaluateItem{
			{ID: "orders/Money", Context: "orders", Name: "Money", Claim: "value_object"},
			{ID: "orders/AppFlow", Context: "orders", Name: "AppFlow", Claim: "application_service"},
			{ID: "orders/BadAgg", Context: "orders", Name: "BadAgg", Claim: "aggregate"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Items[0].Verdict != vocab.VerdictSupported || res.Items[0].Handoff != "already_satisfied" {
		t.Fatalf("item 0: got verdict=%q handoff=%q", res.Items[0].Verdict, res.Items[0].Handoff)
	}
	if res.Items[1].Verdict != vocab.VerdictSupported || res.Items[1].Handoff != "excluded_non_domain" {
		t.Fatalf("item 1: got verdict=%q handoff=%q", res.Items[1].Verdict, res.Items[1].Handoff)
	}
	if res.Items[2].Verdict != vocab.VerdictDeferred || res.Items[2].Handoff != "needs_resolution" {
		t.Fatalf("item 2: got verdict=%q handoff=%q", res.Items[2].Verdict, res.Items[2].Handoff)
	}
}
