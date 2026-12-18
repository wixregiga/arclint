package vocab

import (
	"slices"
	"strings"
	"unicode"
)

// DiscoveryQuery filters recorded entries, homonyms, and questions in a UbiquitousLanguage.
type DiscoveryQuery struct {
	Terms   []string
	Context string
	Level   int
}

// DiscoveryMatch describes one recorded domain entry matching a discovery query.
type DiscoveryMatch struct {
	Context     string   `json:"context"`
	Concept     string   `json:"concept"`
	Name        string   `json:"name"`
	Owner       string   `json:"owner,omitempty"`
	Definition  string   `json:"definition,omitempty"`
	Statement   string   `json:"statement,omitempty"`
	On          string   `json:"on,omitempty"`
	Identity    string   `json:"identity,omitempty"`
	Repository  string   `json:"repository,omitempty"`
	Factory     string   `json:"factory,omitempty"`
	RaisedBy    string   `json:"raised_by,omitempty"`
	Aliases     []string `json:"aliases,omitempty"`
	MatchKind   string   `json:"match_kind"`
	QueryTerm   string   `json:"query_term,omitempty"`
	RelatedRefs []string `json:"related_refs,omitempty"`
}

// DiscoveryHomonym flags one term or alias present in multiple bounded contexts.
type DiscoveryHomonym struct {
	Term     string   `json:"term"`
	Contexts []string `json:"contexts"`
}

// DiscoveryQuestion surfaces one recorded open question.
type DiscoveryQuestion struct {
	Context string `json:"context"`
	Key     string `json:"key"`
	Text    string `json:"text"`
}

// DiscoveryResult holds model-aware lookup results for a UbiquitousLanguage.
type DiscoveryResult struct {
	Project       string              `json:"project,omitempty"`
	Contexts      []string            `json:"contexts,omitempty"`
	Matches       []DiscoveryMatch    `json:"matches,omitempty"`
	Homonyms      []DiscoveryHomonym  `json:"homonyms,omitempty"`
	OpenQuestions []DiscoveryQuestion `json:"open_questions,omitempty"`
}

type indexedEntry struct {
	match  DiscoveryMatch
	tokens map[string]bool
	names  []string
}

const (
	matchExact = "exact"
	matchAlias = "alias"
	matchToken = "token"
	matchList  = "listed"
)

// Discover searches the recorded language by exact name, alias, and normalized tokens with progressive detail levels.
func (l UbiquitousLanguage) Discover(q DiscoveryQuery) DiscoveryResult {
	level := q.Level
	if level <= 0 {
		level = 2
	}
	ctxFilter := strings.TrimSpace(q.Context)
	terms := cleanQueryTerms(q.Terms)
	entries, homonymIndex := l.indexEntries()
	res := DiscoveryResult{
		Project:  l.Project,
		Contexts: l.ContextNames(),
	}
	matchedNames := map[string]bool{}
	for _, e := range entries {
		if ctxFilter != "" && !strings.EqualFold(e.match.Context, ctxFilter) {
			continue
		}
		kind, qTerm := scoreEntry(e, terms, level >= 4)
		if kind == "" {
			continue
		}
		m := projectMatch(e.match, level, kind, qTerm)
		res.Matches = append(res.Matches, m)
		for _, n := range e.names {
			matchedNames[strings.ToLower(n)] = true
		}
	}
	slices.SortStableFunc(res.Matches, func(a, b DiscoveryMatch) int {
		return matchRank(a.MatchKind) - matchRank(b.MatchKind)
	})
	res.Homonyms = collectHomonyms(homonymIndex, terms, matchedNames)
	if level >= 2 {
		res.OpenQuestions = l.collectQuestions(ctxFilter, terms)
	}
	return res
}

func (l UbiquitousLanguage) indexEntries() ([]indexedEntry, map[string][]string) {
	var out []indexedEntry
	byName := map[string][]string{}
	add := func(m DiscoveryMatch) {
		names := append([]string{m.Name}, m.Aliases...)
		for _, n := range names {
			key := strings.ToLower(strings.TrimSpace(n))
			if key != "" && m.Context != "" && !slices.Contains(byName[key], m.Context) {
				byName[key] = append(byName[key], m.Context)
			}
		}
		toks := map[string]bool{}
		for _, s := range append(names, m.Definition, m.Statement, m.Owner) {
			for _, t := range tokenizeTerm(s) {
				toks[t] = true
			}
		}
		out = append(out, indexedEntry{match: m, tokens: toks, names: names})
	}
	for _, c := range l.Contexts {
		ctxRefs := contextRelationRefs(l.Relations, c.Name)
		add(DiscoveryMatch{
			Context:     c.Name,
			Concept:     string(ConceptBoundedContext),
			Name:        c.Name,
			Definition:  c.Definition,
			RelatedRefs: ctxRefs,
		})
		for _, a := range c.Aggregates {
			aggRefs := aggregateRefs(c, a)
			add(DiscoveryMatch{
				Context:     c.Name,
				Concept:     string(ConceptAggregate),
				Name:        a.Name,
				Definition:  a.Definition,
				Identity:    a.Identity,
				Repository:  a.Repository,
				Factory:     a.Factory,
				Aliases:     cloneStrings(a.Aliases),
				RelatedRefs: aggRefs,
			})
			if a.Repository != "" {
				add(DiscoveryMatch{
					Context:     c.Name,
					Concept:     propRepository,
					Name:        a.Repository,
					Owner:       a.Name,
					RelatedRefs: []string{"aggregate:" + c.Name + "/" + a.Name},
				})
			}
			if a.Factory != "" {
				add(DiscoveryMatch{
					Context:     c.Name,
					Concept:     propFactory,
					Name:        a.Factory,
					Owner:       a.Name,
					RelatedRefs: []string{"aggregate:" + c.Name + "/" + a.Name},
				})
			}
			for _, e := range a.Entities {
				add(DiscoveryMatch{
					Context:     c.Name,
					Concept:     string(ConceptEntity),
					Name:        e.Name,
					Owner:       a.Name,
					Definition:  e.Definition,
					Identity:    e.Identity,
					Aliases:     cloneStrings(e.Aliases),
					RelatedRefs: []string{"aggregate:" + c.Name + "/" + a.Name},
				})
			}
			for _, inv := range a.Invariants {
				add(DiscoveryMatch{
					Context:     c.Name,
					Concept:     string(ConceptInvariant),
					Name:        inv.Key,
					Owner:       a.Name,
					Statement:   inv.Statement,
					RelatedRefs: []string{"aggregate:" + c.Name + "/" + a.Name},
				})
			}
			for _, as := range a.Assertions {
				add(DiscoveryMatch{
					Context:     c.Name,
					Concept:     string(ConceptAssertion),
					Name:        as.Key,
					Owner:       a.Name,
					On:          as.On,
					Statement:   as.Statement,
					RelatedRefs: []string{"aggregate:" + c.Name + "/" + a.Name},
				})
			}
		}
		for _, v := range c.ValueObjects {
			voRefs := valueObjectRefs(c, v)
			add(DiscoveryMatch{
				Context:     c.Name,
				Concept:     string(ConceptValueObject),
				Name:        v.Name,
				Definition:  v.Definition,
				Aliases:     cloneStrings(v.Aliases),
				RelatedRefs: voRefs,
			})
			for _, inv := range v.Invariants {
				add(DiscoveryMatch{
					Context:     c.Name,
					Concept:     string(ConceptInvariant),
					Name:        inv.Key,
					Owner:       v.Name,
					Statement:   inv.Statement,
					RelatedRefs: []string{"value_object:" + c.Name + "/" + v.Name},
				})
			}
		}
		for _, ev := range c.Events {
			var refs []string
			if ev.RaisedBy != "" {
				refs = []string{"aggregate:" + c.Name + "/" + ev.RaisedBy}
			}
			add(DiscoveryMatch{
				Context:     c.Name,
				Concept:     string(ConceptDomainEvent),
				Name:        ev.Name,
				Definition:  ev.Definition,
				RaisedBy:    ev.RaisedBy,
				RelatedRefs: refs,
			})
		}
		for _, s := range c.Services {
			refs := make([]string, 0, len(s.Assertions))
			for _, as := range s.Assertions {
				refs = append(refs, "assertion:"+c.Name+"/"+s.Name+"/"+as.Key)
			}
			add(DiscoveryMatch{
				Context:     c.Name,
				Concept:     string(ConceptDomainService),
				Name:        s.Name,
				Definition:  s.Definition,
				RelatedRefs: refs,
			})
			for _, as := range s.Assertions {
				add(DiscoveryMatch{
					Context:     c.Name,
					Concept:     string(ConceptAssertion),
					Name:        as.Key,
					Owner:       s.Name,
					On:          as.On,
					Statement:   as.Statement,
					RelatedRefs: []string{"domain_service:" + c.Name + "/" + s.Name},
				})
			}
		}
		for _, sp := range c.Specifications {
			add(DiscoveryMatch{
				Context:    c.Name,
				Concept:    string(ConceptSpecification),
				Name:       sp.Name,
				Definition: sp.Definition,
			})
		}
		for _, uc := range c.UseCases {
			add(DiscoveryMatch{
				Context:    c.Name,
				Concept:    string(ConceptUseCase),
				Name:       uc.Name,
				Definition: uc.Definition,
				Aliases:    cloneStrings(uc.Aliases),
			})
		}
	}
	return out, byName
}

func contextRelationRefs(rels []ContextRelation, ctx string) []string {
	var refs []string
	for _, r := range rels {
		if r.From == ctx || r.To == ctx {
			refs = append(refs, "relation:"+r.From+"->"+r.To+" ("+string(r.Kind)+")")
		}
	}
	return refs
}

func aggregateRefs(c BoundedContext, a Aggregate) []string {
	var refs []string
	for _, e := range a.Entities {
		refs = append(refs, "entity:"+c.Name+"/"+a.Name+"/"+e.Name)
	}
	for _, inv := range a.Invariants {
		refs = append(refs, "invariant:"+c.Name+"/"+a.Name+"/"+inv.Key)
	}
	for _, as := range a.Assertions {
		refs = append(refs, "assertion:"+c.Name+"/"+a.Name+"/"+as.Key)
	}
	if a.Repository != "" {
		refs = append(refs, "repository:"+c.Name+"/"+a.Repository)
	}
	if a.Factory != "" {
		refs = append(refs, "factory:"+c.Name+"/"+a.Factory)
	}
	for _, ev := range c.Events {
		if ev.RaisedBy == a.Name {
			refs = append(refs, "domain_event:"+c.Name+"/"+ev.Name)
		}
	}
	return refs
}

func valueObjectRefs(c BoundedContext, v ValueObject) []string {
	var refs []string
	for _, inv := range v.Invariants {
		refs = append(refs, "invariant:"+c.Name+"/"+v.Name+"/"+inv.Key)
	}
	for _, a := range c.Aggregates {
		if a.Identity == v.Name {
			refs = append(refs, "aggregate:"+c.Name+"/"+a.Name)
		}
		for _, e := range a.Entities {
			if e.Identity == v.Name {
				refs = append(refs, "entity:"+c.Name+"/"+a.Name+"/"+e.Name)
			}
		}
	}
	return refs
}

func matchRank(kind string) int {
	switch kind {
	case matchExact:
		return 0
	case matchAlias:
		return 1
	case matchToken:
		return 2
	default:
		return 3
	}
}

func scoreEntry(e indexedEntry, terms []string, listWhenEmpty bool) (string, string) {
	if len(terms) == 0 {
		if listWhenEmpty {
			return matchList, ""
		}
		return "", ""
	}
	qualified := e.match.Context + "/" + e.match.Name
	for _, t := range terms {
		if strings.EqualFold(e.match.Name, t) || strings.EqualFold(qualified, t) {
			return matchExact, t
		}
	}
	for _, t := range terms {
		for _, a := range e.match.Aliases {
			if strings.EqualFold(a, t) {
				return matchAlias, t
			}
		}
	}
	for _, t := range terms {
		for _, tok := range tokenizeTerm(t) {
			if e.tokens[tok] {
				return matchToken, t
			}
		}
	}
	return "", ""
}

func projectMatch(m DiscoveryMatch, level int, kind, qTerm string) DiscoveryMatch {
	out := DiscoveryMatch{
		Context:   m.Context,
		Concept:   m.Concept,
		Name:      m.Name,
		Owner:     m.Owner,
		MatchKind: kind,
		QueryTerm: qTerm,
	}
	if level >= 2 {
		out.Definition = m.Definition
		out.Statement = m.Statement
		out.On = m.On
		out.Identity = m.Identity
		out.Aliases = cloneStrings(m.Aliases)
	}
	if level >= 3 {
		out.Repository = m.Repository
		out.Factory = m.Factory
		out.RaisedBy = m.RaisedBy
		out.RelatedRefs = cloneStrings(m.RelatedRefs)
	}
	return out
}

func collectHomonyms(byName map[string][]string, terms []string, matchedNames map[string]bool) []DiscoveryHomonym {
	querySet := map[string]bool{}
	for _, t := range terms {
		querySet[strings.ToLower(t)] = true
		if idx := strings.LastIndex(t, "/"); idx >= 0 {
			querySet[strings.ToLower(t[idx+1:])] = true
		}
	}
	var keys []string
	for k, ctxs := range byName {
		if len(ctxs) < 2 {
			continue
		}
		if len(terms) == 0 || querySet[k] || matchedNames[k] {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	out := make([]DiscoveryHomonym, 0, len(keys))
	for _, k := range keys {
		ctxs := cloneStrings(byName[k])
		slices.Sort(ctxs)
		out = append(out, DiscoveryHomonym{Term: k, Contexts: ctxs})
	}
	return out
}

func (l UbiquitousLanguage) collectQuestions(ctxFilter string, terms []string) []DiscoveryQuestion {
	var out []DiscoveryQuestion
	for _, c := range l.Contexts {
		if ctxFilter != "" && !strings.EqualFold(c.Name, ctxFilter) {
			continue
		}
		for _, q := range c.Questions {
			if len(terms) == 0 || questionMatchesTerms(q, terms) {
				out = append(out, DiscoveryQuestion{Context: c.Name, Key: q.Key, Text: q.Text})
			}
		}
	}
	return out
}

func questionMatchesTerms(q Question, terms []string) bool {
	qToks := map[string]bool{}
	for _, tok := range tokenizeTerm(q.Key + " " + q.Text) {
		qToks[tok] = true
	}
	for _, t := range terms {
		if strings.EqualFold(q.Key, t) {
			return true
		}
		for _, tok := range tokenizeTerm(t) {
			if qToks[tok] {
				return true
			}
		}
	}
	return false
}

func cleanQueryTerms(terms []string) []string {
	var out []string
	for _, t := range terms {
		if s := strings.TrimSpace(t); s != "" {
			out = append(out, s)
		}
	}
	return out
}

func tokenizeTerm(raw string) []string {
	var tokens []string
	var cur []rune
	flush := func() {
		if len(cur) == 0 {
			return
		}
		tok := strings.ToLower(string(cur))
		cur = cur[:0]
		if len(tok) < 3 || isStopWord(tok) {
			return
		}
		tokens = append(tokens, tok)
		if stem := singularToken(tok); stem != "" && stem != tok {
			tokens = append(tokens, stem)
		}
	}
	runes := []rune(raw)
	for i, r := range runes {
		if !unicode.IsLetter(r) && !unicode.IsDigit(r) {
			flush()
			continue
		}
		if i > 0 && unicode.IsUpper(r) && unicode.IsLower(runes[i-1]) {
			flush()
		}
		cur = append(cur, r)
	}
	flush()
	return tokens
}

func singularToken(tok string) string {
	switch {
	case len(tok) > 4 && strings.HasSuffix(tok, "ies"):
		return tok[:len(tok)-3] + "y"
	case len(tok) > 3 && strings.HasSuffix(tok, "s") && !strings.HasSuffix(tok, "ss"):
		return tok[:len(tok)-1]
	default:
		return ""
	}
}

var discoveryStopWords = func() map[string]bool {
	m := map[string]bool{}
	for _, w := range strings.Fields("the and for with that this from into one all are was has can must not") {
		m[w] = true
	}
	return m
}()

func isStopWord(w string) bool {
	return discoveryStopWords[w]
}

// ScopeMatches filters discovery matches by context and, for owner-scoped entries, by owner.
func ScopeMatches(matches []DiscoveryMatch, concept, ctxName, owner string) []DiscoveryMatch {
	ownerScoped := concept == string(ConceptEntity) ||
		concept == string(ConceptInvariant) ||
		concept == string(ConceptAssertion) ||
		concept == propRepository ||
		concept == propFactory
	var out []DiscoveryMatch
	for _, m := range matches {
		if ctxName != "" && m.Context != "" && !strings.EqualFold(m.Context, ctxName) {
			continue
		}
		if ownerScoped && owner != "" && m.Owner != "" && !strings.EqualFold(m.Owner, owner) {
			continue
		}
		out = append(out, m)
	}
	return out
}

// CanonicalAliasName returns the unique canonical entry name when matches hit a recorded alias.
func CanonicalAliasName(matches []DiscoveryMatch, concept, ctxName, owner string) string {
	found := ""
	for _, m := range ScopeMatches(matches, concept, ctxName, owner) {
		if m.MatchKind != matchAlias || m.Name == "" {
			continue
		}
		sameConcept := m.Concept == concept || (concept == string(ConceptAggregateRoot) && m.Concept == string(ConceptAggregate))
		if !sameConcept {
			continue
		}
		if found != "" && found != m.Name {
			return ""
		}
		found = m.Name
	}
	return found
}
