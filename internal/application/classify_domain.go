package application

import (
	"fmt"
	"strings"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// ConceptClassifier evaluates candidate evidence against the canonical meta-model.
type ConceptClassifier interface {
	Schema() (SchemaDocument, error)
	Classify(batch ClassificationBatch) (ClassificationReport, error)
	NewSession() (ClassificationSession, error)
}

// ClassificationSession reuses warm solver state across streamed batches.
type ClassificationSession interface {
	Classify(batch ClassificationBatch) (ClassificationReport, error)
	Close() error
}

// Evidence records one predicate observation or cue for a candidate.
type Evidence struct {
	Predicate string `json:"predicate"`
	Value     bool   `json:"value"`
	RuleID    string `json:"rule_id,omitempty"`
	Source    string `json:"source,omitempty"`
}

// CandidateInput holds one candidate's identity, focus, facts, and cues.
type CandidateInput struct {
	ID      string     `json:"id"`
	Label   string     `json:"label,omitempty"`
	Context string     `json:"context,omitempty"`
	Check   []string   `json:"check,omitempty"`
	Facts   []Evidence `json:"facts,omitempty"`
	Cues    []Evidence `json:"cues,omitempty"`
}

// CandidateLink connects two candidates across a typed structural relation.
type CandidateLink struct {
	From string `json:"from"`
	Kind string `json:"kind"`
	To   string `json:"to"`
}

// ClassificationBatch bundles candidates, links, and reporting flags.
type ClassificationBatch struct {
	Items   []CandidateInput `json:"items"`
	Links   []CandidateLink  `json:"links,omitempty"`
	Rank    bool             `json:"-"`
	ShowAll bool             `json:"-"`
}

// PredVal pairs one predicate name with its yes/no value.
type PredVal struct {
	Predicate string `json:"predicate"`
	Value     string `json:"value"`
}

// ConflictQuote surfaces both supporting and refuting sources on a conflict.
type ConflictQuote struct {
	Predicate  string   `json:"predicate"`
	YesSources []string `json:"yes_sources,omitempty"`
	NoSources  []string `json:"no_sources,omitempty"`
}

// ContraryReason explains why a concept was contradicted.
type ContraryReason struct {
	Predicate string `json:"predicate"`
	Message   string `json:"message"`
}

// TraceEdge records one provenance step for a concept verdict.
type TraceEdge struct {
	Candidate string     `json:"candidate"`
	Predicate string     `json:"predicate"`
	Value     string     `json:"value"`
	Rule      string     `json:"rule"`
	Source    string     `json:"source,omitempty"`
	From      *[3]string `json:"from,omitempty"`
}

// DerivedFact records an inferred predicate derived by a bridge or implication rule.
type DerivedFact struct {
	Predicate string `json:"predicate"`
	Value     string `json:"value"`
	RuleID    string `json:"rule_id"`
	Source    string `json:"source"`
}

// RankedQuestion is one next-best clarifying question ordered by solver policy.
type RankedQuestion struct {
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
type ConceptVerdict struct {
	Concept            string              `json:"concept"`
	Status             vocab.VerdictStatus `json:"status"`
	Action             string              `json:"action"`
	ArclintKind        string              `json:"arclint_kind"`
	Reason             string              `json:"reason,omitempty"`
	Reasons            []ContraryReason    `json:"reasons,omitempty"`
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
type ItemReport struct {
	ID            string                    `json:"id"`
	Context       string                    `json:"context,omitempty"`
	Check         []string                  `json:"check,omitempty"`
	Verdicts      []ConceptVerdict          `json:"verdicts"`
	AllVerdicts   map[string]ConceptVerdict `json:"-"`
	Conflicts     []ConflictQuote           `json:"conflicts,omitempty"`
	DerivedFacts  []DerivedFact             `json:"derived_facts,omitempty"`
	ActiveCues    []Evidence                `json:"active_cues,omitempty"`
	RetractedCues []Evidence                `json:"retracted_cues,omitempty"`
	Splits        [][2]string               `json:"splits,omitempty"`
	LinkWarnings  []string                  `json:"link_warnings,omitempty"`
	NextQuestions []RankedQuestion          `json:"next_questions,omitempty"`
}

// ClassificationReport holds all item reports for a batch.
type ClassificationReport struct {
	Items []ItemReport `json:"items"`
}

// SchemaConcept describes one concept in the published black-box contract.
type SchemaConcept struct {
	Key         string `json:"key"`
	Title       string `json:"title"`
	ArclintKind string `json:"arclint_kind"`
}

// SchemaLinkKind describes one cross-candidate link kind and its preconditions.
type SchemaLinkKind struct {
	Kind        string `json:"kind"`
	Description string `json:"description"`
}

// SchemaPredicate describes one canonical yes/no predicate.
type SchemaPredicate struct {
	Key         string `json:"key"`
	Prompt      string `json:"prompt"`
	Participant string `json:"participant"`
	Space       string `json:"space"`
	Cost        int    `json:"cost"`
}

// SchemaDocument describes the black-box classification contract.
type SchemaDocument struct {
	Concepts   []SchemaConcept   `json:"concepts"`
	LinkKinds  []SchemaLinkKind  `json:"link_kinds"`
	Predicates []SchemaPredicate `json:"predicates"`
}

const (
	conceptRepository = "repository"
	conceptFactory    = "factory"
)

// ArclintKind maps a meta-model concept key to where it records in a domain file.
func ArclintKind(conceptKey string) string {
	key := strings.TrimSpace(conceptKey)
	if c, ok := vocab.RecordableConcept(key); ok {
		return string(c)
	}
	if key == conceptRepository || key == conceptFactory {
		return "aggregate." + key
	}
	if _, err := vocab.ParseRelationKind(key); err == nil {
		return "relation." + key
	}
	return "not_recorded"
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
		if ArclintKind(conceptKey) == "not_recorded" {
			return "exclude_from_domain"
		}
		return "record"
	default:
		return "ask"
	}
}

// ClassifyDomain coordinates black-box classification over ConceptClassifier.
type ClassifyDomain struct{ classifier ConceptClassifier }

// NewClassifyDomain constructs ClassifyDomain.
func NewClassifyDomain(classifier ConceptClassifier) (ClassifyDomain, error) {
	if classifier == nil {
		return ClassifyDomain{}, fmt.Errorf("classify domain: missing concept classifier")
	}
	return ClassifyDomain{classifier: classifier}, nil
}

// Schema returns the black-box classification schema document.
func (uc ClassifyDomain) Schema() (SchemaDocument, error) {
	doc, err := uc.classifier.Schema()
	if err != nil {
		return SchemaDocument{}, fmt.Errorf("classify domain schema: %w", err)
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
	session, err := uc.classifier.NewSession()
	if err != nil {
		return fmt.Errorf("classify domain session: %w", err)
	}
	defer func() { _ = session.Close() }()
	for {
		batch, ok, err := next()
		if err != nil || !ok {
			return err
		}
		rep, err := session.Classify(batch)
		if err != nil {
			return fmt.Errorf("classify domain stream: %w", err)
		}
		if err := emit(rep); err != nil {
			return err
		}
	}
}
