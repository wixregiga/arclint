package application

import (
	"fmt"
	"slices"
	"strings"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

const (
	evalStatusNoDomainChange    = "no_domain_change"
	evalStatusStaleRevision     = "stale_revision"
	evalStatusNeedsFocus        = "needs_focus"
	evalStatusConflict          = "conflict"
	evalStatusDisagreement      = "classification_disagreement"
	evalStatusAlreadySatisfied  = "already_satisfied"
	evalStatusSupportedChange   = "supported_change"
	evalStatusExcludedNonDomain = "excluded_non_domain"
	evalStatusDeferred          = "deferred"
	evalStatusContradicted      = "contradicted"
	evalStatusUnresolved        = "unresolved"
	evalStatusNeedsDetails      = "needs_details"
	evalStatusReadyToDefine     = "ready_to_define"
	evalStatusRecordableQ       = "recordable_question"
	evalHandoffNeedsResolution  = "needs_resolution"
)

type (
	// EvidenceLink connects a candidate to another candidate id inside an evidence block.
	EvidenceLink struct {
		Kind string `json:"kind" yaml:"kind"`
		To   string `json:"to" yaml:"to"`
	}
	// EvidenceBlock groups observed predicates and links under one sourced passage.
	EvidenceBlock struct {
		SourceKind string         `json:"source_kind" yaml:"source_kind"`
		Source     string         `json:"source" yaml:"source"`
		Quote      string         `json:"quote" yaml:"quote"`
		Yes        []string       `json:"yes,omitempty" yaml:"yes,omitempty"`
		No         []string       `json:"no,omitempty" yaml:"no,omitempty"`
		Links      []EvidenceLink `json:"links,omitempty" yaml:"links,omitempty"`
	}
	// EvaluateItem describes one candidate with sourced evidence, canonical claim, and optional recording fields.
	EvaluateItem struct {
		ID           string          `json:"id" yaml:"id"`
		Label        string          `json:"label,omitempty" yaml:"label,omitempty"`
		Context      string          `json:"context,omitempty" yaml:"context,omitempty"`
		Owner        string          `json:"owner,omitempty" yaml:"owner,omitempty"`
		Name         string          `json:"name,omitempty" yaml:"name,omitempty"`
		Evidence     []EvidenceBlock `json:"evidence,omitempty" yaml:"evidence,omitempty"`
		Claim        string          `json:"claim,omitempty" yaml:"claim,omitempty"`
		Check        []string        `json:"check,omitempty" yaml:"check,omitempty"`
		Definition   string          `json:"definition,omitempty" yaml:"definition,omitempty"`
		Statement    string          `json:"statement,omitempty" yaml:"statement,omitempty"`
		On           string          `json:"on,omitempty" yaml:"on,omitempty"`
		Text         string          `json:"text,omitempty" yaml:"text,omitempty"`
		Identity     string          `json:"identity,omitempty" yaml:"identity,omitempty"`
		Aliases      []string        `json:"aliases,omitempty" yaml:"aliases,omitempty"`
		Repository   string          `json:"repository,omitempty" yaml:"repository,omitempty"`
		Factory      string          `json:"factory,omitempty" yaml:"factory,omitempty"`
		RaisedBy     string          `json:"raised_by,omitempty" yaml:"raised_by,omitempty"`
		VerifiedBy   []string        `json:"verified_by,omitempty" yaml:"verified_by,omitempty"`
		From         string          `json:"from,omitempty" yaml:"from,omitempty"`
		To           string          `json:"to,omitempty" yaml:"to,omitempty"`
		EvidenceOnly bool            `json:"evidence_only,omitempty" yaml:"evidence_only,omitempty"`
	}
	// EvaluateProject carries optional project name and description edits.
	EvaluateProject struct {
		Name        string `json:"name,omitempty" yaml:"name,omitempty"`
		Description string `json:"description,omitempty" yaml:"description,omitempty"`
	}
	// EvaluateRequest asks to classify claims against the live domain model and preview structural impact.
	EvaluateRequest struct {
		Intent           string           `json:"intent,omitempty" yaml:"intent,omitempty"`
		Audience         string           `json:"audience,omitempty" yaml:"audience,omitempty"`
		ExpectedRevision string           `json:"expected_revision,omitempty" yaml:"expected_revision,omitempty"`
		Project          *EvaluateProject `json:"project,omitempty" yaml:"project,omitempty"`
		Items            []EvaluateItem   `json:"items,omitempty" yaml:"items,omitempty"`
		Links            []CandidateLink  `json:"links,omitempty" yaml:"links,omitempty"`
	}
	// QuestionTarget preserves one candidate's original rank and score inside a grouped question.
	QuestionTarget struct {
		ID    string  `json:"id"`
		Rank  int     `json:"rank"`
		Score float64 `json:"score"`
	}
	// GroupedQuestion merges identical clarifying prompts across candidates without altering rank order.
	GroupedQuestion struct {
		Key         string           `json:"key"`
		Participant string           `json:"participant"`
		Space       string           `json:"space"`
		Prompt      string           `json:"prompt"`
		Targets     []QuestionTarget `json:"targets"`
	}
	// EvaluatedItem reports model-aware status, existing matches, and Clingo verdicts for one candidate.
	EvaluatedItem struct {
		ID              string                 `json:"id"`
		Name            string                 `json:"name,omitempty"`
		Context         string                 `json:"context,omitempty"`
		Claim           string                 `json:"claim,omitempty"`
		ResolvedClaim   string                 `json:"resolved_claim,omitempty"`
		Verdict         vocab.VerdictStatus    `json:"verdict,omitempty"`
		Handoff         string                 `json:"handoff"`
		ExistingMatches []vocab.DiscoveryMatch `json:"existing_matches,omitempty"`
		Verdicts        []ConceptVerdict       `json:"verdicts,omitempty"`
		Conflicts       []ConflictQuote        `json:"conflicts,omitempty"`
		DerivedFacts    []DerivedFact          `json:"derived_facts,omitempty"`
		Splits          [][2]string            `json:"splits,omitempty"`
		LinkWarnings    []string               `json:"link_warnings,omitempty"`
	}
	// ImpactPreview summarizes staged mutations, affected references, and validation errors.
	ImpactPreview struct {
		Diff         vocab.LanguageDiff `json:"diff"`
		AffectedRefs []string           `json:"affected_refs,omitempty"`
		Errors       []string           `json:"errors,omitempty"`
		Refusals     []DefineRefusal    `json:"refusals,omitempty"`
	}
	// ReadyDefineRequest is a copy-ready payload accepted by domain_define and arclint domain define.
	ReadyDefineRequest struct {
		ExpectedRevision string           `json:"expected_revision"`
		Digest           string           `json:"digest"`
		Project          *EvaluateProject `json:"project,omitempty"`
		Items            []EvaluateItem   `json:"items,omitempty"`
		Links            []CandidateLink  `json:"links,omitempty"`
	}
	// EvaluateResult combines model-aware verdicts, grouped questions, impact preview, and copy-ready define request.
	EvaluateResult struct {
		Source          string                   `json:"source"`
		Status          string                   `json:"status"`
		Revision        string                   `json:"revision"`
		RequiredChanges []string                 `json:"required_changes"`
		CanonicalClaims []string                 `json:"canonical_claims,omitempty"`
		Homonyms        []vocab.DiscoveryHomonym `json:"homonyms,omitempty"`
		Items           []EvaluatedItem          `json:"items,omitempty"`
		Questions       []GroupedQuestion        `json:"questions,omitempty"`
		Impact          *ImpactPreview           `json:"impact,omitempty"`
		DefineRequest   *ReadyDefineRequest      `json:"define_request,omitempty"`
		Errors          []string                 `json:"errors,omitempty"`
		NextAction      string                   `json:"next_action,omitempty"`
	}
	// EvaluateDomain coordinates model-aware claim evaluation, question grouping, and dry-run impact preview.
	EvaluateDomain struct {
		knowledge  vocab.Repository
		classifier ConceptClassifier
		define     DefineClassifiedDomain
	}
)

// NewEvaluateDomain constructs EvaluateDomain.
func NewEvaluateDomain(knowledge vocab.Repository, classifier ConceptClassifier, define DefineClassifiedDomain) (EvaluateDomain, error) {
	if knowledge == nil || classifier == nil {
		return EvaluateDomain{}, fmt.Errorf("evaluate domain: missing repository or classifier")
	}
	return EvaluateDomain{knowledge, classifier, define}, nil
}

// Execute evaluates candidate claims against the live recording and canonical Clingo model without writing to disk.
func (uc EvaluateDomain) Execute(req EvaluateRequest) (EvaluateResult, error) {
	intent, err := vocab.ParseClassificationIntent(req.Intent)
	if err != nil {
		return EvaluateResult{}, fmt.Errorf("evaluate domain: %w", err)
	}
	lang, _, err := uc.knowledge.RecordedLanguage()
	if err != nil {
		return EvaluateResult{}, fmt.Errorf("evaluate domain: %w", err)
	}
	liveRev := lang.Revision()
	res := EvaluateResult{
		Source:          uc.knowledge.Recording().Path(),
		Revision:        liveRev,
		RequiredChanges: []string{},
	}
	if intent == "presentation" || intent == "technical" {
		res.Status = evalStatusNoDomainChange
		res.NextAction = fmt.Sprintf("No domain model change required for %s work.", intent)
		return res, nil
	}
	if exp := strings.TrimSpace(req.ExpectedRevision); exp != "" && exp != liveRev {
		res.Status = evalStatusStaleRevision
		res.Errors = []string{fmt.Sprintf("stale revision: expected %s, live recording is %s", exp, liveRev)}
		res.NextAction = "Reload the live model with domain_discover and re-evaluate against the current revision."
		return res, nil
	}
	if len(req.Items) == 0 && req.Project == nil {
		return EvaluateResult{}, fmt.Errorf("evaluate domain: supply at least one item or project")
	}
	items := normalizeEvaluateItems(req.Items)
	clsBatch := ClassificationBatch{
		Links:    slices.Clone(req.Links),
		Rank:     true,
		Compact:  false,
		Audience: req.Audience,
	}
	needsFocus := false
	focusItems := make([]EvaluatedItem, len(items))
	allTerms := make([]string, 0, len(items))
	var validator evidenceValidator
	if hasAnyEvaluateEvidence(items) || len(req.Links) > 0 {
		schema, err := uc.classifier.Schema()
		if err != nil {
			return EvaluateResult{}, fmt.Errorf("evaluate domain schema: %w", err)
		}
		validator = newEvidenceValidator(schema)
		if err := validator.validateTopLevelLinks(req.Links); err != nil {
			return EvaluateResult{}, err
		}
	}
	for i, it := range items {
		if it.Claim == string(vocab.ConceptQuestion) && len(it.Evidence) > 0 {
			return EvaluateResult{}, fmt.Errorf("item %q (question): questions do not accept evidence blocks", it.ID)
		}
		facts, links, err := validator.compileBlocks(it.ID, it.Evidence)
		if err != nil {
			return EvaluateResult{}, err
		}
		clsBatch.Links = append(clsBatch.Links, links...)
		allTerms = append(allTerms, it.Name)
		matches := exactOrAliasMatches(lang, it.Context, it.Name)
		focusItems[i] = EvaluatedItem{
			ID:              it.ID,
			Name:            it.Name,
			Context:         it.Context,
			Claim:           it.Claim,
			ExistingMatches: matches,
		}
		if it.Claim == string(vocab.ConceptQuestion) {
			focusItems[i].Handoff = evalStatusRecordableQ
			continue
		}
		if it.Claim == "" && len(it.Check) == 0 {
			needsFocus = true
			focusItems[i].Handoff = evalStatusNeedsFocus
			continue
		}
		check, err := uc.expandCheck(it.Claim, it.Check)
		if err != nil {
			return EvaluateResult{}, fmt.Errorf("evaluate domain item %q: %w", it.ID, err)
		}
		clsBatch.Items = append(clsBatch.Items, CandidateInput{
			ID:      it.ID,
			Label:   it.Label,
			Context: it.Context,
			Check:   check,
			Facts:   facts,
		})
	}
	res.Homonyms = lang.Discover(vocab.DiscoveryQuery{Terms: allTerms, Level: 1}).Homonyms
	if needsFocus {
		res.Status = evalStatusNeedsFocus
		res.CanonicalClaims = slices.Clone(vocab.DDD().ClaimChooser)
		res.Items = focusItems
		res.NextAction = "Set a canonical claim on each unfocused item and re-run domain_evaluate."
		return res, nil
	}
	reports := map[string]ItemReport{}
	var repItems []ItemReport
	if len(clsBatch.Items) > 0 {
		rep, err := uc.classifier.Classify(clsBatch)
		if err != nil {
			return EvaluateResult{}, fmt.Errorf("evaluate domain classify: %w", err)
		}
		repItems = rep.Items
		for _, r := range rep.Items {
			reports[r.ID] = r
		}
	}
	resolvedItems := slices.Clone(items)
	settledIDs := map[string]bool{}
	for i, it := range items {
		if it.Claim == string(vocab.ConceptQuestion) {
			continue
		}
		rep := reports[it.ID]
		ei := &focusItems[i]
		ei.Verdicts = rep.Verdicts
		ei.Conflicts = rep.Conflicts
		ei.DerivedFacts = rep.DerivedFacts
		ei.Splits = rep.Splits
		ei.LinkWarnings = rep.LinkWarnings
		resolvedClaim, verdict, handoff := reconcileItemStatus(it, rep, ei.ExistingMatches)
		ei.ResolvedClaim = resolvedClaim
		ei.Verdict = verdict
		ei.Handoff = handoff
		if resolvedClaim != "" {
			resolvedItems[i].Claim = resolvedClaim
		}
		if canonical := vocab.CanonicalAliasName(ei.ExistingMatches, resolvedClaim, it.Context, it.Owner); canonical != "" {
			resolvedItems[i].Name = canonical
		}
		if handoff == evalStatusSupportedChange {
			res.RequiredChanges = append(res.RequiredChanges, it.ID)
		}
		if handoff == evalStatusSupportedChange || handoff == evalStatusAlreadySatisfied || handoff == evalStatusExcludedNonDomain {
			settledIDs[it.ID] = true
		}
	}
	if len(repItems) > 0 {
		unsettled := make([]ItemReport, 0, len(repItems))
		for _, r := range repItems {
			if !settledIDs[r.ID] {
				unsettled = append(unsettled, r)
			}
		}
		res.Questions = groupRankedQuestions(unsettled)
	}
	res.Items = focusItems
	res.Status = summarizeEvaluateStatus(focusItems, req.Project != nil)
	if canPreviewDefine(focusItems, req.Project != nil) {
		uc.attachImpactPreview(&res, lang, req.Project, resolvedItems, req.Links, liveRev)
	}
	res.NextAction = evaluateNextAction(res)
	return res, nil
}

func (uc EvaluateDomain) expandCheck(claim string, explicit []string) ([]string, error) {
	check := cleanUniqueStrings(explicit)
	if claim == "" {
		return check, nil
	}
	doc, err := uc.classifier.ConceptSchema([]string{claim})
	if err != nil {
		return nil, fmt.Errorf("expand concept schema: %w", err)
	}
	for _, k := range doc.Concepts {
		if !slices.Contains(check, k) {
			check = append(check, k)
		}
	}
	return check, nil
}

func (uc EvaluateDomain) attachImpactPreview(res *EvaluateResult, lang vocab.UbiquitousLanguage, project *EvaluateProject, items []EvaluateItem, links []CandidateLink, liveRev string) {
	included := make([]bool, len(items))
	activeIDs := map[string]bool{}
	hasRecordable := false
	for i, it := range items {
		st := res.Items[i].Handoff
		if st == evalStatusSupportedChange || st == evalStatusRecordableQ || st == evalStatusAlreadySatisfied {
			included[i] = true
			activeIDs[it.ID] = true
			hasRecordable = true
		}
	}
	if !hasRecordable && project == nil {
		return
	}
	for changed := true; changed; {
		changed = false
		for i, it := range items {
			if included[i] || res.Items[i].Handoff != evalStatusExcludedNonDomain {
				continue
			}
			if itemTouchesActiveLinks(it, items, included, links, activeIDs) {
				included[i] = true
				activeIDs[it.ID] = true
				changed = true
			}
		}
	}
	recordable := make([]EvaluateItem, 0, len(items))
	for i, it := range items {
		if !included[i] {
			continue
		}
		if res.Items[i].Handoff == evalStatusExcludedNonDomain {
			it.EvidenceOnly = true
		}
		recordable = append(recordable, it)
	}
	filteredLinks := make([]CandidateLink, 0, len(links))
	for _, l := range links {
		if activeIDs[l.From] && activeIDs[l.To] {
			filteredLinks = append(filteredLinks, l)
		}
	}
	defBatch, err := EvaluateItemsToDefineBatch(project, recordable, filteredLinks, liveRev, "")
	if err != nil {
		res.Errors = append(res.Errors, err.Error())
		res.Status = evalStatusNeedsDetails
		return
	}
	dry, err := uc.define.Execute(defBatch, false)
	if err != nil {
		res.Errors = append(res.Errors, err.Error())
		res.Status = evalStatusNeedsDetails
		return
	}
	var diff vocab.LanguageDiff
	if dry.Diff != nil {
		diff = *dry.Diff
	}
	impact := &ImpactPreview{
		Diff:         diff,
		AffectedRefs: collectAffectedRefs(lang, diff),
		Errors:       dry.Errors,
		Refusals:     dry.Refusals,
	}
	res.Impact = impact
	if len(dry.Refusals) > 0 || len(dry.Errors) > 0 {
		res.Status = evalStatusNeedsDetails
		return
	}
	if diff.Empty() {
		res.Status = evalStatusAlreadySatisfied
		res.RequiredChanges = []string{}
		for i := range res.Items {
			if res.Items[i].Handoff == evalStatusSupportedChange {
				res.Items[i].Handoff = evalStatusAlreadySatisfied
			}
		}
		return
	}
	res.Status = evalStatusReadyToDefine
	res.DefineRequest = &ReadyDefineRequest{
		ExpectedRevision: liveRev,
		Digest:           dry.Digest,
		Project:          project,
		Items:            recordable,
		Links:            filteredLinks,
	}
}

func itemTouchesActiveLinks(it EvaluateItem, items []EvaluateItem, included []bool, links []CandidateLink, activeIDs map[string]bool) bool {
	for _, blk := range it.Evidence {
		for _, l := range blk.Links {
			if activeIDs[strings.TrimSpace(l.To)] {
				return true
			}
		}
	}
	for i, other := range items {
		if !included[i] {
			continue
		}
		for _, blk := range other.Evidence {
			for _, l := range blk.Links {
				if strings.TrimSpace(l.To) == it.ID {
					return true
				}
			}
		}
	}
	for _, l := range links {
		if (l.From == it.ID && activeIDs[l.To]) || (l.To == it.ID && activeIDs[l.From]) {
			return true
		}
	}
	return false
}

// EvaluateItemsToDefineBatch converts unified EvaluateItem entries into a DefineBatch for DefineClassifiedDomain.
func EvaluateItemsToDefineBatch(project *EvaluateProject, items []EvaluateItem, links []CandidateLink, expectedRev, digest string) (DefineBatch, error) {
	batch := DefineBatch{
		ExpectedRevision: strings.TrimSpace(expectedRev),
		Digest:           strings.TrimSpace(digest),
		Links:            slices.Clone(links),
	}
	if project != nil {
		setName, setDesc := strings.TrimSpace(project.Name) != "", strings.TrimSpace(project.Description) != ""
		if !setName && !setDesc {
			return DefineBatch{}, fmt.Errorf("define input: project requires name or description")
		}
		batch.Project = &DefineProjectRequest{SetName: setName, Name: project.Name, SetDescription: setDesc, Description: project.Description}
	}
	for _, raw := range items {
		it := normalizeEvaluateItem(raw)
		if it.Repository != "" && strings.TrimSpace(it.Repository) == "" {
			return DefineBatch{}, fmt.Errorf("define input: item %q has whitespace-only repository", it.ID)
		}
		if it.Factory != "" && strings.TrimSpace(it.Factory) == "" {
			return DefineBatch{}, fmt.Errorf("define input: item %q has whitespace-only factory", it.ID)
		}
		if _, err := vocab.ParseRelationKind(it.Claim); err == nil {
			from, to := strings.TrimSpace(it.From), strings.TrimSpace(it.To)
			if from == "" || to == "" {
				return DefineBatch{}, fmt.Errorf("define input: relation item %q requires non-empty from and to", it.ID)
			}
			batch.Relations = append(batch.Relations, DefineRelationInput{
				DefineRelationRequest: DefineRelationRequest{
					From:           from,
					To:             to,
					SetKind:        true,
					Kind:           it.Claim,
					SetDescription: strings.TrimSpace(it.Definition) != "",
					Description:    it.Definition,
				},
				Evidence: it.Evidence,
			})
			continue
		}
		batch.Items = append(batch.Items, DefineEntryInput{
			ID:           it.ID,
			Evidence:     it.Evidence,
			EvidenceOnly: it.EvidenceOnly,
			Req: DefineDomainRequest{
				Concept: it.Claim,
				Context: it.Context,
				Owner:   it.Owner,
				Name:    it.Name,
				Change: vocab.Change{
					SetDefinition: it.Definition != "", Definition: it.Definition,
					SetStatement: it.Statement != "", Statement: it.Statement,
					SetOn: it.On != "", On: it.On,
					SetVerifiedBy: len(it.VerifiedBy) > 0, VerifiedBy: it.VerifiedBy,
					SetText: it.Text != "", Text: it.Text,
					SetIdentity: it.Identity != "", Identity: it.Identity,
					SetAliases: len(it.Aliases) > 0, Aliases: it.Aliases,
					SetRepository: it.Repository != "", Repository: strings.TrimSpace(it.Repository),
					SetFactory: it.Factory != "", Factory: strings.TrimSpace(it.Factory),
					SetRaisedBy: it.RaisedBy != "", RaisedBy: it.RaisedBy,
				},
			},
		})
	}
	return batch, nil
}

func hasAnyEvaluateEvidence(items []EvaluateItem) bool {
	for _, it := range items {
		if len(it.Evidence) > 0 {
			return true
		}
	}
	return false
}

type evidenceValidator struct {
	predByKey   map[string]SchemaPredicate
	knownLinks  map[string]bool
	linkTargets map[string][]string
}

func newEvidenceValidator(schema SchemaDocument) evidenceValidator {
	preds := make(map[string]SchemaPredicate, len(schema.Predicates))
	for _, sp := range schema.Predicates {
		preds[sp.Key] = sp
	}
	known := make(map[string]bool, len(schema.LinkKinds)+len(schema.LinkTargets))
	for k := range schema.LinkKinds {
		known[k] = true
	}
	for k := range schema.LinkTargets {
		known[k] = true
	}
	return evidenceValidator{predByKey: preds, knownLinks: known, linkTargets: schema.LinkTargets}
}

func (v evidenceValidator) validateTopLevelLinks(links []CandidateLink) error {
	for idx, l := range links {
		from, lk, to := strings.TrimSpace(l.From), strings.TrimSpace(l.Kind), strings.TrimSpace(l.To)
		if from == "" || lk == "" || to == "" {
			return fmt.Errorf("links[%d]: requires non-empty from, kind, and to", idx)
		}
		if !v.knownLinks[lk] {
			return fmt.Errorf("links[%d]: unknown link kind %q", idx, lk)
		}
		if targets := v.linkTargets[lk]; len(targets) > 0 {
			return fmt.Errorf("links[%d] (%s -> %s): %w: top-level transfer link %q derives %s and must be placed inside a sourced evidence block", idx, from, to, vocab.ErrEvidenceSourceIncompatible, lk, strings.Join(targets, ", "))
		}
	}
	return nil
}

func (v evidenceValidator) compileBlocks(itemID string, blocks []EvidenceBlock) ([]Evidence, []CandidateLink, error) {
	if len(blocks) == 0 {
		return nil, nil, nil
	}
	var facts []Evidence
	var links []CandidateLink
	for idx, b := range blocks {
		srcKind, err := vocab.ParseEvidenceSource(b.SourceKind)
		if err != nil {
			return nil, nil, fmt.Errorf("item %q evidence[%d]: %w", itemID, idx, err)
		}
		src := strings.TrimSpace(b.Source)
		quote := strings.TrimSpace(b.Quote)
		if src == "" || quote == "" {
			return nil, nil, fmt.Errorf("item %q evidence[%d]: source and quote are required", itemID, idx)
		}
		if len(b.Yes) == 0 && len(b.No) == 0 && len(b.Links) == 0 {
			return nil, nil, fmt.Errorf("item %q evidence[%d]: supply at least one yes, no, or link", itemID, idx)
		}
		tag := fmt.Sprintf("[%s] %s: %s", srcKind, src, quote)
		yesSet := map[string]bool{}
		for _, rawP := range b.Yes {
			p := strings.TrimSpace(rawP)
			if p == "" {
				return nil, nil, fmt.Errorf("item %q evidence[%d]: empty predicate in yes", itemID, idx)
			}
			if err := v.checkPredicate(itemID, idx, srcKind, p, "yes"); err != nil {
				return nil, nil, err
			}
			yesSet[p] = true
			facts = append(facts, Evidence{Predicate: p, Value: true, Source: tag})
		}
		for _, rawP := range b.No {
			p := strings.TrimSpace(rawP)
			if p == "" {
				return nil, nil, fmt.Errorf("item %q evidence[%d]: empty predicate in no", itemID, idx)
			}
			if yesSet[p] {
				return nil, nil, fmt.Errorf("item %q evidence[%d]: contradictory polarity for predicate %q within one evidence block", itemID, idx, p)
			}
			if err := v.checkPredicate(itemID, idx, srcKind, p, "no"); err != nil {
				return nil, nil, err
			}
			facts = append(facts, Evidence{Predicate: p, Value: false, Source: tag})
		}
		for _, l := range b.Links {
			lk, to := strings.TrimSpace(l.Kind), strings.TrimSpace(l.To)
			if lk == "" || to == "" {
				return nil, nil, fmt.Errorf("item %q evidence[%d]: link requires non-empty kind and to", itemID, idx)
			}
			if !v.knownLinks[lk] {
				return nil, nil, fmt.Errorf("item %q evidence[%d]: unknown link kind %q", itemID, idx, lk)
			}
			for _, targetPred := range v.linkTargets[lk] {
				if err := v.checkPredicate(itemID, idx, srcKind, targetPred, "link:"+lk); err != nil {
					return nil, nil, err
				}
			}
			links = append(links, CandidateLink{From: itemID, Kind: lk, To: to})
		}
	}
	return facts, links, nil
}

func (v evidenceValidator) checkPredicate(itemID string, idx int, srcKind vocab.EvidenceSource, pred, polarity string) error {
	meta, ok := v.predByKey[pred]
	if !ok {
		return fmt.Errorf("item %q evidence[%d]: unknown predicate %q", itemID, idx, pred)
	}
	if err := srcKind.AllowsPredicate(meta.Participant, meta.Space); err != nil {
		return fmt.Errorf("item %q evidence[%d] predicate %q (%s): %w", itemID, idx, pred, polarity, err)
	}
	return nil
}

func normalizeEvaluateItems(items []EvaluateItem) []EvaluateItem {
	out := make([]EvaluateItem, len(items))
	for i, it := range items {
		out[i] = normalizeEvaluateItem(it)
	}
	return out
}

func normalizeEvaluateItem(it EvaluateItem) EvaluateItem {
	it.ID = strings.TrimSpace(it.ID)
	it.Label = strings.TrimSpace(it.Label)
	it.Context = strings.TrimSpace(it.Context)
	it.Owner = strings.TrimSpace(it.Owner)
	it.Name = strings.TrimSpace(it.Name)
	it.Claim = vocab.DDD().ResolveConceptAlias(it.Claim)
	if it.Name == "" {
		if idx := strings.LastIndex(it.ID, "/"); idx >= 0 && idx+1 < len(it.ID) {
			it.Name = it.ID[idx+1:]
		} else {
			it.Name = it.ID
		}
	}
	if it.ID == "" {
		if it.Context != "" {
			it.ID = it.Context + "/" + it.Name
		} else {
			it.ID = it.Name
		}
	}
	return it
}

func exactOrAliasMatches(lang vocab.UbiquitousLanguage, ctx, name string) []vocab.DiscoveryMatch {
	if name == "" {
		return nil
	}
	disc := lang.Discover(vocab.DiscoveryQuery{Terms: []string{name}, Context: ctx, Level: 2})
	var out []vocab.DiscoveryMatch
	for _, m := range disc.Matches {
		if m.MatchKind == matchKindExact || m.MatchKind == "alias" {
			out = append(out, m)
		}
	}
	return out
}

func reconcileItemStatus(it EvaluateItem, rep ItemReport, matches []vocab.DiscoveryMatch) (string, vocab.VerdictStatus, string) {
	resolved := it.Claim
	if resolved == conceptContextRelation {
		for _, v := range rep.Verdicts {
			if v.Status == vocab.VerdictSupported {
				if _, err := vocab.ParseRelationKind(v.Concept); err == nil {
					resolved = v.Concept
					break
				}
			}
		}
	}
	v, ok := rep.Verdict(resolved)
	if !ok && len(rep.Verdicts) == 1 {
		v, ok = rep.Verdicts[0], true
		resolved = v.Concept
	}
	if len(rep.Conflicts) > 0 || (ok && v.Status == vocab.VerdictConflict) {
		return resolved, vocab.VerdictConflict, evalHandoffNeedsResolution
	}
	if !ok {
		return resolved, vocab.VerdictOpen, evalHandoffNeedsResolution
	}
	switch v.Status {
	case vocab.VerdictSupported:
		if cls, err := vocab.NewClassification(resolved, v.Status); err == nil && cls.RequiresSpecialization() {
			return resolved, v.Status, evalHandoffNeedsResolution
		}
		if ArclintKind(resolved) == arclintKindNotRecorded {
			return resolved, v.Status, evalStatusExcludedNonDomain
		}
		scoped := vocab.ScopeMatches(matches, resolved, it.Context, it.Owner)
		if hasClassificationDisagreement(resolved, scoped) {
			return resolved, v.Status, evalStatusDisagreement
		}
		if matchesExistingNoMutation(it, resolved, scoped) {
			return resolved, v.Status, evalStatusAlreadySatisfied
		}
		return resolved, v.Status, evalStatusSupportedChange
	case vocab.VerdictDeferred, vocab.VerdictContradicted, vocab.VerdictOpen, vocab.VerdictPlausible, vocab.VerdictConflict:
		return resolved, v.Status, evalHandoffNeedsResolution
	default:
		return resolved, v.Status, evalHandoffNeedsResolution
	}
}

func hasClassificationDisagreement(resolved string, matches []vocab.DiscoveryMatch) bool {
	for _, m := range matches {
		if m.Concept == resolved {
			return false
		}
		if resolved == string(vocab.ConceptAggregateRoot) && m.Concept == string(vocab.ConceptAggregate) {
			return false
		}
	}
	return len(matches) > 0
}

func matchesExistingNoMutation(it EvaluateItem, resolved string, matches []vocab.DiscoveryMatch) bool {
	for _, m := range matches {
		if m.Concept != resolved {
			continue
		}
		hasEdit := (it.Definition != "" && it.Definition != m.Definition) ||
			(it.Statement != "" && it.Statement != m.Statement) ||
			(it.On != "" && it.On != m.On) ||
			(it.Identity != "" && it.Identity != m.Identity) ||
			(it.Repository != "" && strings.TrimSpace(it.Repository) != m.Repository) ||
			(it.Factory != "" && strings.TrimSpace(it.Factory) != m.Factory) ||
			(it.RaisedBy != "" && it.RaisedBy != m.RaisedBy) ||
			len(it.Aliases) > 0 || len(it.VerifiedBy) > 0
		return !hasEdit
	}
	return false
}

func groupRankedQuestions(items []ItemReport) []GroupedQuestion {
	maxRank := 0
	for _, it := range items {
		if len(it.NextQuestions) > maxRank {
			maxRank = len(it.NextQuestions)
		}
	}
	var out []GroupedQuestion
	idxByKey := map[[4]string]int{}
	for r := range maxRank {
		for _, it := range items {
			if r >= len(it.NextQuestions) {
				continue
			}
			q := it.NextQuestions[r]
			key := [4]string{q.Key, q.Participant, q.Space, q.Prompt}
			idx, exists := idxByKey[key]
			if !exists {
				idx = len(out)
				idxByKey[key] = idx
				out = append(out, GroupedQuestion{
					Key:         q.Key,
					Participant: q.Participant,
					Space:       q.Space,
					Prompt:      q.Prompt,
				})
			}
			out[idx].Targets = append(out[idx].Targets, QuestionTarget{
				ID:    it.ID,
				Rank:  r + 1,
				Score: q.Score,
			})
		}
	}
	return out
}

func summarizeEvaluateStatus(items []EvaluatedItem, hasProject bool) string {
	hasChange, hasDisagree, hasConflict, hasUnresolved, hasDeferred, hasContra := hasProject, false, false, false, false, false
	for _, it := range items {
		switch it.Handoff {
		case evalStatusDisagreement:
			hasDisagree = true
		case evalStatusSupportedChange, evalStatusRecordableQ:
			hasChange = true
		case evalHandoffNeedsResolution:
			switch it.Verdict {
			case vocab.VerdictConflict:
				hasConflict = true
			case vocab.VerdictDeferred:
				hasDeferred = true
			case vocab.VerdictContradicted:
				hasContra = true
			default:
				hasUnresolved = true
			}
		}
	}
	switch {
	case hasConflict:
		return evalStatusConflict
	case hasDisagree:
		return evalStatusDisagreement
	case hasUnresolved:
		return evalStatusUnresolved
	case hasDeferred:
		return evalStatusDeferred
	case hasContra:
		return evalStatusContradicted
	case hasChange:
		return evalStatusSupportedChange
	default:
		return evalStatusAlreadySatisfied
	}
}

func canPreviewDefine(items []EvaluatedItem, hasProject bool) bool {
	hasAny := hasProject
	for _, it := range items {
		switch it.Handoff {
		case evalStatusSupportedChange, evalStatusRecordableQ:
			hasAny = true
		case evalStatusAlreadySatisfied, evalStatusExcludedNonDomain:
		default:
			return false
		}
	}
	return hasAny
}

func collectAffectedRefs(lang vocab.UbiquitousLanguage, diff vocab.LanguageDiff) []string {
	var refs []string
	paths := append(slices.Clone(diff.Updated), diff.Removed...)
	for _, p := range paths {
		_, rest, ok := strings.Cut(p, ":")
		if !ok {
			continue
		}
		parts := strings.Split(rest, "/")
		term := parts[len(parts)-1]
		ctx := ""
		if len(parts) >= 2 {
			ctx = parts[0]
		}
		disc := lang.Discover(vocab.DiscoveryQuery{Terms: []string{term}, Context: ctx, Level: 3})
		for _, m := range disc.Matches {
			if m.MatchKind != matchKindExact {
				continue
			}
			for _, ref := range m.RelatedRefs {
				if !slices.Contains(refs, ref) {
					refs = append(refs, ref)
				}
			}
		}
	}
	slices.Sort(refs)
	return refs
}

func evaluateNextAction(res EvaluateResult) string {
	switch res.Status {
	case evalStatusReadyToDefine:
		return "Call domain_define with the returned define_request (expected_revision, digest, and items) to commit atomically."
	case evalStatusNeedsDetails:
		return "Supply the missing required recording fields reported under impact.errors and re-run domain_evaluate."
	case evalStatusConflict:
		return "Resolve the surfaced conflicting evidence quotes with the stakeholder before re-evaluating."
	case evalStatusDisagreement:
		return "An existing entry is recorded under a different concept; explicitly remove or re-scope it before recording."
	case evalStatusAlreadySatisfied:
		return "No domain recording change is required; existing entries already match."
	case evalStatusDeferred:
		return "Business requirements are proven; route remaining design decisions to a developer or record an open question."
	default:
		return "Ask the top grouped question(s) for the appropriate participant and re-run domain_evaluate with the sourced answer."
	}
}
