package main

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/application"
)

func bskilledFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write(t, root, "go.mod", "module example.test/bskilled\n\ngo 1.23\n")
	write(t, root, "rules.arclint.yaml", `runtime: [go, ts]
zones:
  skill:
    paths: "internal/skill/domain/**"
    description: "Skill domain model."
  skill_app:
    paths: "internal/skill/app/**"
    description: "Skill application use cases."
    context: skill
  skill_outbound:
    paths: "internal/skill/outbound/**"
    description: "Skill outbound HTTP adapter."
    context: skill
  catalog_domain:
    paths: "internal/domain/catalog/**"
    description: "Catalog domain model."
    context: catalog
  catalog_ports:
    paths: "internal/ports/catalog/**"
    description: "Catalog ports."
    context: catalog
  catalog_outbound:
    paths: "internal/outbound/catalog/**"
    description: "Catalog outbound store."
    context: catalog
  shared:
    paths: "internal/shared/**"
    description: "Shared utilities."
  composition:
    paths: "cmd/**"
    description: "Composition root."
  web_ui:
    paths: "web/src/**"
    description: "Web UI."
    context: web
rules:
  skill/isolated:
    on: skill
    imports:
      internal: []
      external: forbid
`)
	write(t, root, "domain.arclint.yaml", `version: 1
project: bskilled
contexts:
  skill:
    definition: "Managing skills."
    aggregates:
      Skill:
        definition: "A skill."
        identity: SkillID
        invariants:
          authored-name: "A Skill always carries a name."
    value_objects:
      SkillID:
        definition: "Skill identifier."
  catalog:
    definition: "Listing available skills."
    aggregates:
      Listing:
        definition: "One catalog listing."
        identity: ListingID
        invariants:
          listed-slug: "A Listing carries a slug."
    value_objects:
      ListingID:
        definition: "Listing identifier."
  web:
    definition: "Browser UI."
`)
	write(t, root, "internal/skill/domain/skill.go", `package domain

type SkillID string

type Skill struct {
	ID   SkillID
	Name string
}

func NewSkill(id SkillID, name string) (Skill, error) {
	s := Skill{ID: id, Name: name}
	if err := s.EnsureAuthoredName(); err != nil {
		return Skill{}, err
	}
	return s, nil
}

func (s Skill) EnsureAuthoredName() error { return nil }
`)
	write(t, root, "internal/skill/app/install.go", `package app

import (
	"example.test/bskilled/internal/shared"
	"example.test/bskilled/internal/skill/domain"
	"example.test/bskilled/internal/skill/outbound"
)

func Install(id domain.SkillID) error {
	_ = shared.TraceID()
	_ = outbound.Client{}
	return nil
}
`)
	write(t, root, "internal/skill/outbound/client.go", `package outbound

import (
	"net/http"

	"example.test/bskilled/internal/shared"
)

// DTO sharing the domain name must not confuse domain checks.
type Skill struct{}

type Client struct{ HTTP *http.Client }

func NewClient() Client {
	_ = shared.TraceID()
	return Client{}
}
`)
	write(t, root, "internal/domain/catalog/listing.go", `package catalog

type ListingID string

type Listing struct {
	ID   ListingID
	Slug string
}

func NewListing(id ListingID, slug string) (Listing, error) {
	l := Listing{ID: id, Slug: slug}
	if err := l.EnsureListedSlug(); err != nil {
		return Listing{}, err
	}
	return l, nil
}

func (l Listing) EnsureListedSlug() error { return nil }
`)
	write(t, root, "internal/ports/catalog/store.go", `package catalog

import (
	"example.test/bskilled/internal/domain/catalog"
	"example.test/bskilled/internal/shared"
)

type Store interface {
	Find(id catalog.ListingID) (catalog.Listing, error)
}

func Tag() string { return shared.TraceID() }
`)
	write(t, root, "internal/outbound/catalog/memory.go", `package memcatalog

import (
	"net/http"

	domcatalog "example.test/bskilled/internal/domain/catalog"
	portcatalog "example.test/bskilled/internal/ports/catalog"
)

var (
	_ = http.StatusOK
	_ portcatalog.Store
	_ = domcatalog.ListingID("")
)
`)
	write(t, root, "internal/shared/trace.go", "package shared\n\nfunc TraceID() string { return \"t\" }\n")
	write(t, root, "cmd/bskilled/main.go", `package main

import "example.test/bskilled/internal/skill/app"

func main() { _ = app.Install("s1") }
`)
	write(t, root, "web/src/index.ts", "import { label } from './label';\nexport const title = label();\n")
	write(t, root, "web/src/label.ts", "export function label(): string { return 'bskilled'; }\n")
	return root
}

func TestZoneContextAffiliationAndTerrainEndToEnd(t *testing.T) {
	root := bskilledFixture(t)

	// 1. Real check passes: affiliated adapter/app zones do NOT trigger
	// domain_isolation or terms-declared-in-code false positives.
	stdout, stderr, code := runBin(t, root, os.Environ(), "check", ".", "--format", "json")
	if code != 0 {
		t.Fatalf("check failed (exit %d):\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
	var diags []diagnosticDoc
	if err := json.Unmarshal([]byte(stdout), &diags); err != nil {
		t.Fatalf("check json: %v\n%s", err, stdout)
	}
	for _, d := range diags {
		if d.Kind == "violation" && d.Status == "active" {
			t.Fatalf("unexpected active violation: %+v", d)
		}
	}

	// 2. Worksite context on affiliated non-domain path surfaces the owning
	// context cleanly with real anchors and without misstating declaration site.
	stdout, stderr, code = runBin(t, root, os.Environ(), "context", "internal/skill/app/install.go")
	if code != 0 {
		t.Fatalf("context worksite failed (exit %d): %s\n%s", code, stdout, stderr)
	}
	for _, want := range []string{
		"zone skill_app: Skill application use cases.\n  context: skill\n  paths: internal/skill/app/**",
		"  affiliated context skill (via zone skill_app):",
		"    aggregates: Skill (SkillID)",
		"      authored-name (Skill): A Skill always carries a name. internal/skill/domain/skill.go:",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("worksite context output lacks %q:\n%s", want, stdout)
		}
	}
	if strings.Contains(stdout, "unanchored contracts:") {
		t.Errorf("affiliated context falsely reported unanchored contracts:\n%s", stdout)
	}

	// 3. Worksite --zone on affiliated horizontal zone surfaces catalog context.
	stdout, stderr, code = runBin(t, root, os.Environ(), "context", "--zone", "catalog_outbound", "--format", "json")
	if code != 0 {
		t.Fatalf("context --zone catalog_outbound failed (exit %d): %s\n%s", code, stdout, stderr)
	}
	var zoneCtx struct {
		Zones  []application.ZonePolicy `json:"Zones"`
		Domain struct {
			Scoped   bool `json:"scoped"`
			Contexts []struct {
				Name            string   `json:"name"`
				AffiliatedZones []string `json:"affiliatedZones"`
			} `json:"contexts"`
		} `json:"domain"`
	}
	if err := json.Unmarshal([]byte(stdout), &zoneCtx); err != nil {
		t.Fatalf("zone context json: %v\n%s", err, stdout)
	}
	if len(zoneCtx.Zones) != 1 || zoneCtx.Zones[0].Context != "catalog" {
		t.Fatalf("ZonePolicy = %+v", zoneCtx.Zones)
	}
	if !zoneCtx.Domain.Scoped || len(zoneCtx.Domain.Contexts) != 1 ||
		zoneCtx.Domain.Contexts[0].Name != "catalog" ||
		!reflect.DeepEqual(zoneCtx.Domain.Contexts[0].AffiliatedZones, []string{"catalog_outbound"}) {
		t.Fatalf("affiliated domain = %+v", zoneCtx.Domain)
	}

	// 4. context --dependencies emits raw per-runtime terrain in JSON and human output.
	stdout, stderr, code = runBin(t, root, os.Environ(), "context", "--dependencies", "--format", "json")
	if code != 0 {
		t.Fatalf("context --dependencies json failed (exit %d): %s\n%s", code, stdout, stderr)
	}
	var depsReport struct {
		Dependencies *application.ObservedDependencies `json:"dependencies"`
	}
	if err := json.Unmarshal([]byte(stdout), &depsReport); err != nil {
		t.Fatalf("deps json: %v\n%s", err, stdout)
	}
	terrain := depsReport.Dependencies.Terrain
	if len(terrain) != 2 || terrain[0].Runtime != "go" || terrain[1].Runtime != "typescript" {
		t.Fatalf("terrain runtimes = %+v", terrain)
	}
	goT := terrain[0]
	if !goT.Complete || goT.SourceFiles != 8 || len(goT.Contexts) != 2 {
		t.Fatalf("go terrain = %+v", goT)
	}
	if goT.Contexts[0].Context != "catalog" ||
		!reflect.DeepEqual(goT.Contexts[0].Zones, []string{"catalog_domain", "catalog_outbound", "catalog_ports"}) ||
		!reflect.DeepEqual(goT.Contexts[0].DirectoryRoots, []string{"internal/domain/catalog", "internal/outbound/catalog", "internal/ports/catalog"}) {
		t.Fatalf("catalog footprint = %+v", goT.Contexts[0])
	}
	if goT.Contexts[1].Context != "skill" ||
		!reflect.DeepEqual(goT.Contexts[1].Zones, []string{"skill", "skill_app", "skill_outbound"}) ||
		!reflect.DeepEqual(goT.Contexts[1].DirectoryRoots, []string{"internal/skill/app", "internal/skill/domain", "internal/skill/outbound"}) {
		t.Fatalf("skill footprint = %+v", goT.Contexts[1])
	}
	if !reflect.DeepEqual(goT.Unattributed.Zones, []string{"composition", "shared"}) {
		t.Fatalf("go unattributed zones = %+v", goT.Unattributed)
	}
	consumers := map[string][]string{}
	for _, zc := range goT.ZoneConsumers {
		consumers[zc.Zone] = zc.Consumers
	}
	if !reflect.DeepEqual(consumers["shared"], []string{"catalog_ports", "skill_app", "skill_outbound"}) ||
		!reflect.DeepEqual(consumers["skill"], []string{"skill_app"}) ||
		!reflect.DeepEqual(consumers["skill_app"], []string{"composition"}) {
		t.Fatalf("go consumers = %v", consumers)
	}
	tsT := terrain[1]
	if tsT.SourceFiles != 2 || len(tsT.Contexts) != 1 || tsT.Contexts[0].Context != "web" || !reflect.DeepEqual(tsT.Contexts[0].DirectoryRoots, []string{"web/src"}) {
		t.Fatalf("ts terrain = %+v", tsT)
	}

	stdout, stderr, code = runBin(t, root, os.Environ(), "context", "--dependencies")
	if code != 0 {
		t.Fatalf("context --dependencies human failed (exit %d): %s\n%s", code, stdout, stderr)
	}
	for _, want := range []string{
		"  terrain (go; 8/8 source files analyzed; complete within scan: true):",
		"      catalog: zones catalog_domain, catalog_outbound, catalog_ports; roots internal/domain/catalog, internal/outbound/catalog, internal/ports/catalog (3 files)",
		"      skill: zones skill, skill_app, skill_outbound; roots internal/skill/app, internal/skill/domain, internal/skill/outbound (3 files)",
		"      shared: catalog_ports, skill_app, skill_outbound",
		"  terrain (typescript; 2/2 source files analyzed; complete within scan: true):",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("human dependencies terrain lacks %q:\n%s", want, stdout)
		}
	}

	// 5. agents md displays context affiliation cleanly.
	stdout, stderr, code = runBin(t, root, os.Environ(), "agents", "md")
	if code != 0 {
		t.Fatalf("agents md failed (exit %d): %s\n%s", code, stdout, stderr)
	}
	if !strings.Contains(stdout, "- **skill_app**: Skill application use cases. (context skill; paths internal/skill/app/**)") {
		t.Errorf("agents md missing zone context:\n%s", stdout)
	}

	// 6. If the domain model imports its affiliated outbound zone, domain_isolation still catches it.
	write(t, root, "internal/skill/domain/skill.go", `package domain

import "example.test/bskilled/internal/skill/outbound"

var _ = outbound.Client{}

type SkillID string
type Skill struct { ID SkillID; Name string }
func NewSkill(id SkillID, name string) (Skill, error) { return Skill{ID: id, Name: name}, nil }
func (s Skill) EnsureAuthoredName() error { return nil }
`)
	stdout, stderr, code = runBin(t, root, os.Environ(), "check", ".")
	if code == 0 || !strings.Contains(stdout, "domain_isolation/model-imports-nothing-outside-itself") {
		t.Fatalf("expected domain_isolation violation when domain imports affiliated outbound, exit=%d\nstdout: %s\nstderr: %s", code, stdout, stderr)
	}
}

func TestZoneContextValidationErrorsEndToEnd(t *testing.T) {
	t.Run("unknown context", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, "domain.arclint.yaml", "version: 1\nproject: p\ncontexts:\n  skill:\n    definition: Skills.\n")
		write(t, root, "rules.arclint.yaml", "runtime: [go]\nzones:\n  skill_app:\n    paths: app/**\n    context: ghost\n")
		_, stderr, code := runBin(t, root, os.Environ(), "check", ".")
		if code != 2 || !strings.Contains(stderr, "is not a recorded bounded context") {
			t.Fatalf("exit=%d stderr=%s", code, stderr)
		}
	})

	t.Run("contradictory zone name", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, "domain.arclint.yaml", "version: 1\nproject: p\ncontexts:\n  skill:\n    definition: Skills.\n  catalog:\n    definition: Catalog.\n")
		write(t, root, "rules.arclint.yaml", "runtime: [go]\nzones:\n  skill:\n    paths: skill/**\n    context: catalog\n")
		_, stderr, code := runBin(t, root, os.Environ(), "check", ".")
		if code != 2 || !strings.Contains(stderr, "matches bounded context") {
			t.Fatalf("exit=%d stderr=%s", code, stderr)
		}
	})

	t.Run("pattern file rejects context", func(t *testing.T) {
		root := t.TempDir()
		write(t, root, ".arclint/patterns/acme/vertical/pattern.yaml", `pattern:
  namespace: acme
  name: vertical
  version: 1.0.0
zones:
  domain:
    description: "Domain core."
    context: skill
rules:
  domain/isolated:
    on: domain
    imports:
      internal: []
`)
		_, stderr, code := runBin(t, root, os.Environ(), "patterns")
		if code == 0 || !strings.Contains(stderr, "pattern zone cannot declare a bounded context") {
			t.Fatalf("exit=%d stderr=%s", code, stderr)
		}
	})
}
