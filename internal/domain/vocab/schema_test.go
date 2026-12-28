package vocab_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// repoRoot locates the repository root from this source file, keeping
// the tests independent of the working directory.
func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller: no source location")
	}
	return filepath.Join(filepath.Dir(file), "..", "..", "..")
}

// TestSchemaIsDeterministicIndentedJSON proves the published bytes are
// reproducible: identical across calls, valid JSON, indented, and
// newline-terminated so the committed file compares byte-for-byte.
func TestSchemaIsDeterministicIndentedJSON(t *testing.T) {
	first, err := vocab.Schema()
	if err != nil {
		t.Fatalf("Schema: %v", err)
	}
	second, err := vocab.Schema()
	if err != nil {
		t.Fatalf("Schema (second call): %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Errorf("Schema output differs between calls")
	}
	if !json.Valid(first) {
		t.Errorf("Schema output is not valid JSON")
	}
	if !bytes.HasPrefix(first, []byte("{\n  \"")) {
		t.Errorf("Schema output is not indented: starts %q", first[:min(len(first), 8)])
	}
	if !bytes.HasSuffix(first, []byte("}\n")) {
		t.Errorf("Schema output does not end with a newline-terminated object")
	}
}

// TestSchemaMatchesPublishedSchema is the drift half of the domain
// schema invariant: vocab.Schema() must equal the published
// docs/schemas/domain.arclint.schema.json byte-for-byte.
//
// On failure: regenerate the committed schemas via make schemas, or fix
// the generator; never edit the committed copies by hand.
func TestSchemaMatchesPublishedSchema(t *testing.T) {
	wantPath := filepath.Join(repoRoot(t), "docs", "schemas", vocab.SchemaFileName)
	want, err := os.ReadFile(wantPath)
	if err != nil {
		t.Fatalf("read published %s: %v", vocab.SchemaFileName, err)
	}
	got, err := vocab.Schema()
	if err != nil {
		t.Fatalf("vocab.Schema: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("vocab.Schema() drifted from published %s; run make schemas, or fix the generator; never edit the committed copies by hand\n--- first diff hint ---\n%s",
			vocab.SchemaFileName, firstDiff(got, want))
	}
}

// schemaDoc is the part of the published schema the tests read back.
type schemaDoc struct {
	ID         string                `json:"$id"`
	Schema     string                `json:"$schema"`
	Required   []string              `json:"required"`
	Properties map[string]schemaNode `json:"properties"`
	Defs       map[string]schemaNode `json:"$defs"`
}

type schemaNode struct {
	Type                 string                    `json:"type"`
	Description          string                    `json:"description"`
	Required             []string                  `json:"required"`
	Properties           map[string]schemaNode     `json:"properties"`
	PropertyNames        *struct{ Pattern string } `json:"propertyNames"`
	AdditionalProperties json.RawMessage           `json:"additionalProperties"`
	Enum                 []string                  `json:"enum"`
	Const                any                       `json:"const"`
	Ref                  string                    `json:"$ref"`
	OneOf                []schemaNode              `json:"oneOf"`
	MinItems             int                       `json:"minItems"`
	Items                *schemaNode               `json:"items"`
	Pattern              string                    `json:"pattern"`
}

func publishedSchema(t *testing.T) schemaDoc {
	t.Helper()
	raw, err := vocab.Schema()
	if err != nil {
		t.Fatalf("vocab.Schema: %v", err)
	}
	var doc schemaDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal schema: %v", err)
	}
	return doc
}

func TestSchemaIdentifiesItself(t *testing.T) {
	doc := publishedSchema(t)
	if doc.ID != vocab.SchemaID {
		t.Errorf("$id = %q, want %q", doc.ID, vocab.SchemaID)
	}
	if doc.Schema != vocab.SchemaDraft {
		t.Errorf("$schema = %q, want %q", doc.Schema, vocab.SchemaDraft)
	}
	if v := doc.Properties["version"]; v.Const != float64(vocab.UbiquitousLanguageVersion) {
		t.Errorf("version const = %v, want %d", v.Const, vocab.UbiquitousLanguageVersion)
	}
	if got := doc.Required; !slices.Equal(got, []string{"version", "project", "contexts"}) {
		t.Errorf("required = %v", got)
	}
}

// Every object of the schema is a building block's recording: the
// properties are the block's recorded properties (the map key aside),
// each required as the block marks it, each described by the block's
// definition of it. The map keys of each block are recorded by the
// block's own key or name property, so the schema cannot describe a
// property the meta-model does not record and cannot omit one it does.
func TestSchemaObjectsAreTheMetaModelRecordings(t *testing.T) {
	doc := publishedSchema(t)
	model := vocab.DDD()
	cases := []struct {
		term string
		node schemaNode
		key  string
	}{
		{"domain", schemaNode{Required: doc.Required, Properties: doc.Properties}, "version"},
		{"bounded_context", doc.Defs["context"], "name"},
		{"aggregate", doc.Defs["aggregate"], "name"},
		{"entity", doc.Defs["entity"], "name"},
		{"value_object", doc.Defs["value_object"], "name"},
		{"assertion", doc.Defs["assertion"], "key"},
		{"domain_event", doc.Defs["event"], "name"},
		{"domain_service", doc.Defs["service"], "name"},
		{"specification", doc.Defs["specification"], "name"},
		{"use_case", doc.Defs["usecase"], "name"},
		{"context_relation", doc.Defs["relation"], ""},
	}
	covered := map[string]bool{"invariant": true, "question": true}
	for _, c := range cases {
		covered[c.term] = true
	}
	for _, block := range model.Blocks {
		if len(block.Records.Properties) > 0 && !covered[block.Term] {
			t.Errorf("meta-model block %q has recorded properties but is not covered by schema parity test", block.Term)
		}
	}
	for _, c := range cases {
		block, ok := model.Block(c.term)
		if !ok {
			t.Fatalf("block %q missing", c.term)
		}
		var wantProps, wantRequired []string
		for _, p := range block.Records.Properties {
			if p.Name == c.key {
				continue
			}
			wantProps = append(wantProps, p.Name)
			if p.Required {
				wantRequired = append(wantRequired, p.Name)
			}
			node, ok := c.node.Properties[p.Name]
			if !ok {
				t.Errorf("%s: schema lacks recorded property %q", c.term, p.Name)
				continue
			}
			if node.Description != p.Definition && p.Name != "kind" && p.Name != "version" {
				t.Errorf("%s.%s: description %q, the meta-model records %q", c.term, p.Name, node.Description, p.Definition)
			}
		}
		var gotProps []string
		for name := range c.node.Properties {
			if name == c.key {
				continue
			}
			gotProps = append(gotProps, name)
		}
		sort.Strings(gotProps)
		sort.Strings(wantProps)
		if !slices.Equal(gotProps, wantProps) {
			t.Errorf("%s: schema properties %v, the meta-model records %v", c.term, gotProps, wantProps)
		}
		gotRequired := slices.DeleteFunc(slices.Clone(c.node.Required), func(s string) bool { return s == c.key })
		sort.Strings(gotRequired)
		sort.Strings(wantRequired)
		if !slices.Equal(gotRequired, wantRequired) {
			t.Errorf("%s: schema requires %v, the meta-model requires %v", c.term, gotRequired, wantRequired)
		}
		if c.term != "domain" && c.node.Description != block.Definition.Labelled() {
			t.Errorf("%s: object description is not the block's definition with its conventions labelled", c.term)
		}
	}
}

// The maps keyed by name or key carry the published name patterns, the
// questions are keyed statements, and an invariant is its statement
// alone or a mapping of the statement and the tests that verify it.
func TestSchemaKeyedMapsCarryTheNamePatterns(t *testing.T) {
	doc := publishedSchema(t)
	contexts := doc.Properties["contexts"]
	if contexts.PropertyNames == nil || contexts.PropertyNames.Pattern != vocab.ContextNamePattern {
		t.Errorf("contexts propertyNames = %+v", contexts.PropertyNames)
	}
	context := doc.Defs["context"]
	for _, section := range []string{"aggregates", "value_objects", "events", "services", "specifications", "usecases"} {
		node := context.Properties[section]
		if node.PropertyNames == nil || node.PropertyNames.Pattern != vocab.TermNamePattern {
			t.Errorf("%s propertyNames = %+v", section, node.PropertyNames)
		}
	}
	aggregate := doc.Defs["aggregate"]
	for _, section := range []string{"invariants", "assertions"} {
		node := aggregate.Properties[section]
		if node.PropertyNames == nil || node.PropertyNames.Pattern != vocab.KeyPattern {
			t.Errorf("aggregate.%s propertyNames = %+v", section, node.PropertyNames)
		}
	}
	if node := context.Properties["questions"]; node.PropertyNames == nil || node.PropertyNames.Pattern != vocab.KeyPattern {
		t.Errorf("questions propertyNames = %+v", node.PropertyNames)
	}
	for _, owner := range []string{"aggregate", "value_object"} {
		var leaf schemaNode
		raw := doc.Defs[owner].Properties["invariants"].AdditionalProperties
		if err := json.Unmarshal(raw, &leaf); err != nil || leaf.Ref != "#/$defs/invariant" {
			t.Errorf("%s invariants are keyed invariants; got %s (%v)", owner, raw, err)
		}
	}
	invariant := doc.Defs["invariant"]
	if len(invariant.OneOf) != 2 || invariant.OneOf[0].Ref != "#/$defs/invariant_statement" || invariant.OneOf[1].Ref != "#/$defs/verified_invariant" {
		t.Errorf("an invariant is one of its statement or a verified mapping; got %+v", invariant.OneOf)
	}
	if statement := doc.Defs["invariant_statement"]; statement.Type != "string" {
		t.Errorf("an invariant's statement alone is text; got %+v", statement)
	}
	verified := doc.Defs["verified_invariant"]
	if !slices.Equal(verified.Required, []string{"statement", "verified_by"}) {
		t.Errorf("a verified invariant requires %v, want statement and verified_by", verified.Required)
	}
	for owner, tests := range map[string]schemaNode{
		"verified_invariant": verified.Properties["verified_by"],
		"assertion":          doc.Defs["assertion"].Properties["verified_by"],
	} {
		if tests.Type != "array" || tests.MinItems != 1 || tests.Items == nil || tests.Items.Pattern != vocab.VerifyingTestPattern {
			t.Errorf("%s verified_by = %+v, want a non-empty list of path:name entries", owner, tests)
		}
	}
	kinds := doc.Defs["relation"].Properties["kind"].Enum
	var want []string
	for _, k := range vocab.RelationKinds() {
		want = append(want, string(k))
	}
	if !slices.Equal(kinds, want) {
		t.Errorf("kind enum = %v, want %v", kinds, want)
	}
}
