package application

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// DefineProjectInput updates project metadata during meta define.
type DefineProjectInput struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
}

// DefineRelationInput describes a context relation to classify and record.
type DefineRelationInput struct {
	From        string     `json:"from"`
	To          string     `json:"to"`
	Kind        string     `json:"kind"`
	Description string     `json:"description,omitempty"`
	Facts       []Evidence `json:"facts,omitempty"`
}

// DefineEntryInput pairs candidate evidence with domain recording fields.
type DefineEntryInput struct {
	CandidateInput
	Concept    string   `json:"concept"`
	Name       string   `json:"name,omitempty"`
	Owner      string   `json:"owner,omitempty"`
	Definition string   `json:"definition,omitempty"`
	Statement  string   `json:"statement,omitempty"`
	On         string   `json:"on,omitempty"`
	Text       string   `json:"text,omitempty"`
	Identity   string   `json:"identity,omitempty"`
	Aliases    []string `json:"aliases,omitempty"`
	Repository string   `json:"repository,omitempty"`
	Factory    string   `json:"factory,omitempty"`
	RaisedBy   string   `json:"raised_by,omitempty"`
	VerifiedBy []string `json:"verified_by,omitempty"`
}

// DefineBatch groups project, entries, links, and relations for gated recording.
type DefineBatch struct {
	Project   *DefineProjectInput   `json:"project,omitempty"`
	Items     []DefineEntryInput    `json:"items,omitempty"`
	Links     []CandidateLink       `json:"links,omitempty"`
	Relations []DefineRelationInput `json:"relations,omitempty"`
}

// DefineRefusal explains why an entry or relation was not authorized to record.
type DefineRefusal struct {
	ID            string              `json:"id"`
	Concept       string              `json:"concept"`
	Status        vocab.VerdictStatus `json:"status"`
	Reason        string              `json:"reason"`
	Conflicts     []ConflictQuote     `json:"conflicts,omitempty"`
	Missing       []string            `json:"missing,omitempty"`
	NextQuestions []RankedQuestion    `json:"next_questions,omitempty"`
}

// DefineResult reports the outcome of a dry-run or applied meta define batch.
type DefineResult struct {
	Source   string               `json:"source"`
	Applied  bool                 `json:"applied"`
	Refusals []DefineRefusal      `json:"refusals,omitempty"`
	Errors   []string             `json:"errors,omitempty"`
	Planned  []DomainDefineResult `json:"planned,omitempty"`
}

var defineOrder = []string{
	"bounded_context", "aggregate", "aggregate_root", "entity", "value_object",
	"domain_service", "domain_event", "specification", "invariant", "assertion", "question",
}

// DefineClassifiedDomain classifies evidence, gates via vocab.Classification,
// stages writes in memory, validates limits and adapter terms, and writes on apply.
type DefineClassifiedDomain struct {
	knowledge  vocab.Repository
	directory  string
	classifier ConceptClassifier
	rules      rule.Repository
}

// NewDefineClassifiedDomain constructs DefineClassifiedDomain.
func NewDefineClassifiedDomain(knowledge vocab.Repository, directory string, classifier ConceptClassifier, rules rule.Repository) (DefineClassifiedDomain, error) {
	if knowledge == nil || directory == "" || classifier == nil {
		return DefineClassifiedDomain{}, fmt.Errorf("define classified domain: missing repository, directory, or classifier")
	}
	return DefineClassifiedDomain{knowledge, directory, classifier, rules}, nil
}

// Execute classifies, gates, stages, validates, and optionally commits batch.
func (uc DefineClassifiedDomain) Execute(batch DefineBatch, apply bool) (DefineResult, error) {
	res := DefineResult{Source: uc.knowledge.Recording().Path()}
	refusals, err := uc.gateBatch(batch)
	if err != nil {
		return DefineResult{}, fmt.Errorf("define classified domain: %w", err)
	}
	if res.Refusals = refusals; len(refusals) > 0 {
		return res, nil
	}
	lang, found, err := uc.knowledge.RecordedLanguage()
	if err != nil {
		return DefineResult{}, fmt.Errorf("define classified domain: %w", err)
	}
	staged := &stagedRepo{rec: uc.knowledge.Recording(), lang: lang, found: found}
	stager, err := NewDefineDomainDefinition(staged, uc.directory)
	if err != nil {
		return DefineResult{}, fmt.Errorf("define classified domain: %w", err)
	}
	res.Planned, res.Errors = stageAll(stager, batch)
	res.Errors = append(res.Errors, uc.validateLanguage(staged.lang)...)
	if len(res.Errors) > 0 || !apply {
		return res, nil
	}
	if staged.dirty {
		if err := uc.knowledge.Record(staged.lang); err != nil {
			return DefineResult{}, fmt.Errorf("save domain model: %w", err)
		}
	}
	res.Applied = true
	return res, nil
}

func (uc DefineClassifiedDomain) gateBatch(batch DefineBatch) ([]DefineRefusal, error) {
	cls, relIDs := ClassificationBatch{Links: batch.Links, Rank: true}, map[int]string{}
	for _, it := range batch.Items {
		if c := strings.TrimSpace(it.Concept); c != string(vocab.ConceptQuestion) {
			var chk []string
			if c != "" {
				chk = []string{c}
			}
			cls.Items = append(cls.Items, CandidateInput{ID: firstNonEmpty(it.ID, it.Name), Context: it.Context, Check: chk, Facts: it.Facts, Cues: it.Cues})
		}
	}
	for i, r := range batch.Relations {
		if len(r.Facts) > 0 {
			relIDs[i] = fmt.Sprintf("relation:%s->%s#%d", r.From, r.To, i)
			cls.Items = append(cls.Items, CandidateInput{ID: relIDs[i], Check: []string{strings.TrimSpace(r.Kind)}, Facts: r.Facts})
		}
	}
	reports := make(map[string]ItemReport, len(cls.Items))
	if len(cls.Items) > 0 {
		rep, err := uc.classifier.Classify(cls)
		if err != nil {
			return nil, fmt.Errorf("classify batch: %w", err)
		}
		for _, it := range rep.Items {
			reports[it.ID] = it
		}
	}
	var out []DefineRefusal
	add := func(id, concept string, v ConceptVerdict, rep ItemReport, reason string) {
		if v.Reason != "" {
			reason += "; " + v.Reason
		}
		for _, r := range v.Reasons {
			reason += "; " + r.Predicate + ": " + r.Message
		}
		missing := slices.Clone(v.Missing)
		if len(missing) == 0 {
			for _, p := range v.ToProve {
				missing = append(missing, p.Predicate+"="+p.Value)
			}
		}
		out = append(out, DefineRefusal{id, concept, v.Status, reason, rep.Conflicts, missing, rep.NextQuestions})
	}
	for _, it := range batch.Items {
		c := strings.TrimSpace(it.Concept)
		if c == string(vocab.ConceptQuestion) {
			continue
		}
		id, rep := firstNonEmpty(it.ID, it.Name), reports[firstNonEmpty(it.ID, it.Name)]
		v, ok := rep.AllVerdicts[c]
		if !ok {
			v.Status = vocab.VerdictOpen
		}
		cl, err := vocab.NewClassification(c, v.Status)
		if err == nil {
			err = cl.CanRecord()
		}
		if err != nil {
			add(id, c, v, rep, err.Error())
		}
	}
	for i, r := range batch.Relations {
		id, ok := relIDs[i]
		if !ok {
			continue
		}
		kind, rep := strings.TrimSpace(r.Kind), reports[id]
		v := rep.AllVerdicts[kind]
		if _, err := vocab.ParseRelationKind(kind); err != nil {
			add(id, kind, v, rep, err.Error())
		} else if v.Status != vocab.VerdictSupported {
			add(id, kind, v, rep, fmt.Sprintf("relation kind %q has status %s (requires Supported)", kind, v.Status))
		}
	}
	return out, nil
}

func stageAll(stager DefineDomainDefinition, batch DefineBatch) ([]DomainDefineResult, []string) {
	var planned []DomainDefineResult
	var errs []string
	rec := func(label string, out DomainDefineResult, err error) {
		if err != nil {
			errs = append(errs, label+": "+err.Error())
			return
		}
		planned = append(planned, out)
	}
	if p := batch.Project; p != nil && (strings.TrimSpace(p.Name) != "" || strings.TrimSpace(p.Description) != "") {
		out, err := stager.ExecuteProject(DefineProjectRequest{strings.TrimSpace(p.Name) != "", p.Name, strings.TrimSpace(p.Description) != "", p.Description})
		rec("project", out, err)
	}
	for _, target := range defineOrder {
		if target == "aggregate" {
			for _, r := range batch.Relations {
				out, err := stager.ExecuteRelation(DefineRelationRequest{r.From, r.To, strings.TrimSpace(r.Kind) != "", r.Kind, strings.TrimSpace(r.Description) != "", r.Description})
				rec("relation "+r.From+"->"+r.To, out, err)
			}
		}
		for _, it := range batch.Items {
			if strings.TrimSpace(it.Concept) != target {
				continue
			}
			ch := vocab.Change{
				SetDefinition: it.Definition != "", Definition: it.Definition, SetStatement: it.Statement != "", Statement: it.Statement,
				SetOn: it.On != "", On: it.On, SetVerifiedBy: len(it.VerifiedBy) > 0, VerifiedBy: it.VerifiedBy,
				SetText: it.Text != "", Text: it.Text, SetIdentity: it.Identity != "", Identity: it.Identity,
				SetAliases: len(it.Aliases) > 0, Aliases: it.Aliases, SetRepository: it.Repository != "", Repository: it.Repository,
				SetFactory: it.Factory != "", Factory: it.Factory, SetRaisedBy: it.RaisedBy != "", RaisedBy: it.RaisedBy,
			}
			name := firstNonEmpty(it.Name, it.ID)
			out, err := stager.Execute(DefineDomainRequest{target, it.Context, it.Owner, name, ch})
			rec(target+" "+name, out, err)
		}
	}
	return planned, errs
}

func (uc DefineClassifiedDomain) validateLanguage(lang vocab.UbiquitousLanguage) []string {
	var errs []string
	for _, over := range lang.OverlongTexts() {
		errs = append(errs, over.Error())
	}
	raw, _ := json.Marshal(lang)
	text := string(raw)
	if strings.ContainsRune(text, '\u2014') {
		errs = append(errs, "domain recording contains an em dash; use plain punctuation")
	}
	if uc.rules == nil {
		return errs
	}
	cfg, err := uc.rules.ConfiguredRules()
	if err != nil {
		return errs
	}
	for _, r := range cfg.Rules {
		ext, ok := r.Constraint().(rule.ExtensionConstraint)
		if !ok || ext.Uses != "no-adapter-vocabulary-in-domain" {
			continue
		}
		rawList, _ := ext.With["terms"].([]any)
		for _, item := range rawList {
			s, _ := item.(string)
			if s = strings.TrimSpace(s); s == "" {
				continue
			}
			if re, err := regexp.Compile(`(?i)\b` + regexp.QuoteMeta(s) + `\b`); err == nil && re.MatchString(text) {
				errs = append(errs, fmt.Sprintf("domain recording mentions forbidden adapter term %q", s))
			}
		}
	}
	return errs
}

func firstNonEmpty(a, b string) string {
	if s := strings.TrimSpace(a); s != "" {
		return s
	}
	return strings.TrimSpace(b)
}

type stagedRepo struct {
	rec          vocab.DomainRecording
	lang         vocab.UbiquitousLanguage
	found, dirty bool
}

func (s *stagedRepo) Recording() vocab.DomainRecording { return s.rec }
func (s *stagedRepo) RecordedLanguage() (vocab.UbiquitousLanguage, bool, error) {
	return s.lang, s.found, nil
}

func (s *stagedRepo) Record(lang vocab.UbiquitousLanguage) error {
	s.lang, s.found, s.dirty = lang, true, true
	return nil
}
