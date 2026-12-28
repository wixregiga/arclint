package application

import (
	"reflect"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func TestEvaluateItemsToDefineBatchMapsEveryVocabChangePropertyDistinctly(t *testing.T) {
	t.Parallel()
	chType := reflect.TypeOf(vocab.Change{})
	itType := reflect.TypeOf(EvaluateItem{})

	for i := range chType.NumField() {
		f := chType.Field(i)
		if strings.HasPrefix(f.Name, "Set") {
			continue
		}
		if _, ok := itType.FieldByName(f.Name); !ok {
			t.Errorf("EvaluateItem misses field %s present on vocab.Change", f.Name)
			continue
		}
		it := EvaluateItem{ID: "ctx/Item", Context: "ctx", Name: "Item", Claim: "use_case"}
		irv := reflect.ValueOf(&it).Elem()
		var want any
		if f.Type.Kind() == reflect.String {
			val := "sentinel-" + f.Name
			irv.FieldByName(f.Name).SetString(val)
			want = val
		} else {
			val := []string{"sentinel-" + f.Name + "-1", "sentinel-" + f.Name + "-2"}
			irv.FieldByName(f.Name).Set(reflect.ValueOf(val))
			want = val
		}
		batch, err := EvaluateItemsToDefineBatch(nil, []EvaluateItem{it}, nil, "rev", "dig")
		if err != nil {
			t.Fatalf("EvaluateItemsToDefineBatch(%s): %v", f.Name, err)
		}
		if len(batch.Items) != 1 {
			t.Fatalf("EvaluateItemsToDefineBatch(%s): len=%d", f.Name, len(batch.Items))
		}
		rv := reflect.ValueOf(batch.Items[0].Req.Change)
		if !rv.FieldByName("Set" + f.Name).Bool() {
			t.Errorf("EvaluateItemsToDefineBatch(%s) did not set Set%s", f.Name, f.Name)
		}
		if got := rv.FieldByName(f.Name).Interface(); !reflect.DeepEqual(got, want) {
			t.Errorf("EvaluateItemsToDefineBatch(%s) Change.%s = %#v, want %#v", f.Name, f.Name, got, want)
		}
	}
}
