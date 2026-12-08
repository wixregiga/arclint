package plain

import (
	"bytes"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/delivery/cli"
	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// scopedKnowledge is a worksite projection carrying every anchor
// outcome: a found aggregate invariant, a missing aggregate invariant,
// a missing value object invariant, a found assertion, and a missing
// specification.
func scopedKnowledge() *application.DomainKnowledge {
	return &application.DomainKnowledge{
		Source:  "domain.arclint.yaml",
		Counts:  vocab.Counts{Contexts: 2, Aggregates: 2, Entities: 1, ValueObjects: 3, Invariants: 5, Assertions: 1, Specifications: 1, Relations: 1},
		Scoped:  true,
		Shown:   vocab.Counts{Contexts: 1, Aggregates: 1, Entities: 1, ValueObjects: 1, Invariants: 3, Assertions: 1, Specifications: 1, Relations: 1},
		Located: true,
		Contexts: []application.DomainContextKnowledge{{
			Name:         "catalog",
			Aggregates:   []application.DomainAggregateRef{{Name: "Event", Identity: "EventID", Entities: []string{"Organizer"}}},
			ValueObjects: []string{"Price"},
			Invariants: []application.DomainInvariantRef{
				{Key: "published-frozen", Statement: "A published Event never changes.", Owner: "Event", OwnerConcept: vocab.ConceptAggregate, Source: "event/event.go:90", Anchor: application.AnchorFound},
				{Key: "one-venue", Statement: "An Event has one Venue.", Owner: "Event", OwnerConcept: vocab.ConceptAggregate, Anchor: application.AnchorMissing},
				{Key: "never-negative", Statement: "A Price is never negative.", Owner: "Price", OwnerConcept: vocab.ConceptValueObject, Anchor: application.AnchorMissing},
			},
			Assertions: []application.DomainAssertionRef{
				{Key: "capacity-fits", Statement: "Capacity fits the venue.", Owner: "Event", On: "Publish", Source: "event/publish.go:12", Anchor: application.AnchorFound},
			},
			Specifications: []application.DomainSpecificationRef{{Name: "LateOrder", Anchor: application.AnchorMissing}},
		}},
		Relations: []application.DomainRelationRef{{From: "catalog", To: "billing", Kind: "conformist"}},
		Unanchored: []application.UnanchoredContract{
			{Kind: application.ContractInvariant, Context: "catalog", Owner: "Event", Key: "one-venue", Statement: "An Event has one Venue.", Expected: "method OneVenue on Event"},
			{Kind: application.ContractInvariant, Context: "catalog", Owner: "Price", Key: "never-negative", Statement: "A Price is never negative.", Expected: "constructor of Price"},
			{Kind: application.ContractSpecification, Context: "catalog", Name: "LateOrder", Expected: "satisfaction method on LateOrder"},
		},
		UsesLocated: true,
		Used: []application.DomainUseRef{
			{
				Context: "billing", Name: "Invoice", Role: conformance.UsedAggregate,
				Sites: []application.DomainUseSite{
					{Path: "m/event.go", Line: 14, Way: conformance.UseByCall, Via: "Bill"},
					{Path: "m/event.go", Line: 14, Way: conformance.UseByCall, Via: "Total"},
					{Path: "m/event.go", Line: 20, Way: conformance.UseByCall, Via: "Bill"},
					{Path: "m/other.go", Line: 3, Way: conformance.UseByField, Via: "field Ledger.Invoice"},
				},
				Invariants: []application.DomainInvariantRef{
					{Key: "totals-match", Statement: "An Invoice total matches its lines.", Owner: "Invoice", OwnerConcept: vocab.ConceptAggregate, Source: "billing/invoice.go:40", Anchor: application.AnchorFound},
				},
				Assertions: []application.DomainAssertionRef{
					{Key: "issued-once", Statement: "An Invoice is issued once.", Owner: "Invoice", On: "Issue", Anchor: application.AnchorMissing},
				},
			},
			{
				Context: "billing", Name: "InvoiceLine", Role: conformance.UsedEntity, Aggregates: []string{"Invoice"},
				Sites: []application.DomainUseSite{{Path: "m/event.go", Line: 22, Way: conformance.UseByCall, Via: "Amount"}},
			},
		},
		Undetermined: []application.UndeterminedUseRef{
			{Path: "m/broken.go", What: "file", Reason: "the file does not parse: unexpected EOF"},
			{Path: "m/event.go", Line: 30, What: "call run", Reason: "run has no declared type"},
			{Path: "m/event.go", Line: 31, What: "call run", Reason: "run has no declared type"},
		},
	}
}

func TestPlainContextScopedDomainBytes(t *testing.T) {
	var buf bytes.Buffer
	err := New().Render(&buf, cli.ContextReport{Context: application.ArchitecturalContext{
		Scope:     "m/event.go",
		Paths:     []application.PathBinding{{Path: "m/event.go", Zones: []string{"m"}}},
		Languages: []string{"go"},
		RuleCount: 1,
		Zones:     []application.ZonePolicy{{Name: "m", Paths: []string{"m/**"}, External: "allow", Stdlib: "allow"}},
		Domain:    scopedKnowledge(),
	}})
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"scope: m/event.go",
		"  m/event.go → m",
		"languages: go",
		"configured rules: 1",
		"",
		"zone m",
		"  paths: m/**",
		"",
		"project domain (domain.arclint.yaml): 1 of 2 contexts, 1 of 2 aggregates, 1 of 1 entity, 1 of 3 value objects, 3 of 5 invariants, 1 of 1 assertion, 1 of 1 specification declared here; 2 entries used here, 3 references undetermined; --full shows the whole model",
		"  declared here, context catalog:",
		"    aggregates: Event (EventID; Organizer)",
		"    value objects: Price",
		"    invariants:",
		"      published-frozen (Event): A published Event never changes. event/event.go:90",
		"      one-venue (Event): An Event has one Venue. missing",
		"      never-negative (Price): A Price is never negative. missing",
		"    assertions:",
		"      capacity-fits (Event, on Publish): Capacity fits the venue. event/publish.go:12",
		"    specifications:",
		"      LateOrder missing",
		"  relation: catalog -[conformist]-> billing",
		"  used here, context billing:",
		"    aggregate Invoice: m/event.go:14,20; m/other.go:3",
		"      invariant totals-match (Invoice): An Invoice total matches its lines. billing/invoice.go:40",
		"      assertion issued-once (Invoice, on Issue): An Invoice is issued once. missing",
		"    entity InvoiceLine of aggregate Invoice: m/event.go:22",
		"  undetermined here: 3 references may be uses that resolution cannot confirm",
		"    m/broken.go: the file does not parse: unexpected EOF",
		"    m/event.go:30,31: run has no declared type",
		"  unanchored contracts: 3 missing",
		"    missing: invariant one-venue of Event (context catalog)",
		"      expected method OneVenue on Event",
		"    missing: invariant never-negative of Price (context catalog)",
		"      expected constructor of Price",
		"    missing: specification LateOrder (context catalog)",
		"      expected satisfaction method on LateOrder",
		"    arclint check reports each as a Violation of the built-in rule of its block",
		"",
	}, "\n")
	if buf.String() != want {
		t.Fatalf("bytes =\n%s\nwant\n%s", buf.String(), want)
	}
}

func TestPlainContextEmptyScopeAndWholeModelHeadlines(t *testing.T) {
	empty := &application.DomainKnowledge{
		Source:      "domain.arclint.yaml",
		Counts:      vocab.Counts{Contexts: 2, Aggregates: 1, Entities: 2, ValueObjects: 3, Invariants: 5},
		Scoped:      true,
		Located:     true,
		UsesLocated: true,
	}
	var buf bytes.Buffer
	if err := New().Render(&buf, cli.ContextReport{Context: application.ArchitecturalContext{Scope: "elsewhere.go", Domain: empty}}); err != nil {
		t.Fatal(err)
	}
	want := "project domain (domain.arclint.yaml): nothing recorded is declared or used here; --full shows the whole model (2 contexts · 1 aggregate · 2 entities · 3 value objects · 5 invariants)\n"
	if !strings.Contains(buf.String(), want) {
		t.Fatalf("empty-scope headline absent from %q", buf.String())
	}

	// A worksite declaring nothing still names what it uses, apart
	// from the declared listing it has none of.
	usesOnly := scopedKnowledge()
	usesOnly.Shown, usesOnly.Contexts, usesOnly.Relations, usesOnly.Unanchored = vocab.Counts{}, nil, nil, nil
	usesOnly.Used, usesOnly.Undetermined = usesOnly.Used[:1], nil
	buf.Reset()
	if err := New().Render(&buf, cli.ContextReport{Context: application.ArchitecturalContext{Scope: "m/event.go", Domain: usesOnly}}); err != nil {
		t.Fatal(err)
	}
	want = "project domain (domain.arclint.yaml): nothing recorded is declared here; 1 entry used here; --full shows the whole model (2 contexts · 2 aggregates · 1 entity · 3 value objects · 5 invariants · 1 assertion · 1 specification · 1 relation)\n" +
		"  used here, context billing:\n" +
		"    aggregate Invoice: m/event.go:14,20; m/other.go:3\n"
	if !strings.Contains(buf.String(), want) {
		t.Fatalf("uses-only listing absent from %q", buf.String())
	}
	if strings.Contains(buf.String(), "declared here, context") {
		t.Fatalf("a worksite declaring nothing lists no declared context: %q", buf.String())
	}

	whole := scopedKnowledge()
	whole.Scoped = false
	whole.Shown = whole.Counts
	whole.UsesLocated, whole.Used, whole.Undetermined = false, nil, nil
	buf.Reset()
	if err := New().Render(&buf, cli.ContextReport{Context: application.ArchitecturalContext{Scope: "repository", Domain: whole}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "project domain (domain.arclint.yaml): 2 contexts · 2 aggregates · 1 entity · 3 value objects · 5 invariants · 1 assertion · 1 specification · 1 relation\n") {
		t.Fatalf("whole-model headline absent from %q", buf.String())
	}
	if strings.Contains(buf.String(), "--full") {
		t.Fatalf("a whole listing must not point at --full: %q", buf.String())
	}
}

func TestPlainContextUnlocatedDomainCarriesNoAnchors(t *testing.T) {
	dk := &application.DomainKnowledge{
		Source: "domain.arclint.yaml",
		Counts: vocab.Counts{Contexts: 1, ValueObjects: 1, Invariants: 1},
		Shown:  vocab.Counts{Contexts: 1, ValueObjects: 1, Invariants: 1},
		Contexts: []application.DomainContextKnowledge{{
			Name:         "catalog",
			ValueObjects: []string{"Price"},
			Invariants:   []application.DomainInvariantRef{{Key: "never-negative", Statement: "A Price is never negative.", Owner: "Price", OwnerConcept: vocab.ConceptValueObject}},
		}},
	}
	var buf bytes.Buffer
	if err := New().Render(&buf, cli.ContextReport{Context: application.ArchitecturalContext{Scope: "repository", Domain: dk}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "      never-negative (Price): A Price is never negative.\n") {
		t.Fatalf("an unlocated contract must print bare: %q", buf.String())
	}
	if strings.Contains(buf.String(), "unanchored") || strings.Contains(buf.String(), "missing") {
		t.Fatalf("an unlocated projection must not report anchors: %q", buf.String())
	}
}

// The overview prints each contract's anchor under it: the source when
// a declaration carries it, "missing" when none does.
func TestPlainDomainOverviewSourcePhrases(t *testing.T) {
	lang, err := vocab.NewUbiquitousLanguage("boxoffice", "", []vocab.BoundedContext{{
		Name:       "catalog",
		Definition: "What is on sale.",
		Aggregates: []vocab.Aggregate{{
			Name: "Event", Definition: "A show.", Identity: "EventID",
			Invariants: []vocab.Invariant{
				{Key: "published-frozen", Statement: "A published Event never changes."},
				{Key: "one-venue", Statement: "An Event has one Venue."},
			},
			Assertions: []vocab.Assertion{{Key: "capacity-fits", On: "Publish", Statement: "Capacity fits the venue."}},
		}},
		ValueObjects: []vocab.ValueObject{{
			Name: "Price", Definition: "Whole cents.",
			Invariants: []vocab.Invariant{{Key: "never-negative", Statement: "A Price is never negative."}},
		}},
		Specifications: []vocab.Specification{{Name: "LateOrder", Definition: "An order placed after doors open."}},
	}}, nil)
	if err != nil {
		t.Fatalf("NewUbiquitousLanguage: %v", err)
	}
	var buf bytes.Buffer
	err = New().Render(&buf, cli.DomainOverviewReport{Overview: application.DomainOverview{
		Found:    true,
		Source:   "domain.arclint.yaml",
		Counts:   lang.Counts(),
		Language: lang,
		Matrix:   scopedKnowledge(),
	}})
	if err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"Project domain: boxoffice\n",
		"1 context · 1 aggregate · 1 value object · 3 invariants · 1 assertion · 1 specification\n",
		"      published-frozen  A published Event never changes.\n        source: event/event.go:90\n",
		"      one-venue  An Event has one Venue.\n        source: missing\n",
		"      capacity-fits (on Publish)  Capacity fits the venue.\n        source: event/publish.go:12\n",
		"      invariant never-negative  A Price is never negative.\n        source: missing\n",
		"    LateOrder  An order placed after doors open.\n      source: missing\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("overview lacks %q:\n%s", want, out)
		}
	}
}

// A value object names every aggregate whose identity it is, a
// repository every aggregate it serves, and a used contract the tests
// that verify it, as a declared one does.
func TestPlainContextNamesEveryAggregateAnIdentityIdentifies(t *testing.T) {
	d := &application.DomainKnowledge{
		Source: "domain.arclint.yaml", Counts: vocab.Counts{Contexts: 1}, Scoped: true, Located: true, UsesLocated: true,
		Used: []application.DomainUseRef{{
			Context: "skill", Name: "ItemAddress", Role: conformance.UsedValueObject, Identifies: []string{"Artifact", "Skill"},
			Sites: []application.DomainUseSite{{Path: "app/uninstall.go", Line: 14, Way: conformance.UseByField, Via: "UninstallItem.Address"}},
			Invariants: []application.DomainInvariantRef{{
				Key: "distinct", Statement: "An ItemAddress is distinct.", Owner: "ItemAddress", OwnerConcept: vocab.ConceptValueObject,
				VerifiedBy: []string{"TestItemAddressIsDistinct"}, Source: "skill/item_address.go:30", Anchor: application.AnchorFound,
			}},
		}, {
			Context: "skill", Name: "Store", Role: conformance.UsedRepository, Aggregates: []string{"Artifact", "Skill"},
			Sites: []application.DomainUseSite{{Path: "app/uninstall.go", Line: 20, Way: conformance.UseByCall, Via: "Remove"}},
		}},
	}
	var buf bytes.Buffer
	if err := New().Render(&buf, cli.ContextReport{Context: application.ArchitecturalContext{Scope: "app/uninstall.go", Domain: d}}); err != nil {
		t.Fatal(err)
	}
	if want := "    value object ItemAddress, identity of Artifact and Skill: app/uninstall.go:14\n" +
		"      invariant distinct (ItemAddress): An ItemAddress is distinct. skill/item_address.go:30\n" +
		"        verified by: TestItemAddressIsDistinct (arclint checks that each test exists, not what it proves)\n" +
		"    repository Store of aggregates Artifact and Skill: app/uninstall.go:20\n"; !strings.Contains(buf.String(), want) {
		t.Fatalf("output lacks %q:\n%s", want, buf.String())
	}
}

func TestPlainContextRendersZoneContextAffiliatedDomainAndTerrain(t *testing.T) {
	ctx := application.ArchitecturalContext{
		Scope:     "skill/app/install.go",
		Languages: []string{"go"},
		RuleCount: 1,
		Zones: []application.ZonePolicy{
			{Name: "skill_app", Context: "skill", Paths: []string{"skill/app/**"}, External: "allow", Stdlib: "allow"},
		},
		Domain: &application.DomainKnowledge{
			Source:  "domain.arclint.yaml",
			Counts:  vocab.Counts{Contexts: 1, Aggregates: 1},
			Scoped:  true,
			Shown:   vocab.Counts{Contexts: 1, Aggregates: 1},
			Located: true,
			Contexts: []application.DomainContextKnowledge{{
				Name:            "skill",
				AffiliatedZones: []string{"skill_app"},
				Aggregates:      []application.DomainAggregateRef{{Name: "Skill", Identity: "SkillID"}},
			}},
		},
		Dependencies: &application.ObservedDependencies{
			Coverage: application.DependencyCoverage{Scope: "repository", FilesWithImports: 2, SourceFiles: 2, Complete: true},
			Terrain: []application.RuntimeTerrain{{
				Runtime: "go", SourceFiles: 2, FilesWithImports: 2, Complete: true,
				Contexts: []application.ContextFootprint{{
					Context: "skill", Zones: []string{"skill_app"}, DirectoryRoots: []string{"skill/app"}, FileCount: 1,
				}},
				Unattributed: application.UnattributedTerrain{
					Zones: []string{"shared"}, DirectoryRoots: []string{"shared"}, FileCount: 1,
				},
				ZoneConsumers: []application.ZoneConsumers{
					{Zone: "shared", Consumers: []string{"skill_app"}},
					{Zone: "skill_app", Consumers: []string{}},
				},
			}},
		},
	}
	var buf bytes.Buffer
	if err := New().Render(&buf, cli.ContextReport{Context: ctx}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"zone skill_app\n  context: skill\n  paths: skill/app/**\n",
		"1 of 1 context, 1 of 1 aggregate affiliated here; --full shows the whole model",
		"  affiliated context skill (via zone skill_app):\n",
		"  terrain (go; 2/2 source files analyzed; complete within scan: true):\n",
		"      skill: zones skill_app; roots skill/app (1 file)\n",
		"      unattributed: zones shared; roots shared (1 file)\n",
		"      shared: skill_app\n",
		"      skill_app: none\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("plain context output lacks %q:\n%s", want, out)
		}
	}
}

func TestPlainContextRendersExtensionWithAndRationale(t *testing.T) {
	ctx := application.ArchitecturalContext{
		Scope: "domain/order.go",
		Rules: []application.AppliedRule{
			{
				Summary: application.RuleSummary{
					ID:             "domain/no-io",
					Type:           "extension",
					Severity:       "error",
					AssuranceLabel: "heuristic",
					Rationale:      "Domain performs no I/O; adapters do.",
					With:           map[string]any{"packages": []any{"os", "net"}, "limit": 1},
				},
				Reason: "selects the file through Zone(s) domain",
			},
			{
				Summary: application.RuleSummary{
					ID:             "web/layout",
					Type:           "extension",
					Severity:       "error",
					AssuranceLabel: "heuristic",
					Rationale:      "Layout follows FSD.",
				},
				Reason: "selects the file repository-wide",
			},
			{
				Summary: application.RuleSummary{
					ID:             "source/snake-case",
					Type:           "naming",
					Severity:       "error",
					AssuranceLabel: "exact",
					Rationale:      "Go files use snake_case.",
				},
				Reason: "selects the file through Zone(s) source",
			},
		},
	}
	var buf bytes.Buffer
	if err := New().Render(&buf, cli.ContextReport{Context: ctx}); err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"",
		"applicable rules:",
		"  domain/no-io [extension/error/heuristic]: selects the file through Zone(s) domain",
		"    with: limit: 1, packages: [os, net]",
		"    rationale: Domain performs no I/O; adapters do.",
		"  web/layout [extension/error/heuristic]: selects the file repository-wide",
		"    rationale: Layout follows FSD.",
		"  source/snake-case [naming/error/exact]: selects the file through Zone(s) source",
		"",
	}, "\n")
	if !strings.HasSuffix(buf.String(), want) {
		t.Fatalf("got:\n%s\nwant suffix:\n%s", buf.String(), want)
	}
}
