package application_test

import (
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/rule"
)

func contextFixture(t *testing.T) rule.Configured {
	t.Helper()
	cfg, _ := fixture(t, "m/ok.go")
	emptyAllow, err := rule.NewAllowList()
	if err != nil {
		t.Fatalf("NewAllowList: %v", err)
	}
	scope, err := rule.ZoneScope([]rule.ZoneName{"m"})
	if err != nil {
		t.Fatalf("ZoneScope: %v", err)
	}
	consumes, err := rule.New(rule.Spec{
		ID:     "t/p:m/imports",
		Type:   rule.TypeConsumes,
		Params: rule.ConsumesParams{Internal: &emptyAllow, External: rule.ImportForbid},
		Scope:  scope,
	})
	if err != nil {
		t.Fatalf("rule.New: %v", err)
	}
	repo, err := rule.RepositoryScope()
	if err != nil {
		t.Fatalf("RepositoryScope: %v", err)
	}
	protected, err := rule.New(rule.Spec{
		ID:     "t/p:deps/protected-m",
		Type:   rule.TypeProtected,
		Params: rule.ProtectedParams{Zone: "m"},
		Scope:  repo,
	})
	if err != nil {
		t.Fatalf("rule.New: %v", err)
	}
	cfg.Rules = append(cfg.Rules, consumes, protected)
	return cfg
}

func TestArchitecturalContextForPath(t *testing.T) {
	uc, err := application.NewGetArchitecturalContext(fakeRepository{contextFixture(t)}, emptyKnowledge())
	if err != nil {
		t.Fatalf("NewGetArchitecturalContext: %v", err)
	}
	ctx, err := uc.Execute(application.ContextRequest{Paths: []string{"m/service.go"}})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(ctx.Zones) != 1 || ctx.Zones[0].Name != "m" {
		t.Fatalf("owning zones = %+v, want m", ctx.Zones)
	}
	policy := ctx.Zones[0]
	if !policy.InternalRestricted || len(policy.Internal) != 0 || policy.External != "forbid" {
		t.Errorf("zone policy = %+v, want restricted-empty internal and forbidden external", policy)
	}
	reasons := map[string]string{}
	for _, r := range ctx.Rules {
		reasons[r.Summary.ID] = r.Reason
	}
	if !strings.Contains(reasons["t/p:m/snake"], "Zone(s) m") {
		t.Errorf("naming reason = %q", reasons["t/p:m/snake"])
	}
	if !strings.Contains(reasons["t/p:deps/protected-m"], "protected") {
		t.Errorf("protected reason = %q", reasons["t/p:deps/protected-m"])
	}
	if _, ok := reasons["t/p:m/imports"]; !ok {
		t.Errorf("consumes rule missing from applicable rules: %v", reasons)
	}

	outside, err := uc.Execute(application.ContextRequest{Paths: []string{"elsewhere/file.go"}})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(outside.Zones) != 0 {
		t.Errorf("a path outside every zone must own no zones, got %+v", outside.Zones)
	}
}

func TestInitializeRepositoryRejectsUnknownLanguages(t *testing.T) {
	uc, err := application.NewInitializeRepository(&recordingScaffold{}, fakePatternSource{})
	if err != nil {
		t.Fatalf("NewInitializeRepository: %v", err)
	}
	if _, err := uc.Execute(application.InitializeRepositoryRequest{Languages: []string{"rust"}}); err == nil {
		t.Errorf("unsupported language must be rejected")
	}
}

func TestInitializeRepositoryRejectsUnknownPatterns(t *testing.T) {
	uc, err := application.NewInitializeRepository(&recordingScaffold{}, fakePatternSource{})
	if err != nil {
		t.Fatalf("NewInitializeRepository: %v", err)
	}
	_, err = uc.Execute(application.InitializeRepositoryRequest{Pattern: "hexagonal"})
	if err == nil {
		t.Fatal("unknown pattern must be rejected")
	}
	want := `initialize repository: pattern "hexagonal" is not one of bare`
	if err.Error() != want {
		t.Errorf("error = %q, want %q", err.Error(), want)
	}
	if _, err := application.NewInitializeRepository(nil); err == nil {
		t.Errorf("a missing scaffold must be rejected")
	}
	if _, err := application.NewInitializeRepository(&recordingScaffold{}, nil); err == nil {
		t.Errorf("a nil pattern source must be rejected")
	}
}

func TestInitializeRepositoryDraftsStarter(t *testing.T) {
	scaffold := &recordingScaffold{}
	uc, err := application.NewInitializeRepository(scaffold, fakePatternSource{})
	if err != nil {
		t.Fatalf("NewInitializeRepository: %v", err)
	}
	path, err := uc.Execute(application.InitializeRepositoryRequest{Languages: []string{"go", "ts"}, Force: true})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if path != "rules.arclint.yaml" || !scaffold.force {
		t.Errorf("path = %q, force = %v", path, scaffold.force)
	}
	for _, want := range []string{"runtime: [go, ts]\n", "zones:\n", "  source: \"**\"\n", "rules:\n", "  source/dependencies:\n", "    on: source\n", "      internal: []\n"} {
		if !strings.Contains(scaffold.content, want) {
			t.Errorf("starter ruleset lacks %q:\n%s", want, scaffold.content)
		}
	}
	choices, err := uc.Patterns()
	if err != nil || len(choices) != 1 || choices[0] != application.BarePattern {
		t.Errorf("Patterns = %v, %v; want only bare", choices, err)
	}
}

func TestInitializeRepositoryDraftsRustWithTargetExclude(t *testing.T) {
	scaffold := &recordingScaffold{}
	uc, err := application.NewInitializeRepository(scaffold, fakePatternSource{})
	if err != nil {
		t.Fatalf("NewInitializeRepository: %v", err)
	}
	if _, err := uc.Execute(application.InitializeRepositoryRequest{Languages: []string{"rs"}}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	for _, want := range []string{"runtime: [rs]\n", "  exclude:\n    - \"target/**\"\n"} {
		if !strings.Contains(scaffold.content, want) {
			t.Errorf("rust starter ruleset lacks %q:\n%s", want, scaffold.content)
		}
	}
	goScaffold := &recordingScaffold{}
	ucGo, err := application.NewInitializeRepository(goScaffold, fakePatternSource{})
	if err != nil {
		t.Fatalf("NewInitializeRepository: %v", err)
	}
	if _, err := ucGo.Execute(application.InitializeRepositoryRequest{Languages: []string{"go", "ts"}}); err != nil {
		t.Fatalf("Execute go/ts: %v", err)
	}
	if strings.Contains(goScaffold.content, "target/**") {
		t.Errorf("non-rs starter ruleset unexpectedly excluded target/**\n%s", goScaffold.content)
	}
}

func TestInitializeRepositoryNamesANonDefaultDomainFile(t *testing.T) {
	p := patternFixture(t, "1.2.3")
	for _, tc := range []struct {
		name    string
		pattern string
	}{{"starter", ""}, {"adopting", "ddd-flat"}} {
		scaffold := &recordingScaffold{}
		uc, err := application.NewInitializeRepository(scaffold, fakePatternSource{patterns: []rule.Pattern{p}})
		if err != nil {
			t.Fatalf("NewInitializeRepository: %v", err)
		}
		if _, err := uc.Execute(application.InitializeRepositoryRequest{Pattern: tc.pattern, Domain: "./docs/model.arclint.yaml"}); err != nil {
			t.Fatalf("%s: Execute: %v", tc.name, err)
		}
		const want = "domain:\n  # The file this repository writes its Ubiquitous Language in, YAML (.yaml, .yml) or CML (.cml).\n  file: docs/model.arclint.yaml\n\n"
		if !strings.Contains(scaffold.content, want) {
			t.Errorf("%s ruleset lacks the cleaned domain file:\n%s", tc.name, scaffold.content)
		}
	}
}

// An unnamed domain file leaves the choice to discovery; a named one,
// the default included, is an explicit choice written under domain.file.
func TestInitializeRepositoryNamesOnlyAnExplicitDomainFile(t *testing.T) {
	for domain, want := range map[string]string{
		"":                      "",
		"domain.arclint.yaml":   "  file: domain.arclint.yaml\n",
		"./domain.arclint.yaml": "  file: domain.arclint.yaml\n",
		"domain.arclint.cml":    "  file: domain.arclint.cml\n",
	} {
		scaffold := &recordingScaffold{}
		uc, err := application.NewInitializeRepository(scaffold, fakePatternSource{})
		if err != nil {
			t.Fatalf("NewInitializeRepository: %v", err)
		}
		if _, err := uc.Execute(application.InitializeRepositoryRequest{Domain: domain}); err != nil {
			t.Fatalf("Domain %q: Execute: %v", domain, err)
		}
		switch {
		case want == "" && strings.Contains(scaffold.content, "domain:"):
			t.Errorf("Domain %q wrote a domain key although no file was named:\n%s", domain, scaffold.content)
		case want != "" && (!strings.Contains(scaffold.content, "domain:\n") || !strings.Contains(scaffold.content, want)):
			t.Errorf("Domain %q is not written under domain.file:\n%s", domain, scaffold.content)
		}
	}
}

func TestInitializeRepositoryRefusesADomainFileThatIsNotARecording(t *testing.T) {
	for domain, invariant := range map[string]string{
		"notes.txt":       "format-named-by-extension",
		"/abs/model.yaml": "inside-the-repository",
		"../model.yaml":   "inside-the-repository",
	} {
		scaffold := &recordingScaffold{}
		uc, err := application.NewInitializeRepository(scaffold, fakePatternSource{})
		if err != nil {
			t.Fatalf("NewInitializeRepository: %v", err)
		}
		_, err = uc.Execute(application.InitializeRepositoryRequest{Domain: domain})
		if err == nil || !strings.Contains(err.Error(), invariant) {
			t.Errorf("Domain %q: error = %v, want one naming %s", domain, err, invariant)
		}
		if scaffold.content != "" {
			t.Errorf("Domain %q: a ruleset was written despite the refusal", domain)
		}
	}
}

func TestInitializeRepositoryAdoptsPattern(t *testing.T) {
	p := patternFixture(t, "1.2.3")
	scaffold := &recordingScaffold{}
	uc, err := application.NewInitializeRepository(scaffold, fakePatternSource{patterns: []rule.Pattern{p}})
	if err != nil {
		t.Fatalf("NewInitializeRepository: %v", err)
	}
	choices, err := uc.Patterns()
	if err != nil || len(choices) != 2 || choices[1] != "arclint/ddd-flat@1.2.3" {
		t.Fatalf("Patterns = %v, %v", choices, err)
	}
	if _, err := uc.Execute(application.InitializeRepositoryRequest{Pattern: "ddd-flat"}); err != nil {
		t.Fatalf("Execute by name: %v", err)
	}
	for _, want := range []string{
		"this repository adopts arclint/ddd-flat@1.2.3.\n",
		"# https://example.test/ddd-flat\n",
		"runtime: [go]\n",
		"extends:\n  - pattern: arclint/ddd-flat@1.2.3\n",
		"      m: \"src/m/**\"\n",
		"      # unbound: <glob>\n",
		"#     arclint/ddd-flat:m/snake:\n",
	} {
		if !strings.Contains(scaffold.content, want) {
			t.Errorf("adopting ruleset lacks %q:\n%s", want, scaffold.content)
		}
	}
	if strings.Contains(scaffold.content, "\nrules:\n") {
		t.Errorf("an adopting ruleset never copies the pattern's rules:\n%s", scaffold.content)
	}
	if _, err := uc.Execute(application.InitializeRepositoryRequest{Pattern: "arclint/ddd-flat@1.2.3"}); err != nil {
		t.Errorf("Execute by reference: %v", err)
	}
	if _, err := uc.Execute(application.InitializeRepositoryRequest{Pattern: "arclint/ddd-flat@9.9.9"}); err == nil {
		t.Errorf("an unavailable version must be rejected")
	}
	newer, err := application.NewInitializeRepository(scaffold, fakePatternSource{patterns: []rule.Pattern{p, patternFixture(t, "2.0.0")}})
	if err != nil {
		t.Fatalf("NewInitializeRepository: %v", err)
	}
	if _, err := newer.Execute(application.InitializeRepositoryRequest{Pattern: "ddd-flat"}); err != nil {
		t.Fatalf("Execute by name with two versions: %v", err)
	}
	if !strings.Contains(scaffold.content, "adopts arclint/ddd-flat@2.0.0.") {
		t.Errorf("a name resolves to the highest version:\n%s", scaffold.content)
	}
	ambiguous, err := application.NewInitializeRepository(scaffold, fakePatternSource{patterns: []rule.Pattern{p, namespacedPatternFixture(t, "acme", "1.0.0")}})
	if err != nil {
		t.Fatalf("NewInitializeRepository: %v", err)
	}
	_, err = ambiguous.Execute(application.InitializeRepositoryRequest{Pattern: "ddd-flat"})
	if err == nil || !strings.Contains(err.Error(), "ambiguous") {
		t.Errorf("a name carried by two namespaces must be rejected, got %v", err)
	}
}

// patternFixture distributes the fixture's naming Rule under the
// arclint namespace with two Zones: m with a suggested path, and
// unbound with none.
func patternFixture(t *testing.T, version string) rule.Pattern {
	t.Helper()
	return namespacedPatternFixture(t, "arclint", version)
}

func namespacedPatternFixture(t *testing.T, namespace, version string) rule.Pattern {
	t.Helper()
	snake, err := rule.NewCaseSpec("snake_case")
	if err != nil {
		t.Fatalf("NewCaseSpec: %v", err)
	}
	scope, err := rule.ZoneScope([]rule.ZoneName{"m"})
	if err != nil {
		t.Fatalf("ZoneScope: %v", err)
	}
	r, err := rule.New(rule.Spec{
		ID:     namespace + "/ddd-flat:m/snake",
		Type:   rule.TypeNaming,
		Params: rule.NamingParams{Case: snake},
		Scope:  scope,
	})
	if err != nil {
		t.Fatalf("rule.New: %v", err)
	}
	glob, err := rule.NewGlob("src/m/**")
	if err != nil {
		t.Fatalf("NewGlob: %v", err)
	}
	m, err := rule.NewPatternZone("m", "The m zone.", []rule.Glob{glob})
	if err != nil {
		t.Fatalf("NewPatternZone: %v", err)
	}
	unbound, err := rule.NewPatternZone("unbound", "A zone with no suggested path.", nil)
	if err != nil {
		t.Fatalf("NewPatternZone: %v", err)
	}
	p, err := rule.NewPattern(rule.PatternSpec{
		Namespace:     namespace,
		Name:          "ddd-flat",
		Version:       version,
		Documentation: "https://example.test/ddd-flat",
		Coverage:      []rule.Language{rule.LanguageGo},
		Zones:         []rule.PatternZone{m, unbound},
		Rules:         []rule.Rule{r},
	})
	if err != nil {
		t.Fatalf("NewPattern: %v", err)
	}
	return p
}

type recordingScaffold struct {
	content string
	force   bool
}

func (s *recordingScaffold) Write(content string, force bool) (string, error) {
	s.content, s.force = content, force
	return "rules.arclint.yaml", nil
}

func TestArchitecturalContextWorksite(t *testing.T) {
	uc, err := application.NewGetArchitecturalContext(fakeRepository{contextFixture(t)}, emptyKnowledge())
	if err != nil {
		t.Fatalf("NewGetArchitecturalContext: %v", err)
	}
	ctx, err := uc.Execute(application.ContextRequest{
		Paths: []string{"m/service.go", "m/other.go"},
		Zones: []string{"m"},
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(ctx.Paths) != 2 || ctx.Paths[0].Zones[0] != "m" || ctx.Paths[1].Zones[0] != "m" {
		t.Errorf("path bindings = %+v", ctx.Paths)
	}
	// The zone card appears once although three scope parts share it.
	if len(ctx.Zones) != 1 || ctx.Zones[0].Name != "m" {
		t.Errorf("zones = %+v, want one deduplicated card", ctx.Zones)
	}
	for _, r := range ctx.Rules {
		if len(r.Via) == 0 {
			t.Errorf("rule %s carries no via in a multi-part scope", r.Summary.ID)
		}
	}
	if ctx.Scope != "m/service.go, m/other.go, zone m" {
		t.Errorf("scope = %q", ctx.Scope)
	}

	if _, err := uc.Execute(application.ContextRequest{Zones: []string{"ghost"}}); err == nil ||
		!strings.Contains(err.Error(), "not declared") {
		t.Errorf("unknown zone err = %v", err)
	}
}

func TestArchitecturalContextRepositoryTeaches(t *testing.T) {
	uc, err := application.NewGetArchitecturalContext(fakeRepository{contextFixture(t)}, emptyKnowledge())
	if err != nil {
		t.Fatalf("NewGetArchitecturalContext: %v", err)
	}
	ctx, err := uc.Execute(application.ContextRequest{})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if ctx.UnknownImports != "warn" {
		t.Errorf("unknown-imports posture = %q, want the warn default", ctx.UnknownImports)
	}
	kinds := map[string]string{}
	for _, k := range ctx.Kinds {
		kinds[k.Kind] = k.Meaning
	}
	for _, want := range []string{"naming", "consumes", "protected"} {
		if kinds[want] == "" {
			t.Errorf("kind %q missing or meaningless in %v", want, kinds)
		}
	}
	if len(ctx.Paths) != 0 || len(ctx.Rules) != 0 {
		t.Errorf("repository scope must carry no bindings or rule union: %+v", ctx)
	}
}

// A domain file name with a control character is written as an escaped
// YAML scalar, so the ruleset holds the same name and stays one value.
func TestInitializeRepositoryEscapesAControlCharacterInTheDomainFile(t *testing.T) {
	for domain, want := range map[string]string{
		"docs/a\nb.yaml": `  file: "docs/a\nb.yaml"` + "\n",
		"docs/a\tb.cml":  `  file: "docs/a\tb.cml"` + "\n",
	} {
		scaffold := &recordingScaffold{}
		uc, err := application.NewInitializeRepository(scaffold, fakePatternSource{})
		if err != nil {
			t.Fatalf("NewInitializeRepository: %v", err)
		}
		if _, err := uc.Execute(application.InitializeRepositoryRequest{Domain: domain}); err != nil {
			t.Fatalf("Domain %q: Execute: %v", domain, err)
		}
		if !strings.Contains(scaffold.content, want) {
			t.Errorf("Domain %q is not written as an escaped scalar:\n%s", domain, scaffold.content)
		}
	}
}

func TestZonePolicyMergesMultipleRules(t *testing.T) {
	cfg, _ := fixture(t, "m/ok.go")
	aAllow, err := rule.NewAllowList("a", "b")
	if err != nil {
		t.Fatal(err)
	}
	bAllow, err := rule.NewAllowList("b", "c")
	if err != nil {
		t.Fatal(err)
	}
	scope, err := rule.ZoneScope([]rule.ZoneName{"m"})
	if err != nil {
		t.Fatal(err)
	}
	r1, err := rule.New(rule.Spec{
		ID:     "first",
		Type:   rule.TypeConsumes,
		Params: rule.ConsumesParams{Internal: &aAllow},
		Scope:  scope,
	})
	if err != nil {
		t.Fatal(err)
	}
	r2, err := rule.New(rule.Spec{
		ID:     "second",
		Type:   rule.TypeConsumes,
		Params: rule.ConsumesParams{Internal: &bAllow, External: rule.ImportForbid, Stdlib: rule.ImportForbid},
		Scope:  scope,
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg.Rules = append(cfg.Rules, r1, r2)
	uc, err := application.NewGetArchitecturalContext(fakeRepository{cfg}, emptyKnowledge())
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := uc.Execute(application.ContextRequest{Paths: []string{"m/ok.go"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(ctx.Zones) != 1 {
		t.Fatalf("zones = %+v", ctx.Zones)
	}
	p := ctx.Zones[0]
	if !p.InternalRestricted || len(p.Internal) != 1 || p.Internal[0] != "b" {
		t.Errorf("merged Internal = %+v (restricted=%v), want [b]", p.Internal, p.InternalRestricted)
	}
	if p.External != "forbid" || p.Stdlib != "forbid" {
		t.Errorf("merged External=%q Stdlib=%q, want both forbid", p.External, p.Stdlib)
	}
}

func TestZonePolicySkipsDisabledAndExcludedRules(t *testing.T) {
	cfg, _ := fixture(t, "m/ok.go")
	allowedM, err := rule.NewAllowList("helper")
	if err != nil {
		t.Fatal(err)
	}
	emptyAllow, err := rule.NewAllowList()
	if err != nil {
		t.Fatal(err)
	}
	scope, err := rule.ZoneScope([]rule.ZoneName{"m"})
	if err != nil {
		t.Fatal(err)
	}
	active, err := rule.New(rule.Spec{
		ID:     "t/p:active",
		Type:   rule.TypeConsumes,
		Params: rule.ConsumesParams{Internal: &allowedM},
		Scope:  scope,
	})
	if err != nil {
		t.Fatal(err)
	}
	disabledRule, err := rule.New(rule.Spec{
		ID:     "t/p:disabled",
		Type:   rule.TypeConsumes,
		Params: rule.ConsumesParams{Internal: &emptyAllow, External: rule.ImportForbid},
		Scope:  scope,
	})
	if err != nil {
		t.Fatal(err)
	}
	dis, err := rule.NewDisablement("temporarily disabled")
	if err != nil {
		t.Fatal(err)
	}
	disabledRule = disabledRule.Disable(dis)

	excludedRule, err := rule.New(rule.Spec{
		ID:     "t/p:excluded",
		Type:   rule.TypeConsumes,
		Params: rule.ConsumesParams{Internal: &emptyAllow, Stdlib: rule.ImportForbid},
		Scope:  scope,
	})
	if err != nil {
		t.Fatal(err)
	}
	excl, err := rule.NewExclusion(nil, []rule.ZoneName{"m"}, "zone m exempt")
	if err != nil {
		t.Fatal(err)
	}
	excludedRule, err = excludedRule.Exclude(excl)
	if err != nil {
		t.Fatal(err)
	}

	for name, ordered := range map[string][]rule.Rule{
		"active-then-disabled": {active, disabledRule, excludedRule},
		"disabled-then-active": {disabledRule, excludedRule, active},
	} {
		t.Run(name, func(t *testing.T) {
			runCfg := cfg
			runCfg.Rules = append(append([]rule.Rule(nil), cfg.Rules...), ordered...)
			uc, err := application.NewGetArchitecturalContext(fakeRepository{runCfg}, emptyKnowledge())
			if err != nil {
				t.Fatal(err)
			}
			ctx, err := uc.Execute(application.ContextRequest{Paths: []string{"m/ok.go"}})
			if err != nil {
				t.Fatal(err)
			}
			p := ctx.Zones[0]
			if !p.InternalRestricted || len(p.Internal) != 1 || p.Internal[0] != "helper" {
				t.Errorf("Internal = %+v (restricted=%v), want [helper]", p.Internal, p.InternalRestricted)
			}
			if p.External != "allow" || p.Stdlib != "allow" {
				t.Errorf("External=%q Stdlib=%q, want allow/allow", p.External, p.Stdlib)
			}
		})
	}
}

func TestArchitecturalContextIncludesIndependenceRules(t *testing.T) {
	cfg, _ := fixture(t, "m/sub/file.go", "features/billing/service.go", "features/shipping/service.go")
	featGlob, err := rule.NewGlob("features/*")
	if err != nil {
		t.Fatal(err)
	}
	mGlob, err := rule.NewGlob("m/*")
	if err != nil {
		t.Fatal(err)
	}
	repoScope, err := rule.RepositoryScope()
	if err != nil {
		t.Fatal(err)
	}
	indFeatures, err := rule.New(rule.Spec{
		ID:     "features/independent",
		Type:   rule.TypeIndependence,
		Params: rule.IndependenceParams{Folders: []rule.Glob{featGlob}},
		Scope:  repoScope,
	})
	if err != nil {
		t.Fatal(err)
	}
	indM, err := rule.New(rule.Spec{
		ID:     "m/independent",
		Type:   rule.TypeIndependence,
		Params: rule.IndependenceParams{Folders: []rule.Glob{mGlob}},
		Scope:  repoScope,
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg.Rules = append(cfg.Rules, indFeatures, indM)
	uc, err := application.NewGetArchitecturalContext(fakeRepository{cfg}, emptyKnowledge())
	if err != nil {
		t.Fatal(err)
	}
	hasRule := func(c application.ArchitecturalContext, id string) bool {
		for _, r := range c.Rules {
			if r.Summary.ID == id {
				return true
			}
		}
		return false
	}

	unzonedSibling, err := uc.Execute(application.ContextRequest{Paths: []string{"features/billing/service.go"}})
	if err != nil {
		t.Fatal(err)
	}
	if !hasRule(unzonedSibling, "features/independent") {
		t.Errorf("unzoned sibling folder independence missing from path context: %+v", unzonedSibling.Rules)
	}

	zoneOwnedPath, err := uc.Execute(application.ContextRequest{Paths: []string{"m/sub/file.go"}})
	if err != nil {
		t.Fatal(err)
	}
	if hasRule(zoneOwnedPath, "m/independent") {
		t.Errorf("zone-owned path must not match m/* independence: %+v", zoneOwnedPath.Rules)
	}

	byZone, err := uc.Execute(application.ContextRequest{Zones: []string{"m"}})
	if err != nil {
		t.Fatal(err)
	}
	if hasRule(byZone, "m/independent") {
		t.Errorf("zone-owned m/** must not match m/* independence: %+v", byZone.Rules)
	}
}

func TestArchitecturalContextProjectsExtensionWithAndRationale(t *testing.T) {
	cfg, _ := fixture(t, "m/ok.go")
	scope, err := rule.ZoneScope([]rule.ZoneName{"m"})
	if err != nil {
		t.Fatal(err)
	}
	ext, err := rule.New(rule.Spec{
		ID:        "m/no-io",
		Type:      rule.TypeExtension,
		Rationale: "Domain performs no I/O.",
		Params: rule.ExtensionParams{
			Uses: "forbid-imports",
			With: map[string]any{"packages": []any{"net/http", "os"}, "threshold": 2},
		},
		Scope: scope,
	})
	if err != nil {
		t.Fatalf("rule.New: %v", err)
	}
	cfg.Rules = append(cfg.Rules, ext)

	uc, err := application.NewGetArchitecturalContext(fakeRepository{cfg}, emptyKnowledge())
	if err != nil {
		t.Fatalf("NewGetArchitecturalContext: %v", err)
	}
	ctx, err := uc.Execute(application.ContextRequest{Paths: []string{"m/ok.go"}})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	byID := map[string]application.RuleSummary{}
	for _, r := range ctx.Rules {
		byID[r.Summary.ID] = r.Summary
	}
	extSum, ok := byID["m/no-io"]
	if !ok {
		t.Fatalf("extension rule missing from context rules: %v", byID)
	}
	if extSum.Rationale != "Domain performs no I/O." {
		t.Errorf("Rationale = %q, want %q", extSum.Rationale, "Domain performs no I/O.")
	}
	if got, want := extSum.FormatWith(), "packages: [net/http, os], threshold: 2"; got != want {
		t.Errorf("FormatWith() = %q, want %q", got, want)
	}
	extSum.With["packages"].([]any)[0] = "changed"
	if orig := ext.Params().(rule.ExtensionParams).With["packages"].([]any)[0]; orig != "net/http" {
		t.Errorf("mutating projected RuleSummary.With mutated rule params: %v", orig)
	}
	if namingSum := byID["t/p:m/snake"]; len(namingSum.With) != 0 || namingSum.FormatWith() != "" {
		t.Errorf("non-extension rule should carry no With parameters: %+v", namingSum)
	}
}
