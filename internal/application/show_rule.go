package application

import (
	"fmt"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
)

// PolicyNote is one Pattern Consumer decision attached to a Rule: the
// subjects it selects and why.
type PolicyNote struct {
	Selectors []string
	Reason    string
}

// RuleDetail is the plain result value showing one Rule completely:
// identity, proposition, rationale, scope, enforcement, attached policy, and
// the accepted configuration of its Type.
type RuleDetail struct {
	Summary          RuleSummary
	Evidence         string
	Languages        []string // empty = language-independent
	Facts            []string
	Limitations      []string
	EntireRepository bool
	Zones            []string
	Files            []string
	Exclusions       []PolicyNote
	Suppressions     []PolicyNote
	// TimeLimit is how long an Extension Rule's check may run, "" for
	// every other Rule.
	TimeLimit string
	Schema    string
}

// ShowRule shows one configured Rule, its schema, provenance, and
// enforcement limitations.
type ShowRule struct {
	rules          rule.Repository
	extensionFacts conformance.ExtensionFactRequirements
}

// NewShowRule requires the Rule repository port.
func NewShowRule(rules rule.Repository) (ShowRule, error) {
	if rules == nil {
		return ShowRule{}, fmt.Errorf("show rule: missing rule repository")
	}
	return ShowRule{rules: rules}, nil
}

// WithExtensionFacts lends the extension fact-requirement lookup so
// ShowRule reports declared facts for Extension Rules.
func (uc ShowRule) WithExtensionFacts(extensionFacts conformance.ExtensionFactRequirements) ShowRule {
	uc.extensionFacts = extensionFacts
	return uc
}

// Execute resolves one Rule by its qualified identity.
func (uc ShowRule) Execute(id string) (RuleDetail, error) {
	r, err := findRule(uc.rules, id)
	if err != nil {
		return RuleDetail{}, err
	}
	if resolved, err := conformance.ResolveExtensionFacts(r, uc.extensionFacts); err == nil {
		r = resolved
	}
	detail := RuleDetail{
		Summary:          summarize(r),
		Evidence:         r.Enforcement().Evidence().Describe(),
		EntireRepository: r.Scope().EntireRepository(),
		Schema:           r.Type().Schema().Describe(),
	}
	for _, l := range r.Enforcement().Languages() {
		detail.Languages = append(detail.Languages, string(l))
	}
	for _, f := range r.Enforcement().Facts() {
		detail.Facts = append(detail.Facts, string(f))
	}
	detail.Limitations = r.Enforcement().Limitations()
	if params, ok := r.Params().(rule.ExtensionParams); ok {
		detail.TimeLimit = params.Limit().String()
	}
	for _, m := range r.Scope().Zones() {
		detail.Zones = append(detail.Zones, string(m))
	}
	for _, g := range r.Scope().Files() {
		detail.Files = append(detail.Files, g.String())
	}
	for _, e := range r.Scope().Exclusions() {
		note := PolicyNote{Reason: e.Reason()}
		for _, g := range e.Paths() {
			note.Selectors = append(note.Selectors, g.String())
		}
		for _, m := range e.Zones() {
			note.Selectors = append(note.Selectors, string(m))
		}
		detail.Exclusions = append(detail.Exclusions, note)
	}
	for _, s := range r.Suppressions() {
		note := PolicyNote{Reason: s.Reason()}
		for _, g := range s.Paths() {
			note.Selectors = append(note.Selectors, g.String())
		}
		detail.Suppressions = append(detail.Suppressions, note)
	}
	return detail, nil
}

// findRule resolves a qualified Rule identity among the configured
// Rules.
func findRule(rules rule.Repository, id string) (rule.Rule, error) {
	cfg, err := rules.ConfiguredRules()
	if err != nil {
		return rule.Rule{}, fmt.Errorf("load configured rules: %w", err)
	}
	for _, r := range cfg.Rules {
		if r.ID().Qualified() == id {
			return r, nil
		}
	}
	return rule.Rule{}, fmt.Errorf("rule %q is not configured; run rules to list the configured Rules", id)
}

// summarize is the shared Rule-to-summary projection.
func summarize(r rule.Rule) RuleSummary {
	s := RuleSummary{
		ID:             r.ID().Qualified(),
		Type:           string(r.Type()),
		Severity:       string(r.Severity()),
		Proposition:    r.Proposition(),
		Rationale:      r.Rationale().String(),
		Assurance:      string(r.Enforcement().Assurance()),
		AssuranceLabel: r.Enforcement().AssuranceLabel(),
		BuiltIn:        r.BuiltIn(),
	}
	if source, ok := r.BuiltInSource(); ok {
		s.Origin = builtInOrigin(source)
	}
	if ref, ok := r.Provenance(); ok {
		s.Provenance = ref.String()
	}
	if d, ok := r.Disablement(); ok {
		s.Disabled = true
		s.DisabledReason = d.Reason()
	}
	if params, ok := r.Params().(rule.ExtensionParams); ok && len(params.With) > 0 {
		s.With = cloneParamsMap(params.With)
	}
	return s
}

func cloneParamsMap(in map[string]any) map[string]any {
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = cloneParamValue(v)
	}
	return out
}

func cloneParamValue(v any) any {
	switch val := v.(type) {
	case map[string]any:
		return cloneParamsMap(val)
	case []any:
		cp := make([]any, len(val))
		for i, elem := range val {
			cp[i] = cloneParamValue(elem)
		}
		return cp
	case []string:
		return append([]string(nil), val...)
	default:
		return v
	}
}
