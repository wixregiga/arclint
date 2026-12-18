package vocab

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"slices"
	"strings"
)

// FieldDiff records one semantic field change on an existing entry.
type FieldDiff struct {
	Path   string `json:"path"`
	Field  string `json:"field"`
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
}

// LanguageDiff summarizes entries created, updated, or removed between two languages.
type LanguageDiff struct {
	Created []string    `json:"created,omitempty"`
	Updated []string    `json:"updated,omitempty"`
	Removed []string    `json:"removed,omitempty"`
	Changes []FieldDiff `json:"changes,omitempty"`
}

// Empty reports whether no semantic differences were found.
func (d LanguageDiff) Empty() bool {
	return len(d.Created) == 0 && len(d.Updated) == 0 && len(d.Removed) == 0 && len(d.Changes) == 0
}

type canonicalContext struct {
	Name           string
	Definition     string
	Aggregates     []Aggregate
	ValueObjects   []ValueObject
	Events         []DomainEvent
	Services       []DomainService
	Specifications []Specification
	UseCases       []UseCase
	Questions      []Question
}

func stripContext(c BoundedContext) canonicalContext {
	cc := canonicalContext{Name: c.Name, Definition: c.Definition}
	if len(c.Aggregates) > 0 {
		cc.Aggregates = make([]Aggregate, len(c.Aggregates))
		for j, a := range c.Aggregates {
			cc.Aggregates[j] = withoutLines(a).(Aggregate)
		}
	}
	if len(c.ValueObjects) > 0 {
		cc.ValueObjects = make([]ValueObject, len(c.ValueObjects))
		for j, v := range c.ValueObjects {
			cc.ValueObjects[j] = withoutLines(v).(ValueObject)
		}
	}
	if len(c.Events) > 0 {
		cc.Events = make([]DomainEvent, len(c.Events))
		for j, ev := range c.Events {
			cc.Events[j] = withoutLines(ev).(DomainEvent)
		}
	}
	if len(c.Services) > 0 {
		cc.Services = make([]DomainService, len(c.Services))
		for j, s := range c.Services {
			cc.Services[j] = withoutLines(s).(DomainService)
		}
	}
	if len(c.Specifications) > 0 {
		cc.Specifications = make([]Specification, len(c.Specifications))
		for j, sp := range c.Specifications {
			cc.Specifications[j] = withoutLines(sp).(Specification)
		}
	}
	if len(c.UseCases) > 0 {
		cc.UseCases = make([]UseCase, len(c.UseCases))
		for j, uc := range c.UseCases {
			cc.UseCases[j] = withoutLines(uc).(UseCase)
		}
	}
	if len(c.Questions) > 0 {
		cc.Questions = make([]Question, len(c.Questions))
		for j, q := range c.Questions {
			cc.Questions[j] = withoutLines(q).(Question)
		}
	}
	return cc
}

// Revision returns a canonical SHA-256 hash of the recorded language, ignoring file path and line numbers.
func (l UbiquitousLanguage) Revision() string {
	type canonicalLanguage struct {
		Project     string
		Description string
		Contexts    []canonicalContext
		Relations   []ContextRelation
	}
	canon := canonicalLanguage{
		Project:     l.Project,
		Description: l.Description,
	}
	if len(l.Contexts) > 0 {
		canon.Contexts = make([]canonicalContext, len(l.Contexts))
		for i, c := range l.Contexts {
			canon.Contexts[i] = stripContext(c)
		}
	}
	if len(l.Relations) > 0 {
		canon.Relations = make([]ContextRelation, len(l.Relations))
		for i, r := range l.Relations {
			r.Line = 0
			canon.Relations[i] = r
		}
	}
	raw, _ := json.Marshal(canon)
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// SummaryDiff compares this language against other and returns structured created, updated, and removed entries.
func (l UbiquitousLanguage) SummaryDiff(other UbiquitousLanguage) LanguageDiff {
	before := languageEntries(l)
	after := languageEntries(other)
	var diff LanguageDiff
	for _, path := range slices.Sorted(maps.Keys(after)) {
		bFields, existed := before[path]
		if !existed {
			diff.Created = append(diff.Created, path)
			continue
		}
		aFields := after[path]
		changed := false
		allFields := map[string]bool{}
		for f := range bFields {
			allFields[f] = true
		}
		for f := range aFields {
			allFields[f] = true
		}
		for _, f := range slices.Sorted(maps.Keys(allFields)) {
			if bFields[f] != aFields[f] {
				changed = true
				diff.Changes = append(diff.Changes, FieldDiff{
					Path:   path,
					Field:  f,
					Before: bFields[f],
					After:  aFields[f],
				})
			}
		}
		if changed {
			diff.Updated = append(diff.Updated, path)
		}
	}
	for _, path := range slices.Sorted(maps.Keys(before)) {
		if _, exists := after[path]; !exists {
			diff.Removed = append(diff.Removed, path)
		}
	}
	return diff
}

const propRelationKind = "kind"

func languageEntries(l UbiquitousLanguage) map[string]map[string]string {
	entries := map[string]map[string]string{}
	if l.Project != "" || l.Description != "" {
		entries["project"] = map[string]string{
			propName:        l.Project,
			propDescription: l.Description,
		}
	}
	for _, c := range l.Contexts {
		entries["context:"+c.Name] = map[string]string{propDefinition: c.Definition}
		for _, a := range c.Aggregates {
			aggPath := c.Name + "/" + a.Name
			entries["aggregate:"+aggPath] = map[string]string{
				propDefinition: a.Definition,
				propIdentity:   a.Identity,
				propAliases:    strings.Join(a.Aliases, ", "),
				propRepository: a.Repository,
				propFactory:    a.Factory,
			}
			for _, e := range a.Entities {
				entries["entity:"+aggPath+"/"+e.Name] = map[string]string{
					propDefinition: e.Definition,
					propIdentity:   e.Identity,
					propAliases:    strings.Join(e.Aliases, ", "),
				}
			}
			for _, inv := range a.Invariants {
				entries["invariant:"+aggPath+"/"+inv.Key] = map[string]string{
					propStatement:  inv.Statement,
					propVerifiedBy: strings.Join(inv.VerifiedBy, ", "),
				}
			}
			for _, as := range a.Assertions {
				entries["assertion:"+aggPath+"/"+as.Key] = map[string]string{
					"on":           as.On,
					propStatement:  as.Statement,
					propVerifiedBy: strings.Join(as.VerifiedBy, ", "),
				}
			}
		}
		for _, v := range c.ValueObjects {
			voPath := c.Name + "/" + v.Name
			entries["value_object:"+voPath] = map[string]string{
				propDefinition: v.Definition,
				propAliases:    strings.Join(v.Aliases, ", "),
			}
			for _, inv := range v.Invariants {
				entries["invariant:"+voPath+"/"+inv.Key] = map[string]string{
					propStatement:  inv.Statement,
					propVerifiedBy: strings.Join(inv.VerifiedBy, ", "),
				}
			}
		}
		for _, ev := range c.Events {
			entries["domain_event:"+c.Name+"/"+ev.Name] = map[string]string{
				propDefinition: ev.Definition,
				"raised_by":    ev.RaisedBy,
			}
		}
		for _, s := range c.Services {
			svcPath := c.Name + "/" + s.Name
			entries["domain_service:"+svcPath] = map[string]string{propDefinition: s.Definition}
			for _, as := range s.Assertions {
				entries["assertion:"+svcPath+"/"+as.Key] = map[string]string{
					"on":           as.On,
					propStatement:  as.Statement,
					propVerifiedBy: strings.Join(as.VerifiedBy, ", "),
				}
			}
		}
		for _, sp := range c.Specifications {
			entries["specification:"+c.Name+"/"+sp.Name] = map[string]string{propDefinition: sp.Definition}
		}
		for _, uc := range c.UseCases {
			entries["use_case:"+c.Name+"/"+uc.Name] = map[string]string{
				propDefinition: uc.Definition,
				propAliases:    strings.Join(uc.Aliases, ", "),
			}
		}
		for _, q := range c.Questions {
			entries["question:"+c.Name+"/"+q.Key] = map[string]string{"text": q.Text}
		}
	}
	for _, r := range l.Relations {
		entries["relation:"+r.From+"->"+r.To] = map[string]string{
			propRelationKind: string(r.Kind),
			propDescription:  r.Description,
		}
	}
	return entries
}
