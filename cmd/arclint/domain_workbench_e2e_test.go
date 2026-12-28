package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/delivery/cli"
)

func TestMetaPresentationAndGlobalFlagRepoSelection(t *testing.T) {
	t.Parallel()
	r, rest, err := resolvePresentation([]string{"domain", "classify", "--format", "yaml", "-"}, "", true)
	if err != nil || r != cli.RendererPlain || len(rest) != 5 || rest[3] != "yaml" {
		t.Fatalf("meta should preserve --format untouched: r=%s rest=%v err=%v", r, rest, err)
	}
	r, rest, err = resolvePresentation([]string{"--format", "json", "domain", "discover", "/tmp/other-repo"}, "", true)
	if err != nil || r != cli.RendererPlain || repositoryPath(rest) != "/tmp/other-repo" {
		t.Fatalf("leading --format before meta discover lost repo path: r=%s rest=%v repo=%s err=%v", r, rest, repositoryPath(rest), err)
	}
	r, rest, err = resolvePresentation([]string{"--no-color", "domain", "discover", "/tmp/other-repo"}, "", true)
	if err != nil || r != cli.RendererPlain || repositoryPath(rest) != "/tmp/other-repo" {
		t.Fatalf("leading --no-color before meta discover lost repo path: r=%s rest=%v repo=%s err=%v", r, rest, repositoryPath(rest), err)
	}
	r, rest, err = resolvePresentation([]string{"--format", "bogus", "domain", "define", "--apply", "--", "-"}, "", true)
	if err != nil || r != cli.RendererPlain || strings.Join(rest, " ") != "domain define --format bogus --apply -- -" {
		t.Fatalf("leading --format before -- lost flag: r=%s rest=%v err=%v", r, rest, err)
	}
	r, rest, err = resolvePresentation([]string{"check", "--format", "json", "."}, "", true)
	if err != nil || r != cli.RendererJSON || len(rest) != 2 {
		t.Fatalf("non-meta check --format json must stay unchanged: r=%s rest=%v err=%v", r, rest, err)
	}
	r, rest, err = resolvePresentation([]string{"domain", "--format=json"}, "", true)
	if err != nil || r != cli.RendererJSON || len(rest) != 1 {
		t.Fatalf("non-workbench domain --format=json must stay unchanged: r=%s rest=%v err=%v", r, rest, err)
	}
	r, rest, err = resolvePresentation([]string{"domain", "define", "value_object", "Money", "--format", "json"}, "", true)
	if err != nil || r != cli.RendererJSON || len(rest) != 4 {
		t.Fatalf("single-entry domain define --format json must stay unchanged: r=%s rest=%v err=%v", r, rest, err)
	}
}

func TestMetaSchemaExamplesExecuteCleanly(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runMetaBin(t, dir, "", 0, "init")

	schemaMD := runMetaBin(t, dir, "", 0, "domain", "schema", "--classifier", "--format", "md")
	if strings.ContainsRune(schemaMD, '\u2014') {
		t.Fatalf("schema output must not contain em dashes")
	}
	classifyYAML := extractYAMLBlock(t, schemaMD, "## Classify Example")
	conflictYAML := extractYAMLBlock(t, schemaMD, "## Conflict Encoding")
	defineYAML := extractYAMLBlock(t, schemaMD, "## Define Example")
	if !strings.Contains(schemaMD, "`aggregate`: `context`, `name`, `definition`, `identity`") {
		t.Fatalf("expected schema required-fields table to mark aggregate identity as required when creating:\n%s", schemaMD)
	}

	clsOut := runMetaBin(t, dir, classifyYAML, 0, "domain", "classify", "--format", "md", "-")
	if !strings.Contains(clsOut, "Active book loan") {
		t.Fatalf("expected Label preserved in Markdown output:\n%s", clsOut)
	}
	confOut := runMetaBin(t, dir, conflictYAML, 0, "domain", "classify", "--format", "md", "-")
	if !strings.Contains(confOut, "**Conflict**") || !strings.Contains(confOut, "Stakeholder A") || !strings.Contains(confOut, "Stakeholder B") {
		t.Fatalf("expected Conflict with both stakeholder quotes from schema Conflict Encoding example:\n%s", confOut)
	}
	dryRaw := runMetaBin(t, dir, defineYAML, 0, "domain", "define", "--dry-run", "--format", "json", "-")
	var dryOut struct {
		Revision string `json:"revision"`
		Digest   string `json:"digest"`
	}
	if err := json.Unmarshal([]byte(dryRaw), &dryOut); err != nil || dryOut.Revision == "" || dryOut.Digest == "" {
		t.Fatalf("expected revision and digest from schema Define Example dry-run: err=%v out=%s", err, dryRaw)
	}
	runMetaBin(t, dir, defineYAML, 2, "domain", "define", "--apply", "-")
	runMetaBin(t, dir, defineYAML, 0, "domain", "define", "--expected-revision", dryOut.Revision, "--digest", dryOut.Digest, "--apply", "-")
	checkOut := runMetaBin(t, dir, "", 0, "check", ".")
	if !strings.Contains(checkOut, "0 active finding") {
		t.Fatalf("expected 0 active findings after executing schema Define Example:\n%s", checkOut)
	}
}

func TestMetaCLIErgonomicsAndP0P1Regressions(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runMetaBin(t, dir, "", 0, "init")
	domainPath := filepath.Join(dir, "domain.arclint.yaml")
	before, _ := os.ReadFile(domainPath)

	validOne := `items: [{id: lending, concept: bounded_context, name: lending, definition: Book loans., evidence: [{source_kind: owner_answer, source: Owner, quote: Lending handles book loans., yes: [setting]}, {source_kind: developer_decision, source: Design, quote: Lending is a model boundary., yes: [model_boundary, consistent_terms]}]}]`
	runMetaBin(t, dir, validOne, 2, "domain", "define", "--apply", "--format", "bogus", "-")
	runMetaBin(t, dir, validOne, 2, "--format", "bogus", "domain", "define", "--apply", "--", "-")
	if after, _ := os.ReadFile(domainPath); !bytes.Equal(before, after) {
		t.Fatalf("define --apply with bogus --format wrote disk!")
	}
	runMetaBin(t, dir, "itmes: []\n", 2, "domain", "define", "--apply", "-")
	runMetaBin(t, dir, "{}\n", 2, "domain", "define", "--apply", "-")
	runMetaBin(t, dir, "project: {}\n", 2, "domain", "define", "--apply", "-")
	runMetaBin(t, dir, validOne+"\n---\nitmes: []\n", 2, "domain", "define", "--apply", "-")
	runMetaBin(t, dir, `items: [{id: r1, concept: conformist, name: r1, evidence: [{source_kind: developer_decision, source: Design, quote: Adopts upstream., yes: [one_relationship, connected, adopts_model], no: [translation, shared_subset, shared_language]}]}]`, 2, "domain", "define", "--apply", "-")
	runMetaBin(t, dir, `items: [{id: lending, concept: bounded_context, name: lending, definition: Book loans., facts: {model_boundary: true, setting: true, consistent_terms: true}}]`, 2, "domain", "define", "--dry-run", "-")
	runMetaBin(t, dir, "itmes: []\n", 2, "domain", "classify", "-")
	runMetaBin(t, dir, "items: [{id: x}]\n---\nitmes: []\n", 2, "domain", "classify", "-")
	if after, _ := os.ReadFile(domainPath); !bytes.Equal(before, after) {
		t.Fatalf("rejected define inputs wrote disk!")
	}

	streamFile := filepath.Join(dir, "batches.ndjson")
	line := `{"items":[{"id":"e1","label":"Tracked item","check":["entity"],"facts":{"identity":true,"continuity":true}}]}` + "\n"
	if err := os.WriteFile(streamFile, []byte(line+line), 0o644); err != nil {
		t.Fatalf("write stream file: %v", err)
	}
	streamOut := runMetaBin(t, dir, "", 0, "domain", "classify", "--stream", streamFile)
	if lines := strings.Split(strings.TrimSpace(streamOut), "\n"); len(lines) != 2 {
		t.Fatalf("expected 2 NDJSON lines from positional stream file, got %d:\n%s", len(lines), streamOut)
	}

	openMD := runMetaBin(t, dir, "items: [{id: blank, label: Open candidate}]\n", 0, "domain", "classify", "--format", "md", "-")
	if !strings.Contains(openMD, "\n5. `") {
		t.Fatalf("expected all top-5 questions in Markdown output:\n%s", openMD)
	}
	compactOut := runMetaBin(t, dir, "items: [{id: agg, check: [aggregate], facts: {invariant_boundary: true, immediate_exclusivity_required: true}}]\n", 0, "domain", "classify", "--compact", "--audience", "owner", "--format", "json", "-")
	if !strings.Contains(compactOut, `"status":"Deferred"`) || strings.Contains(compactOut, `"next_questions"`) {
		t.Fatalf("expected compact owner classify to preserve Deferred and omit developer questions:\n%s", compactOut)
	}
	scopedSchema := runMetaBin(t, dir, "", 0, "domain", "schema", "--concepts", "entity,invariant", "--format", "json")
	if !strings.Contains(scopedSchema, `"value_object"`) || strings.Contains(scopedSchema, `"big_ball_of_mud"`) {
		t.Fatalf("expected scoped concept schema:\n%s", scopedSchema)
	}

	otherDir := t.TempDir()
	runMetaBin(t, otherDir, "", 0, "init")
	otherDry := runMetaBin(t, otherDir, validOne, 0, "domain", "define", "--dry-run", "--format", "json", "-")
	var otherGuard struct {
		Revision string `json:"revision"`
		Digest   string `json:"digest"`
	}
	if err := json.Unmarshal([]byte(otherDry), &otherGuard); err != nil || otherGuard.Revision == "" || otherGuard.Digest == "" {
		t.Fatalf("dry-run otherDir: err=%v out=%s", err, otherDry)
	}
	runMetaBin(t, otherDir, validOne, 0, "domain", "define", "--expected-revision", otherGuard.Revision, "--digest", otherGuard.Digest, "--apply", "-")
	discJSON := runMetaBin(t, dir, "", 0, "--format", "json", "domain", "discover", "--terms", "lending", otherDir)
	if !strings.Contains(discJSON, `"name": "lending"`) {
		t.Fatalf("expected --format json meta discover <otherDir> to read otherDir, got:\n%s", discJSON)
	}
	discNoColor := runMetaBin(t, dir, "", 0, "--no-color", "domain", "discover", "--terms", "lending", otherDir)
	if !strings.Contains(discNoColor, "lending") {
		t.Fatalf("expected --no-color meta discover <otherDir> to read otherDir, got:\n%s", discNoColor)
	}

	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	extSrc, err := os.ReadFile(filepath.Join(repoRoot, ".arclint", "extensions", "anti_slop.ts"))
	if err != nil {
		t.Fatalf("read anti_slop.ts: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".arclint", "extensions"), 0o755); err != nil {
		t.Fatalf("mkdir extensions: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".arclint", "extensions", "anti_slop.ts"), extSrc, 0o644); err != nil {
		t.Fatalf("write anti_slop.ts: %v", err)
	}
	rulesYAML := `zones:
  domain_recording:
    description: Domain file.
    paths: ["domain.arclint.yaml"]
rules:
  vocabulary/no-adapter-names-in-domain-recording:
    on: domain_recording
    uses: no-adapter-vocabulary-in-domain
    with: {terms: [cobra]}
    rationale: Keep adapter names out of domain text.
`
	if err := os.WriteFile(filepath.Join(dir, "rules.arclint.yaml"), []byte(rulesYAML), 0o644); err != nil {
		t.Fatalf("write rules.arclint.yaml: %v", err)
	}
	for _, phrase := range []string{"Uses Cobra commands.", "Managed by CobraHandler.", "Built with Co bra."} {
		bad := `items: [{id: lending, concept: bounded_context, name: lending, definition: "` + phrase + `", evidence: [{source_kind: owner_answer, source: Owner, quote: Lending handles loans., yes: [setting]}, {source_kind: developer_decision, source: Design, quote: Lending is a model boundary., yes: [model_boundary, consistent_terms]}]}]`
		out := runMetaBin(t, dir, bad, 1, "domain", "define", "--apply", "-")
		if !strings.Contains(strings.ToLower(out), "cobra") {
			t.Fatalf("expected adapter-vocab violation for %q, got:\n%s", phrase, out)
		}
		if after, _ := os.ReadFile(domainPath); !bytes.Equal(before, after) {
			t.Fatalf("adapter-vocab violation %q wrote disk!", phrase)
		}
	}
}

func TestMetaEndToEndMultiContextTrapsAndCMLDiscover(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runMetaBin(t, dir, "", 0, "init")

	classifyInput := `
items:
  - {id: catalog-ctx, context: catalog, check: [bounded_context], facts: {model_boundary: true, setting: true, consistent_terms: true}}
  - {id: lending-ctx, context: lending, check: [bounded_context], facts: {model_boundary: true, setting: true, consistent_terms: true}}
  - {id: shared-copy-term, check: [ubiquitous_language], facts: {shared_vocabulary: false}}
  - {id: loan-boundary, context: lending, check: [aggregate], facts: {cluster: true, one_root: true, atomic_change: true, temporary_reference: true, enforcement: true, immediate_exclusivity_required: true}}
  - {id: Loan, context: lending, check: [aggregate_root, entity, value_object], facts: {identity: true, continuity: true, immutable: true}}
  - {id: CallNumber, context: lending, check: [value_object, entity], facts: {value_equality: true, characteristic: true, immutable: true, identity: false}}
  - {id: one-active-loan, context: lending, check: [invariant, assertion], facts: {expert_rule: true, observable: true, immediate_exclusivity_required: true, explicit_guarantee: true, operation_guarantee: false}}
  - {id: non-empty-barcode, context: lending, check: [invariant], facts: {expert_rule: false, observable: false}}
  - {id: renew-extends-due-date, context: lending, check: [assertion, invariant], facts: {explicit_guarantee: true, operation_guarantee: true, observable: false}}
  - {id: FineCalculator, context: lending, check: [domain_service, application_service], facts: {standalone: true, natural_owner: false, business_decision: true, use_case_flow: false}}
  - {id: CheckoutCoordinator, context: lending, check: [application_service, domain_service], facts: {use_case_flow: true, delegation: true, business_decision: false}}
  - {id: LoanRepository, context: lending, check: [repository], facts: {root_access: true, collection: true, storage_hidden: true}}
  - {id: LoanFactory, context: lending, check: [factory], facts: {creation_encapsulated: true, valid_creation: true}}
  - {id: LoanReturned, context: lending, check: [domain_event], facts: {happened: true, expert_interest: true}}
  - {id: OverdueLoanPolicy, context: lending, check: [specification], facts: {predicate: true, separate_criterion: true}}
  - {id: BorrowBookCmd, context: lending, check: [command, query], facts: {changes_state: true, returns_information: false}}
  - {id: ActiveLoansQuery, context: lending, check: [query, command], facts: {returns_information: true, changes_state: false}}
links:
  - [catalog-ctx, homonym_splits, shared-copy-term]
  - [lending-ctx, homonym_splits, shared-copy-term]
  - [one-active-loan, governs_boundary, loan-boundary]
  - [Loan, root_candidate_of, loan-boundary]
`
	clsOut := runMetaBin(t, dir, classifyInput, 0, "domain", "classify", "--format", "json", "-")
	var clsRep struct {
		Items []struct {
			ID       string      `json:"id"`
			Splits   [][2]string `json:"splits"`
			Verdicts []struct {
				Concept     string `json:"concept"`
				Status      string `json:"status"`
				Action      string `json:"action"`
				ArclintKind string `json:"arclint_kind"`
			} `json:"verdicts"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(clsOut), &clsRep); err != nil {
		t.Fatalf("decode classify JSON: %v\n%s", err, clsOut)
	}
	verdictOf := func(id, concept string) (string, string, string) {
		for _, it := range clsRep.Items {
			if it.ID == id {
				for _, v := range it.Verdicts {
					if v.Concept == concept {
						return v.Status, v.Action, v.ArclintKind
					}
				}
			}
		}
		return "", "", ""
	}
	if st, act, _ := verdictOf("Loan", "entity"); st != "Supported" || act != "record" {
		t.Fatalf("immutable entity Loan = %s/%s", st, act)
	}
	if st, _, _ := verdictOf("Loan", "aggregate_root"); st != "Supported" {
		t.Fatalf("sole root Loan = %s", st)
	}
	if st, _, _ := verdictOf("non-empty-barcode", "invariant"); st != "Contradicted" {
		t.Fatalf("programming guard = %s", st)
	}
	if st, act, kind := verdictOf("CheckoutCoordinator", "application_service"); st != "Supported" || act != "exclude_from_domain" || kind != "not_recorded" {
		t.Fatalf("application_service = %s/%s/%s", st, act, kind)
	}

	domainPath := filepath.Join(dir, "domain.arclint.yaml")
	beforeDisk, _ := os.ReadFile(domainPath)
	for name, badYAML := range map[string]string{
		"app-and-open": `items:
  - {id: CheckoutCoordinator, concept: application_service, context: lending, definition: Coordinates workflow., evidence: [{source_kind: owner_answer, source: Owner, quote: No business decision., no: [business_decision]}, {source_kind: developer_decision, source: Design, quote: Orchestrates use case., yes: [use_case_flow, delegation]}]}
  - {id: UnverifiedVO, concept: value_object, context: lending, definition: Missing evidence., evidence: [{source_kind: developer_decision, source: Design, quote: Replaced on change., yes: [immutable]}]}`,
		"unverified-relation": `relations: [{from: catalog, to: lending, kind: conformist, description: Unverified.}]`,
		"unverified-repo": `items:
  - {id: lending, concept: bounded_context, name: lending, definition: Loans., evidence: [{source_kind: owner_answer, source: Owner, quote: Lending handles loans., yes: [setting]}, {source_kind: developer_decision, source: Design, quote: Model boundary., yes: [model_boundary, consistent_terms]}]}
  - {id: Loan, concept: aggregate, context: lending, name: Loan, definition: Checkout., repository: FakeRepo, evidence: [{source_kind: owner_answer, source: Owner, quote: Block conflicts immediately., yes: [immediate_exclusivity_required, invariant_boundary]}, {source_kind: developer_decision, source: Design, quote: Single transactional root., yes: [cluster, one_root, atomic_change, temporary_reference, enforcement]}]}`,
		"root-without-aggregate": `items:
  - {id: lending, concept: bounded_context, name: lending, definition: Loans., evidence: [{source_kind: owner_answer, source: Owner, quote: Lending handles loans., yes: [setting]}, {source_kind: developer_decision, source: Design, quote: Model boundary., yes: [model_boundary, consistent_terms]}]}
  - {id: Loan, concept: aggregate_root, context: lending, name: Loan, definition: Checkout., evidence: [{source_kind: owner_answer, source: Owner, quote: Tracked individually., yes: [identity, continuity]}, {source_kind: developer_decision, source: Design, quote: Root entity., yes: [root_entity]}]}`,
		"root-unverified-repo-on-new-aggregate": `items:
  - {id: lending, concept: bounded_context, name: lending, definition: Loans., evidence: [{source_kind: owner_answer, source: Owner, quote: Lending handles loans., yes: [setting]}, {source_kind: developer_decision, source: Design, quote: Model boundary., yes: [model_boundary, consistent_terms]}]}
  - {id: LoanAgg, concept: aggregate, context: lending, name: Loan, definition: Checkout., identity: LoanID, evidence: [{source_kind: owner_answer, source: Owner, quote: Block conflicts immediately., yes: [immediate_exclusivity_required, invariant_boundary]}, {source_kind: developer_decision, source: Design, quote: Single transactional root., yes: [cluster, one_root, atomic_change, temporary_reference, enforcement]}]}
  - {id: LoanRoot, concept: aggregate_root, context: lending, name: Loan, repository: NotARepo, factory: NotAFactory, evidence: [{source_kind: owner_answer, source: Owner, quote: Tracked individually., yes: [identity, continuity]}, {source_kind: developer_decision, source: Design, quote: Root entity., yes: [root_entity]}]}`,
	} {
		runMetaBin(t, dir, badYAML, 1, "domain", "define", "--apply", "-")
		if after, _ := os.ReadFile(domainPath); !bytes.Equal(beforeDisk, after) {
			t.Fatalf("refused define %s wrote disk!", name)
		}
	}

	goodDefine := `
project: {name: library, description: Community lending and catalog management.}
items:
  - {id: catalog, concept: bounded_context, name: catalog, definition: Bibliographic records and holdings., evidence: [{source_kind: owner_answer, source: Owner, quote: Catalog manages bibliographic titles., yes: [setting]}, {source_kind: developer_decision, source: Design, quote: Catalog model boundary., yes: [model_boundary, consistent_terms]}]}
  - {id: lending, concept: bounded_context, name: lending, definition: "Member loans, renewals, and fines.", evidence: [{source_kind: owner_answer, source: Owner, quote: Lending manages loans., yes: [setting]}, {source_kind: developer_decision, source: Design, quote: Lending model boundary., yes: [model_boundary, consistent_terms]}]}
  - {id: Loan, concept: aggregate, context: lending, name: Loan, definition: Active checkout of one copy., identity: LoanID, evidence: [{source_kind: owner_answer, source: Owner, quote: Block conflicts immediately., yes: [immediate_exclusivity_required, invariant_boundary]}, {source_kind: developer_decision, source: Design, quote: Single transactional root., yes: [cluster, one_root, atomic_change, temporary_reference, enforcement]}]}
  - {id: LoanRepository, concept: repository, context: lending, owner: Loan, name: LoanRepository, evidence: [{source_kind: developer_decision, source: Design, quote: Collection-style store., yes: [root_access, collection, storage_hidden]}]}
  - {id: LoanFactory, concept: factory, context: lending, owner: Loan, name: LoanFactory, evidence: [{source_kind: developer_decision, source: Design, quote: Encapsulates valid Loan creation., yes: [creation_encapsulated, valid_creation]}]}
  - {id: CallNumber, concept: value_object, context: lending, name: CallNumber, definition: Shelf locator assigned by classification., evidence: [{source_kind: owner_answer, source: Owner, quote: Equal by code text., yes: [value_equality, characteristic], no: [identity]}, {source_kind: developer_decision, source: Design, quote: Immutable value., yes: [immutable]}]}
  - {id: one-active-loan, concept: invariant, context: lending, owner: Loan, name: one-active-loan, statement: One copy has at most one active loan., evidence: [{source_kind: owner_answer, source: Owner, quote: Never two active loans., yes: [expert_rule, observable, immediate_exclusivity_required]}]}
  - {id: renew-extends-due-date, concept: assertion, context: lending, owner: Loan, name: renew-extends-due-date, on: Renew, statement: Renewing extends the due date by fourteen days., evidence: [{source_kind: owner_answer, source: Owner, quote: Applies to Renew., no: [observable]}, {source_kind: developer_decision, source: Design, quote: Explicit guarantee on Renew., yes: [explicit_guarantee, operation_guarantee]}]}
  - {id: LoanReturned, concept: domain_event, context: lending, name: LoanReturned, definition: A borrowed copy was returned to stock., raised_by: Loan, evidence: [{source_kind: owner_answer, source: Owner, quote: Staff care when returned., yes: [happened, expert_interest]}]}
  - {id: FineCalculator, concept: domain_service, context: lending, name: FineCalculator, definition: Computes overdue fines from policy schedules., evidence: [{source_kind: owner_answer, source: Owner, quote: Decides overdue fines., yes: [business_decision]}, {source_kind: developer_decision, source: Design, quote: Standalone service., yes: [standalone], no: [natural_owner, use_case_flow]}]}
  - {id: zero-fine-on-time, concept: assertion, context: lending, owner: FineCalculator, name: zero-fine-on-time, on: CalculateFine, statement: Returned copies on or before their due date incur zero fine., evidence: [{source_kind: owner_answer, source: Owner, quote: Applies to CalculateFine., no: [observable]}, {source_kind: developer_decision, source: Design, quote: Explicit operation guarantee., yes: [explicit_guarantee, operation_guarantee]}]}
  - {id: OverdueLoanPolicy, concept: specification, context: lending, name: OverdueLoanPolicy, definition: Identifies active loans past their due date., evidence: [{source_kind: owner_answer, source: Owner, quote: Matches overdue loans., yes: [predicate]}, {source_kind: developer_decision, source: Design, quote: Separate criterion., yes: [separate_criterion]}]}
  - {id: grace-period-days, concept: question, context: lending, name: grace-period-days, text: "Does a three-day grace period apply before fines accrue?"}
relations:
  - {from: catalog, to: lending, kind: conformist, description: Lending consumes catalog titles as published., evidence: [{source_kind: developer_decision, source: Design, quote: Adopts catalog titles without translation., yes: [one_relationship, connected, adopts_model], no: [translation, shared_subset, shared_language]}]}
`
	runMetaBin(t, dir, goodDefine, 0, "domain", "define", "--dry-run", "-")
	if afterDry, _ := os.ReadFile(domainPath); !bytes.Equal(beforeDisk, afterDry) {
		t.Fatalf("dry-run must leave domain.arclint.yaml untouched")
	}
	dryJSON := runMetaBin(t, dir, goodDefine, 0, "domain", "define", "--dry-run", "--format", "json", "-")
	var dryOut struct {
		Status   string `json:"status"`
		Revision string `json:"revision"`
		Digest   string `json:"digest"`
		Diff     struct {
			Created []string `json:"created"`
		} `json:"diff"`
	}
	if err := json.Unmarshal([]byte(dryJSON), &dryOut); err != nil || dryOut.Status != "dry_run" || dryOut.Revision == "" || dryOut.Digest == "" || len(dryOut.Diff.Created) == 0 {
		t.Fatalf("unexpected dry-run JSON: err=%v out=%s", err, dryJSON)
	}
	runMetaBin(t, dir, goodDefine, 1, "domain", "define", "--expected-revision", "sha256:bad", "--apply", "-")
	runMetaBin(t, dir, goodDefine, 1, "domain", "define", "--expected-revision", dryOut.Revision, "--digest", "sha256:bad", "--apply", "-")
	if afterGuard, _ := os.ReadFile(domainPath); !bytes.Equal(beforeDisk, afterGuard) {
		t.Fatalf("failed revision/digest guard modified domain.arclint.yaml")
	}
	applyOut := runMetaBin(t, dir, goodDefine, 0, "domain", "define", "--expected-revision", dryOut.Revision, "--digest", dryOut.Digest, "--apply", "-")
	if !strings.Contains(applyOut, "Created:") || !strings.Contains(applyOut, "Revision:") {
		t.Fatalf("expected structured diff and revision in apply output:\n%s", applyOut)
	}

	saved, err := os.ReadFile(domainPath)
	if err != nil {
		t.Fatalf("read saved domain.arclint.yaml: %v", err)
	}
	if strings.ContainsRune(string(saved), '\u2014') || !strings.Contains(string(saved), "LoanRepository") || !strings.Contains(string(saved), "LoanFactory") {
		t.Fatalf("unexpected saved domain file:\n%s", string(saved))
	}
	rootBypassExisting := `items:
  - {id: LoanRoot, concept: aggregate_root, context: lending, name: Loan, repository: NotARepo, factory: NotAFactory, evidence: [{source_kind: owner_answer, source: Owner, quote: Tracked individually., yes: [identity, continuity]}, {source_kind: developer_decision, source: Design, quote: Root entity., yes: [root_entity]}]}`
	runMetaBin(t, dir, rootBypassExisting, 1, "domain", "define", "--apply", "-")
	if afterRootBypass, _ := os.ReadFile(domainPath); !bytes.Equal(saved, afterRootBypass) {
		t.Fatalf("aggregate_root unverified repo/factory on existing aggregate wrote disk!")
	}
	for name, blankYAML := range map[string]string{
		"whitespace-repo":    `items: [{id: LoanRoot, concept: aggregate_root, context: lending, name: Loan, repository: " ", evidence: [{source_kind: owner_answer, source: Owner, quote: Tracked., yes: [identity, continuity]}, {source_kind: developer_decision, source: Design, quote: Root., yes: [root_entity]}]}]`,
		"whitespace-factory": `items: [{id: LoanRoot, concept: aggregate_root, context: lending, name: Loan, factory: " ", evidence: [{source_kind: owner_answer, source: Owner, quote: Tracked., yes: [identity, continuity]}, {source_kind: developer_decision, source: Design, quote: Root., yes: [root_entity]}]}]`,
		"whitespace-both":    `items: [{id: LoanRoot, concept: aggregate_root, context: lending, name: Loan, repository: " ", factory: " ", evidence: [{source_kind: owner_answer, source: Owner, quote: Tracked., yes: [identity, continuity]}, {source_kind: developer_decision, source: Design, quote: Root., yes: [root_entity]}]}]`,
	} {
		runMetaBin(t, dir, blankYAML, 2, "domain", "define", "--apply", "-")
		if afterBlank, _ := os.ReadFile(domainPath); !bytes.Equal(saved, afterBlank) {
			t.Fatalf("%s modified domain.arclint.yaml!", name)
		}
	}
	yamlDisc := runMetaBin(t, dir, "", 0, "domain", "discover", "--context", "lending", "--level", "3", "--format", "json")
	if !strings.Contains(yamlDisc, `"open_questions"`) || !strings.Contains(yamlDisc, `"grace-period-days"`) {
		t.Fatalf("expected open_questions in YAML discover: %s", yamlDisc)
	}
	runMetaBin(t, dir, "", 0, "domain", "export", "domain.arclint.cml")
	cmlDir := t.TempDir()
	cmlBytes, err := os.ReadFile(filepath.Join(dir, "domain.arclint.cml"))
	if err != nil {
		t.Fatalf("read exported cml: %v", err)
	}
	if err := os.WriteFile(filepath.Join(cmlDir, "domain.arclint.cml"), cmlBytes, 0o644); err != nil {
		t.Fatalf("write cml copy: %v", err)
	}
	_ = os.Remove(filepath.Join(dir, "domain.arclint.cml"))
	cmlDisc := runMetaBin(t, cmlDir, "", 0, "domain", "discover", "--terms", "Loan", "--format", "json")
	if !strings.Contains(cmlDisc, `"found": true`) || !strings.Contains(cmlDisc, `"Loan"`) {
		t.Fatalf("expected valid CML discover: %s", cmlDisc)
	}
	checkOut := runMetaBin(t, dir, "", 0, "check", ".")
	if !strings.Contains(checkOut, "0 active finding") {
		t.Fatalf("expected 0 active findings from arclint check ., got:\n%s", checkOut)
	}
}

func TestMetaDiscoverEvaluateDefineRoundTrip(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runMetaBin(t, dir, "", 0, "init")

	discRaw := runMetaBin(t, dir, "", 0, "domain", "discover", "--terms", "CallNumber", "--claims", "value_object", "--format", "json")
	var disc struct {
		Revision   string `json:"revision"`
		Concepts   []any  `json:"concepts"`
		Predicates []any  `json:"predicates"`
	}
	if err := json.Unmarshal([]byte(discRaw), &disc); err != nil || disc.Revision == "" || len(disc.Concepts) < 2 || len(disc.Predicates) == 0 {
		t.Fatalf("unexpected discover output: err=%v raw=%s", err, discRaw)
	}

	presOut := runMetaBin(t, dir, `{"intent":"presentation"}`, 0, "domain", "evaluate", "--format", "json", "-")
	if !strings.Contains(presOut, `"no_domain_change"`) {
		t.Fatalf("expected presentation short-circuit:\n%s", presOut)
	}

	focusOut := runMetaBin(t, dir, `{"items":[{"id":"lending/CallNumber"}]}`, 0, "domain", "evaluate", "--format", "json", "-")
	if !strings.Contains(focusOut, `"needs_focus"`) || !strings.Contains(focusOut, `"canonical_claims"`) {
		t.Fatalf("expected needs_focus without unrestricted ranking:\n%s", focusOut)
	}

	runMetaBin(t, dir, `{"items":[{"id":"lending/CallNumber","claim":"value_object","evidence":[{"source_kind":"assumption","source":"agent","quote":"guess","yes":["value_equality"]}]}]}`, 2, "domain", "evaluate", "--format", "json", "-")

	evalReq := `{
  "expected_revision": "` + disc.Revision + `",
  "project": {"name": "library", "description": "Catalog and member lending."},
  "items": [
    {
      "id": "lending",
      "name": "lending",
      "claim": "bounded_context",
      "definition": "Member loans and shelf locators.",
      "evidence": [
        {"source_kind": "owner_answer", "source": "Owner", "quote": "Lending is the operational setting for member loans.", "yes": ["setting"]},
        {"source_kind": "developer_decision", "source": "design", "quote": "Lending forms its own model boundary with consistent terms.", "yes": ["model_boundary", "consistent_terms"]}
      ]
    },
    {
      "id": "lending/CallNumber",
      "context": "lending",
      "name": "CallNumber",
      "claim": "value_object",
      "definition": "Shelf locator code.",
      "evidence": [
        {"source_kind": "owner_answer", "source": "Owner", "quote": "Two call numbers with the same code are identical.", "yes": ["value_equality", "characteristic"], "no": ["identity"]},
        {"source_kind": "developer_decision", "source": "design", "quote": "CallNumber values are replaced rather than mutated.", "yes": ["immutable"]}
      ]
    }
  ]
}`
	evalRaw := runMetaBin(t, dir, evalReq, 0, "domain", "evaluate", "--format", "json", "-")
	var evalOut struct {
		Status        string          `json:"status"`
		DefineRequest json.RawMessage `json:"define_request"`
	}
	if err := json.Unmarshal([]byte(evalRaw), &evalOut); err != nil || evalOut.Status != "ready_to_define" || len(evalOut.DefineRequest) == 0 {
		t.Fatalf("expected ready_to_define with define_request: err=%v raw=%s", err, evalRaw)
	}

	applyOut := runMetaBin(t, dir, string(evalOut.DefineRequest), 0, "domain", "define", "--apply", "--format", "json", "-")
	if !strings.Contains(applyOut, `"applied": true`) {
		t.Fatalf("expected define --apply to succeed from evaluate define_request:\n%s", applyOut)
	}

	staleOut := runMetaBin(t, dir, string(evalOut.DefineRequest), 1, "domain", "define", "--apply", "--format", "json", "-")
	if !strings.Contains(staleOut, `"stale_revision"`) {
		t.Fatalf("expected replaying stale define_request to fail closed:\n%s", staleOut)
	}

	checkOut := runMetaBin(t, dir, "", 0, "check", ".")
	if !strings.Contains(checkOut, "0 active finding") {
		t.Fatalf("expected 0 active findings after discover->evaluate->define:\n%s", checkOut)
	}
}

func TestAgentsMCPStdioWorkbench(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runMetaBin(t, dir, "", 0, "init")
	domainPath := filepath.Join(dir, "domain.arclint.yaml")
	beforeDisk, _ := os.ReadFile(domainPath)

	cmd := exec.Command(binPath, "agents", "mcp", dir)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("stdin pipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start agents mcp: %v", err)
	}
	reader := bufio.NewReader(stdout)
	send := func(v any) {
		t.Helper()
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("marshal request: %v", err)
		}
		if _, err := io.WriteString(stdin, string(raw)+"\n"); err != nil {
			t.Fatalf("write request: %v", err)
		}
	}
	recv := func() map[string]any {
		t.Helper()
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read response: %v (stderr=%s)", err, stderr.String())
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(line), &out); err != nil {
			t.Fatalf("non-JSON-RPC line on stdout: %q (%v)", line, err)
		}
		return out
	}

	send(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-06-18",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "e2e", "version": "1.0"},
		},
	})
	_ = recv()
	send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized", "params": map[string]any{}})

	send(map[string]any{"jsonrpc": "2.0", "id": 2, "method": "tools/list", "params": map[string]any{}})
	listMsg := recv()
	listRaw, _ := json.Marshal(listMsg["result"])
	if !strings.Contains(string(listRaw), `"domain_discover"`) || !strings.Contains(string(listRaw), `"domain_evaluate"`) || !strings.Contains(string(listRaw), `"domain_define"`) || !strings.Contains(string(listRaw), `"domain_remove"`) {
		t.Fatalf("unexpected tools/list: %s", string(listRaw))
	}

	send(map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{
			"name":      "domain_discover",
			"arguments": map[string]any{"terms": []string{"CallNumber"}, "claims": []string{"value_object"}},
		},
	})
	discText := extractMCPToolText(t, recv())
	var disc struct {
		Revision string `json:"revision"`
	}
	if err := json.Unmarshal([]byte(discText), &disc); err != nil || disc.Revision == "" {
		t.Fatalf("invalid discover payload: %s", discText)
	}

	send(map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "tools/call",
		"params": map[string]any{
			"name": "domain_evaluate",
			"arguments": map[string]any{
				"expected_revision": disc.Revision,
				"project":           map[string]any{"name": "library", "description": "Catalog and member lending."},
				"items": []map[string]any{
					{
						"id": "lending", "name": "lending", "claim": "bounded_context", "definition": "Member loans and holdings.",
						"evidence": []map[string]any{
							{"source_kind": "owner_answer", "source": "Owner", "quote": "Lending is the operational setting for loans.", "yes": []string{"setting"}},
							{"source_kind": "developer_decision", "source": "design", "quote": "Lending is its own model boundary.", "yes": []string{"model_boundary", "consistent_terms"}},
						},
					},
					{
						"id": "lending/CallNumber", "context": "lending", "name": "CallNumber", "claim": "value_object", "definition": "Shelf locator code.",
						"evidence": []map[string]any{
							{"source_kind": "owner_answer", "source": "Owner", "quote": "Equal by code value.", "yes": []string{"value_equality", "characteristic"}, "no": []string{"identity"}},
							{"source_kind": "developer_decision", "source": "design", "quote": "Replaced rather than mutated.", "yes": []string{"immutable"}},
						},
					},
				},
			},
		},
	})
	evalText := extractMCPToolText(t, recv())
	var evalRes struct {
		Status        string         `json:"status"`
		DefineRequest map[string]any `json:"define_request"`
	}
	if err := json.Unmarshal([]byte(evalText), &evalRes); err != nil || evalRes.Status != "ready_to_define" || evalRes.DefineRequest == nil {
		t.Fatalf("unexpected evaluate payload: %s", evalText)
	}

	tampered := map[string]any{}
	for k, v := range evalRes.DefineRequest {
		tampered[k] = v
	}
	tampered["digest"] = "sha256:bad"
	send(map[string]any{
		"jsonrpc": "2.0", "id": 5, "method": "tools/call",
		"params": map[string]any{"name": "domain_define", "arguments": tampered},
	})
	badMsg := recv()
	badRes := badMsg["result"].(map[string]any)
	if isErr, _ := badRes["isError"].(bool); !isErr {
		t.Fatalf("expected isError=true for tampered digest: %v", badMsg)
	}
	if afterBad, _ := os.ReadFile(domainPath); !bytes.Equal(beforeDisk, afterBad) {
		t.Fatalf("tampered MCP domain_define wrote disk")
	}

	send(map[string]any{
		"jsonrpc": "2.0", "id": 6, "method": "tools/call",
		"params": map[string]any{"name": "domain_define", "arguments": evalRes.DefineRequest},
	})
	defText := extractMCPToolText(t, recv())
	var defRes struct {
		Applied  bool   `json:"applied"`
		Revision string `json:"revision"`
	}
	if err := json.Unmarshal([]byte(defText), &defRes); err != nil || !defRes.Applied || defRes.Revision == "" {
		t.Fatalf("expected MCP domain_define applied=true with revision: %s", defText)
	}

	afterDefineDisk, _ := os.ReadFile(domainPath)
	send(map[string]any{
		"jsonrpc": "2.0", "id": 7, "method": "tools/call",
		"params": map[string]any{
			"name": "domain_remove",
			"arguments": map[string]any{
				"expected_revision": disc.Revision,
				"concept":           "value_object",
				"context":           "lending",
				"name":              "CallNumber",
			},
		},
	})
	staleRemMsg := recv()
	staleRemRes := staleRemMsg["result"].(map[string]any)
	staleRemText := extractMCPToolText(t, staleRemMsg)
	if isErr, _ := staleRemRes["isError"].(bool); !isErr || !strings.Contains(staleRemText, "stale_revision") {
		t.Fatalf("expected stale_revision error from MCP domain_remove, got res=%v text=%s", staleRemRes, staleRemText)
	}
	if curDisk, _ := os.ReadFile(domainPath); !bytes.Equal(afterDefineDisk, curDisk) {
		t.Fatalf("stale MCP domain_remove mutated disk")
	}

	send(map[string]any{
		"jsonrpc": "2.0", "id": 8, "method": "tools/call",
		"params": map[string]any{
			"name": "domain_remove",
			"arguments": map[string]any{
				"expected_revision": defRes.Revision,
				"concept":           "value_object",
				"context":           "lending",
				"name":              "CallNumber",
			},
		},
	})
	remMsg := recv()
	remRes := remMsg["result"].(map[string]any)
	remText := extractMCPToolText(t, remMsg)
	if isErr, _ := remRes["isError"].(bool); isErr || !strings.Contains(remText, `"removed":true`) || !strings.Contains(remText, `"value_object:lending/CallNumber"`) {
		t.Fatalf("expected MCP domain_remove removed=true for CallNumber, got res=%v text=%s", remRes, remText)
	}

	_ = stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("agents mcp exited with error: %v (stderr=%s)", err, stderr.String())
	}
	checkOut := runMetaBin(t, dir, "", 0, "check", ".")
	if !strings.Contains(checkOut, "0 active finding") {
		t.Fatalf("expected 0 active findings after MCP domain_define:\n%s", checkOut)
	}
}

func TestEvidenceSourceCompatibilityMCPAndCLIParity(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runMetaBin(t, dir, "", 0, "init")
	domainPath := filepath.Join(dir, "domain.arclint.yaml")
	beforeDisk, _ := os.ReadFile(domainPath)

	badPayload := `{
  "items": [{
    "id": "lending/Loan",
    "context": "lending",
    "name": "Loan",
    "claim": "aggregate",
    "definition": "Active checkout.",
    "identity": "LoanID",
    "evidence": [{
      "source_kind": "owner_answer",
      "source": "Owner",
      "quote": "Every loan has its own id.",
      "yes": ["one_root"]
    }]
  }]
}`
	cliEvalErr := runMetaBin(t, dir, badPayload, 2, "domain", "evaluate", "--format", "json", "-")
	if !strings.Contains(cliEvalErr, "EVIDENCE_SOURCE_MISMATCH") || !strings.Contains(cliEvalErr, "one_root") {
		t.Fatalf("expected CLI meta evaluate EVIDENCE_SOURCE_MISMATCH, got:\n%s", cliEvalErr)
	}
	cliDefErr := runMetaBin(t, dir, badPayload, 2, "domain", "define", "--apply", "--format", "json", "-")
	if !strings.Contains(cliDefErr, "EVIDENCE_SOURCE_MISMATCH") || !strings.Contains(cliDefErr, "one_root") {
		t.Fatalf("expected CLI meta define EVIDENCE_SOURCE_MISMATCH, got:\n%s", cliDefErr)
	}
	if afterCLI, _ := os.ReadFile(domainPath); !bytes.Equal(beforeDisk, afterCLI) {
		t.Fatalf("rejected CLI meta define mutated disk")
	}

	cmd := exec.Command(binPath, "agents", "mcp", dir)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		t.Fatalf("stdin pipe: %v", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start mcp: %v", err)
	}
	reader := bufio.NewReader(stdout)
	send := func(v any) {
		t.Helper()
		raw, _ := json.Marshal(v)
		_, _ = io.WriteString(stdin, string(raw)+"\n")
	}
	recv := func() map[string]any {
		t.Helper()
		line, err := reader.ReadString('\n')
		if err != nil {
			t.Fatalf("read mcp: %v (stderr=%s)", err, stderr.String())
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(line), &out); err != nil {
			t.Fatalf("unmarshal mcp: %v", err)
		}
		return out
	}

	send(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "initialize",
		"params": map[string]any{
			"protocolVersion": "2025-06-18",
			"capabilities":    map[string]any{},
			"clientInfo":      map[string]any{"name": "parity", "version": "1.0"},
		},
	})
	_ = recv()
	send(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized", "params": map[string]any{}})

	send(map[string]any{
		"jsonrpc": "2.0", "id": 2, "method": "tools/call",
		"params": map[string]any{
			"name": "domain_evaluate",
			"arguments": map[string]any{
				"items": []map[string]any{{
					"id": "lending/Loan", "context": "lending", "name": "Loan", "claim": "aggregate",
					"evidence": []map[string]any{{
						"source_kind": "owner_answer", "source": "Owner", "quote": "Every loan has its own id.",
						"no": []string{"one_root"},
					}},
				}},
			},
		},
	})
	badEvalMsg := recv()
	badEvalRes := badEvalMsg["result"].(map[string]any)
	badEvalText := extractMCPToolText(t, badEvalMsg)
	if isErr, _ := badEvalRes["isError"].(bool); !isErr || !strings.Contains(badEvalText, "EVIDENCE_SOURCE_MISMATCH") {
		t.Fatalf("expected MCP domain_evaluate EVIDENCE_SOURCE_MISMATCH, got res=%v text=%s", badEvalRes, badEvalText)
	}

	send(map[string]any{
		"jsonrpc": "2.0", "id": 3, "method": "tools/call",
		"params": map[string]any{"name": "domain_discover", "arguments": map[string]any{"terms": []string{"Loan"}}},
	})
	discText := extractMCPToolText(t, recv())
	var disc struct {
		Revision string `json:"revision"`
	}
	if err := json.Unmarshal([]byte(discText), &disc); err != nil || disc.Revision == "" {
		t.Fatalf("discover revision: %s", discText)
	}

	send(map[string]any{
		"jsonrpc": "2.0", "id": 4, "method": "tools/call",
		"params": map[string]any{
			"name": "domain_define",
			"arguments": map[string]any{
				"expected_revision": disc.Revision,
				"digest":            "sha256:placeholder",
				"items": []map[string]any{{
					"id": "lending/Loan", "context": "lending", "name": "Loan", "claim": "aggregate",
					"evidence": []map[string]any{{
						"source_kind": "owner_answer", "source": "Owner", "quote": "Loan is root.",
						"yes": []string{"one_root"},
					}},
				}},
			},
		},
	})
	badDefMsg := recv()
	badDefRes := badDefMsg["result"].(map[string]any)
	badDefText := extractMCPToolText(t, badDefMsg)
	if isErr, _ := badDefRes["isError"].(bool); !isErr || !strings.Contains(badDefText, "EVIDENCE_SOURCE_MISMATCH") {
		t.Fatalf("expected MCP domain_define EVIDENCE_SOURCE_MISMATCH, got res=%v text=%s", badDefRes, badDefText)
	}
	if afterMCP, _ := os.ReadFile(domainPath); !bytes.Equal(beforeDisk, afterMCP) {
		t.Fatalf("rejected MCP domain_define mutated disk")
	}

	_ = stdin.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("agents mcp wait: %v (stderr=%s)", err, stderr.String())
	}
}

func extractMCPToolText(t *testing.T, msg map[string]any) string {
	t.Helper()
	res, ok := msg["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result in MCP response: %v", msg)
	}
	content, ok := res["content"].([]any)
	if !ok || len(content) == 0 {
		t.Fatalf("missing content in MCP response: %v", msg)
	}
	first, ok := content[0].(map[string]any)
	if !ok {
		t.Fatalf("unexpected content entry: %v", content[0])
	}
	text, _ := first["text"].(string)
	return text
}

func extractJSONBlock(t *testing.T, md, heading string) string {
	t.Helper()
	idx := strings.Index(md, heading)
	if idx < 0 {
		t.Fatalf("heading %q not found:\n%s", heading, md)
	}
	rest := md[idx:]
	start := strings.Index(rest, "```json\n")
	if start < 0 {
		t.Fatalf("json fence not found after %q", heading)
	}
	body := rest[start+len("```json\n"):]
	end := strings.Index(body, "\n```")
	if end < 0 {
		t.Fatalf("closing fence not found after %q", heading)
	}
	return body[:end+1]
}

func TestDomainLibrarianReferenceExamplesExecuteCleanly(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join(repoRoot(t), ".agents", "skills", "arclint-domain", "references", "examples.md"))
	if err != nil {
		t.Fatalf("read examples.md: %v", err)
	}
	md := string(raw)
	if strings.ContainsRune(md, '\u2014') {
		t.Fatalf("examples.md contains an em dash")
	}

	dir := t.TempDir()
	runMetaBin(t, dir, "", 0, "init")
	runMetaBin(t, dir, "", 0, "domain", "define", "bounded_context", "lending", "--definition", "Member loans and overdue fines.")

	discRaw := runMetaBin(t, dir, "", 0, "domain", "discover", "--terms", "Loan,CallNumber", "--claims", "entity,invariant", "--context", "lending", "--level", "3", "--format", "json")
	var disc struct {
		Revision string `json:"revision"`
	}
	if err := json.Unmarshal([]byte(discRaw), &disc); err != nil || disc.Revision == "" {
		t.Fatalf("discover failed: %v %s", err, discRaw)
	}

	evalJSON := strings.ReplaceAll(extractJSONBlock(t, md, "## 2. Evaluate Sourced Claims and Preview Impact"), "sha256:<revision-from-discover>", disc.Revision)
	evalRaw := runMetaBin(t, dir, evalJSON, 0, "domain", "evaluate", "--format", "json", "-")
	var evalOut struct {
		Status        string          `json:"status"`
		Questions     []any           `json:"questions"`
		DefineRequest json.RawMessage `json:"define_request"`
	}
	if err := json.Unmarshal([]byte(evalRaw), &evalOut); err != nil || evalOut.Status != "ready_to_define" || len(evalOut.Questions) != 0 || len(evalOut.DefineRequest) == 0 {
		t.Fatalf("expected ready_to_define with zero questions from examples.md section 2: err=%v out=%s", err, evalRaw)
	}

	defRaw := runMetaBin(t, dir, string(evalOut.DefineRequest), 0, "domain", "define", "--apply", "--format", "json", "-")
	if !strings.Contains(defRaw, `"applied": true`) {
		t.Fatalf("expected applied=true from examples.md section 2 define_request: %s", defRaw)
	}
	if !strings.Contains(md, "usecase/changes-and-reads-its-own-aggregates") {
		t.Fatalf("examples.md must note usecase/changes-and-reads-its-own-aggregates for use_case changes and reads")
	}
	if !strings.Contains(md, "usecase/loaded-aggregates-have-repositories") {
		t.Fatalf("examples.md must note usecase/loaded-aggregates-have-repositories for use_case aggregates")
	}

	assertOptionalExample := func(heading, wantClaim string, checkItem func(id, owner, name string, reads []string, devYes []string) bool) (string, string) {
		t.Helper()
		liveDiscRaw := runMetaBin(t, dir, "", 0, "domain", "discover", "--context", "lending", "--format", "json")
		var liveDisc struct {
			Revision string `json:"revision"`
		}
		if err := json.Unmarshal([]byte(liveDiscRaw), &liveDisc); err != nil || liveDisc.Revision == "" {
			t.Fatalf("discover before %q failed: %v %s", heading, err, liveDiscRaw)
		}
		blockJSON := strings.ReplaceAll(extractJSONBlock(t, md, heading), "sha256:<revision-from-discover>", liveDisc.Revision)
		var req struct {
			Items []struct {
				ID       string   `json:"id"`
				Owner    string   `json:"owner"`
				Name     string   `json:"name"`
				Claim    string   `json:"claim"`
				Reads    []string `json:"reads"`
				Evidence []struct {
					SourceKind string   `json:"source_kind"`
					Yes        []string `json:"yes"`
				} `json:"evidence"`
			} `json:"items"`
		}
		if err := json.Unmarshal([]byte(blockJSON), &req); err != nil {
			t.Fatalf("unmarshal %q: %v", heading, err)
		}
		var itemID, itemName string
		for _, it := range req.Items {
			if it.Claim != wantClaim {
				continue
			}
			var devYes []string
			for _, ev := range it.Evidence {
				if ev.SourceKind == "developer_decision" {
					devYes = append(devYes, ev.Yes...)
				}
			}
			if checkItem(it.ID, it.Owner, it.Name, it.Reads, devYes) {
				itemID = it.ID
				itemName = it.Name
			}
		}
		if itemID == "" {
			t.Fatalf("%q must include a valid %s example", heading, wantClaim)
		}
		optRaw := runMetaBin(t, dir, blockJSON, 0, "domain", "evaluate", "--format", "json", "-")
		var optOut struct {
			Status string `json:"status"`
			Items  []struct {
				ID      string `json:"id"`
				Verdict string `json:"verdict"`
				Handoff string `json:"handoff"`
			} `json:"items"`
			Questions     []any           `json:"questions"`
			DefineRequest json.RawMessage `json:"define_request"`
		}
		if err := json.Unmarshal([]byte(optRaw), &optOut); err != nil || optOut.Status != "ready_to_define" || len(optOut.Questions) != 0 || len(optOut.DefineRequest) == 0 {
			t.Fatalf("expected ready_to_define from %q: err=%v out=%s", heading, err, optRaw)
		}
		var gotVerdict, gotHandoff string
		for _, it := range optOut.Items {
			if it.ID == itemID {
				gotVerdict, gotHandoff = it.Verdict, it.Handoff
			}
		}
		if gotVerdict != "Supported" || gotHandoff != "supported_change" {
			t.Fatalf("%q item %s evaluated to verdict=%q handoff=%q, want Supported/supported_change", heading, itemID, gotVerdict, gotHandoff)
		}
		optDef := runMetaBin(t, dir, string(optOut.DefineRequest), 0, "domain", "define", "--apply", "--format", "json", "-")
		if !strings.Contains(optDef, `"applied": true`) {
			t.Fatalf("expected applied=true from %q define_request: %s", heading, optDef)
		}
		return itemID, itemName
	}

	_, repoName := assertOptionalExample("### Aggregate Repository (When Direct Lookup or a Use Case Needs One)", "repository", func(_, owner, _ string, _ []string, devYes []string) bool {
		return owner == "Loan" && slices.Contains(devYes, "collection") && slices.Contains(devYes, "root_access") && slices.Contains(devYes, "storage_hidden")
	})
	_, readsUseCaseName := assertOptionalExample("### Use-Case `reads` (Aggregates of the Same Context Only)", "use_case", func(_, _, _ string, reads []string, _ []string) bool {
		return slices.Contains(reads, "Loan")
	})

	overviewRaw := runMetaBin(t, dir, "", 0, "domain", "--format", "json")
	var overview struct {
		Contexts []struct {
			Name       string `json:"name"`
			Aggregates []struct {
				Name       string `json:"name"`
				Repository string `json:"repository"`
			} `json:"aggregates"`
			UseCases []struct {
				Name  string   `json:"name"`
				Reads []string `json:"reads"`
			} `json:"useCases"`
		} `json:"contexts"`
	}
	if err := json.Unmarshal([]byte(overviewRaw), &overview); err != nil {
		t.Fatalf("unmarshal domain overview after section 6 apply: %v\n%s", err, overviewRaw)
	}
	var gotRepo string
	var gotReads []string
	for _, ctx := range overview.Contexts {
		if ctx.Name != "lending" {
			continue
		}
		for _, agg := range ctx.Aggregates {
			if agg.Name == "Loan" {
				gotRepo = agg.Repository
			}
		}
		for _, uc := range ctx.UseCases {
			if uc.Name == readsUseCaseName {
				gotReads = uc.Reads
			}
		}
	}
	if gotRepo != repoName {
		t.Fatalf("recorded Loan repository = %q, want %q", gotRepo, repoName)
	}
	if !slices.Contains(gotReads, "Loan") {
		t.Fatalf("recorded %s reads = %v, want Loan", readsUseCaseName, gotReads)
	}

	deferJSON := strings.ReplaceAll(extractJSONBlock(t, md, "## 3. Deferred Technical Boundary and Transfer Links"), "sha256:<revision-from-discover>", disc.Revision)
	deferDir := t.TempDir()
	runMetaBin(t, deferDir, "", 0, "init")
	runMetaBin(t, deferDir, "", 0, "domain", "define", "bounded_context", "lending", "--definition", "Member loans and overdue fines.")
	deferDiscRaw := runMetaBin(t, deferDir, "", 0, "domain", "discover", "--context", "lending", "--format", "json")
	var deferDisc struct {
		Revision string `json:"revision"`
	}
	if err := json.Unmarshal([]byte(deferDiscRaw), &deferDisc); err != nil || deferDisc.Revision == "" {
		t.Fatalf("defer discover failed: %v %s", err, deferDiscRaw)
	}
	deferJSON = strings.ReplaceAll(deferJSON, disc.Revision, deferDisc.Revision)
	deferRaw := runMetaBin(t, deferDir, deferJSON, 0, "domain", "evaluate", "--format", "json", "-")
	var deferOut struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal([]byte(deferRaw), &deferOut); err != nil || deferOut.Status != "deferred" {
		t.Fatalf("expected deferred from examples.md section 3: err=%v out=%s", err, deferRaw)
	}

	removeJSON := extractJSONBlock(t, md, "## 4. Revision-Guarded Removal")
	var remArgs map[string]any
	if err := json.Unmarshal([]byte(removeJSON), &remArgs); err != nil || remArgs["concept"] != "question" || remArgs["name"] != "grace-period-days" {
		t.Fatalf("invalid remove example payload: err=%v parsed=%+v", err, remArgs)
	}
	runMetaBin(t, dir, "", 0, "domain", "remove", "question", "grace-period-days", "--context", "lending")

	presJSON := extractJSONBlock(t, md, "## 5. Pure Presentation or Technical Short-Circuit")
	presRaw := runMetaBin(t, dir, presJSON, 0, "domain", "evaluate", "--format", "json", "-")
	var presOut struct {
		Status          string   `json:"status"`
		RequiredChanges []string `json:"required_changes"`
	}
	if err := json.Unmarshal([]byte(presRaw), &presOut); err != nil || presOut.Status != "no_domain_change" || len(presOut.RequiredChanges) != 0 {
		t.Fatalf("expected no_domain_change with empty required_changes from examples.md section 5: err=%v out=%s", err, presRaw)
	}
}

func extractYAMLBlock(t *testing.T, md, heading string) string {
	t.Helper()
	idx := strings.Index(md, heading)
	if idx < 0 {
		t.Fatalf("heading %q not found in schema:\n%s", heading, md)
	}
	rest := md[idx:]
	start := strings.Index(rest, "```yaml\n")
	if start < 0 {
		t.Fatalf("yaml fence not found after %q", heading)
	}
	body := rest[start+len("```yaml\n"):]
	end := strings.Index(body, "\n```")
	if end < 0 {
		t.Fatalf("closing fence not found after %q", heading)
	}
	return body[:end+1]
}

func runMetaBin(t *testing.T, dir, stdin string, wantExit int, args ...string) string {
	t.Helper()
	cmd := exec.Command(binPath, args...)
	cmd.Dir = dir
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	gotExit := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			gotExit = ee.ExitCode()
		} else {
			t.Fatalf("exec %v failed: %v\n%s", args, err, string(out))
		}
	}
	if gotExit != wantExit {
		t.Fatalf("arclint %v exited %d, want %d\noutput:\n%s", args, gotExit, wantExit, string(out))
	}
	return string(out)
}
