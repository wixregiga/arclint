package mapserve

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func TestRequestChangeCoversEveryVocabChangeProperty(t *testing.T) {
	t.Parallel()
	chType := reflect.TypeOf(vocab.Change{})
	reqType := reflect.TypeOf(requestChange{})

	wantFields := map[string]reflect.Type{}
	for i := range chType.NumField() {
		f := chType.Field(i)
		if strings.HasPrefix(f.Name, "Set") {
			continue
		}
		wantFields[f.Name] = f.Type
	}

	gotFields := map[string]reflect.StructField{}
	for i := range reqType.NumField() {
		f := reqType.Field(i)
		gotFields[f.Name] = f
	}

	var missing, extra []string
	for name, valType := range wantFields {
		rf, ok := gotFields[name]
		if !ok {
			missing = append(missing, name)
			continue
		}
		if rf.Type.Kind() != reflect.Pointer || rf.Type.Elem() != valType {
			t.Errorf("requestChange.%s has type %s, want *%s", name, rf.Type, valType)
		}
		tag, _, _ := strings.Cut(rf.Tag.Get("json"), ",")
		snake := pascalToSnake(name)
		wantTag, err := rule.CaseTerm(snake, "camelCase")
		if err != nil {
			t.Fatalf("camelCase(%q): %v", snake, err)
		}
		if tag != wantTag {
			t.Errorf("requestChange.%s json tag = %q, want %q", name, tag, wantTag)
		}
	}
	for name := range gotFields {
		if _, ok := wantFields[name]; !ok {
			extra = append(extra, name)
		}
	}
	slices.Sort(missing)
	slices.Sort(extra)
	if len(missing) > 0 || len(extra) > 0 {
		t.Fatalf("requestChange drift vs vocab.Change: missing=%v extra=%v", missing, extra)
	}

	for name, valType := range wantFields {
		rf := gotFields[name]
		tag, _, _ := strings.Cut(rf.Tag.Get("json"), ",")

		var payload map[string]any
		var clearedPayload map[string]any
		if valType.Kind() == reflect.String {
			payload = map[string]any{tag: "sentinel-" + name}
			clearedPayload = map[string]any{tag: ""}
		} else {
			payload = map[string]any{tag: []string{"sentinel-" + name + "-1", "sentinel-" + name + "-2"}}
			clearedPayload = map[string]any{tag: []string{}}
		}

		assertRoundTrip := func(label string, p map[string]any, wantVal any) {
			t.Helper()
			raw, err := json.Marshal(p)
			if err != nil {
				t.Fatalf("%s %s marshal: %v", name, label, err)
			}
			var rc requestChange
			dec := json.NewDecoder(strings.NewReader(string(raw)))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&rc); err != nil {
				t.Fatalf("%s %s decode: %v", name, label, err)
			}
			got := rc.change()
			rv := reflect.ValueOf(got)
			for other := range wantFields {
				set := rv.FieldByName("Set" + other).Bool()
				if other == name && !set {
					t.Errorf("%s %s: Set%s = false, want true", name, label, name)
				}
				if other != name && set {
					t.Errorf("%s %s: unexpectedly set Set%s = true", name, label, other)
				}
			}
			gotVal := rv.FieldByName(name).Interface()
			if !reflect.DeepEqual(gotVal, wantVal) {
				t.Errorf("%s %s: Change.%s = %#v, want %#v", name, label, name, gotVal, wantVal)
			}
		}

		if valType.Kind() == reflect.String {
			assertRoundTrip("populated", payload, "sentinel-"+name)
			assertRoundTrip("cleared", clearedPayload, "")
		} else {
			assertRoundTrip("populated", payload, []string{"sentinel-" + name + "-1", "sentinel-" + name + "-2"})
			assertRoundTrip("cleared", clearedPayload, []string{})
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
