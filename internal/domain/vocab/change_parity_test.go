package vocab_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func TestChangeFieldsCoverMetaModelEditableProperties(t *testing.T) {
	rt := reflect.TypeOf(vocab.Change{})
	setFields := map[string]reflect.Type{}
	valFields := map[string]reflect.Type{}
	for i := range rt.NumField() {
		f := rt.Field(i)
		if strings.HasPrefix(f.Name, "Set") {
			setFields[strings.TrimPrefix(f.Name, "Set")] = f.Type
		} else {
			valFields[f.Name] = f.Type
		}
	}
	if len(setFields) != len(valFields) {
		t.Fatalf("Set* count (%d) != value field count (%d)", len(setFields), len(valFields))
	}
	changeProps := map[string]bool{}
	for name, setTyp := range setFields {
		if setTyp.Kind() != reflect.Bool {
			t.Errorf("Change.Set%s has type %s, want bool", name, setTyp)
		}
		valTyp, ok := valFields[name]
		if !ok {
			t.Errorf("Change.Set%s has no matching value field %s", name, name)
			continue
		}
		isString := valTyp.Kind() == reflect.String
		isStringSlice := valTyp.Kind() == reflect.Slice && valTyp.Elem().Kind() == reflect.String
		if !isString && !isStringSlice {
			t.Errorf("Change.%s has unsupported type %s", name, valTyp)
		}
		changeProps[pascalToSnake(name)] = true
	}

	nonEntryBlocks := map[string]bool{"domain": true, "context_relation": true}
	keyProps := map[string]bool{"name": true, "key": true}
	containerProps := map[string]bool{
		"aggregates": true, "value_objects": true, "events": true, "services": true,
		"specifications": true, "usecases": true, "questions": true,
		"entities": true, "invariants": true, "assertions": true,
	}
	expected := map[string]bool{}
	for _, block := range vocab.DDD().Blocks {
		if len(block.Records.Properties) == 0 || nonEntryBlocks[block.Term] {
			continue
		}
		for _, prop := range block.Records.Properties {
			if keyProps[prop.Name] || containerProps[prop.Name] {
				continue
			}
			expected[prop.Name] = true
		}
	}

	var gotList, wantList []string
	for k := range changeProps {
		gotList = append(gotList, k)
	}
	for k := range expected {
		wantList = append(wantList, k)
	}
	slices.Sort(gotList)
	slices.Sort(wantList)
	if !slices.Equal(gotList, wantList) {
		t.Fatalf("Change fields = %v, meta-model editable properties = %v", gotList, wantList)
	}

	gotNames := slices.Clone(vocab.ChangePropertyNames())
	slices.Sort(gotNames)
	if !slices.Equal(gotNames, wantList) {
		t.Fatalf("ChangePropertyNames() = %v, meta-model editable properties = %v", gotNames, wantList)
	}

	if _, ok := (vocab.Change{}).PropertyValue("unknown_property"); ok {
		t.Error("PropertyValue returned ok=true for unknown property")
	}

	for name, valTyp := range valFields {
		prop := pascalToSnake(name)
		var ch vocab.Change
		rv := reflect.ValueOf(&ch).Elem()
		rv.FieldByName("Set" + name).SetBool(true)
		if valTyp.Kind() == reflect.String {
			want := "val-" + prop
			rv.FieldByName(name).SetString("  " + want + "  ")
			got, ok := ch.PropertyValue(prop)
			if !ok || got.IsList || got.Text != want {
				t.Errorf("PropertyValue(%q) = %+v, ok=%v; want normalized scalar %q", prop, got, ok, want)
			}
			rv.FieldByName(name).SetString("   ")
			cleared, ok := ch.PropertyValue(prop)
			if !ok || cleared.IsList || cleared.Text != "" {
				t.Errorf("PropertyValue(%q) whitespace-only = %+v, ok=%v; want empty scalar", prop, cleared, ok)
			}
		} else {
			want := []string{"val-" + prop + "-1", "val-" + prop + "-2"}
			padded := []string{"  " + want[0] + " ", " " + want[1] + "  "}
			rv.FieldByName(name).Set(reflect.ValueOf(slices.Clone(padded)))
			got, ok := ch.PropertyValue(prop)
			if !ok || !got.IsList || !slices.Equal(got.List, want) {
				t.Errorf("PropertyValue(%q) = %+v, ok=%v; want normalized list %v", prop, got, ok, want)
			}
			got.List[0] = "mutated"
			again, _ := ch.PropertyValue(prop)
			if again.List[0] != want[0] {
				t.Errorf("PropertyValue(%q) shared slice backing array", prop)
			}
		}
	}
}

func pascalToSnake(s string) string {
	var b strings.Builder
	for i, r := range s {
		if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteByte('_')
		}
		if r >= 'A' && r <= 'Z' {
			b.WriteByte(byte(r - 'A' + 'a'))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}
