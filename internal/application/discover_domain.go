package application

import (
	"fmt"
	"slices"
	"strings"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

type (
	// DiscoverRequest asks for existing model matches and scoped canonical concept criteria.
	DiscoverRequest struct {
		Terms   []string `json:"terms,omitempty" yaml:"terms,omitempty"`
		Claims  []string `json:"claims,omitempty" yaml:"claims,omitempty"`
		Context string   `json:"context,omitempty" yaml:"context,omitempty"`
		Level   int      `json:"level,omitempty" yaml:"level,omitempty"`
	}
	// SuggestedItem is a copy-ready candidate skeleton for domain_evaluate.
	SuggestedItem struct {
		ID      string   `json:"id"`
		Name    string   `json:"name"`
		Context string   `json:"context,omitempty"`
		Claim   string   `json:"claim,omitempty"`
		Check   []string `json:"check,omitempty"`
	}
	// DiscoverResult combines live UbiquitousLanguage lookup with scoped canonical schema.
	DiscoverResult struct {
		Source         string                    `json:"source"`
		Found          bool                      `json:"found"`
		Revision       string                    `json:"revision"`
		Project        string                    `json:"project,omitempty"`
		Contexts       []string                  `json:"contexts,omitempty"`
		Matches        []vocab.DiscoveryMatch    `json:"matches,omitempty"`
		Homonyms       []vocab.DiscoveryHomonym  `json:"homonyms,omitempty"`
		OpenQuestions  []vocab.DiscoveryQuestion `json:"open_questions,omitempty"`
		Concepts       []ConceptSpec             `json:"concepts,omitempty"`
		Predicates     []SchemaPredicate         `json:"predicates,omitempty"`
		SuggestedItems []SuggestedItem           `json:"suggested_items,omitempty"`
		NextAction     string                    `json:"next_action,omitempty"`
	}
	// DiscoverDomain pairs existing-model discovery with progressive canonical concept schema lookup.
	DiscoverDomain struct {
		knowledge  vocab.Repository
		classifier ConceptClassifier
	}
)

var canonicalClaimChooser = []string{
	"bounded_context", "aggregate", "aggregate_root", "entity", "value_object",
	"invariant", "assertion", "specification", "domain_event", "domain_service",
	"application_service", conceptRepository, conceptFactory, conceptContextRelation,
}

// NewDiscoverDomain constructs DiscoverDomain.
func NewDiscoverDomain(knowledge vocab.Repository, classifier ConceptClassifier) (DiscoverDomain, error) {
	if knowledge == nil || classifier == nil {
		return DiscoverDomain{}, fmt.Errorf("discover domain: missing repository or classifier")
	}
	return DiscoverDomain{knowledge, classifier}, nil
}

// Execute inspects the live domain recording and returns scoped canonical criteria and suggested evaluate items.
func (uc DiscoverDomain) Execute(req DiscoverRequest) (DiscoverResult, error) {
	lang, found, err := uc.knowledge.RecordedLanguage()
	if err != nil {
		return DiscoverResult{}, fmt.Errorf("discover domain: %w", err)
	}
	disc := lang.Discover(vocab.DiscoveryQuery{
		Terms:   req.Terms,
		Context: req.Context,
		Level:   req.Level,
	})
	res := DiscoverResult{
		Source:        uc.knowledge.Recording().Path(),
		Found:         found,
		Revision:      lang.Revision(),
		Project:       disc.Project,
		Contexts:      disc.Contexts,
		Matches:       disc.Matches,
		Homonyms:      disc.Homonyms,
		OpenQuestions: disc.OpenQuestions,
	}
	claims := cleanUniqueStrings(req.Claims)
	if len(claims) == 0 {
		for _, m := range disc.Matches {
			if m.Concept != "" && !slices.Contains(claims, m.Concept) {
				claims = append(claims, m.Concept)
			}
		}
	}
	if len(claims) > 0 {
		doc, err := uc.classifier.ConceptSchema(claims)
		if err != nil {
			return DiscoverResult{}, fmt.Errorf("discover domain schema: %w", err)
		}
		res.Concepts = doc.ConceptsDetail
		res.Predicates = doc.Predicates
	}
	res.SuggestedItems = buildSuggestedItems(req, disc.Matches, res.Concepts)
	res.NextAction = discoverNextAction(claims, disc.Homonyms)
	return res, nil
}

func buildSuggestedItems(req DiscoverRequest, matches []vocab.DiscoveryMatch, specs []ConceptSpec) []SuggestedItem {
	terms := cleanUniqueStrings(req.Terms)
	if len(terms) == 0 {
		return nil
	}
	defaultClaim := ""
	if norm := cleanUniqueStrings(req.Claims); len(norm) == 1 {
		defaultClaim = norm[0]
		if strings.EqualFold(defaultClaim, "relation") {
			defaultClaim = conceptContextRelation
		}
	}
	check := make([]string, 0, len(specs))
	for _, s := range specs {
		check = append(check, s.Key)
	}
	out := make([]SuggestedItem, 0, len(terms))
	for _, term := range terms {
		item := SuggestedItem{
			ID:      term,
			Name:    term,
			Context: strings.TrimSpace(req.Context),
			Claim:   defaultClaim,
			Check:   slices.Clone(check),
		}
		for _, m := range matches {
			if strings.EqualFold(m.QueryTerm, term) && (m.MatchKind == matchKindExact || m.MatchKind == "alias") {
				item.Name = m.Name
				if item.Context == "" {
					item.Context = m.Context
				}
				if item.Claim == "" {
					item.Claim = m.Concept
				}
				break
			}
		}
		if item.Context != "" && !strings.Contains(item.ID, "/") {
			item.ID = item.Context + "/" + item.Name
		}
		out = append(out, item)
	}
	return out
}

func discoverNextAction(claims []string, homonyms []vocab.DiscoveryHomonym) string {
	var parts []string
	if len(homonyms) > 0 {
		parts = append(parts, "Disambiguate cross-context homonyms by setting an explicit context on each item.")
	}
	if len(claims) == 0 {
		parts = append(parts, "Choose canonical claim(s) from: "+strings.Join(canonicalClaimChooser, ", ")+". Call domain_discover with claims or domain_evaluate with sourced evidence and claim.")
	} else {
		parts = append(parts, "Gather directly observed evidence for the listed predicates and call domain_evaluate with evidence blocks, claim, and expected_revision.")
	}
	return strings.Join(parts, " ")
}

func cleanUniqueStrings(in []string) []string {
	var out []string
	for _, s := range in {
		if t := strings.TrimSpace(s); t != "" && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}
