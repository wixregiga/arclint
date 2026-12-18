package mcp

import (
	"encoding/json"
	"slices"

	"github.com/wixregiga/arclint/internal/domain/vocab"
)

const (
	keyType            = "type"
	keyAdditionalProps = "additionalProperties"
	keyProperties      = "properties"
	keyRequired        = "required"
	keyItems           = "items"
	keyRef             = "$ref"
	keyDefs            = "$defs"
	typeObject         = "object"
	typeString         = "string"
	typeArray          = "array"
	fieldExpectedRev   = "expected_revision"
	fieldProject       = "project"
	fieldLinks         = "links"
	fieldContext       = "context"
	fieldFrom          = "from"
	fieldKind          = "kind"
	fieldTo            = "to"
)

var (
	discoverInputSchema json.RawMessage
	evaluateInputSchema json.RawMessage
	defineInputSchema   json.RawMessage
	removeInputSchema   json.RawMessage
)

func init() {
	discoverInputSchema = mustJSON(buildDiscoverSchema())
	evaluateInputSchema = mustJSON(buildEvaluateSchema())
	defineInputSchema = mustJSON(buildDefineSchema())
	removeInputSchema = mustJSON(buildRemoveSchema())
}

func mustJSON(v any) json.RawMessage {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return raw
}

func objSchema(props map[string]any, required ...string) map[string]any {
	m := map[string]any{
		keyType:            typeObject,
		keyAdditionalProps: false,
		keyProperties:      props,
	}
	if len(required) > 0 {
		m[keyRequired] = required
	}
	return m
}

func strProp() map[string]any {
	return map[string]any{keyType: typeString}
}

func strArrayProp() map[string]any {
	return map[string]any{keyType: typeArray, keyItems: strProp()}
}

func strEnumProp(values []string) map[string]any {
	return map[string]any{keyType: typeString, "enum": values}
}

func refProp(target string) map[string]any {
	return map[string]any{keyRef: target}
}

func refArrayProp(target string) map[string]any {
	return map[string]any{keyType: typeArray, keyItems: refProp(target)}
}

func evidenceSourceStrings() []string {
	srcs := vocab.EvidenceSources()
	out := make([]string, len(srcs))
	for i, s := range srcs {
		out[i] = string(s)
	}
	return out
}

func sharedDefs() map[string]any {
	itemProps := map[string]any{
		"id":            strProp(),
		"label":         strProp(),
		fieldContext:    strProp(),
		"owner":         strProp(),
		"evidence":      refArrayProp("#/$defs/evidence"),
		"claim":         strProp(),
		"check":         strArrayProp(),
		"evidence_only": map[string]any{keyType: "boolean"},
	}
	containerProps := map[string]bool{
		fieldProject: true, "description": true, "contexts": true, "relations": true,
		"aggregates": true, "value_objects": true, "events": true, "services": true,
		"specifications": true, "usecases": true, "questions": true, "entities": true, "invariants": true,
		"assertions": true, "key": true, fieldKind: true,
	}
	arrayProps := map[string]bool{"aliases": true, "verified_by": true, "changes": true, "reads": true}
	for _, block := range vocab.DDD().Blocks {
		for _, prop := range block.Records.Properties {
			if containerProps[prop.Name] {
				continue
			}
			if arrayProps[prop.Name] {
				itemProps[prop.Name] = strArrayProp()
			} else {
				itemProps[prop.Name] = strProp()
			}
		}
	}
	return map[string]any{
		fieldProject: objSchema(map[string]any{
			"name":        strProp(),
			"description": strProp(),
		}),
		"link": objSchema(map[string]any{
			fieldFrom: strProp(),
			fieldKind: strProp(),
			fieldTo:   strProp(),
		}, fieldFrom, fieldKind, fieldTo),
		"evidence": objSchema(map[string]any{
			"source_kind": strEnumProp(evidenceSourceStrings()),
			"source":      strProp(),
			"quote":       strProp(),
			"yes":         strArrayProp(),
			"no":          strArrayProp(),
			fieldLinks: map[string]any{
				keyType: typeArray,
				keyItems: objSchema(map[string]any{
					fieldKind: strProp(),
					fieldTo:   strProp(),
				}, fieldKind, fieldTo),
			},
		}, "source_kind", "source", "quote"),
		"item": objSchema(itemProps),
	}
}

func buildDiscoverSchema() map[string]any {
	return objSchema(map[string]any{
		"terms":      strArrayProp(),
		"claims":     strArrayProp(),
		fieldContext: strProp(),
		"level":      map[string]any{keyType: "integer", "minimum": 1, "maximum": 4},
	})
}

func buildEvaluateSchema() map[string]any {
	m := objSchema(map[string]any{
		"intent":         strEnumProp(slices.Clone(vocab.ClassificationIntents())),
		"audience":       strEnumProp(slices.Clone(vocab.Audiences())),
		fieldExpectedRev: strProp(),
		fieldProject:     refProp("#/$defs/project"),
		keyItems:         refArrayProp("#/$defs/item"),
		fieldLinks:       refArrayProp("#/$defs/link"),
	})
	m[keyDefs] = sharedDefs()
	return m
}

func buildDefineSchema() map[string]any {
	m := objSchema(map[string]any{
		fieldExpectedRev: strProp(),
		"digest":         strProp(),
		fieldProject:     refProp("#/$defs/project"),
		keyItems:         refArrayProp("#/$defs/item"),
		fieldLinks:       refArrayProp("#/$defs/link"),
	}, fieldExpectedRev, "digest")
	m[keyDefs] = sharedDefs()
	return m
}

func buildRemoveSchema() map[string]any {
	return objSchema(map[string]any{
		fieldExpectedRev: strProp(),
		"concept":        strProp(),
		fieldContext:     strProp(),
		"owner":          strProp(),
		"name":           strProp(),
		fieldFrom:        strProp(),
		fieldTo:          strProp(),
	}, fieldExpectedRev, "concept")
}
