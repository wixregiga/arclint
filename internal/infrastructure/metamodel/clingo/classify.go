package clingo

import (
	"fmt"
	"maps"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// Classifier implements application.ConceptClassifier backed natively by libclingo 5.8.3.
type Classifier struct {
	initOnce, metaOnce sync.Once
	initErr, metaErr   error
	lib                *clingoLib
	progs              embeddedPrograms
	meta               *metamodel
}

type streamSession struct {
	c           *Classifier
	eval, probe *ctrlPool
}

// NewClassifier creates a lazy native libclingo Classifier.
func NewClassifier() *Classifier { return &Classifier{} }

func (s *streamSession) Classify(b application.ClassificationBatch) (application.ClassificationReport, error) {
	return s.c.classify(b, s.eval, s.probe)
}

func (s *streamSession) Close() error {
	_ = s.eval.Close()
	_ = s.probe.Close()
	return nil
}

func (c *Classifier) loadMeta() (*metamodel, error) {
	c.initOnce.Do(func() {
		if c.progs, c.initErr = loadEmbeddedPrograms(); c.initErr == nil {
			c.lib, c.initErr = loadNativeLib()
		}
	})
	if c.initErr != nil {
		return nil, c.initErr
	}
	c.metaOnce.Do(func() {
		if atoms, err := c.lib.solve(c.progs.projection); err != nil {
			c.metaErr = fmt.Errorf("load metamodel projection: %w", err)
		} else {
			c.meta = parseMetamodel(atoms)
		}
	})
	return c.meta, c.metaErr
}

// Schema returns the black-box classification schema derived directly from Clingo.
func (c *Classifier) Schema() (application.SchemaDocument, error) {
	return c.ConceptSchema(nil)
}

// ConceptSchema returns progressive schema details scoped to concepts and their canonical neighbors.
func (c *Classifier) ConceptSchema(concepts []string) (application.SchemaDocument, error) {
	meta, err := c.loadMeta()
	if err != nil {
		return application.SchemaDocument{}, err
	}
	return meta.conceptSchema(concepts)
}

// NewSession opens warm #external control pools for repeated streaming calls.
func (c *Classifier) NewSession() (application.ClassificationSession, error) {
	meta, err := c.loadMeta()
	if err != nil {
		return nil, err
	}
	eval, probe := c.poolFor(meta, true), c.poolFor(meta, false)
	if err := eval.warm(); err != nil {
		_ = eval.Close()
		return nil, err
	}
	if err := probe.warm(); err != nil {
		_ = eval.Close()
		_ = probe.Close()
		return nil, err
	}
	return &streamSession{c, eval, probe}, nil
}

// Classify evaluates one batch natively without report-level signature deduplication.
func (c *Classifier) Classify(batch application.ClassificationBatch) (application.ClassificationReport, error) {
	return c.classify(batch, nil, nil)
}

func workerBudget() int { return min(max(1, runtime.GOMAXPROCS(0)), 8) }

func (c *Classifier) poolFor(meta *metamodel, eval bool) *ctrlPool {
	terms := make([]string, 0, len(meta.questions)*2+len(meta.conceptKeys))
	for p := range meta.questions {
		terms = append(terms, fmt.Sprintf("ext_fact(%s,%s,yes)", warmSlot, p), fmt.Sprintf("ext_fact(%s,%s,no)", warmSlot, p))
	}
	if eval {
		for _, k := range meta.conceptKeys {
			terms = append(terms, fmt.Sprintf("focus_concept(%s,%s)", warmSlot, k))
		}
		return newCtrlPool(c.lib, c.progs.model+c.progs.engine+c.progs.trace+warmPrelude, terms)
	}
	return newCtrlPool(c.lib, c.progs.model+c.progs.probeEngine+warmPrelude, terms, [2]string{cfgEnumMode, modeCautious})
}

func (c *Classifier) classify(batch application.ClassificationBatch, evalPool, probePool *ctrlPool) (application.ClassificationReport, error) {
	meta, err := c.loadMeta()
	if err != nil {
		return application.ClassificationReport{}, err
	}
	audience, err := vocab.ParseAudience(batch.Audience)
	if err != nil {
		return application.ClassificationReport{}, fmt.Errorf("classify: %w", err)
	}
	toASP, fromASP, err := mapAndValidateBatch(batch, meta)
	if err != nil {
		return application.ClassificationReport{}, err
	}
	states := make(map[string]*candState, len(batch.Items))
	for _, it := range batch.Items {
		states[it.ID] = newCandState()
	}
	strictTrace, cueTrace, err := c.evalComponents(batch, meta, evalPool, toASP, fromASP, states)
	if err != nil {
		return application.ClassificationReport{}, err
	}
	statuses, witnesses, candAbduct, err := c.runAbduction(batch.Items, states, meta, toASP, fromASP)
	if err != nil {
		return application.ClassificationReport{}, err
	}
	var alts map[[3]string][][]application.PredVal
	if !batch.Compact {
		if alts, err = c.runMinimalAlternatives(batch.Items, statuses, candAbduct, toASP, meta); err != nil {
			return application.ClassificationReport{}, err
		}
	}
	warnings := collectLinkDiagnostics(batch.Items, batch.Links, states)
	reports := make([]application.ItemReport, len(batch.Items))
	for i, it := range batch.Items {
		reports[i] = buildItemReport(it, states[it.ID], meta, statuses, witnesses, alts, strictTrace, cueTrace, warnings[it.ID], batch.ShowAll, batch.Compact)
	}
	if batch.Rank {
		if probePool == nil {
			probePool = c.poolFor(meta, false)
			defer func() { _ = probePool.Close() }()
		}
		if err := c.rankQuestions(batch.Items, states, statuses, reports, meta, probePool, batch.Compact, audience); err != nil {
			return application.ClassificationReport{}, err
		}
	}
	return application.ClassificationReport{Items: reports}, nil
}

func (c *Classifier) evalComponents(batch application.ClassificationBatch, meta *metamodel, evalPool *ctrlPool, toASP, fromASP map[string]string, states map[string]*candState) (map[[2]string][]application.TraceEdge, map[[2]string][]application.TraceEdge, error) {
	comps := splitComponents(batch)
	if evalPool == nil && len(comps) > 1 {
		evalPool = c.poolFor(meta, true)
		defer func() { _ = evalPool.Close() }()
	}
	traces := make([][2]map[[2]string][]application.TraceEdge, len(comps))
	err := runPool(len(comps), workerBudget(), func(i int) error {
		cp := comps[i]
		if evalPool != nil && len(cp.Items) == 1 && len(cp.Links) == 0 && len(cp.Items[0].Cues) == 0 {
			it := cp.Items[0]
			ca, ba, err := evalPool.evalCandidate(it.Facts, orAll(it.Check, meta.conceptKeys))
			if err != nil {
				return err
			}
			slot := map[string]string{warmSlot: it.ID}
			if err := ingestAtoms(ca, ba, ca, states, slot, nil); err != nil {
				return err
			}
			tr := parseTraceGraph(ca, slot, nil, it.Facts)
			traces[i] = [2]map[[2]string][]application.TraceEdge{tr, tr}
			return nil
		}
		cueDisp, baseProg, hasFacts, hasCues := compileComponent(cp, toASP, meta)
		prog := c.progs.model + c.progs.engine
		if hasFacts || hasCues {
			traceProg := c.progs.trace
			if depth := len(cp.Items)*4 + 16; depth > 16 {
				traceProg = strings.Replace(traceProg, "#const max_trace_depth = 16.", fmt.Sprintf("#const max_trace_depth = %d.", depth), 1)
			}
			prog += traceProg
		}
		ca, ba, err := c.lib.solveCautiousBrave(prog + baseProg)
		if err != nil {
			return err
		}
		cu := ca
		if hasCues {
			if cu, err = c.lib.solve(prog+baseProg+"use_cues.\n", [2]string{cfgModels, "0"}, [2]string{cfgEnumMode, modeCautious}); err != nil {
				return err
			}
		}
		if err := ingestAtoms(ca, ba, cu, states, fromASP, cueDisp); err != nil {
			return err
		}
		st := parseTraceGraph(ca, fromASP, cueDisp, nil)
		ct := st
		if hasCues {
			ct = parseTraceGraph(cu, fromASP, cueDisp, nil)
		}
		traces[i] = [2]map[[2]string][]application.TraceEdge{st, ct}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	strictTrace, cueTrace := map[[2]string][]application.TraceEdge{}, map[[2]string][]application.TraceEdge{}
	for _, t := range traces {
		maps.Copy(strictTrace, t[0])
		maps.Copy(cueTrace, t[1])
	}
	return strictTrace, cueTrace, nil
}

func splitComponents(batch application.ClassificationBatch) []application.ClassificationBatch {
	if len(batch.Items) <= 1 {
		return []application.ClassificationBatch{batch}
	}
	if len(batch.Links) == 0 {
		out := make([]application.ClassificationBatch, len(batch.Items))
		for i, it := range batch.Items {
			out[i] = application.ClassificationBatch{Items: []application.CandidateInput{it}}
		}
		return out
	}
	n := len(batch.Items)
	parent, idxOf := make([]int, n), make(map[string]int, n)
	for i, it := range batch.Items {
		parent[i], idxOf[it.ID] = i, i
	}
	var find func(int) int
	find = func(x int) int {
		if parent[x] != x {
			parent[x] = find(parent[x])
		}
		return parent[x]
	}
	for _, l := range batch.Links {
		parent[find(idxOf[l.From])] = find(idxOf[l.To])
	}
	ci, cl := map[int][]application.CandidateInput{}, map[int][]application.CandidateLink{}
	for i, it := range batch.Items {
		ci[find(i)] = append(ci[find(i)], it)
	}
	for _, l := range batch.Links {
		cl[find(idxOf[l.From])] = append(cl[find(idxOf[l.From])], l)
	}
	out := make([]application.ClassificationBatch, 0, len(ci))
	for _, r := range slices.Sorted(maps.Keys(ci)) {
		out = append(out, application.ClassificationBatch{Items: ci[r], Links: cl[r]})
	}
	return out
}

func (c *Classifier) runAbduction(items []application.CandidateInput, states map[string]*candState, meta *metamodel, toASP, fromASP map[string]string) (map[[2]string]vocab.VerdictStatus, map[[2]string][2][]application.PredVal, map[string]string, error) {
	var b strings.Builder
	b.WriteString("#show verdict/3.\n")
	candAbduct := make(map[string]string, len(items))
	for _, it := range items {
		cid, p := toASP[it.ID], states[it.ID]
		var cb strings.Builder
		for _, k := range slices.Sorted(maps.Keys(p.pinned)) {
			fmt.Fprintf(&cb, "pinned_hard(%s,%s,%s).\n", cid, k, p.pinned[k])
		}
		for _, k := range slices.Sorted(maps.Keys(p.conf)) {
			fmt.Fprintf(&cb, "conflict(%s,%s).\n", cid, k)
		}
		candAbduct[it.ID] = cb.String()
		b.WriteString(cb.String())
		for _, k := range orAll(it.Check, meta.conceptKeys) {
			fmt.Fprintf(&b, "focus_concept(%s,%s).\n", cid, k)
		}
		for _, k := range meta.conceptKeys {
			fmt.Fprintf(&b, "reviewing(%s,%s).\n", cid, k)
		}
		for _, k := range slices.Sorted(maps.Keys(p.cconf)) {
			fmt.Fprintf(&b, "concept_conflict(%s,%s).\n", cid, k)
		}
		for _, k := range slices.Sorted(maps.Keys(p.deferred)) {
			fmt.Fprintf(&b, "deferred(%s,%s,%s).\n", cid, k, aspQuote(p.deferred[k]))
		}
		for _, m := range []struct {
			set  map[string]bool
			pred string
		}{{p.sup, "certain"}, {p.con, "impossible"}, {p.brave, "possible"}, {p.cued, "with_cues"}} {
			for _, k := range slices.Sorted(maps.Keys(m.set)) {
				fmt.Fprintf(&b, "%s(%s,%s).\n", m.pred, cid, k)
			}
		}
	}
	atoms, err := c.lib.solve(c.progs.model+c.progs.abduction+b.String(), [2]string{"solver.opt_strategy", "usc"})
	if err != nil {
		return nil, nil, nil, err
	}
	sort.Strings(atoms)
	statuses, witnesses := map[[2]string]vocab.VerdictStatus{}, map[[2]string][2][]application.PredVal{}
	for _, atom := range atoms {
		if pred, args := parseAtom(atom); len(args) >= 3 && fromASP[args[0]] != "" {
			key := [2]string{fromASP[args[0]], args[1]}
			if pred == "verdict" {
				statuses[key] = vocab.VerdictStatus(args[2])
			} else if pred == "witness" && len(args) == 5 {
				pair, idx := witnesses[key], 1
				if args[2] == dirProve {
					idx = 0
				}
				pair[idx] = append(pair[idx], application.PredVal{Predicate: args[3], Value: args[4]})
				witnesses[key] = pair
			}
		}
	}
	return statuses, witnesses, candAbduct, nil
}

func (c *Classifier) runMinimalAlternatives(items []application.CandidateInput, statuses map[[2]string]vocab.VerdictStatus, candAbduct, toASP map[string]string, meta *metamodel) (map[[3]string][][]application.PredVal, error) {
	type job struct{ id, aspID, prog, concept, dir string }
	var jobs []job
	for _, it := range items {
		for _, k := range it.Check {
			if st := statuses[[2]string{it.ID, k}]; st == vocab.VerdictOpen || st == vocab.VerdictPlausible || st == vocab.VerdictDeferred {
				jobs = append(jobs, job{it.ID, toASP[it.ID], candAbduct[it.ID], k, dirProve}, job{it.ID, toASP[it.ID], candAbduct[it.ID], k, dirRefute})
			}
		}
	}
	res := make([][][]application.PredVal, len(jobs))
	if err := runPool(len(jobs), workerBudget(), func(i int) error {
		j := jobs[i]
		models, err := c.lib.solveOptN(c.progs.model+c.progs.abduction+j.prog+"custom_request.\nenumerate_all.\n"+fmt.Sprintf("request(%s,%s,%s).\n", j.aspID, j.concept, j.dir), 16)
		if err == nil {
			res[i] = extractWitnessSets(models, j.aspID, j.concept, j.dir, meta)
		}
		return err
	}); err != nil {
		return nil, err
	}
	out := make(map[[3]string][][]application.PredVal, len(jobs))
	for i, j := range jobs {
		out[[3]string{j.id, j.concept, j.dir}] = res[i]
	}
	return out, nil
}
