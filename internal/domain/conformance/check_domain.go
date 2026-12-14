package conformance

import (
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

const (
	declKindFunc      = "func"
	declKindMethod    = "method"
	declKindStruct    = "struct"
	declKindEnum      = "enum"
	declKindClass     = "class"
	declKindType      = "type"
	declKindInterface = "interface"
	declKindField     = "field"
)

// The words a contract's method begins with: an aggregate invariant is
// enforced by ensure followed by its key (EnsureLinesFrozen), an
// assertion is checked by assert followed by its key (AssertTiersPriced).
const (
	ensurePrefix   = "ensure-"
	assertPrefix   = "assert-"
	rustResultType = "Result"
)

// ensureKey is the recorded key of the method enforcing an invariant.
func ensureKey(key string) string { return ensurePrefix + key }

// assertKey is the recorded key of the method checking an assertion.
func assertKey(key string) string { return assertPrefix + key }

// domainCheck judges one block invariant of the Domain-Driven Design
// meta-model over one bounded context. A check that needs Zones judges
// an outside the ruleset declares; without a declared Zone it does not
// apply.
type domainCheck struct {
	run func(r rule.Rule, subject rule.Subject, cc contextCode, code domainCode) ([]Violation, error)
	// judge replaces run for a check reading resolved facts: besides
	// its violations it returns every reference it could not follow,
	// which leaves an evaluation without a violation undetermined.
	judge      func(r rule.Rule, subject rule.Subject, cc contextCode, code domainCode) ([]Violation, []string, error)
	needsZones bool
	// readsTests marks a check that reads the test files verified_by
	// names, wherever they are: what the context's own code supplies
	// does not decide whether it can judge.
	readsTests bool
}

// domainChecks maps every block invariant the domain evaluator carries
// to its check, by the invariant's id in the meta-model. A check-level
// invariant without an entry fails evaluation loudly, never silently
// conforms.
var domainChecks = map[string]domainCheck{
	"ubiquitous_language/terms-declared-in-code":               {run: checkTermsDeclared},
	"bounded_context/code-held-by-one-context":                 {run: checkCodeHeldByOneContext},
	"bounded_context/isolated":                                 {run: checkContextIsolated},
	"context_relation/imports-follow-influence":                {run: checkImportsFollowInfluence},
	"domain_isolation/model-imports-nothing-outside-itself":    {run: checkModelImportsNothingOutside, needsZones: true},
	"value_object/constructed-through-one-door":                {run: checkValueObjectConstructor},
	"value_object/no-setters":                                  {run: checkValueObjectNoSetters},
	"invariant/enforced-at-every-mutation":                     {run: checkInvariantEnforcedAtMutation},
	"assertion/checked-by-its-operation":                       {run: checkAssertionChecked},
	"invariant/verifying-tests-declared":                       {judge: checkInvariantTestsDeclared, readsTests: true},
	"assertion/verifying-tests-declared":                       {judge: checkAssertionTestsDeclared, readsTests: true},
	"specification/satisfaction-method":                        {run: checkSpecificationSatisfaction},
	"aggregate/protects-an-invariant":                          {run: checkAggregateProtectsInvariant},
	"aggregate/root-declared":                                  {run: checkAggregateRootDeclared},
	"aggregate/invariants-enforced-by-root":                    {run: checkAggregateInvariantsOnRoot},
	"aggregate/commands-named-for-behavior":                    {run: checkAggregateNoSetters},
	"aggregate/references-by-identity":                         {run: checkReferencesByIdentity},
	"aggregate/root-only-references":                           {judge: checkRootOnlyReferences},
	"entity/identity":                                          {judge: checkEntityIdentity},
	"domain_service/not-held-by-aggregates":                    {judge: checkServiceNotHeldByAggregates},
	"repository/not-called-from-aggregates":                    {judge: checkRepositoryNotCalledFromAggregates},
	"domain_event/declared":                                    {run: checkEventDeclared},
	"domain_event/no-setters":                                  {run: checkEventNoSetters},
	"domain_service/declared":                                  {run: checkServiceDeclared},
	"domain_service/records-an-assertion":                      {run: checkServiceRecordsAssertion},
	"repository/declared":                                      {run: checkRepositoryDeclared},
	"factory/declared":                                         {run: checkFactoryDeclared},
	"application_service/changes-one-aggregate":                {run: checkUseCaseChangesOneAggregate},
	"application_service/aggregates-it-uses-have-repositories": {run: checkUseCaseAggregatesHaveRepositories},
}

// evaluateDomain judges one built-in domain Rule: the block invariant
// its params name, over every bounded context the recorded domain
// holds. Each context is one Subject, judged through the code located
// for it; a context whose scope yields none of the facts the invariant
// reads is unsupported, and a check that needs Zones is not applicable
// while the ruleset declares none.
func evaluateDomain(r rule.Rule, facts Facts, knowledge vocab.UbiquitousLanguage) ([]Evaluation, error) {
	p, ok := r.Params().(rule.DomainParams)
	if !ok {
		return nil, fmt.Errorf("rule %s: domain rule with %T params", r.ID(), r.Params())
	}
	inv, err := p.BlockInvariant()
	if err != nil {
		return nil, fmt.Errorf("rule %s: %w", r.ID(), err)
	}
	check, ok := domainChecks[inv.ID]
	if !ok {
		return nil, fmt.Errorf("rule %s: no evaluator for block invariant %s", r.ID(), inv.ID)
	}
	code, err := resolveDomain(facts, knowledge)
	if err != nil {
		return nil, fmt.Errorf("rule %s: %w", r.ID(), err)
	}
	var out []Evaluation
	for _, cc := range code.contexts {
		subject, err := rule.ContextSubject(cc.ctx.Name)
		if err != nil {
			return nil, fmt.Errorf("domain: %w", err)
		}
		outcome, undecided := cc.undecidable(inv.Enforcement.Facts)
		if check.readsTests {
			// The tests are read where they are, so only an exclusion of
			// the recording that names them keeps the rule from judging.
			outcome, undecided = "", false
			if r.Scope().ExcludedFile(cc.recording) {
				outcome, undecided = OutcomeNotApplicable, true
			}
		}
		if check.needsZones && len(facts.zoneNames()) == 0 {
			outcome, undecided = OutcomeNotApplicable, true
		}
		if undecided {
			e, err := simpleEvaluation(r, subject, outcome)
			if err != nil {
				return nil, err
			}
			out = append(out, e)
			continue
		}
		var vs []Violation
		var unresolved []string
		if check.judge != nil {
			vs, unresolved, err = check.judge(r, subject, cc, code)
		} else {
			vs, err = check.run(r, subject, cc, code)
		}
		if err != nil {
			return nil, fmt.Errorf("rule %s: %w", r.ID(), err)
		}
		e, err := judgedEvaluation(r, subject, vs, unresolved)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// domainCode is the recorded domain located in the code: each context
// with the code found for it, which contexts' code each file is, and
// every aggregate root located anywhere in the domain.
type domainCode struct {
	knowledge vocab.UbiquitousLanguage
	contexts  []contextCode
	holders   map[string][]string
	roots     []aggregateRoot
	// all is the facts of every supplied file, for a check that looks
	// for holders of a context's terms wherever they are declared.
	all contractIndex
	// facts is the Rule's input itself, for a check that reads a file
	// the recording names, such as a test under verified_by.
	facts Facts
}

// aggregateRoot is one located root with the aggregate and context it
// belongs to and the unit holding it.
type aggregateRoot struct {
	context string
	agg     vocab.Aggregate
	root    locDecl
	unit    string
}

// contextCode is one bounded context with the code located for it.
//
// The scope is where the context's declarations are looked for: the
// member files of the Zone spelled with the context's name when the
// ruleset declares one, otherwise every observed file; an Exclusion of
// the Rule removes a file from it. Nothing in the domain file names a
// path.
//
// Each aggregate's root is the one type in scope spelling its name, and
// the aggregate's unit is the directory holding the root: the root's
// methods, constructors, and commands are read there. Every other
// recorded term is looked for inside the units first and then in the
// rest of the scope. The context's code is every file of the Zone
// named for it when the ruleset declares one, since naming a Zone for
// a context says the Zone is that context; otherwise it is the scope
// files of its units plus the file of every term located outside them.
type contextCode struct {
	ctx vocab.BoundedContext
	// recording is the path of the domain file the context is recorded
	// in: where a finding about a recorded instance is anchored and what
	// a remedy names.
	recording string
	zone      rule.ZoneName
	scope     []string
	scopeIdx  contractIndex
	// scopeImportFiles counts the scope files yielding the imports fact.
	scopeImportFiles   int
	scopeAnalysisFiles int
	// excludedAnalysisFiles counts the analyzed files of the context's
	// code that the Rule's Exclusion removed from the scope.
	excludedAnalysisFiles int
	scopeParseFailures    int
	aggregates            map[string]aggregateCode
	terms                 map[string]termLocation
	files                 []string
	idx                   contractIndex
	imports               []fileImport
	importFiles           int
}

// aggregateCode is one aggregate's root as located: exactly one
// candidate when it is found, none when nothing spells it, several
// when nothing tells which is the model's. A located aggregate has a
// unit (the directory of the root) and the facts of that unit.
type aggregateCode struct {
	recorded   vocab.Aggregate
	candidates []locDecl
	unit       string
	idx        contractIndex
}

func (a aggregateCode) located() bool { return len(a.candidates) == 1 }

func (a aggregateCode) root() locDecl { return a.candidates[0] }

// termLocation is one recorded term as located: exactly one candidate
// when it is found, none when nothing spells it, several when nothing
// tells which is the model's.
type termLocation struct {
	candidates []locDecl
}

func (t termLocation) located() bool { return len(t.candidates) == 1 }

func (t termLocation) ambiguous() bool { return len(t.candidates) > 1 }

func (t termLocation) decl() locDecl { return t.candidates[0] }

// fileImport is one internal import of a context file with the
// declared Zones it lands in.
type fileImport struct {
	path    string
	imp     Import
	targets []rule.ZoneName
}

// resolveDomain locates every context of the recorded domain in the
// supplied code. The Facts view applies the Rule's Exclusions when a
// Rule is judged and supplies inspection facts when the domain is listed.
func resolveDomain(facts Facts, knowledge vocab.UbiquitousLanguage) (domainCode, error) {
	code := domainCode{knowledge: knowledge, holders: map[string][]string{}, all: buildContractIndex(facts.paths(), facts), facts: facts}
	for _, ctx := range knowledge.Contexts {
		cc, err := resolveContext(ctx, knowledge.Recording.Path(), facts)
		if err != nil {
			return domainCode{}, err
		}
		for _, f := range cc.files {
			code.holders[f] = append(code.holders[f], ctx.Name)
		}
		for _, agg := range ctx.Aggregates {
			ac := cc.aggregates[agg.Name]
			if ac.located() {
				code.roots = append(code.roots, aggregateRoot{context: ctx.Name, agg: agg, root: ac.root(), unit: ac.unit})
			}
		}
		code.contexts = append(code.contexts, cc)
	}
	for f := range code.holders {
		sort.Strings(code.holders[f])
	}
	return code, nil
}

func resolveContext(ctx vocab.BoundedContext, recording string, facts Facts) (contextCode, error) {
	cc := contextCode{ctx: ctx, recording: recording, aggregates: map[string]aggregateCode{}, terms: map[string]termLocation{}}
	zone, scope, err := facts.contextScope(ctx.Name)
	if err != nil {
		return contextCode{}, err
	}
	cc.zone, cc.scope = zone, scope
	cc.excludedAnalysisFiles = facts.excludedAnalyzed(zone)
	cc.scopeIdx = buildContractIndex(scope, facts)
	cc.scopeImportFiles = importSupport(scope, facts)
	for _, file := range scope {
		if supplied, ok := facts.FactsFor(file); ok && supplied.Language != "" {
			cc.scopeAnalysisFiles++
			if supplied.ParseFailure != "" {
				cc.scopeParseFailures++
			}
		}
	}
	seen := map[string]bool{}
	add := func(f string) {
		if !seen[f] {
			seen[f] = true
			cc.files = append(cc.files, f)
		}
	}
	if zone != "" {
		for _, f := range scope {
			add(f)
		}
	}
	for _, agg := range ctx.Aggregates {
		ac := cc.locateRoot(agg)
		ac.recorded = agg
		cc.aggregates[agg.Name] = ac
		if !ac.located() {
			continue
		}
		for _, f := range scope {
			if path.Dir(f) == ac.unit {
				add(f)
			}
		}
	}
	for _, name := range cc.termNames() {
		loc := cc.locate(name, false)
		cc.terms[name] = loc
		if loc.located() {
			add(loc.decl().file.path)
		}
	}
	for _, agg := range ctx.Aggregates {
		if agg.Factory == "" {
			continue
		}
		loc := cc.locate(agg.Factory, true)
		cc.terms[agg.Factory] = loc
		if loc.located() {
			add(loc.decl().file.path)
		}
	}
	sort.Strings(cc.files)
	cc.idx = buildContractIndex(cc.files, facts)
	cc.imports, cc.importFiles = contextImports(cc.files, facts)
	return cc, nil
}

// importSupport counts the files yielding the imports fact.
func importSupport(files []string, supplied Facts) int {
	n := 0
	for _, f := range files {
		if facts, ok := supplied.FactsFor(f); ok && facts.Supports(rule.FactImports) {
			n++
		}
	}
	return n
}

// termNames lists every recorded term of the context looked for as a
// type: member entities, value objects, identities, events, services,
// specifications, and the repositories its aggregates name. Aggregates
// are located as roots, factories as types or functions.
func (cc contextCode) termNames() []string {
	var out []string
	for _, t := range cc.ctx.Terms() {
		if t.Concept == vocab.ConceptAggregate {
			continue
		}
		out = append(out, t.Name)
	}
	for _, agg := range cc.ctx.Aggregates {
		if agg.Repository != "" {
			out = append(out, agg.Repository)
		}
	}
	return out
}

// locateRoot finds an aggregate's root in the scope: the type
// declarations spelling its name, narrowed to those that can carry
// behaviour (a struct or named type in Go, a class in TypeScript and
// Python) when any does, so an interface or alias of the same name
// never competes with the type that holds the commands.
func (cc contextCode) locateRoot(agg vocab.Aggregate) aggregateCode {
	all := cc.scopeIdx.declsNamed(agg.Name, false)
	var strong []locDecl
	for _, d := range all {
		if carriesBehaviour(d) {
			strong = append(strong, d)
		}
	}
	if len(strong) > 0 {
		all = strong
	}
	ac := aggregateCode{candidates: all}
	if len(all) == 1 {
		ac.unit = path.Dir(all[0].file.path)
		ac.idx = cc.scopeIdx.within(ac.unit)
	}
	return ac
}

// carriesBehaviour reports a type declaration that can hold methods in
// its language, the shape an aggregate root takes.
func carriesBehaviour(d locDecl) bool {
	switch d.file.lang {
	case rule.LanguageGo:
		return d.decl.Kind == declKindStruct || d.decl.Kind == declKindType
	case rule.LanguageRust:
		return d.decl.Kind == declKindStruct || d.decl.Kind == declKindEnum || d.decl.Kind == declKindType
	case rule.LanguageTypeScript, rule.LanguagePython:
		return d.decl.Kind == declKindClass
	default:
		return d.decl.Kind == declKindStruct || d.decl.Kind == declKindClass
	}
}

// locate finds a recorded term: inside the located aggregate units
// first, where the context's code is settled, and only then in the
// rest of the scope. Every candidate is kept, so a term two
// declarations spell is reported, never picked.
func (cc contextCode) locate(name string, allowFunc bool) termLocation {
	var inUnits []locDecl
	for _, agg := range cc.ctx.Aggregates {
		ac := cc.aggregates[agg.Name]
		if ac.located() {
			inUnits = append(inUnits, ac.idx.declsNamed(name, allowFunc)...)
		}
	}
	if found := uniqueDecls(inUnits); len(found) > 0 {
		return termLocation{candidates: found}
	}
	return termLocation{candidates: cc.scopeIdx.declsNamed(name, allowFunc)}
}

// uniqueDecls drops the duplicates two aggregates sharing one unit
// produce, keeping first appearances in order.
func uniqueDecls(ds []locDecl) []locDecl {
	type key struct {
		path string
		line int
		name string
	}
	seen := map[key]bool{}
	var out []locDecl
	for _, d := range ds {
		k := key{d.file.path, d.decl.StartLine, d.decl.Name}
		if seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, d)
	}
	return out
}

// unitIdx is the facts of the unit holding a declaration: the files of
// its directory, where its methods and constructors are read.
func (cc contextCode) unitIdx(d locDecl) contractIndex {
	return cc.scopeIdx.within(path.Dir(d.file.path))
}

// undecidable reports the outcome of a context the invariant's facts
// cannot judge: not applicable when the Rule's Exclusion removed every
// analyzed file of the context's code, so the exclusion and not the
// language keeps the code from the Rule; unsupported when the scope has
// files but none yields a fact the invariant reads. An empty scope is
// otherwise decidable: nothing in it declares the recorded terms, and
// the checks say so.
func (cc contextCode) undecidable(facts []string) (Outcome, bool) {
	if len(facts) == 0 {
		return "", false
	}
	if cc.scopeAnalysisFiles == 0 && cc.excludedAnalysisFiles > 0 {
		return OutcomeNotApplicable, true
	}
	if len(cc.scope) == 0 {
		return "", false
	}
	for _, f := range facts {
		switch rule.Fact(f) {
		case rule.FactDeclarations, rule.FactCalls, rule.FactResolvedCalls, rule.FactFieldTypes:
			if cc.scopeIdx.available(rule.Fact(f)) == 0 {
				return OutcomeUnsupported, true
			}
		case rule.FactImports:
			if cc.scopeImportFiles == 0 {
				return OutcomeUnsupported, true
			}
		case rule.FactFileTree:
			// The walk that reached this context already supplied it.
		}
	}
	return "", false
}

// searched names where a context's declarations were looked for.
func (cc contextCode) searched() string {
	if cc.zone != "" {
		return fmt.Sprintf("Zone %q", cc.zone)
	}
	return "the repository"
}

// narrowRemedy says how to leave one declaration for a name two spell.
func (cc contextCode) narrowRemedy() string {
	if cc.zone != "" {
		return fmt.Sprintf("narrow Zone %q to the context's code, or exclude the twin under scan.exclude in %s", cc.zone, rule.RulesetFileName)
	}
	return fmt.Sprintf("declare a Zone %q over the context's code in %s, or exclude the twin under scan.exclude", cc.ctx.Name, rule.RulesetFileName)
}

// locationViolations reports a recorded name that nothing declares, or
// that several declarations spell, at its record in the domain file. A
// located name yields nothing.
func (cc contextCode) locationViolations(r rule.Rule, subject rule.Subject, what, name string, line int, loc termLocation, declared, remedy string) ([]Violation, error) {
	if loc.located() {
		return nil, nil
	}
	file, anchor := cc.recordAnchor(line)
	if loc.ambiguous() {
		v, err := newViolation(r, subject, file, anchor,
			fmt.Sprintf("%s %s of context %s is declared %d times in %s (%s), and nothing tells which is the model's", what, name, cc.ctx.Name, len(loc.candidates), cc.searched(), candidateList(loc.candidates)),
			cc.narrowRemedy())
		if err != nil {
			return nil, err
		}
		return []Violation{v}, nil
	}
	v, err := newViolation(r, subject, file, anchor,
		fmt.Sprintf("%s %s of context %s names no %s declaration in %s", what, name, cc.ctx.Name, declared, cc.searched()),
		remedy)
	if err != nil {
		return nil, err
	}
	return []Violation{v}, nil
}

// candidateList spells declarations as path:line, comma separated.
func candidateList(ds []locDecl) string {
	parts := make([]string, 0, len(ds))
	for _, d := range ds {
		parts = append(parts, fmt.Sprintf("%s:%d", d.file.path, d.decl.StartLine))
	}
	return strings.Join(parts, ", ")
}

// contextsOf is the sorted set of contexts whose code an import lands
// in: the contexts holding the target file, or, for an import resolved
// to a directory alone, the contexts holding any file beneath it.
func (code domainCode) contextsOf(imp Import) []string {
	if imp.TargetFile != "" {
		return code.holders[imp.TargetFile]
	}
	if imp.TargetDir == "" {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for f, names := range code.holders {
		if !under(f, imp.TargetDir) {
			continue
		}
		for _, name := range names {
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	sort.Strings(out)
	return out
}

// contextImports collects the internal imports of the files that yield
// the imports fact, with the count of files that yield it.
func contextImports(files []string, supplied Facts) ([]fileImport, int) {
	var out []fileImport
	supporting := 0
	for _, f := range files {
		facts, ok := supplied.FactsFor(f)
		if !ok || !facts.Supports(rule.FactImports) {
			continue
		}
		supporting++
		for _, imp := range supplied.ImportsFor(f) {
			if imp.Class != ImportInternal {
				continue
			}
			out = append(out, fileImport{path: f, imp: imp.Import, targets: imp.TargetZones})
		}
	}
	return out, supporting
}

// importsUnit reports whether a file of the context imports a unit: a
// target file inside the directory, or the directory itself.
func (cc contextCode) importsUnit(file, unit string) bool {
	for _, fi := range cc.imports {
		if fi.path != file {
			continue
		}
		if fi.imp.TargetDir == unit || (fi.imp.TargetFile != "" && path.Dir(fi.imp.TargetFile) == unit) {
			return true
		}
	}
	return false
}

func under(p, dir string) bool {
	return strings.HasPrefix(p, dir+"/")
}

// ZonesNamedFor names the Zones that may hold a bounded context's code:
// the Zone named exactly as the context, otherwise every Zone whose name
// spells it. None means the context's code may lie anywhere in the
// project; more than one leaves it ambiguous, which the check reports.
func ZonesNamedFor(context string, zones []rule.ZoneName) []rule.ZoneName {
	if slices.Contains(zones, rule.ZoneName(context)) {
		return []rule.ZoneName{rule.ZoneName(context)}
	}
	var spelled []rule.ZoneName
	for _, zone := range zones {
		if namedFor(string(zone), context) {
			spelled = append(spelled, zone)
		}
	}
	return spelled
}

// namedFor reports whether a path segment or a file stem spells a
// recorded term: the same words in any published case, so order_line,
// order-line, orderline, OrderLine, and orderLine all spell OrderLine.
func namedFor(segment, term string) bool {
	s, err := rule.CaseTerm(segment, "flatcase")
	if err != nil {
		return false
	}
	t, err := rule.CaseTerm(term, "flatcase")
	if err != nil {
		return false
	}
	return s == t
}

// typeSpelled reports whether a declared name spells a recorded term in
// type case: the same words, starting with a capital and carrying no
// separator, so EventID spells EventID and event_id does not.
func typeSpelled(declared, term string) bool {
	if declared == "" || strings.ContainsAny(declared, "_-") {
		return false
	}
	if !unicode.IsUpper([]rune(declared)[0]) {
		return false
	}
	return namedFor(declared, term)
}

// methodCase is the case a language spells a method or function in.
func methodCase(lang rule.Language) string {
	switch lang {
	case rule.LanguageTypeScript:
		return "camelCase"
	case rule.LanguagePython, rule.LanguageRust:
		return "snake_case"
	default:
		return "PascalCase"
	}
}

// methodNameFor spells a recorded key or operation as the method of
// one language.
func methodNameFor(term string, lang rule.Language) (string, error) {
	name, err := rule.CaseTerm(term, methodCase(lang))
	if err != nil {
		return "", fmt.Errorf("method name for %q: %w", term, err)
	}
	return name, nil
}

// methodSpelled reports whether a declared method name spells a
// recorded key in the method case of one language: the same words, in
// the shape that language spells a method (PascalCase in Go, camelCase
// in TypeScript, snake_case in Python and Rust). Initialisms keep their own
// capitals, so UniqueQualifiedID and UniqueQualifiedId both spell
// unique-qualified-id in Go, while publishedFrozen spells nothing there.
func methodSpelled(declared, key string, lang rule.Language) bool {
	if declared == "" || !namedFor(declared, key) {
		return false
	}
	first := []rune(declared)[0]
	switch lang {
	case rule.LanguagePython, rule.LanguageRust:
		return strings.ToLower(declared) == declared
	case rule.LanguageTypeScript:
		return unicode.IsLower(first) && !strings.ContainsAny(declared, "_-")
	default:
		return unicode.IsUpper(first) && !strings.ContainsAny(declared, "_-")
	}
}

// methodSpellings lists the method a key names in every language the
// indexed files are written in, for a finding to say what it expected.
func methodSpellings(idx contractIndex, term string) string {
	var parts []string
	seen := map[rule.Language]bool{}
	for _, f := range idx.files {
		if seen[f.lang] {
			continue
		}
		seen[f.lang] = true
		name, err := methodNameFor(term, f.lang)
		if err != nil {
			continue
		}
		parts = append(parts, fmt.Sprintf("%s (%s)", name, f.lang))
	}
	sort.Strings(parts)
	return strings.Join(parts, ", ")
}

// recordAnchor anchors a finding about a recorded instance at its line
// in the domain file the context is recorded in.
func (cc contextCode) recordAnchor(line int) (string, int) {
	return cc.recording, line
}

// fileFacts is one parsed file of a context: its language, package,
// declarations, and calls.
type fileFacts struct {
	path                                  string
	lang                                  rule.Language
	pkg                                   string
	decls                                 []Declaration
	calls                                 []Call
	declarationsAvailable, callsAvailable bool
	resolvedCalls, fieldTypes             bool
}

// contractIndex is the parsed facts of a set of files, and the source
// files among them whose declarations and calls could not be read.
type contractIndex struct {
	files  []fileFacts
	failed []fileGap
}

// fileGap is a source file whose facts a check cannot read, and why.
type fileGap struct {
	path, reason string
}

func buildContractIndex(paths []string, supplied Facts) contractIndex {
	var files []fileFacts
	var failed []fileGap
	for _, p := range paths {
		facts, ok := supplied.FactsFor(p)
		if !ok {
			continue
		}
		if facts.ParseFailure != "" {
			if facts.Language != "" {
				failed = append(failed, fileGap{path: p, reason: "the file does not parse: " + facts.ParseFailure})
			}
			continue
		}
		if !facts.DeclarationsAvailable && !facts.CallsAvailable {
			// A language that reads no declarations or calls from a
			// file, such as one its strict parser rejects, leaves the
			// file unseen.
			if facts.Language != "" {
				failed = append(failed, fileGap{path: p, reason: "its declarations and calls are not available"})
			}
			continue
		}
		files = append(files, fileFacts{
			path:                  p,
			lang:                  facts.Language,
			pkg:                   facts.Package,
			decls:                 facts.Declarations,
			calls:                 facts.Calls,
			declarationsAvailable: facts.DeclarationsAvailable,
			callsAvailable:        facts.CallsAvailable,
			resolvedCalls:         facts.Supports(rule.FactResolvedCalls),
			fieldTypes:            facts.Supports(rule.FactFieldTypes),
		})
	}
	return contractIndex{files: files, failed: failed}
}

func (idx contractIndex) available(fact rule.Fact) int {
	n := 0
	for _, f := range idx.files {
		switch {
		case fact == rule.FactDeclarations && f.declarationsAvailable,
			fact == rule.FactCalls && f.callsAvailable,
			fact == rule.FactResolvedCalls && f.resolvedCalls,
			fact == rule.FactFieldTypes && f.fieldTypes:
			n++
		}
	}
	return n
}

// within narrows the index to the files of one directory: a Go package,
// or the module files beside a TypeScript or Python declaration.
func (idx contractIndex) within(dir string) contractIndex {
	var files []fileFacts
	for _, f := range idx.files {
		if path.Dir(f.path) == dir {
			files = append(files, f)
		}
	}
	return contractIndex{files: files}
}

// locDecl is one declaration with the file it is in.
type locDecl struct {
	file fileFacts
	decl Declaration
}

// declsNamed lists every type declaration spelling a term and, when
// functions are allowed, every function spelling it in the file's
// method case or with the recorded spelling.
func (idx contractIndex) declsNamed(term string, allowFunc bool) []locDecl {
	var out []locDecl
	for _, f := range idx.files {
		for _, d := range f.decls {
			switch {
			case isTypeKind(d.Kind) && f.spellsType(d.Name, term):
			case allowFunc && d.Kind == declKindFunc && (d.Name == term || methodSpelled(d.Name, term, f.lang)):
			default:
				continue
			}
			out = append(out, locDecl{file: f, decl: d})
		}
	}
	return out
}

// spellsType reports whether a declared name of the file spells a
// recorded term in type case. In Go the package's own name completes
// the declared name, since a type is not named after its package:
// rule.ID spells RuleID, and order.Line spells OrderLine.
func (f fileFacts) spellsType(declared, term string) bool {
	if typeSpelled(declared, term) {
		return true
	}
	if f.lang != rule.LanguageGo || f.pkg == "" {
		return false
	}
	return typeSpelled(declared, declared) && namedFor(f.pkg+"_"+declared, term)
}

func isTypeKind(kind string) bool {
	switch kind {
	case declKindStruct, declKindEnum, declKindClass, declKindType, declKindInterface:
		return true
	}
	return false
}

// methodsOn lists the methods declared on a type across the index.
func (idx contractIndex) methodsOn(owner string) []locDecl {
	var out []locDecl
	for _, f := range idx.files {
		for _, d := range f.decls {
			if d.Kind == declKindMethod && d.Owner == owner {
				out = append(out, locDecl{file: f, decl: d})
			}
		}
	}
	return out
}

// methodNamed finds the method a key names on a type, spelled in the
// method case of the file's language. A key no case can spell is an
// error, never a silent miss.
func (idx contractIndex) methodNamed(owner, key string) (locDecl, bool, error) {
	if _, err := rule.CaseTerm(key, "flatcase"); err != nil {
		return locDecl{}, false, fmt.Errorf("method name for %q: %w", key, err)
	}
	for _, f := range idx.files {
		for _, d := range f.decls {
			if d.Kind == declKindMethod && d.Owner == owner && methodSpelled(d.Name, key, f.lang) {
				return locDecl{file: f, decl: d}, true, nil
			}
		}
	}
	return locDecl{}, false, nil
}

// methodsNamed lists every method a key names on a type, overloads
// included, spelled in the method case of the file's language.
func (idx contractIndex) methodsNamed(owner, key string) ([]locDecl, error) {
	if _, err := rule.CaseTerm(key, "flatcase"); err != nil {
		return nil, fmt.Errorf("method name for %q: %w", key, err)
	}
	var out []locDecl
	for _, f := range idx.files {
		for _, d := range f.decls {
			if d.Kind == declKindMethod && d.Owner == owner && methodSpelled(d.Name, key, f.lang) {
				out = append(out, locDecl{file: f, decl: d})
			}
		}
	}
	return out, nil
}

// constructors lists the doors a type is built through: a constructor
// or __init__ on it, a factory method on it named create, from, of,
// parse, new, or build that returns it, and every function of the unit
// that returns it. A function returning a collection of the type is
// not a door; the values inside it were built elsewhere.
func (idx contractIndex) constructors(typeName string) []locDecl {
	var out []locDecl
	for _, f := range idx.files {
		if isTestFile(f.path) {
			continue
		}
		for _, d := range f.decls {
			if isConstructor(d, typeName, f.lang) {
				out = append(out, locDecl{file: f, decl: d})
			}
		}
	}
	return out
}

// classConstructor and pyInit are the constructor methods of a class
// in TypeScript and Python.
const (
	classConstructor = "constructor"
	pyInit           = "__init__"
)

// isTestFile reports whether a path is a test file of its language: a
// helper there that builds or drives a type is the test's, not a door
// or a command of the model.
func isTestFile(p string) bool {
	base := path.Base(p)
	switch {
	case strings.HasSuffix(base, "_test.go"),
		strings.HasSuffix(base, ".test.ts"), strings.HasSuffix(base, ".spec.ts"),
		strings.HasSuffix(base, ".test.tsx"), strings.HasSuffix(base, ".spec.tsx"),
		strings.HasSuffix(base, ".test.js"), strings.HasSuffix(base, ".spec.js"),
		strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".py"),
		strings.HasSuffix(base, "_test.py"), base == "conftest.py",
		strings.HasSuffix(base, "_test.rs"),
		strings.HasPrefix(base, "test_") && strings.HasSuffix(base, ".rs"),
		strings.HasSuffix(p, ".rs") && (strings.HasPrefix(p, "tests/") || strings.Contains(p, "/tests/")):
		return true
	}
	return false
}

// constructorWords are the words a factory method on a type begins
// with when it builds one.
var constructorWords = []string{"create", "from", "of", "parse", "new", "build"}

func isConstructor(d Declaration, typeName string, lang rule.Language) bool {
	switch d.Kind {
	case declKindMethod:
		if d.Owner != typeName {
			return false
		}
		if d.Name == classConstructor || d.Name == pyInit {
			return true
		}
		return isConstructorMethodName(d.Name) && (returnsType(d.Results, typeName, lang) || (lang == rule.LanguageRust && returnsType(d.Results, "Self", lang)))
	case declKindFunc:
		return returnsType(d.Results, typeName, lang)
	}
	return false
}

// isConstructorMethodName reports whether a factory method name is a
// constructor word, or an optional try / try_ / Try prefix followed by a
// constructor word (such as Rust's try_from, try_new, or try_parse).
func isConstructorMethodName(name string) bool {
	if startsWithWord(name, constructorWords...) {
		return true
	}
	if len(name) <= 3 || !strings.EqualFold(name[:3], "try") {
		return false
	}
	if name[3] == '_' {
		return startsWithWord(name[4:], constructorWords...)
	}
	next := []rune(name[3:])[0]
	return unicode.IsUpper(next) && startsWithWord(name[3:], constructorWords...)
}

// returnsType reports a result carrying the type itself: the type
// name as a whole token, in a result that is not a collection.
func returnsType(results []string, typeName string, lang rule.Language) bool {
	for _, r := range results {
		if lang == rule.LanguageRust {
			borrowed := false
			for range 4 {
				if strings.HasPrefix(strings.TrimSpace(r), "&") {
					borrowed = true
					break
				}
				inner, unwrapped := unwrapRustReturnWrapper(r)
				if !unwrapped {
					break
				}
				r = inner
			}
			// A Rust function returning a borrowed value or borrowed wrapper (&Self,
			// &Option<Self>, Option<&Box<Self>>, Result<&Self, E>) receives an
			// already-constructed value rather than constructing a new one.
			if borrowed || strings.HasPrefix(strings.TrimSpace(r), "&") {
				continue
			}
		}
		if !isCollection(r) && mentionsType(r, "", typeName) {
			return true
		}
	}
	return false
}

// unwrapRustReturnWrapper extracts the inner produced type parameter of a Rust
// Result<Ok, Err>, Option<T>, Box<T>, Arc<T>, or Rc<T> return type so error
// variants do not match and borrowed inner types (&Self) are still detected.
func unwrapRustReturnWrapper(text string) (string, bool) {
	t := strings.TrimSpace(text)
	if strings.HasPrefix(t, "&") {
		return "", false
	}
	lt := strings.IndexByte(t, '<')
	if lt <= 0 || !strings.HasSuffix(t, ">") {
		return "", false
	}
	toks := identifierTokens(t[:lt])
	var head string
	for i := len(toks) - 1; i >= 0; i-- {
		if toks[i] != "." {
			head = toks[i]
			break
		}
	}
	switch head {
	case rustResultType, "Option", "Box", "Arc", "Rc":
	default:
		return "", false
	}
	inner := t[lt+1 : len(t)-1]
	angle, paren, bracket := 0, 0, 0
	for i, r := range inner {
		switch r {
		case '<':
			angle++
		case '>':
			if angle > 0 {
				angle--
			}
		case '(':
			paren++
		case ')':
			if paren > 0 {
				paren--
			}
		case '[':
			bracket++
		case ']':
			if bracket > 0 {
				bracket--
			}
		case ',':
			if angle == 0 && paren == 0 && bracket == 0 {
				return strings.TrimSpace(inner[:i]), true
			}
		}
	}
	return strings.TrimSpace(inner), true
}

// collectionHeads are the generic collections of the supported
// languages; a result headed by one holds values, it does not build
// one.
var collectionHeads = map[string]bool{
	"Array": true, "ReadonlyArray": true, "Map": true, "ReadonlyMap": true, "Set": true, "ReadonlySet": true,
	"Record": true, "Iterable": true, "Iterator": true, "Generator": true, "AsyncIterable": true, "AsyncIterator": true,
	"list": true, "dict": true, "set": true, "tuple": true, "frozenset": true,
	"List": true, "Dict": true, "Tuple": true, "FrozenSet": true, "Sequence": true, "Mapping": true,
	"Collection": true, "Deque": true, "deque": true,
	"Vec": true, "VecDeque": true, "LinkedList": true, "BinaryHeap": true,
	"HashMap": true, "BTreeMap": true, "HashSet": true, "BTreeSet": true,
}

// isCollection reports a result text that is a slice, a sized array, a
// tuple, a map, or a generic collection in one of the supported
// languages.
func isCollection(text string) bool {
	t := strings.TrimSpace(text)
	for strings.HasPrefix(t, "&") {
		t = strings.TrimSpace(strings.TrimPrefix(t, "&"))
		if strings.HasPrefix(t, "'") {
			if i := strings.IndexAny(t, " \t"); i >= 0 {
				t = strings.TrimSpace(t[i+1:])
			} else {
				return false
			}
		}
		if strings.HasPrefix(t, "mut") && (len(t) == 3 || unicode.IsSpace(rune(t[3])) || t[3] == '[') {
			t = strings.TrimSpace(t[3:])
		}
	}
	if strings.HasPrefix(t, "[") || strings.HasPrefix(t, "map[") || strings.HasPrefix(t, "...") || strings.HasSuffix(t, "[]") {
		return true
	}
	idx := strings.IndexAny(t, "<[")
	if idx < 0 {
		return false
	}
	toks := identifierTokens(t[:idx])
	var head string
	for i := len(toks) - 1; i >= 0; i-- {
		if toks[i] != "." {
			head = toks[i]
			break
		}
	}
	return head != "" && collectionHeads[head]
}

// mentionsType reports whether a type text names a type as a whole
// token: Event, *Event, and Promise<Event> all mention Event, while
// EventID does not. With a qualifier the token must follow it and a
// dot, as event.Event does.
func mentionsType(text, qualifier, name string) bool {
	toks := identifierTokens(text)
	for i, t := range toks {
		if t != name {
			continue
		}
		if qualifier == "" {
			return true
		}
		if i >= 2 && toks[i-1] == "." && toks[i-2] == qualifier {
			return true
		}
	}
	return false
}

// identifierTokens splits a type text into identifiers, keeping each
// dot as a token of its own so a qualifier can be matched to the name
// it qualifies.
func identifierTokens(text string) []string {
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() > 0 {
			out = append(out, cur.String())
			cur.Reset()
		}
	}
	for _, r := range text {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
			cur.WriteRune(r)
		case r == '.':
			flush()
			out = append(out, ".")
		default:
			flush()
		}
	}
	flush()
	return out
}

// startsWithWord reports a name that begins with one of the words and
// continues with a new word: create, createOrder, create_order, and
// FromCents start with a word; created and offer do not.
func startsWithWord(name string, words ...string) bool {
	for _, w := range words {
		if len(name) < len(w) || !strings.EqualFold(name[:len(w)], w) {
			continue
		}
		if len(name) == len(w) {
			return true
		}
		next := []rune(name[len(w):])[0]
		if unicode.IsUpper(next) || next == '_' {
			return true
		}
	}
	return false
}

// commands lists the commands of a root: its exported methods whose
// result carries an error, other than its constructors and the methods
// its invariant and assertion keys name.
func (idx contractIndex) commands(agg vocab.Aggregate, owner string) []locDecl {
	var out []locDecl
	for _, f := range idx.files {
		if isTestFile(f.path) {
			continue
		}
		for _, d := range f.decls {
			if d.Kind != declKindMethod || d.Owner != owner || !d.Exported {
				continue
			}
			if isContractMethod(agg, d.Name, f.lang) || isConstructor(d, owner, f.lang) {
				continue
			}
			if !hasErrorResult(d.Results, f.lang) {
				continue
			}
			out = append(out, locDecl{file: f, decl: d})
		}
	}
	return out
}

// isContractMethod reports whether a method name spells the ensure
// method of one of the aggregate's invariants, its pure
// ensure-invariants dispatcher, or the assert method of one of its
// assertions in one language.
func isContractMethod(agg vocab.Aggregate, name string, lang rule.Language) bool {
	if len(agg.Invariants) > 0 && isInvariantDispatcherName(name, lang) {
		return true
	}
	for _, inv := range agg.Invariants {
		if methodSpelled(name, ensureKey(inv.Key), lang) {
			return true
		}
	}
	for _, as := range agg.Assertions {
		if methodSpelled(name, assertKey(as.Key), lang) {
			return true
		}
	}
	return false
}

// isInvariantDispatcherName reports whether declared names the root's
// reserved ensure-invariants dispatcher in lang.
func isInvariantDispatcherName(declared string, lang rule.Language) bool {
	switch lang {
	case rule.LanguageGo:
		return declared == "ensureInvariants" || declared == "EnsureInvariants"
	case rule.LanguageTypeScript:
		return declared == "ensureInvariants" || declared == "#ensureInvariants"
	case rule.LanguagePython:
		return declared == "ensure_invariants" || declared == "_ensure_invariants"
	case rule.LanguageRust:
		return declared == "ensure_invariants"
	default:
		return false
	}
}

func hasErrorResult(results []string, lang rule.Language) bool {
	for _, r := range results {
		switch lang {
		case rule.LanguageGo:
			if r == "error" {
				return true
			}
		case rule.LanguageTypeScript:
			if strings.Contains(r, "Error") {
				return true
			}
		case rule.LanguagePython:
			if strings.Contains(r, "Exception") || strings.Contains(r, "Error") {
				return true
			}
		case rule.LanguageRust:
			for _, tok := range identifierTokens(r) {
				if tok == rustResultType || strings.HasSuffix(tok, "Error") {
					return true
				}
			}
		}
	}
	return false
}

// isSetter reports a method name that begins with set and continues
// with a new word: Set, SetName, set_name, setName; never settle.
func isSetter(name string) bool {
	return startsWithWord(name, "set")
}

// ---- the checks -------------------------------------------------------

func checkTermsDeclared(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, t := range cc.ctx.Terms() {
		var what string
		switch {
		case t.Concept == vocab.ConceptEntity:
			what = "entity"
		case t.Concept == vocab.ConceptValueObject && t.Implied:
			what = "identity"
		case t.Concept == vocab.ConceptValueObject:
			what = "value object"
		default:
			continue
		}
		more, err := cc.locationViolations(r, subject, what, t.Name, t.Line, cc.terms[t.Name], "type",
			fmt.Sprintf("declare a type %s, or remove %s from the recorded language", t.Name, t.Name))
		if err != nil {
			return nil, err
		}
		vs = append(vs, more...)
	}
	return vs, nil
}

// checkCodeHeldByOneContext reports, once per other context, the files
// of this context that the other holds too, unless the two record a
// shared_kernel relation; the finding anchors at this context's record.
func checkCodeHeldByOneContext(r rule.Rule, subject rule.Subject, cc contextCode, code domainCode) ([]Violation, error) {
	self := cc.ctx.Name
	shared := map[string][]string{}
	var others []string
	for _, f := range cc.files {
		for _, other := range code.holders[f] {
			if other == self {
				continue
			}
			if _, seen := shared[other]; !seen {
				others = append(others, other)
			}
			shared[other] = append(shared[other], f)
		}
	}
	sort.Strings(others)
	var vs []Violation
	for _, other := range others {
		if rel, ok := code.knowledge.Relation(self, other); ok && rel.Kind == vocab.RelationSharedKernel {
			continue
		}
		files := shared[other]
		file, line := cc.recordAnchor(cc.ctx.Line)
		v, err := newViolation(r, subject, file, line,
			fmt.Sprintf("context %s holds %d file(s) that context %s holds too (%s), and the context map records no shared_kernel between them; a boundary two models straddle is not a boundary", self, len(files), other, exampleFiles(files)),
			fmt.Sprintf("narrow %s and %s with a Zone named for each in %s, or record a shared_kernel relation between them under relations in %s", self, other, rule.RulesetFileName, cc.recording))
		if err != nil {
			return nil, err
		}
		vs = append(vs, v)
	}
	return vs, nil
}

// exampleFiles names up to three files, then how many more.
func exampleFiles(files []string) string {
	const shown = 3
	if len(files) <= shown {
		return strings.Join(files, ", ")
	}
	return fmt.Sprintf("%s, and %d more", strings.Join(files[:shown], ", "), len(files)-shown)
}

func checkContextIsolated(r rule.Rule, subject rule.Subject, cc contextCode, code domainCode) ([]Violation, error) {
	var vs []Violation
	self := cc.ctx.Name
	for _, fi := range cc.imports {
		others := code.contextsOf(fi.imp)
		if len(others) == 0 || containsString(others, self) {
			continue
		}
		for _, other := range others {
			if _, ok := code.knowledge.Relation(self, other); ok {
				continue
			}
			v, err := newViolation(r, subject, fi.path, fi.imp.Line,
				fmt.Sprintf("context %s imports context %s (%s), and the context map records no relation between them", self, other, fi.imp.Path),
				fmt.Sprintf("record the relation between %s and %s under relations in %s, or remove the import", self, other, cc.recording))
			if err != nil {
				return nil, err
			}
			vs = append(vs, v)
		}
	}
	return vs, nil
}

func checkImportsFollowInfluence(r rule.Rule, subject rule.Subject, cc contextCode, code domainCode) ([]Violation, error) {
	var vs []Violation
	self := cc.ctx.Name
	for _, fi := range cc.imports {
		others := code.contextsOf(fi.imp)
		if len(others) == 0 || containsString(others, self) {
			continue
		}
		for _, other := range others {
			rel, ok := code.knowledge.Relation(self, other)
			if !ok || rel.Influences(self, other) {
				continue
			}
			v, err := newViolation(r, subject, fi.path, fi.imp.Line,
				fmt.Sprintf("context %s imports context %s (%s) against the recorded %s relation: %s", self, other, fi.imp.Path, rel.Kind, influenceText(rel)),
				"invert the dependency, or change the recorded relation")
			if err != nil {
				return nil, err
			}
			vs = append(vs, v)
		}
	}
	return vs, nil
}

// influenceText says which way a relation lets imports run.
func influenceText(rel vocab.ContextRelation) string {
	if rel.Kind == vocab.RelationSeparateWays {
		return "neither context imports the other"
	}
	return fmt.Sprintf("%s is upstream of %s, and only the downstream imports the upstream", rel.From, rel.To)
}

func checkModelImportsNothingOutside(r rule.Rule, subject rule.Subject, cc contextCode, code domainCode) ([]Violation, error) {
	var vs []Violation
	for _, fi := range cc.imports {
		if len(fi.targets) == 0 || len(code.contextsOf(fi.imp)) > 0 {
			continue
		}
		zones := sortedZones(fi.targets)
		v, err := newViolation(r, subject, fi.path, fi.imp.Line,
			fmt.Sprintf("context %s imports %s, code of Zone(s) %s that no context holds; dependencies run toward the model and never out of it", cc.ctx.Name, fi.imp.Path, quotedZones(zones)),
			fmt.Sprintf("invert the dependency so that %s depends on the model, or make it the model's code by recording the terms it declares in %s", fi.imp.Path, cc.recording))
		if err != nil {
			return nil, err
		}
		vs = append(vs, v)
	}
	return vs, nil
}

// constructorShapes says what a finding accepts as a constructor.
const constructorShapes = "a function returning it, constructor or __init__, or a factory method on it named create, from, of, parse, new, or build (optionally prefixed with try/try_)"

func checkValueObjectConstructor(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, vo := range cc.ctx.ValueObjects {
		if len(vo.Invariants) == 0 {
			continue
		}
		loc := cc.terms[vo.Name]
		if !loc.located() {
			continue
		}
		decl := loc.decl()
		if len(cc.unitIdx(decl).constructors(decl.decl.Name)) > 0 {
			continue
		}
		v, err := newViolation(r, subject, decl.file.path, decl.decl.StartLine,
			fmt.Sprintf("value object %s records invariant %s and declares no constructor; a value that violates it can be built", vo.Name, vo.Invariants[0].Key),
			fmt.Sprintf("declare a constructor for %s (%s) and enforce its invariants there", decl.decl.Name, constructorShapes))
		if err != nil {
			return nil, err
		}
		vs = append(vs, v)
	}
	return vs, nil
}

func checkValueObjectNoSetters(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, t := range cc.ctx.Terms() {
		if t.Concept != vocab.ConceptValueObject {
			continue
		}
		loc := cc.terms[t.Name]
		if !loc.located() {
			continue
		}
		more, err := setterViolations(r, subject, cc, loc.decl(), "value object", t.Name, "nothing changes a value after construction")
		if err != nil {
			return nil, err
		}
		vs = append(vs, more...)
	}
	return vs, nil
}

// setterViolations reports every setter declared on a located type in
// its unit.
func setterViolations(r rule.Rule, subject rule.Subject, cc contextCode, decl locDecl, what, term, why string) ([]Violation, error) {
	var vs []Violation
	for _, m := range cc.unitIdx(decl).methodsOn(decl.decl.Name) {
		if !isSetter(m.decl.Name) {
			continue
		}
		v, err := newViolation(r, subject, m.file.path, m.decl.StartLine,
			fmt.Sprintf("%s %s declares setter %s; %s", what, term, m.decl.Name, why),
			fmt.Sprintf("remove %s, or replace it with an operation named for what it does", m.decl.Name))
		if err != nil {
			return nil, err
		}
		vs = append(vs, v)
	}
	return vs, nil
}

type declIdentity struct {
	file  string
	owner string
	name  string
}

type dispatcherInfo struct {
	decl          locDecl
	pure          bool
	impureCall    string
	calledEnsures map[declIdentity]bool
}

func isRustStdResultPackage(pkg string) bool {
	return pkg == "std" || pkg == "core" || pkg == "std::result" || pkg == "core::result" ||
		strings.HasPrefix(pkg, "std::prelude") || strings.HasPrefix(pkg, "core::prelude")
}

func isAllowedDispatcherGlue(lang rule.Language, ref Reference) bool {
	if ref.Resolution != ResolutionExternal {
		return false
	}
	switch lang {
	case rule.LanguageGo:
		return ref.Package == "errors" && ref.Owner == "" && ref.Name == "Join"
	case rule.LanguageRust:
		return ref.Name == "Ok" && (ref.Owner == "" || ref.Owner == rustResultType) && isRustStdResultPackage(ref.Package)
	default:
		return false
	}
}

func offendingCallLabel(c Call) string {
	switch c.Target.Resolution {
	case ResolutionDeclared:
		if c.Target.Owner != "" && c.Target.Name != "" {
			return c.Target.Owner + "." + c.Target.Name
		}
		if c.Target.Name != "" {
			return c.Target.Name
		}
		return c.Callee
	case ResolutionExternal:
		if c.Target.Package != "" && c.Target.Name != "" {
			return c.Target.Package + "." + c.Target.Name
		}
		if c.Target.Name != "" {
			return c.Target.Name
		}
		return c.Callee
	case ResolutionLocal, ResolutionUndetermined:
		return c.Callee
	default:
		return c.Callee
	}
}

func analyzeDispatchers(root locDecl, recorded vocab.Aggregate, idx contractIndex) ([]dispatcherInfo, error) {
	allowedEnsures := map[declIdentity]bool{}
	for _, inv := range recorded.Invariants {
		checks, err := idx.methodsNamed(root.decl.Name, ensureKey(inv.Key))
		if err != nil {
			return nil, err
		}
		for _, chk := range checks {
			allowedEnsures[declIdentity{file: chk.file.path, owner: chk.decl.Owner, name: chk.decl.Name}] = true
		}
	}
	var out []dispatcherInfo
	seen := map[declIdentity]bool{}
	for _, m := range idx.methodsOn(root.decl.Name) {
		if isTestFile(m.file.path) || !isInvariantDispatcherName(m.decl.Name, m.file.lang) {
			continue
		}
		id := declIdentity{file: m.file.path, owner: m.decl.Owner, name: m.decl.Name}
		if seen[id] {
			continue
		}
		seen[id] = true
		info := dispatcherInfo{
			decl:          m,
			pure:          true,
			calledEnsures: map[declIdentity]bool{},
		}
		if !m.file.resolvedCalls {
			info.pure = false
			info.impureCall = "unresolved calls"
			out = append(out, info)
			continue
		}
		for _, c := range m.file.calls {
			if c.Enclosing != m.decl.Name || c.EnclosingOwner != m.decl.Owner {
				continue
			}
			if c.Target.Resolution == ResolutionDeclared {
				targetID := declIdentity{file: c.Target.File, owner: c.Target.Owner, name: c.Target.Name}
				if allowedEnsures[targetID] {
					info.calledEnsures[targetID] = true
					continue
				}
				info.pure = false
				info.impureCall = offendingCallLabel(c)
				break
			}
			if isAllowedDispatcherGlue(m.file.lang, c.Target) {
				continue
			}
			info.pure = false
			info.impureCall = offendingCallLabel(c)
			break
		}
		out = append(out, info)
	}
	return out, nil
}

func opCallsInvariantDirectly(op locDecl, checks []locDecl, key string) bool {
	for _, c := range op.file.calls {
		if c.Enclosing != op.decl.Name || c.EnclosingOwner != op.decl.Owner || !methodSpelled(c.Callee, key, op.file.lang) {
			continue
		}
		for _, chk := range checks {
			if reachesCheck(op.file, c, chk) {
				return true
			}
		}
	}
	return false
}

func opCalledDispatchers(op locDecl, dispatchers []dispatcherInfo) []dispatcherInfo {
	if !op.file.resolvedCalls || len(dispatchers) == 0 {
		return nil
	}
	var out []dispatcherInfo
	seen := map[declIdentity]bool{}
	for _, c := range op.file.calls {
		if c.Enclosing != op.decl.Name || c.EnclosingOwner != op.decl.Owner || c.Target.Resolution != ResolutionDeclared {
			continue
		}
		for _, d := range dispatchers {
			if c.Target.File == d.decl.file.path && c.Target.Owner == d.decl.decl.Owner && c.Target.Name == d.decl.decl.Name {
				id := declIdentity{file: d.decl.file.path, owner: d.decl.decl.Owner, name: d.decl.decl.Name}
				if !seen[id] {
					seen[id] = true
					out = append(out, d)
				}
			}
		}
	}
	return out
}

func dispatcherCoversInvariant(called []dispatcherInfo, targetIDs map[declIdentity]bool) bool {
	for _, d := range called {
		if !d.pure {
			continue
		}
		for id := range targetIDs {
			if d.calledEnsures[id] {
				return true
			}
		}
	}
	return false
}

func pickUncoveredDispatcher(called []dispatcherInfo) dispatcherInfo {
	for _, d := range called {
		if d.pure {
			return d
		}
	}
	return called[0]
}

func checkInvariantEnforcedAtMutation(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, agg := range cc.ctx.Aggregates {
		ac := cc.aggregates[agg.Name]
		if len(agg.Invariants) == 0 || !ac.located() {
			continue
		}
		root := ac.root()
		ctors := ac.idx.constructors(root.decl.Name)
		cmds := ac.idx.commands(ac.recorded, root.decl.Name)
		dispatchers, err := analyzeDispatchers(root, ac.recorded, ac.idx)
		if err != nil {
			return nil, err
		}
		for _, inv := range agg.Invariants {
			key := ensureKey(inv.Key)
			checks, err := ac.idx.methodsNamed(root.decl.Name, key)
			if err != nil {
				return nil, err
			}
			if len(checks) == 0 {
				continue
			}
			targetIDs := make(map[declIdentity]bool, len(checks))
			for _, chk := range checks {
				targetIDs[declIdentity{file: chk.file.path, owner: chk.decl.Owner, name: chk.decl.Name}] = true
			}
			if len(ctors) == 0 {
				v, err := newViolation(r, subject, root.file.path, root.decl.StartLine,
					fmt.Sprintf("aggregate %s declares no constructor (%s), so invariant %s is not enforced when a %s is built", agg.Name, constructorShapes, inv.Key, agg.Name),
					fmt.Sprintf("declare a constructor for %s that calls %s", root.decl.Name, methodSpellings(ac.idx, key)))
				if err != nil {
					return nil, err
				}
				vs = append(vs, v)
			}
			for _, op := range append(append([]locDecl(nil), ctors...), cmds...) {
				if opCallsInvariantDirectly(op, checks, key) {
					continue
				}
				called := opCalledDispatchers(op, dispatchers)
				if dispatcherCoversInvariant(called, targetIDs) {
					continue
				}
				name, err := methodNameFor(key, op.file.lang)
				if err != nil {
					return nil, err
				}
				kind := "command"
				if isConstructor(op.decl, root.decl.Name, op.file.lang) {
					kind = "constructor"
				}
				msg := fmt.Sprintf("aggregate %s: %s %s does not call %s, so invariant %s is not enforced when it completes", agg.Name, kind, op.decl.Name, name, inv.Key)
				remedy := fmt.Sprintf("call %s from %s and fail the operation when it fails", name, op.decl.Name)
				if len(called) > 0 {
					d := pickUncoveredDispatcher(called)
					if !d.pure {
						msg = fmt.Sprintf("aggregate %s: %s %s calls %s, which is not a pure invariant dispatcher (calls %s), so invariant %s is not enforced when it completes", agg.Name, kind, op.decl.Name, d.decl.decl.Name, d.impureCall, inv.Key)
						remedy = fmt.Sprintf("keep %s limited to the root's own ensure methods (or call %s directly from %s)", d.decl.decl.Name, name, op.decl.Name)
					} else {
						msg = fmt.Sprintf("aggregate %s: %s %s calls %s, which does not call %s, so invariant %s is not enforced when it completes", agg.Name, kind, op.decl.Name, d.decl.decl.Name, name, inv.Key)
						remedy = fmt.Sprintf("call %s from %s (or directly from %s) and fail the operation when it fails", name, d.decl.decl.Name, op.decl.Name)
					}
				}
				v, err := newViolation(r, subject, op.file.path, op.decl.StartLine, msg, remedy)
				if err != nil {
					return nil, err
				}
				vs = append(vs, v)
			}
		}
	}
	return vs, nil
}

// checkAssertionChecked judges every recorded assertion against its
// owner, an aggregate's root or a domain service: the owner declares the
// operation the assertion names and the checking method, assert
// followed by the key, and the operation calls the check in its own
// body. An owner whose type is not located is left to
// aggregate/root-declared or domain_service/declared.
func checkAssertionChecked(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, agg := range cc.ctx.Aggregates {
		ac := cc.aggregates[agg.Name]
		if !ac.located() {
			continue
		}
		more, err := assertionsChecked(r, subject, assertionOwner{
			label: "aggregate " + agg.Name, holder: "the root", decl: ac.root(), idx: ac.idx,
		}, agg.Assertions)
		if err != nil {
			return nil, err
		}
		vs = append(vs, more...)
	}
	for _, s := range cc.ctx.Services {
		loc := cc.terms[s.Name]
		if len(s.Assertions) == 0 || !loc.located() {
			continue
		}
		decl := loc.decl()
		more, err := assertionsChecked(r, subject, assertionOwner{
			label: "service " + s.Name, holder: "the service", decl: decl, idx: cc.unitIdx(decl),
		}, s.Assertions)
		if err != nil {
			return nil, err
		}
		vs = append(vs, more...)
	}
	return vs, nil
}

// assertionOwner is the declared type that owns a set of assertions:
// an aggregate's root or a domain service. label names the owner in a
// finding, and holder names the declaring type in prose.
type assertionOwner struct {
	label  string
	holder string
	decl   locDecl
	idx    contractIndex
}

// assertionsChecked judges each assertion of one owner: the owner
// declares the operation and assert followed by the key, and the
// operation calls the check in its own body.
func assertionsChecked(r rule.Rule, subject rule.Subject, owner assertionOwner, assertions []vocab.Assertion) ([]Violation, error) {
	var vs []Violation
	name := owner.decl.decl.Name
	for _, as := range assertions {
		key := assertKey(as.Key)
		ops, err := owner.idx.methodsNamed(name, as.On)
		if err != nil {
			return nil, err
		}
		check, hasCheck, err := owner.idx.methodNamed(name, key)
		if err != nil {
			return nil, err
		}
		if len(ops) == 0 {
			v, err := newViolation(r, subject, owner.decl.file.path, owner.decl.decl.StartLine,
				fmt.Sprintf("%s: assertion %s constrains operation %s, which %s does not declare", owner.label, as.Key, as.On, owner.holder),
				fmt.Sprintf("declare %s on %s and call %s from it", methodSpellings(owner.idx, as.On), name, methodSpellings(owner.idx, key)))
			if err != nil {
				return nil, err
			}
			vs = append(vs, v)
		}
		if !hasCheck {
			v, err := newViolation(r, subject, owner.decl.file.path, owner.decl.decl.StartLine,
				fmt.Sprintf("%s: assertion %s names no checking method on %s; expected %s", owner.label, as.Key, owner.holder, methodSpellings(owner.idx, key)),
				fmt.Sprintf("declare %s on %s and call it from %s", methodSpellings(owner.idx, key), name, as.On))
			if err != nil {
				return nil, err
			}
			vs = append(vs, v)
		}
		if len(ops) == 0 || !hasCheck {
			continue
		}
		if operationCalls(ops, check, key) {
			continue
		}
		op := ops[len(ops)-1]
		v, err := newViolation(r, subject, op.file.path, op.decl.StartLine,
			fmt.Sprintf("%s: operation %s does not call %s, so assertion %s is not checked when it completes", owner.label, op.decl.Name, check.decl.Name, as.Key),
			fmt.Sprintf("call %s from %s and fail the operation when it fails", check.decl.Name, op.decl.Name))
		if err != nil {
			return nil, err
		}
		vs = append(vs, v)
	}
	return vs, nil
}

// operationCalls reports whether one declaration of an operation calls
// the owner's checking method inside its own body: a call whose
// enclosing method is the operation on the operation's own type, never
// one in a same-named method of another type. Overloads of the
// operation are one operation, so a call in any of them counts.
func operationCalls(ops []locDecl, check locDecl, key string) bool {
	for _, op := range ops {
		for _, c := range op.file.calls {
			if c.Enclosing == op.decl.Name && c.EnclosingOwner == op.decl.Owner && methodSpelled(c.Callee, key, op.file.lang) && reachesCheck(op.file, c, check) {
				return true
			}
		}
	}
	return false
}

// reachesCheck reports whether a call spelled as the check reaches it.
// A call the language's resolution followed counts only when it reaches
// the owner's checking method itself, never a collaborator's method of
// the same name; a call resolution did not follow keeps the name match.
func reachesCheck(f fileFacts, c Call, check locDecl) bool {
	if !f.resolvedCalls {
		return true
	}
	switch c.Target.Resolution {
	case ResolutionDeclared:
		return c.Target.File == check.file.path && c.Target.Owner == check.decl.Owner && c.Target.Name == check.decl.Name
	case ResolutionExternal, ResolutionLocal:
		return false
	default:
		return true
	}
}

func checkSpecificationSatisfaction(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, s := range cc.ctx.Specifications {
		loc := cc.terms[s.Name]
		more, err := cc.locationViolations(r, subject, "specification", s.Name, s.Line, loc, "type",
			fmt.Sprintf("declare a type %s carrying SatisfiedBy, satisfiedBy, satisfied_by, or is_satisfied_by", s.Name))
		if err != nil {
			return nil, err
		}
		vs = append(vs, more...)
		if !loc.located() {
			continue
		}
		decl := loc.decl()
		if hasSatisfaction(cc.unitIdx(decl), decl.decl.Name) {
			continue
		}
		v, err := newViolation(r, subject, decl.file.path, decl.decl.StartLine,
			fmt.Sprintf("specification %s declares no satisfaction method", s.Name),
			fmt.Sprintf("declare SatisfiedBy, satisfiedBy, satisfied_by, or is_satisfied_by on %s", decl.decl.Name))
		if err != nil {
			return nil, err
		}
		vs = append(vs, v)
	}
	return vs, nil
}

func hasSatisfaction(idx contractIndex, typeName string) bool {
	for _, m := range idx.methodsOn(typeName) {
		if isSatisfaction(m.decl.Name) {
			return true
		}
	}
	return false
}

// isSatisfaction reports whether a method name is a specification's
// satisfaction method in any published language.
func isSatisfaction(name string) bool {
	switch name {
	case "SatisfiedBy", "satisfiedBy", "satisfied_by", "is_satisfied_by":
		return true
	}
	return false
}

func checkAggregateProtectsInvariant(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, agg := range cc.ctx.Aggregates {
		if len(agg.Invariants) > 0 {
			continue
		}
		file, line := cc.recordAnchor(agg.Line)
		v, err := newViolation(r, subject, file, line,
			fmt.Sprintf("aggregate %s of context %s records no invariant; a boundary drawn around nothing that must stay consistent is not yet justified", agg.Name, cc.ctx.Name),
			fmt.Sprintf("record what %s keeps consistent under invariants, or record it as a value object", agg.Name))
		if err != nil {
			return nil, err
		}
		vs = append(vs, v)
	}
	return vs, nil
}

func checkAggregateRootDeclared(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, agg := range cc.ctx.Aggregates {
		ac := cc.aggregates[agg.Name]
		if ac.located() {
			continue
		}
		file, line := cc.recordAnchor(agg.Line)
		if len(ac.candidates) > 1 {
			v, err := newViolation(r, subject, file, line,
				fmt.Sprintf("aggregate %s of context %s has %d candidate roots in %s (%s), and nothing tells which is the model's", agg.Name, cc.ctx.Name, len(ac.candidates), cc.searched(), candidateList(ac.candidates)),
				cc.narrowRemedy())
			if err != nil {
				return nil, err
			}
			vs = append(vs, v)
			continue
		}
		v, err := newViolation(r, subject, file, line,
			fmt.Sprintf("aggregate %s of context %s has no root: no type %s is declared in %s", agg.Name, cc.ctx.Name, agg.Name, cc.searched()),
			fmt.Sprintf("declare the root type %s (a struct in Go, a struct or enum in Rust, a class in TypeScript or Python)", agg.Name))
		if err != nil {
			return nil, err
		}
		vs = append(vs, v)
	}
	return vs, nil
}

func checkAggregateInvariantsOnRoot(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, agg := range cc.ctx.Aggregates {
		ac := cc.aggregates[agg.Name]
		if !ac.located() {
			continue
		}
		root := ac.root()
		for _, inv := range agg.Invariants {
			key := ensureKey(inv.Key)
			_, declared, err := ac.idx.methodNamed(root.decl.Name, key)
			if err != nil {
				return nil, err
			}
			if declared {
				continue
			}
			v, err := newViolation(r, subject, root.file.path, root.decl.StartLine,
				fmt.Sprintf("aggregate %s: invariant %s is not enforced by a method of the root; expected %s", agg.Name, inv.Key, methodSpellings(ac.idx, key)),
				fmt.Sprintf("declare %s on %s, returning the failure, and call it from every constructor and command", methodSpellings(ac.idx, key), root.decl.Name))
			if err != nil {
				return nil, err
			}
			vs = append(vs, v)
		}
	}
	return vs, nil
}

func checkAggregateNoSetters(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, agg := range cc.ctx.Aggregates {
		ac := cc.aggregates[agg.Name]
		if !ac.located() {
			continue
		}
		more, err := setterViolations(r, subject, cc, ac.root(), "aggregate root", agg.Name, "a change of state is a command named for what it does")
		if err != nil {
			return nil, err
		}
		vs = append(vs, more...)
	}
	return vs, nil
}

// checkReferencesByIdentity reports every constructor and command of a
// root that takes or returns the root of another aggregate, anywhere
// in the recorded domain. In the aggregate's own unit the other root
// is named bare; from another Go package it is named through the
// package the file imports; from another TypeScript or Python module
// it is named bare in a file importing that module.
func checkReferencesByIdentity(r rule.Rule, subject rule.Subject, cc contextCode, code domainCode) ([]Violation, error) {
	var vs []Violation
	for _, agg := range cc.ctx.Aggregates {
		ac := cc.aggregates[agg.Name]
		if !ac.located() {
			continue
		}
		root := ac.root()
		ops := append(ac.idx.constructors(root.decl.Name), ac.idx.commands(agg, root.decl.Name)...)
		for _, op := range ops {
			for _, other := range code.roots {
				if other.root.file.path == root.file.path && other.root.decl.StartLine == root.decl.StartLine {
					continue
				}
				text, result, found := cc.rootReference(op, root, other)
				if !found {
					continue
				}
				kind, verb := "command", "takes"
				if isConstructor(op.decl, root.decl.Name, op.file.lang) {
					kind = "constructor"
				}
				if result {
					verb = "returns"
				}
				v, err := newViolation(r, subject, op.file.path, op.decl.StartLine,
					fmt.Sprintf("aggregate %s: %s %s %s %s, the root of aggregate %s; what one aggregate needs of another it receives as an identity or a value", agg.Name, kind, op.decl.Name, verb, text, other.agg.Name),
					fmt.Sprintf("pass %s's identity (%s) or a value into %s instead of its root", other.agg.Name, other.agg.Identity, agg.Name))
				if err != nil {
					return nil, err
				}
				vs = append(vs, v)
			}
		}
	}
	return vs, nil
}

// rootReference finds the parameter or result of an operation that
// names another aggregate's root, returning its type text and whether
// it is a result.
func (cc contextCode) rootReference(op, root locDecl, other aggregateRoot) (string, bool, bool) {
	qualifier := ""
	if path.Dir(op.file.path) != other.unit {
		if !cc.importsUnit(op.file.path, other.unit) {
			return "", false, false
		}
		if op.file.lang == rule.LanguageGo {
			qualifier = other.root.file.pkg
		}
	}
	if qualifier == "" && other.root.decl.Name == root.decl.Name {
		// Two roots of one name: a bare token in this file is this
		// file's own root, and the other cannot be told apart from it
		// without the import's binding.
		return "", false, false
	}
	for _, p := range op.decl.Params {
		if mentionsType(p.Type, qualifier, other.root.decl.Name) {
			return p.Type, false, true
		}
	}
	for _, res := range op.decl.Results {
		if mentionsType(res, qualifier, other.root.decl.Name) {
			return res, true, true
		}
	}
	return "", false, false
}

func checkEventDeclared(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, e := range cc.ctx.Events {
		more, err := cc.locationViolations(r, subject, "event", e.Name, e.Line, cc.terms[e.Name], "type",
			fmt.Sprintf("declare a type %s, or remove %s from the recorded language", e.Name, e.Name))
		if err != nil {
			return nil, err
		}
		vs = append(vs, more...)
	}
	return vs, nil
}

func checkEventNoSetters(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, e := range cc.ctx.Events {
		loc := cc.terms[e.Name]
		if !loc.located() {
			continue
		}
		more, err := setterViolations(r, subject, cc, loc.decl(), "event", e.Name, "a record of the past is not edited")
		if err != nil {
			return nil, err
		}
		vs = append(vs, more...)
	}
	return vs, nil
}

func checkServiceDeclared(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, s := range cc.ctx.Services {
		more, err := cc.locationViolations(r, subject, "service", s.Name, s.Line, cc.terms[s.Name], "type",
			fmt.Sprintf("declare a type %s, or remove %s from the recorded language", s.Name, s.Name))
		if err != nil {
			return nil, err
		}
		vs = append(vs, more...)
	}
	return vs, nil
}

func checkServiceRecordsAssertion(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, s := range cc.ctx.Services {
		if len(s.Assertions) > 0 {
			continue
		}
		file, line := cc.recordAnchor(s.Line)
		v, err := newViolation(r, subject, file, line,
			fmt.Sprintf("domain service %s of context %s records no assertion: what does its operation guarantee?", s.Name, cc.ctx.Name),
			fmt.Sprintf("record the guarantee in the domain expert's words, through the domain-librarian skill: arclint domain define assertion <key> --owner %s --on <operation> --statement \"<the guarantee>\" --context %s", s.Name, cc.ctx.Name))
		if err != nil {
			return nil, err
		}
		vs = append(vs, v)
	}
	return vs, nil
}

// checkUseCaseChangesOneAggregate reports a recorded use case that
// changes more than one aggregate. It reads only the recording.
func checkUseCaseChangesOneAggregate(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, u := range cc.ctx.UseCases {
		if len(u.Changes) < 2 {
			continue
		}
		file, line := cc.recordAnchor(u.Line)
		v, err := newViolation(r, subject, file, line,
			fmt.Sprintf("use case %s of context %s changes %d aggregates (%s) in one run; one transaction changes one aggregate", u.Name, cc.ctx.Name, len(u.Changes), strings.Join(u.Changes, ", ")),
			fmt.Sprintf("ask whether the rule that joins %s must hold at every instant: if not, change one aggregate here and bring the others up to date in their own use cases; if it must, it is one aggregate's invariant", strings.Join(u.Changes, " and ")))
		if err != nil {
			return nil, err
		}
		vs = append(vs, v)
	}
	return vs, nil
}

// checkUseCaseAggregatesHaveRepositories reports an aggregate that a
// recorded use case changes or reads but that records no repository. It
// reads only the recording.
func checkUseCaseAggregatesHaveRepositories(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, u := range cc.ctx.UseCases {
		for _, name := range u.Uses() {
			agg, ok := cc.ctx.Aggregate(name)
			if !ok || agg.Repository != "" {
				continue
			}
			file, line := cc.recordAnchor(u.Line)
			v, err := newViolation(r, subject, file, line,
				fmt.Sprintf("use case %s of context %s loads aggregate %s, which records no repository", u.Name, cc.ctx.Name, name),
				fmt.Sprintf("record the repository of %s: arclint domain define aggregate %s --repository <name> --context %s", name, name, cc.ctx.Name))
			if err != nil {
				return nil, err
			}
			vs = append(vs, v)
		}
	}
	return vs, nil
}

func checkRepositoryDeclared(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, agg := range cc.ctx.Aggregates {
		if agg.Repository == "" {
			continue
		}
		loc := cc.terms[agg.Repository]
		more, err := cc.locationViolations(r, subject, "repository", agg.Repository, agg.Line, loc, "type",
			fmt.Sprintf("declare %s as an interface (a class in a language without interfaces)", agg.Repository))
		if err != nil {
			return nil, err
		}
		vs = append(vs, more...)
		if !loc.located() {
			continue
		}
		decl := loc.decl()
		if repositoryKind(decl.decl.Kind, decl.file.lang) {
			continue
		}
		v, err := newViolation(r, subject, decl.file.path, decl.decl.StartLine,
			fmt.Sprintf("repository %s of aggregate %s is declared as a %s; by ArcLint's own convention, which no cited source states, a repository is an interface the model owns and the outside implements", agg.Repository, agg.Name, decl.decl.Kind),
			fmt.Sprintf("declare %s as an interface (a class in a language without interfaces)", decl.decl.Name))
		if err != nil {
			return nil, err
		}
		vs = append(vs, v)
	}
	return vs, nil
}

// repositoryKind reports whether a declaration kind can be a repository
// in a language: an interface, or a class where the language declares
// abstractions as classes.
func repositoryKind(kind string, lang rule.Language) bool {
	switch lang {
	case rule.LanguageGo, rule.LanguageRust:
		return kind == declKindInterface
	case rule.LanguageTypeScript:
		return kind == declKindInterface || kind == declKindClass
	case rule.LanguagePython:
		return kind == declKindClass
	}
	return kind == declKindInterface || kind == declKindClass
}

func checkFactoryDeclared(r rule.Rule, subject rule.Subject, cc contextCode, _ domainCode) ([]Violation, error) {
	var vs []Violation
	for _, agg := range cc.ctx.Aggregates {
		if agg.Factory == "" {
			continue
		}
		more, err := cc.locationViolations(r, subject, "factory", agg.Factory, agg.Line, cc.terms[agg.Factory], "type or function",
			fmt.Sprintf("declare %s as a type or a function that returns %s", agg.Factory, agg.Name))
		if err != nil {
			return nil, err
		}
		vs = append(vs, more...)
	}
	return vs, nil
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}
