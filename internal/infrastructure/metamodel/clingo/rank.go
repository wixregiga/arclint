package clingo

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

type metamodel struct {
	concepts    map[string]bool
	conceptKeys []string
	criteria    map[string][]struct{ pred, role, expected string }
	questions   map[string]application.SchemaPredicate
	weight      map[string]int
	turnOrder   map[string]int
	linkKinds   map[string]bool
	transfers   []struct{ kind, dir, targetPred, ruleID string }
	inputs      map[[2]string][]string
}

func parseMetamodel(atoms []string) *metamodel {
	m := &metamodel{
		concepts: map[string]bool{}, criteria: map[string][]struct{ pred, role, expected string }{},
		questions: map[string]application.SchemaPredicate{}, weight: map[string]int{},
		turnOrder: map[string]int{}, linkKinds: map[string]bool{linkHomonymSplits: true}, inputs: map[[2]string][]string{},
	}
	spaces, sorted := map[string]string{}, slices.Clone(atoms)
	sort.Strings(sorted)
	for _, atom := range sorted {
		pred, args := parseAtom(atom)
		switch pred {
		case "concept":
			m.concepts[args[0]] = true
		case "effective_criterion":
			m.criteria[args[0]] = append(m.criteria[args[0]], struct{ pred, role, expected string }{args[1], args[2], args[3]})
		case "formal_question":
			cost, _ := strconv.Atoi(args[3])
			m.questions[args[0]] = application.SchemaPredicate{Key: args[0], Prompt: args[1], Participant: args[2], Cost: cost}
		case "space":
			spaces[args[0]] = args[1]
		case "weight":
			m.weight[args[0]], _ = strconv.Atoi(args[1])
		case "turn_order":
			m.turnOrder[args[0]], _ = strconv.Atoi(args[1])
		case "transfer_rule":
			m.linkKinds[args[0]] = true
			m.transfers = append(m.transfers, struct{ kind, dir, targetPred, ruleID string }{args[0], args[1], args[2], args[3]})
		case "transfer_input":
			m.inputs[[2]string{args[0], args[1]}] = append(m.inputs[[2]string{args[0], args[1]}], args[2]+"="+args[3])
		}
	}
	for k, q := range m.questions {
		q.Space = spaces[k]
		m.questions[k] = q
	}
	m.conceptKeys = slices.Sorted(maps.Keys(m.concepts))
	return m
}

func (m *metamodel) linkKindDocs() map[string][]string {
	out := map[string][]string{linkHomonymSplits: {"cross-context: (>=2 distinct setting=yes sources, target shared_vocabulary=no) -> context_split_recommended"}}
	for _, tr := range m.transfers {
		for _, val := range []string{valYes, valNo} {
			if ins := m.inputs[[2]string{tr.ruleID, val}]; len(ins) > 0 {
				out[tr.kind] = append(out[tr.kind], fmt.Sprintf("%s: (%s) -> %s=%s", tr.dir, strings.Join(ins, ", "), tr.targetPred, val))
			}
		}
	}
	return out
}

// rankQuestions scores candidate predicates in canonical participant-tier order
// across a bounded worker pool and stops probing later tiers once >=limit settle a concept.
func (c *Classifier) rankQuestions(items []application.CandidateInput, states map[string]*candState, statuses map[[2]string]vocab.VerdictStatus, reports []application.ItemReport, meta *metamodel, prober *ctrlPool, compact bool) error {
	wMin, wExp, wSpl, wProg := float64(meta.weight["minimax"])/4, float64(meta.weight["expected"])/4, float64(meta.weight["split"])/4, float64(meta.weight["progress"])/4
	limit := 5
	if compact {
		limit = 1
	}
	return runPool(len(items), workerBudget(), func(idx int) error {
		it := items[idx]
		surv, allDef, archDef := map[string]bool{}, true, true
		for _, k := range orAll(it.Check, meta.conceptKeys) {
			if st := statuses[[2]string{it.ID, k}]; st == vocab.VerdictOpen || st == vocab.VerdictPlausible || st == vocab.VerdictDeferred {
				surv[k], allDef, archDef = true, allDef && st == vocab.VerdictDeferred, archDef && (k == "aggregate" || k == "aggregate_root")
			}
		}
		if len(surv) == 0 {
			return nil
		}
		archDef = allDef && archDef
		p, byTier, seenNeed := states[it.ID], map[int][]string{}, map[string]bool{}
		for k := range surv {
			for _, cr := range meta.criteria[k] {
				if (cr.role != "test" && cr.role != "any") || p.hard[cr.pred] || seenNeed[cr.pred] {
					continue
				}
				seenNeed[cr.pred] = true
				fq := meta.questions[cr.pred]
				if archDef && fq.Participant == "domain_expert" {
					continue
				}
				tier := meta.turnOrder[fq.Participant]
				if archDef {
					tier = 0
				}
				byTier[tier] = append(byTier[tier], cr.pred)
			}
		}
		base, seenBase := slices.Clone(it.Facts), map[string]bool{}
		for _, f := range base {
			seenBase[f.Predicate] = true
		}
		for _, df := range p.derived {
			if !seenBase[df.Predicate] {
				base, seenBase[df.Predicate] = append(base, application.Evidence{Predicate: df.Predicate, Value: df.Value == valYes, Source: "derived:" + df.RuleID}), true
			}
		}
		type scored struct {
			q                            application.RankedQuestion
			settlesAny, tier, minimaxRem int
		}
		var ranked []scored
		settling := 0
		for _, tier := range slices.Sorted(maps.Keys(byTier)) {
			if settling >= limit {
				break
			}
			preds := byTier[tier]
			sort.Strings(preds)
			res, err := probeTier(prober, base, preds, len(items) == 1)
			if err != nil {
				return err
			}
			for _, pred := range preds {
				yBr, ySet, yConf := parseProbe(res[pred+"=yes"], surv, p.conf, allDef)
				nBr, nSet, nConf := parseProbe(res[pred+"=no"], surv, p.conf, allDef)
				if yConf || nConf {
					continue
				}
				mRem, split := max(len(surv)-ySet, len(surv)-nSet), 0.0
				if len(yBr[1]) > 0 && len(nBr[1]) > 0 && !slices.Equal(yBr[1], nBr[1]) {
					split = wSpl
				}
				fq := meta.questions[pred]
				raw := wMin*float64(len(surv)-mRem) + wExp*float64(ySet+nSet)/2 + split + wProg
				settlesAny := 1
				if ySet > 0 || nSet > 0 {
					settlesAny, settling = 0, settling+1
				}
				ranked = append(ranked, scored{
					q: application.RankedQuestion{
						Key: pred, Participant: fq.Participant, Space: fq.Space, Cost: fq.Cost,
						Score: math.Round(raw*(10.0/float64(fq.Cost))*1000) / 1000, Prompt: fq.Prompt,
						IfYes: map[string][]string{"supported": yBr[0], "contradicted": yBr[1], "deferred": yBr[2]},
						IfNo:  map[string][]string{"supported": nBr[0], "contradicted": nBr[1], "deferred": nBr[2]},
					},
					settlesAny: settlesAny, tier: tier, minimaxRem: mRem,
				})
			}
		}
		slices.SortFunc(ranked, func(a, b scored) int {
			return cmp.Or(cmp.Compare(a.settlesAny, b.settlesAny), cmp.Compare(a.tier, b.tier), cmp.Compare(b.q.Score, a.q.Score), cmp.Compare(a.minimaxRem, b.minimaxRem), cmp.Compare(a.q.Cost, b.q.Cost), cmp.Compare(a.q.Key, b.q.Key))
		})
		out := make([]application.RankedQuestion, min(limit, len(ranked)))
		for i := range out {
			out[i] = ranked[i].q
		}
		reports[idx].NextQuestions = out
		return nil
	})
}

func probeTier(prober *ctrlPool, base []application.Evidence, preds []string, parallel bool) (map[string][]string, error) {
	if !parallel || len(preds) < 6 {
		return prober.probeWhatIf(base, preds)
	}
	w := min(workerBudget(), len(preds)/3)
	chunks := make([][]string, w)
	for i, p := range preds {
		chunks[i%w] = append(chunks[i%w], p)
	}
	parts := make([]map[string][]string, w)
	if err := runPool(w, w, func(i int) error {
		var err error
		parts[i], err = prober.probeWhatIf(base, chunks[i])
		return err
	}); err != nil {
		return nil, err
	}
	out := make(map[string][]string, len(preds)*2)
	for _, m := range parts {
		maps.Copy(out, m)
	}
	return out, nil
}

func parseProbe(atoms []string, surv, baseConf map[string]bool, allDef bool) ([3][]string, int, bool) {
	sets, settled := [3]map[string]bool{{}, {}, {}}, map[string]bool{}
	for _, atom := range atoms {
		if pred, args := parseAtom(atom); len(args) >= 2 {
			if pred == "conflict" && !baseConf[args[1]] {
				return [3][]string{}, 0, true
			}
			if !surv[args[1]] {
				continue
			}
			switch pred {
			case atomSupported:
				sets[0][args[1]], settled[args[1]] = true, true
			case atomContradicted:
				sets[1][args[1]], settled[args[1]] = true, true
			case atomDeferred:
				sets[2][args[1]] = true
				if !allDef {
					settled[args[1]] = true
				}
			}
		}
	}
	var out [3][]string
	for i := range 3 {
		if out[i] = slices.Sorted(maps.Keys(sets[i])); out[i] == nil {
			out[i] = []string{}
		}
	}
	return out, len(settled), false
}

func extractWitnessSets(models [][]string, aspID, concept, dir string, meta *metamodel) [][]application.PredVal {
	seen, sets := map[string]bool{}, [][]application.PredVal(nil)
	costOf := func(p string) int {
		if q, ok := meta.questions[p]; ok {
			return q.Cost
		}
		return 999
	}
	for _, atoms := range models {
		var items []application.PredVal
		for _, atom := range atoms {
			if pred, args := parseAtom(atom); pred == "witness" && len(args) == 5 && args[0] == aspID && args[1] == concept && args[2] == dir {
				items = append(items, application.PredVal{Predicate: args[3], Value: args[4]})
			}
		}
		slices.SortFunc(items, func(a, b application.PredVal) int {
			return cmp.Or(cmp.Compare(costOf(a.Predicate), costOf(b.Predicate)), cmp.Compare(a.Predicate, b.Predicate), cmp.Compare(a.Value, b.Value))
		})
		var sig strings.Builder
		for _, x := range items {
			sig.WriteString(x.Predicate + "=" + x.Value + ";")
		}
		if !seen[sig.String()] {
			seen[sig.String()], sets = true, append(sets, items)
		}
	}
	totalCost := func(xs []application.PredVal) (s int) {
		for _, x := range xs {
			s += costOf(x.Predicate)
		}
		return s
	}
	slices.SortFunc(sets, func(a, b []application.PredVal) int {
		if d := cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(totalCost(a), totalCost(b))); d != 0 {
			return d
		}
		for k := range a {
			if d := cmp.Or(cmp.Compare(a[k].Predicate, b[k].Predicate), cmp.Compare(a[k].Value, b[k].Value)); d != 0 {
				return d
			}
		}
		return 0
	})
	return sets
}

func runPool(n, limit int, fn func(int) error) error {
	if n == 0 {
		return nil
	}
	workers := min(max(1, limit), n)
	jobs := make(chan int, n)
	for i := range n {
		jobs <- i
	}
	close(jobs)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for idx := range jobs {
				if err := fn(idx); err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
				}
			}
		}()
	}
	wg.Wait()
	return firstErr
}

func orAll(a, b []string) []string {
	if len(a) > 0 {
		return a
	}
	return b
}

func boolYesNo(v bool) string {
	if v {
		return valYes
	}
	return valNo
}

func mapOrKeep(m map[string]string, k string) string {
	if v, ok := m[k]; ok {
		return v
	}
	return k
}
