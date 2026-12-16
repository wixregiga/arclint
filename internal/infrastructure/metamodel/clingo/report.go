package clingo

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

type candState struct {
	sets    map[string]map[string]bool
	kv      map[string]map[string]string
	review  map[string][]string
	reason  map[string][]application.ContraryReason
	cues    [2][]application.Evidence
	derived []application.DerivedFact
	edges   [2][][2]string
	splits  [][2]string
}

func (p *candState) addFlag(group, k string) {
	if p.sets == nil {
		p.sets = map[string]map[string]bool{}
	}
	addSet(p.sets, group, k)
}

func (p *candState) setKV(group, k, v string) {
	if p.kv == nil {
		p.kv = map[string]map[string]string{}
	}
	if p.kv[group] == nil {
		p.kv[group] = map[string]string{}
	}
	p.kv[group][k] = v
}

func compileCase(batch application.ClassificationBatch, meta *metamodel) (toASP, fromASP, cueDisp map[string]string, lp string, hasFacts, hasCues bool, err error) {
	if len(batch.Items) == 0 {
		return nil, nil, nil, "", false, false, fmt.Errorf("supply at least one candidate item")
	}
	toASP, fromASP, cueDisp = make(map[string]string, len(batch.Items)), make(map[string]string, len(batch.Items)), map[string]string{}
	var b strings.Builder
	cueIdx := 0
	for i, it := range batch.Items {
		id := strings.TrimSpace(it.ID)
		if id == "" || toASP[id] != "" {
			return nil, nil, nil, "", false, false, fmt.Errorf("invalid or duplicate candidate id %q", id)
		}
		cid := fmt.Sprintf("item_%d", i)
		toASP[id], fromASP[cid] = cid, id
		for _, k := range it.Check {
			if _, ok := meta.concepts[k]; !ok {
				return nil, nil, nil, "", false, false, fmt.Errorf("unknown concept %q for %q", k, id)
			}
		}
		for _, k := range orAll(it.Check, meta.conceptKeys) {
			fmt.Fprintf(&b, "focus_concept(%s,%s).\n", cid, k)
		}
		fmt.Fprintf(&b, "candidate(%s).\n", cid)
		if it.Context != "" {
			fmt.Fprintf(&b, "candidate_context(%s,%s).\n", cid, aspQuote(it.Context))
		}
		for _, f := range it.Facts {
			if _, ok := meta.questions[f.Predicate]; !ok {
				return nil, nil, nil, "", false, false, fmt.Errorf("unknown predicate %q for %q", f.Predicate, id)
			}
			hasFacts = true
			fmt.Fprintf(&b, "direct_fact(%s,%s,%s,%s).\n", cid, f.Predicate, boolYesNo(f.Value), aspQuote(f.Source))
		}
		for _, q := range it.Cues {
			if _, ok := meta.questions[q.Predicate]; !ok {
				return nil, nil, nil, "", false, false, fmt.Errorf("unknown cue predicate %q for %q", q.Predicate, id)
			}
			hasCues = true
			aspCue := fmt.Sprintf("cue_%d", cueIdx)
			cueIdx++
			cueDisp[aspCue] = aspCue
			if strings.TrimSpace(q.RuleID) != "" {
				cueDisp[aspCue] = q.RuleID
			}
			fmt.Fprintf(&b, "cue(%s,%s,%s,%s,%s).\n", cid, q.Predicate, boolYesNo(q.Value), aspCue, aspQuote(q.Source))
		}
	}
	for _, l := range batch.Links {
		if toASP[l.From] == "" || toASP[l.To] == "" || !meta.linkKinds[l.Kind] {
			return nil, nil, nil, "", false, false, fmt.Errorf("invalid link %s %s %s", l.From, l.Kind, l.To)
		}
		fmt.Fprintf(&b, "candidate_link(%s,%s,%s).\n", toASP[l.From], l.Kind, toASP[l.To])
	}
	return toASP, fromASP, cueDisp, b.String(), hasFacts, hasCues, nil
}

func itemSig(it application.CandidateInput) string {
	var b strings.Builder
	b.WriteString(strings.Join(it.Check, ",") + "|")
	for _, f := range it.Facts {
		fmt.Fprintf(&b, "%s=%v:%s;", f.Predicate, f.Value, f.Source)
	}
	for _, q := range it.Cues {
		fmt.Fprintf(&b, "|%s=%v:%s:%s;", q.Predicate, q.Value, q.RuleID, q.Source)
	}
	return b.String()
}

func ingestAtoms(cautious, brave, cued []string, states map[string]*candState, fromASP, cueDisp map[string]string) error {
	sorted := slices.Clone(cautious)
	sort.Strings(sorted)
	for _, atom := range sorted {
		pred, args := parseAtom(atom)
		if pred == "unjustified" {
			return fmt.Errorf("unjustified hard evidence without well-founded trace: %s", atom)
		}
		if pred == "context_split_recommended" && len(args) == 3 && fromASP[args[2]] != "" {
			a, b := mapOrKeep(fromASP, args[0]), mapOrKeep(fromASP, args[1])
			if a > b {
				a, b = b, a
			}
			states[fromASP[args[2]]].splits = append(states[fromASP[args[2]]].splits, [2]string{a, b})
			continue
		}
		if len(args) < 2 || fromASP[args[0]] == "" {
			continue
		}
		p := states[fromASP[args[0]]]
		switch pred {
		case atomSupported, atomContradicted, atomConceptConflict, "ev_hard", "conflict":
			p.addFlag(pred, args[1])
		case atomPinnedHard, atomDeferred:
			p.setKV(pred, args[1], args[2])
		case "discuss_review":
			if p.review == nil {
				p.review = map[string][]string{}
			}
			p.review[args[1]] = append(p.review[args[1]], args[2])
		case "contrary_reason":
			if p.reason == nil {
				p.reason = map[string][]application.ContraryReason{}
			}
			p.reason[args[1]] = append(p.reason[args[1]], application.ContraryReason{Predicate: args[2], Message: args[3]})
		case "active_cue":
			p.cues[0] = append(p.cues[0], application.Evidence{Predicate: args[1], Value: args[2] == valYes, RuleID: mapOrKeep(cueDisp, args[3])})
		case "cue_retracted":
			p.cues[1] = append(p.cues[1], application.Evidence{Predicate: args[1], Value: args[2] == valYes, RuleID: mapOrKeep(cueDisp, args[3])})
		case "derived_fact":
			p.derived = append(p.derived, application.DerivedFact{Predicate: args[1], Value: args[2], RuleID: args[3], Source: mapOrKeep(fromASP, args[4])})
		case "active_realization":
			p.edges[0] = append(p.edges[0], [2]string{args[1], args[2]})
		case "active_specialization":
			p.edges[1] = append(p.edges[1], [2]string{args[1], args[2]})
		}
	}
	for _, pass := range []struct {
		atoms []string
		group string
	}{{brave, modeBrave}, {cued, "cued"}} {
		for _, atom := range pass.atoms {
			if pred, args := parseAtom(atom); pred == atomSupported && len(args) == 2 && fromASP[args[0]] != "" {
				states[fromASP[args[0]]].addFlag(pass.group, args[1])
			}
		}
	}
	return nil
}

func buildItemReport(it application.CandidateInput, p *candState, meta *metamodel, statuses map[[2]string]vocab.VerdictStatus, witnesses map[[2]string][2][]application.PredVal, alts map[[3]string][][]application.PredVal, strictTrace, cueTrace map[[2]string][]application.TraceEdge, warnings []string, showAll bool) application.ItemReport {
	all := make(map[string]application.ConceptVerdict, len(meta.conceptKeys))
	for _, k := range meta.conceptKeys {
		st := statuses[[2]string{it.ID, k}]
		v := application.ConceptVerdict{Concept: k, Status: st, Action: application.VerdictAction(k, st), ArclintKind: application.ArclintKind(k), Review: p.review[k]}
		if len(it.Check) == 0 || slices.Contains(it.Check, k) {
			v.Why = strictTrace[[2]string{it.ID, k}]
			if st == vocab.VerdictPlausible {
				v.Why = cueTrace[[2]string{it.ID, k}]
			}
			attachWitnesses(&v, it.ID, k, st, witnesses, alts)
		}
		switch st {
		case vocab.VerdictDeferred:
			v.Reason = p.kv[atomDeferred][k]
		case vocab.VerdictContradicted:
			v.Reasons = p.reason[k]
		case vocab.VerdictConflict:
			cSet, mSet := map[string]bool{}, map[string]bool{}
			for _, cr := range meta.criteria[k] {
				if cr.role == "test" || cr.role == "any" {
					if p.sets["conflict"][cr.pred] {
						cSet[cr.pred] = true
					}
					if !p.sets["ev_hard"][cr.pred] {
						mSet[cr.pred] = true
					}
				}
			}
			v.Conflicts, v.Missing = slices.Sorted(maps.Keys(cSet)), slices.Sorted(maps.Keys(mSet))
		default:
		}
		all[k] = v
	}
	for i, list := range p.edges {
		for _, e := range list {
			if all[e[0]].Status != vocab.VerdictSupported || all[e[1]].Status != vocab.VerdictSupported {
				continue
			}
			v := all[e[0]]
			dst := &v.Specializes
			if i == 0 {
				dst = &v.Realizes
			}
			if !slices.Contains(*dst, e[1]) {
				*dst = append(*dst, e[1])
				sort.Strings(*dst)
				all[e[0]] = v
			}
		}
	}
	var shown []application.ConceptVerdict
	switch {
	case showAll:
		for _, k := range meta.conceptKeys {
			shown = append(shown, all[k])
		}
	case len(it.Check) > 0:
		for _, k := range it.Check {
			shown = append(shown, all[k])
		}
	default:
		order := map[vocab.VerdictStatus]int{vocab.VerdictConflict: 0, vocab.VerdictSupported: 1, vocab.VerdictDeferred: 2, vocab.VerdictPlausible: 3, vocab.VerdictContradicted: 4}
		for _, k := range meta.conceptKeys {
			if all[k].Status != vocab.VerdictOpen {
				shown = append(shown, all[k])
			}
		}
		slices.SortFunc(shown, func(a, b application.ConceptVerdict) int {
			return cmp.Or(cmp.Compare(order[a.Status], order[b.Status]), cmp.Compare(a.Concept, b.Concept))
		})
	}
	return application.ItemReport{
		ID: it.ID, Context: it.Context, Check: it.Check, Verdicts: shown, AllVerdicts: all,
		Conflicts: buildConflictQuotes(it, p, strictTrace), DerivedFacts: p.derived,
		ActiveCues: p.cues[0], RetractedCues: p.cues[1], Splits: p.splits, LinkWarnings: warnings,
	}
}

func attachWitnesses(v *application.ConceptVerdict, id, k string, st vocab.VerdictStatus, witnesses map[[2]string][2][]application.PredVal, alts map[[3]string][][]application.PredVal) {
	if st != vocab.VerdictOpen && st != vocab.VerdictPlausible && st != vocab.VerdictDeferred {
		return
	}
	pair := witnesses[[2]string{id, k}]
	v.ToProve, v.ToRefute = pair[0], pair[1]
	if pa := alts[[3]string{id, k, dirProve}]; len(pa) > 0 {
		v.ToProve, v.ProveAlternatives = pa[0], pa
	}
	if ra := alts[[3]string{id, k, dirRefute}]; len(ra) > 0 {
		v.ToRefute, v.RefuteAlternatives = ra[0], ra
	}
}

func buildConflictQuotes(it application.CandidateInput, p *candState, trace map[[2]string][]application.TraceEdge) []application.ConflictQuote {
	if len(p.sets["conflict"]) == 0 {
		return nil
	}
	yesSrc, noSrc := map[string][]string{}, map[string][]string{}
	add := func(m map[string][]string, pred, src string) {
		if src != "" && !slices.Contains(m[pred], src) {
			m[pred] = append(m[pred], src)
		}
	}
	for _, f := range it.Facts {
		if f.Value {
			add(yesSrc, f.Predicate, f.Source)
		} else {
			add(noSrc, f.Predicate, f.Source)
		}
	}
	for key, edges := range trace {
		if key[0] != it.ID {
			continue
		}
		for _, e := range edges {
			switch e.Value {
			case valYes:
				add(yesSrc, e.Predicate, e.Source)
			case valNo:
				add(noSrc, e.Predicate, e.Source)
			}
		}
	}
	out := make([]application.ConflictQuote, 0, len(p.sets["conflict"]))
	for _, pred := range slices.Sorted(maps.Keys(p.sets["conflict"])) {
		out = append(out, application.ConflictQuote{Predicate: pred, YesSources: yesSrc[pred], NoSources: noSrc[pred]})
	}
	return out
}

func parseTraceGraph(atoms []string, fromASP, cueDisp map[string]string, warmFacts []application.Evidence) map[[2]string][]application.TraceEdge {
	graph, sorted := map[[2]string][]application.TraceEdge{}, slices.Clone(atoms)
	sort.Strings(sorted)
	for _, atom := range sorted {
		pred, args := parseAtom(atom)
		if (pred != "origin" && pred != "reason") || len(args) < 7 {
			continue
		}
		key, owner, rule := [2]string{mapOrKeep(fromASP, args[0]), args[1]}, mapOrKeep(fromASP, args[2]), mapOrKeep(cueDisp, args[5])
		if pred == "reason" && len(args) == 9 {
			from := [3]string{mapOrKeep(fromASP, args[6]), args[7], args[8]}
			graph[key] = append(graph[key], application.TraceEdge{Candidate: owner, Predicate: args[3], Value: args[4], Rule: rule, From: &from})
			continue
		}
		matched := false
		if warmFacts != nil && rule == "direct" && args[6] == "direct" {
			for _, f := range warmFacts {
				if f.Predicate == args[3] && boolYesNo(f.Value) == args[4] {
					matched = true
					graph[key] = append(graph[key], application.TraceEdge{Candidate: owner, Predicate: args[3], Value: args[4], Rule: rule, Source: f.Source})
				}
			}
		}
		if !matched {
			graph[key] = append(graph[key], application.TraceEdge{Candidate: owner, Predicate: args[3], Value: args[4], Rule: rule, Source: args[6]})
		}
	}
	return graph
}

func collectLinkDiagnostics(items []application.CandidateInput, links []application.CandidateLink, states map[string]*candState) map[string][]string {
	byID := make(map[string]application.CandidateInput, len(items))
	for _, it := range items {
		byID[it.ID] = it
	}
	diags, homonyms, rootsByAgg := map[string][]string{}, map[string]map[string]bool{}, map[string]map[string]bool{}
	for _, l := range links {
		switch l.Kind {
		case linkHomonymSplits:
			addSet(homonyms, l.To, l.From)
		case linkRootCandidate:
			addSet(rootsByAgg, l.To, l.From)
		}
	}
	for dst, srcs := range homonyms {
		if len(states[dst].splits) > 0 {
			continue
		}
		var missing, reasons []string
		for _, s := range slices.Sorted(maps.Keys(srcs)) {
			if states[s].kv[atomPinnedHard]["setting"] != valYes {
				missing = append(missing, s)
			}
		}
		if len(srcs) < 2 {
			reasons = append(reasons, "requires >=2 distinct source context candidates")
		} else if len(srcs)-len(missing) < 2 {
			reasons = append(reasons, "sources "+strings.Join(missing, ", ")+" lack setting=yes")
		}
		if states[dst].kv[atomPinnedHard]["shared_vocabulary"] != valNo {
			reasons = append(reasons, "target lacks shared_vocabulary=no")
		}
		if len(reasons) > 0 {
			diags[dst] = append(diags[dst], "homonym_splits did not fire: "+strings.Join(reasons, "; "))
		}
	}
	for _, l := range links {
		if l.Kind == linkHomonymSplits {
			continue
		}
		ctxS, ctxD := byID[l.From].Context, byID[l.To].Context
		if ctxS != "" && ctxD != "" && ctxS != ctxD {
			diags[l.To] = append(diags[l.To], fmt.Sprintf("%s (%s -> %s) blocked by different candidate_context (%s != %s)", l.Kind, l.From, l.To, ctxS, ctxD))
			continue
		}
		if l.Kind != linkRootCandidate || states[l.To].kv[atomPinnedHard]["one_root"] != valYes || states[l.From].kv[atomPinnedHard]["root_entity"] == valYes ||
			slices.ContainsFunc(states[l.From].derived, func(d application.DerivedFact) bool { return d.RuleID == "xcand_agg_to_root" && d.Source == l.To }) ||
			slices.ContainsFunc(states[l.To].derived, func(d application.DerivedFact) bool { return d.RuleID == "xcand_root_to_agg" && d.Source == l.From }) {
			continue
		}
		var sameCtx []string
		for _, r := range slices.Sorted(maps.Keys(rootsByAgg[l.To])) {
			if cr := byID[r].Context; cr == "" || ctxD == "" || cr == ctxD {
				sameCtx = append(sameCtx, r)
			}
		}
		if len(sameCtx) > 1 {
			diags[l.From] = append(diags[l.From], fmt.Sprintf("root_candidate_of (%s -> %s) did not designate root_entity: multiple competing root candidates (%s)", l.From, l.To, strings.Join(sameCtx, ", ")))
		} else if !states[l.To].sets[atomSupported]["aggregate"] {
			diags[l.From] = append(diags[l.From], fmt.Sprintf("root_candidate_of (%s -> %s) did not designate root_entity: target aggregate %s is not fully Supported", l.From, l.To, l.To))
		}
	}
	return diags
}
