// Package metaadapter decodes strict JSON/YAML meta batches and renders
// concise Markdown, JSON, or YAML outputs for `arclint meta`.
package metaadapter

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// Codec implements cli.MetaCodec using strict gopkg.in/yaml.v3 and encoding/json.
type Codec struct{}

// New returns the meta CLI codec adapter.
func New() Codec { return Codec{} }

type (
	flexEv    []application.Evidence
	flexLinks []application.CandidateLink

	classifyWireItem struct {
		ID      string   `yaml:"id"`
		Label   string   `yaml:"label"`
		Context string   `yaml:"context"`
		Check   []string `yaml:"check"`
		Facts   flexEv   `yaml:"facts"`
		Cues    flexEv   `yaml:"cues"`
	}
	defineWireItem struct {
		ID         string                      `yaml:"id"`
		Label      string                      `yaml:"label"`
		Context    string                      `yaml:"context"`
		Facts      flexEv                      `yaml:"facts"`
		Cues       flexEv                      `yaml:"cues"`
		Evidence   []application.EvidenceBlock `yaml:"evidence"`
		Concept    string                      `yaml:"concept"`
		Claim      string                      `yaml:"claim"`
		Check      []string                    `yaml:"check"`
		Name       string                      `yaml:"name"`
		Owner      string                      `yaml:"owner"`
		Definition string                      `yaml:"definition"`
		Statement  string                      `yaml:"statement"`
		On         string                      `yaml:"on"`
		Text       string                      `yaml:"text"`
		Identity   string                      `yaml:"identity"`
		Aliases    []string                    `yaml:"aliases"`
		Repository string                      `yaml:"repository"`
		Factory    string                      `yaml:"factory"`
		RaisedBy   string                      `yaml:"raised_by"`
		VerifiedBy []string                    `yaml:"verified_by"`
		From       string                      `yaml:"from"`
		To         string                      `yaml:"to"`
	}
)

func decodeStrict(raw []byte, dst any) error {
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(dst); err != nil {
		if errors.Is(err, io.EOF) {
			return fmt.Errorf("input is empty")
		}
		return fmt.Errorf("parse input: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return fmt.Errorf("parse trailing document: %w", err)
		}
		return fmt.Errorf("unexpected trailing YAML document")
	}
	return nil
}

// DecodeBatch strictly parses JSON or YAML classification batches.
func (Codec) DecodeBatch(raw []byte) (application.ClassificationBatch, error) {
	var doc struct {
		Items []classifyWireItem `yaml:"items"`
		Links flexLinks          `yaml:"links"`
	}
	if err := decodeStrict(raw, &doc); err != nil {
		return application.ClassificationBatch{}, fmt.Errorf("classify input: %w", err)
	}
	if len(doc.Items) == 0 {
		return application.ClassificationBatch{}, fmt.Errorf("classify input requires non-empty items")
	}
	items := make([]application.CandidateInput, len(doc.Items))
	for i, w := range doc.Items {
		items[i] = application.CandidateInput{ID: strings.TrimSpace(w.ID), Label: strings.TrimSpace(w.Label), Context: strings.TrimSpace(w.Context), Check: w.Check, Facts: w.Facts, Cues: w.Cues}
	}
	return application.ClassificationBatch{Items: items, Links: doc.Links}, nil
}

// DecodeEvaluate strictly parses a JSON or YAML `arclint meta evaluate` request.
func (Codec) DecodeEvaluate(raw []byte) (application.EvaluateRequest, error) {
	var doc struct {
		Intent           string                       `yaml:"intent"`
		Audience         string                       `yaml:"audience"`
		ExpectedRevision string                       `yaml:"expected_revision"`
		Project          *application.EvaluateProject `yaml:"project"`
		Items            []application.EvaluateItem   `yaml:"items"`
		Links            flexLinks                    `yaml:"links"`
	}
	if err := decodeStrict(raw, &doc); err != nil {
		return application.EvaluateRequest{}, fmt.Errorf("evaluate input: %w", err)
	}
	if p := doc.Project; p != nil && strings.TrimSpace(p.Name) == "" && strings.TrimSpace(p.Description) == "" {
		return application.EvaluateRequest{}, fmt.Errorf("evaluate input: project requires name or description")
	}
	return application.EvaluateRequest{
		Intent:           strings.TrimSpace(doc.Intent),
		Audience:         strings.TrimSpace(doc.Audience),
		ExpectedRevision: strings.TrimSpace(doc.ExpectedRevision),
		Project:          doc.Project,
		Items:            doc.Items,
		Links:            doc.Links,
	}, nil
}

// DecodeDefine strictly parses a JSON or YAML `arclint meta define` batch.
func (Codec) DecodeDefine(raw []byte) (application.DefineBatch, error) {
	var doc struct {
		ExpectedRevision string `yaml:"expected_revision"`
		Digest           string `yaml:"digest"`
		Project          *struct {
			Name        string `yaml:"name"`
			Description string `yaml:"description"`
		} `yaml:"project"`
		Items     []defineWireItem `yaml:"items"`
		Links     flexLinks        `yaml:"links"`
		Relations []struct {
			From        string                      `yaml:"from"`
			To          string                      `yaml:"to"`
			Kind        string                      `yaml:"kind"`
			Description string                      `yaml:"description"`
			Facts       flexEv                      `yaml:"facts"`
			Evidence    []application.EvidenceBlock `yaml:"evidence"`
		} `yaml:"relations"`
	}
	if err := decodeStrict(raw, &doc); err != nil {
		return application.DefineBatch{}, fmt.Errorf("define input: %w", err)
	}
	if doc.Project == nil && len(doc.Items) == 0 && len(doc.Relations) == 0 {
		return application.DefineBatch{}, fmt.Errorf("define input is empty; supply project, items, or relations")
	}
	out := application.DefineBatch{
		ExpectedRevision: strings.TrimSpace(doc.ExpectedRevision),
		Digest:           strings.TrimSpace(doc.Digest),
		Links:            doc.Links,
		Items:            make([]application.DefineEntryInput, 0, len(doc.Items)),
	}
	if p := doc.Project; p != nil {
		setName, setDesc := strings.TrimSpace(p.Name) != "", strings.TrimSpace(p.Description) != ""
		if !setName && !setDesc {
			return application.DefineBatch{}, fmt.Errorf("define input: project requires name or description")
		}
		out.Project = &application.DefineProjectRequest{SetName: setName, Name: p.Name, SetDescription: setDesc, Description: p.Description}
	}
	for _, w := range doc.Items {
		if w.Repository != "" && strings.TrimSpace(w.Repository) == "" {
			return application.DefineBatch{}, fmt.Errorf("define input: item %q has whitespace-only repository", strings.TrimSpace(w.ID))
		}
		if w.Factory != "" && strings.TrimSpace(w.Factory) == "" {
			return application.DefineBatch{}, fmt.Errorf("define input: item %q has whitespace-only factory", strings.TrimSpace(w.ID))
		}
		concept := strings.TrimSpace(w.Concept)
		claim := strings.TrimSpace(w.Claim)
		if concept != "" && claim != "" && concept != claim {
			return application.DefineBatch{}, fmt.Errorf("define input: item %q specifies both concept %q and claim %q", strings.TrimSpace(w.ID), concept, claim)
		}
		if concept == "" {
			concept = claim
		}
		if from, to := strings.TrimSpace(w.From), strings.TrimSpace(w.To); from != "" || to != "" {
			out.Relations = append(out.Relations, application.DefineRelationInput{
				DefineRelationRequest: application.DefineRelationRequest{From: from, To: to, SetKind: concept != "", Kind: concept, SetDescription: strings.TrimSpace(w.Definition) != "", Description: w.Definition},
				Facts:                 w.Facts,
				Evidence:              w.Evidence,
			})
			continue
		}
		out.Items = append(out.Items, application.DefineEntryInput{
			ID: strings.TrimSpace(w.ID), Facts: w.Facts, Cues: w.Cues, Evidence: w.Evidence,
			Req: application.DefineDomainRequest{
				Concept: concept, Context: strings.TrimSpace(w.Context), Owner: strings.TrimSpace(w.Owner), Name: strings.TrimSpace(w.Name),
				Change: vocab.Change{
					SetDefinition: w.Definition != "", Definition: w.Definition, SetStatement: w.Statement != "", Statement: w.Statement,
					SetOn: w.On != "", On: w.On, SetVerifiedBy: len(w.VerifiedBy) > 0, VerifiedBy: w.VerifiedBy,
					SetText: w.Text != "", Text: w.Text, SetIdentity: w.Identity != "", Identity: w.Identity,
					SetAliases: len(w.Aliases) > 0, Aliases: w.Aliases, SetRepository: w.Repository != "", Repository: strings.TrimSpace(w.Repository),
					SetFactory: w.Factory != "", Factory: strings.TrimSpace(w.Factory), SetRaisedBy: w.RaisedBy != "", RaisedBy: w.RaisedBy,
				},
			},
		})
	}
	for _, r := range doc.Relations {
		out.Relations = append(out.Relations, application.DefineRelationInput{
			DefineRelationRequest: application.DefineRelationRequest{From: strings.TrimSpace(r.From), To: strings.TrimSpace(r.To), SetKind: strings.TrimSpace(r.Kind) != "", Kind: strings.TrimSpace(r.Kind), SetDescription: strings.TrimSpace(r.Description) != "", Description: r.Description},
			Facts:                 r.Facts,
			Evidence:              r.Evidence,
		})
	}
	return out, nil
}

func (f *flexEv) UnmarshalYAML(n *yaml.Node) error {
	var raw any
	if err := n.Decode(&raw); err != nil {
		return fmt.Errorf("decode evidence: %w", err)
	}
	switch v := raw.(type) {
	case nil:
	case map[string]any:
		for _, p := range slices.Sorted(maps.Keys(v)) {
			if err := f.addVal(p, v[p]); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range v {
			e, ok := item.([]any)
			if !ok || len(e) < 2 {
				return fmt.Errorf("evidence entry must be [predicate, value, ...]")
			}
			b, err := parseBool(e[1])
			if err != nil {
				return fmt.Errorf("%v: %w", e[0], err)
			}
			var r, s string
			if len(e) >= 4 {
				r, s = fmt.Sprint(e[2]), fmt.Sprint(e[3])
			} else if len(e) == 3 {
				s = fmt.Sprint(e[2])
			}
			*f = append(*f, application.Evidence{Predicate: fmt.Sprint(e[0]), Value: b, RuleID: r, Source: s})
		}
	default:
		return fmt.Errorf("evidence must be map or tuple list, got %T", raw)
	}
	return nil
}

func (f *flexEv) addVal(pred string, val any) error {
	if b, err := parseBool(val); err == nil {
		*f = append(*f, application.Evidence{Predicate: pred, Value: b})
		return nil
	}
	arr, ok := val.([]any)
	if !ok || len(arr) == 0 {
		return fmt.Errorf("%s: invalid value %v", pred, val)
	}
	if _, nested := arr[0].([]any); nested {
		for _, sub := range arr {
			if err := f.addVal(pred, sub); err != nil {
				return err
			}
		}
		return nil
	}
	b, err := parseBool(arr[0])
	if err != nil {
		return fmt.Errorf("%s: %w", pred, err)
	}
	src := ""
	if len(arr) >= 2 {
		src = fmt.Sprint(arr[1])
	}
	*f = append(*f, application.Evidence{Predicate: pred, Value: b, Source: src})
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
			for k := range e {
				if k != "from" && k != "kind" && k != "to" {
					return fmt.Errorf("link %d: unknown field %q", i, k)
				}
			}
			*l = append(*l, application.CandidateLink{From: fmt.Sprint(e["from"]), Kind: fmt.Sprint(e["kind"]), To: fmt.Sprint(e["to"])})
		default:
			return fmt.Errorf("link %d must be object or 3-tuple", i)
		}
	}
	return nil
}

func parseBool(v any) (bool, error) {
	switch x := v.(type) {
	case bool:
		return x, nil
	case string:
		switch strings.ToLower(strings.TrimSpace(x)) {
		case "yes", "true":
			return true, nil
		case "no", "false":
			return false, nil
		}
	}
	return false, fmt.Errorf("expected bool or yes/no, got %v", v)
}
