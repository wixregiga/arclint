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
	From            string
	To              string
	Kind            vocab.RelationKind
	MissingContexts []string
	Message         string
}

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
func (code domainCode) unevaluatedRelations() []UnevaluatedRelation {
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
		msg := fmt.Sprintf("relation %s -> %s (%s) is not evaluated: context %s holds no code in this repository",
			rel.From, rel.To, rel.Kind, missing[0])
		if len(missing) == 2 {
			msg = fmt.Sprintf("relation %s -> %s (%s) is not evaluated: contexts %s hold no code in this repository",
				rel.From, rel.To, rel.Kind, strings.Join(missing, " and "))
		}
		out = append(out, UnevaluatedRelation{
			From:            rel.From,
			To:              rel.To,
			Kind:            rel.Kind,
			MissingContexts: missing,
			Message:         msg,
		})
	}
	return out
}

func copyUnevaluatedRelations(in []UnevaluatedRelation) []UnevaluatedRelation {
	if len(in) == 0 {
		return nil
	}
	out := make([]UnevaluatedRelation, len(in))
	for i, ur := range in {
		ur.MissingContexts = append([]string(nil), ur.MissingContexts...)
		out[i] = ur
	}
	return out
}
