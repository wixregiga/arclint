package clingo

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

type truthCase struct {
	Name       string `yaml:"name"`
	Candidates []struct {
		CID         string     `yaml:"cid"`
		Context     string     `yaml:"candidate_context"`
		DirectFacts [][]string `yaml:"direct_facts"`
		Cues        [][]string `yaml:"cues"`
	} `yaml:"candidates"`
	Links           [][]string                     `yaml:"links"`
	Expect          map[string]map[string]string   `yaml:"expect"`
	MustNot         map[string]map[string][]string `yaml:"must_not"`
	Realizes        []string                       `yaml:"realizes"`
	Next            []string                       `yaml:"next"`
	Review          []any                          `yaml:"review"`
	Conflicts       []any                          `yaml:"conflicts"`
	MissingCriteria []any                          `yaml:"missing_criteria"`
	Splits          []string                       `yaml:"splits"`
	LinkDiag        []string                       `yaml:"link_diag"`
	Reason          []string                       `yaml:"reason"`
	Trace           []string                       `yaml:"trace"`
	Retracted       []string                       `yaml:"retracted"`
	NoTransfer      []string                       `yaml:"no_transfer"`
	Acyclic         []string                       `yaml:"acyclic"`
	Minimal         []any                          `yaml:"minimal"`
	Alternatives    []any                          `yaml:"alternatives"`
}

func TestTruthCasesNativeAndProcessParity(t *testing.T) {
	t.Parallel()
	cases := loadTruthCases(t)
	native := NewClassifier()
	if err := native.ensureInit(); err != nil || native.lib == nil {
		t.Fatalf("expected native libclingo backend, got err=%v lib=%v", err, native.lib)
	}
	proc := &Classifier{forceProc: true}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.Name, func(t *testing.T) {
			t.Parallel()
			batch := truthCaseToBatch(tc)
			natRep, err := native.Classify(batch)
			if err != nil {
				t.Fatalf("native classify: %v", err)
			}
			assertTruthCase(t, tc, natRep)

			procRep, err := proc.Classify(batch)
			if err != nil {
				t.Fatalf("process classify: %v", err)
			}
			assertTruthCase(t, tc, procRep)
			assertReportsEqual(t, natRep, procRep)
		})
	}
}

type pyOracleOutput struct {
	TruthCases map[string]map[string]pyCandidate `json:"truth_cases"`
	Benchmark  []pyBenchItem                     `json:"benchmark"`
}

type pyBenchItem struct {
	ID    string      `json:"id"`
	Facts [][]any     `json:"facts"`
	Out   pyCandidate `json:"out"`
}

type pyCandidate struct {
	AllVerdicts        map[string]pyVerdict `json:"all_verdicts"`
	PredicateConflicts []string             `json:"predicate_conflicts"`
	DerivedFacts       []struct {
		Predicate string `json:"predicate"`
		Value     string `json:"value"`
		RuleID    string `json:"rule_id"`
		Source    string `json:"source"`
	} `json:"derived_facts"`
	NextQuestions []struct {
		Key         string              `json:"key"`
		Participant string              `json:"participant"`
		Space       string              `json:"space"`
		Score       float64             `json:"score"`
		IfYes       map[string][]string `json:"if_yes"`
		IfNo        map[string][]string `json:"if_no"`
	} `json:"next_questions"`
}

type pyVerdict struct {
	Status          string   `json:"status"`
	Conflicts       []string `json:"conflicts"`
	MissingCriteria []string `json:"missing_criteria"`
	Backfill        struct {
		Prove              []application.PredVal   `json:"prove"`
		Refute             []application.PredVal   `json:"refute"`
		ProveAlternatives  [][]application.PredVal `json:"prove_alternatives"`
		RefuteAlternatives [][]application.PredVal `json:"refute_alternatives"`
	} `json:"backfill"`
}

func TestPythonOracleParityTruthAndBenchmark(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	clingoDir, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "metamodel", "clingo"))
	if err != nil {
		t.Fatalf("resolve metamodel/clingo: %v", err)
	}
	evalDir := "/tmp/classifier-eval"
	hasEval := false
	if _, err := os.Stat(filepath.Join(evalDir, "cases.py")); err == nil {
		hasEval = true
	}

	script := `
import json, os, sys, yaml
from concurrent.futures import ThreadPoolExecutor
sys.path.insert(0, sys.argv[1])
import classifier

meta = classifier.load_metamodel_metadata()
truth = yaml.safe_load(open(os.path.join(sys.argv[1], "truth_cases.yaml")))

def run_truth(tc):
    cands = []
    for c in tc["candidates"]:
        focus = sorted(tc.get("expect", {}).get(c["cid"], {}).keys())
        cands.append(classifier.CandidateInput(
            cid=c["cid"],
            candidate_context=c.get("candidate_context"),
            focus_concepts=focus,
            direct_facts=[tuple(x) for x in c.get("direct_facts", [])],
            cues=[tuple(x) for x in c.get("cues", [])],
        ))
    links = [tuple(l) for l in tc.get("links", [])]
    return tc["name"], classifier.evaluate_candidates(cands, links=links, meta=meta, rank_questions=True)

with ThreadPoolExecutor(max_workers=16) as ex:
    truth_out = dict(ex.map(run_truth, truth))

bench_out = []
if len(sys.argv) > 2 and sys.argv[2]:
    sys.path.insert(0, sys.argv[2])
    import cases as eval_cases
    def run_bench(item):
        cid, entry = item
        ans = entry[5]
        facts = [[k, v[0].lower(), v[1]] for k, v in sorted(ans.items())]
        cand = classifier.CandidateInput(
            cid=cid.lower(),
            direct_facts=[(f[0], f[1], f[2]) for f in facts],
        )
        rep = classifier.evaluate_candidates([cand], meta=meta, rank_questions=True)[cid.lower()]
        return {"id": cid, "facts": facts, "out": rep}
    with ThreadPoolExecutor(max_workers=16) as ex:
        bench_out = list(ex.map(run_bench, sorted(eval_cases.cases.items())))

json.dump({"truth_cases": truth_out, "benchmark": bench_out}, sys.stdout)
`
	args := []string{"-c", script, clingoDir}
	if hasEval {
		args = append(args, evalDir)
	}
	cmd := exec.Command("python3", args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("python oracle failed: %v\n%s", err, stderr.String())
	}
	var oracle pyOracleOutput
	if err := json.Unmarshal(stdout.Bytes(), &oracle); err != nil {
		t.Fatalf("decode python oracle JSON: %v", err)
	}

	native := NewClassifier()
	truthCases := loadTruthCases(t)
	for _, tc := range truthCases {
		batch := truthCaseToBatch(tc)
		batch.Rank = true
		goRep, err := native.Classify(batch)
		if err != nil {
			t.Fatalf("truth %s classify: %v", tc.Name, err)
		}
		pyCase := oracle.TruthCases[tc.Name]
		for _, item := range goRep.Items {
			assertItemMatchesPython(t, "truth/"+tc.Name+"/"+item.ID, item, pyCase[item.ID])
		}
	}

	if hasEval {
		if len(oracle.Benchmark) != 52 {
			t.Fatalf("expected 52 benchmark candidates, got %d", len(oracle.Benchmark))
		}
		batch := application.ClassificationBatch{Rank: true}
		for _, b := range oracle.Benchmark {
			it := application.CandidateInput{ID: b.ID}
			for _, f := range b.Facts {
				it.Facts = append(it.Facts, application.Evidence{
					Predicate: f[0].(string),
					Value:     f[1].(string) == "yes",
					Source:    f[2].(string),
				})
			}
			batch.Items = append(batch.Items, it)
		}
		goRep, err := native.Classify(batch)
		if err != nil {
			t.Fatalf("benchmark classify: %v", err)
		}
		for i, item := range goRep.Items {
			assertItemMatchesPython(t, "bench/"+item.ID, item, oracle.Benchmark[i].Out)
		}
	}
}

func assertItemMatchesPython(t *testing.T, label string, got application.ItemReport, want pyCandidate) {
	t.Helper()
	for k, wv := range want.AllVerdicts {
		gv := got.AllVerdicts[k]
		if string(gv.Status) != wv.Status {
			t.Fatalf("%s.%s status: go=%s py=%s", label, k, gv.Status, wv.Status)
		}
		gc, wc := slices.Clone(gv.Conflicts), slices.Clone(wv.Conflicts)
		slices.Sort(gc)
		slices.Sort(wc)
		if !slices.Equal(gc, wc) {
			t.Fatalf("%s.%s conflicts: go=%v py=%v", label, k, gc, wc)
		}
		gm, wm := slices.Clone(gv.Missing), slices.Clone(wv.MissingCriteria)
		slices.Sort(gm)
		slices.Sort(wm)
		if !slices.Equal(gm, wm) {
			t.Fatalf("%s.%s missing: go=%v py=%v", label, k, gm, wm)
		}
		if slices.Contains(got.Check, k) {
			if !slices.Equal(gv.ToProve, wv.Backfill.Prove) || !slices.Equal(gv.ToRefute, wv.Backfill.Refute) ||
				len(gv.ProveAlternatives) != len(wv.Backfill.ProveAlternatives) ||
				len(gv.RefuteAlternatives) != len(wv.Backfill.RefuteAlternatives) {
				t.Fatalf("%s.%s focused backfill mismatch: go=(%v/%v) py=(%v/%v)", label, k, gv.ToProve, gv.ToRefute, wv.Backfill.Prove, wv.Backfill.Refute)
			}
		} else if len(gv.ToProve) != len(wv.Backfill.Prove) || len(gv.ToRefute) != len(wv.Backfill.Refute) {
			t.Fatalf("%s.%s witness len mismatch: go=(%d/%d) py=(%d/%d)", label, k, len(gv.ToProve), len(gv.ToRefute), len(wv.Backfill.Prove), len(wv.Backfill.Refute))
		}
	}
	var gotPredConf []string
	for _, cf := range got.Conflicts {
		gotPredConf = append(gotPredConf, cf.Predicate)
	}
	wantPredConf := slices.Clone(want.PredicateConflicts)
	slices.Sort(gotPredConf)
	slices.Sort(wantPredConf)
	if !slices.Equal(gotPredConf, wantPredConf) {
		t.Fatalf("%s predicate conflicts: go=%v py=%v", label, gotPredConf, wantPredConf)
	}
	if len(got.DerivedFacts) != len(want.DerivedFacts) {
		t.Fatalf("%s derived facts len: go=%d py=%d", label, len(got.DerivedFacts), len(want.DerivedFacts))
	}
	if len(got.NextQuestions) != len(want.NextQuestions) {
		t.Fatalf("%s next questions len: go=%d py=%d", label, len(got.NextQuestions), len(want.NextQuestions))
	}
	for i := range got.NextQuestions {
		gq, wq := got.NextQuestions[i], want.NextQuestions[i]
		if gq.Key != wq.Key || gq.Score != wq.Score || gq.Participant != wq.Participant || gq.Space != wq.Space {
			t.Fatalf("%s next[%d]: go=%+v py=%+v", label, i, gq, wq)
		}
		for _, k := range []string{"supported", "contradicted", "deferred"} {
			if !slices.Equal(gq.IfYes[k], wq.IfYes[k]) || !slices.Equal(gq.IfNo[k], wq.IfNo[k]) {
				t.Fatalf("%s next[%d] branch %s mismatch: go=(%v/%v) py=(%v/%v)", label, i, k, gq.IfYes[k], gq.IfNo[k], wq.IfYes[k], wq.IfNo[k])
			}
		}
	}
}

func TestWarmStreamABAReset(t *testing.T) {
	t.Parallel()
	c := NewClassifier()
	sess, err := c.NewSession()
	if err != nil {
		t.Fatalf("new session: %v", err)
	}
	defer func() { _ = sess.Close() }()

	batchA := application.ClassificationBatch{
		Rank: true,
		Items: []application.CandidateInput{{
			ID:    "item-a",
			Check: []string{"entity", "value_object"},
			Facts: []application.Evidence{
				{Predicate: "identity", Value: true, Source: "id-quote"},
				{Predicate: "continuity", Value: true, Source: "cont-quote"},
			},
		}},
	}
	batchB := application.ClassificationBatch{
		Rank: true,
		Items: []application.CandidateInput{{
			ID:    "item-b",
			Check: []string{"entity", "value_object"},
			Facts: []application.Evidence{
				{Predicate: "identity", Value: true, Source: "src-1"},
				{Predicate: "identity", Value: false, Source: "src-2"},
				{Predicate: "value_equality", Value: true, Source: "attr-quote"},
			},
		}},
	}
	repA1, err := sess.Classify(batchA)
	if err != nil {
		t.Fatalf("warm A1: %v", err)
	}
	repB, err := sess.Classify(batchB)
	if err != nil {
		t.Fatalf("warm B: %v", err)
	}
	repA2, err := sess.Classify(batchA)
	if err != nil {
		t.Fatalf("warm A2: %v", err)
	}
	if repB.Items[0].AllVerdicts["entity"].Status != vocab.VerdictConflict {
		t.Fatalf("expected Conflict on B, got %s", repB.Items[0].AllVerdicts["entity"].Status)
	}
	if repA2.Items[0].AllVerdicts["entity"].Status != vocab.VerdictSupported || len(repA2.Items[0].Conflicts) != 0 {
		t.Fatalf("external state leaked into A2: %+v", repA2.Items[0])
	}
	assertReportsEqual(t, repA1, repA2)
}

func TestConcurrentIndependentControls(t *testing.T) {
	t.Parallel()
	c := NewClassifier()
	batches := []application.ClassificationBatch{
		{Rank: true, Items: []application.CandidateInput{{ID: "e", Check: []string{"entity"}, Facts: []application.Evidence{{Predicate: "identity", Value: true, Source: "s"}, {Predicate: "continuity", Value: true, Source: "s"}}}}},
		{Rank: true, Items: []application.CandidateInput{{ID: "vo", Check: []string{"value_object"}, Facts: []application.Evidence{{Predicate: "value_equality", Value: true, Source: "s"}, {Predicate: "characteristic", Value: true, Source: "s"}, {Predicate: "identity", Value: false, Source: "s"}}}}},
	}
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			b := batches[idx%len(batches)]
			rep, err := c.Classify(b)
			if err != nil {
				t.Errorf("concurrent classify %d: %v", idx, err)
				return
			}
			want := b.Items[0].Check[0]
			if rep.Items[0].AllVerdicts[want].Status != vocab.VerdictSupported {
				t.Errorf("concurrent %d: got %s, want Supported", idx, rep.Items[0].AllVerdicts[want].Status)
			}
		}(i)
	}
	wg.Wait()
}

func TestMalformedInputs(t *testing.T) {
	t.Parallel()
	c := NewClassifier()
	badBatches := []application.ClassificationBatch{
		{},
		{Items: []application.CandidateInput{{ID: ""}}},
		{Items: []application.CandidateInput{{ID: "dup"}, {ID: "dup"}}},
		{Items: []application.CandidateInput{{ID: "x", Check: []string{"nonexistent_concept"}}}},
		{Items: []application.CandidateInput{{ID: "x", Facts: []application.Evidence{{Predicate: "nonexistent_pred", Value: true}}}}},
		{Items: []application.CandidateInput{{ID: "x"}}, Links: []application.CandidateLink{{From: "x", Kind: "bad_link", To: "missing"}}},
	}
	for i, b := range badBatches {
		if _, err := c.Classify(b); err == nil {
			t.Fatalf("case %d: expected error for malformed input %+v", i, b)
		}
	}
}

func loadTruthCases(t *testing.T) []truthCase {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "metamodel", "clingo", "truth_cases.yaml"))
	if err != nil {
		t.Fatalf("read truth_cases.yaml: %v", err)
	}
	var cases []truthCase
	if err := yaml.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("parse truth_cases.yaml: %v", err)
	}
	if len(cases) != 33 {
		t.Fatalf("expected 33 truth cases, got %d", len(cases))
	}
	return cases
}

func truthCaseToBatch(tc truthCase) application.ClassificationBatch {
	batch := application.ClassificationBatch{Rank: len(tc.Next) > 0}
	for _, c := range tc.Candidates {
		item := application.CandidateInput{ID: c.CID, Context: c.Context}
		for k := range tc.Expect[c.CID] {
			item.Check = append(item.Check, k)
		}
		slices.Sort(item.Check)
		for _, df := range c.DirectFacts {
			item.Facts = append(item.Facts, application.Evidence{Predicate: df[0], Value: df[1] == "yes", Source: df[2]})
		}
		for _, q := range c.Cues {
			item.Cues = append(item.Cues, application.Evidence{Predicate: q[0], Value: q[1] == "yes", RuleID: q[2], Source: q[3]})
		}
		batch.Items = append(batch.Items, item)
	}
	for _, l := range tc.Links {
		batch.Links = append(batch.Links, application.CandidateLink{From: l[0], Kind: l[1], To: l[2]})
	}
	return batch
}

func assertTruthCase(t *testing.T, tc truthCase, rep application.ClassificationReport) {
	t.Helper()
	byID := map[string]application.ItemReport{}
	for _, it := range rep.Items {
		byID[it.ID] = it
	}
	for cid, exp := range tc.Expect {
		for k, st := range exp {
			if got := byID[cid].AllVerdicts[k].Status; got != vocab.VerdictStatus(st) {
				t.Fatalf("%s.%s = %s, want %s", cid, k, got, st)
			}
		}
	}
	for cid, bad := range tc.MustNot {
		for k, statuses := range bad {
			got := string(byID[cid].AllVerdicts[k].Status)
			if slices.Contains(statuses, got) {
				t.Fatalf("%s.%s = %s, forbidden %v", cid, k, got, statuses)
			}
		}
	}
	if len(tc.Realizes) == 3 && !slices.Contains(byID[tc.Realizes[0]].AllVerdicts[tc.Realizes[1]].Realizes, tc.Realizes[2]) {
		t.Fatalf("missing realizes %v", tc.Realizes)
	}
	if len(tc.Next) == 2 {
		qs := byID[tc.Next[0]].NextQuestions
		if len(qs) == 0 || qs[0].Key != tc.Next[1] {
			t.Fatalf("next question = %+v, want %s", qs, tc.Next[1])
		}
	}
	if len(tc.Review) == 3 {
		got, want := slices.Clone(byID[tc.Review[0].(string)].AllVerdicts[tc.Review[1].(string)].Review), anyStrings(tc.Review[2])
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("review = %v, want %v", got, want)
		}
	}
	if len(tc.Conflicts) == 3 {
		got, want := slices.Clone(byID[tc.Conflicts[0].(string)].AllVerdicts[tc.Conflicts[1].(string)].Conflicts), anyStrings(tc.Conflicts[2])
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("conflicts = %v, want %v", got, want)
		}
	}
	if len(tc.MissingCriteria) == 3 {
		got, want := slices.Clone(byID[tc.MissingCriteria[0].(string)].AllVerdicts[tc.MissingCriteria[1].(string)].Missing), anyStrings(tc.MissingCriteria[2])
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("missing = %v, want %v", got, want)
		}
	}
	if len(tc.Splits) == 3 && !slices.Contains(byID[tc.Splits[0]].Splits, [2]string{tc.Splits[1], tc.Splits[2]}) {
		t.Fatalf("splits = %+v, want %v", byID[tc.Splits[0]].Splits, tc.Splits[1:])
	}
	if len(tc.LinkDiag) == 2 && !slices.ContainsFunc(byID[tc.LinkDiag[0]].LinkWarnings, func(d string) bool { return strings.Contains(d, tc.LinkDiag[1]) }) {
		t.Fatalf("link_warnings = %v, want %q", byID[tc.LinkDiag[0]].LinkWarnings, tc.LinkDiag[1])
	}
	if len(tc.Reason) == 3 && !slices.ContainsFunc(byID[tc.Reason[0]].AllVerdicts[tc.Reason[1]].Reasons, func(r application.ContraryReason) bool { return strings.Contains(r.Message, tc.Reason[2]) }) {
		t.Fatalf("reasons = %+v, want %q", byID[tc.Reason[0]].AllVerdicts[tc.Reason[1]].Reasons, tc.Reason[2])
	}
	if len(tc.Trace) >= 3 {
		edges, vals := byID[tc.Trace[0]].AllVerdicts[tc.Trace[1]].Why, map[string]bool{}
		for _, e := range edges {
			vals[e.Rule], vals[e.Source] = true, true
		}
		for _, step := range tc.Trace[2:] {
			if !vals[step] {
				t.Fatalf("trace missing %q in %+v", step, edges)
			}
		}
	}
	if len(tc.Retracted) == 2 && !slices.ContainsFunc(byID[tc.Retracted[0]].RetractedCues, func(r application.Evidence) bool { return r.RuleID == tc.Retracted[1] }) {
		t.Fatalf("retracted_cues = %+v, want %q", byID[tc.Retracted[0]].RetractedCues, tc.Retracted[1])
	}
	for _, cid := range tc.NoTransfer {
		for _, d := range byID[cid].DerivedFacts {
			if strings.HasPrefix(d.RuleID, "xcand_") {
				t.Fatalf("unexpected transfer on %s: %+v", cid, d)
			}
		}
	}
	if len(tc.Minimal) == 4 {
		v := byID[tc.Minimal[0].(string)].AllVerdicts[tc.Minimal[1].(string)]
		if len(v.ToProve) != tc.Minimal[2].(int) || len(v.ToRefute) != tc.Minimal[3].(int) {
			t.Fatalf("minimal prove=%d refute=%d, want %d %d", len(v.ToProve), len(v.ToRefute), tc.Minimal[2], tc.Minimal[3])
		}
	}
	if len(tc.Alternatives) == 4 {
		v := byID[tc.Alternatives[0].(string)].AllVerdicts[tc.Alternatives[1].(string)]
		if len(v.ProveAlternatives) != tc.Alternatives[2].(int) || len(v.RefuteAlternatives) != tc.Alternatives[3].(int) {
			t.Fatalf("alternatives prove=%d refute=%d, want %d %d", len(v.ProveAlternatives), len(v.RefuteAlternatives), tc.Alternatives[2], tc.Alternatives[3])
		}
	}
}

func assertReportsEqual(t *testing.T, a, b application.ClassificationReport) {
	t.Helper()
	if len(a.Items) != len(b.Items) {
		t.Fatalf("item count mismatch: %d vs %d", len(a.Items), len(b.Items))
	}
	for i := range a.Items {
		ia, ib := a.Items[i], b.Items[i]
		for k, va := range ia.AllVerdicts {
			vb := ib.AllVerdicts[k]
			if va.Status != vb.Status {
				t.Fatalf("status mismatch on %s.%s: %s vs %s", ia.ID, k, va.Status, vb.Status)
			}
			if slices.Contains(ia.Check, k) {
				if !slices.Equal(va.ToProve, vb.ToProve) || !slices.Equal(va.ToRefute, vb.ToRefute) || len(va.ProveAlternatives) != len(vb.ProveAlternatives) || len(va.RefuteAlternatives) != len(vb.RefuteAlternatives) {
					t.Fatalf("focused backfill mismatch on %s.%s: %+v vs %+v", ia.ID, k, va, vb)
				}
			} else if len(va.ToProve) != len(vb.ToProve) || len(va.ToRefute) != len(vb.ToRefute) {
				t.Fatalf("unfocused witness len mismatch on %s.%s: %+v vs %+v", ia.ID, k, va, vb)
			}
		}
		if len(ia.NextQuestions) != len(ib.NextQuestions) {
			t.Fatalf("next questions count mismatch on %s: %d vs %d", ia.ID, len(ia.NextQuestions), len(ib.NextQuestions))
		}
		for j := range ia.NextQuestions {
			if ia.NextQuestions[j].Key != ib.NextQuestions[j].Key || ia.NextQuestions[j].Score != ib.NextQuestions[j].Score {
				t.Fatalf("next question mismatch on %s[%d]: %+v vs %+v", ia.ID, j, ia.NextQuestions[j], ib.NextQuestions[j])
			}
		}
	}
}

func anyStrings(v any) []string {
	raw, _ := v.([]any)
	out := make([]string, 0, len(raw))
	for _, x := range raw {
		out = append(out, x.(string))
	}
	return out
}
