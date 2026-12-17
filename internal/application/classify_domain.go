package application

import (
	"fmt"
	"strings"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

const (
	conceptRepository      = "repository"
	conceptFactory         = "factory"
	conceptContextRelation = "context_relation"
	arclintKindNotRecorded = "not_recorded"
	matchKindExact         = "exact"
)

type (
	// ConceptClassifier evaluates candidate evidence against the canonical meta-model.
	ConceptClassifier interface {
		Schema() (SchemaDocument, error)
		ConceptSchema(concepts []string) (SchemaDocument, error)
		Classify(batch ClassificationBatch) (ClassificationReport, error)
		NewSession() (ClassificationSession, error)
	}
	// ClassificationSession reuses warm solver state across streamed batches.
	ClassificationSession interface {
		Classify(batch ClassificationBatch) (ClassificationReport, error)
		Close() error
	}
	// Evidence records one predicate observation or cue for a candidate.
	Evidence struct {
		Predicate string `json:"predicate"`
		Value     bool   `json:"value"`
		RuleID    string `json:"rule_id,omitempty"`
		Source    string `json:"source,omitempty"`
	}
	// CandidateInput holds one candidate's identity, focus, facts, and cues.
	CandidateInput struct {
		ID      string     `json:"id"`
		Label   string     `json:"label,omitempty"`
		Context string     `json:"context,omitempty"`
		Check   []string   `json:"check,omitempty"`
		Facts   []Evidence `json:"facts,omitempty"`
		Cues    []Evidence `json:"cues,omitempty"`
	}
	// CandidateLink connects two candidates across a typed structural relation.
	CandidateLink struct {
		From string `json:"from"`
		Kind string `json:"kind"`
		To   string `json:"to"`
	}
	// ClassificationBatch bundles candidates, links, and reporting flags.
	ClassificationBatch struct {
		Items                  []CandidateInput `json:"items"`
		Links                  []CandidateLink  `json:"links,omitempty"`
		Rank, ShowAll, Compact bool             `json:"-"`
		Audience               string           `json:"-"`
	}
	// PredVal pairs one predicate name with its yes/no value.
	PredVal struct {
		Predicate string `json:"predicate"`
		Value     string `json:"value"`
	}
	// ConflictQuote surfaces both supporting and refuting sources on a conflict.
	ConflictQuote struct {
		Predicate  string   `json:"predicate"`
		YesSources []string `json:"yes_sources,omitempty"`
		NoSources  []string `json:"no_sources,omitempty"`
	}
	// TraceEdge records one provenance step for a concept verdict.
	TraceEdge struct {
		Candidate string     `json:"candidate"`
		Predicate string     `json:"predicate"`
		Value     string     `json:"value"`
		Rule      string     `json:"rule"`
		Source    string     `json:"source,omitempty"`
		From      *[3]string `json:"from,omitempty"`
	}
	// DerivedFact records an inferred predicate derived by a bridge or implication rule.
	DerivedFact struct {
		Predicate string `json:"predicate"`
		Value     string `json:"value"`
		RuleID    string `json:"rule_id"`
		Source    string `json:"source"`
	}
	// RankedQuestion is one next-best clarifying question ordered by solver policy.
	RankedQuestion struct {
		Key         string              `json:"key"`
		Participant string              `json:"participant"`
		Space       string              `json:"space"`
		Cost        int                 `json:"cost"`
		Score       float64             `json:"score"`
		Prompt      string              `json:"prompt"`
		IfYes       map[string][]string `json:"if_yes"`
		IfNo        map[string][]string `json:"if_no"`
	}
	// ConceptVerdict holds the verdict, action, backfills, and trace for one concept.
	ConceptVerdict struct {
		Concept            string              `json:"concept"`
		Status             vocab.VerdictStatus `json:"status"`
		Action             string              `json:"action"`
		ArclintKind        string              `json:"arclint_kind"`
		Reason             string              `json:"reason,omitempty"`
		Reasons            []string            `json:"reasons,omitempty"`
		Conflicts          []string            `json:"conflicts,omitempty"`
		Missing            []string            `json:"missing,omitempty"`
		ToProve            []PredVal           `json:"to_prove,omitempty"`
		ToRefute           []PredVal           `json:"to_refute,omitempty"`
		ProveAlternatives  [][]PredVal         `json:"prove_alternatives,omitempty"`
		RefuteAlternatives [][]PredVal         `json:"refute_alternatives,omitempty"`
		Review             []string            `json:"review,omitempty"`
		Why                []TraceEdge         `json:"why,omitempty"`
		Realizes           []string            `json:"realizes,omitempty"`
		Specializes        []string            `json:"specializes,omitempty"`
	}
	// ItemReport aggregates verdicts, diagnostics, and ranked questions for one candidate.
	ItemReport struct {
		ID            string           `json:"id"`
		Label         string           `json:"label,omitempty"`
		Context       string           `json:"context,omitempty"`
		Verdicts      []ConceptVerdict `json:"verdicts"`
		Conflicts     []ConflictQuote  `json:"conflicts,omitempty"`
		DerivedFacts  []DerivedFact    `json:"derived_facts,omitempty"`
		ActiveCues    []Evidence       `json:"active_cues,omitempty"`
		RetractedCues []Evidence       `json:"retracted_cues,omitempty"`
		Splits        [][2]string      `json:"splits,omitempty"`
		LinkWarnings  []string         `json:"link_warnings,omitempty"`
		NextQuestions []RankedQuestion `json:"next_questions,omitempty"`
	}
	// ClassificationReport holds all item reports for a batch.
	ClassificationReport struct {
		Items []ItemReport `json:"items"`
	}
	// SchemaPredicate describes one canonical yes/no predicate.
	SchemaPredicate struct {
		Key         string `json:"key"`
		Prompt      string `json:"prompt"`
		Participant string `json:"participant"`
		Space       string `json:"space"`
		Cost        int    `json:"cost"`
	}
	// ConceptSpec describes one canonical concept's criteria and typed relationships.
	ConceptSpec struct {
		Key          string   `json:"key"`
		Summary      string   `json:"summary,omitempty"`
		ArclintKind  string   `json:"arclint_kind"`
		Tests        []string `json:"tests,omitempty"`
		AnyOf        []string `json:"any_of,omitempty"`
		Discuss      []string `json:"discuss,omitempty"`
		Specializes  []string `json:"specializes,omitempty"`
		Incompatible []string `json:"incompatible,omitempty"`
		CanRealize   []string `json:"can_realize,omitempty"`
		CanContain   []string `json:"can_contain,omitempty"`
		CanCause     []string `json:"can_cause,omitempty"`
	}
	// SchemaDocument describes the black-box classification contract.
	SchemaDocument struct {
		Concepts       []string            `json:"concepts"`
		ConceptsDetail []ConceptSpec       `json:"concepts_detail,omitempty"`
		LinkKinds      map[string][]string `json:"link_kinds,omitempty"`
		LinkTargets    map[string][]string `json:"link_targets,omitempty"`
		Predicates     []SchemaPredicate   `json:"predicates"`
	}
	// ClassifyDomain coordinates black-box classification over ConceptClassifier.
	ClassifyDomain struct{ classifier ConceptClassifier }
)

// Verdict returns the ConceptVerdict for concept key if present.
func (r ItemReport) Verdict(concept string) (ConceptVerdict, bool) {
	for _, v := range r.Verdicts {
		if v.Concept == concept {
			return v, true
		}
	}
	return ConceptVerdict{}, false
}

// ArclintKind maps a meta-model concept key to where it records in a domain file.
func ArclintKind(conceptKey string) string {
	k := strings.TrimSpace(conceptKey)
	if c, ok := vocab.RecordableConcept(k); ok {
		return string(c)
	}
	if k == conceptRepository || k == conceptFactory {
		return "aggregate." + k
	}
	if _, err := vocab.ParseRelationKind(k); err == nil {
		return "relation." + k
	}
	return arclintKindNotRecorded
}

// VerdictAction maps a concept key and verdict status to its decision action.
func VerdictAction(conceptKey string, status vocab.VerdictStatus) string {
	switch status {
	case vocab.VerdictConflict:
		return "resolve_conflict"
	case vocab.VerdictDeferred:
		return "defer_to_dev"
	case vocab.VerdictContradicted:
		return "reject"
	case vocab.VerdictSupported:
		if ArclintKind(conceptKey) == arclintKindNotRecorded {
			return "exclude_from_domain"
		}
		return "record"
	default:
		return "ask"
	}
}

// NewClassifyDomain constructs ClassifyDomain.
func NewClassifyDomain(c ConceptClassifier) (ClassifyDomain, error) {
	if c == nil {
		return ClassifyDomain{}, fmt.Errorf("classify domain: missing concept classifier")
	}
	return ClassifyDomain{c}, nil
}

// Schema returns the black-box classification schema document.
func (uc ClassifyDomain) Schema() (SchemaDocument, error) {
	doc, err := uc.classifier.Schema()
	if err != nil {
		return SchemaDocument{}, fmt.Errorf("classify domain schema: %w", err)
	}
	return doc, nil
}

// ConceptSchema returns progressive schema details scoped to requested concepts and canonical neighbors.
func (uc ClassifyDomain) ConceptSchema(concepts []string) (SchemaDocument, error) {
	doc, err := uc.classifier.ConceptSchema(concepts)
	if err != nil {
		return SchemaDocument{}, fmt.Errorf("classify domain concept schema: %w", err)
	}
	return doc, nil
}

// Execute evaluates one batch of candidates and links.
func (uc ClassifyDomain) Execute(batch ClassificationBatch) (ClassificationReport, error) {
	rep, err := uc.classifier.Classify(batch)
	if err != nil {
		return ClassificationReport{}, fmt.Errorf("classify domain: %w", err)
	}
	return rep, nil
}

// ExecuteStream classifies a sequence of batches over one warm session.
func (uc ClassifyDomain) ExecuteStream(next func() (ClassificationBatch, bool, error), emit func(ClassificationReport) error) error {
	s, err := uc.classifier.NewSession()
	if err != nil {
		return fmt.Errorf("classify domain session: %w", err)
	}
	defer func() { _ = s.Close() }()
	for {
		batch, ok, err := next()
		if err != nil || !ok {
			return err
		}
		rep, err := s.Classify(batch)
		if err != nil {
			return fmt.Errorf("classify domain stream: %w", err)
		}
		if err := emit(rep); err != nil {
			return err
		}
	}
}
