package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/delivery/cli"
)

func TestMetaPresentationLeavesGlobalFormatIntact(t *testing.T) {
	t.Parallel()
	r, rest, err := resolvePresentation([]string{"meta", "classify", "--format", "yaml", "-"}, "", true)
	if err != nil || r != cli.RendererPlain || len(rest) != 5 || rest[3] != "yaml" {
		t.Fatalf("meta should preserve --format untouched: r=%s rest=%v err=%v", r, rest, err)
	}
	r, rest, err = resolvePresentation([]string{"check", "--format", "json", "."}, "", true)
	if err != nil || r != cli.RendererJSON || len(rest) != 2 {
		t.Fatalf("non-meta check --format json must stay unchanged: r=%s rest=%v err=%v", r, rest, err)
	}
	r, rest, err = resolvePresentation([]string{"domain", "--format=json"}, "", true)
	if err != nil || r != cli.RendererJSON || len(rest) != 1 {
		t.Fatalf("non-meta domain --format=json must stay unchanged: r=%s rest=%v err=%v", r, rest, err)
	}
}

func TestMetaEndToEndMultiContextTrapsAndCMLIntake(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	runMetaBin(t, dir, "", 0, "init")

	// 1. Classify full multi-context trap batch using real canonical predicates:
	// homonym split, single-field vs cross-object aggregate invariant, immutable entity vs
	// value object, operation post-condition vs standing invariant, programming guard,
	// domain service vs application service, query vs command, event, spec, repo, factory.
	classifyInput := `
items:
  - id: catalog-ctx
    context: catalog
    check: [bounded_context]
    facts: {model_boundary: true, setting: true, consistent_terms: true}
  - id: lending-ctx
    context: lending
    check: [bounded_context]
    facts: {model_boundary: true, setting: true, consistent_terms: true}
  - id: shared-copy-term
    check: [ubiquitous_language]
    facts: {shared_vocabulary: false}
  - id: loan-boundary
    context: lending
    check: [aggregate]
    facts: {cluster: true, one_root: true, atomic_change: true, temporary_reference: true, enforcement: true, immediate_exclusivity_required: true}
  - id: Loan
    context: lending
    check: [aggregate_root, entity, value_object]
    facts: {identity: true, continuity: true, immutable: true}
  - id: CallNumber
    context: lending
    check: [value_object, entity]
    facts: {value_equality: true, characteristic: true, immutable: true, identity: false}
  - id: one-active-loan
    context: lending
    check: [invariant, assertion]
    facts: {expert_rule: true, observable: true, immediate_exclusivity_required: true, explicit_guarantee: true, operation_guarantee: false}
  - id: non-empty-barcode
    context: lending
    check: [invariant]
    facts: {expert_rule: false, observable: false}
  - id: renew-extends-due-date
    context: lending
    check: [assertion, invariant]
    facts: {explicit_guarantee: true, operation_guarantee: true, observable: false}
  - id: FineCalculator
    context: lending
    check: [domain_service, application_service]
    facts: {standalone: true, natural_owner: false, business_decision: true, use_case_flow: false}
  - id: CheckoutCoordinator
    context: lending
    check: [application_service, domain_service]
    facts: {use_case_flow: true, delegation: true, business_decision: false}
  - id: LoanRepository
    context: lending
    check: [repository]
    facts: {root_access: true, collection: true, storage_hidden: true}
  - id: LoanFactory
    context: lending
    check: [factory]
    facts: {creation_encapsulated: true, valid_creation: true}
  - id: LoanReturned
    context: lending
    check: [domain_event]
    facts: {happened: true, expert_interest: true}
  - id: OverdueLoanPolicy
    context: lending
    check: [specification]
    facts: {predicate: true, separate_criterion: true}
  - id: BorrowBookCmd
    context: lending
    check: [command, query]
    facts: {changes_state: true, returns_information: false}
  - id: ActiveLoansQuery
    context: lending
    check: [query, command]
    facts: {returns_information: true, changes_state: false}
links:
  - [catalog-ctx, homonym_splits, shared-copy-term]
  - [lending-ctx, homonym_splits, shared-copy-term]
  - [one-active-loan, governs_boundary, loan-boundary]
  - [Loan, root_candidate_of, loan-boundary]
`
	clsOut := runMetaBin(t, dir, classifyInput, 0, "meta", "classify", "--format", "json", "-")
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
		t.Fatalf("immutable entity Loan should be Supported/record, got %s/%s", st, act)
	}
	if st, _, _ := verdictOf("Loan", "aggregate_root"); st != "Supported" {
		t.Fatalf("sole root Loan should be Supported aggregate_root, got %s", st)
	}
	if st, _, _ := verdictOf("CallNumber", "value_object"); st != "Supported" {
		t.Fatalf("CallNumber value_object = %s", st)
	}
	if st, _, _ := verdictOf("non-empty-barcode", "invariant"); st != "Contradicted" {
		t.Fatalf("programming guard must be Contradicted, got %s", st)
	}
	if st, _, _ := verdictOf("renew-extends-due-date", "assertion"); st != "Supported" {
		t.Fatalf("operation post-condition must be Supported assertion, got %s", st)
	}
	if st, act, kind := verdictOf("CheckoutCoordinator", "application_service"); st != "Supported" || act != "exclude_from_domain" || kind != "not_recorded" {
		t.Fatalf("application_service must be Supported/exclude_from_domain/not_recorded, got %s/%s/%s", st, act, kind)
	}
	if st, act, _ := verdictOf("ActiveLoansQuery", "query"); st != "Supported" || act != "exclude_from_domain" {
		t.Fatalf("query must be Supported/exclude_from_domain, got %s/%s", st, act)
	}
	if st, act, _ := verdictOf("BorrowBookCmd", "command"); st != "Supported" || act != "exclude_from_domain" {
		t.Fatalf("command must be Supported/exclude_from_domain, got %s/%s", st, act)
	}
	if st, _, kind := verdictOf("LoanRepository", "repository"); st != "Supported" || kind != "aggregate.repository" {
		t.Fatalf("repository must be Supported/aggregate.repository, got %s/%s", st, kind)
	}
	if st, _, kind := verdictOf("LoanFactory", "factory"); st != "Supported" || kind != "aggregate.factory" {
		t.Fatalf("factory must be Supported/aggregate.factory, got %s/%s", st, kind)
	}
	splitFound := false
	for _, it := range clsRep.Items {
		if it.ID == "shared-copy-term" && len(it.Splits) > 0 {
			splitFound = true
		}
	}
	if !splitFound {
		t.Fatalf("expected homonym split on shared-copy-term")
	}

	// 2. Refused define traps (application_service + open concept) exit 1 and leave disk untouched.
	domainPath := filepath.Join(dir, "domain.arclint.yaml")
	beforeDisk, _ := os.ReadFile(domainPath)
	badDefine := `
items:
  - id: CheckoutCoordinator
    concept: application_service
    context: lending
    definition: Coordinates checkout workflow.
    facts: {use_case_flow: true, delegation: true, business_decision: false}
  - id: UnverifiedVO
    concept: value_object
    context: lending
    definition: Missing evidence.
    facts: {immutable: true}
`
	runMetaBin(t, dir, badDefine, 1, "meta", "define", "--apply", "-")
	afterBadDisk, _ := os.ReadFile(domainPath)
	if !bytes.Equal(beforeDisk, afterBadDisk) {
		t.Fatalf("refused define must leave domain.arclint.yaml untouched")
	}

	// 3. Valid Supported batch: --dry-run leaves disk untouched, --apply writes clean domain file.
	goodDefine := `
project:
  name: library
  description: Community lending and catalog management.
items:
  - id: catalog
    concept: bounded_context
    name: catalog
    definition: Bibliographic records and holdings.
    facts: {model_boundary: true, setting: true, consistent_terms: true}
  - id: lending
    concept: bounded_context
    name: lending
    definition: Member loans, renewals, and fines.
    facts: {model_boundary: true, setting: true, consistent_terms: true}
  - id: Loan
    concept: aggregate
    context: lending
    name: Loan
    definition: Active checkout of one copy.
    identity: LoanID
    repository: LoanRepository
    factory: LoanFactory
    facts: {cluster: true, one_root: true, atomic_change: true, temporary_reference: true, enforcement: true, immediate_exclusivity_required: true, invariant_boundary: true}
  - id: CallNumber
    concept: value_object
    context: lending
    name: CallNumber
    definition: Shelf locator assigned by classification.
    facts: {value_equality: true, characteristic: true, immutable: true, identity: false}
  - id: one-active-loan
    concept: invariant
    context: lending
    owner: Loan
    name: one-active-loan
    statement: One copy has at most one active loan.
    facts: {expert_rule: true, observable: true, immediate_exclusivity_required: true, explicit_guarantee: true, operation_guarantee: false}
  - id: renew-extends-due-date
    concept: assertion
    context: lending
    owner: Loan
    name: renew-extends-due-date
    on: Renew
    statement: Renewing extends the due date by fourteen days.
    facts: {explicit_guarantee: true, operation_guarantee: true, observable: false}
  - id: LoanReturned
    concept: domain_event
    context: lending
    name: LoanReturned
    definition: A borrowed copy was returned to stock.
    raised_by: Loan
    facts: {happened: true, expert_interest: true}
  - id: FineCalculator
    concept: domain_service
    context: lending
    name: FineCalculator
    definition: Computes overdue fines from policy schedules.
    facts: {standalone: true, natural_owner: false, business_decision: true, use_case_flow: false}
  - id: zero-fine-on-time
    concept: assertion
    context: lending
    owner: FineCalculator
    name: zero-fine-on-time
    on: CalculateFine
    statement: Returned copies on or before their due date incur zero fine.
    facts: {explicit_guarantee: true, operation_guarantee: true, observable: false}
  - id: OverdueLoanPolicy
    concept: specification
    context: lending
    name: OverdueLoanPolicy
    definition: Identifies active loans past their due date.
    facts: {predicate: true, separate_criterion: true}
  - id: grace-period-days
    concept: question
    context: lending
    name: grace-period-days
    text: Does a three-day grace period apply before fines accrue?
relations:
  - from: catalog
    to: lending
    kind: conformist
    description: Lending consumes catalog titles as published.
`
	runMetaBin(t, dir, goodDefine, 0, "meta", "define", "--dry-run", "-")
	afterDryDisk, _ := os.ReadFile(domainPath)
	if !bytes.Equal(beforeDisk, afterDryDisk) {
		t.Fatalf("dry-run must leave domain.arclint.yaml untouched")
	}
	runMetaBin(t, dir, goodDefine, 0, "meta", "define", "--apply", "-")

	// Verify domain recording is clean, readable by YAML + CML intake, and passes arclint check .!
	saved, err := os.ReadFile(domainPath)
	if err != nil {
		t.Fatalf("read saved domain.arclint.yaml: %v", err)
	}
	if strings.ContainsRune(string(saved), '\u2014') {
		t.Fatalf("saved domain file contains em dash")
	}
	yamlIntake := runMetaBin(t, dir, "", 0, "meta", "intake", "--format", "json")
	if !strings.Contains(yamlIntake, `"governs_boundary"`) || !strings.Contains(yamlIntake, `"root_candidate_of"`) {
		t.Fatalf("expected structural links in YAML intake: %s", yamlIntake)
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
	cmlIntake := runMetaBin(t, cmlDir, "", 0, "meta", "intake", "--format", "json")
	if !strings.Contains(cmlIntake, `"found": true`) || !strings.Contains(cmlIntake, `"governs_boundary"`) {
		t.Fatalf("expected valid CML intake: %s", cmlIntake)
	}
	runMetaBin(t, dir, "", 0, "domain")
	checkOut := runMetaBin(t, dir, "", 0, "check", ".")
	if !strings.Contains(checkOut, "0 active finding") {
		t.Fatalf("expected 0 active findings from arclint check ., got:\n%s", checkOut)
	}
	t.Logf("E2E domain.arclint.yaml:\n%s", string(saved))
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
