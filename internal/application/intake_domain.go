package application

import (
	"fmt"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// IntakeResult holds extracted candidate skeletons and an optional report.
type IntakeResult struct {
	Source  string                `json:"source"`
	Project string                `json:"project,omitempty"`
	Found   bool                  `json:"found"`
	Batch   ClassificationBatch   `json:"batch"`
	Report  *ClassificationReport `json:"report,omitempty"`
}

// IntakeDomain reads UbiquitousLanguage (YAML or CML) via vocab.Repository and
// emits candidate skeletons and structural links with unknown canonical answers.
type IntakeDomain struct {
	knowledge  vocab.Repository
	classifier ConceptClassifier
}

// NewIntakeDomain constructs IntakeDomain.
func NewIntakeDomain(knowledge vocab.Repository, classifier ConceptClassifier) (IntakeDomain, error) {
	if knowledge == nil || classifier == nil {
		return IntakeDomain{}, fmt.Errorf("intake domain: missing repository or classifier")
	}
	return IntakeDomain{knowledge: knowledge, classifier: classifier}, nil
}

// Execute builds candidate skeletons from the recorded domain and optionally classifies them.
func (uc IntakeDomain) Execute(classify bool) (IntakeResult, error) {
	lang, found, err := uc.knowledge.RecordedLanguage()
	if err != nil {
		return IntakeResult{}, fmt.Errorf("intake domain: %w", err)
	}
	res := IntakeResult{Source: uc.knowledge.Recording().Path(), Project: lang.Project, Found: found, Batch: ClassificationBatch{Rank: true}}
	if !found {
		return res, nil
	}
	add := func(id, label, ctx string, check ...string) {
		res.Batch.Items = append(res.Batch.Items, CandidateInput{ID: id, Label: label, Context: ctx, Check: check})
	}
	for _, ctx := range lang.Contexts {
		add(ctx.Name, ctx.Definition, ctx.Name, "bounded_context", "context")
		for _, a := range ctx.Aggregates {
			bID, rID := ctx.Name+"/"+a.Name+"#boundary", ctx.Name+"/"+a.Name
			add(bID, a.Name+" boundary", ctx.Name, "aggregate")
			add(rID, a.Definition, ctx.Name, "aggregate_root", "entity", "value_object")
			res.Batch.Links = append(res.Batch.Links, CandidateLink{From: rID, Kind: "root_candidate_of", To: bID})
			if a.Repository != "" {
				add(ctx.Name+"/"+a.Repository, a.Repository, ctx.Name, "repository")
			}
			if a.Factory != "" {
				add(ctx.Name+"/"+a.Factory, a.Factory, ctx.Name, "factory")
			}
			for _, e := range a.Entities {
				add(ctx.Name+"/"+a.Name+"/"+e.Name, e.Definition, ctx.Name, "entity", "value_object")
			}
			for _, inv := range a.Invariants {
				invID := ctx.Name + "/" + a.Name + "/inv/" + inv.Key
				add(invID, inv.Statement, ctx.Name, "invariant", "business_rule", "assertion")
				res.Batch.Links = append(res.Batch.Links, CandidateLink{From: invID, Kind: "governs_boundary", To: bID})
			}
			for _, as := range a.Assertions {
				add(ctx.Name+"/"+a.Name+"/assert/"+as.Key, as.Statement, ctx.Name, "assertion", "invariant")
			}
		}
		for _, v := range ctx.ValueObjects {
			add(ctx.Name+"/"+v.Name, v.Definition, ctx.Name, "value_object", "entity")
			for _, inv := range v.Invariants {
				add(ctx.Name+"/"+v.Name+"/inv/"+inv.Key, inv.Statement, ctx.Name, "invariant", "business_rule")
			}
		}
		for _, ev := range ctx.Events {
			add(ctx.Name+"/"+ev.Name, ev.Definition, ctx.Name, "domain_event")
		}
		for _, s := range ctx.Services {
			add(ctx.Name+"/"+s.Name, s.Definition, ctx.Name, "domain_service", "application_service")
			for _, as := range s.Assertions {
				add(ctx.Name+"/"+s.Name+"/assert/"+as.Key, as.Statement, ctx.Name, "assertion")
			}
		}
		for _, sp := range ctx.Specifications {
			add(ctx.Name+"/"+sp.Name, sp.Definition, ctx.Name, "specification", "invariant")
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
