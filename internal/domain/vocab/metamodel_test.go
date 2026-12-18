package vocab

import (
	"strings"
	"testing"
)

func TestDDDValidates(t *testing.T) {
	if err := DDD().Validate(); err != nil {
		t.Fatalf("generated DDD meta-model does not validate:\n%v", err)
	}
}

func TestDDDCriterionRolesArePublished(t *testing.T) {
	m := DDD()
	if len(m.Criteria) == 0 || len(m.CriterionRoles) == 0 {
		t.Fatalf("expected non-empty canonical criteria and criterion roles")
	}
	for _, cr := range m.Criteria {
		if !m.HasCriterionRole(cr.Role) {
			t.Errorf("criterion %s/%s carries unpublished role %q", cr.Concept, cr.Predicate, cr.Role)
		}
	}
	bad := DDD()
	bad.Criteria[0].Role = "unsupported_role"
	if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "unsupported_role") {
		t.Fatalf("expected Validate to reject unpublished criterion role, got %v", err)
	}
}

func TestDDDShapeAndFreshValues(t *testing.T) {
	m := DDD()
	if m.Name != "ddd" || m.Title != "Domain-Driven Design" {
		t.Fatalf("name/title = %q/%q", m.Name, m.Title)
	}
	for _, term := range []string{"bounded_context", "aggregate", "value_object", "invariant", "domain_isolation", "zone"} {
		if _, ok := m.Block(term); !ok {
			t.Errorf("building block %q missing", term)
		}
	}
	if len(m.Invariants()) == 0 {
		t.Fatal("no block invariants")
	}
	zone, _ := m.Block("zone")
	if len(zone.Definition.Sources) != 0 {
		t.Errorf("zone cites nothing; got %v", zone.Definition.Sources)
	}
	if _, ok := m.Block("layered_architecture"); ok {
		t.Error("layered_architecture must not be a block")
	}
	if _, ok := m.Work("evans2015"); !ok {
		t.Error("evans2015 missing from bibliography")
	}
	inv, ok := m.Invariant("aggregate/one-root")
	if !ok || inv.Term() != "aggregate" || inv.Level() != LevelRecording {
		t.Fatalf("unexpected aggregate/one-root lookup: %+v ok=%v", inv, ok)
	}
	m.Blocks[0].Term = "mutated"
	m.Works[0].Authors[0] = "nobody"
	second := DDD()
	if second.Blocks[0].Term == "mutated" || second.Works[0].Authors[0] == "nobody" {
		t.Fatal("DDD shares its slices between calls")
	}
}

func TestDDDLevelsAndWarnings(t *testing.T) {
	m := DDD()
	var warnings []string
	seen := map[EnforcementLevel]int{}
	for _, inv := range m.Invariants() {
		seen[inv.Level()]++
		if inv.Enforcement.Severity == "warning" {
			warnings = append(warnings, inv.ID)
		}
	}
	if seen[LevelRecording] == 0 || seen[LevelCheck] == 0 {
		t.Fatalf("expected both recording and check invariants, got %v", seen)
	}
	want := "aggregate/protects-an-invariant,aggregate/commands-named-for-behavior,usecase/changes-one-aggregate"
	if strings.Join(warnings, ",") != want {
		t.Fatalf("warnings = %v, want %s", warnings, want)
	}
}

func validModel() MetaModel {
	cite := []Citation{{Work: "evans2015", Page: "16", Section: "Aggregates"}}
	return MetaModel{
		Name:        "ddd",
		Title:       "Domain-Driven Design",
		Description: "The vocabulary.",
		Works: []Work{
			{Key: "evans2015", Title: "Reference", Authors: []string{"Eric Evans"}, Year: 2015, Tier: TierCanonical, Verification: VerifiedText},
			{Key: "fowler-aggregate", Title: "DDD_Aggregate", Authors: []string{"Martin Fowler"}, Date: "2013-04-23", Tier: TierPublished, Verification: VerifiedFetched},
			{Key: "a-blog", Title: "A Blog Post", Authors: []string{"A Practitioner"}, Year: 2020, Tier: TierPractitioner, Verification: VerifiedFetched},
		},
		Blocks: []BuildingBlock{
			{
				Term: "aggregate", Title: "Aggregate", Phase: "tactical",
				Definition: Meaning{Text: "A cluster.", Sources: cite},
				Records: Recording{
					Section:    SectionAggregates,
					Properties: []Property{{Name: "identity", Required: true, Definition: "The root's identity."}},
					Kinds:      []KindDefinition{{Name: "plain", Definition: "Plain.", Sources: cite}},
				},
				Invariants: []BlockInvariant{
					{
						ID: "aggregate/identity-recorded", Statement: "Names its identity.", Sources: cite,
						Enforcement: Enforcement{By: EvaluatorLoader, Languages: Languages{All: true}, Severity: "error"},
					},
				},
			},
			{
				Term: "zone", Title: "Zone", Phase: "structural",
				Definition: Meaning{Text: "A partition."},
				Records:    Recording{Section: SectionNone},
			},
		},
		Declined: []DeclinedRule{
			{
				ID: "aggregate/required-factory", Statement: "Every aggregate names a factory.",
				Reason: "Only complicated creation calls for one.", Sources: []Citation{{Work: "evans2015", Page: "18"}},
			},
		},
	}
}

func TestValidateAcceptsIllustratingBlog(t *testing.T) {
	m := validModel()
	m.Blocks[0].Invariants[0].Sources = append(m.Blocks[0].Invariants[0].Sources, Citation{Work: "a-blog", Illustrative: true})
	if err := m.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateAcceptsGroundedGuidanceAndLabelledConventions(t *testing.T) {
	m := validModel()
	m.Blocks[0].Invariants[0].Conventions = []string{"its identity"}
	if err := m.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(m.Blocks[0].Invariants[0].LabelledStatement(), `"its identity"`) {
		t.Fatalf("convention label missing: %q", m.Blocks[0].Invariants[0].LabelledStatement())
	}
}

func TestValidateRejects(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*MetaModel)
		want   string
	}{
		{"uncited block", func(m *MetaModel) { m.Blocks[0].Definition.Sources = nil }, "must cite at least one work"},
		{"cited structural block", func(m *MetaModel) { m.Blocks[1].Definition.Sources = []Citation{{Work: "evans2015"}} }, "cites nothing"},
		{"unlisted work", func(m *MetaModel) { m.Blocks[0].Definition.Sources = []Citation{{Work: "unknown"}} }, `cites work "unknown"`},
		{"unmarked tier 3", func(m *MetaModel) { m.Blocks[0].Invariants[0].Sources = append(m.Blocks[0].Invariants[0].Sources, Citation{Work: "a-blog"}) }, "without marking the citation illustrative"},
		{"invariant grounded only by tier 2", func(m *MetaModel) { m.Blocks[0].Invariants[0].Sources = []Citation{{Work: "fowler-aggregate"}} }, "tier 1 work that grounds it"},
		{"definition only illustrated", func(m *MetaModel) { m.Blocks[0].Definition.Sources = []Citation{{Work: "a-blog", Illustrative: true}} }, "tier 1 or tier 2 work that grounds it"},
		{"convention off text", func(m *MetaModel) { m.Blocks[0].Invariants[0].Conventions = []string{"not in text"} }, "does not quote the entry's text"},
		{"declined without basis", func(m *MetaModel) { m.Declined[0].Sources = nil }, "a basis is required"},
		{"declined with both bases", func(m *MetaModel) { m.Declined[0].Decision = DecisionIssues + "1" }, "not both"},
		{"declined without page", func(m *MetaModel) { m.Declined[0].Sources = []Citation{{Work: "evans2015"}} }, "must name a page"},
		{"declined bad decision url", func(m *MetaModel) { m.Declined[0].Sources = nil; m.Declined[0].Decision = "https://example.com/1" }, "not a link to an arclint issue"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := validModel()
			tc.mutate(&m)
			err := m.Validate()
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want substring %q", err, tc.want)
			}
		})
	}
}

func TestReferenceShowsTierAndVerification(t *testing.T) {
	read := Reference{Work: Work{Key: "evans2015", Title: "Ref", Authors: []string{"Eric Evans"}, Year: 2015, Tier: TierCanonical, Verification: VerifiedText}, Page: "16"}
	if !read.Verified() || read.Standing() != "tier 1, read" {
		t.Fatalf("unexpected read standing: %q", read.Standing())
	}
	carried := Reference{Work: Work{Key: "vernon2013", Title: "IDDD", Authors: []string{"Vaughn Vernon"}, Year: 2013, Tier: TierCanonical, Verification: VerifiedCarried}, Page: "353"}
	if carried.Verified() || carried.Standing() != "tier 1, unverified page" {
		t.Fatalf("unexpected carried standing: %q", carried.Standing())
	}
}

func TestDDDReferencesShowTheirVerification(t *testing.T) {
	m := DDD()
	foundCarried := false
	for _, b := range m.Blocks {
		for _, inv := range b.Invariants {
			for _, ref := range m.References(inv.Sources) {
				if !ref.Verified() {
					foundCarried = true
					if !strings.Contains(ref.String(), "unverified") {
						t.Errorf("carried reference lacks unverified standing: %s", ref.String())
					}
				}
			}
		}
	}
	if !foundCarried {
		t.Fatal("expected at least one carried reference in DDD()")
	}
}
