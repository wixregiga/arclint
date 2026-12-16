package application_test

import (
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

type stubClassifier struct {
	verdicts map[string]map[string]vocab.VerdictStatus
}

func (s stubClassifier) Schema() (application.SchemaDocument, error) {
	return application.SchemaDocument{}, nil
}

func (s stubClassifier) Classify(batch application.ClassificationBatch) (application.ClassificationReport, error) {
	out := make([]application.ItemReport, len(batch.Items))
	for i, it := range batch.Items {
		all := map[string]application.ConceptVerdict{}
		for k, st := range s.verdicts[it.ID] {
			all[k] = application.ConceptVerdict{Concept: k, Status: st}
		}
		out[i] = application.ItemReport{ID: it.ID, AllVerdicts: all}
	}
	return application.ClassificationReport{Items: out}, nil
}

func (s stubClassifier) NewSession() (application.ClassificationSession, error) {
	return stubSession{s}, nil
}

type stubSession struct{ stubClassifier }

func (stubSession) Close() error { return nil }

type stubRulesRepo struct{ rules []rule.Rule }

func (s stubRulesRepo) ConfiguredRules() (rule.Configured, error) {
	return rule.Configured{Rules: s.rules}, nil
}

func TestIntakeDomainPreservesUnknownCanonicalAnswers(t *testing.T) {
	t.Parallel()
	repo := &memoryKnowledge{
		found: true,
		lang: vocab.UbiquitousLanguage{
			Project: "library",
			Contexts: []vocab.BoundedContext{{
				Name: "lending", Definition: "Loans and returns.",
				Aggregates: []vocab.Aggregate{{
					Name: "Loan", Definition: "Active checkout.",
					Invariants: []vocab.Invariant{{Key: "one-active-loan", Statement: "One active loan per copy."}},
				}},
			}},
		},
	}
	uc, err := application.NewIntakeDomain(repo, stubClassifier{})
	if err != nil {
		t.Fatalf("new intake: %v", err)
	}
	res, err := uc.Execute(false)
	if err != nil {
		t.Fatalf("execute intake: %v", err)
	}
	if !res.Found || len(res.Batch.Links) != 2 {
		t.Fatalf("expected found=true and 2 structural links, got found=%v links=%+v", res.Found, res.Batch.Links)
	}
	for _, it := range res.Batch.Items {
		if len(it.Facts) != 0 || len(it.Cues) != 0 {
			t.Fatalf("intake must not circularly assert canonical facts on %s: %+v", it.ID, it)
		}
	}
}

func TestDefineClassifiedDomainRefusesUnauthorizedAndValidates(t *testing.T) {
	t.Parallel()
	repo := &memoryKnowledge{found: true, lang: vocab.UbiquitousLanguage{Project: "library"}}
	cls := stubClassifier{verdicts: map[string]map[string]vocab.VerdictStatus{
		"open-vo":    {"value_object": vocab.VerdictOpen},
		"plaus-vo":   {"value_object": vocab.VerdictPlausible},
		"def-agg":    {"aggregate": vocab.VerdictDeferred},
		"contra-ent": {"entity": vocab.VerdictContradicted},
		"conf-inv":   {"invariant": vocab.VerdictConflict},
		"app-svc":    {"application_service": vocab.VerdictSupported},
		"cmd-entry":  {"command": vocab.VerdictSupported},
		"qry-entry":  {"query": vocab.VerdictSupported},
		"use-case":   {"use_case": vocab.VerdictSupported},
		"lending":    {"bounded_context": vocab.VerdictSupported},
		"CallNumber": {"value_object": vocab.VerdictSupported},
	}}

	scope, err := rule.ZoneScope([]rule.ZoneName{"domain_recording"})
	if err != nil {
		t.Fatalf("zone scope: %v", err)
	}
	extRule, err := rule.New(rule.Spec{
		ID:         "domain_recording/no-adapter",
		Scope:      scope,
		Constraint: rule.ExtensionConstraint{Uses: "no-adapter-vocabulary-in-domain", With: map[string]any{"terms": []any{"sqlite"}}},
		Severity:   "error",
		Rationale:  "Keep adapter names out of domain text.",
	})
	if err != nil {
		t.Fatalf("build extension rule: %v", err)
	}
	uc, err := application.NewDefineClassifiedDomain(repo, t.TempDir(), cls, stubRulesRepo{rules: []rule.Rule{extRule}})
	if err != nil {
		t.Fatalf("new define: %v", err)
	}

	// Non-Supported and non-domain concepts are all refused without touching disk.
	refused, err := uc.Execute(application.DefineBatch{Items: []application.DefineEntryInput{
		{CandidateInput: application.CandidateInput{ID: "open-vo"}, Concept: "value_object", Name: "OpenVO"},
		{CandidateInput: application.CandidateInput{ID: "plaus-vo"}, Concept: "value_object", Name: "PlausVO"},
		{CandidateInput: application.CandidateInput{ID: "def-agg"}, Concept: "aggregate", Name: "DefAgg"},
		{CandidateInput: application.CandidateInput{ID: "contra-ent"}, Concept: "entity", Name: "ContraEnt"},
		{CandidateInput: application.CandidateInput{ID: "conf-inv"}, Concept: "invariant", Name: "conf-inv"},
		{CandidateInput: application.CandidateInput{ID: "app-svc"}, Concept: "application_service", Name: "AppSvc"},
		{CandidateInput: application.CandidateInput{ID: "cmd-entry"}, Concept: "command", Name: "CheckoutCmd"},
		{CandidateInput: application.CandidateInput{ID: "qry-entry"}, Concept: "query", Name: "FindLoans"},
		{CandidateInput: application.CandidateInput{ID: "use-case"}, Concept: "use_case", Name: "Checkout"},
	}}, true)
	if err != nil {
		t.Fatalf("execute refused: %v", err)
	}
	if len(refused.Refusals) != 9 || refused.Applied || repo.saves != 0 {
		t.Fatalf("expected 9 refusals and 0 saves, got refusals=%d applied=%v saves=%d", len(refused.Refusals), refused.Applied, repo.saves)
	}

	// Word-limit overflow, em dash, and forbidden adapter terms fail validation and never write.
	overlong, err := uc.Execute(application.DefineBatch{Items: []application.DefineEntryInput{
		{CandidateInput: application.CandidateInput{ID: "lending"}, Concept: "bounded_context", Name: "lending", Definition: strings.Repeat("word ", 65)},
	}}, true)
	if err != nil || len(overlong.Errors) == 0 || overlong.Applied || repo.saves != 0 {
		t.Fatalf("expected word-limit error and 0 saves, got errs=%v err=%v saves=%d", overlong.Errors, err, repo.saves)
	}
	badText, err := uc.Execute(application.DefineBatch{Items: []application.DefineEntryInput{
		{CandidateInput: application.CandidateInput{ID: "lending"}, Concept: "bounded_context", Name: "lending", Definition: "Loans stored in sqlite \u2014 tracked per copy."},
	}}, true)
	if err != nil || len(badText.Errors) < 2 || badText.Applied || repo.saves != 0 {
		t.Fatalf("expected em-dash + adapter-term errors and 0 saves, got errs=%v err=%v saves=%d", badText.Errors, err, repo.saves)
	}

	// Dry-run stages cleanly without writing; apply writes atomically.
	validBatch := application.DefineBatch{Items: []application.DefineEntryInput{
		{CandidateInput: application.CandidateInput{ID: "lending"}, Concept: "bounded_context", Name: "lending", Definition: "Book loans and returns."},
		{CandidateInput: application.CandidateInput{ID: "CallNumber", Context: "lending"}, Concept: "value_object", Name: "CallNumber", Definition: "Shelf locator code."},
	}}
	dry, err := uc.Execute(validBatch, false)
	if err != nil || len(dry.Refusals) != 0 || len(dry.Errors) != 0 || dry.Applied || repo.saves != 0 || len(dry.Planned) != 2 {
		t.Fatalf("dry-run mismatch: res=%+v err=%v saves=%d", dry, err, repo.saves)
	}
	applied, err := uc.Execute(validBatch, true)
	if err != nil || len(applied.Refusals) != 0 || len(applied.Errors) != 0 || !applied.Applied || repo.saves != 1 {
		t.Fatalf("apply mismatch: res=%+v err=%v saves=%d", applied, err, repo.saves)
	}
}
