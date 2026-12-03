package application

import (
	"strings"

	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// scopedZone keeps a Zone's identity, affiliated context, and path globs
// without holding the rule.Zone entity outside the rule aggregate.
type scopedZone struct {
	name    rule.ZoneName
	context string
	paths   []rule.Glob
}

func (z scopedZone) contains(path string) bool {
	for _, g := range z.paths {
		if g.MatchesSubtree(path) {
			return true
		}
	}
	return false
}

// domainScope is the worksite as the recorded domain sees it: the
// requested paths, the directly selected Zones, and every Zone touched by
// either paths or --zone. A recorded term anchors into the scope when a
// declaration named for it, or a declaration carrying one of its
// contracts, lies inside; a whole context anchors when a selected Zone
// is named for it, or when a touched Zone affiliates with it via
// context:.
type domainScope struct {
	paths         []string
	selectedZones []scopedZone
	touchedZones  []scopedZone
}

func worksiteScope(cfg rule.Configured, req ContextRequest) domainScope {
	scope := domainScope{}
	for _, p := range req.Paths {
		scope.paths = append(scope.paths, strings.TrimSuffix(p, "/"))
	}
	byName := map[rule.ZoneName]rule.Zone{}
	for _, m := range cfg.Zones {
		byName[m.Name()] = m
	}
	seenTouched := map[rule.ZoneName]bool{}
	toScoped := func(m rule.Zone) scopedZone {
		return scopedZone{name: m.Name(), context: m.Context(), paths: m.Paths()}
	}
	addTouched := func(m rule.Zone) {
		if seenTouched[m.Name()] {
			return
		}
		seenTouched[m.Name()] = true
		scope.touchedZones = append(scope.touchedZones, toScoped(m))
	}
	for _, name := range req.Zones {
		if m, ok := byName[rule.ZoneName(name)]; ok {
			scope.selectedZones = append(scope.selectedZones, toScoped(m))
			addTouched(m)
		}
	}
	for _, m := range cfg.Zones {
		for _, p := range req.Paths {
			if m.Contains(p) {
				addTouched(m)
				break
			}
		}
	}
	return scope
}

// contains reports whether an observed file lies inside the scope: at
// or under a requested path, or inside a selected Zone.
func (s domainScope) contains(path string) bool {
	for _, p := range s.paths {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	for _, m := range s.selectedZones {
		if m.contains(path) {
			return true
		}
	}
	return false
}

// containsSource reports whether a file:line contract source lies
// inside the scope.
func (s domainScope) containsSource(source string) bool {
	if source == "" {
		return false
	}
	path := source
	if i := strings.LastIndex(source, ":"); i >= 0 {
		path = source[:i]
	}
	return s.contains(path)
}

func zoneNamesContext(zone rule.ZoneName, context string) bool {
	want, err := rule.CaseTerm(context, "flatcase")
	if err != nil {
		return false
	}
	got, err := rule.CaseTerm(string(zone), "flatcase")
	return err == nil && got == want
}

// namesContext reports whether a selected Zone is named for the
// context: both names rendered to flatcase agree, and any explicit
// context affiliation on the Zone agrees with name.
func (s domainScope) namesContext(name string) bool {
	for _, m := range s.selectedZones {
		if m.context != "" && m.context != name {
			continue
		}
		if zoneNamesContext(m.name, name) {
			return true
		}
	}
	return false
}

// affiliatedZonesFor lists every touched Zone that declares context: name
// without itself being a Zone named for that context.
func (s domainScope) affiliatedZonesFor(name string) []string {
	var out []string
	for _, m := range s.touchedZones {
		if m.context == name && !zoneNamesContext(m.name, name) {
			out = append(out, string(m.name))
		}
	}
	return out
}

// scopeDomainKnowledge narrows a located projection to the part that
// anchors into the scope. Contexts a selected Zone is named for stay
// whole; contexts affiliated via a touched Zone's context: also stay
// whole with AffiliatedZones set; elsewhere a term stays when a
// declaration named for it or carrying one of its contracts lies inside
// the scope, an invariant or assertion stays with its owner, and a
// relation stays when it touches a kept context. Counts keeps tallying
// the whole model; Shown tallies the narrowed listing. A projection that
// was never located cannot be narrowed and is returned whole.
func scopeDomainKnowledge(dk *DomainKnowledge, carriers conformance.Carriers, scope domainScope) *DomainKnowledge {
	if dk == nil || !dk.Located {
		return dk
	}
	out := &DomainKnowledge{
		Source:  dk.Source,
		Counts:  dk.Counts,
		Scoped:  true,
		Located: dk.Located,
	}
	kept := map[string]bool{}
	for _, ctx := range dk.Contexts {
		if scope.namesContext(ctx.Name) {
			out.Contexts = append(out.Contexts, ctx)
			kept[ctx.Name] = true
			continue
		}
		narrowed, anchors := scopeContext(ctx, carriers, scope)
		affiliated := scope.affiliatedZonesFor(ctx.Name)
		if len(affiliated) > 0 {
			ctx.AffiliatedZones = affiliated
			out.Contexts = append(out.Contexts, ctx)
			kept[ctx.Name] = true
			continue
		}
		if anchors {
			out.Contexts = append(out.Contexts, narrowed)
			kept[ctx.Name] = true
		}
	}
	for _, rel := range dk.Relations {
		if kept[rel.From] || kept[rel.To] {
			out.Relations = append(out.Relations, rel)
		}
	}
	out.Shown = countKnowledge(out)
	return out
}

// scopeContext keeps the terms of one context that anchor into the
// scope, with the contracts their owners carry; the second result is
// false when nothing anchors.
func scopeContext(ctx DomainContextKnowledge, carriers conformance.Carriers, scope domainScope) (DomainContextKnowledge, bool) {
	out := DomainContextKnowledge{Name: ctx.Name}
	owners := map[string]bool{}
	anchored := func(name string) bool {
		for _, p := range carriers.TypeFiles(ctx.Name, name) {
			if scope.contains(p) {
				return true
			}
		}
		for _, inv := range ctx.Invariants {
			if inv.Owner == name && scope.containsSource(inv.Source) {
				return true
			}
		}
		for _, a := range ctx.Assertions {
			if a.Owner == name && scope.containsSource(a.Source) {
				return true
			}
		}
		return false
	}
	// An aggregate stays whole when its root or any member anchors:
	// the members are one consistency boundary with the root.
	for _, a := range ctx.Aggregates {
		keep := anchored(a.Name)
		for _, e := range a.Entities {
			keep = keep || anchored(e)
		}
		if keep {
			out.Aggregates = append(out.Aggregates, a)
			owners[a.Name] = true
		}
	}
	for _, v := range ctx.ValueObjects {
		if anchored(v) {
			out.ValueObjects = append(out.ValueObjects, v)
			owners[v] = true
		}
	}
	for _, inv := range ctx.Invariants {
		if owners[inv.Owner] {
			out.Invariants = append(out.Invariants, inv)
		}
	}
	for _, s := range ctx.Specifications {
		if scope.containsSource(s.Source) || anchored(s.Name) {
			out.Specifications = append(out.Specifications, s)
		}
	}
	for _, e := range ctx.Events {
		if anchored(e) {
			out.Events = append(out.Events, e)
		}
	}
	for _, s := range ctx.Services {
		if anchored(s) {
			out.Services = append(out.Services, s)
			owners[s] = true
		}
	}
	for _, a := range ctx.Assertions {
		if owners[a.Owner] {
			out.Assertions = append(out.Assertions, a)
		}
	}
	anchors := len(out.Aggregates)+len(out.ValueObjects)+len(out.Specifications)+len(out.Events)+len(out.Services) > 0
	return out, anchors
}

// countKnowledge tallies a projected listing the way the recorded
// model tallies itself.
func countKnowledge(dk *DomainKnowledge) vocab.Counts {
	c := vocab.Counts{Contexts: len(dk.Contexts), Relations: len(dk.Relations)}
	for _, ctx := range dk.Contexts {
		c.Aggregates += len(ctx.Aggregates)
		for _, a := range ctx.Aggregates {
			c.Entities += len(a.Entities)
		}
		c.ValueObjects += len(ctx.ValueObjects)
		c.Invariants += len(ctx.Invariants)
		c.Assertions += len(ctx.Assertions)
		c.Specifications += len(ctx.Specifications)
		c.Events += len(ctx.Events)
		c.Services += len(ctx.Services)
	}
	return c
}
