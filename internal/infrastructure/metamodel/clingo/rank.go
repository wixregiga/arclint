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
	concepts       map[string]bool
	conceptKeys    []string
	conceptSummary map[string]string
	criteria       map[string][]struct{ pred, role, expected string }
	questions      map[string]application.SchemaPredicate
	weight         map[string]int
	turnOrder      map[string]int
	linkKinds      map[string]bool
	transfers      []struct{ kind, dir, targetPred, ruleID string }
	inputs         map[[2]string][]string
	specializes    map[string][]string
	specializedBy  map[string][]string
	incompatible   map[string][]string
	canRealize     map[string][]string
	realizedBy     map[string][]string
	canContain     map[string][]string
	canCause       map[string][]string
}

func parseMetamodel(atoms []string) *metamodel {
	m := &metamodel{
		concepts:       map[string]bool{},
		conceptSummary: map[string]string{},
		criteria:       map[string][]struct{ pred, role, expected string }{},
		questions:      map[string]application.SchemaPredicate{},
		weight:         map[string]int{},
		turnOrder:      map[string]int{},
		linkKinds:      map[string]bool{linkHomonymSplits: true},
		inputs:         map[[2]string][]string{},
		specializes:    map[string][]string{},
		specializedBy:  map[string][]string{},
		incompatible:   map[string][]string{},
		canRealize:     map[string][]string{},
		realizedBy:     map[string][]string{},
		canContain:     map[string][]string{},
		canCause:       map[string][]string{},
	}
	spaces, sorted := map[string]string{}, slices.Clone(atoms)
	sort.Strings(sorted)
	for _, atom := range sorted {
		pred, args := parseAtom(atom)
		switch pred {
		case "concept":
			m.concepts[args[0]] = true
			if len(args) >= 5 {
				m.conceptSummary[args[0]] = args[4]
			}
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
		case "specializes":
			if len(args) >= 2 {
				m.specializes[args[0]] = appendUnique(m.specializes[args[0]], args[1])
				m.specializedBy[args[1]] = appendUnique(m.specializedBy[args[1]], args[0])
			}
		case "incompatible":
			if len(args) >= 2 {
				m.incompatible[args[0]] = appendUnique(m.incompatible[args[0]], args[1])
				m.incompatible[args[1]] = appendUnique(m.incompatible[args[1]], args[0])
			}
		case "can_realize":
			if len(args) >= 2 {
				m.canRealize[args[0]] = appendUnique(m.canRealize[args[0]], args[1])
				m.realizedBy[args[1]] = appendUnique(m.realizedBy[args[1]], args[0])
			}
		case "can_contain":
			if len(args) >= 2 {
				m.canContain[args[0]] = appendUnique(m.canContain[args[0]], args[1])
			}
		case "can_cause":
			if len(args) >= 2 {
				m.canCause[args[0]] = appendUnique(m.canCause[args[0]], args[1])
			}
		}
	}
	for k, q := range m.questions {
		q.Space = spaces[k]
		m.questions[k] = q
	}
	m.conceptKeys = slices.Sorted(maps.Keys(m.concepts))
	sortStringSlices(m.specializes, m.specializedBy, m.incompatible, m.canRealize, m.realizedBy, m.canContain, m.canCause)
	return m
}

func appendUnique(xs []string, v string) []string {
	if slices.Contains(xs, v) {
		return xs
	}
	return append(xs, v)
}

func sortStringSlices(ms ...map[string][]string) {
	for _, m := range ms {
		for k, xs := range m {
			sort.Strings(xs)
			m[k] = xs
		}
	}
}

func (m *metamodel) conceptSchema(requested []string) (application.SchemaDocument, error) {
	norm := make([]string, 0, len(requested))
	for _, raw := range requested {
		k := strings.ToLower(strings.TrimSpace(raw))
		if k == "" {
			continue
		}
		if k == "relation" {
			k = "context_relation"
		}
		if !m.concepts[k] {
			return application.SchemaDocument{}, fmt.Errorf("unknown concept %q", raw)
		}
		norm = appendUnique(norm, k)
	}
	scoped := len(norm) > 0
	scopeSet := map[string]bool{}
	if !scoped {
		for _, k := range m.conceptKeys {
			scopeSet[k] = true
		}
	} else {
		for _, k := range norm {
			scopeSet[k] = true
			for _, nb := range m.incompatible[k] {
				scopeSet[nb] = true
			}
			for _, nb := range m.canRealize[k] {
				scopeSet[nb] = true
			}
			for _, nb := range m.realizedBy[k] {
				scopeSet[nb] = true
			}
			if k == "context_relation" {
				for _, child := range m.specializedBy[k] {
					scopeSet[child] = true
				}
			}
		}
	}
	keys := slices.Sorted(maps.Keys(scopeSet))
	details := make([]application.ConceptSpec, 0, len(keys))
	predSet := map[string]bool{}
	for _, k := range keys {
		spec := application.ConceptSpec{
			Key:          k,
			Summary:      m.conceptSummary[k],
			ArclintKind:  application.ArclintKind(k),
			Specializes:  slices.Clone(m.specializes[k]),
			Incompatible: slices.Clone(m.incompatible[k]),
			CanRealize:   slices.Clone(m.canRealize[k]),
			CanContain:   slices.Clone(m.canContain[k]),
			CanCause:     slices.Clone(m.canCause[k]),
		}
		for _, cr := range m.criteria[k] {
			predSet[cr.pred] = true
			entry := cr.pred + "=" + cr.expected
			switch cr.role {
			case "discuss":
				spec.Discuss = appendUnique(spec.Discuss, entry)
			case criterionRoleAny:
				spec.AnyOf = appendUnique(spec.AnyOf, entry)
			default:
				spec.Tests = appendUnique(spec.Tests, entry)
			}
		}
		sort.Strings(spec.Tests)
		sort.Strings(spec.AnyOf)
		sort.Strings(spec.Discuss)
		details = append(details, spec)
	}
	var predKeys []string
	if scoped {
		predKeys = slices.Sorted(maps.Keys(predSet))
	} else {
		predKeys = slices.Sorted(maps.Keys(m.questions))
	}
	preds := make([]application.SchemaPredicate, 0, len(predKeys))
	for _, pk := range predKeys {
		if q, ok := m.questions[pk]; ok {
			preds = append(preds, q)
		}
	}
	doc := application.SchemaDocument{
		Concepts:       keys,
		ConceptsDetail: details,
		Predicates:     preds,
	}
	if !scoped {
		doc.LinkKinds = m.linkKindDocs()
		doc.LinkTargets = m.linkTargetPredicates()
	}
	return doc, nil
}

const (
	participantDomainExpert = "domain_expert"
	participantTeam         = "team"
	participantDeveloper    = "developer"
	criterionRoleAny        = "any"
)

func validateAudience(audience string) (string, error) {
	a := strings.ToLower(strings.TrimSpace(audience))
	switch a {
	case "", "all", "owner", participantTeam, participantDeveloper:
		return a, nil
	default:
		return "", fmt.Errorf("unknown audience %q (allowed: all, owner, team, developer)", audience)
	}
}

func audienceAllows(audience, participant string) bool {
	switch audience {
	case "", "all":
		return true
	case "owner":
		return participant == participantDomainExpert
	case participantTeam:
		return participant == participantDomainExpert || participant == participantTeam
	case participantDeveloper:
		return participant == participantDeveloper
	default:
		return false
	}
}

func (m *metamodel) linkTargetPredicates() map[string][]string {
	out := map[string][]string{}
	for _, tr := range m.transfers {
		if !slices.Contains(out[tr.kind], tr.targetPred) {
			out[tr.kind] = append(out[tr.kind], tr.targetPred)
		}
	}
	return out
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

func (c *Classifier) rankQuestions(items []application.CandidateInput, states map[string]*candState, statuses map[[2]string]vocab.VerdictStatus, reports []application.ItemReport, meta *metamodel, prober *ctrlPool, compact bool, audience string) error {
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
				if !audienceAllows(audience, fq.Participant) {
					continue
				}
				if archDef && fq.Participant == participantDomainExpert {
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
