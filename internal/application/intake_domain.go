package application

import (
	"fmt"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

type (
	// IntakeQuestion summarizes one recorded open question in a bounded context.
	IntakeQuestion struct {
		Context string `json:"context"`
		Key     string `json:"key"`
		Text    string `json:"text"`
	}
	// IntakeResult holds extracted candidate skeletons, open questions, and an optional report.
	IntakeResult struct {
		Source        string                `json:"source"`
		Project       string                `json:"project,omitempty"`
		Found         bool                  `json:"found"`
		Revision      string                `json:"revision,omitempty"`
		Batch         ClassificationBatch   `json:"batch"`
		OpenQuestions []IntakeQuestion      `json:"open_questions,omitempty"`
		Report        *ClassificationReport `json:"report,omitempty"`
	}
	// IntakeDomain reads UbiquitousLanguage via vocab.Repository and emits candidate skeletons.
	IntakeDomain struct {
		knowledge  vocab.Repository
		classifier ConceptClassifier
	}
)

// NewIntakeDomain constructs IntakeDomain.
func NewIntakeDomain(knowledge vocab.Repository, classifier ConceptClassifier) (IntakeDomain, error) {
	if knowledge == nil || classifier == nil {
		return IntakeDomain{}, fmt.Errorf("intake domain: missing repository or classifier")
	}
	return IntakeDomain{knowledge, classifier}, nil
}

// Execute builds candidate skeletons from the recorded domain and optionally classifies them.
func (uc IntakeDomain) Execute(classify, showAll bool) (IntakeResult, error) {
	lang, found, err := uc.knowledge.RecordedLanguage()
	if err != nil {
		return IntakeResult{}, fmt.Errorf("intake domain: %w", err)
	}
	res := IntakeResult{Source: uc.knowledge.Recording().Path(), Project: lang.Project, Found: found, Revision: lang.Revision(), Batch: ClassificationBatch{Rank: true, ShowAll: showAll, Compact: !showAll}}
	if !found {
		return res, nil
	}
	add := func(id, label, ctx string, check ...string) {
		res.Batch.Items = append(res.Batch.Items, CandidateInput{ID: id, Label: label, Context: ctx, Check: check})
	}
	for _, c := range lang.Contexts {
		p := c.Name + "/"
		add(c.Name, c.Definition, c.Name, "bounded_context", "context")
		for _, a := range c.Aggregates {
			bID, rID := p+a.Name+"#boundary", p+a.Name
			add(bID, a.Name+" boundary", c.Name, "aggregate")
			add(rID, a.Definition, c.Name, "aggregate_root", "entity", "value_object")
			res.Batch.Links = append(res.Batch.Links, CandidateLink{rID, "root_candidate_of", bID})
			for _, prop := range [][2]string{{a.Repository, conceptRepository}, {a.Factory, conceptFactory}} {
				if prop[0] != "" {
					add(p+prop[0], prop[0], c.Name, prop[1])
				}
			}
			for _, e := range a.Entities {
				add(rID+"/"+e.Name, e.Definition, c.Name, "entity", "value_object")
			}
			for _, inv := range a.Invariants {
				add(rID+"/inv/"+inv.Key, inv.Statement, c.Name, "invariant", "business_rule", "assertion")
				res.Batch.Links = append(res.Batch.Links, CandidateLink{rID + "/inv/" + inv.Key, "governs_boundary", bID})
			}
			for _, as := range a.Assertions {
				add(rID+"/assert/"+as.Key, as.Statement, c.Name, "assertion", "invariant")
			}
		}
		for _, v := range c.ValueObjects {
			add(p+v.Name, v.Definition, c.Name, "value_object", "entity")
			for _, inv := range v.Invariants {
				add(p+v.Name+"/inv/"+inv.Key, inv.Statement, c.Name, "invariant", "business_rule")
			}
		}
		for _, ev := range c.Events {
			add(p+ev.Name, ev.Definition, c.Name, "domain_event")
		}
		for _, s := range c.Services {
			add(p+s.Name, s.Definition, c.Name, "domain_service", "application_service")
			for _, as := range s.Assertions {
				add(p+s.Name+"/assert/"+as.Key, as.Statement, c.Name, "assertion")
			}
		}
		for _, sp := range c.Specifications {
			add(p+sp.Name, sp.Definition, c.Name, "specification", "invariant")
		}
		for _, q := range c.Questions {
			res.OpenQuestions = append(res.OpenQuestions, IntakeQuestion{c.Name, q.Key, q.Text})
		}
	}
	for _, r := range lang.Relations {
		add(r.From+"->"+r.To, r.Description, "", string(r.Kind), "context_relation")
	}
	if classify && len(res.Batch.Items) > 0 {
		rep, err := uc.classifier.Classify(res.Batch)
		if err != nil {
			return IntakeResult{}, fmt.Errorf("intake domain classify: %w", err)
		}
		res.Report = &rep
	}
	return res, nil
}
