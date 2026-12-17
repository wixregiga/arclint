package clingo_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/vocab"
	"github.com/wixregiga/arclint/internal/infrastructure/metamodel/clingo"
)

type memVocabRepo struct {
	lang  vocab.UbiquitousLanguage
	found bool
	saves int
}

func (m *memVocabRepo) Recording() vocab.DomainRecording {
	r, _ := vocab.NewDomainRecording("domain.arclint.yaml")
	return r
}

func (m *memVocabRepo) RecordedLanguage() (vocab.UbiquitousLanguage, bool, error) {
	return m.lang, m.found, nil
}

func (m *memVocabRepo) Record(lang vocab.UbiquitousLanguage) error {
	m.lang, m.found = lang, true
	m.saves++
	return nil
}

func newEvidenceHarness(t *testing.T) (*memVocabRepo, application.EvaluateDomain, application.DefineClassifiedDomain) {
	t.Helper()
	repo := &memVocabRepo{
		found: true,
		lang: vocab.UbiquitousLanguage{
			Project:     "ledger",
			Description: "Billing ledger.",
			Contexts: []vocab.BoundedContext{{
				Name:       "billing",
				Definition: "Invoices and credit adjustments.",
				Aggregates: []vocab.Aggregate{{
					Name:       "Invoice",
					Definition: "Customer bill.",
					Identity:   "InvoiceID",
				}},
			}},
		},
	}
	cls := clingo.NewClassifier()
	def, err := application.NewDefineClassifiedDomain(repo, t.TempDir(), cls, nil, nil)
	if err != nil {
		t.Fatalf("new define: %v", err)
	}
	ev, err := application.NewEvaluateDomain(repo, cls, def)
	if err != nil {
		t.Fatalf("new evaluate: %v", err)
	}
	return repo, ev, def
}

func TestEvidenceSourceCompatibilityEndToEnd(t *testing.T) {
	t.Parallel()
	repo, eval, def := newEvidenceHarness(t)

	t.Run("credit_note_owner_one_root_rejected", func(t *testing.T) {
		_, err := eval.Execute(application.EvaluateRequest{
			Items: []application.EvaluateItem{{
				ID: "billing/CreditNote", Context: "billing", Name: "CreditNote", Claim: "aggregate",
				Evidence: []application.EvidenceBlock{{
					SourceKind: "owner_answer", Source: "Product Owner",
					Quote: "Every CreditNote has a legal sequence number.",
					Yes:   []string{"one_root"},
				}},
			}},
		})
		if err == nil || !strings.Contains(err.Error(), "EVIDENCE_SOURCE_MISMATCH") || !strings.Contains(err.Error(), "one_root") {
			t.Fatalf("expected EVIDENCE_SOURCE_MISMATCH for owner_answer one_root, got %v", err)
		}
	})

	t.Run("owner_identity_and_continuity_allowed", func(t *testing.T) {
		res, err := eval.Execute(application.EvaluateRequest{
			Items: []application.EvaluateItem{{
				ID: "billing/CreditNote", Context: "billing", Owner: "Invoice", Name: "CreditNote",
				Claim: "entity", Definition: "Legal credit adjustment.", Identity: "CreditNoteID",
				Evidence: []application.EvidenceBlock{{
					SourceKind: "owner_answer", Source: "Product Owner",
					Quote: "Tracked individually by legal sequence number through draft, issued, and voided.",
					Yes:   []string{"identity", "continuity"},
				}},
			}},
		})
		if err != nil || res.Status != "ready_to_define" {
			t.Fatalf("expected ready_to_define for owner entity evidence, got res=%+v err=%v", res, err)
		}
	})

	t.Run("owner_identity_yes_value_equality_no_allowed", func(t *testing.T) {
		res, err := eval.Execute(application.EvaluateRequest{
			Items: []application.EvaluateItem{{
				ID: "billing/CreditNote", Context: "billing", Name: "CreditNote", Claim: "entity",
				Evidence: []application.EvidenceBlock{{
					SourceKind: "owner_answer", Source: "Product Owner",
					Quote: "Two notes with identical amount and reason are still distinct documents.",
					Yes:   []string{"identity"},
					No:    []string{"value_equality"},
				}},
			}},
		})
		if err != nil {
			t.Fatalf("expected owner identity=yes value_equality=no allowed, got err=%v", err)
		}
		if len(res.Items) != 1 || res.Items[0].ModelStatus == "conflict" {
			t.Fatalf("unexpected status: %+v", res)
		}
	})

	t.Run("owner_root_candidate_link_rejected", func(t *testing.T) {
		_, err := eval.Execute(application.EvaluateRequest{
			Items: []application.EvaluateItem{{
				ID: "billing/CreditNote", Context: "billing", Name: "CreditNote", Claim: "aggregate",
				Evidence: []application.EvidenceBlock{{
					SourceKind: "owner_answer", Source: "Product Owner",
					Quote: "CreditNote is tracked individually.",
					Links: []application.EvidenceLink{{Kind: "root_candidate_of", To: "billing/CreditNote"}},
				}},
			}},
		})
		if err == nil || !strings.Contains(err.Error(), "EVIDENCE_SOURCE_MISMATCH") {
			t.Fatalf("expected EVIDENCE_SOURCE_MISMATCH for owner root_candidate_of link, got %v", err)
		}
	})

	t.Run("code_and_developer_decision_one_root_allowed", func(t *testing.T) {
		for _, kind := range []string{"code", "developer_decision"} {
			res, err := eval.Execute(application.EvaluateRequest{
				Items: []application.EvaluateItem{{
					ID: "billing/CreditNote", Context: "billing", Name: "CreditNote",
					Claim: "aggregate", Definition: "Legal credit adjustment.", Identity: "CreditNoteID",
					Evidence: []application.EvidenceBlock{
						{
							SourceKind: "owner_answer", Source: "Product Owner",
							Quote: "Two concurrent edits must be prevented immediately to keep one legal status.",
							Yes:   []string{"invariant_boundary", "immediate_exclusivity_required"},
						},
						{
							SourceKind: kind, Source: "billing/credit_note.go",
							Quote: "CreditNote is the sole entry point for its transactional consistency unit.",
							Yes:   []string{"cluster", "atomic_change", "one_root"},
						},
					},
				}},
			})
			if err != nil || res.Status != "ready_to_define" {
				t.Fatalf("%s: expected ready_to_define, got res=%+v err=%v", kind, res, err)
			}
		}
	})

	t.Run("developer_decision_cannot_fabricate_business_facts", func(t *testing.T) {
		_, err := eval.Execute(application.EvaluateRequest{
			Items: []application.EvaluateItem{{
				ID: "billing/CreditNote", Context: "billing", Name: "CreditNote", Claim: "entity",
				Evidence: []application.EvidenceBlock{{
					SourceKind: "developer_decision", Source: "architecture",
					Quote: "Treat CreditNote as having identity.",
					Yes:   []string{"identity"},
				}},
			}},
		})
		if err == nil || !strings.Contains(err.Error(), "EVIDENCE_SOURCE_MISMATCH") || !strings.Contains(err.Error(), "identity") {
			t.Fatalf("expected EVIDENCE_SOURCE_MISMATCH for developer_decision identity, got %v", err)
		}
	})

	t.Run("missing_root_evidence_remains_deferred", func(t *testing.T) {
		res, err := eval.Execute(application.EvaluateRequest{
			Audience: "owner",
			Items: []application.EvaluateItem{{
				ID: "billing/CreditNote", Context: "billing", Name: "CreditNote", Claim: "aggregate",
				Evidence: []application.EvidenceBlock{{
					SourceKind: "owner_answer", Source: "Product Owner",
					Quote: "Conflicting issue and void must be prevented immediately.",
					Yes:   []string{"invariant_boundary", "immediate_exclusivity_required"},
				}},
			}},
		})
		if err != nil || res.Status != "deferred" || res.DefineRequest != nil {
			t.Fatalf("expected deferred without define_request when root evidence missing, got res=%+v err=%v", res, err)
		}
	})

	t.Run("mixed_batch_rejects_with_zero_partial_mutations", func(t *testing.T) {
		savesBefore := repo.saves
		revBefore := repo.lang.Revision()
		batch, err := application.EvaluateItemsToDefineBatch(nil, []application.EvaluateItem{
			{
				ID: "billing/CreditNote", Context: "billing", Owner: "Invoice", Name: "CreditNote",
				Claim: "entity", Definition: "Tracked credit note.", Identity: "CreditNoteID",
				Evidence: []application.EvidenceBlock{{
					SourceKind: "owner_answer", Source: "Product Owner",
					Quote: "Tracked by sequence number.",
					Yes:   []string{"identity", "continuity"},
				}},
			},
			{
				ID: "billing/Account", Context: "billing", Name: "Account",
				Claim: "aggregate", Definition: "Credit account.", Identity: "AccountID",
				Evidence: []application.EvidenceBlock{{
					SourceKind: "owner_answer", Source: "Product Owner",
					Quote: "Account is its own root.",
					Yes:   []string{"invariant_boundary", "immediate_exclusivity_required", "one_root"},
				}},
			},
		}, nil, revBefore, "")
		if err != nil {
			t.Fatalf("to batch: %v", err)
		}
		if _, err := def.Execute(batch, true); err == nil || !strings.Contains(err.Error(), "EVIDENCE_SOURCE_MISMATCH") {
			t.Fatalf("expected mixed batch rejection in define, got %v", err)
		}
		if repo.saves != savesBefore || repo.lang.Revision() != revBefore {
			t.Fatalf("mixed rejected batch mutated domain: saves=%d->%d rev=%s->%s", savesBefore, repo.saves, revBefore, repo.lang.Revision())
		}
	})

	t.Run("unsupported_code_attribution_missing_source_or_quote_rejected", func(t *testing.T) {
		for _, blk := range []application.EvidenceBlock{
			{SourceKind: "code", Source: "", Quote: "type CreditNote struct{}", Yes: []string{"one_root"}},
			{SourceKind: "code", Source: "credit_note.go", Quote: "   ", Yes: []string{"one_root"}},
			{SourceKind: "code", Source: "credit_note.go", Quote: "type CreditNote struct{}"},
		} {
			_, err := eval.Execute(application.EvaluateRequest{
				Items: []application.EvaluateItem{{
					ID: "billing/CreditNote", Context: "billing", Name: "CreditNote", Claim: "aggregate",
					Evidence: []application.EvidenceBlock{blk},
				}},
			})
			if err == nil {
				t.Fatalf("expected rejection for malformed code evidence %+v", blk)
			}
		}
	})

	t.Run("negative_developer_predicate_under_owner_answer_rejected", func(t *testing.T) {
		_, err := eval.Execute(application.EvaluateRequest{
			Items: []application.EvaluateItem{{
				ID: "billing/CreditNote", Context: "billing", Name: "CreditNote", Claim: "entity",
				Evidence: []application.EvidenceBlock{{
					SourceKind: "owner_answer", Source: "Product Owner",
					Quote: "Not a root.",
					No:    []string{"one_root"},
				}},
			}},
		})
		if err == nil || !strings.Contains(err.Error(), "EVIDENCE_SOURCE_MISMATCH") || !strings.Contains(err.Error(), "one_root") {
			t.Fatalf("expected EVIDENCE_SOURCE_MISMATCH for negative developer predicate under owner_answer, got %v", err)
		}
	})

	t.Run("solver_derived_implications_preserved", func(t *testing.T) {
		res, err := eval.Execute(application.EvaluateRequest{
			Items: []application.EvaluateItem{
				{
					ID: "billing/CreditIssued", Context: "billing", Name: "CreditIssued", Claim: "domain_event",
					Definition: "A credit was issued.",
					Evidence: []application.EvidenceBlock{{
						SourceKind: "owner_answer", Source: "Product Owner",
						Quote: "Finance cares that a credit was issued.",
						Yes:   []string{"happened", "expert_interest"},
					}},
				},
				{
					ID: "billing/non-negative-balance", Context: "billing", Owner: "Invoice", Name: "non-negative-balance",
					Claim: "invariant", Statement: "Invoice balance is never negative.",
					Evidence: []application.EvidenceBlock{{
						SourceKind: "owner_answer", Source: "Product Owner",
						Quote: "Invoice balance never drops below zero.",
						Yes:   []string{"expert_rule", "observable"},
						Links: []application.EvidenceLink{{Kind: "governs_boundary", To: "billing/Invoice"}},
					}},
				},
				{
					ID: "billing/Invoice", Context: "billing", Name: "Invoice", Claim: "aggregate",
					Evidence: []application.EvidenceBlock{{
						SourceKind: "owner_answer", Source: "Product Owner",
						Quote: "Conflicting adjustments must be prevented immediately.",
						Yes:   []string{"immediate_exclusivity_required"},
					}},
				},
			},
		})
		if err != nil {
			t.Fatalf("evaluate solver derivations: %v", err)
		}
		evItem := res.Items[0]
		cmdContradicted := false
		for _, v := range evItem.Verdicts {
			if v.Concept == "command" && v.Status == vocab.VerdictContradicted {
				cmdContradicted = true
			}
		}
		if !cmdContradicted {
			t.Fatalf("expected happened=yes implication to contradict command, got verdicts=%+v", evItem.Verdicts)
		}
		invItem := res.Items[2]
		var derived []string
		for _, df := range invItem.DerivedFacts {
			derived = append(derived, df.Predicate+"="+df.Value)
		}
		if !slices.Contains(derived, "invariant_boundary=yes") {
			t.Fatalf("expected governs_boundary bridge to derive invariant_boundary=yes, got %v", derived)
		}
	})

	t.Run("recovery_after_rejected_submission_commits_cleanly", func(t *testing.T) {
		_, err := eval.Execute(application.EvaluateRequest{
			ExpectedRevision: repo.lang.Revision(),
			Items: []application.EvaluateItem{{
				ID: "billing/CreditPolicyCalculator", Context: "billing", Name: "CreditPolicyCalculator",
				Claim: "domain_service", Definition: "Computes approved credit.",
				Evidence: []application.EvidenceBlock{{
					SourceKind: "owner_answer", Source: "Product Owner",
					Quote: "Calculates approved credit without saving.",
					Yes:   []string{"standalone", "business_decision"},
					No:    []string{"natural_owner"},
				}},
			}},
		})
		if err == nil || !strings.Contains(err.Error(), "EVIDENCE_SOURCE_MISMATCH") {
			t.Fatalf("expected initial rejection when owner_answer asserts standalone/natural_owner, got %v", err)
		}
		res, err := eval.Execute(application.EvaluateRequest{
			ExpectedRevision: repo.lang.Revision(),
			Items: []application.EvaluateItem{{
				ID: "billing/CreditPolicyCalculator", Context: "billing", Name: "CreditPolicyCalculator",
				Claim: "domain_service", Definition: "Computes approved credit.",
				Evidence: []application.EvidenceBlock{
					{
						SourceKind: "owner_answer", Source: "Product Owner",
						Quote: "Decides approved credit against remaining credit and invoice balance.",
						Yes:   []string{"business_decision"},
					},
					{
						SourceKind: "developer_decision", Source: "design",
						Quote: "Stateless service across Account and Invoice; neither owns the calculation.",
						Yes:   []string{"standalone"},
						No:    []string{"natural_owner", "use_case_flow"},
					},
				},
			}},
		})
		if err != nil || res.Status != "ready_to_define" || res.DefineRequest == nil {
			t.Fatalf("expected clean recovery after separating owner_answer and developer_decision, got res=%+v err=%v", res, err)
		}
		batch, err := application.EvaluateItemsToDefineBatch(res.DefineRequest.Project, res.DefineRequest.Items, res.DefineRequest.Links, res.DefineRequest.ExpectedRevision, res.DefineRequest.Digest)
		if err != nil {
			t.Fatalf("to batch: %v", err)
		}
		applied, err := def.Execute(batch, true)
		if err != nil || !applied.Applied || applied.Status != "applied" {
			t.Fatalf("expected atomic apply after recovery, got applied=%+v err=%v", applied, err)
		}
	})

	t.Run("raw_and_mixed_facts_rejected_in_define_with_zero_mutations", func(t *testing.T) {
		savesBefore := repo.saves
		revBefore := repo.lang.Revision()
		mixedBatch := application.DefineBatch{
			ExpectedRevision: revBefore,
			Items: []application.DefineEntryInput{{
				ID:    "billing/CreditNote",
				Facts: []application.Evidence{{Predicate: "one_root", Value: true}, {Predicate: "cluster", Value: true}, {Predicate: "atomic_change", Value: true}},
				Evidence: []application.EvidenceBlock{{
					SourceKind: "owner_answer", Source: "Owner",
					Quote: "Prevent double issue immediately.",
					Yes:   []string{"invariant_boundary", "immediate_exclusivity_required"},
				}},
				Req: application.DefineDomainRequest{
					Concept: "aggregate", Context: "billing", Name: "CreditNote",
					Change: vocab.Change{SetDefinition: true, Definition: "Credit note.", SetIdentity: true, Identity: "CreditNoteID"},
				},
			}},
		}
		if _, err := def.Execute(mixedBatch, false); err == nil || !strings.Contains(err.Error(), "raw facts") {
			t.Fatalf("expected raw/mixed facts rejection in define, got %v", err)
		}
		if repo.saves != savesBefore || repo.lang.Revision() != revBefore {
			t.Fatalf("rejected mixed facts batch mutated domain")
		}
	})

	t.Run("top_level_transfer_links_rejected_while_homonym_splits_allowed", func(t *testing.T) {
		_, err := eval.Execute(application.EvaluateRequest{
			Items: []application.EvaluateItem{{
				ID: "billing/CreditNote", Context: "billing", Name: "CreditNote", Claim: "aggregate",
				Evidence: []application.EvidenceBlock{{
					SourceKind: "owner_answer", Source: "Owner",
					Quote: "Prevent conflicts immediately.",
					Yes:   []string{"identity", "continuity", "invariant_boundary", "immediate_exclusivity_required"},
				}},
			}},
			Links: []application.CandidateLink{{From: "billing/CreditNote", Kind: "root_candidate_of", To: "billing/CreditNote"}},
		})
		if err == nil || !strings.Contains(err.Error(), "EVIDENCE_SOURCE_MISMATCH") || !strings.Contains(err.Error(), "root_candidate_of") {
			t.Fatalf("expected top-level root_candidate_of rejection, got %v", err)
		}

		res, err := eval.Execute(application.EvaluateRequest{
			Items: []application.EvaluateItem{
				{ID: "sales", Name: "sales", Claim: "context", Evidence: []application.EvidenceBlock{{SourceKind: "owner_answer", Source: "Owner", Quote: "Sales quotes.", Yes: []string{"setting"}}}},
				{ID: "billing", Name: "billing", Claim: "context", Evidence: []application.EvidenceBlock{{SourceKind: "owner_answer", Source: "Owner", Quote: "Billing balances.", Yes: []string{"setting"}}}},
				{ID: "shared-ul", Name: "Account", Claim: "ubiquitous_language", Evidence: []application.EvidenceBlock{{SourceKind: "developer_decision", Source: "Design", Quote: "Different meanings.", No: []string{"shared_vocabulary"}}}},
			},
			Links: []application.CandidateLink{
				{From: "sales", Kind: "homonym_splits", To: "shared-ul"},
				{From: "billing", Kind: "homonym_splits", To: "shared-ul"},
			},
		})
		if err != nil {
			t.Fatalf("expected top-level homonym_splits allowed, got err=%v", err)
		}
		if len(res.Items) != 3 {
			t.Fatalf("unexpected items len=%d", len(res.Items))
		}
	})

	t.Run("question_with_evidence_and_unknown_link_rejected", func(t *testing.T) {
		_, err := eval.Execute(application.EvaluateRequest{
			Items: []application.EvaluateItem{{
				ID: "billing/open-q", Context: "billing", Name: "open-q", Claim: "question", Text: "Pending?",
				Evidence: []application.EvidenceBlock{{
					SourceKind: "owner_answer", Source: "Owner", Quote: "Unknown.",
					Links: []application.EvidenceLink{{Kind: "nonexistent_link", To: "nowhere"}},
				}},
			}},
		})
		if err == nil || !strings.Contains(err.Error(), "questions do not accept evidence") {
			t.Fatalf("expected question-with-evidence rejection, got %v", err)
		}
		_, err = eval.Execute(application.EvaluateRequest{
			Items: []application.EvaluateItem{{
				ID: "billing/CreditNote", Context: "billing", Name: "CreditNote", Claim: "entity",
				Evidence: []application.EvidenceBlock{{
					SourceKind: "owner_answer", Source: "Owner", Quote: "Tracked.",
					Links: []application.EvidenceLink{{Kind: "nonexistent_link", To: "billing/Invoice"}},
				}},
			}},
		})
		if err == nil || !strings.Contains(err.Error(), "unknown link kind") {
			t.Fatalf("expected unknown link kind rejection, got %v", err)
		}
	})

	t.Run("define_preserves_caller_batch_and_requires_review_guards_on_apply", func(t *testing.T) {
		batch := application.DefineBatch{
			Items: []application.DefineEntryInput{{
				ID: "billing/CreditNote",
				Evidence: []application.EvidenceBlock{{
					SourceKind: "owner_answer", Source: "Owner",
					Quote: "Tracked by legal sequence number.",
					Yes:   []string{"identity", "continuity"},
				}},
				Req: application.DefineDomainRequest{
					Concept: "entity", Context: "billing", Owner: "Invoice", Name: "CreditNote",
					Change: vocab.Change{SetDefinition: true, Definition: "Tracked credit note.", SetIdentity: true, Identity: "CreditNoteID"},
				},
			}},
		}
		snapshot := application.DefineBatch{
			Items: []application.DefineEntryInput{{
				ID:       batch.Items[0].ID,
				Evidence: slices.Clone(batch.Items[0].Evidence),
				Req:      batch.Items[0].Req,
			}},
		}
		if _, err := def.Execute(batch, true); err == nil || !strings.Contains(err.Error(), "expected_revision and digest") {
			t.Fatalf("expected apply without revision/digest rejected, got %v", err)
		}
		if !reflect.DeepEqual(batch, snapshot) {
			t.Fatalf("define mutated caller batch on rejection: got %+v want %+v", batch, snapshot)
		}
		dry, err := def.Execute(batch, false)
		if err != nil || dry.Status != "dry_run" || dry.Digest == "" {
			t.Fatalf("dry-run failed: res=%+v err=%v", dry, err)
		}
		if !reflect.DeepEqual(batch, snapshot) {
			t.Fatalf("define mutated caller batch on dry-run: got %+v want %+v", batch, snapshot)
		}
		batch.ExpectedRevision = dry.Revision
		batch.Digest = dry.Digest
		applied, err := def.Execute(batch, true)
		if err != nil || !applied.Applied {
			t.Fatalf("expected guarded apply to succeed: res=%+v err=%v", applied, err)
		}
	})

	t.Run("assertion_schema_separates_any_of_and_settled_assertion_omits_phantom_questions", func(t *testing.T) {
		doc, err := clingo.NewClassifier().ConceptSchema([]string{"assertion"})
		if err != nil {
			t.Fatalf("concept schema: %v", err)
		}
		var assertionSpec *application.ConceptSpec
		for i := range doc.ConceptsDetail {
			if doc.ConceptsDetail[i].Key == "assertion" {
				assertionSpec = &doc.ConceptsDetail[i]
				break
			}
		}
		if assertionSpec == nil {
			t.Fatalf("missing assertion concept spec")
		}
		if !slices.Equal(assertionSpec.Tests, []string{"explicit_guarantee=yes"}) {
			t.Fatalf("assertion Tests=%v, want [explicit_guarantee=yes]", assertionSpec.Tests)
		}
		if !slices.Equal(assertionSpec.AnyOf, []string{"observable=yes", "operation_guarantee=yes"}) {
			t.Fatalf("assertion AnyOf=%v, want [observable=yes operation_guarantee=yes]", assertionSpec.AnyOf)
		}
		res, err := eval.Execute(application.EvaluateRequest{
			Items: []application.EvaluateItem{{
				ID: "billing/approve-once", Context: "billing", Owner: "Invoice", On: "Approve", Name: "approve-once",
				Claim: "assertion", Statement: "Approve succeeds at most once.",
				Evidence: []application.EvidenceBlock{
					{SourceKind: "owner_answer", Source: "Owner", Quote: "Must never be approved twice.", Yes: []string{"expert_rule"}},
					{SourceKind: "developer_decision", Source: "Design", Quote: "Approve guarantees single approval.", Yes: []string{"explicit_guarantee", "operation_guarantee"}},
				},
			}},
		})
		if err != nil {
			t.Fatalf("evaluate assertion: %v", err)
		}
		if res.Status != "ready_to_define" {
			t.Fatalf("expected ready_to_define, got %s (errors=%v)", res.Status, res.Errors)
		}
		if len(res.Questions) != 0 {
			t.Fatalf("settled assertion must not emit phantom follow-up questions, got %+v", res.Questions)
		}
	})
}
