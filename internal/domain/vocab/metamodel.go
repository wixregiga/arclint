package vocab

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

//go:generate go run ../../../tools/genmetamodel -out metamodel_gen.go -pkg vocab

type MetaModel struct {
	Name              string
	Title             string
	Description       string
	Participants      []string
	Spaces            []string
	CriterionRoles    []string
	CanonicalConcepts []CanonicalConcept
	Predicates        []CanonicalPredicate
	Criteria          []CanonicalCriterion
	ConceptAliases    []ConceptAlias
	ClaimChooser      []string
	DefineOrder       []string
	Works             []Work
	Blocks            []BuildingBlock
	Declined          []DeclinedRule
}

type CanonicalConcept struct {
	Key           string
	Title         string
	Group         string
	Phase         string
	Summary       string
	RecordingKind string
}

type CanonicalPredicate struct {
	Key         string
	Prompt      string
	Participant string
	Space       string
	Cost        int
}

type CanonicalCriterion struct {
	Concept   string
	Predicate string
	Role      string
	Expected  string
}

type ConceptAlias struct {
	Alias     string
	Canonical string
}

type Work struct {
	Key          string
	Title        string
	Authors      []string
	Year         int
	Date         string
	License      string
	Tier         Tier
	Verification Verification
}

type Verification string

const (
	VerifiedText    Verification = "text"
	VerifiedFetched Verification = "fetched"
	VerifiedCarried Verification = "carried"
)

type Tier int

const (
	TierCanonical    Tier = 1
	TierPublished    Tier = 2
	TierPractitioner Tier = 3
)

func Tiers() []Tier {
	return []Tier{TierCanonical, TierPublished, TierPractitioner}
}

func (t Tier) Label() string {
	return "Tier " + strconv.Itoa(int(t))
}

func (t Tier) Meaning() string {
	switch t {
	case TierCanonical:
		return "the canonical works: Evans 2015, Vernon 2013 and his papers, Evans and Fowler 1997, Jacobson 2023"
	case TierPublished:
		return "published books and Fowler's bliki"
	case TierPractitioner:
		return "practitioner blogs, which may only illustrate"
	default:
		return ""
	}
}

const DecisionLabel = "Owner decision"

type Citation struct {
	Work         string
	Chapter      int
	Page         string
	Section      string
	Note         string
	Illustrative bool
}

type Reference struct {
	Work         Work
	Chapter      int
	Page         string
	Section      string
	Note         string
	Illustrative bool
}

func (r Reference) Verified() bool {
	return r.Work.Verification != VerifiedCarried
}

func (r Reference) Standing() string {
	parts := []string{"tier " + strconv.Itoa(int(r.Work.Tier))}
	if r.Illustrative {
		parts = append(parts, "illustrative")
	}
	switch {
	case r.Verified():
		parts = append(parts, "read")
	case r.Page != "":
		parts = append(parts, "unverified page")
	default:
		parts = append(parts, "unverified")
	}
	return strings.Join(parts, ", ")
}

func (r Reference) String() string {
	return r.Work.byline() + r.narrowing() + " (" + r.Standing() + ")"
}

func (r Reference) Inline() string {
	return r.String()
}

func (r Reference) Keyed() string {
	return r.Work.Key + r.narrowing() + " (" + r.Standing() + ")"
}

func (r Reference) narrowing() string {
	var b strings.Builder
	if r.Chapter != 0 {
		b.WriteString(", ch. " + strconv.Itoa(r.Chapter))
	}
	if r.Page != "" {
		b.WriteString(", p. " + r.Page)
	}
	if r.Section != "" {
		b.WriteString(", " + r.Section)
	}
	if r.Note != "" {
		b.WriteString(", " + r.Note)
	}
	return b.String()
}

func (w Work) String() string {
	return w.byline()
}

func (w Work) byline() string {
	var b strings.Builder
	if len(w.Authors) > 0 {
		b.WriteString(strings.Join(w.Authors, " and "))
		b.WriteString(", ")
	}
	b.WriteString(w.Title)
	switch {
	case w.Date != "":
		b.WriteString(" (" + w.Date + ")")
	case w.Year != 0:
		b.WriteString(" (" + strconv.Itoa(w.Year) + ")")
	}
	return b.String()
}

func (m MetaModel) Resolve(c Citation) (Reference, bool) {
	w, ok := m.Work(c.Work)
	if !ok {
		return Reference{}, false
	}
	return Reference{Work: w, Chapter: c.Chapter, Page: c.Page, Section: c.Section, Note: c.Note, Illustrative: c.Illustrative}, true
}

func (m MetaModel) Inline(cs []Citation) string {
	refs := m.References(cs)
	var spelled []string
	for i := 0; i < len(refs); {
		r := refs[i]
		var b strings.Builder
		b.WriteString(r.Work.byline())
		j := i
		for ; j < len(refs) && refs[j].Work.Key == r.Work.Key && refs[j].Illustrative == r.Illustrative; j++ {
			b.WriteString(refs[j].narrowing())
		}
		b.WriteString(" (" + r.Standing() + ")")
		spelled = append(spelled, b.String())
		i = j
	}
	return strings.Join(spelled, "; ")
}

func (m MetaModel) References(cs []Citation) []Reference {
	refs := make([]Reference, 0, len(cs))
	for _, c := range cs {
		if r, ok := m.Resolve(c); ok {
			refs = append(refs, r)
		}
	}
	return refs
}

type DeclinedRule struct {
	ID        string
	Statement string
	Reason    string
	Sources   []Citation
	Decision  string
}

const DecisionIssues = "https://github.com/wixregiga/arclint/issues/"

func (d DeclinedRule) Term() string {
	term, _, _ := strings.Cut(d.ID, "/")
	return term
}

type Meaning struct {
	Text        string
	Sources     []Citation
	Conventions []string
}

func (d Meaning) Labelled() string {
	return labelConventions(d.Text, d.Conventions)
}

func ConventionNote(conventions []string) string {
	if len(conventions) == 0 {
		return ""
	}
	quoted := make([]string, len(conventions))
	for i, c := range conventions {
		quoted[i] = strconv.Quote(c)
	}
	return "ArcLint's own convention, which no cited source states: " + strings.Join(quoted, "; ") + "."
}

func labelConventions(text string, conventions []string) string {
	note := ConventionNote(conventions)
	if note == "" {
		return text
	}
	return text + " " + note
}

type BuildingBlock struct {
	Term       string
	Title      string
	Phase      string
	Definition Meaning
	Records    Recording
	Invariants []BlockInvariant
}

type Recording struct {
	Section    Section
	Note       string
	Properties []Property
	Kinds      []KindDefinition
}

type Section string

const (
	SectionTop            Section = "top"
	SectionNone           Section = "none"
	SectionContexts       Section = "contexts"
	SectionRelations      Section = "relations"
	SectionEntities       Section = "entities"
	SectionValueObjects   Section = "value_objects"
	SectionInvariants     Section = "invariants"
	SectionAssertions     Section = "assertions"
	SectionSpecifications Section = "specifications"
	SectionAggregates     Section = "aggregates"
	SectionEvents         Section = "events"
	SectionServices       Section = "services"
	SectionUseCases       Section = "use_cases"
	SectionQuestions      Section = "questions"
)

func Sections() []Section {
	return []Section{
		SectionTop, SectionNone, SectionContexts, SectionRelations,
		SectionEntities, SectionValueObjects, SectionInvariants,
		SectionAssertions, SectionSpecifications, SectionAggregates,
		SectionEvents, SectionServices, SectionUseCases, SectionQuestions,
	}
}

type Property struct {
	Name       string
	Required   bool
	Definition string
	Sources    []Citation
}

type KindDefinition struct {
	Name       string
	Definition string
	Sources    []Citation
}

type BlockInvariant struct {
	ID          string
	Statement   string
	Sources     []Citation
	Conventions []string
	Enforcement Enforcement
}

func (i BlockInvariant) LabelledStatement() string {
	return labelConventions(i.Statement, i.Conventions)
}

type Enforcement struct {
	By          Evaluator
	Facts       []string
	Languages   Languages
	Severity    string
	Limitations []string
}

const (
	severityError   = "error"
	severityWarning = "warning"
)

type Evaluator string

const (
	EvaluatorLoader Evaluator = "loader"
	EvaluatorDomain Evaluator = "domain"
)

func Evaluators() []Evaluator {
	return []Evaluator{EvaluatorLoader, EvaluatorDomain}
}

type EnforcementLevel string

const (
	LevelRecording EnforcementLevel = "recording"
	LevelCheck     EnforcementLevel = "check"
)

type Languages struct {
	All   bool
	Names []string
}

func (i BlockInvariant) Level() EnforcementLevel {
	if i.Enforcement.By == EvaluatorLoader {
		return LevelRecording
	}
	return LevelCheck
}

func (i BlockInvariant) Term() string {
	term, _, _ := strings.Cut(i.ID, "/")
	return term
}

func (m MetaModel) Block(term string) (BuildingBlock, bool) {
	for _, b := range m.Blocks {
		if b.Term == term {
			return b, true
		}
	}
	return BuildingBlock{}, false
}

func (m MetaModel) Invariant(id string) (BlockInvariant, bool) {
	for _, b := range m.Blocks {
		for _, inv := range b.Invariants {
			if inv.ID == id {
				return inv, true
			}
		}
	}
	return BlockInvariant{}, false
}

func (m MetaModel) Invariants() []BlockInvariant {
	var all []BlockInvariant
	for _, b := range m.Blocks {
		all = append(all, b.Invariants...)
	}
	return all
}

func (m MetaModel) Work(key string) (Work, bool) {
	for _, w := range m.Works {
		if w.Key == key {
			return w, true
		}
	}
	return Work{}, false
}

func (m MetaModel) HasParticipant(participant string) bool {
	return slices.Contains(m.Participants, participant)
}

func (m MetaModel) HasSpace(space string) bool {
	return slices.Contains(m.Spaces, space)
}

func (m MetaModel) HasCriterionRole(role string) bool {
	return slices.Contains(m.CriterionRoles, role)
}

func (m MetaModel) ResolveConceptAlias(raw string) string {
	k := strings.ToLower(strings.TrimSpace(raw))
	for _, a := range m.ConceptAliases {
		if a.Alias == k {
			return a.Canonical
		}
	}
	return k
}

func (m MetaModel) CanonicalConcept(key string) (CanonicalConcept, bool) {
	for _, c := range m.CanonicalConcepts {
		if c.Key == key {
			return c, true
		}
	}
	return CanonicalConcept{}, false
}

const RecordingKindNotRecorded = "not_recorded"

func (m MetaModel) RecordingKind(conceptKey string) string {
	if c, ok := m.CanonicalConcept(strings.TrimSpace(conceptKey)); ok && c.RecordingKind != "" {
		return c.RecordingKind
	}
	return RecordingKindNotRecorded
}

func (m MetaModel) Predicate(key string) (CanonicalPredicate, bool) {
	for _, p := range m.Predicates {
		if p.Key == key {
			return p, true
		}
	}
	return CanonicalPredicate{}, false
}

func DDD() MetaModel {
	return ddd()
}

var dddSnapshot = ddd()

const (
	strategicPhase  = "strategic"
	tacticalPhase   = "tactical"
	structuralPhase = "structural"
)

var (
	rulePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	issueNumber = regexp.MustCompile(`^[1-9][0-9]*$`)
)

func (m MetaModel) Validate() error {
	v := &metaModelValidation{model: m, invariants: map[string]BlockInvariant{}}
	v.blocks()
	v.declined()
	v.canonicalSurface()
	return errors.Join(v.failures...)
}

func (m MetaModel) ValidateDistillationRules(rules []DistillationRule) error {
	v := &metaModelValidation{model: m}
	seen := map[string]bool{}
	for _, r := range rules {
		subject := "distillation rule " + r.ID
		switch {
		case !rulePattern.MatchString(r.ID):
			v.failf("distillation rules: id %q is not lowercase kebab case", r.ID)
		case seen[r.ID]:
			v.failf("distillation rules: id %q recorded twice", r.ID)
		}
		seen[r.ID] = true
		v.citations(subject, r.Sources)
		if len(r.Sources) > 0 {
			v.grounded(subject, r.Sources, TierPublished)
		}
		v.conventions(subject, r.Rule, r.Conventions)
	}
	return errors.Join(v.failures...)
}

func (m MetaModel) ValidateSourcedStatements(statements []SourcedStatement) error {
	v := &metaModelValidation{model: m}
	for i, s := range statements {
		subject := fmt.Sprintf("sourced statement %d", i+1)
		if strings.TrimSpace(s.Text) == "" {
			v.failf("%s: text must be non-empty", subject)
		}
		if len(s.Sources) == 0 {
			v.failf("%s: must cite at least one work", subject)
			continue
		}
		v.citations(subject, s.Sources)
		v.grounded(subject, s.Sources, TierPublished)
	}
	return errors.Join(v.failures...)
}

type metaModelValidation struct {
	model      MetaModel
	failures   []error
	invariants map[string]BlockInvariant
}

func (v *metaModelValidation) failf(format string, args ...any) {
	v.failures = append(v.failures, fmt.Errorf(format, args...))
}

func (v *metaModelValidation) citations(subject string, cs []Citation) {
	for _, c := range cs {
		w, ok := v.model.Work(c.Work)
		if !ok {
			v.failf("%s: cites work %q, which the bibliography does not list", subject, c.Work)
		}
		if ok && w.Tier == TierPractitioner && !c.Illustrative {
			v.failf("%s: cites tier 3 work %q without marking the citation illustrative; a practitioner's blog only illustrates", subject, c.Work)
		}
	}
}

func (v *metaModelValidation) grounded(what string, cs []Citation, most Tier) {
	for _, c := range cs {
		if c.Illustrative {
			continue
		}
		if w, ok := v.model.Work(c.Work); ok && slices.Contains(Tiers(), w.Tier) && w.Tier <= most {
			return
		}
	}
	if most == TierCanonical {
		v.failf("%s must cite at least one tier 1 work that grounds it, not only illustrates it", what)
		return
	}
	v.failf("%s must cite at least one tier 1 or tier 2 work that grounds it, not only illustrates it", what)
}

func (v *metaModelValidation) conventions(subject, text string, conventions []string) {
	seen := map[string]bool{}
	for _, c := range conventions {
		switch {
		case strings.TrimSpace(c) == "":
			v.failf("%s: a convention label must quote the words that are arclint's convention", subject)
		case !strings.Contains(text, c):
			v.failf("%s: convention label %q does not quote the entry's text", subject, c)
		case seen[c]:
			v.failf("%s: convention label %q recorded twice", subject, c)
		}
		seen[c] = true
	}
}

func (v *metaModelValidation) blocks() {
	for _, b := range v.model.Blocks {
		subject := "building_blocks " + b.Term
		cited := b.Phase != structuralPhase
		if cited && len(b.Definition.Sources) == 0 {
			v.failf("%s: definition must cite at least one work", subject)
		}
		if !cited && len(b.Definition.Sources) > 0 {
			v.failf("%s: a structural term cites nothing, because arclint is its source", subject)
		}
		v.citations(subject, b.Definition.Sources)
		if cited {
			v.grounded(subject+": definition", b.Definition.Sources, TierPublished)
		}
		v.conventions(subject+" definition", b.Definition.Text, b.Definition.Conventions)
		for _, p := range b.Records.Properties {
			v.citations(subject+" property "+p.Name, p.Sources)
			if len(p.Sources) > 0 {
				v.grounded(subject+" property "+p.Name+": definition", p.Sources, TierPublished)
			}
		}
		for _, k := range b.Records.Kinds {
			v.citations(subject+" kind "+k.Name, k.Sources)
			v.grounded(subject+" kind "+k.Name+": definition", k.Sources, TierPublished)
		}
		for _, inv := range b.Invariants {
			isub := "invariant " + inv.ID
			v.invariants[inv.ID] = inv
			v.citations(isub, inv.Sources)
			v.grounded(isub+": an invariant is a rule, and it", inv.Sources, TierCanonical)
			v.conventions(isub, inv.Statement, inv.Conventions)
		}
	}
}

func (v *metaModelValidation) declined() {
	for _, d := range v.model.Declined {
		subject := "declined " + d.ID
		switch {
		case len(d.Sources) > 0 && d.Decision != "":
			v.failf("%s: the basis is literature or an owner decision, not both", subject)
		case len(d.Sources) > 0:
			v.citations(subject, d.Sources)
			if !slices.ContainsFunc(d.Sources, func(c Citation) bool {
				w, ok := v.model.Work(c.Work)
				return ok && !c.Illustrative && strings.TrimSpace(c.Page) != "" && (w.Tier == TierCanonical || w.Tier == TierPublished)
			}) {
				v.failf("%s: literature must name a page in at least one citation of a tier 1 or tier 2 work; a tier 3 work may only illustrate", subject)
			}
		case d.Decision != "":
			number, ok := strings.CutPrefix(d.Decision, DecisionIssues)
			if !ok || !issueNumber.MatchString(number) {
				v.failf("%s: decision %q is not a link to an arclint issue, %s<number>", subject, d.Decision, DecisionIssues)
			}
		default:
			v.failf("%s: a basis is required, literature with a page or an owner decision with its issue link", subject)
		}
	}
}

func (v *metaModelValidation) canonicalSurface() {
	concepts := map[string]bool{}
	for _, c := range v.model.CanonicalConcepts {
		concepts[c.Key] = true
	}
	for _, cr := range v.model.Criteria {
		if !v.model.HasCriterionRole(cr.Role) {
			v.failf("criteria %s/%s: role %q is not in published criterion roles", cr.Concept, cr.Predicate, cr.Role)
		}
		if len(concepts) > 0 && !concepts[cr.Concept] {
			v.failf("criteria %s/%s: unknown canonical concept %q", cr.Concept, cr.Predicate, cr.Concept)
		}
	}
}
