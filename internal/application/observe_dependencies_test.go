package application_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func TestDependencyAndDomainInspectionObserveOnce(t *testing.T) {
	cfg, knowledge, source := domainFixture(t)
	uc, err := application.NewGetArchitecturalContext(fakeRepository{cfg}, knowledge)
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := uc.WithObservations(source).Execute(application.ContextRequest{Dependencies: true})
	if err != nil {
		t.Fatal(err)
	}
	if source.calls != 1 || !reflect.DeepEqual(source.facts, []rule.Fact{rule.FactImports, rule.FactDeclarations}) {
		t.Fatalf("observation calls=%d, requirements=%v", source.calls, source.facts)
	}
	if ctx.Dependencies == nil || ctx.Domain == nil || !ctx.Domain.Located {
		t.Fatalf("combined inspection: %+v", ctx)
	}
	billing := contextNamed(t, ctx.Domain, "billing")
	if len(billing.Invariants) != 1 || billing.Invariants[0].Source != "m/money.go:4" {
		t.Fatalf("shared input changed contract location: %+v", billing)
	}
}

func TestDependencyInspectionDistinguishesUnobservedAndUnzonedTargets(t *testing.T) {
	_, source := dependencyContext(t, map[string]conformance.LanguageFacts{
		"m/source.go": {Language: rule.LanguageGo, ImportsAvailable: true, Imports: []conformance.Import{
			{Path: "unresolved", Class: conformance.ImportInternal},
			{Path: "missing-file", Class: conformance.ImportInternal, TargetFile: "unowned/missing.go"},
			{Path: "missing-dir", Class: conformance.ImportInternal, TargetDir: "missing"},
			{Path: "existing-file", Class: conformance.ImportInternal, TargetFile: "unowned/known.go"},
			{Path: "existing-dir", Class: conformance.ImportInternal, TargetDir: "unowned"},
		}},
		"unowned/known.go": {Language: rule.LanguageGo, ImportsAvailable: true},
	}, "m/source.go", "unowned/known.go")
	// Use no Zones so observation status cannot be inferred from membership.
	cfg, _ := fixture(t)
	cfg.Zones = nil
	cfg.Rules = nil
	cfg.Languages = []rule.Language{rule.LanguageGo}
	uc, err := application.NewGetArchitecturalContext(fakeRepository{cfg}, emptyKnowledge())
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := uc.WithObservations(source).Execute(application.ContextRequest{Dependencies: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(ctx.Dependencies.Diagnostics) != 3 {
		t.Fatalf("gaps: %+v", ctx.Dependencies.Diagnostics)
	}
	codes := []string{}
	for _, d := range ctx.Dependencies.Diagnostics {
		codes = append(codes, d.Code)
	}
	if !reflect.DeepEqual(codes, []string{"TARGET_UNRESOLVED", "TARGET_NOT_OBSERVED", "TARGET_NOT_OBSERVED"}) {
		t.Fatalf("codes: %v", codes)
	}
	for i, edge := range ctx.Dependencies.Edges {
		if len(edge.TargetZones) != 0 || edge.TargetObserved != (i >= 3) {
			t.Fatalf("target status: %+v", edge)
		}
	}
}

func dependencyContext(t *testing.T, facts map[string]conformance.LanguageFacts, paths ...string) (application.GetArchitecturalContext, *fakeObservations) {
	t.Helper()
	cfg, _ := fixture(t)
	cfg.Languages = []rule.Language{rule.LanguageGo, rule.LanguageTypeScript}
	for name, pattern := range map[string]string{"all": "**", "target": "target/**", "precise": "target/one.ts"} {
		glob, err := rule.NewGlob(pattern)
		if err != nil {
			t.Fatal(err)
		}
		zone, err := rule.NewZone(rule.ZoneName(name), name, []rule.Glob{glob})
		if err != nil {
			t.Fatal(err)
		}
		cfg.Zones = append(cfg.Zones, zone)
	}
	files := []conformance.ObservedFile{}
	for _, p := range paths {
		files = append(files, conformance.ObservedFile{Path: p})
	}
	obs, err := conformance.NewObservations(files, facts)
	if err != nil {
		t.Fatal(err)
	}
	source := &fakeObservations{obs: obs}
	uc, err := application.NewGetArchitecturalContext(fakeRepository{cfg}, emptyKnowledge())
	if err != nil {
		t.Fatal(err)
	}
	return uc.WithObservations(source), source
}

func TestObservedDependenciesPreserveNativeGranularityAndOverlappingZones(t *testing.T) {
	uc, source := dependencyContext(t, map[string]conformance.LanguageFacts{
		"m/main.go": {Language: rule.LanguageGo, ImportsAvailable: true, Imports: []conformance.Import{
			{Path: "example/target", Line: 2, Class: conformance.ImportInternal, TargetDir: "target"},
			{Path: "fmt", Line: 3, Class: conformance.ImportStdlib},
		}},
		"m/main.ts": {Language: rule.LanguageTypeScript, ImportsAvailable: true, Imports: []conformance.Import{
			{Path: "../target/two", Line: 1, Class: conformance.ImportInternal, TargetFile: "target/two.ts"},
		}},
		"target/one.ts": {Language: rule.LanguageTypeScript, ImportsAvailable: true},
		"target/two.ts": {Language: rule.LanguageTypeScript, ImportsAvailable: true},
	}, "target/two.ts", "m/main.ts", "README.md", "target/one.ts", "m/main.go")
	ctx, err := uc.Execute(application.ContextRequest{Dependencies: true})
	if err != nil {
		t.Fatal(err)
	}
	d := ctx.Dependencies
	if !reflect.DeepEqual(source.facts, []rule.Fact{rule.FactImports}) {
		t.Fatalf("requested facts: %v", source.facts)
	}
	if d == nil || !d.Coverage.Complete || d.Coverage.SourceFiles != 4 || d.Coverage.FilesWithImports != 4 || len(d.Edges) != 3 {
		t.Fatalf("dependencies: %+v", d)
	}
	edge := d.Edges[0]
	if edge.TargetKind != "directory" || edge.TargetPath != "target" || !reflect.DeepEqual(edge.SourceZones, []string{"all", "m"}) || !reflect.DeepEqual(edge.TargetZones, []string{"all", "precise", "target"}) {
		t.Fatalf("package import: %+v", edge)
	}
	precise := d.Edges[2]
	if precise.TargetKind != "file" || precise.TargetPath != "target/two.ts" || !reflect.DeepEqual(precise.TargetZones, []string{"all", "target"}) {
		t.Fatalf("file import used package union: %+v", precise)
	}
	if d.Edges[1].TargetPath != "" || d.Edges[1].Classification != conformance.ImportStdlib {
		t.Fatalf("stdlib import: %+v", d.Edges[1])
	}
	if d.Files[0].Path != "README.md" || d.Files[0].ImportsAvailable {
		t.Fatalf("non-source file: %+v", d.Files[0])
	}
}

func TestObservedDependenciesDoNotTurnMissingFactsIntoEmptyGraph(t *testing.T) {
	uc, _ := dependencyContext(t, map[string]conformance.LanguageFacts{
		"m/bad.go": {Language: rule.LanguageGo, ImportsAvailable: true, ParseFailure: "syntax error"},
		"m/known.go": {Language: rule.LanguageGo, ImportsAvailable: true, Imports: []conformance.Import{
			{Path: "unknown", Class: conformance.ImportUnknown},
			{Path: "example/missing", Class: conformance.ImportInternal, TargetDir: "missing"},
		}},
	}, "m/bad.go", "m/no_facts.go", "m/known.go")
	ctx, err := uc.Execute(application.ContextRequest{Dependencies: true})
	if err != nil {
		t.Fatal(err)
	}
	d := ctx.Dependencies
	if d.Coverage.Complete || d.Coverage.FilesWithImports != 1 || len(d.Diagnostics) != 4 {
		t.Fatalf("missing-facts coverage: %+v", d)
	}
	if len(d.Edges) != 2 {
		t.Fatalf("usable imports were discarded: %+v", d.Edges)
	}
	for _, row := range d.Diagnostics {
		if row.Code == "IMPORTS_UNAVAILABLE" && row.Path == "m/bad.go" && row.Message != "syntax error" {
			t.Fatal(row)
		}
	}
}

func TestObservedDependenciesAreOptInAndRepositoryScoped(t *testing.T) {
	uc, source := dependencyContext(t, nil)
	ctx, err := uc.Execute(application.ContextRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if ctx.Dependencies != nil || source.facts != nil {
		t.Fatalf("default context observed imports: %+v", ctx)
	}
	for _, req := range []application.ContextRequest{{Dependencies: true, Paths: []string{"m"}}, {Dependencies: true, Zones: []string{"m"}}} {
		if _, err := uc.Execute(req); err == nil || !strings.Contains(err.Error(), "repository scope") {
			t.Fatalf("scoped request error: %v", err)
		}
	}
	ctx, err = uc.Execute(application.ContextRequest{Dependencies: true})
	if err != nil {
		t.Fatal(err)
	}
	if !ctx.Dependencies.Coverage.Complete || ctx.Dependencies.Edges == nil || ctx.Dependencies.Files == nil {
		t.Fatalf("legitimate empty observation: %+v", ctx.Dependencies)
	}
}

func TestPerRuntimeTerrainFootprintsAndNeutralConsumers(t *testing.T) {
	makeZone := func(name, context string, patterns ...string) rule.Zone {
		globs, err := rule.NewGlobs(patterns)
		if err != nil {
			t.Fatal(err)
		}
		z, err := rule.NewZone(rule.ZoneName(name), name, globs)
		if err != nil {
			t.Fatal(err)
		}
		if context != "" {
			if z, err = z.WithContext(context); err != nil {
				t.Fatal(err)
			}
		}
		return z
	}
	cfg := rule.Configured{
		Languages: []rule.Language{rule.LanguageGo, rule.LanguageTypeScript, rule.LanguagePython, rule.LanguageRust},
		Zones: []rule.Zone{
			makeZone("source", "", "internal/**"),
			makeZone("skill", "", "internal/skill/domain/**"),
			makeZone("skill_app", "skill", "internal/skill/app/**"),
			makeZone("catalog_domain", "catalog", "internal/domain/catalog/**"),
			makeZone("catalog_out", "catalog", "internal/outbound/catalog/**"),
			makeZone("shared", "", "internal/shared/**"),
			makeZone("cli_firewall", "", "internal/cli/**"),
			makeZone("composition", "", "cmd/**"),
			makeZone("web_domain", "web_ui", "web/domain/**"),
			makeZone("web_shared", "", "web/shared/**"),
			makeZone("py_billing", "billing", "py/billing/**"),
			makeZone("rs_ledger", "ledger", "rs/ledger/**"),
		},
	}
	lang, err := vocab.NewUbiquitousLanguage("multi", "", []vocab.BoundedContext{
		{Name: "skill", Definition: "Skills."},
		{Name: "catalog", Definition: "Catalog."},
		{Name: "web_ui", Definition: "Web UI."},
		{Name: "billing", Definition: "Billing."},
		{Name: "ledger", Definition: "Ledger."},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{
		"cmd/main.go",
		"main_root.go",
		"internal/skill/domain/skill.go",
		"internal/skill/domain/sub/detail.go",
		"internal/skill/app/install.go",
		"internal/domain/catalog/event.go",
		"internal/outbound/catalog/client.go",
		"internal/shared/uuid.go",
		"internal/cli/adapter.go",
		"web/domain/model.ts",
		"web/shared/bad.ts",
		"py/billing/inv.py",
		"rs/ledger/lib.rs",
	}
	files := make([]conformance.ObservedFile, 0, len(paths))
	for _, p := range paths {
		files = append(files, conformance.ObservedFile{Path: p})
	}
	facts := map[string]conformance.LanguageFacts{
		"cmd/main.go": {Language: rule.LanguageGo, ImportsAvailable: true, Imports: []conformance.Import{
			{Path: "example/internal/cli", Line: 1, Class: conformance.ImportInternal, TargetDir: "internal/cli"},
			{Path: "example/internal/skill/app", Line: 2, Class: conformance.ImportInternal, TargetDir: "internal/skill/app"},
		}},
		"main_root.go":                      {Language: rule.LanguageGo, ImportsAvailable: true},
		"internal/skill/domain/skill.go":    {Language: rule.LanguageGo, ImportsAvailable: true},
		"internal/skill/domain/sub/detail.go": {Language: rule.LanguageGo, ImportsAvailable: true},
		"internal/skill/app/install.go": {Language: rule.LanguageGo, ImportsAvailable: true, Imports: []conformance.Import{
			{Path: "example/internal/skill/domain", Line: 1, Class: conformance.ImportInternal, TargetDir: "internal/skill/domain"},
			{Path: "example/internal/shared", Line: 2, Class: conformance.ImportInternal, TargetDir: "internal/shared"},
		}},
		"internal/domain/catalog/event.go":    {Language: rule.LanguageGo, ImportsAvailable: true},
		"internal/outbound/catalog/client.go": {Language: rule.LanguageGo, ImportsAvailable: true},
		"internal/shared/uuid.go":             {Language: rule.LanguageGo, ImportsAvailable: true},
		"internal/cli/adapter.go":             {Language: rule.LanguageGo, ImportsAvailable: true},
		"web/domain/model.ts": {Language: rule.LanguageTypeScript, ImportsAvailable: true, Imports: []conformance.Import{
			{Path: "../shared/bad", Line: 1, Class: conformance.ImportInternal, TargetFile: "web/shared/bad.ts"},
		}},
		"web/shared/bad.ts": {Language: rule.LanguageTypeScript, ImportsAvailable: false, ParseFailure: "syntax error"},
		"py/billing/inv.py": {Language: rule.LanguagePython, ImportsAvailable: true},
		"rs/ledger/lib.rs":  {Language: rule.LanguageRust, ImportsAvailable: true},
	}
	obs, err := conformance.NewObservations(files, facts)
	if err != nil {
		t.Fatal(err)
	}
	uc, err := application.NewGetArchitecturalContext(fakeRepository{cfg}, &fakeKnowledge{lang: lang, found: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := uc.WithObservations(&fakeObservations{obs: obs}).Execute(application.ContextRequest{Dependencies: true})
	if err != nil {
		t.Fatal(err)
	}
	terrain := ctx.Dependencies.Terrain
	if len(terrain) != 4 {
		t.Fatalf("terrain len = %d, want 4 runtimes", len(terrain))
	}

	goT := terrain[0]
	if goT.Runtime != "go" || goT.SourceFiles != 9 || goT.FilesWithImports != 9 || !goT.Complete {
		t.Fatalf("go terrain coverage = %+v", goT)
	}
	if len(goT.Contexts) != 2 {
		t.Fatalf("go contexts = %+v", goT.Contexts)
	}
	// catalog is horizontal; skill is vertical with sub/ collapsed under internal/skill/domain.
	if goT.Contexts[0].Context != "catalog" || !reflect.DeepEqual(goT.Contexts[0].Zones, []string{"catalog_domain", "catalog_out"}) ||
		!reflect.DeepEqual(goT.Contexts[0].DirectoryRoots, []string{"internal/domain/catalog", "internal/outbound/catalog"}) || goT.Contexts[0].FileCount != 2 {
		t.Fatalf("catalog footprint = %+v", goT.Contexts[0])
	}
	if goT.Contexts[1].Context != "skill" || !reflect.DeepEqual(goT.Contexts[1].Zones, []string{"skill", "skill_app"}) ||
		!reflect.DeepEqual(goT.Contexts[1].DirectoryRoots, []string{"internal/skill/app", "internal/skill/domain"}) || goT.Contexts[1].FileCount != 3 {
		t.Fatalf("skill footprint = %+v", goT.Contexts[1])
	}
	// Unattributed keeps "." root alongside subdirectories without collapsing cmd, internal/cli, internal/shared.
	if !reflect.DeepEqual(goT.Unattributed.Zones, []string{"cli_firewall", "composition", "shared", "source"}) ||
		!reflect.DeepEqual(goT.Unattributed.DirectoryRoots, []string{".", "cmd", "internal/cli", "internal/shared"}) || goT.Unattributed.FileCount != 4 {
		t.Fatalf("go unattributed = %+v", goT.Unattributed)
	}
	gotConsumers := map[string][]string{}
	for _, zc := range goT.ZoneConsumers {
		if zc.Consumers == nil {
			t.Fatalf("nil consumers slice for %s", zc.Zone)
		}
		gotConsumers[zc.Zone] = zc.Consumers
	}
	// Nested wrapper "source" is excluded from internal consumers of cli_firewall and shared.
	if !reflect.DeepEqual(gotConsumers["cli_firewall"], []string{"composition"}) ||
		!reflect.DeepEqual(gotConsumers["shared"], []string{"skill_app"}) ||
		!reflect.DeepEqual(gotConsumers["skill"], []string{"skill_app"}) ||
		!reflect.DeepEqual(gotConsumers["composition"], []string{}) {
		t.Fatalf("go consumers = %v", gotConsumers)
	}

	tsT := terrain[1]
	if tsT.Runtime != "typescript" || tsT.SourceFiles != 2 || tsT.FilesWithImports != 1 || tsT.Complete {
		t.Fatalf("ts terrain coverage = %+v", tsT)
	}
	if len(tsT.Contexts) != 1 || tsT.Contexts[0].Context != "web_ui" || tsT.Unattributed.FileCount != 1 {
		t.Fatalf("ts footprints = %+v", tsT)
	}
	if terrain[2].Runtime != "python" || terrain[2].SourceFiles != 1 || terrain[3].Runtime != "rust" || terrain[3].SourceFiles != 1 {
		t.Fatalf("py/rs terrains = %+v %+v", terrain[2], terrain[3])
	}
}

func TestEffectiveZoneContextsPrecedenceAndAmbiguity(t *testing.T) {
	makeZone := func(name, context, pattern string) rule.Zone {
		globs, err := rule.NewGlobs([]string{pattern})
		if err != nil {
			t.Fatal(err)
		}
		z, err := rule.NewZone(rule.ZoneName(name), name, globs)
		if err != nil {
			t.Fatal(err)
		}
		if context != "" {
			if z, err = z.WithContext(context); err != nil {
				t.Fatal(err)
			}
		}
		return z
	}
	runTerrain := func(t *testing.T, zones []rule.Zone, contexts []vocab.BoundedContext, filePaths []string) application.RuntimeTerrain {
		t.Helper()
		cfg := rule.Configured{Languages: []rule.Language{rule.LanguageGo}, Zones: zones}
		lang, err := vocab.NewUbiquitousLanguage("edge", "", contexts, nil)
		if err != nil {
			t.Fatal(err)
		}
		files := make([]conformance.ObservedFile, 0, len(filePaths))
		facts := make(map[string]conformance.LanguageFacts, len(filePaths))
		for _, p := range filePaths {
			files = append(files, conformance.ObservedFile{Path: p})
			facts[p] = conformance.LanguageFacts{Language: rule.LanguageGo, ImportsAvailable: true}
		}
		obs, err := conformance.NewObservations(files, facts)
		if err != nil {
			t.Fatal(err)
		}
		uc, err := application.NewGetArchitecturalContext(fakeRepository{cfg}, &fakeKnowledge{lang: lang, found: true})
		if err != nil {
			t.Fatal(err)
		}
		ctx, err := uc.WithObservations(&fakeObservations{obs: obs}).Execute(application.ContextRequest{Dependencies: true})
		if err != nil {
			t.Fatal(err)
		}
		if len(ctx.Dependencies.Terrain) != 1 {
			t.Fatalf("terrain len = %d, want 1", len(ctx.Dependencies.Terrain))
		}
		return ctx.Dependencies.Terrain[0]
	}

	t.Run("exact zone name beats earlier flatcase context regardless of order", func(t *testing.T) {
		for _, contexts := range [][]vocab.BoundedContext{
			{{Name: "foo_bar", Definition: "Foo bar."}, {Name: "foobar", Definition: "Foobar."}},
			{{Name: "foobar", Definition: "Foobar."}, {Name: "foo_bar", Definition: "Foo bar."}},
		} {
			got := runTerrain(t, []rule.Zone{makeZone("foobar", "", "foobar/**")}, contexts, []string{"foobar/a.go"})
			if len(got.Contexts) != 1 || got.Contexts[0].Context != "foobar" || !reflect.DeepEqual(got.Contexts[0].Zones, []string{"foobar"}) || got.Unattributed.FileCount != 0 {
				t.Fatalf("contexts=%v got=%+v", contexts, got)
			}
		}
	})

	t.Run("exact-resolved context never falls back to flatcase sibling", func(t *testing.T) {
		for _, explicitCtx := range []string{"", "foobar"} {
			got := runTerrain(t,
				[]rule.Zone{makeZone("foobar", explicitCtx, "foobar/**"), makeZone("foo-bar", "", "foo-bar/**")},
				[]vocab.BoundedContext{{Name: "foobar", Definition: "Foobar."}},
				[]string{"foobar/a.go", "foo-bar/b.go"},
			)
			if len(got.Contexts) != 1 || got.Contexts[0].Context != "foobar" || !reflect.DeepEqual(got.Contexts[0].Zones, []string{"foobar"}) ||
				!reflect.DeepEqual(got.Unattributed.Zones, []string{"foo-bar"}) || got.Unattributed.FileCount != 1 {
				t.Fatalf("explicitCtx=%q got=%+v", explicitCtx, got)
			}
		}
	})

	t.Run("multi-context flatcase tie leaves zone unattributed", func(t *testing.T) {
		for _, contexts := range [][]vocab.BoundedContext{
			{{Name: "order_line", Definition: "Order line underscore."}, {Name: "order-line", Definition: "Order line hyphen."}},
			{{Name: "order-line", Definition: "Order line hyphen."}, {Name: "order_line", Definition: "Order line underscore."}},
		} {
			got := runTerrain(t, []rule.Zone{makeZone("orderline", "", "orderline/**")}, contexts, []string{"orderline/a.go"})
			if len(got.Contexts) != 0 || !reflect.DeepEqual(got.Unattributed.Zones, []string{"orderline"}) || got.Unattributed.FileCount != 1 {
				t.Fatalf("tie must remain unattributed for contexts=%v: got=%+v", contexts, got)
			}
		}
	})

	t.Run("explicit override on exact-named zone wins and blocks fallback theft", func(t *testing.T) {
		noTheft := runTerrain(t,
			[]rule.Zone{makeZone("foo_bar", "billing", "foo_bar/**"), makeZone("foobar", "", "foobar/**")},
			[]vocab.BoundedContext{
				{Name: "foo_bar", Definition: "Foo bar."},
				{Name: "foobar", Definition: "Foobar."},
				{Name: "billing", Definition: "Billing."},
			},
			[]string{"foo_bar/a.go", "foobar/b.go"},
		)
		if len(noTheft.Contexts) != 2 ||
			noTheft.Contexts[0].Context != "billing" || !reflect.DeepEqual(noTheft.Contexts[0].Zones, []string{"foo_bar"}) ||
			noTheft.Contexts[1].Context != "foobar" || !reflect.DeepEqual(noTheft.Contexts[1].Zones, []string{"foobar"}) {
			t.Fatalf("explicit override on exact-named zone must not fall back to steal sibling: got=%+v", noTheft)
		}
	})
}
