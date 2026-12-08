// Package application holds ArcLint's action-named use cases. A use
// case accepts ports and plain request values, coordinates domain
// objects, and returns plain result values. Use cases never import
// delivery or infrastructure and never construct outbound Adapters; a
// port begins beside the use case that owns its requirements.
package application

import (
	"fmt"

	"github.com/wixregiga/arclint/internal/domain/rule"
)

// RuleSummary is the plain result value describing one configured
// Rule.
type RuleSummary struct {
	ID          string
	Type        string
	Severity    string
	Proposition string
	Rationale   string
	Assurance   string
	// AssuranceLabel is the Assurance as listings show it; a content
	// Rule's says it holds for its pattern and leaves the Rationale
	// unchecked.
	AssuranceLabel string
	Provenance     string // "namespace/name@version", or "" for repository-local Rules
	// BuiltIn marks a Rule arclint composes for the recorded domain; no
	// ruleset spells it, and a ruleset adopts it with an Override under
	// its id. Origin says what it is composed from.
	BuiltIn        bool
	Origin         string
	Disabled       bool
	DisabledReason string
	// With holds validated parameters for an extension Rule when set.
	With map[string]any
}

// Text returns the authored explanation when supplied, otherwise the
// canonical proposition, for compact listings and completion hints.
func (s RuleSummary) Text() string {
	if s.Rationale != "" {
		return s.Rationale
	}
	return s.Proposition
}

// FormatWith renders validated extension parameters deterministically as
// "key: value, ..."; empty when the Rule carries no parameters.
func (s RuleSummary) FormatWith() string {
	if len(s.With) == 0 {
		return ""
	}
	return formatExtensionParams(s.With)
}

// builtInOrigin is how a listing says a Rule is built in: the phrase
// every renderer prints beside a built-in Rule where a distributed Rule
// names its Pattern, naming what arclint composes the Rule from.
func builtInOrigin(source rule.BuiltInSource) string {
	return "built in from " + string(source)
}

// ListRules lists the repository's configured Rules through the
// domain-owned read port.
type ListRules struct {
	rules rule.Repository
}

// NewListRules requires the Rule repository port.
func NewListRules(rules rule.Repository) (ListRules, error) {
	if rules == nil {
		return ListRules{}, fmt.Errorf("list rules: missing rule repository")
	}
	return ListRules{rules: rules}, nil
}

// Execute returns one summary per configured Rule, in configuration
// order.
func (uc ListRules) Execute() ([]RuleSummary, error) {
	cfg, err := uc.rules.ConfiguredRules()
	if err != nil {
		return nil, fmt.Errorf("load configured rules: %w", err)
	}
	out := make([]RuleSummary, 0, len(cfg.Rules))
	for _, r := range cfg.Rules {
		out = append(out, summarize(r))
	}
	return out, nil
}

// Select returns the summaries of the Rules one selector matches: an
// exact qualified id, an id prefix, a path.Match pattern, or the
// Pattern that distributed them, exact id winning completely. Matching
// nothing is a loud error, never an empty listing.
func (uc ListRules) Select(selector string) ([]RuleSummary, error) {
	cfg, err := uc.rules.ConfiguredRules()
	if err != nil {
		return nil, fmt.Errorf("load configured rules: %w", err)
	}
	byID := make(map[string]rule.Rule, len(cfg.Rules))
	for _, r := range cfg.Rules {
		byID[r.ID().Qualified()] = r
	}
	hits, err := selectorHits(selector, cfg.Rules)
	if err != nil {
		return nil, err
	}
	if len(hits) == 0 {
		return nil, fmt.Errorf("rule selector %q matches no configured rule; run rules to list the configured Rules", selector)
	}
	out := make([]RuleSummary, 0, len(hits))
	for _, id := range hits {
		out = append(out, summarize(byID[id]))
	}
	return out, nil
}
