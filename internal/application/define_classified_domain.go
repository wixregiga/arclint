package application

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

type (
	// DefineRelationInput describes a context relation to classify and record.
	DefineRelationInput struct {
		DefineRelationRequest
		Evidence []EvidenceBlock
	}
	// DefineEntryInput pairs candidate evidence with a DefineDomainRequest.
	DefineEntryInput struct {
		ID           string
		Evidence     []EvidenceBlock
		EvidenceOnly bool
		Req          DefineDomainRequest
	}
	// DefineBatch groups project, entries, links, and relations for gated recording.
	DefineBatch struct {
		ExpectedRevision string
		Digest           string
		Project          *DefineProjectRequest
		Items            []DefineEntryInput
		Links            []CandidateLink
		Relations        []DefineRelationInput
	}
	// DefineRefusal explains why an entry or relation was not authorized to record.
	DefineRefusal struct {
		ID            string              `json:"id"`
		Concept       string              `json:"concept"`
		Status        vocab.VerdictStatus `json:"status"`
		Reason        string              `json:"reason"`
		Conflicts     []ConflictQuote     `json:"conflicts,omitempty"`
		Missing       []string            `json:"missing,omitempty"`
		NextQuestions []RankedQuestion    `json:"next_questions,omitempty"`
	}
	// DefineResult reports the outcome of a dry-run or applied evidence-gated domain define batch.
	DefineResult struct {
		Source   string               `json:"source"`
		Applied  bool                 `json:"applied"`
		Status   string               `json:"status,omitempty"`
		Revision string               `json:"revision,omitempty"`
		Digest   string               `json:"digest,omitempty"`
		Diff     *vocab.LanguageDiff  `json:"diff,omitempty"`
		Refusals []DefineRefusal      `json:"refusals,omitempty"`
		Errors   []string             `json:"errors,omitempty"`
		Planned  []DomainDefineResult `json:"planned,omitempty"`
	}
	// DefineClassifiedDomain classifies evidence, gates via vocab.Classification, stages writes, and commits on apply.
	DefineClassifiedDomain struct {
		knowledge  vocab.Repository
		directory  string
		classifier ConceptClassifier
		rules      rule.Repository
		extensions conformance.ExtensionEvaluator
	}
	stagedRepo struct {
		rec          vocab.DomainRecording
		lang         vocab.UbiquitousLanguage
		found, dirty bool
	}
)

// NewDefineClassifiedDomain constructs DefineClassifiedDomain.
func NewDefineClassifiedDomain(knowledge vocab.Repository, directory string, classifier ConceptClassifier, rules rule.Repository, extensions conformance.ExtensionEvaluator) (DefineClassifiedDomain, error) {
	if knowledge == nil || directory == "" || classifier == nil {
		return DefineClassifiedDomain{}, fmt.Errorf("define classified domain: missing repository, directory, or classifier")
	}
	return DefineClassifiedDomain{knowledge, directory, classifier, rules, extensions}, nil
}

var (
	recordingLocksMu sync.Mutex
	recordingLocks   = map[string]*sync.Mutex{}
)

func recordIfRevision(repo vocab.Repository, expectedRevision string, updated vocab.UbiquitousLanguage) (string, bool, error) {
	if guarded, ok := repo.(vocab.RevisionGuardedRepository); ok {
		curRev, matched, err := guarded.RecordIfRevision(expectedRevision, updated)
		if err != nil {
			return "", false, fmt.Errorf("record domain model: %w", err)
		}
		return curRev, matched, nil
	}
	mu := recordingLock(repo.Recording().Path())
	mu.Lock()
	defer mu.Unlock()
	current, _, err := repo.RecordedLanguage()
	if err != nil {
		return "", false, fmt.Errorf("reload domain model: %w", err)
	}
	if curRev := current.Revision(); curRev != expectedRevision {
		return curRev, false, nil
	}
	if err := repo.Record(updated); err != nil {
		return "", false, fmt.Errorf("save domain model: %w", err)
	}
	return updated.Revision(), true, nil
}

func recordingLock(path string) *sync.Mutex {
	key := filepath.Clean(strings.TrimSpace(path))
	recordingLocksMu.Lock()
	defer recordingLocksMu.Unlock()
	if mu, ok := recordingLocks[key]; ok {
		return mu
	}
	mu := &sync.Mutex{}
	recordingLocks[key] = mu
	return mu
}

func hasRecordableBatchItem(batch DefineBatch) bool {
	if batch.Project != nil || len(batch.Relations) > 0 {
		return true
	}
	for _, it := range batch.Items {
		if !it.EvidenceOnly {
			return true
		}
	}
	return false
}

// Execute classifies, gates, stages, validates, and optionally commits batch.
func (uc DefineClassifiedDomain) Execute(batch DefineBatch, apply bool) (DefineResult, error) {
	if !hasRecordableBatchItem(batch) {
		return DefineResult{}, fmt.Errorf("define classified domain: empty definition batch")
	}
	if batch.Project != nil && !batch.Project.SetName && !batch.Project.SetDescription {
		return DefineResult{}, fmt.Errorf("define classified domain: project requires name or description")
	}
	for _, it := range batch.Items {
		if it.EvidenceOnly {
			continue
		}
		if c := strings.TrimSpace(it.Req.Concept); c != "" {
			if _, err := vocab.ParseRelationKind(c); err == nil {
				label := strings.TrimSpace(it.ID)
				if label == "" {
					label = strings.TrimSpace(it.Req.Name)
				}
				return DefineResult{}, fmt.Errorf("define classified domain: item %q uses relation kind %q under items; define context relations under relations instead", label, c)
			}
		}
	}
	lang, found, err := uc.knowledge.RecordedLanguage()
	if err != nil {
		return DefineResult{}, fmt.Errorf("define classified domain: %w", err)
	}
	liveRev := lang.Revision()
	res := DefineResult{Source: uc.knowledge.Recording().Path(), Revision: liveRev}
	if exp := strings.TrimSpace(batch.ExpectedRevision); exp != "" && exp != liveRev {
		res.Status = "stale_revision"
		res.Errors = []string{fmt.Sprintf("stale revision: expected %s, live recording is %s", exp, liveRev)}
		return res, nil
	}
	if res.Refusals, err = uc.gateBatch(batch, lang); err != nil || len(res.Refusals) > 0 {
		if err != nil {
			return DefineResult{}, fmt.Errorf("define classified domain: %w", err)
		}
		res.Status = "not_recordable"
		return res, nil
	}
	staged := &stagedRepo{rec: uc.knowledge.Recording(), lang: lang, found: found}
	stager, err := NewDefineDomainDefinition(staged, uc.directory)
	if err != nil {
		return DefineResult{}, fmt.Errorf("define classified domain: %w", err)
	}
	res.Planned, res.Errors = stageAll(stager, staged, batch)
	diff := lang.SummaryDiff(staged.lang)
	res.Diff = &diff
	valErrs, err := uc.validateLanguage(staged.lang)
	if err != nil {
		return DefineResult{}, fmt.Errorf("define classified domain: %w", err)
	}
	if res.Errors = append(res.Errors, valErrs...); len(res.Errors) > 0 {
		res.Status = "validation_failed"
		return res, nil
	}
	res.Digest = computeDefineDigest(batch, liveRev, diff)
	if expDigest := strings.TrimSpace(batch.Digest); expDigest != "" && expDigest != res.Digest {
		res.Status = "review_changed"
		res.Errors = append(res.Errors, fmt.Sprintf("review changed: expected digest %s, computed %s", expDigest, res.Digest))
		return res, nil
	}
	if !apply {
		res.Status = "dry_run"
		return res, nil
	}
	if strings.TrimSpace(batch.ExpectedRevision) == "" || strings.TrimSpace(batch.Digest) == "" {
		return DefineResult{}, fmt.Errorf("define classified domain: apply requires expected_revision and digest from evaluate or dry-run")
	}
	if staged.dirty {
		curRev, matched, err := recordIfRevision(uc.knowledge, liveRev, staged.lang)
		if err != nil {
			return DefineResult{}, err
		}
		if !matched {
			res.Status = "stale_revision"
			res.Revision = curRev
			res.Errors = []string{fmt.Sprintf("stale revision: expected %s, live recording is %s", liveRev, curRev)}
			return res, nil
		}
	}
	res.Applied = true
	res.Status = "applied"
	res.Revision = staged.lang.Revision()
	return res, nil
}

func (uc DefineClassifiedDomain) gateBatch(batch DefineBatch, existing vocab.UbiquitousLanguage) ([]DefineRefusal, error) {
	cls := ClassificationBatch{Links: slices.Clone(batch.Links), Rank: true}
	relIDs := make([]string, len(batch.Relations))
	itemIDs := make([]string, len(batch.Items))
	itemConcepts := make([]string, len(batch.Items))
	itemNames := make([]string, len(batch.Items))
	var validator evidenceValidator
	if hasAnyDefineEvidence(batch) || len(batch.Links) > 0 {
		schema, err := uc.classifier.Schema()
		if err != nil {
			return nil, fmt.Errorf("load metamodel schema: %w", err)
		}
		validator = newEvidenceValidator(schema)
		if err := validator.validateTopLevelLinks(batch.Links); err != nil {
			return nil, err
		}
	}
	for i, it := range batch.Items {
		concept := strings.TrimSpace(it.Req.Concept)
		name := strings.TrimSpace(it.Req.Name)
		id := strings.TrimSpace(it.ID)
		if id == "" {
			id = name
		}
		if name == "" {
			name = id
		}
		itemIDs[i], itemConcepts[i], itemNames[i] = id, concept, name
		if concept == string(vocab.ConceptQuestion) {
			if len(it.Evidence) > 0 {
				return nil, fmt.Errorf("item %q (question): questions do not accept evidence blocks", id)
			}
			continue
		}
		var facts []Evidence
		if len(it.Evidence) > 0 {
			evFacts, evLinks, err := validator.compileBlocks(id, it.Evidence)
			if err != nil {
				return nil, err
			}
			facts = evFacts
			cls.Links = append(cls.Links, evLinks...)
		}
		cls.Items = append(cls.Items, CandidateInput{ID: id, Context: it.Req.Context, Check: slices.DeleteFunc([]string{concept}, func(s string) bool { return s == "" }), Facts: facts})
	}
	for i, r := range batch.Relations {
		relIDs[i] = fmt.Sprintf("relation:%s->%s#%d", r.From, r.To, i)
		var facts []Evidence
		if len(r.Evidence) > 0 {
			evFacts, evLinks, err := validator.compileBlocks(relIDs[i], r.Evidence)
			if err != nil {
				return nil, err
			}
			facts = evFacts
			cls.Links = append(cls.Links, evLinks...)
		}
		cls.Items = append(cls.Items, CandidateInput{ID: relIDs[i], Check: slices.DeleteFunc([]string{strings.TrimSpace(r.Kind)}, func(s string) bool { return s == "" }), Facts: facts})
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
	refuse := func(id, concept string, v ConceptVerdict, rep ItemReport, reason string) {
		parts := slices.DeleteFunc(append([]string{reason, v.Reason}, v.Reasons...), func(s string) bool { return s == "" })
		missing := slices.Clone(v.Missing)
		for _, p := range v.ToProve {
			if len(v.Missing) == 0 {
				missing = append(missing, p.Predicate+"="+p.Value)
			}
		}
		out = append(out, DefineRefusal{id, concept, v.Status, strings.Join(parts, "; "), rep.Conflicts, missing, rep.NextQuestions})
	}
	gate := func(id, concept string, rel bool) bool {
		rep := reports[id]
		v, ok := rep.Verdict(concept)
		if !ok {
			v.Status = vocab.VerdictOpen
		}
		cl, err := vocab.NewClassification(concept, v.Status)
		if err == nil && rel {
			_, err = vocab.ParseRelationKind(concept)
		}
		if err == nil {
			err = cl.CanRecord()
		}
		if err != nil {
			refuse(id, concept, v, rep, err.Error())
		}
		return err == nil
	}
	supAgg, supProp := map[[2]string]bool{}, map[[4]string]bool{}
	for i, it := range batch.Items {
		if it.EvidenceOnly {
			continue
		}
		ctxName := effectiveBatchContext(existing, batch, it.Req.Context)
		if c := itemConcepts[i]; c != string(vocab.ConceptQuestion) && gate(itemIDs[i], c, false) {
			if c == string(vocab.ConceptAggregate) {
				supAgg[[2]string{ctxName, itemNames[i]}] = true
			} else if c == conceptRepository || c == conceptFactory {
				supProp[[4]string{c, ctxName, it.Req.Owner, itemNames[i]}] = true
			}
		}
	}
	for i, it := range batch.Items {
		if it.EvidenceOnly {
			continue
		}
		c := itemConcepts[i]
		rep := reports[itemIDs[i]]
		v, ok := rep.Verdict(c)
		if !ok || v.Status != vocab.VerdictSupported {
			continue
		}
		cl, err := vocab.NewClassification(c, v.Status)
		if err != nil || !cl.MutatesAggregate() {
			continue
		}
		ctxName := effectiveBatchContext(existing, batch, it.Req.Context)
		agg, exists := findAggregate(existing, ctxName, itemNames[i])
		if !exists && !supAgg[[2]string{ctxName, itemNames[i]}] {
			if err := cl.CanCreateAggregate(); err != nil {
				refuse(itemIDs[i], c, v, rep, err.Error())
			}
		}
		for _, p := range []struct {
			k, val, cur string
			set         bool
		}{
			{conceptRepository, strings.TrimSpace(it.Req.Change.Repository), agg.Repository, it.Req.Change.SetRepository},
			{conceptFactory, strings.TrimSpace(it.Req.Change.Factory), agg.Factory, it.Req.Change.SetFactory},
		} {
			if !p.set {
				continue
			}
			if p.val == "" {
				refuse(itemIDs[i], p.k, ConceptVerdict{Status: vocab.VerdictOpen}, rep, fmt.Sprintf("blank %s value cannot clear aggregate %q", p.k, itemNames[i]))
				continue
			}
			if p.val != p.cur {
				if err := cl.CanMutateAggregateProperty(p.k, supProp[[4]string{p.k, ctxName, itemNames[i], p.val}]); err != nil {
					refuse(itemIDs[i], p.k, ConceptVerdict{Status: vocab.VerdictOpen}, rep, err.Error())
				}
			}
		}
	}
	for i, r := range batch.Relations {
		gate(relIDs[i], strings.TrimSpace(r.Kind), true)
	}
	return out, nil
}

func stageAll(stager DefineDomainDefinition, staged *stagedRepo, batch DefineBatch) (planned []DomainDefineResult, errs []string) {
	rec := func(label string, out DomainDefineResult, err error) {
		if err != nil {
			errs = append(errs, label+": "+err.Error())
		} else {
			planned = append(planned, out)
		}
	}
	if p := batch.Project; p != nil && (p.SetName || p.SetDescription) {
		out, err := stager.ExecuteProject(*p)
		rec("project", out, err)
	}
	for _, target := range vocab.DDD().DefineOrder {
		if target == string(vocab.ConceptAggregate) {
			for _, r := range batch.Relations {
				out, err := stager.ExecuteRelation(r.DefineRelationRequest)
				rec("relation "+r.From+"->"+r.To, out, err)
			}
		}
		for _, it := range batch.Items {
			if it.EvidenceOnly {
				continue
			}
			concept := strings.TrimSpace(it.Req.Concept)
			if concept != target {
				continue
			}
			req := it.Req
			req.Concept = concept
			req.Name = strings.TrimSpace(req.Name)
			if req.Name == "" {
				req.Name = strings.TrimSpace(it.ID)
			}
			if target == conceptRepository || target == conceptFactory {
				ctxName := effectiveBatchContext(staged.lang, batch, req.Context)
				owner := strings.TrimSpace(req.Owner)
				if _, ok := findAggregate(staged.lang, ctxName, owner); owner == "" || !ok {
					errs = append(errs, fmt.Sprintf("%s %s: context %q records no owner aggregate %q", target, req.Name, ctxName, owner))
					continue
				}
				req = DefineDomainRequest{string(vocab.ConceptAggregate), ctxName, "", owner, vocab.Change{SetRepository: target == conceptRepository, Repository: req.Name, SetFactory: target == conceptFactory, Factory: req.Name}}
			}
			out, err := stager.Execute(req)
			rec(target+" "+req.Name, out, err)
		}
	}
	return planned, errs
}

func (uc DefineClassifiedDomain) validateLanguage(lang vocab.UbiquitousLanguage) ([]string, error) {
	var errs []string
	for _, over := range lang.OverlongTexts() {
		errs = append(errs, over.Error())
	}
	if raw, _ := json.Marshal(lang); strings.ContainsRune(string(raw), '\u2014') {
		errs = append(errs, "domain recording contains an em dash; use plain punctuation")
	}
	if uc.rules == nil {
		return errs, nil
	}
	cfg, err := uc.rules.ConfiguredRules()
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return errs, nil
		}
		return nil, fmt.Errorf("load configured rules: %w", err)
	}
	var domainRules []rule.Rule
	for _, r := range cfg.Rules {
		if ext, ok := r.Constraint().(rule.ExtensionConstraint); ok && ext.Uses == "no-adapter-vocabulary-in-domain" {
			domainRules = append(domainRules, r)
		}
	}
	if len(domainRules) == 0 {
		return errs, nil
	}
	if uc.extensions == nil {
		return nil, fmt.Errorf("cannot evaluate configured rule %s without extension evaluator", domainRules[0].ID())
	}
	lang.Recording = uc.knowledge.Recording()
	obs, err := conformance.NewObservations([]conformance.ObservedFile{{Path: uc.knowledge.Recording().Path()}}, nil)
	if err != nil {
		return nil, fmt.Errorf("build staged observations: %w", err)
	}
	a, err := conformance.Run(conformance.Request{Rules: domainRules, Zones: cfg.Zones, Extensions: uc.extensions, Knowledge: lang, Observations: obs})
	if err != nil {
		return nil, fmt.Errorf("validate staged domain: %w", err)
	}
	for _, v := range a.Violations() {
		errs = append(errs, v.Message())
	}
	for _, d := range a.Diagnostics() {
		if _, _, failed := d.NotEvaluated(); failed {
			errs = append(errs, fmt.Sprintf("extension rule %s failed: %s", d.RuleID(), d.Message()))
		}
	}
	return errs, nil
}

func hasAnyDefineEvidence(batch DefineBatch) bool {
	for _, it := range batch.Items {
		if len(it.Evidence) > 0 {
			return true
		}
	}
	for _, r := range batch.Relations {
		if len(r.Evidence) > 0 {
			return true
		}
	}
	return false
}

func effectiveBatchContext(existing vocab.UbiquitousLanguage, batch DefineBatch, ctxName string) string {
	var extra []string
	for _, it := range batch.Items {
		if !it.EvidenceOnly && strings.TrimSpace(it.Req.Concept) == string(vocab.ConceptBoundedContext) {
			name := strings.TrimSpace(it.Req.Name)
			if name == "" {
				name = strings.TrimSpace(it.ID)
			}
			extra = append(extra, name)
		}
	}
	return existing.ResolveContext(ctxName, extra...)
}

func findAggregate(lang vocab.UbiquitousLanguage, ctxName, aggName string) (vocab.Aggregate, bool) {
	for _, c := range lang.Contexts {
		if c.Name == ctxName {
			for _, a := range c.Aggregates {
				if a.Name == aggName {
					return a, true
				}
			}
		}
	}
	return vocab.Aggregate{}, false
}

func computeDefineDigest(batch DefineBatch, liveRev string, diff vocab.LanguageDiff) string {
	payload := struct {
		Revision  string                `json:"revision"`
		Project   *DefineProjectRequest `json:"project,omitempty"`
		Items     []DefineEntryInput    `json:"items,omitempty"`
		Links     []CandidateLink       `json:"links,omitempty"`
		Relations []DefineRelationInput `json:"relations,omitempty"`
		Diff      vocab.LanguageDiff    `json:"diff"`
	}{
		Revision:  liveRev,
		Project:   batch.Project,
		Items:     batch.Items,
		Links:     batch.Links,
		Relations: batch.Relations,
		Diff:      diff,
	}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func (s *stagedRepo) Recording() vocab.DomainRecording { return s.rec }
func (s *stagedRepo) RecordedLanguage() (vocab.UbiquitousLanguage, bool, error) {
	return s.lang, s.found, nil
}

func (s *stagedRepo) Record(lang vocab.UbiquitousLanguage) error {
	s.lang, s.found, s.dirty = lang, true, true
	return nil
}
