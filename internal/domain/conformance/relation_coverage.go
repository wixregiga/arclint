package conformance

import (
	"fmt"
	"strings"

	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// RelationCoverageRuleID is the built-in Rule that judges whether imports
// between bounded contexts follow their recorded context-map relations.
const RelationCoverageRuleID = "context_relation/imports-follow-influence"

// UnevaluatedRelation records one context-map relation that arclint cannot
// evaluate because one or both contexts hold no code in this repository.
type UnevaluatedRelation struct {
	from            string
	to              string
	kind            vocab.RelationKind
	missingContexts []string
	message         string
}

// NewUnevaluatedRelation validates and constructs an UnevaluatedRelation,
// enforcing that at least one side of the relation holds no code and no context
// outside the relation is named.
func NewUnevaluatedRelation(from, to string, kind vocab.RelationKind, missing []string) (UnevaluatedRelation, error) {
	if strings.TrimSpace(from) == "" || strings.TrimSpace(to) == "" {
		return UnevaluatedRelation{}, fmt.Errorf("unevaluated relation: upstream and downstream context names are required")
	}
	parsedKind, err := vocab.ParseRelationKind(string(kind))
	if err != nil {
		return UnevaluatedRelation{}, fmt.Errorf("unevaluated relation: %w", err)
	}
	if len(missing) == 0 {
		return UnevaluatedRelation{}, fmt.Errorf("unevaluated relation: at least one missing context is required")
	}
	hasFrom, hasTo := false, false
	for _, ctx := range missing {
		switch ctx {
		case from:
			hasFrom = true
		case to:
			hasTo = true
		default:
			return UnevaluatedRelation{}, fmt.Errorf("unevaluated relation: missing context %q is outside relation %s -> %s", ctx, from, to)
		}
	}
	ordered := make([]string, 0, 2)
	if hasFrom {
		ordered = append(ordered, from)
	}
	if hasTo && to != from {
		ordered = append(ordered, to)
	}
	msg := fmt.Sprintf("relation %s -> %s (%s) is not evaluated: context %s holds no code in this repository",
		from, to, parsedKind, ordered[0])
	if len(ordered) == 2 {
		msg = fmt.Sprintf("relation %s -> %s (%s) is not evaluated: contexts %s and %s hold no code in this repository",
			from, to, parsedKind, ordered[0], ordered[1])
	}
	return UnevaluatedRelation{
		from:            from,
		to:              to,
		kind:            parsedKind,
		missingContexts: ordered,
		message:         msg,
	}, nil
}

// From returns the upstream context name of the unevaluated relation.
func (r UnevaluatedRelation) From() string { return r.from }

// To returns the downstream context name of the unevaluated relation.
func (r UnevaluatedRelation) To() string { return r.to }

// Kind returns the recorded context-map relation kind.
func (r UnevaluatedRelation) Kind() vocab.RelationKind { return r.kind }

// MissingContexts returns a defensive copy of the relation contexts that hold
// no code in this repository, ordered upstream then downstream.
func (r UnevaluatedRelation) MissingContexts() []string {
	return append([]string(nil), r.missingContexts...)
}

// Message returns the human-readable coverage diagnostic for the relation.
func (r UnevaluatedRelation) Message() string { return r.message }

// holdsNoCode reports whether a resolved bounded context genuinely holds no
// code in this repository, rather than merely lacking analyzed facts or having
// its code excluded by a Rule Exclusion.
func (cc contextCode) holdsNoCode() bool {
	if len(cc.files) > 0 || cc.excludedAnalysisFiles > 0 {
		return false
	}
	if cc.zone != "" {
		return len(cc.scope) == 0
	}
	if !cc.hasLocatableTerms() {
		return true
	}
	return cc.scopeParseFailures == 0 && (len(cc.scope) == 0 || cc.scopeIdx.available(rule.FactDeclarations) > 0)
}

func (cc contextCode) hasLocatableTerms() bool {
	return len(cc.ctx.Aggregates) > 0 || len(cc.termNames()) > 0
}

// unevaluatedRelations lists every recorded context-map relation whose
// upstream, downstream, or both contexts hold no code in this repository.
func (code domainCode) unevaluatedRelations() ([]UnevaluatedRelation, error) {
	noCode := map[string]bool{}
	for _, cc := range code.contexts {
		if cc.holdsNoCode() {
			noCode[cc.ctx.Name] = true
		}
	}
	var out []UnevaluatedRelation
	for _, rel := range code.knowledge.Relations {
		var missing []string
		if noCode[rel.From] {
			missing = append(missing, rel.From)
		}
		if noCode[rel.To] && rel.To != rel.From {
			missing = append(missing, rel.To)
		}
		if len(missing) == 0 {
			continue
		}
		ur, err := NewUnevaluatedRelation(rel.From, rel.To, rel.Kind, missing)
		if err != nil {
			return nil, err
		}
		out = append(out, ur)
	}
	return out, nil
}

func copyUnevaluatedRelations(in []UnevaluatedRelation) []UnevaluatedRelation {
	if len(in) == 0 {
		return nil
	}
	out := make([]UnevaluatedRelation, len(in))
	for i, ur := range in {
		ur.missingContexts = append([]string(nil), ur.missingContexts...)
		out[i] = ur
	}
	return out
}
