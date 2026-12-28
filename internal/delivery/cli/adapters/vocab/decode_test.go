package vocabcodec_test

import (
	"reflect"
	"strings"
	"testing"

	vocabcodec "github.com/wixregiga/arclint/internal/delivery/cli/adapters/vocab"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func TestDecodeDefineRejectsRawFactsAndCues(t *testing.T) {
	t.Parallel()
	codec := vocabcodec.New()
	cases := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "item_facts",
			raw:  "items:\n  - id: billing/CreditNote\n    claim: entity\n    facts: {identity: yes}\n",
			want: "facts",
		},
		{
			name: "item_cues",
			raw:  "items:\n  - id: billing/CreditNote\n    claim: entity\n    cues: {identity: yes}\n",
			want: "cues",
		},
		{
			name: "relation_facts",
			raw:  "relations:\n  - from: billing\n    to: sales\n    kind: conformist\n    facts: {adopts_model: yes}\n",
			want: "facts",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if _, err := codec.DecodeDefine([]byte(tc.raw)); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("DecodeDefine(%s) = %v, want error mentioning %q", tc.name, err, tc.want)
			}
		})
	}
}

func TestDecodeDefineMapsEveryVocabChangePropertyDistinctly(t *testing.T) {
	t.Parallel()
	codec := vocabcodec.New()
	rt := reflect.TypeOf(vocab.Change{})
	for i := range rt.NumField() {
		f := rt.Field(i)
		if strings.HasPrefix(f.Name, "Set") {
			continue
		}
		var snake strings.Builder
		for idx, r := range f.Name {
			if idx > 0 && r >= 'A' && r <= 'Z' {
				snake.WriteByte('_')
			}
			if r >= 'A' && r <= 'Z' {
				snake.WriteByte(byte(r - 'A' + 'a'))
			} else {
				snake.WriteRune(r)
			}
		}
		key := snake.String()
		var raw string
		var want any
		if f.Type.Kind() == reflect.String {
			val := "sentinel-" + key
			raw = "items:\n  - id: ctx/Item\n    claim: use_case\n    " + key + ": " + val + "\n"
			want = val
		} else {
			v1, v2 := "sentinel-"+key+"-1", "sentinel-"+key+"-2"
			raw = "items:\n  - id: ctx/Item\n    claim: use_case\n    " + key + ": [" + v1 + ", " + v2 + "]\n"
			want = []string{v1, v2}
		}
		batch, err := codec.DecodeDefine([]byte(raw))
		if err != nil {
			t.Fatalf("DecodeDefine(%s): %v", key, err)
		}
		if len(batch.Items) != 1 {
			t.Fatalf("DecodeDefine(%s) items = %d, want 1", key, len(batch.Items))
		}
		rv := reflect.ValueOf(batch.Items[0].Req.Change)
		if !rv.FieldByName("Set" + f.Name).Bool() {
			t.Errorf("DecodeDefine(%s) did not set Set%s", key, f.Name)
		}
		if got := rv.FieldByName(f.Name).Interface(); !reflect.DeepEqual(got, want) {
			t.Errorf("DecodeDefine(%s) Change.%s = %#v, want %#v", key, f.Name, got, want)
		}
	}
}
