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
	sup, con, brave, cued, hard, conf, cconf map[string]bool
	pinned, deferred                         map[string]string
	review, reason                           map[string][]string
	cues                                     [2][]application.Evidence
	derived                                  []application.DerivedFact
	edges                                    [2][][2]string
	splits                                   [][2]string
}

func newCandState() *candState {
	return &candState{
		sup: map[string]bool{}, con: map[string]bool{}, brave: map[string]bool{}, cued: map[string]bool{},
		hard: map[string]bool{}, conf: map[string]bool{}, cconf: map[string]bool{},
		pinned: map[string]string{}, deferred: map[string]string{}, review: map[string][]string{}, reason: map[string][]string{},
	}
}

func isASPAtom(s string) bool {
	if len(s) == 0 || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		if c := s[i]; (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' {
			return false
		}
	}
	return true
}

func mapAndValidateBatch(batch application.ClassificationBatch, meta *metamodel) (toASP, fromASP map[string]string, err error) {
	if len(batch.Items) == 0 {
		return nil, nil, fmt.Errorf("supply at least one candidate item")
	}
	toASP = make(map[string]string, len(batch.Items))
	fromASP = make(map[string]string, len(batch.Items))
	seen := make(map[string]bool, len(batch.Items))
	for _, it := range batch.Items {
		id := strings.TrimSpace(it.ID)
		if id == "" || seen[id] {
			return nil, nil, fmt.Errorf("invalid or duplicate candidate id %q", id)
		}
		seen[id] = true
		if isASPAtom(id) {
			toASP[it.ID], fromASP[id] = id, it.ID
		}
		for _, k := range it.Check {
			if !meta.concepts[k] {
				return nil, nil, fmt.Errorf("unknown concept %q for %q", k, id)
			}
		}
		for _, f := range it.Facts {
			if _, ok := meta.questions[f.Predicate]; !ok {
				return nil, nil, fmt.Errorf("unknown predicate %q for %q", f.Predicate, id)
			}
		}
		for _, q := range it.Cues {
			if _, ok := meta.questions[q.Predicate]; !ok {
				return nil, nil, fmt.Errorf("unknown cue predicate %q for %q", q.Predicate, id)
			}
		}
	}
	next := 0
	for _, it := range batch.Items {
		if toASP[it.ID] != "" {
			continue
		}
		for {
			cid := fmt.Sprintf("item_%d", next)
			next++
			if fromASP[cid] == "" {
				toASP[it.ID], fromASP[cid] = cid, it.ID
				break
			}
		}
	}
	for _, l := range batch.Links {
		if toASP[l.From] == "" || toASP[l.To] == "" || !meta.linkKinds[l.Kind] {
			return nil, nil, fmt.Errorf("invalid link %s %s %s", l.From, l.Kind, l.To)
		}
	}
	return toASP, fromASP, nil
}

func compileComponent(cp application.ClassificationBatch, toASP map[string]string, meta *metamodel) (cueDisp map[string]string, lp string, hasFacts, hasCues bool) {
	cueDisp, usedCue := map[string]string{}, map[string]bool{}
	for _, it := range cp.Items {
		for _, q := range it.Cues {
			if aspCue := strings.TrimSpace(q.RuleID); isASPAtom(aspCue) {
				usedCue[aspCue] = true
			}
		}
	}
	var b strings.Builder
	cueIdx := 0
	for _, it := range cp.Items {
		cid := toASP[it.ID]
		for _, k := range orAll(it.Check, meta.conceptKeys) {
			fmt.Fprintf(&b, "focus_concept(%s,%s).\n", cid, k)
		}
		fmt.Fprintf(&b, "candidate(%s).\n", cid)
		if it.Context != "" {
			fmt.Fprintf(&b, "candidate_context(%s, %s).\n", cid, aspQuote(it.Context))
		}
		for _, f := range it.Facts {
			hasFacts = true
			fmt.Fprintf(&b, "direct_fact(%s, %s, %s, %s).\n", cid, f.Predicate, boolYesNo(f.Value), aspQuote(f.Source))
		}
		for _, q := range it.Cues {
			hasCues = true
			aspCue := strings.TrimSpace(q.RuleID)
			if !isASPAtom(aspCue) {
				for {
					cand := fmt.Sprintf("cue_%d", cueIdx)
					cueIdx++
					if !usedCue[cand] {
						aspCue, usedCue[cand] = cand, true
						break
					}
				}
			}
			if cueDisp[aspCue] = aspCue; strings.TrimSpace(q.RuleID) != "" {
				cueDisp[aspCue] = q.RuleID
			}
			fmt.Fprintf(&b, "cue(%s, %s, %s, %s, %s).\n", cid, q.Predicate, boolYesNo(q.Value), aspCue, aspQuote(q.Source))
		}
	}
	for _, l := range cp.Links {
		fmt.Fprintf(&b, "candidate_link(%s, %s, %s).\n", toASP[l.From], l.Kind, toASP[l.To])
	}
	return cueDisp, b.String(), hasFacts, hasCues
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
		case atomSupported:
			p.sup[args[1]] = true
		case atomContradicted:
			p.con[args[1]] = true
		case "concept_conflict":
			p.cconf[args[1]] = true
		case "ev_hard":
			p.hard[args[1]] = true
		case "conflict":
			p.conf[args[1]] = true
		case "pinned_hard":
			p.pinned[args[1]] = args[2]
		case atomDeferred:
			p.deferred[args[1]] = args[2]
		case "discuss_review":
			p.review[args[1]] = append(p.review[args[1]], args[2])
		case "contrary_reason":
			p.reason[args[1]] = append(p.reason[args[1]], args[2]+": "+args[3])
		case "active_cue", "cue_retracted":
			i := 0
			if pred == "cue_retracted" {
				i = 1
			}
			p.cues[i] = append(p.cues[i], application.Evidence{Predicate: args[1], Value: args[2] == valYes, RuleID: mapOrKeep(cueDisp, args[3])})
		case "derived_fact":
			p.derived = append(p.derived, application.DerivedFact{Predicate: args[1], Value: args[2], RuleID: args[3], Source: mapOrKeep(fromASP, args[4])})
		case "active_realization", "active_specialization":
			i := 0
			if pred == "active_specialization" {
				i = 1
			}
			p.edges[i] = append(p.edges[i], [2]string{args[1], args[2]})
		}
	}
	for i, pass := range [][]string{brave, cued} {
		for _, atom := range pass {
			if pred, args := parseAtom(atom); pred == atomSupported && len(args) == 2 && fromASP[args[0]] != "" {
				if i == 0 {
					states[fromASP[args[0]]].brave[args[1]] = true
				} else {
					states[fromASP[args[0]]].cued[args[1]] = true
				}
			}
		}
	}
	return nil
}

func buildItemReport(it application.CandidateInput, p *candState, meta *metamodel, statuses map[[2]string]vocab.VerdictStatus, witnesses map[[2]string][2][]application.PredVal, alts map[[3]string][][]application.PredVal, strictTrace, cueTrace map[[2]string][]application.TraceEdge, warnings []string, showAll, compact bool) application.ItemReport {
	all := make(map[string]application.ConceptVerdict, len(meta.conceptKeys))
	for _, k := range meta.conceptKeys {
		st := statuses[[2]string{it.ID, k}]
		v := application.ConceptVerdict{Concept: k, Status: st, Action: application.VerdictAction(k, st), ArclintKind: application.ArclintKind(k), Review: p.review[k]}
		if len(it.Check) == 0 || slices.Contains(it.Check, k) {
			attachBackfill(&v, it.ID, k, st, witnesses, alts, strictTrace, cueTrace, compact)
		}
		switch st {
		case vocab.VerdictDeferred:
			v.Reason = p.deferred[k]
		case vocab.VerdictContradicted:
			v.Reasons = p.reason[k]
		case vocab.VerdictConflict:
			cSet, mSet := map[string]bool{}, map[string]bool{}
			for _, cr := range meta.criteria[k] {
				if cr.role == "test" || cr.role == criterionRoleAny {
					if p.conf[cr.pred] {
						cSet[cr.pred] = true
					}
					if !p.hard[cr.pred] {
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
			if all[e[0]].Status == vocab.VerdictSupported && all[e[1]].Status == vocab.VerdictSupported {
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
	}
	keys := meta.conceptKeys
	if !showAll && len(it.Check) > 0 {
		keys = it.Check
	}
	shown := make([]application.ConceptVerdict, 0, len(keys))
	for _, k := range keys {
		if showAll || len(it.Check) > 0 || all[k].Status != vocab.VerdictOpen {
			shown = append(shown, all[k])
		}
	}
	if !showAll && len(it.Check) == 0 {
		ord := map[vocab.VerdictStatus]int{vocab.VerdictConflict: 0, vocab.VerdictSupported: 1, vocab.VerdictDeferred: 2, vocab.VerdictPlausible: 3, vocab.VerdictContradicted: 4}
		slices.SortFunc(shown, func(a, b application.ConceptVerdict) int {
			return cmp.Or(cmp.Compare(ord[a.Status], ord[b.Status]), cmp.Compare(a.Concept, b.Concept))
		})
	}
	return application.ItemReport{
		ID: it.ID, Label: it.Label, Context: it.Context, Verdicts: shown,
		Conflicts: buildConflictQuotes(it, p, strictTrace), DerivedFacts: p.derived,
		ActiveCues: p.cues[0], RetractedCues: p.cues[1], Splits: p.splits, LinkWarnings: warnings,
	}
}

func attachBackfill(v *application.ConceptVerdict, id, k string, st vocab.VerdictStatus, witnesses map[[2]string][2][]application.PredVal, alts map[[3]string][][]application.PredVal, strictTrace, cueTrace map[[2]string][]application.TraceEdge, compact bool) {
	if !compact {
		if v.Why = strictTrace[[2]string{id, k}]; st == vocab.VerdictPlausible {
			v.Why = cueTrace[[2]string{id, k}]
		}
	}
	if st != vocab.VerdictOpen && st != vocab.VerdictPlausible && st != vocab.VerdictDeferred {
		return
	}
	pair := witnesses[[2]string{id, k}]
	if compact {
		for _, pv := range pair[0] {
			v.Missing = append(v.Missing, pv.Predicate+"="+pv.Value)
		}
		return
	}
	v.ToProve, v.ToRefute = pair[0], pair[1]
	if pa := alts[[3]string{id, k, dirProve}]; len(pa) > 0 {
		v.ToProve, v.ProveAlternatives = pa[0], pa
	}
	if ra := alts[[3]string{id, k, dirRefute}]; len(ra) > 0 {
		v.ToRefute, v.RefuteAlternatives = ra[0], ra
	}
}

func buildConflictQuotes(it application.CandidateInput, p *candState, trace map[[2]string][]application.TraceEdge) []application.ConflictQuote {
	if len(p.conf) == 0 {
		return nil
	}
	yesSrc, noSrc := map[string][]string{}, map[string][]string{}
	add := func(m map[string][]string, pred, src string) {
		if src != "" && !slices.Contains(m[pred], src) {
			m[pred] = append(m[pred], src)
		}
	}
	for _, f := range it.Facts {
		src := normalizeSource(f.Source)
		if f.Value {
			add(yesSrc, f.Predicate, src)
		} else {
			add(noSrc, f.Predicate, src)
		}
	}
	for key, edges := range trace {
		if key[0] == it.ID {
			for _, e := range edges {
				switch e.Value {
				case valYes:
					add(yesSrc, e.Predicate, e.Source)
				case valNo:
					add(noSrc, e.Predicate, e.Source)
				}
			}
		}
	}
	out := make([]application.ConflictQuote, 0, len(p.conf))
	for _, pred := range slices.Sorted(maps.Keys(p.conf)) {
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
		if warmFacts != nil && rule == "direct" && args[6] == "direct" {
			var srcs []string
			for _, f := range warmFacts {
				if src := normalizeSource(f.Source); f.Predicate == args[3] && boolYesNo(f.Value) == args[4] && !slices.Contains(srcs, src) {
					srcs = append(srcs, src)
				}
			}
			if len(srcs) > 0 {
				sort.Strings(srcs)
				for _, s := range srcs {
					graph[key] = append(graph[key], application.TraceEdge{Candidate: owner, Predicate: args[3], Value: args[4], Rule: rule, Source: s})
				}
				continue
			}
		}
		graph[key] = append(graph[key], application.TraceEdge{Candidate: owner, Predicate: args[3], Value: args[4], Rule: rule, Source: args[6]})
	}
	return graph
}

func collectLinkDiagnostics(items []application.CandidateInput, links []application.CandidateLink, states map[string]*candState) map[string][]string {
	ctxOf, diags, hom, roots := make(map[string]string, len(items)), map[string][]string{}, map[string][]string{}, map[string][]string{}
	for _, it := range items {
		ctxOf[it.ID] = it.Context
	}
	for _, l := range links {
		if l.Kind == linkHomonymSplits && !slices.Contains(hom[l.To], l.From) {
			hom[l.To] = append(hom[l.To], l.From)
		} else if l.Kind == "root_candidate_of" && !slices.Contains(roots[l.To], l.From) {
			roots[l.To] = append(roots[l.To], l.From)
		}
	}
	for dst, srcs := range hom {
		if len(states[dst].splits) > 0 {
			continue
		}
		sort.Strings(srcs)
		var miss, reasons []string
		for _, s := range srcs {
			if states[s].pinned["setting"] != valYes {
				miss = append(miss, s)
			}
		}
		if len(srcs) < 2 {
			reasons = append(reasons, "requires >=2 distinct sources")
		} else if len(srcs)-len(miss) < 2 {
			reasons = append(reasons, "sources "+strings.Join(miss, ", ")+" lack setting=yes")
		}
		if states[dst].pinned["shared_vocabulary"] != valNo {
			reasons = append(reasons, "target lacks shared_vocabulary=no")
		}
		if len(reasons) > 0 {
			diags[dst] = append(diags[dst], "homonym_splits: "+strings.Join(reasons, "; "))
		}
	}
	for _, l := range links {
		if l.Kind == linkHomonymSplits {
			continue
		}
		if cs, cd := ctxOf[l.From], ctxOf[l.To]; cs != "" && cd != "" && cs != cd {
			diags[l.To] = append(diags[l.To], fmt.Sprintf("%s (%s -> %s): different candidate_context (%s != %s)", l.Kind, l.From, l.To, cs, cd))
			continue
		}
		if l.Kind != "root_candidate_of" || states[l.To].pinned["one_root"] != valYes || states[l.From].pinned["root_entity"] == valYes ||
			slices.ContainsFunc(states[l.From].derived, func(d application.DerivedFact) bool { return d.RuleID == "xcand_agg_to_root" && d.Source == l.To }) ||
			slices.ContainsFunc(states[l.To].derived, func(d application.DerivedFact) bool { return d.RuleID == "xcand_root_to_agg" && d.Source == l.From }) {
			continue
		}
		var same []string
		for _, r := range roots[l.To] {
			if ctxOf[r] == "" || ctxOf[l.To] == "" || ctxOf[r] == ctxOf[l.To] {
				same = append(same, r)
			}
		}
		if sort.Strings(same); len(same) > 1 {
			diags[l.From] = append(diags[l.From], fmt.Sprintf("root_candidate_of (%s -> %s): multiple competing root candidates (%s)", l.From, l.To, strings.Join(same, ", ")))
		} else if !states[l.To].sup["aggregate"] {
			diags[l.From] = append(diags[l.From], fmt.Sprintf("root_candidate_of (%s -> %s): target aggregate %s is not fully Supported", l.From, l.To, l.To))
		}
	}
	return diags
}
