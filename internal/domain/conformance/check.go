// Package conformance holds the Conformance Check (the deterministic
// domain operation evaluating applicable enabled Rules over supplied
// Observations) and its immutable results: Rule Evaluations,
// Diagnostics, Violations, and the complete Conformance Assessment.
// The check never reports conformance when evaluation was unsupported,
// undetermined, or failed.
package conformance

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// Request carries everything one Conformance Check evaluates: the
// configured Rules (with their Exclusions, Suppressions, and
// Disablements attached), the declared Zones, the Observations, the
// unknown-import policy, the Extension enforcement mechanism, and the
// project's recorded domain model for read-only extension access.
type Request struct {
	Rules          []rule.Rule
	Zones          []rule.Zone
	Observations   Observations
	UnknownImports rule.UnknownImportPolicy
	// Extensions supplies Extension enforcement; nil makes every
	// extension-rule subject evaluate unsupported, honestly.
	Extensions ExtensionEvaluator
	// Knowledge is the project's recorded domain model; empty when the
	// project records none. Extensions may read it; declaring knowledge
	// never creates a diagnostic by itself.
	Knowledge vocab.UbiquitousLanguage
}

// Run evaluates every applicable enabled Rule or records why it could
// not, reports a Rule its Extension stopped as not evaluated while
// every other Rule still reports, applies Exclusions before evaluation and Suppressions after,
// and produces one complete Conformance Assessment with deterministic
// ordering. It never writes or refactors application source code.
func Run(req Request) (Assessment, error) {
	policy := req.UnknownImports
	if policy == "" {
		policy = rule.UnknownImportsWarn
	}
	switch policy {
	case rule.UnknownImportsError, rule.UnknownImportsWarn, rule.UnknownImportsIgnore:
	default:
		return Assessment{}, fmt.Errorf("conformance: unknown_imports policy %q invalid", policy)
	}

	source, err := newFactsSource(req.Zones, req.Observations)
	if err != nil {
		return Assessment{}, err
	}
	rules, err := validRules(req.Rules, source.membership)
	if err != nil {
		return Assessment{}, err
	}

	var evals []Evaluation
	var diags []Diagnostic
	var applied, patternBound []string
	for _, r := range rules {
		if d, ok := r.Disablement(); ok {
			diag, err := NewCoverage(r.ID().Qualified(),
				fmt.Sprintf("rule %s is disabled: %s; not evaluated", r.ID(), d.Reason()))
			if err != nil {
				return Assessment{}, err
			}
			diags = append(diags, diag)
			continue
		}
		facts := source.forRule(r)
		var es []Evaluation
		var ruleDiags []Diagnostic
		switch {
		case !r.Enforcement().CanEvaluate():
			es, err = evaluateUnsupported(r, facts)
		case r.Type() == rule.TypeConsumes:
			es, err = evaluateConsumes(r, facts)
		case r.Type() == rule.TypeStructure:
			es, err = evaluateStructure(r, facts)
		case r.Type() == rule.TypeNaming:
			es, err = evaluateNaming(r, facts)
		case r.Type() == rule.TypeContent:
			es, err = evaluateContent(r, facts)
		case r.Type() == rule.TypeExtension:
			es, ruleDiags, err = evaluateExtensionRule(r, facts, req.Extensions, req.Knowledge)
		case r.Type() == rule.TypeIndependence:
			es, ruleDiags, err = evaluateIndependence(r, facts)
		case r.Type() == rule.TypeLayers, r.Type() == rule.TypeProtected, r.Type() == rule.TypeAcyclic:
			es, err = evaluateGraph(r, facts)
		case r.Type() == rule.TypeDomain:
			es, ruleDiags, err = evaluateDomain(r, facts, req.Knowledge)
		case r.Type() == rule.ConstraintKindWordLimit:
			es, err = evaluateWordLimit(r, req.Knowledge)
		default:
			es, err = evaluateUnsupported(r, facts)
		}
		if err != nil {
			return Assessment{}, err
		}
		if !stoppedByExtension(ruleDiags) {
			applied = append(applied, r.ID().Qualified())
			if r.Enforcement().PatternBound() {
				patternBound = append(patternBound, r.ID().Qualified())
			}
		}
		evals = append(evals, es...)
		diags = append(diags, ruleDiags...)
	}

	opDiags, err := observationDiagnostics(req.Observations, policy)
	if err != nil {
		return Assessment{}, err
	}
	diags = append(diags, opDiags...)
	summaries, err := coverageSummaries(evals)
	if err != nil {
		return Assessment{}, err
	}
	diags = append(diags, summaries...)
	a, err := NewAssessment(evals, diags, applied)
	if err != nil {
		return Assessment{}, err
	}
	prepared := make(map[string]Facts, len(rules))
	for _, r := range rules {
		prepared[r.ID().Qualified()] = source.forRule(r)
	}
	a.patternBound = patternBound
	a.contracts, err = assessContractCoverage(req, prepared)
	if err != nil {
		return Assessment{}, err
	}
	for _, ctx := range req.Knowledge.Contexts {
		a.contractContexts = append(a.contractContexts, ctx.Name)
	}
	sort.Strings(a.contractContexts)
	if len(req.Knowledge.Contexts) > 0 {
		inspectionFacts := source.prepare([]rule.Fact{rule.FactFileTree, rule.FactDeclarations},
			func(string, []rule.ZoneName) bool { return true },
			func(string) bool { return false })
		code, err := resolveDomain(inspectionFacts, req.Knowledge)
		if err != nil {
			return Assessment{}, err
		}
		for _, cc := range code.contexts {
			if cc.holdsNoCode() {
				a.codeLessContexts = append(a.codeLessContexts, cc.ctx.Name)
			}
		}
		sort.Strings(a.codeLessContexts)
		a.unevaluatedRelations, err = code.unevaluatedRelations()
		if err != nil {
			return Assessment{}, err
		}
	}
	return a, nil
}

// stoppedByExtension reports whether a Rule's Diagnostics say its
// Extension stopped it, so the Rule was not applied.
func stoppedByExtension(ds []Diagnostic) bool {
	for _, d := range ds {
		if d.Kind() == DiagnosticNotEvaluated {
			return true
		}
	}
	return false
}

// validRules re-proves every Rule, rejects duplicate identities, and
// rejects references to undeclared Zones: a Rule bound to nothing
// must fail loudly, never evaluate vacuously.
func validRules(rules []rule.Rule, mem membership) ([]rule.Rule, error) {
	seen := map[string]bool{}
	out := append([]rule.Rule(nil), rules...)
	for _, r := range out {
		if err := r.Validate(); err != nil {
			return nil, fmt.Errorf("conformance: %w", err)
		}
		q := r.ID().Qualified()
		if seen[q] {
			return nil, fmt.Errorf("conformance: duplicate rule id %q", q)
		}
		seen[q] = true
		for _, m := range r.ReferencedZones() {
			if !mem.declared[m] {
				return nil, fmt.Errorf("conformance: rule %s references undeclared zone %q", r.ID(), m)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].ID().Qualified() < out[j].ID().Qualified()
	})
	return out, nil
}

// applySuppressions relabels Violations the Rule's Suppressions match.
// The Evaluation Outcome is unchanged: a suppressed Violation remains
// a Violation.
func applySuppressions(r rule.Rule, vs []Violation) ([]Violation, error) {
	for i, v := range vs {
		reason, ok := r.SuppressionFor(v.Path())
		if !ok {
			continue
		}
		suppressed, err := v.WithStatus(StatusSuppressed, reason)
		if err != nil {
			return nil, err
		}
		vs[i] = suppressed
	}
	return vs, nil
}

// violationOutcome maps evidence strength to the honest violation
// outcome: exact and partial evidence prove a break, weaker evidence
// only suspects one.
func violationOutcome(a rule.Assurance) Outcome {
	switch a {
	case rule.AssuranceExact, rule.AssurancePartial:
		return OutcomeViolates
	default:
		return OutcomeSuspectedViolation
	}
}

// completeEvaluation builds the Evaluation for one subject from its
// (possibly empty) violations, honoring what the Rule's Assurance can
// justify: no findings become conforms only when the evidence permits,
// undetermined otherwise.
func completeEvaluation(r rule.Rule, subject rule.Subject, vs []Violation) (Evaluation, error) {
	vs, err := applySuppressions(r, vs)
	if err != nil {
		return Evaluation{}, err
	}
	outcome := OutcomeConforms
	if len(vs) > 0 {
		outcome = violationOutcome(r.Enforcement().Assurance())
	} else if !r.Enforcement().Assurance().PermitsConformance() {
		outcome = OutcomeUndetermined
	}
	return NewEvaluation(r.ID(), subject, outcome, r.Enforcement(), vs)
}

// judgedEvaluation completes the evaluation of a check that follows
// references: a proven violation decides it, and without one any
// reference it could not follow leaves it undetermined, with the
// reasons, instead of conforming.
func judgedEvaluation(r rule.Rule, subject rule.Subject, vs []Violation, unresolved []string) (Evaluation, error) {
	if len(unresolved) == 0 {
		return completeEvaluation(r, subject, vs)
	}
	e, err := completeEvaluation(r, subject, vs)
	if err != nil || e.Outcome() != OutcomeConforms {
		return e, err
	}
	e, err = NewEvaluation(r.ID(), subject, OutcomeUndetermined, r.Enforcement(), nil)
	if err != nil {
		return Evaluation{}, err
	}
	return e.withUnresolved(unresolved)
}

// simpleEvaluation builds a violation-less Evaluation with an explicit
// outcome (unsupported, not_applicable, failed).
func simpleEvaluation(r rule.Rule, subject rule.Subject, outcome Outcome) (Evaluation, error) {
	return NewEvaluation(r.ID(), subject, outcome, r.Enforcement(), nil)
}

// newViolation builds one Violation for a Rule with the Rule's
// Severity and its Enforcement's evidence qualification.
func newViolation(r rule.Rule, subject rule.Subject, anchor string, line int, message, remediation string) (Violation, error) {
	return NewViolation(ViolationSpec{
		Rule:        r.ID(),
		Subject:     subject,
		Outcome:     violationOutcome(r.Enforcement().Assurance()),
		Severity:    r.Severity(),
		Assurance:   r.Enforcement().Assurance(),
		Evidence:    r.Enforcement().Evidence(),
		Message:     message,
		Remediation: remediation,
		Path:        anchor,
		Line:        line,
		Provenance:  ruleProvenance(r),
	})
}

// ruleProvenance lifts a Rule's optional Pattern provenance into the
// pointer form ViolationSpec carries.
func ruleProvenance(r rule.Rule) *rule.PatternReference {
	ref, ok := r.Provenance()
	if !ok {
		return nil
	}
	return &ref
}

// observationDiagnostics surfaces analysis failures and the
// unknown-import policy as operational Diagnostics.
func observationDiagnostics(obs Observations, policy rule.UnknownImportPolicy) ([]Diagnostic, error) {
	var out []Diagnostic
	for _, f := range obs.Files() {
		facts, ok := obs.FactsFor(f.Path)
		if !ok {
			continue
		}
		if facts.ParseFailure != "" {
			d, err := NewOperational("", f.Path, 0, rule.SeverityWarning,
				fmt.Sprintf("analysis failed, file skipped: %s", facts.ParseFailure))
			if err != nil {
				return nil, err
			}
			out = append(out, d)
			continue
		}
		if policy == rule.UnknownImportsIgnore {
			continue
		}
		severity := rule.SeverityWarning
		if policy == rule.UnknownImportsError {
			severity = rule.SeverityError
		}
		for _, imp := range facts.Imports {
			if imp.Class != ImportUnknown {
				continue
			}
			d, err := NewOperational("", f.Path, imp.Line, severity,
				fmt.Sprintf("import %q is neither stdlib, internal, nor declared in the dependency manifest", imp.Path))
			if err != nil {
				return nil, err
			}
			out = append(out, d)
		}
	}
	return out, nil
}

// coverageSummaries reports unsupported and failed evaluations per
// Rule, so silence never reads as conformance.
func coverageSummaries(evals []Evaluation) ([]Diagnostic, error) {
	type tally struct {
		unsupported, failed int
		limitations         []string
		undetermined        int
		unresolved          []string
	}
	byRule := map[string]*tally{}
	var order []string
	for _, e := range evals {
		q := e.Rule().Qualified()
		t := byRule[q]
		if t == nil {
			t = &tally{}
			byRule[q] = t
			order = append(order, q)
		}
		switch e.Outcome() {
		case OutcomeUnsupported:
			t.unsupported++
			if t.limitations == nil {
				t.limitations = e.Limitations()
			}
		case OutcomeFailed:
			t.failed++
		case OutcomeUndetermined:
			if reasons := e.Unresolved(); len(reasons) > 0 {
				t.undetermined++
				t.unresolved = append(t.unresolved, reasons...)
			}
		case OutcomeConforms, OutcomeViolates, OutcomeSuspectedViolation, OutcomeNotApplicable:
			// Coverage summarizes only the evaluation gaps.
		}
	}
	sort.Strings(order)
	var out []Diagnostic
	for _, q := range order {
		t := byRule[q]
		if t.unsupported > 0 {
			msg := fmt.Sprintf("rule %s: %d subject(s) could not be evaluated (unsupported)", q, t.unsupported)
			if len(t.limitations) > 0 {
				msg += ": " + strings.Join(t.limitations, "; ")
			}
			d, err := NewCoverage(q, msg)
			if err != nil {
				return nil, err
			}
			out = append(out, d)
		}
		if t.undetermined > 0 {
			d, err := NewCoverage(q, undeterminedSummary(q, t.undetermined, t.unresolved))
			if err != nil {
				return nil, err
			}
			out = append(out, d)
		}
		if t.failed > 0 {
			d, err := NewCoverage(q,
				fmt.Sprintf("rule %s: %d subject(s) failed evaluation; see operational diagnostics", q, t.failed))
			if err != nil {
				return nil, err
			}
			out = append(out, d)
		}
	}
	return out, nil
}

// unresolvedShown is how many unresolved references a coverage
// summary names before it counts the rest.
const unresolvedShown = 3

// undeterminedSummary says which subjects a Rule could not decide and
// the first references it could not follow.
func undeterminedSummary(rule string, subjects int, unresolved []string) string {
	msg := fmt.Sprintf("rule %s: %d subject(s) undetermined; %d reference(s) could not be resolved: ", rule, subjects, len(unresolved))
	shown := unresolved
	if len(shown) > unresolvedShown {
		shown = shown[:unresolvedShown]
	}
	msg += strings.Join(shown, "; ")
	if rest := len(unresolved) - len(shown); rest > 0 {
		msg += fmt.Sprintf("; and %d more", rest)
	}
	return msg
}

// staticPrefix returns the longest glob-free directory prefix of a
// pattern, anchoring structure findings at a real path.
func staticPrefix(pattern string) string {
	segs := strings.Split(pattern, "/")
	var keep []string
	for _, s := range segs {
		if strings.ContainsAny(s, "*?[\\") {
			break
		}
		keep = append(keep, s)
	}
	if len(keep) == 0 {
		return "."
	}
	return path.Join(keep...)
}
