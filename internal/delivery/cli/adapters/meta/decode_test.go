package metaadapter_test

import (
	"strings"
	"testing"

	metaadapter "github.com/wixregiga/arclint/internal/delivery/cli/adapters/meta"
)

func TestDecodeDefineRejectsRawFactsAndCues(t *testing.T) {
	t.Parallel()
	codec := metaadapter.New()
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
