package lipgloss

import (
	"bytes"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/delivery/cli"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// The Lipgloss renderer speaks the same grammar as the plain one and
// colors the anchors: a found source as a path, a missing one at
// warning weight.
func TestLipglossContextScopedDomainGrammarAndAnchorColors(t *testing.T) {
	dk := &application.DomainKnowledge{
		Source:  "domain.arclint.yaml",
		Counts:  vocab.Counts{Contexts: 2, Aggregates: 1, Entities: 1, ValueObjects: 2, Invariants: 3},
		Scoped:  true,
		Shown:   vocab.Counts{Contexts: 1, Aggregates: 1, Entities: 1, ValueObjects: 1, Invariants: 3},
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
		}},
		Unanchored: []application.UnanchoredContract{
			{Kind: application.ContractInvariant, Context: "catalog", Owner: "Event", Key: "one-venue", Statement: "An Event has one Venue.", Expected: "method OneVenue on Event"},
			{Kind: application.ContractInvariant, Context: "catalog", Owner: "Price", Key: "never-negative", Statement: "A Price is never negative.", Expected: "constructor of Price"},
		},
	}
	var buf bytes.Buffer
	err := ansiRenderer().Render(&buf, cli.ContextReport{Context: application.ArchitecturalContext{Scope: "m/event.go", Domain: dk}})
	if err != nil {
		t.Fatal(err)
	}
	raw := buf.String()
	if !strings.Contains(raw, "\x1b[33mmissing\x1b[0m") {
		t.Errorf("missing is not rendered in the warning color: %q", raw)
	}
	if !strings.Contains(raw, "\x1b[36;2mevent/event.go:90\x1b[0m") && !strings.Contains(raw, "\x1b[2;36mevent/event.go:90\x1b[0m") {
		t.Errorf("a found source is not rendered as a path: %q", raw)
	}
	out := stripANSI(raw)
	for _, want := range []string{
		"project domain (domain.arclint.yaml): 1 of 2 contexts, 1 of 1 aggregate, 1 of 1 entity, 1 of 2 value objects, 3 of 3 invariants declared here; --full shows the whole model\n",
		"    aggregates: Event (EventID; Organizer)\n",
		"      published-frozen (Event): A published Event never changes. event/event.go:90\n",
		"      one-venue (Event): An Event has one Venue. missing\n",
		"      never-negative (Price): A Price is never negative. missing\n",
		"  unanchored contracts: 2 missing\n",
		"    missing: invariant one-venue of Event (context catalog)\n",
		"      expected method OneVenue on Event\n",
		"    missing: invariant never-negative of Price (context catalog)\n",
		"      expected constructor of Price\n",
		"    arclint check reports each as a Violation of the built-in rule of its block\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("grammar lacks %q:\n%s", want, out)
		}
	}
}

func TestLipglossContextRendersZoneContextAffiliatedDomainAndTerrain(t *testing.T) {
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
			Coverage: application.DependencyCoverage{Scope: "repository", FilesWithImports: 1, SourceFiles: 1, Complete: true},
			Terrain: []application.RuntimeTerrain{{
				Runtime: "go", SourceFiles: 1, FilesWithImports: 1, Complete: true,
				Contexts: []application.ContextFootprint{{
					Context: "skill", Zones: []string{"skill_app"}, DirectoryRoots: []string{"skill/app"}, FileCount: 1,
				}},
				ZoneConsumers: []application.ZoneConsumers{{Zone: "skill_app", Consumers: []string{}}},
			}},
		},
	}
	var buf bytes.Buffer
	if err := ansiRenderer().Render(&buf, cli.ContextReport{Context: ctx}); err != nil {
		t.Fatal(err)
	}
	out := stripANSI(buf.String())
	for _, want := range []string{
		"zone skill_app\n  context: skill\n  paths: skill/app/**\n",
		"1 of 1 context, 1 of 1 aggregate affiliated here; --full shows the whole model",
		"  affiliated context skill (via zone skill_app):\n",
		"  terrain (go; 1/1 source files analyzed; complete within scan: true):\n",
		"      skill: zones skill_app; roots skill/app (1 file)\n",
		"      skill_app: none\n",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("lipgloss context output lacks %q:\n%s", want, out)
		}
	}
}

func TestLipglossContextRendersExtensionWithAndRationale(t *testing.T) {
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
					With:           map[string]any{"packages": []any{"os", "net"}},
				},
				Reason: "selects the file through Zone(s) domain",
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
	if err := ansiRenderer().Render(&buf, cli.ContextReport{Context: ctx}); err != nil {
		t.Fatal(err)
	}
	out := stripANSI(buf.String())
	want := strings.Join([]string{
		"",
		"applicable rules:",
		"  domain/no-io [extension/error/heuristic]: selects the file through Zone(s) domain",
		"    with: packages: [os, net]",
		"    rationale: Domain performs no I/O; adapters do.",
		"  source/snake-case [naming/error/exact]: selects the file through Zone(s) source",
		"",
	}, "\n")
	if !strings.HasSuffix(out, want) {
		t.Fatalf("got:\n%s\nwant suffix:\n%s", out, want)
	}
}
