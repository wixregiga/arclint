package clingo

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// Classifier implements application.ConceptClassifier backed by real Clingo.
type Classifier struct {
	forceProc          bool
	initOnce, metaOnce sync.Once
	initErr, metaErr   error
	backend            solverBackend
	lib                *clingoLib
	progs              embeddedPrograms
	meta               *metamodel
}

// NewClassifier creates a lazy Classifier preferring native libclingo.so.4 with subprocess fallback.
func NewClassifier() *Classifier { return &Classifier{} }

func (c *Classifier) ensureInit() error {
	c.initOnce.Do(func() {
		progs, err := loadEmbeddedPrograms()
		if err != nil {
			c.initErr = err
			return
		}
		c.progs = progs
		if !c.forceProc {
			if lib, err := loadNativeLib(); err == nil {
				c.backend, c.lib = nativeBackend{lib: lib}, lib
				return
			}
		}
		proc, err := newProcessBackend()
		if err != nil {
			c.initErr = fmt.Errorf("clingo classifier: native libclingo unavailable and %w", err)
			return
		}
		c.backend = proc
	})
	return c.initErr
}

func (c *Classifier) loadMeta() (*metamodel, error) {
	if err := c.ensureInit(); err != nil {
		return nil, err
	}
	c.metaOnce.Do(func() {
		atoms, err := c.backend.solve(c.progs.projection)
		if err != nil {
			c.metaErr = fmt.Errorf("load metamodel projection: %w", err)
			return
		}
		c.meta = parseMetamodel(atoms)
	})
	return c.meta, c.metaErr
}

// Schema returns the compact black-box classification schema document.
func (c *Classifier) Schema() (application.SchemaDocument, error) {
	meta, err := c.loadMeta()
	if err != nil {
		return application.SchemaDocument{}, err
	}
	concepts := make([]application.SchemaConcept, len(meta.conceptKeys))
	for i, k := range meta.conceptKeys {
		concepts[i] = meta.concepts[k]
	}
	preds := make([]application.SchemaPredicate, 0, len(meta.questions))
	for _, k := range slices.Sorted(maps.Keys(meta.questions)) {
		preds = append(preds, meta.questions[k])
	}
	return application.SchemaDocument{Concepts: concepts, LinkKinds: schemaLinkKinds(), Predicates: preds}, nil
}

type streamSession struct {
	c    *Classifier
	warm *warmSession
}

func (s *streamSession) Classify(batch application.ClassificationBatch) (application.ClassificationReport, error) {
	if s.warm != nil && len(batch.Links) == 0 && len(batch.Items) > 0 && !slices.ContainsFunc(batch.Items, func(it application.CandidateInput) bool { return len(it.Cues) > 0 }) {
		return s.c.classify(batch, s.warm)
	}
	return s.c.classify(batch, nil)
}

func (s *streamSession) Close() error {
	if s.warm != nil {
		return s.warm.Close()
	}
	return nil
}

// NewSession opens a warm #external session for repeated streaming calls.
func (c *Classifier) NewSession() (application.ClassificationSession, error) {
	meta, err := c.loadMeta()
	if err != nil {
		return nil, err
	}
	var warm *warmSession
	if c.lib != nil {
		if warm, err = openWarmSession(c.lib, c.progs, meta); err != nil {
			return nil, err
		}
	}
	return &streamSession{c: c, warm: warm}, nil
}

// Classify evaluates one batch, splitting large batches into connected components.
func (c *Classifier) Classify(batch application.ClassificationBatch) (application.ClassificationReport, error) {
	return c.classify(batch, nil)
}

func (c *Classifier) classify(batch application.ClassificationBatch, warm *warmSession) (application.ClassificationReport, error) {
	meta, err := c.loadMeta()
	if err != nil {
		return application.ClassificationReport{}, err
	}
	if _, _, _, _, _, _, err := compileCase(batch, meta); err != nil {
		return application.ClassificationReport{}, err
	}
	if warm != nil || len(batch.Items) <= 4 {
		return c.classifyChunk(batch, meta, warm)
	}
	return c.classifyComponents(batch, meta)
}

func (c *Classifier) classifyComponents(batch application.ClassificationBatch, meta *metamodel) (application.ClassificationReport, error) {
	n := len(batch.Items)
	parent, idIdx := make([]int, n), make(map[string]int, n)
	for i, it := range batch.Items {
		parent[i], idIdx[it.ID] = i, i
	}
	var find func(int) int
	find = func(x int) int {
		if parent[x] != x {
			parent[x] = find(parent[x])
		}
		return parent[x]
	}
	for _, l := range batch.Links {
		if a, b := find(idIdx[l.From]), find(idIdx[l.To]); a != b {
			parent[a] = b
		}
	}
	compItems, compLinks := map[int][]int{}, map[int][]application.CandidateLink{}
	for i := range n {
		compItems[find(i)] = append(compItems[find(i)], i)
	}
	for _, l := range batch.Links {
		r := find(idIdx[l.From])
		compLinks[r] = append(compLinks[r], l)
	}
	var comps []application.ClassificationBatch
	dups, reps := map[string][]int{}, map[string]string{}
	for _, r := range slices.Sorted(maps.Keys(compItems)) {
		idxs := compItems[r]
		if len(idxs) == 1 && len(compLinks[r]) == 0 {
			sig := itemSig(batch.Items[idxs[0]])
			if reps[sig] != "" {
				dups[sig] = append(dups[sig], idxs[0])
				continue
			}
			reps[sig] = batch.Items[idxs[0]].ID
		}
		sub := application.ClassificationBatch{Links: compLinks[r], Rank: batch.Rank, ShowAll: batch.ShowAll, Items: make([]application.CandidateInput, len(idxs))}
		for j, i := range idxs {
			sub.Items[j] = batch.Items[i]
		}
		comps = append(comps, sub)
	}
	repsOut := make([]application.ClassificationReport, len(comps))
	if err := runPool(len(comps), 8, func(i int) error {
		var err error
		repsOut[i], err = c.classifyChunk(comps[i], meta, nil)
		return err
	}); err != nil {
		return application.ClassificationReport{}, err
	}
	byID := make(map[string]application.ItemReport, n)
	for _, rep := range repsOut {
		for _, it := range rep.Items {
			byID[it.ID] = it
		}
	}
	for sig, idxs := range dups {
		for _, i := range idxs {
			cp := byID[reps[sig]]
			cp.ID, cp.Context = batch.Items[i].ID, batch.Items[i].Context
			byID[cp.ID] = cp
		}
	}
	out := make([]application.ItemReport, n)
	for i, it := range batch.Items {
		out[i] = byID[it.ID]
	}
	return application.ClassificationReport{Items: out}, nil
}

func (c *Classifier) classifyChunk(batch application.ClassificationBatch, meta *metamodel, warm *warmSession) (application.ClassificationReport, error) {
	toASP, fromASP, cueDisp, baseProg, hasFacts, hasCues, err := compileCase(batch, meta)
	if err != nil {
		return application.ClassificationReport{}, err
	}
	states := make(map[string]*candState, len(batch.Items))
	for _, it := range batch.Items {
		states[it.ID] = &candState{}
	}
	strictTrace, cueTrace, err := c.evalPasses(batch.Items, baseProg, fromASP, cueDisp, hasFacts, hasCues, meta, warm, states)
	if err != nil {
		return application.ClassificationReport{}, err
	}
	statuses, witnesses, candAbduct, err := c.runAbduction(batch.Items, states, meta, toASP, fromASP)
	if err != nil {
		return application.ClassificationReport{}, err
	}
	alts, err := c.runMinimalAlternatives(batch.Items, statuses, candAbduct, meta)
	if err != nil {
		return application.ClassificationReport{}, err
	}
	warnings := collectLinkDiagnostics(batch.Items, batch.Links, states)
	reports := make([]application.ItemReport, len(batch.Items))
	for i, it := range batch.Items {
		reports[i] = buildItemReport(it, states[it.ID], meta, statuses, witnesses, alts, strictTrace, cueTrace, warnings[it.ID], batch.ShowAll)
	}
	if batch.Rank {
		if err := c.rankQuestions(batch.Items, states, reports, meta, warm); err != nil {
			return application.ClassificationReport{}, err
		}
	}
	return application.ClassificationReport{Items: reports}, nil
}

func (c *Classifier) evalPasses(items []application.CandidateInput, baseProg string, fromASP, cueDisp map[string]string, hasFacts, hasCues bool, meta *metamodel, warm *warmSession, states map[string]*candState) (map[[2]string][]application.TraceEdge, map[[2]string][]application.TraceEdge, error) {
	if warm != nil {
		strictTrace := map[[2]string][]application.TraceEdge{}
		for _, it := range items {
			ca, ba, err := warm.evalCandidate(it.Facts, orAll(it.Check, meta.conceptKeys))
			if err != nil {
				return nil, nil, err
			}
			slot := map[string]string{warmSlot: it.ID}
			if err := ingestAtoms(ca, ba, ca, states, slot, cueDisp); err != nil {
				return nil, nil, err
			}
			maps.Copy(strictTrace, parseTraceGraph(ca, slot, cueDisp, it.Facts))
		}
		return strictTrace, strictTrace, nil
	}
	traceProg := ""
	if hasFacts || hasCues {
		traceProg = c.progs.trace
	}
	var ca, ba, cu []string
	var errCB, errCu error
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		ca, ba, errCB = c.backend.solveCautiousBrave(c.progs.runtimeModel + c.progs.engine + traceProg + baseProg)
	}()
	if hasCues {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cu, errCu = c.backend.solve(c.progs.runtimeModel+c.progs.engine+traceProg+baseProg+"use_cues.\n", [2]string{cfgModels, "0"}, [2]string{cfgEnumMode, modeCautious})
		}()
	}
	wg.Wait()
	if errCB != nil {
		return nil, nil, errCB
	}
	if errCu != nil {
		return nil, nil, errCu
	}
	if !hasCues {
		cu = ca
	}
	if err := ingestAtoms(ca, ba, cu, states, fromASP, cueDisp); err != nil {
		return nil, nil, err
	}
	strictTrace := parseTraceGraph(ca, fromASP, cueDisp, nil)
	if !hasCues {
		return strictTrace, strictTrace, nil
	}
	return strictTrace, parseTraceGraph(cu, fromASP, cueDisp, nil), nil
}

func (c *Classifier) runAbduction(items []application.CandidateInput, states map[string]*candState, meta *metamodel, toASP, fromASP map[string]string) (map[[2]string]vocab.VerdictStatus, map[[2]string][2][]application.PredVal, map[string]string, error) {
	var b strings.Builder
	b.WriteString("#show verdict/3.\n")
	candAbduct := make(map[string]string, len(items))
	for _, it := range items {
		cid, p := toASP[it.ID], states[it.ID]
		var cb strings.Builder
		for _, k := range slices.Sorted(maps.Keys(p.kv[atomPinnedHard])) {
			fmt.Fprintf(&b, "pinned_hard(%s,%s,%s).\n", cid, k, p.kv[atomPinnedHard][k])
			fmt.Fprintf(&cb, "pinned_hard(c,%s,%s).\n", k, p.kv[atomPinnedHard][k])
		}
		for _, k := range slices.Sorted(maps.Keys(p.sets["conflict"])) {
			fmt.Fprintf(&b, "conflict(%s,%s).\n", cid, k)
			fmt.Fprintf(&cb, "conflict(c,%s).\n", k)
		}
		candAbduct[it.ID] = cb.String()
		for _, k := range orAll(it.Check, meta.conceptKeys) {
			fmt.Fprintf(&b, "focus_concept(%s,%s).\n", cid, k)
		}
		for _, k := range meta.conceptKeys {
			fmt.Fprintf(&b, "reviewing(%s,%s).\n", cid, k)
		}
		for _, k := range slices.Sorted(maps.Keys(p.kv[atomDeferred])) {
			fmt.Fprintf(&b, "deferred(%s,%s,%s).\n", cid, k, aspQuote(p.kv[atomDeferred][k]))
		}
		for _, m := range [][2]string{{atomConceptConflict, atomConceptConflict}, {atomSupported, "certain"}, {atomContradicted, "impossible"}, {modeBrave, "possible"}, {"cued", "with_cues"}} {
			for _, k := range slices.Sorted(maps.Keys(p.sets[m[0]])) {
				fmt.Fprintf(&b, "%s(%s,%s).\n", m[1], cid, k)
			}
		}
	}
	atoms, err := c.backend.solve(c.progs.runtimeModel+c.progs.abduction+b.String(), [2]string{cfgOptStrategy, "usc"})
	if err != nil {
		return nil, nil, nil, err
	}
	sort.Strings(atoms)
	statuses, witnesses := map[[2]string]vocab.VerdictStatus{}, map[[2]string][2][]application.PredVal{}
	for _, atom := range atoms {
		pred, args := parseAtom(atom)
		if len(args) < 3 || fromASP[args[0]] == "" {
			continue
		}
		key := [2]string{fromASP[args[0]], args[1]}
		if pred == "verdict" {
			statuses[key] = vocab.VerdictStatus(args[2])
		} else if pred == "witness" && len(args) == 5 {
			pair := witnesses[key]
			idx := 1
			if args[2] == dirProve {
				idx = 0
			}
			pair[idx] = append(pair[idx], application.PredVal{Predicate: args[3], Value: args[4]})
			witnesses[key] = pair
		}
	}
	for k, pair := range witnesses {
		sortAssignments(pair[0], meta)
		sortAssignments(pair[1], meta)
		witnesses[k] = pair
	}
	return statuses, witnesses, candAbduct, nil
}

func (c *Classifier) runMinimalAlternatives(items []application.CandidateInput, statuses map[[2]string]vocab.VerdictStatus, candAbduct map[string]string, meta *metamodel) (map[[3]string][][]application.PredVal, error) {
	type ujob struct{ prog, concept, dir string }
	var jobs []ujob
	idxOf, refs := map[ujob]int{}, map[[3]string]int{}
	for _, it := range items {
		for _, k := range it.Check {
			st := statuses[[2]string{it.ID, k}]
			if st != vocab.VerdictOpen && st != vocab.VerdictPlausible && st != vocab.VerdictDeferred {
				continue
			}
			for _, dir := range []string{dirProve, dirRefute} {
				uj := ujob{candAbduct[it.ID], k, dir}
				i, ok := idxOf[uj]
				if !ok {
					i, idxOf[uj] = len(jobs), len(jobs)
					jobs = append(jobs, uj)
				}
				refs[[3]string{it.ID, k, dir}] = i
			}
		}
	}
	if len(jobs) == 0 {
		return nil, nil
	}
	res := make([][][]application.PredVal, len(jobs))
	if err := runPool(len(jobs), 8, func(i int) error {
		j := jobs[i]
		models, err := c.backend.solveOptN(c.progs.runtimeModel+c.progs.abduction+j.prog+"custom_request.\nenumerate_all.\n"+fmt.Sprintf("request(c,%s,%s).\n", j.concept, j.dir), 16)
		if err == nil {
			res[i] = extractWitnessSets(models, "c", j.concept, j.dir, meta)
		}
		return err
	}); err != nil {
		return nil, err
	}
	out := make(map[[3]string][][]application.PredVal, len(refs))
	for k, i := range refs {
		out[k] = res[i]
	}
	return out, nil
}
