package application_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/baseline"
	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/distribution"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// fixture builds one configured repository: zone "m" with a
// snake_case naming Rule, observed with the given file paths.
func fixture(t *testing.T, paths ...string) (rule.Configured, conformance.Observations) {
	t.Helper()
	glob, err := rule.NewGlob("m/**")
	if err != nil {
		t.Fatalf("NewGlob: %v", err)
	}
	zone, err := rule.NewZone("m", "test zone", []rule.Glob{glob})
	if err != nil {
		t.Fatalf("NewZone: %v", err)
	}
	snake, err := rule.NewCaseSpec("snake_case")
	if err != nil {
		t.Fatalf("NewCaseSpec: %v", err)
	}
	scope, err := rule.ZoneScope([]rule.ZoneName{"m"})
	if err != nil {
		t.Fatalf("ZoneScope: %v", err)
	}
	r, err := rule.New(rule.Spec{
		ID:     "t/p:m/snake",
		Type:   rule.TypeNaming,
		Params: rule.NamingParams{Case: snake},
		Scope:  scope,
	})
	if err != nil {
		t.Fatalf("rule.New: %v", err)
	}
	files := make([]conformance.ObservedFile, 0, len(paths))
	for _, p := range paths {
		files = append(files, conformance.ObservedFile{Path: p})
	}
	obs, err := conformance.NewObservations(files, nil)
	if err != nil {
		t.Fatalf("NewObservations: %v", err)
	}
	cfg := rule.Configured{
		Rules:     []rule.Rule{r},
		Zones:     []rule.Zone{zone},
		Languages: []rule.Language{rule.LanguageGo},
	}
	return cfg, obs
}

type fakeRepository struct {
	cfg rule.Configured
}

func (f fakeRepository) ConfiguredRules() (rule.Configured, error) { return f.cfg, nil }

type fakeObservations struct {
	calls     int
	obs       conformance.Observations
	languages []rule.Language
	facts     []rule.Fact
	// referencesFor is the selection the last observation passed.
	referencesFor func(string) bool
	// namedTests are the test files the last observation was asked to
	// read for verified_by.
	namedTests []string
}

func (f *fakeObservations) Observe(languages []rule.Language, scan rule.Scan, facts []rule.Fact, referencesFor func(string) bool, namedTests []string) (conformance.Observations, error) {
	f.calls++
	f.languages = languages
	f.facts = facts
	f.referencesFor = referencesFor
	f.namedTests = namedTests
	return f.obs, nil
}

type fakeBaselineSource struct {
	snapshot baseline.Snapshot
	present  bool
	loads    int
}

func (f *fakeBaselineSource) Load() (baseline.Snapshot, bool, error) {
	f.loads++
	return f.snapshot, f.present, nil
}

type fakeBaselineOutput struct {
	written []baseline.Snapshot
}

func (f *fakeBaselineOutput) Write(s baseline.Snapshot) error {
	f.written = append(f.written, s)
	return nil
}

// testRecording is the DomainRecording the application tests use. It is
// deliberately not the default, so a use case that names the default
// file instead of the project's fails.
var testRecording = mustRecording("docs/model.arclint.yaml")

func mustRecording(file string) vocab.DomainRecording {
	recording, err := vocab.NewDomainRecording(file)
	if err != nil {
		panic(err)
	}
	return recording
}

// fakeKnowledge is an in-memory vocab.Repository for application tests.
type fakeKnowledge struct {
	lang  vocab.UbiquitousLanguage
	found bool
	err   error
	saves int
	last  vocab.UbiquitousLanguage
}

func (f *fakeKnowledge) Recording() vocab.DomainRecording { return testRecording }

func (f *fakeKnowledge) RecordedLanguage() (vocab.UbiquitousLanguage, bool, error) {
	if f.err != nil {
		return vocab.UbiquitousLanguage{}, false, f.err
	}
	lang := f.lang
	lang.Recording = testRecording
	return lang, f.found, nil
}

func (f *fakeKnowledge) Record(lang vocab.UbiquitousLanguage) error {
	f.saves++
	f.last = lang
	f.lang = lang
	f.found = true
	return nil
}

func emptyKnowledge() *fakeKnowledge { return &fakeKnowledge{} }

func newAssess(t *testing.T, cfg rule.Configured, obs conformance.Observations,
	baselines *fakeBaselineSource,
) application.AssessConformance {
	t.Helper()
	uc, err := application.NewAssessConformance(fakeRepository{cfg}, &fakeObservations{obs: obs}, baselines, nil, emptyKnowledge())
	if err != nil {
		t.Fatalf("NewAssessConformance: %v", err)
	}
	return uc
}

func TestAssessConformanceRequestsDeclaredFacts(t *testing.T) {
	cfg, obs := fixture(t, "m/ok.go")
	observations := &fakeObservations{obs: obs}
	uc, err := application.NewAssessConformance(fakeRepository{cfg}, observations, &fakeBaselineSource{}, nil, emptyKnowledge())
	if err != nil {
		t.Fatalf("NewAssessConformance: %v", err)
	}
	if _, err := uc.Execute(application.AssessConformanceRequest{}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	// The fixture's naming Rule declares file_tree facts and nothing
	// else: observation must be asked for exactly that.
	if len(observations.facts) != 1 || observations.facts[0] != rule.FactFileTree {
		t.Errorf("requested facts = %v, want exactly [file_tree]", observations.facts)
	}
}

func TestListRulesSummarizes(t *testing.T) {
	cfg, _ := fixture(t, "m/ok.go")
	disablement, err := rule.NewDisablement("retired")
	if err != nil {
		t.Fatalf("NewDisablement: %v", err)
	}
	cfg.Rules[0] = cfg.Rules[0].Disable(disablement)
	uc, err := application.NewListRules(fakeRepository{cfg})
	if err != nil {
		t.Fatalf("NewListRules: %v", err)
	}
	rows, err := uc.Execute()
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	row := rows[0]
	if row.ID != "t/p:m/snake" || row.Type != "naming" || row.Severity != "error" {
		t.Errorf("row = %+v", row)
	}
	if !strings.Contains(row.Proposition, "snake_case") {
		t.Errorf("proposition %q lacks the case vocabulary", row.Proposition)
	}
	if row.Rationale != "" || row.Text() != row.Proposition {
		t.Errorf("an unauthored rationale must remain absent: %+v", row)
	}
	if !row.Disabled || row.DisabledReason != "retired" {
		t.Errorf("disablement not surfaced: %+v", row)
	}
}

func TestAssessConformanceAppliesBaseline(t *testing.T) {
	cfg, obs := fixture(t, "m/BadName.go", "m/ok.go")

	baselines := &fakeBaselineSource{}
	uc := newAssess(t, cfg, obs, baselines)
	first, err := uc.Execute(application.AssessConformanceRequest{})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(first.ActiveViolations()) != 1 || !first.HasErrors() {
		t.Fatalf("expected one gating violation, got %d", len(first.ActiveViolations()))
	}

	snapshot, err := baseline.Capture(first, "")
	if err != nil {
		t.Fatalf("Capture: %v", err)
	}
	covered := newAssess(t, cfg, obs, &fakeBaselineSource{snapshot: snapshot, present: true})
	second, err := covered.Execute(application.AssessConformanceRequest{})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(second.ActiveViolations()) != 0 || len(second.BaselinedViolations()) != 1 || second.HasErrors() {
		t.Errorf("baseline not applied: active %d baselined %d",
			len(second.ActiveViolations()), len(second.BaselinedViolations()))
	}

	if _, err := uc.Execute(application.AssessConformanceRequest{SkipBaseline: true}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if baselines.loads != 1 {
		t.Errorf("baseline loads = %d; SkipBaseline must not consult the source", baselines.loads)
	}
}

func TestAssessConformanceSurfacesStaleBaseline(t *testing.T) {
	cfg, obs := fixture(t, "m/BadName.go", "m/ok.go")
	before, err := newAssess(t, cfg, obs, &fakeBaselineSource{}).
		Execute(application.AssessConformanceRequest{})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	snapshot, err := baseline.Capture(before, "")
	if err != nil {
		t.Fatalf("Capture: %v", err)
	}
	fixedCfg, fixedObs := fixture(t, "m/good_name.go", "m/ok.go")
	after, err := newAssess(t, fixedCfg, fixedObs, &fakeBaselineSource{snapshot: snapshot, present: true}).
		Execute(application.AssessConformanceRequest{})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	found := false
	for _, d := range after.Diagnostics() {
		if d.Kind() == conformance.DiagnosticCoverage && strings.Contains(d.Message(), "no longer occur") {
			found = true
		}
	}
	if !found {
		t.Errorf("stale baseline entries must surface as a coverage diagnostic")
	}
}

func TestCaptureBaselinePersistsSnapshot(t *testing.T) {
	cfg, obs := fixture(t, "m/BadName.go", "m/ok.go")
	output := &fakeBaselineOutput{}
	assess := newAssess(t, cfg, obs, &fakeBaselineSource{})
	uc, err := application.NewCaptureBaseline(assess, output)
	if err != nil {
		t.Fatalf("NewCaptureBaseline: %v", err)
	}
	result, err := uc.Execute()
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if result.Findings != 1 || result.Rules != 1 {
		t.Errorf("result = %+v, want 1 finding from 1 rule", result)
	}
	if len(output.written) != 1 {
		t.Fatalf("snapshots written = %d, want 1", len(output.written))
	}
	if got := len(output.written[0].Entries()); got != 1 {
		t.Errorf("persisted entries = %d, want 1", got)
	}
}

func TestShowRule(t *testing.T) {
	cfg, _ := fixture(t, "m/ok.go")
	glob, err := rule.NewGlob("m/legacy/**")
	if err != nil {
		t.Fatalf("NewGlob: %v", err)
	}
	exclusion, err := rule.NewExclusion([]rule.Glob{glob}, nil, "adopted as-is")
	if err != nil {
		t.Fatalf("NewExclusion: %v", err)
	}
	cfg.Rules[0], err = cfg.Rules[0].Exclude(exclusion)
	if err != nil {
		t.Fatal(err)
	}

	show, err := application.NewShowRule(fakeRepository{cfg})
	if err != nil {
		t.Fatalf("NewShowRule: %v", err)
	}
	detail, err := show.Execute("t/p:m/snake")
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if detail.Summary.ID != "t/p:m/snake" || len(detail.Zones) != 1 || detail.Zones[0] != "m" {
		t.Errorf("detail = %+v", detail)
	}
	if detail.Summary.Proposition != cfg.Rules[0].Proposition() || !strings.Contains(detail.Summary.Proposition, "snake_case") {
		t.Errorf("proposition = %q", detail.Summary.Proposition)
	}
	if len(detail.Exclusions) != 1 || detail.Exclusions[0].Reason != "adopted as-is" {
		t.Errorf("exclusions = %+v", detail.Exclusions)
	}
	if !strings.Contains(detail.Schema, "rule type naming") {
		t.Errorf("schema description missing: %q", detail.Schema)
	}
	if _, err := show.Execute("t/p:m/ghost"); err == nil {
		t.Errorf("unknown rule id must be an error")
	}
}

func TestShowRuleSeparatesRationaleFromProposition(t *testing.T) {
	cfg, _ := fixture(t, "m/ok.go")
	prior := cfg.Rules[0]
	r, err := rule.New(rule.Spec{
		ID: prior.ID().Qualified(), Constraint: prior.Constraint(),
		Scope:     prior.Scope(),
		Rationale: "Keep filenames predictable for contributors.",
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg.Rules[0] = r
	show, err := application.NewShowRule(fakeRepository{cfg})
	if err != nil {
		t.Fatal(err)
	}
	detail, err := show.Execute(r.ID().Qualified())
	if err != nil {
		t.Fatal(err)
	}
	summary := detail.Summary
	if summary.Proposition != prior.Proposition() || summary.Rationale != "Keep filenames predictable for contributors." {
		t.Fatalf("constraint and explanation must remain separate: %+v", summary)
	}
	if summary.Text() != summary.Rationale {
		t.Fatalf("compact summary lost authored explanation: %+v", summary)
	}
}

func TestRefreshBaselineDropsStaleEntries(t *testing.T) {
	brokenCfg, brokenObs := fixture(t, "m/BadName.go", "m/ok.go")
	before, err := newAssess(t, brokenCfg, brokenObs, &fakeBaselineSource{}).
		Execute(application.AssessConformanceRequest{SkipBaseline: true})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	snapshot, err := baseline.Capture(before, "")
	if err != nil {
		t.Fatalf("Capture: %v", err)
	}

	fixedCfg, fixedObs := fixture(t, "m/good_name.go", "m/ok.go")
	source := &fakeBaselineSource{snapshot: snapshot, present: true}
	output := &fakeBaselineOutput{}
	refresh, err := application.NewRefreshBaseline(
		newAssess(t, fixedCfg, fixedObs, source), source, output)
	if err != nil {
		t.Fatalf("NewRefreshBaseline: %v", err)
	}
	result, err := refresh.Execute()
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if result.RemovedStale != 1 || result.Findings != 0 {
		t.Errorf("result = %+v, want the stale finding dropped and none re-adopted", result)
	}
	if len(output.written) != 1 || len(output.written[0].Entries()) != 0 {
		t.Errorf("replacement snapshot = %+v, want empty", output.written)
	}

	missing, err := application.NewRefreshBaseline(
		newAssess(t, fixedCfg, fixedObs, &fakeBaselineSource{}), &fakeBaselineSource{}, output)
	if err != nil {
		t.Fatalf("NewRefreshBaseline: %v", err)
	}
	if _, err := missing.Execute(); err == nil {
		t.Errorf("refreshing a nonexistent baseline must be an error, never an implicit capture")
	}
}

// fakePatternSource serves Patterns as one source kind; each Pattern
// travels with a synthetic pattern.yaml so its Digest is defined.
type fakePatternSource struct {
	kind     distribution.SourceKind
	authored bool
	patterns []rule.Pattern
}

func (f fakePatternSource) Available() ([]distribution.Available, error) {
	kind := f.kind
	if kind == "" {
		kind = distribution.SourceEmbedded
	}
	out := make([]distribution.Available, 0, len(f.patterns))
	for _, p := range f.patterns {
		a, err := availableFixture(kind, f.authored, p, "pattern: "+p.Reference().String()+"\n")
		if err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, nil
}

// availableFixture pairs a Pattern with one pattern.yaml of the given
// content.
func availableFixture(kind distribution.SourceKind, authored bool, p rule.Pattern, document string) (distribution.Available, error) {
	f, err := distribution.NewPatternFile(distribution.PatternFileName, []byte(document))
	if err != nil {
		return distribution.Available{}, err
	}
	v, err := distribution.Vendor(p.Reference(), []distribution.PatternFile{f})
	if err != nil {
		return distribution.Available{}, err
	}
	return distribution.NewAvailable(kind, p, v, authored)
}

func TestListPatternsSummarizes(t *testing.T) {
	p := patternFixture(t, "1.2.3")
	uc, err := application.NewListPatterns(nil, fakePatternSource{patterns: []rule.Pattern{p}})
	if err != nil {
		t.Fatalf("NewListPatterns: %v", err)
	}
	rows, err := uc.Execute()
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	want := application.PatternSummary{
		Namespace: "arclint", Name: "ddd-flat", Version: "1.2.3",
		Source:        distribution.SourceEmbedded,
		Documentation: "https://example.test/ddd-flat",
		Rules:         1, Extensions: 0, Coverage: []string{"go"},
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %+v", rows)
	}
	got := rows[0]
	if got.Digest == "" || !strings.HasPrefix(got.Digest, "sha256:") {
		t.Errorf("digest = %q", got.Digest)
	}
	got.Digest = ""
	if got.Namespace != want.Namespace || got.Name != want.Name || got.Version != want.Version ||
		got.Source != want.Source || got.Vendored || got.Authored || got.Documentation != want.Documentation ||
		got.Rules != want.Rules || got.Extensions != want.Extensions ||
		len(got.Coverage) != 1 || got.Coverage[0] != "go" {
		t.Errorf("row = %+v, want %+v", got, want)
	}
	if _, err := uc.Remote("file:///nowhere"); err == nil {
		t.Error("remote listing without a registry client must fail")
	}
	if _, err := application.NewListPatterns(nil); err == nil {
		t.Error("no source must be rejected")
	}
}

// The check asks the observation source to read the test files the
// recorded language names under verified_by, whatever the scan leaves
// out.
func TestAssessConformanceAsksForTheNamedTestFiles(t *testing.T) {
	cfg, obs := fixture(t, "m/ok.go")
	builtIn, err := rule.BuiltIn()
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range builtIn {
		if r.ID().Qualified() == "assertion/verifying-tests-declared" {
			cfg.Rules = append(cfg.Rules, r)
		}
	}
	lang, err := vocab.NewUbiquitousLanguage("p", "", []vocab.BoundedContext{{
		Name: "pricing", Definition: "d",
		Services: []vocab.DomainService{{Name: "Pricing", Definition: "d", Assertions: []vocab.Assertion{
			{Key: "capped", On: "Price", Statement: "s", VerifiedBy: []string{"m/price_test.go:TestCapped"}},
		}}},
	}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	observations := &fakeObservations{obs: obs}
	uc, err := application.NewAssessConformance(fakeRepository{cfg}, observations, &fakeBaselineSource{}, nil, &fakeKnowledge{lang: lang, found: true})
	if err != nil {
		t.Fatalf("NewAssessConformance: %v", err)
	}
	if _, err := uc.Execute(application.AssessConformanceRequest{}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := observations.namedTests; len(got) != 1 || got[0] != "m/price_test.go" {
		t.Errorf("named test files = %v, want m/price_test.go", got)
	}

	// A check that runs no Rule judging tests reads no named file.
	if _, err := uc.Execute(application.AssessConformanceRequest{Exclude: []string{"assertion/verifying-tests-declared"}}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := observations.namedTests; len(got) != 0 {
		t.Errorf("named test files without the rule judging tests = %v, want none", got)
	}
}

type stubExtensionEvaluator struct {
	facts map[string][]rule.Fact
}

func (s stubExtensionEvaluator) RequestedFacts(extension string) (conformance.ExtensionFactRequest, error) {
	requested, ok := s.facts[extension]
	if !ok {
		return conformance.DefaultExtensionFacts(), nil
	}
	return conformance.RequestedExtensionFacts(requested), nil
}

func (s stubExtensionEvaluator) Evaluate(string, map[string]any, rule.TimeLimit, conformance.Facts, vocab.UbiquitousLanguage) (conformance.ExtensionRun, error) {
	return conformance.ExtensionRun{}, nil
}

func TestAssessConformanceAndShowRuleUseDeclaredExtensionFacts(t *testing.T) {
	glob, err := rule.NewGlob("m/**")
	if err != nil {
		t.Fatal(err)
	}
	zone, err := rule.NewZone("m", "test zone", []rule.Glob{glob})
	if err != nil {
		t.Fatal(err)
	}
	scope, err := rule.ZoneScope([]rule.ZoneName{"m"})
	if err != nil {
		t.Fatal(err)
	}
	narrowRule, err := rule.New(rule.Spec{
		ID: "m/narrow", Type: rule.TypeExtension, Params: rule.ExtensionParams{Uses: "imports-only"}, Scope: scope,
	})
	if err != nil {
		t.Fatal(err)
	}
	defaultRule, err := rule.New(rule.Spec{
		ID: "m/default", Type: rule.TypeExtension, Params: rule.ExtensionParams{Uses: "all-facts"}, Scope: scope,
	})
	if err != nil {
		t.Fatal(err)
	}
	obs, err := conformance.NewObservations([]conformance.ObservedFile{{Path: "m/ok.go"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ext := stubExtensionEvaluator{facts: map[string][]rule.Fact{
		"imports-only": {rule.FactFileTree, rule.FactImports},
	}}

	narrowCfg := rule.Configured{Rules: []rule.Rule{narrowRule}, Zones: []rule.Zone{zone}, Languages: []rule.Language{rule.LanguageGo}}
	narrowObs := &fakeObservations{obs: obs}
	assessNarrow, err := application.NewAssessConformance(fakeRepository{narrowCfg}, narrowObs, &fakeBaselineSource{}, ext, emptyKnowledge())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := assessNarrow.Execute(application.AssessConformanceRequest{}); err != nil {
		t.Fatalf("Execute narrow: %v", err)
	}
	wantNarrow := []rule.Fact{rule.FactFileTree, rule.FactImports}
	if !reflect.DeepEqual(narrowObs.facts, wantNarrow) {
		t.Errorf("narrow extension Stage 1 facts = %v, want %v", narrowObs.facts, wantNarrow)
	}

	defaultCfg := rule.Configured{Rules: []rule.Rule{defaultRule}, Zones: []rule.Zone{zone}, Languages: []rule.Language{rule.LanguageGo}}
	defaultObs := &fakeObservations{obs: obs}
	assessDefault, err := application.NewAssessConformance(fakeRepository{defaultCfg}, defaultObs, &fakeBaselineSource{}, ext, emptyKnowledge())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := assessDefault.Execute(application.AssessConformanceRequest{}); err != nil {
		t.Fatalf("Execute default: %v", err)
	}
	if len(defaultObs.facts) != len(rule.Facts()) {
		t.Errorf("omitted facts should request all 6 classes, got %v", defaultObs.facts)
	}

	bothCfg := rule.Configured{Rules: []rule.Rule{narrowRule, defaultRule}, Zones: []rule.Zone{zone}, Languages: []rule.Language{rule.LanguageGo}}
	show, err := application.NewShowRule(fakeRepository{bothCfg})
	if err != nil {
		t.Fatal(err)
	}
	show = show.WithExtensionFacts(ext)
	narrowDetail, err := show.Execute("m/narrow")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(narrowDetail.Facts, []string{"file_tree", "imports"}) {
		t.Errorf("ShowRule m/narrow facts = %v, want [file_tree imports]", narrowDetail.Facts)
	}
	defaultDetail, err := show.Execute("m/default")
	if err != nil {
		t.Fatal(err)
	}
	if len(defaultDetail.Facts) != len(rule.Facts()) {
		t.Errorf("ShowRule m/default facts = %v, want all 6", defaultDetail.Facts)
	}
}
