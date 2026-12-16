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
	concepts    map[string]application.SchemaConcept
	conceptKeys []string
	criteria    map[string][]struct{ pred, role, expected string }
	questions   map[string]application.SchemaPredicate
	weight      map[string]int
	turnOrder   map[string]int
	linkKinds   map[string]bool
}

func parseMetamodel(atoms []string) *metamodel {
	m := &metamodel{
		concepts: map[string]application.SchemaConcept{}, criteria: map[string][]struct{ pred, role, expected string }{},
		questions: map[string]application.SchemaPredicate{}, weight: map[string]int{},
		turnOrder: map[string]int{}, linkKinds: map[string]bool{linkHomonymSplits: true},
	}
	spaces, sorted := map[string]string{}, slices.Clone(atoms)
	sort.Strings(sorted)
	for _, atom := range sorted {
		pred, args := parseAtom(atom)
		switch pred {
		case "concept":
			m.concepts[args[0]] = application.SchemaConcept{Key: args[0], Title: args[1], ArclintKind: application.ArclintKind(args[0])}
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
		}
	}
	for k, q := range m.questions {
		q.Space = spaces[k]
		m.questions[k] = q
	}
	m.conceptKeys = slices.Sorted(maps.Keys(m.concepts))
	return m
}

func schemaLinkKinds() []application.SchemaLinkKind {
	return []application.SchemaLinkKind{
		{Kind: "governs_boundary", Description: "Source invariant (expert_rule=yes, observable=yes; same context) proves invariant_boundary=yes on Target aggregate boundary (not for single-field checks)."},
		{Kind: "exclusivity_for", Description: "Source rule (immediate_exclusivity_required=yes; same context) proves immediate_exclusivity_required=yes on Target aggregate boundary."},
		{Kind: linkRootCandidate, Description: "Source entity -> Target aggregate (same context). Forward: root_entity=yes -> one_root=yes. Reverse: one_root=no -> root_entity=no; one_root=yes -> root_entity=yes only if Target aggregate is Supported, conflict-free, and Source is its sole linked root candidate."},
		{Kind: linkHomonymSplits, Description: "Bypasses context scoping. Link >=2 distinct context candidates (setting=yes or model_boundary=yes) to a ubiquitous_language candidate with shared_vocabulary=no to emit context splits."},
	}
}

type probeOut struct{ sup, con, def, conf map[string]bool }

func (c *Classifier) rankQuestions(items []application.CandidateInput, states map[string]*candState, reports []application.ItemReport, meta *metamodel, warm *warmSession) error {
	type plan struct {
		idx       int
		surviving []string
		preds     []string
		baseFacts []application.Evidence
		baseSig   string
	}
	type pk struct{ sig, pred, val string }
	probeMap, blocks := map[pk]string{}, []string(nil)
	var plans []plan
	for idx, it := range items {
		var surviving []string
		for _, k := range orAll(it.Check, meta.conceptKeys) {
			if st := reports[idx].AllVerdicts[k].Status; st == vocab.VerdictOpen || st == vocab.VerdictPlausible || st == vocab.VerdictDeferred {
				surviving = append(surviving, k)
			}
		}
		if len(surviving) == 0 {
			continue
		}
		p, need := states[it.ID], map[string]bool{}
		for _, k := range surviving {
			for _, cr := range meta.criteria[k] {
				if (cr.role == "test" || cr.role == "any") && !p.sets["ev_hard"][cr.pred] {
					need[cr.pred] = true
				}
			}
		}
		if len(need) == 0 {
			continue
		}
		preds, base, seen := slices.Sorted(maps.Keys(need)), slices.Clone(it.Facts), map[string]bool{}
		for _, f := range base {
			seen[f.Predicate] = true
		}
		for _, df := range p.derived {
			if !seen[df.Predicate] {
				base = append(base, application.Evidence{Predicate: df.Predicate, Value: df.Value == valYes, Source: "derived:" + df.RuleID})
				seen[df.Predicate] = true
			}
		}
		var sigB strings.Builder
		for _, f := range base {
			fmt.Fprintf(&sigB, "%s=%v;", f.Predicate, f.Value)
		}
		baseSig := sigB.String()
		plans = append(plans, plan{idx, surviving, preds, base, baseSig})
		if warm != nil || c.lib != nil {
			continue
		}
		for _, pred := range preds {
			for _, val := range []string{valYes, valNo} {
				key := pk{baseSig, pred, val}
				if probeMap[key] != "" {
					continue
				}
				pcid := fmt.Sprintf("probe_%d", len(probeMap))
				probeMap[key] = pcid
				var b strings.Builder
				fmt.Fprintf(&b, "candidate(%s).\n", pcid)
				for _, f := range base {
					fmt.Fprintf(&b, "direct_fact(%s,%s,%s,%s).\n", pcid, f.Predicate, boolYesNo(f.Value), aspQuote(f.Source))
				}
				fmt.Fprintf(&b, "direct_fact(%s,%s,%s,\"probe\").\n", pcid, pred, val)
				blocks = append(blocks, b.String())
			}
		}
	}
	if len(plans) == 0 {
		return nil
	}
	outcomes := map[string]*probeOut{}
	ingest := func(pid string, atoms []string, rewrite bool) {
		for _, atom := range atoms {
			pred, args := parseAtom(atom)
			if len(args) < 2 {
				continue
			}
			k := args[0]
			if rewrite {
				k = pid
			}
			o := outcomes[k]
			if o == nil {
				o = &probeOut{map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]bool{}}
				outcomes[k] = o
			}
			switch pred {
			case atomSupported:
				o.sup[args[1]] = true
			case atomContradicted:
				o.con[args[1]] = true
			case atomDeferred:
				o.def[args[1]] = true
			case "conflict":
				o.conf[args[1]] = true
			}
		}
	}
	runProbes := func(prober *warmSession) error {
		warmIdx := 0
		for _, pl := range plans {
			var missing []string
			for _, pred := range pl.preds {
				if probeMap[pk{pl.baseSig, pred, valYes}] == "" {
					missing = append(missing, pred)
				}
			}
			if len(missing) == 0 {
				continue
			}
			res, err := prober.probeWhatIf(pl.baseFacts, missing)
			if err != nil {
				return err
			}
			for _, pred := range missing {
				for _, v := range []string{valYes, valNo} {
					pid := fmt.Sprintf("warm_%d", warmIdx)
					warmIdx++
					probeMap[pk{pl.baseSig, pred, v}] = pid
					ingest(pid, res[pred+"="+v], true)
				}
			}
		}
		return nil
	}
	switch {
	case warm != nil:
		if err := runProbes(warm); err != nil {
			return err
		}
	case c.lib != nil:
		prober, err := openProbeSession(c.lib, c.progs, meta)
		if err != nil {
			return err
		}
		defer func() { _ = prober.Close() }()
		if err := runProbes(prober); err != nil {
			return err
		}
	default:
		var chunks []string
		for i := 0; i < len(blocks); i += 8 {
			chunks = append(chunks, strings.Join(blocks[i:min(i+8, len(blocks))], ""))
		}
		chunkAtoms := make([][]string, len(chunks))
		if err := runPool(len(chunks), 8, func(i int) error {
			var err error
			chunkAtoms[i], err = c.backend.solve(c.progs.runtimeModel+c.progs.engine+chunks[i], [2]string{cfgModels, "0"}, [2]string{cfgEnumMode, modeCautious})
			return err
		}); err != nil {
			return err
		}
		for _, atoms := range chunkAtoms {
			ingest("", atoms, false)
		}
	}
	wMin, wExp, wSpl, wProg := float64(meta.weight["minimax"])/4, float64(meta.weight["expected"])/4, float64(meta.weight["split"])/4, float64(meta.weight["progress"])/4
	for _, pl := range plans {
		p, survSet, allDef, archDef := states[items[pl.idx].ID], map[string]bool{}, true, true
		for _, k := range pl.surviving {
			survSet[k] = true
			if reports[pl.idx].AllVerdicts[k].Status != vocab.VerdictDeferred {
				allDef = false
			}
			if k != "aggregate" && k != "aggregate_root" {
				archDef = false
			}
		}
		archDef = allDef && archDef
		type scored struct {
			q                            application.RankedQuestion
			settlesAny, tier, minimaxRem int
		}
		var ranked []scored
		for _, pred := range pl.preds {
			yo, no := outcomes[probeMap[pk{pl.baseSig, pred, valYes}]], outcomes[probeMap[pk{pl.baseSig, pred, valNo}]]
			if yo == nil {
				yo = &probeOut{}
			}
			if no == nil {
				no = &probeOut{}
			}
			if hasNewKeys(yo.conf, p.sets["conflict"]) || hasNewKeys(no.conf, p.sets["conflict"]) {
				continue
			}
			fq := meta.questions[pred]
			if archDef && fq.Participant == "domain_expert" {
				continue
			}
			ySup, yCon, yDef := intersect(yo.sup, survSet), intersect(yo.con, survSet), intersect(yo.def, survSet)
			nSup, nCon, nDef := intersect(no.sup, survSet), intersect(no.con, survSet), intersect(no.def, survSet)
			ySet, nSet := unionLen(ySup, yCon), unionLen(nSup, nCon)
			if !allDef {
				ySet, nSet = unionLen(ySup, yCon, yDef), unionLen(nSup, nCon, nDef)
			}
			mRem, split := max(len(survSet)-ySet, len(survSet)-nSet), 0.0
			if len(yCon) > 0 && len(nCon) > 0 && !maps.Equal(yCon, nCon) {
				split = wSpl
			}
			raw := wMin*float64(len(survSet)-mRem) + wExp*float64(ySet+nSet)/2 + split + wProg
			settlesAny, tier := 1, meta.turnOrder[fq.Participant]
			if ySet > 0 || nSet > 0 {
				settlesAny = 0
			}
			if archDef {
				tier = 0
			}
			ranked = append(ranked, scored{
				settlesAny: settlesAny, tier: tier, minimaxRem: mRem,
				q: application.RankedQuestion{
					Key: pred, Participant: fq.Participant, Space: fq.Space, Cost: fq.Cost,
					Score: math.Round(raw*(10.0/float64(fq.Cost))*1000) / 1000, Prompt: fq.Prompt,
					IfYes: branchMap(ySup, yCon, yDef), IfNo: branchMap(nSup, nCon, nDef),
				},
			})
		}
		slices.SortFunc(ranked, func(a, b scored) int {
			return cmp.Or(cmp.Compare(a.settlesAny, b.settlesAny), cmp.Compare(a.tier, b.tier), cmp.Compare(b.q.Score, a.q.Score), cmp.Compare(a.minimaxRem, b.minimaxRem), cmp.Compare(a.q.Cost, b.q.Cost), cmp.Compare(a.q.Key, b.q.Key))
		})
		out := make([]application.RankedQuestion, min(5, len(ranked)))
		for i := range out {
			out[i] = ranked[i].q
		}
		reports[pl.idx].NextQuestions = out
	}
	return nil
}

func branchMap(sup, con, def map[string]bool) map[string][]string {
	keys := func(m map[string]bool) []string {
		if len(m) == 0 {
			return []string{}
		}
		return slices.Sorted(maps.Keys(m))
	}
	return map[string][]string{"supported": keys(sup), "contradicted": keys(con), "deferred": keys(def)}
}

func extractWitnessSets(models [][]string, aspID, concept, dir string, meta *metamodel) [][]application.PredVal {
	seen, sets := map[string]bool{}, [][]application.PredVal(nil)
	for _, atoms := range models {
		var items []application.PredVal
		for _, atom := range atoms {
			if pred, args := parseAtom(atom); pred == "witness" && len(args) == 5 && args[0] == aspID && args[1] == concept && args[2] == dir {
				items = append(items, application.PredVal{Predicate: args[3], Value: args[4]})
			}
		}
		sortAssignments(items, meta)
		var sig strings.Builder
		for _, x := range items {
			sig.WriteString(x.Predicate + "=" + x.Value + ";")
		}
		if !seen[sig.String()] {
			seen[sig.String()] = true
			sets = append(sets, items)
		}
	}
	slices.SortFunc(sets, func(a, b []application.PredVal) int {
		if d := cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(totalCost(a, meta), totalCost(b, meta))); d != 0 {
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

func sortAssignments(items []application.PredVal, meta *metamodel) {
	slices.SortFunc(items, func(a, b application.PredVal) int {
		return cmp.Or(cmp.Compare(predCost(a.Predicate, meta), predCost(b.Predicate, meta)), cmp.Compare(a.Predicate, b.Predicate), cmp.Compare(a.Value, b.Value))
	})
}

func predCost(p string, meta *metamodel) int {
	if q, ok := meta.questions[p]; ok {
		return q.Cost
	}
	return 999
}

func totalCost(xs []application.PredVal, meta *metamodel) int {
	s := 0
	for _, x := range xs {
		s += predCost(x.Predicate, meta)
	}
	return s
}

func runPool(n, limit int, fn func(int) error) error {
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	sem := make(chan struct{}, min(limit, n))
	for i := range n {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if err := fn(idx); err != nil {
				mu.Lock()
				if firstErr == nil {
					firstErr = err
				}
				mu.Unlock()
			}
		}(i)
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

func addSet(m map[string]map[string]bool, k, v string) {
	if m[k] == nil {
		m[k] = map[string]bool{}
	}
	m[k][v] = true
}

func hasNewKeys(cur, base map[string]bool) bool {
	for k := range cur {
		if !base[k] {
			return true
		}
	}
	return false
}

func intersect(a, b map[string]bool) map[string]bool {
	out := map[string]bool{}
	for k := range a {
		if b[k] {
			out[k] = true
		}
	}
	return out
}

func unionLen(sets ...map[string]bool) int {
	u := map[string]bool{}
	for _, s := range sets {
		maps.Copy(u, s)
	}
	return len(u)
}
