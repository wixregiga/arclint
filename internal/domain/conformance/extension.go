package conformance

import (
	"errors"
	"fmt"
	"time"

	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// ExtensionFinding is one Diagnostic an Extension reports for a
// selected subject.
type ExtensionFinding struct {
	// SubjectPath defaults to Path; a distinct location must cite supplied evidence.
	SubjectPath string
	Path        string
	Line        int
	Message     string
	Remediation string
}

// ExtensionRun is the complete result of one Extension check: its
// findings, how long the check ran, and the source file of the Extension
// that ran it.
type ExtensionRun struct {
	Findings []ExtensionFinding
	Elapsed  time.Duration
	Source   string
}

// ExtensionFactRequirements reports the Stage 1 fact classes an extension
// rule declared in defineRule({ facts }). A nil slice with declared == false
// means the extension omitted facts (defaulting to all six classes) or is
// not registered.
type ExtensionFactRequirements interface {
	RequiredFacts(extension string) (facts []rule.Fact, declared bool, err error)
}

// ExtensionEvaluator is the domain-owned port to Extension
// enforcement: run the named extension rule over exactly the selected
// subjects through the same Facts as native evaluators, with host-validated
// parameters, under the Rule's TimeLimit, and return its complete
// findings with the time its check ran and the Extension's source file.
// Extensions operate only through deterministic host capabilities and
// cannot bypass diagnostic truthfulness; a finding without a selected
// subject or its supplied evidence is a Scope breach the check contains
// without aborting the Assessment. Extension code that stops, at its
// time limit or on an error it raised, is returned as an
// ExtensionFailure. Knowledge is the project's recorded domain model,
// empty when none is recorded.
type ExtensionEvaluator interface {
	ExtensionFactRequirements
	Evaluate(extension string, params map[string]any, limit rule.TimeLimit, facts Facts,
		knowledge vocab.UbiquitousLanguage) (ExtensionRun, error)
}

// ResolveExtensionFacts narrows an Extension Rule's required fact classes to
// those its Extension declared, if any. Non-extension rules, nil lookup ports,
// extensions omitting facts, and registration ExtensionFailures leave the Rule
// unchanged so evaluation surfaces not_evaluated rather than aborting checks.
func ResolveExtensionFacts(r rule.Rule, lookup ExtensionFactRequirements) (rule.Rule, error) {
	if r.Type() != rule.TypeExtension || lookup == nil {
		return r, nil
	}
	params, ok := r.Params().(rule.ExtensionParams)
	if !ok {
		return r, nil
	}
	facts, declared, err := lookup.RequiredFacts(params.Uses)
	if err != nil {
		var failure ExtensionFailure
		if errors.As(err, &failure) {
			return r, nil
		}
		return rule.Rule{}, fmt.Errorf("rule %s: %w", r.ID(), err)
	}
	if !declared {
		return r, nil
	}
	resolved, err := r.WithExtensionFacts(facts)
	if err != nil {
		return rule.Rule{}, fmt.Errorf("resolve extension facts: %w", err)
	}
	return resolved, nil
}
