// Package metaadapter decodes LLM-friendly JSON/YAML meta batches and renders
// concise Markdown, JSON, or YAML outputs for `arclint meta`.
package metaadapter

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/wixregiga/arclint/internal/application"
)

// Codec implements cli.MetaCodec using gopkg.in/yaml.v3 and encoding/json.
type Codec struct{}

// New returns the meta CLI codec adapter.
func New() Codec { return Codec{} }

type (
	flexEv    []application.Evidence
	flexLinks []application.CandidateLink

	wireItem struct {
		ID               string   `yaml:"id"`
		CID              string   `yaml:"cid"`
		Label            string   `yaml:"label"`
		Context          string   `yaml:"context"`
		CandidateContext string   `yaml:"candidate_context"`
		Check            []string `yaml:"check"`
		FocusConcepts    []string `yaml:"focus_concepts"`
		Facts            flexEv   `yaml:"facts"`
		DirectFacts      flexEv   `yaml:"direct_facts"`
		Cues             flexEv   `yaml:"cues"`
		Concept          string   `yaml:"concept"`
		Kind             string   `yaml:"kind"`
		Name             string   `yaml:"name"`
		Owner            string   `yaml:"owner"`
		Definition       string   `yaml:"definition"`
		Statement        string   `yaml:"statement"`
		On               string   `yaml:"on"`
		Text             string   `yaml:"text"`
		Identity         string   `yaml:"identity"`
		Aliases          []string `yaml:"aliases"`
		Repository       string   `yaml:"repository"`
		Factory          string   `yaml:"factory"`
		RaisedBy         string   `yaml:"raised_by"`
		VerifiedBy       []string `yaml:"verified_by"`
	}
	wireRelation struct {
		From        string `yaml:"from"`
		To          string `yaml:"to"`
		Kind        string `yaml:"kind"`
		Description string `yaml:"description"`
		Facts       flexEv `yaml:"facts"`
		DirectFacts flexEv `yaml:"direct_facts"`
	}
	wireDoc struct {
		Project    yaml.Node      `yaml:"project"`
		Items      []wireItem     `yaml:"items"`
		Candidates []wireItem     `yaml:"candidates"`
		Entries    []wireItem     `yaml:"entries"`
		Links      flexLinks      `yaml:"links"`
		Relations  []wireRelation `yaml:"relations"`
	}
)

// DecodeBatch parses JSON or YAML classification batches with LLM shorthands.
func (Codec) DecodeBatch(raw []byte) (application.ClassificationBatch, error) {
	var doc wireDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return application.ClassificationBatch{}, fmt.Errorf("parse classification input: %w", err)
	}
	src := orSlice(doc.Items, doc.Candidates)
	if len(src) == 0 {
		return application.ClassificationBatch{}, fmt.Errorf("classification input requires non-empty items")
	}
	items := make([]application.CandidateInput, len(src))
	for i, w := range src {
		items[i] = w.normalize().CandidateInput
	}
	return application.ClassificationBatch{Items: items, Links: doc.Links}, nil
}

// DecodeDefine parses a JSON or YAML `arclint meta define` batch.
func (Codec) DecodeDefine(raw []byte) (application.DefineBatch, error) {
	var doc wireDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return application.DefineBatch{}, fmt.Errorf("parse define input: %w", err)
	}
	var proj *application.DefineProjectInput
	if doc.Project.Kind == yaml.MappingNode {
		var p application.DefineProjectInput
		if err := doc.Project.Decode(&p); err != nil {
			return application.DefineBatch{}, fmt.Errorf("parse project: %w", err)
		}
		proj = &p
	}
	src := orSlice(doc.Items, doc.Entries)
	out := application.DefineBatch{Project: proj, Links: doc.Links, Items: make([]application.DefineEntryInput, len(src))}
	for i, w := range src {
		out.Items[i] = w.normalize()
	}
	for _, r := range doc.Relations {
		out.Relations = append(out.Relations, application.DefineRelationInput{
			From: r.From, To: r.To, Kind: r.Kind, Description: r.Description, Facts: orSlice(r.Facts, r.DirectFacts),
		})
	}
	return out, nil
}

func (w wireItem) normalize() application.DefineEntryInput {
	return application.DefineEntryInput{
		CandidateInput: application.CandidateInput{
			ID: pickStr(w.ID, w.CID, w.Name), Label: strings.TrimSpace(w.Label),
			Context: pickStr(w.Context, w.CandidateContext), Check: orSlice(w.Check, w.FocusConcepts),
			Facts: orSlice(w.Facts, w.DirectFacts), Cues: w.Cues,
		},
		Concept: pickStr(w.Concept, w.Kind), Name: w.Name, Owner: w.Owner, Definition: w.Definition,
		Statement: w.Statement, On: w.On, Text: w.Text, Identity: w.Identity, Aliases: w.Aliases,
		Repository: w.Repository, Factory: w.Factory, RaisedBy: w.RaisedBy, VerifiedBy: w.VerifiedBy,
	}
}

func (f *flexEv) UnmarshalYAML(n *yaml.Node) error {
	var raw any
	if err := n.Decode(&raw); err != nil {
		return fmt.Errorf("decode evidence: %w", err)
	}
	add := func(p string, b bool, r, s string) {
		*f = append(*f, application.Evidence{Predicate: p, Value: b, RuleID: r, Source: s})
	}
	switch v := raw.(type) {
	case nil:
	case map[string]any:
		for _, pred := range slices.Sorted(maps.Keys(v)) {
			if err := decodeMapVal(pred, v[pred], add); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range v {
			if err := decodeListEv(item, add); err != nil {
				return err
			}
		}
	default:
		return fmt.Errorf("evidence must be map or list, got %T", raw)
	}
	return nil
}

func decodeListEv(item any, add func(string, bool, string, string)) error {
	switch e := item.(type) {
	case []any:
		if len(e) < 2 {
			return fmt.Errorf("evidence tuple requires [predicate, value, ...]")
		}
		b, err := parseBoolToken(e[1])
		if err != nil {
			return fmt.Errorf("%v: %w", e[0], err)
		}
		ruleID, src := "", ""
		if len(e) >= 4 {
			ruleID, src = fmt.Sprint(e[2]), fmt.Sprint(e[3])
		} else if len(e) == 3 {
			src = fmt.Sprint(e[2])
		}
		add(fmt.Sprint(e[0]), b, ruleID, src)
	case map[string]any:
		b, err := parseBoolToken(e["value"])
		if err != nil {
			return fmt.Errorf("%v: %w", e["predicate"], err)
		}
		add(pickStr(fmtStr(e["predicate"]), fmtStr(e["pred"])), b, fmtStr(e["rule_id"]), fmtStr(e["source"]))
	default:
		return fmt.Errorf("unsupported evidence entry %T", item)
	}
	return nil
}

func (l *flexLinks) UnmarshalYAML(n *yaml.Node) error {
	var raw []any
	if err := n.Decode(&raw); err != nil {
		return fmt.Errorf("decode links: %w", err)
	}
	for i, item := range raw {
		switch e := item.(type) {
		case []any:
			if len(e) != 3 {
				return fmt.Errorf("link %d requires [from, kind, to]", i)
			}
			*l = append(*l, application.CandidateLink{From: fmt.Sprint(e[0]), Kind: fmt.Sprint(e[1]), To: fmt.Sprint(e[2])})
		case map[string]any:
			*l = append(*l, application.CandidateLink{From: fmtStr(e["from"]), Kind: fmtStr(e["kind"]), To: fmtStr(e["to"])})
		default:
			return fmt.Errorf("link %d must be object or 3-tuple", i)
		}
	}
	return nil
}

func decodeMapVal(pred string, val any, emit func(string, bool, string, string)) error {
	if b, err := parseBoolToken(val); err == nil {
		emit(pred, b, "", "")
		return nil
	}
	arr, ok := val.([]any)
	if !ok || len(arr) == 0 {
		return fmt.Errorf("%s: invalid value %v", pred, val)
	}
	if _, nested := arr[0].([]any); nested {
		for _, sub := range arr {
			if err := decodeMapVal(pred, sub, emit); err != nil {
				return err
			}
		}
		return nil
	}
	b, err := parseBoolToken(arr[0])
	if err != nil {
		return fmt.Errorf("%s: %w", pred, err)
	}
	src := ""
	if len(arr) >= 2 {
		src = fmt.Sprint(arr[1])
	}
	emit(pred, b, "", src)
	return nil
}

func parseBoolToken(v any) (bool, error) {
	if b, ok := v.(bool); ok {
		return b, nil
	}
	if s, ok := v.(string); ok {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "yes", "true":
			return true, nil
		case "no", "false":
			return false, nil
		}
	}
	return false, fmt.Errorf("expected bool or yes/no, got %v", v)
}

func pickStr(vals ...string) string {
	for _, s := range vals {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return ""
}

func fmtStr(v any) string { s, _ := v.(string); return strings.TrimSpace(s) }
func orSlice[T any](a, b []T) []T {
	if len(a) > 0 {
		return a
	}
	return b
}
