package cli

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func TestDomainDefineFlagsAndGuidedCoverEveryChangePropertyAndConcept(t *testing.T) {
	t.Parallel()
	flagForProp := map[string]string{
		"definition":  flagDefinition,
		"statement":   flagStatement,
		"on":          flagOn,
		"verified_by": flagVerifiedBy,
		"text":        flagText,
		"identity":    flagIdentity,
		"aliases":     flagAlias,
		"repository":  flagRepository,
		"factory":     flagFactory,
		"raised_by":   flagRaisedBy,
		"started_by":  flagStartedBy,
		"decided_by":  flagDecidedBy,
		"changes":     flagChanges,
		"reads":       flagReads,
	}
	clearFlagForProp := map[string]string{
		"aliases":     flagClearAliases,
		"verified_by": flagClearTests,
		"changes":     flagClearChanges,
		"reads":       flagClearReads,
	}

	definedFlags := map[string]Flag{}
	for _, f := range defineFlags(application.ListDomainDefinitions{}) {
		definedFlags[f.Name] = f
	}
	inPropFlags := map[string]bool{}
	for _, f := range propertyFlags {
		inPropFlags[f] = true
	}

	rt := reflect.TypeOf(vocab.Change{})
	for i := range rt.NumField() {
		f := rt.Field(i)
		if strings.HasPrefix(f.Name, "Set") {
			continue
		}
		prop := camelToSnake(f.Name)
		flagName, ok := flagForProp[prop]
		if !ok {
			t.Errorf("vocab.Change.%s (%q) has no CLI define flag mapping", f.Name, prop)
			continue
		}
		fl, exists := definedFlags[flagName]
		if !exists {
			t.Errorf("defineFlags missing --%s for property %q", flagName, prop)
		}
		if !inPropFlags[flagName] {
			t.Errorf("propertyFlags missing --%s for property %q", flagName, prop)
		}

		isList := f.Type.Kind() == reflect.Slice
		if isList {
			if !fl.Repeat {
				t.Errorf("--%s should be repeatable for list property %q", flagName, prop)
			}
			clearFlag, ok := clearFlagForProp[prop]
			if !ok {
				t.Errorf("list property %q has no --clear-* flag mapping", prop)
				continue
			}
			if _, exists := definedFlags[clearFlag]; !exists {
				t.Errorf("defineFlags missing --%s for list property %q", clearFlag, prop)
			}
			if !inPropFlags[clearFlag] {
				t.Errorf("propertyFlags missing --%s for list property %q", clearFlag, prop)
			}

			wantSlice := []string{"val-" + prop + "-1", "val-" + prop + "-2"}
			ctx := Context{
				Lists: map[string][]string{flagName: wantSlice},
				Set:   map[string]bool{flagName: true},
			}
			ch, err := changeFromFlags(ctx)
			if err != nil {
				t.Fatalf("changeFromFlags(--%s): %v", flagName, err)
			}
			rv := reflect.ValueOf(ch)
			if !rv.FieldByName("Set" + f.Name).Bool() {
				t.Errorf("changeFromFlags(--%s) did not set Set%s", flagName, f.Name)
			}
			if got := rv.FieldByName(f.Name).Interface().([]string); !slices.Equal(got, wantSlice) {
				t.Errorf("changeFromFlags(--%s) = %v, want %v", flagName, got, wantSlice)
			}

			clearCtx := Context{
				Flags: map[string]string{clearFlag: "true"},
				Set:   map[string]bool{clearFlag: true},
			}
			clearedCh, err := changeFromFlags(clearCtx)
			if err != nil {
				t.Fatalf("changeFromFlags(--%s): %v", clearFlag, err)
			}
			crv := reflect.ValueOf(clearedCh)
			if !crv.FieldByName("Set" + f.Name).Bool() {
				t.Errorf("changeFromFlags(--%s) did not set Set%s", clearFlag, f.Name)
			}
			if got := crv.FieldByName(f.Name).Interface().([]string); len(got) != 0 {
				t.Errorf("changeFromFlags(--%s) = %v, want empty", clearFlag, got)
			}
		} else {
			wantVal := "val-" + prop
			ctx := Context{
				Flags: map[string]string{flagName: wantVal},
				Set:   map[string]bool{flagName: true},
			}
			ch, err := changeFromFlags(ctx)
			if err != nil {
				t.Fatalf("changeFromFlags(--%s): %v", flagName, err)
			}
			rv := reflect.ValueOf(ch)
			if !rv.FieldByName("Set" + f.Name).Bool() {
				t.Errorf("changeFromFlags(--%s) did not set Set%s", flagName, f.Name)
			}
			if got := rv.FieldByName(f.Name).String(); got != wantVal {
				t.Errorf("changeFromFlags(--%s) = %q, want %q", flagName, got, wantVal)
			}
		}
	}

	guided := map[vocab.Concept]bool{}
	for _, opt := range guidedOptions() {
		guided[opt.concept] = true
	}
	nonEntryBlocks := map[string]bool{"domain": true, "context_relation": true}
	for _, block := range vocab.DDD().Blocks {
		if len(block.Records.Properties) == 0 || nonEntryBlocks[block.Term] {
			continue
		}
		c := vocab.Concept(block.Term)
		if !guided[c] {
			t.Errorf("guidedOptions missing recorded concept %q", c)
		}
	}
}

func camelToSnake(s string) string {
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
