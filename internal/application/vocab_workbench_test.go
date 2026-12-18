package application_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

type stubClassifier struct {
	verdicts map[string]map[string]vocab.VerdictStatus
}

func (s stubClassifier) Schema() (application.SchemaDocument, error) {
	return application.SchemaDocument{}, nil
}

func (s stubClassifier) ConceptSchema(_ []string) (application.SchemaDocument, error) {
	return application.SchemaDocument{}, nil
}

func (s stubClassifier) Classify(batch application.ClassificationBatch) (application.ClassificationReport, error) {
	out := make([]application.ItemReport, len(batch.Items))
	for i, it := range batch.Items {
		var vs []application.ConceptVerdict
		for k, st := range s.verdicts[it.ID] {
			vs = append(vs, application.ConceptVerdict{Concept: k, Status: st})
		}
		out[i] = application.ItemReport{ID: it.ID, Verdicts: vs}
	}
	return application.ClassificationReport{Items: out}, nil
}

func (s stubClassifier) NewSession() (application.ClassificationSession, error) {
	return stubSession{s}, nil
}

type stubSession struct{ stubClassifier }

func (stubSession) Close() error { return nil }

type stubRulesRepo struct {
	rules []rule.Rule
	zones []rule.Zone
	err   error
}

func (s stubRulesRepo) ConfiguredRules() (rule.Configured, error) {
	if s.err != nil {
		return rule.Configured{}, s.err
	}
	return rule.Configured{Rules: s.rules, Zones: s.zones}, nil
}

type stubExtEval struct {
	forbidden []string
}

func (e stubExtEval) Evaluate(_ string, _ map[string]any, _ rule.TimeLimit, _ conformance.Facts, knowledge vocab.UbiquitousLanguage) (conformance.ExtensionRun, error) {
	var fs []conformance.ExtensionFinding
	for _, ctx := range knowledge.Contexts {
		text := strings.ToLower(ctx.Definition)
		for _, term := range e.forbidden {
			if strings.Contains(text, term) {
				fs = append(fs, conformance.ExtensionFinding{Path: knowledge.Recording.Path(), Message: "adapter term found: " + term})
			}
		}
	}
	return conformance.ExtensionRun{Findings: fs}, nil
}

func TestDefineClassifiedDomainGatesAllP0RulesAndValidates(t *testing.T) {
	t.Parallel()
	repo := &memoryKnowledge{found: true, lang: vocab.UbiquitousLanguage{Project: "library"}}
	cls := stubClassifier{verdicts: map[string]map[string]vocab.VerdictStatus{
		"open-vo":                     {"value_object": vocab.VerdictOpen},
		"plaus-vo":                    {"value_object": vocab.VerdictPlausible},
		"def-agg":                     {"aggregate": vocab.VerdictDeferred},
		"contra-ent":                  {"entity": vocab.VerdictContradicted},
		"conf-inv":                    {"invariant": vocab.VerdictConflict},
		"app-svc":                     {"application_service": vocab.VerdictSupported},
		"cmd-entry":                   {"command": vocab.VerdictSupported},
		"qry-entry":                   {"query": vocab.VerdictSupported},
		"mod-entry":                   {"module": vocab.VerdictSupported},
		"catalog":                     {"bounded_context": vocab.VerdictSupported},
		"lending":                     {"bounded_context": vocab.VerdictSupported},
		"Loan":                        {"aggregate": vocab.VerdictSupported},
		"LoanRoot":                    {"aggregate_root": vocab.VerdictSupported},
		"LoanRootOnly":                {"aggregate_root": vocab.VerdictSupported, "aggregate": vocab.VerdictOpen},
		"LoanRepository":              {"repository": vocab.VerdictSupported},
		"LoanFactory":                 {"factory": vocab.VerdictSupported},
		"CallNumber":                  {"value_object": vocab.VerdictSupported},
		"relation:catalog->lending#0": {"conformist": vocab.VerdictSupported},
	}}

	scope, err := rule.ZoneScope([]rule.ZoneName{"domain_recording"})
	if err != nil {
		t.Fatalf("zone scope: %v", err)
	}
	g, err := rule.NewGlob(repo.Recording().Path())
	if err != nil {
		t.Fatalf("new glob: %v", err)
	}
	z, err := rule.NewZone("domain_recording", "Domain file.", []rule.Glob{g})
	if err != nil {
		t.Fatalf("new zone: %v", err)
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
	uc, err := application.NewDefineClassifiedDomain(repo, t.TempDir(), cls, stubRulesRepo{rules: []rule.Rule{extRule}, zones: []rule.Zone{z}}, stubExtEval{forbidden: []string{"sqlite"}})
	if err != nil {
		t.Fatalf("new define: %v", err)
	}

	// P0 #6 & P1 #2: empty batch, empty project, and relation kind under items return errors.
	if _, err := uc.Execute(application.DefineBatch{}, true); err == nil {
		t.Fatalf("expected error on empty define batch")
	}
	if _, err := uc.Execute(application.DefineBatch{Project: &application.DefineProjectRequest{}}, true); err == nil {
		t.Fatalf("expected error on empty project: {}")
	}
	if _, err := uc.Execute(application.DefineBatch{Items: []application.DefineEntryInput{
		{ID: "rel-item", Req: application.DefineDomainRequest{Concept: "conformist", Name: "rel-item"}},
	}}, true); err == nil || !strings.Contains(err.Error(), "relations") {
		t.Fatalf("expected relation-under-items error directing to relations, got %v", err)
	}

	// Non-Supported and non-domain concepts are all refused without touching disk.
	refused, err := uc.Execute(application.DefineBatch{Items: []application.DefineEntryInput{
		{ID: "open-vo", Req: application.DefineDomainRequest{Concept: "value_object", Name: "OpenVO"}},
		{ID: "plaus-vo", Req: application.DefineDomainRequest{Concept: "value_object", Name: "PlausVO"}},
		{ID: "def-agg", Req: application.DefineDomainRequest{Concept: "aggregate", Name: "DefAgg"}},
		{ID: "contra-ent", Req: application.DefineDomainRequest{Concept: "entity", Name: "ContraEnt"}},
		{ID: "conf-inv", Req: application.DefineDomainRequest{Concept: "invariant", Name: "conf-inv"}},
		{ID: "app-svc", Req: application.DefineDomainRequest{Concept: "application_service", Name: "AppSvc"}},
		{ID: "cmd-entry", Req: application.DefineDomainRequest{Concept: "command", Name: "CheckoutCmd"}},
		{ID: "qry-entry", Req: application.DefineDomainRequest{Concept: "query", Name: "FindLoans"}},
		{ID: "mod-entry", Req: application.DefineDomainRequest{Concept: "module", Name: "BillingMod"}},
	}}, true)
	if err != nil || len(refused.Refusals) != 9 || refused.Applied || repo.saves != 0 {
		t.Fatalf("expected 9 refusals and 0 saves, got refusals=%d applied=%v saves=%d err=%v", len(refused.Refusals), refused.Applied, repo.saves, err)
	}

	// P0 #2: relation without Supported verdict is refused.
	unverifiedRel, err := uc.Execute(application.DefineBatch{
		Relations: []application.DefineRelationInput{{
			DefineRelationRequest: application.DefineRelationRequest{From: "lending", To: "catalog", SetKind: true, Kind: "conformist"},
		}},
	}, true)
	if err != nil || len(unverifiedRel.Refusals) != 1 || repo.saves != 0 {
		t.Fatalf("expected unverified relation refusal, got %+v err=%v", unverifiedRel, err)
	}

	// P0 #4: Supported aggregate_root with Open aggregate cannot create a new aggregate.
	rootOnly, err := uc.Execute(application.DefineBatch{Items: []application.DefineEntryInput{
		{ID: "lending", Req: application.DefineDomainRequest{Concept: "bounded_context", Name: "lending", Change: vocab.Change{SetDefinition: true, Definition: "Loans."}}},
		{ID: "LoanRootOnly", Req: application.DefineDomainRequest{Concept: "aggregate_root", Context: "lending", Name: "LoanRootOnly", Change: vocab.Change{SetDefinition: true, Definition: "Root."}}},
	}}, true)
	if err != nil || len(rootOnly.Refusals) != 1 || repo.saves != 0 {
		t.Fatalf("expected aggregate_root creation refusal, got %+v err=%v", rootOnly, err)
	}

	// P0 #3 & P0 #1: aggregate AND aggregate_root setting repository/factory without independent Supported items are refused.
	unverifiedProp, err := uc.Execute(application.DefineBatch{Items: []application.DefineEntryInput{
		{ID: "lending", Req: application.DefineDomainRequest{Concept: "bounded_context", Name: "lending", Change: vocab.Change{SetDefinition: true, Definition: "Loans."}}},
		{ID: "Loan", Req: application.DefineDomainRequest{Concept: "aggregate", Context: "lending", Name: "Loan", Change: vocab.Change{SetDefinition: true, Definition: "Loan.", SetRepository: true, Repository: "FakeRepo", SetFactory: true, Factory: "FakeFactory"}}},
	}}, true)
	if err != nil || len(unverifiedProp.Refusals) != 2 || repo.saves != 0 {
		t.Fatalf("expected 2 refusals for unverified repository/factory on aggregate, got %+v err=%v", unverifiedProp, err)
	}
	unverifiedRootNew, err := uc.Execute(application.DefineBatch{Items: []application.DefineEntryInput{
		{ID: "lending", Req: application.DefineDomainRequest{Concept: "bounded_context", Name: "lending", Change: vocab.Change{SetDefinition: true, Definition: "Loans."}}},
		{ID: "Loan", Req: application.DefineDomainRequest{Concept: "aggregate", Context: "lending", Name: "Loan", Change: vocab.Change{SetDefinition: true, Definition: "Loan.", SetIdentity: true, Identity: "LoanID"}}},
		{ID: "LoanRoot", Req: application.DefineDomainRequest{Concept: "aggregate_root", Context: "lending", Name: "Loan", Change: vocab.Change{SetRepository: true, Repository: "NotARepo", SetFactory: true, Factory: "NotAFactory"}}},
	}}, true)
	if err != nil || len(unverifiedRootNew.Refusals) != 2 || repo.saves != 0 {
		t.Fatalf("expected 2 refusals for unverified repository/factory on new aggregate via aggregate_root, got %+v err=%v", unverifiedRootNew, err)
	}

	// P1 #2: non-ErrNotExist ruleset error is surfaced loudly.
	boomRules := errors.New("corrupt rules.arclint.yaml")
	ucBroken, _ := application.NewDefineClassifiedDomain(repo, t.TempDir(), cls, stubRulesRepo{err: boomRules}, stubExtEval{})
	if _, err := ucBroken.Execute(application.DefineBatch{Items: []application.DefineEntryInput{
		{ID: "lending", Req: application.DefineDomainRequest{Concept: "bounded_context", Name: "lending", Change: vocab.Change{SetDefinition: true, Definition: "Loans."}}},
	}}, false); !errors.Is(err, boomRules) {
		t.Fatalf("expected ruleset load error propagated, got %v", err)
	}

	// Word-limit overflow, em dash, and extension adapter-vocab rule fail validation and never write.
	overlong, err := uc.Execute(application.DefineBatch{Items: []application.DefineEntryInput{
		{ID: "lending", Req: application.DefineDomainRequest{Concept: "bounded_context", Name: "lending", Change: vocab.Change{SetDefinition: true, Definition: strings.Repeat("word ", 65)}}},
	}}, true)
	if err != nil || len(overlong.Errors) == 0 || overlong.Applied || repo.saves != 0 {
		t.Fatalf("expected word-limit error and 0 saves, got errs=%v err=%v saves=%d", overlong.Errors, err, repo.saves)
	}
	badText, err := uc.Execute(application.DefineBatch{Items: []application.DefineEntryInput{
		{ID: "lending", Req: application.DefineDomainRequest{Concept: "bounded_context", Name: "lending", Change: vocab.Change{SetDefinition: true, Definition: "Loans stored in sqlite \u2014 tracked per copy."}}},
	}}, true)
	if err != nil || len(badText.Errors) < 2 || badText.Applied || repo.saves != 0 {
		t.Fatalf("expected em-dash + adapter-term errors and 0 saves, got errs=%v err=%v saves=%d", badText.Errors, err, repo.saves)
	}

	// Valid Supported batch with standalone repository, factory, and Supported relation.
	validBatch := application.DefineBatch{
		Items: []application.DefineEntryInput{
			{ID: "catalog", Req: application.DefineDomainRequest{Concept: "bounded_context", Name: "catalog", Change: vocab.Change{SetDefinition: true, Definition: "Catalog titles."}}},
			{ID: "lending", Req: application.DefineDomainRequest{Concept: "bounded_context", Name: "lending", Change: vocab.Change{SetDefinition: true, Definition: "Book loans and returns."}}},
			{ID: "Loan", Req: application.DefineDomainRequest{Concept: "aggregate", Context: "lending", Name: "Loan", Change: vocab.Change{SetDefinition: true, Definition: "Active checkout.", SetIdentity: true, Identity: "LoanID"}}},
			{ID: "LoanRepository", Req: application.DefineDomainRequest{Concept: "repository", Context: "lending", Owner: "Loan", Name: "LoanRepository"}},
			{ID: "LoanFactory", Req: application.DefineDomainRequest{Concept: "factory", Context: "lending", Owner: "Loan", Name: "LoanFactory"}},
			{ID: "CallNumber", Req: application.DefineDomainRequest{Concept: "value_object", Context: "lending", Name: "CallNumber", Change: vocab.Change{SetDefinition: true, Definition: "Shelf locator code."}}},
		},
		Relations: []application.DefineRelationInput{{
			DefineRelationRequest: application.DefineRelationRequest{From: "catalog", To: "lending", SetKind: true, Kind: "conformist", SetDescription: true, Description: "Lending adopts catalog titles."},
		}},
	}
	dry, err := uc.Execute(validBatch, false)
	if err != nil || len(dry.Refusals) != 0 || len(dry.Errors) != 0 || dry.Applied || repo.saves != 0 || len(dry.Planned) != 7 || dry.Status != "dry_run" || dry.Digest == "" || dry.Diff == nil || len(dry.Diff.Created) == 0 {
		t.Fatalf("dry-run mismatch: res=%+v err=%v saves=%d", dry, err, repo.saves)
	}
	staleBatch := validBatch
	staleBatch.ExpectedRevision = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	stale, err := uc.Execute(staleBatch, true)
	if err != nil || stale.Status != "stale_revision" || stale.Applied || repo.saves != 0 || len(stale.Errors) == 0 {
		t.Fatalf("expected stale_revision refusal, got res=%+v err=%v saves=%d", stale, err, repo.saves)
	}
	tamperedBatch := validBatch
	tamperedBatch.ExpectedRevision = dry.Revision
	tamperedBatch.Digest = "sha256:ffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffffff"
	tampered, err := uc.Execute(tamperedBatch, true)
	if err != nil || tampered.Status != "review_changed" || tampered.Applied || repo.saves != 0 || len(tampered.Errors) == 0 {
		t.Fatalf("expected review_changed refusal, got res=%+v err=%v saves=%d", tampered, err, repo.saves)
	}
	guardedBatch := validBatch
	guardedBatch.ExpectedRevision = dry.Revision
	guardedBatch.Digest = dry.Digest
	applied, err := uc.Execute(guardedBatch, true)
	if err != nil || len(applied.Refusals) != 0 || len(applied.Errors) != 0 || !applied.Applied || applied.Status != "applied" || applied.Revision == dry.Revision || repo.saves != 1 {
		t.Fatalf("apply mismatch: res=%+v err=%v saves=%d", applied, err, repo.saves)
	}
	loan := repo.lang.Contexts[1].Aggregates[0]
	if loan.Definition != "Active checkout." || loan.Identity != "LoanID" || loan.Repository != "LoanRepository" || loan.Factory != "LoanFactory" {
		t.Fatalf("aggregate properties not preserved/attached cleanly: %+v", loan)
	}

	unverifiedRootExisting, err := uc.Execute(application.DefineBatch{Items: []application.DefineEntryInput{
		{ID: "LoanRoot", Req: application.DefineDomainRequest{Concept: "aggregate_root", Context: "lending", Name: "Loan", Change: vocab.Change{SetRepository: true, Repository: "NotARepo", SetFactory: true, Factory: "NotAFactory"}}},
	}}, true)
	if err != nil || len(unverifiedRootExisting.Refusals) != 2 || repo.saves != 1 {
		t.Fatalf("expected 2 refusals for unverified repository/factory on existing aggregate via aggregate_root, got %+v err=%v saves=%d", unverifiedRootExisting, err, repo.saves)
	}

	for name, ch := range map[string]vocab.Change{
		"blank-repo":    {SetRepository: true, Repository: " "},
		"blank-factory": {SetFactory: true, Factory: " "},
		"blank-both":    {SetRepository: true, Repository: " ", SetFactory: true, Factory: " "},
	} {
		blankRes, blankErr := uc.Execute(application.DefineBatch{Items: []application.DefineEntryInput{
			{ID: "LoanRoot", Req: application.DefineDomainRequest{Concept: "aggregate_root", Context: "lending", Name: "Loan", Change: ch}},
		}}, true)
		if blankErr != nil || len(blankRes.Refusals) == 0 || blankRes.Applied || repo.saves != 1 {
			t.Fatalf("%s: expected refusal and 0 extra saves, got res=%+v err=%v saves=%d", name, blankRes, blankErr, repo.saves)
		}
		got := repo.lang.Contexts[1].Aggregates[0]
		if got.Repository != "LoanRepository" || got.Factory != "LoanFactory" {
			t.Fatalf("%s: existing aggregate properties were cleared: %+v", name, got)
		}
	}
}

func TestDefineClassifiedDomainResolvesDefaultContextAndGuardsConcurrentApply(t *testing.T) {
	t.Parallel()
	repo := &memoryKnowledge{
		found: true,
		lang: vocab.UbiquitousLanguage{
			Project: "library",
			Contexts: []vocab.BoundedContext{{
				Name:       "lending",
				Definition: "Loans.",
				Aggregates: []vocab.Aggregate{{Name: "Loan", Definition: "Active checkout.", Identity: "LoanID"}},
			}},
		},
	}
	cls := stubClassifier{verdicts: map[string]map[string]vocab.VerdictStatus{
		"LoanRoot": {"aggregate_root": vocab.VerdictSupported},
	}}
	uc, err := application.NewDefineClassifiedDomain(repo, ".", cls, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	baseRev := repo.lang.Revision()
	batch1 := application.DefineBatch{
		ExpectedRevision: baseRev,
		Items: []application.DefineEntryInput{{
			ID:  "LoanRoot",
			Req: application.DefineDomainRequest{Concept: "aggregate_root", Name: "Loan", Change: vocab.Change{SetDefinition: true, Definition: "Updated active checkout."}},
		}},
	}
	dry1, err := uc.Execute(batch1, false)
	if err != nil || len(dry1.Refusals) != 0 || len(dry1.Errors) != 0 || dry1.Digest == "" {
		t.Fatalf("context-omitting aggregate_root dry-run should resolve sole context lending, got %+v err=%v", dry1, err)
	}
	batch1.Digest = dry1.Digest

	batch2 := application.DefineBatch{
		ExpectedRevision: baseRev,
		Items: []application.DefineEntryInput{{
			ID:  "LoanRoot",
			Req: application.DefineDomainRequest{Concept: "aggregate_root", Name: "Loan", Change: vocab.Change{SetDefinition: true, Definition: "Second concurrent update."}},
		}},
	}
	dry2, err := uc.Execute(batch2, false)
	if err != nil || dry2.Digest == "" {
		t.Fatalf("second dry-run failed: %+v err=%v", dry2, err)
	}
	batch2.Digest = dry2.Digest

	res1, err := uc.Execute(batch1, true)
	if err != nil || !res1.Applied || res1.Status != "applied" {
		t.Fatalf("first apply failed: %+v err=%v", res1, err)
	}
	res2, err := uc.Execute(batch2, true)
	if err != nil || res2.Applied || res2.Status != "stale_revision" {
		t.Fatalf("second apply with stale base revision must fail closed, got %+v err=%v", res2, err)
	}
}

func TestEvaluateMatchesExistingNoMutationDetectsEveryEditableField(t *testing.T) {
	t.Parallel()
	lang := vocab.UbiquitousLanguage{
		Project: "library",
		Contexts: []vocab.BoundedContext{{
			Name:       "lending",
			Definition: "Loans.",
			Aggregates: []vocab.Aggregate{{
				Name:       "Loan",
				Definition: "Active checkout.",
				Identity:   "LoanID",
				Repository: "LoanRepository",
				Factory:    "LoanFactory",
				Invariants: []vocab.Invariant{{Key: "one-active", Statement: "One active loan."}},
				Assertions: []vocab.Assertion{{Key: "check-return", On: "Return", Statement: "Marked returned."}},
			}},
			Events: []vocab.DomainEvent{{Name: "LoanReturned", Definition: "Copy returned.", RaisedBy: "Loan"}},
		}},
	}
	repo := &memoryKnowledge{lang: lang, found: true}
	cls := stubClassifier{
		verdicts: map[string]map[string]vocab.VerdictStatus{
			"lending/Loan":         {"aggregate": vocab.VerdictSupported},
			"lending/one-active":   {"invariant": vocab.VerdictSupported},
			"lending/check-return": {"assertion": vocab.VerdictSupported},
			"lending/LoanReturned": {"domain_event": vocab.VerdictSupported},
		},
	}
	def, err := application.NewDefineClassifiedDomain(repo, ".", cls, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	eval, err := application.NewEvaluateDomain(repo, cls, def)
	if err != nil {
		t.Fatal(err)
	}

	unchanged, err := eval.Execute(application.EvaluateRequest{
		Items: []application.EvaluateItem{{
			ID: "lending/Loan", Context: "lending", Name: "Loan", Claim: "aggregate",
			Definition: "Active checkout.", Identity: "LoanID",
		}},
	})
	if err != nil || unchanged.Items[0].Handoff != "already_satisfied" || unchanged.Items[0].Verdict != vocab.VerdictSupported {
		t.Fatalf("expected already_satisfied for unchanged aggregate, got res=%+v err=%v", unchanged, err)
	}

	edits := []struct {
		name string
		item application.EvaluateItem
	}{
		{"definition", application.EvaluateItem{ID: "lending/Loan", Context: "lending", Name: "Loan", Claim: "aggregate", Definition: "Updated checkout."}},
		{"identity", application.EvaluateItem{ID: "lending/Loan", Context: "lending", Name: "Loan", Claim: "aggregate", Identity: "NewLoanID"}},
		{"aliases", application.EvaluateItem{ID: "lending/Loan", Context: "lending", Name: "Loan", Claim: "aggregate", Aliases: []string{"Borrow"}}},
		{"repository", application.EvaluateItem{ID: "lending/Loan", Context: "lending", Name: "Loan", Claim: "aggregate", Repository: "LoanStore"}},
		{"factory", application.EvaluateItem{ID: "lending/Loan", Context: "lending", Name: "Loan", Claim: "aggregate", Factory: "LoanBuilder"}},
		{"statement", application.EvaluateItem{ID: "lending/one-active", Context: "lending", Owner: "Loan", Name: "one-active", Claim: "invariant", Statement: "Updated statement."}},
		{"verified_by", application.EvaluateItem{ID: "lending/one-active", Context: "lending", Owner: "Loan", Name: "one-active", Claim: "invariant", VerifiedBy: []string{"loan_test.go:TestOne"}}},
		{"on", application.EvaluateItem{ID: "lending/check-return", Context: "lending", Owner: "Loan", Name: "check-return", Claim: "assertion", On: "Close"}},
		{"raised_by", application.EvaluateItem{ID: "lending/LoanReturned", Context: "lending", Name: "LoanReturned", Claim: "domain_event", RaisedBy: "Member"}},
	}
	for _, tc := range edits {
		t.Run(tc.name, func(t *testing.T) {
			res, err := eval.Execute(application.EvaluateRequest{Items: []application.EvaluateItem{tc.item}})
			if err != nil {
				t.Fatalf("eval(%s): %v", tc.name, err)
			}
			if res.Items[0].Handoff != "supported_change" || res.Items[0].Verdict != vocab.VerdictSupported {
				t.Errorf("%s: got verdict=%q handoff=%q, want Supported/supported_change", tc.name, res.Items[0].Verdict, res.Items[0].Handoff)
			}
		})
	}
}

func TestEvaluateAndDefineUseCase(t *testing.T) {
	t.Parallel()
	lang, err := vocab.NewUbiquitousLanguage("shop", "", []vocab.BoundedContext{{
		Name: "orders", Definition: "Order intake.",
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	repo := &memoryKnowledge{lang: lang, found: true}
	cls := stubClassifier{verdicts: map[string]map[string]vocab.VerdictStatus{
		"orders/SubmitOrder": {"use_case": vocab.VerdictSupported},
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
		Items: []application.EvaluateItem{{
			ID: "orders/SubmitOrder", Context: "orders", Name: "SubmitOrder", Claim: "use_case",
			Definition: "Submit a customer order.", Aliases: []string{"PlaceOrder"},
		}},
	})
	if err != nil {
		t.Fatalf("evaluate use_case: %v", err)
	}
	if res.Status != "ready_to_define" || res.DefineRequest == nil || res.Items[0].Verdict != vocab.VerdictSupported || res.Items[0].Handoff != "supported_change" {
		t.Fatalf("unexpected evaluate result: %+v", res)
	}
	batch, err := application.EvaluateItemsToDefineBatch(res.DefineRequest.Project, res.DefineRequest.Items, res.DefineRequest.Links, res.DefineRequest.ExpectedRevision, res.DefineRequest.Digest)
	if err != nil {
		t.Fatal(err)
	}
	applied, err := def.Execute(batch, true)
	if err != nil || !applied.Applied || applied.Status != "applied" {
		t.Fatalf("apply use_case: %+v err=%v", applied, err)
	}
	ctx, _ := repo.lang.Context("orders")
	if _, ok := ctx.UseCase("SubmitOrder"); !ok {
		t.Fatalf("expected SubmitOrder use_case recorded in repository")
	}
}
