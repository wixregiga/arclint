package conformance

import (
	"fmt"
	"slices"
	"sort"
)

// Assessment is the immutable complete result of one Conformance
// Check: every Rule Evaluation, every Diagnostic, and the applied Rule
// identities. Unsupported, undetermined, not-applicable, and failed
// evaluations are preserved; passing the gate does not imply every
// Rule conformed. Ordering is deterministic.
type Assessment struct {
	evaluations          []Evaluation
	diagnostics          []Diagnostic // operational, coverage and not evaluated; violations live in evaluations
	appliedRules         []string     // qualified Rule identities, sorted unique
	patternBound         []string     // applied Rules whose Assurance holds only for their pattern
	contracts            []ContractCoverage
	contractContexts     []string
	codeLessContexts     []string
	unevaluatedRelations []UnevaluatedRelation
}

// NewAssessment validates and orders the complete result.
func NewAssessment(evaluations []Evaluation, diagnostics []Diagnostic, appliedRules []string) (Assessment, error) {
	for _, d := range diagnostics {
		switch d.Kind() {
		case DiagnosticOperational, DiagnosticCoverage, DiagnosticNotEvaluated:
		case DiagnosticViolation:
			return Assessment{}, fmt.Errorf("assessment: violation diagnostics belong to their evaluations")
		default:
			return Assessment{}, fmt.Errorf("assessment: diagnostic kind %q invalid", d.Kind())
		}
	}
	notEvaluated := map[string]bool{}
	for _, d := range diagnostics {
		if d.Kind() != DiagnosticNotEvaluated {
			continue
		}
		if notEvaluated[d.RuleID()] {
			return Assessment{}, fmt.Errorf("assessment: rule %q is not evaluated twice", d.RuleID())
		}
		notEvaluated[d.RuleID()] = true
	}
	seen := map[string]bool{}
	applied := make([]string, 0, len(appliedRules))
	for _, id := range appliedRules {
		if id == "" {
			return Assessment{}, fmt.Errorf("assessment: empty applied rule identity")
		}
		if seen[id] {
			return Assessment{}, fmt.Errorf("assessment: duplicate applied rule %q", id)
		}
		if notEvaluated[id] {
			return Assessment{}, fmt.Errorf("assessment: rule %q is both applied and not evaluated", id)
		}
		seen[id] = true
		applied = append(applied, id)
	}
	sort.Strings(applied)
	for _, e := range evaluations {
		if notEvaluated[e.Rule().Qualified()] {
			return Assessment{}, fmt.Errorf("assessment: rule %q is not evaluated but has an evaluation", e.Rule().Qualified())
		}
	}

	evals := append([]Evaluation(nil), evaluations...)
	sort.SliceStable(evals, func(i, j int) bool {
		a, b := evals[i], evals[j]
		if aq, bq := a.Rule().Qualified(), b.Rule().Qualified(); aq != bq {
			return aq < bq
		}
		if a.Subject().Kind() != b.Subject().Kind() {
			return a.Subject().Kind() < b.Subject().Kind()
		}
		return a.Subject().Identity() < b.Subject().Identity()
	})
	diags := append([]Diagnostic(nil), diagnostics...)
	sortDiagnostics(diags)
	return Assessment{evaluations: evals, diagnostics: diags, appliedRules: applied}, nil
}

func sortDiagnostics(ds []Diagnostic) {
	sort.SliceStable(ds, func(i, j int) bool {
		a, b := ds[i], ds[j]
		if a.path != b.path {
			return a.path < b.path
		}
		if a.line != b.line {
			return a.line < b.line
		}
		if a.ruleID != b.ruleID {
			return a.ruleID < b.ruleID
		}
		return a.message < b.message
	})
}

// Evaluations returns every Rule Evaluation in deterministic order.
func (a Assessment) Evaluations() []Evaluation {
	return append([]Evaluation(nil), a.evaluations...)
}

// Contracts reports checks and gaps for every recorded invariant and assertion.
func (a Assessment) Contracts() []ContractCoverage {
	return append([]ContractCoverage(nil), a.contracts...)
}

// ContractContexts includes recorded contexts with no named contracts.
func (a Assessment) ContractContexts() []string {
	return append([]string(nil), a.contractContexts...)
}

// CodeLessContexts returns the sorted names of recorded contexts that hold no
// code in this repository.
func (a Assessment) CodeLessContexts() []string {
	return append([]string(nil), a.codeLessContexts...)
}

// ContextHoldsNoCode reports whether the named bounded context holds no code
// in this repository.
func (a Assessment) ContextHoldsNoCode(name string) bool {
	return slices.Contains(a.codeLessContexts, name)
}

// UnevaluatedRelations returns the context-map relations that could not be
// evaluated because one or both contexts hold no code in this repository.
func (a Assessment) UnevaluatedRelations() []UnevaluatedRelation {
	return copyUnevaluatedRelations(a.unevaluatedRelations)
}

// AppliedRules returns the qualified identities of the Rules that were
// evaluated. A Rule its Extension stopped is not among them.
func (a Assessment) AppliedRules() []string {
	return append([]string(nil), a.appliedRules...)
}

// PatternBoundRules returns the qualified identities of the applied
// Rules whose Assurance holds only for the pattern their Constraint
// spells: their check says nothing of what their Rationale explains.
func (a Assessment) PatternBoundRules() []string {
	return append([]string(nil), a.patternBound...)
}

// Violations returns every Violation with its status, in deterministic
// reporting order.
func (a Assessment) Violations() []Violation {
	total := 0
	for _, e := range a.evaluations {
		total += len(e.violations)
	}
	out := make([]Violation, 0, total)
	for _, e := range a.evaluations {
		out = append(out, e.violations...)
	}
	sort.SliceStable(out, func(i, j int) bool {
		x, y := out[i], out[j]
		if x.path != y.path {
			return x.path < y.path
		}
		if x.line != y.line {
			return x.line < y.line
		}
		if xq, yq := x.ruleID.Qualified(), y.ruleID.Qualified(); xq != yq {
			return xq < yq
		}
		return x.message < y.message
	})
	return out
}

func (a Assessment) violationsWithStatus(s Status) []Violation {
	var out []Violation
	for _, v := range a.Violations() {
		if v.Status() == s {
			out = append(out, v)
		}
	}
	return out
}

// ActiveViolations returns the Violations that report and gate.
func (a Assessment) ActiveViolations() []Violation { return a.violationsWithStatus(StatusActive) }

// SuppressedViolations returns retained findings whose reporting effect
// a Suppression removed.
func (a Assessment) SuppressedViolations() []Violation {
	return a.violationsWithStatus(StatusSuppressed)
}

// BaselinedViolations returns findings covered by the Baseline.
func (a Assessment) BaselinedViolations() []Violation {
	return a.violationsWithStatus(StatusBaselined)
}

// Diagnostics returns all Diagnostics with their status: Violations
// lifted from evaluations plus operational and coverage notes, in
// deterministic order.
func (a Assessment) Diagnostics() []Diagnostic {
	out := append([]Diagnostic(nil), a.diagnostics...)
	for _, v := range a.Violations() {
		out = append(out, v.Diagnostic())
	}
	sortDiagnostics(out)
	return out
}

// NotEvaluatedRules returns the qualified identities of the Rules an
// ExtensionFailure stopped, sorted. Their results are unknown: the
// Assessment is incomplete and neither conformance nor the absence of
// their findings may be read from it.
func (a Assessment) NotEvaluatedRules() []string {
	var out []string
	for _, d := range a.diagnostics {
		if d.Kind() == DiagnosticNotEvaluated {
			out = append(out, d.RuleID())
		}
	}
	sort.Strings(out)
	return out
}

// Complete reports whether every applied Rule produced a result: no
// Rule was stopped by its Extension.
func (a Assessment) Complete() bool { return len(a.NotEvaluatedRules()) == 0 }

// HasErrors decides whether the gate fails: an active error-severity
// Violation, or an error-severity operational Diagnostic (a policy
// like unknown_imports: error).
func (a Assessment) HasErrors() bool {
	for _, v := range a.Violations() {
		if v.FailsGate() {
			return true
		}
	}
	for _, d := range a.diagnostics {
		if d.Kind() == DiagnosticOperational && d.Severity().FailsGate() {
			return true
		}
	}
	return false
}

// RelabelViolations returns a copy whose Violations carry the statuses
// assigned by label; label returns false to leave one unchanged. The
// findings themselves are immutable; only reporting status changes.
func (a Assessment) RelabelViolations(label func(Violation) (Status, string, bool)) (Assessment, error) {
	evals := make([]Evaluation, len(a.evaluations))
	for i, e := range a.evaluations {
		vs := e.Violations()
		changed := false
		for k, v := range vs {
			status, reason, ok := label(v)
			if !ok {
				continue
			}
			relabeled, err := v.WithStatus(status, reason)
			if err != nil {
				return Assessment{}, err
			}
			vs[k] = relabeled
			changed = true
		}
		if changed {
			evals[i] = e.withViolations(vs)
		} else {
			evals[i] = e
		}
	}
	out := a
	out.evaluations = evals
	out.contracts = append([]ContractCoverage(nil), a.contracts...)
	type findingLocation struct {
		fingerprint, path string
		line              int
	}
	statuses := map[findingLocation]Violation{}
	for _, e := range evals {
		for _, v := range e.Violations() {
			statuses[findingLocation{v.Fingerprint(), v.Path(), v.Line()}] = v
		}
	}
	for i, c := range out.contracts {
		checks := c.Checks()
		for j, e := range checks {
			vs := e.Violations()
			for k, v := range vs {
				if labeled, ok := statuses[findingLocation{v.Fingerprint(), v.Path(), v.Line()}]; ok {
					vs[k] = labeled
				}
			}
			checks[j] = e.withViolations(vs)
		}
		out.contracts[i].checks = checks
	}
	return out, nil
}

// WithDiagnostics returns a copy carrying additional operational or
// coverage Diagnostics.
func (a Assessment) WithDiagnostics(extra ...Diagnostic) (Assessment, error) {
	for _, d := range extra {
		if d.Kind() != DiagnosticOperational && d.Kind() != DiagnosticCoverage {
			return Assessment{}, fmt.Errorf("assessment: only operational and coverage diagnostics may be added")
		}
	}
	out := a
	out.diagnostics = append(append([]Diagnostic(nil), a.diagnostics...), extra...)
	sortDiagnostics(out.diagnostics)
	return out, nil
}
