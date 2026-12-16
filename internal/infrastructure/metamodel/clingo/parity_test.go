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

func TestTruthCasesNative(t *testing.T) {
	t.Parallel()
	cases := loadTruthCases(t)
	native := NewClassifier()
	if _, err := native.loadMeta(); err != nil || native.lib == nil {
		t.Fatalf("expected native libclingo 5.8.3 backend, got err=%v lib=%v", err, native.lib)
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.Name, func(t *testing.T) {
			t.Parallel()
			batch := truthCaseToBatch(tc)
			batch.ShowAll = true
			rep, err := native.Classify(batch)
			if err != nil {
				t.Fatalf("native classify: %v", err)
			}
			assertTruthCase(t, tc, rep)
		})
	}
}

// P0 #1 regression: colliding unescaped evidence strings must never copy Supported onto an Open item.
func TestAdversarialEvidenceCollisionNoFalseAuthorization(t *testing.T) {
	t.Parallel()
	c := NewClassifier()
	batch := application.ClassificationBatch{
		Rank: true,
		Items: []application.CandidateInput{
			{
				ID:    "real_event",
				Check: []string{"domain_event"},
				Facts: []application.Evidence{
					{Predicate: "expert_interest", Value: true, Source: "A"},
					{Predicate: "happened", Value: true, Source: "B"},
				},
			},
			{
				ID:    "colliding_open",
				Check: []string{"domain_event"},
				Facts: []application.Evidence{
					{Predicate: "expert_interest", Value: true, Source: "A;happened=true:B"},
				},
			},
		},
	}
	rep, err := c.Classify(batch)
	if err != nil {
		t.Fatalf("classify collision batch: %v", err)
	}
	vReal, _ := rep.Items[0].Verdict("domain_event")
	vFake, _ := rep.Items[1].Verdict("domain_event")
	if vReal.Status != vocab.VerdictSupported {
		t.Fatalf("real_event domain_event = %s, want Supported", vReal.Status)
	}
	if vFake.Status != vocab.VerdictOpen {
		t.Fatalf("colliding_open domain_event = %s, want Open (must not copy Supported)", vFake.Status)
	}
}

// P0 #2 regression: input IDs like "item_1" alongside non-ASP IDs like "Bad" must
// allocate collision-free ASP atoms in every ordering with identical verdicts.
func TestCandidateIDCollisionInBothOrders(t *testing.T) {
	t.Parallel()
	c := NewClassifier()
	item1 := application.CandidateInput{
		ID:    "item_1",
		Facts: []application.Evidence{{Predicate: "expert_interest", Value: true, Source: "partial"}},
	}
	bad := application.CandidateInput{
		ID: "Bad",
		Facts: []application.Evidence{
			{Predicate: "happened", Value: true, Source: "event happened"},
			{Predicate: "expert_interest", Value: true, Source: "domain expert cares"},
		},
	}
	item0 := application.CandidateInput{
		ID:    "item_0",
		Facts: []application.Evidence{{Predicate: "immutable", Value: true, Source: "never mutates"}},
	}

	rFwd, err := c.Classify(application.ClassificationBatch{ShowAll: true, Items: []application.CandidateInput{item1, bad}})
	if err != nil {
		t.Fatalf("classify [item_1, Bad]: %v", err)
	}
	rRev, err := c.Classify(application.ClassificationBatch{ShowAll: true, Items: []application.CandidateInput{bad, item1}})
	if err != nil {
		t.Fatalf("classify [Bad, item_1]: %v", err)
	}
	rThree, err := c.Classify(application.ClassificationBatch{ShowAll: true, Items: []application.CandidateInput{item0, item1, bad}})
	if err != nil {
		t.Fatalf("classify [item_0, item_1, Bad]: %v", err)
	}

	byID := func(rep application.ClassificationReport) map[string]application.ItemReport {
		m := make(map[string]application.ItemReport, len(rep.Items))
		for _, it := range rep.Items {
			m[it.ID] = it
		}
		return m
	}
	fwd, rev, three := byID(rFwd), byID(rRev), byID(rThree)
	assertSameStatuses := func(label string, a, b application.ItemReport) {
		t.Helper()
		if len(a.Verdicts) != len(b.Verdicts) {
			t.Fatalf("%s verdict count mismatch: %d vs %d", label, len(a.Verdicts), len(b.Verdicts))
		}
		for i := range a.Verdicts {
			va, vb := a.Verdicts[i], b.Verdicts[i]
			if va.Concept != vb.Concept || va.Status != vb.Status || va.Action != vb.Action || va.ArclintKind != vb.ArclintKind {
				t.Fatalf("%s verdict[%d] mismatch: %+v vs %+v", label, i, va, vb)
			}
			assertExactJSONEqual(t, label+"."+va.Concept+".why", va.Why, vb.Why)
		}
		assertExactJSONEqual(t, label+".conflicts", a.Conflicts, b.Conflicts)
		assertExactJSONEqual(t, label+".derived", a.DerivedFacts, b.DerivedFacts)
	}
	assertSameStatuses("item_1 fwd vs rev", fwd["item_1"], rev["item_1"])
	assertSameStatuses("Bad fwd vs rev", fwd["Bad"], rev["Bad"])
	assertSameStatuses("Bad fwd vs three", fwd["Bad"], three["Bad"])
	if v, ok := fwd["item_1"].Verdict("domain_event"); !ok || v.Status != vocab.VerdictOpen {
		t.Fatalf("item_1 domain_event = %+v (ok=%v), want Open", v, ok)
	}
	if v, ok := rev["item_1"].Verdict("domain_event"); !ok || v.Status != vocab.VerdictOpen {
		t.Fatalf("rev item_1 domain_event = %+v (ok=%v), want Open", v, ok)
	}
	if v, ok := fwd["Bad"].Verdict("domain_event"); !ok || v.Status != vocab.VerdictSupported {
		t.Fatalf("Bad domain_event = %+v (ok=%v), want Supported", v, ok)
	}
	if v, ok := rev["Bad"].Verdict("domain_event"); !ok || v.Status != vocab.VerdictSupported {
		t.Fatalf("rev Bad domain_event = %+v (ok=%v), want Supported", v, ok)
	}

	// Verify bijection directly on mapAndValidateBatch.
	meta, err := c.loadMeta()
	if err != nil {
		t.Fatalf("loadMeta: %v", err)
	}
	for _, items := range [][]application.CandidateInput{{item1, bad}, {bad, item1}, {item0, item1, bad}} {
		toASP, fromASP, err := mapAndValidateBatch(application.ClassificationBatch{Items: items}, meta)
		if err != nil {
			t.Fatalf("mapAndValidateBatch: %v", err)
		}
		if len(toASP) != len(items) || len(fromASP) != len(items) {
			t.Fatalf("non-bijective ID map: toASP=%v fromASP=%v", toASP, fromASP)
		}
		for orig, asp := range toASP {
			if fromASP[asp] != orig {
				t.Fatalf("roundtrip mismatch for %q -> %q -> %q", orig, asp, fromASP[asp])
			}
		}
	}
}

type pyOracleOutput struct {
	TruthCases map[string]map[string]pyCandidate `json:"truth_cases"`
	Benchmark  []pyBenchItem                     `json:"benchmark"`
	Multi5     map[string]pyCandidate            `json:"multi5"`
	Multiline  pyCandidate                       `json:"multiline"`
}

type pyBenchItem struct {
	ID    string      `json:"id"`
	Facts [][]any     `json:"facts"`
	Out   pyCandidate `json:"out"`
}

type pyTraceEdge struct {
	Candidate string            `json:"candidate"`
	Predicate string            `json:"predicate"`
	Value     string            `json:"value"`
	Rule      string            `json:"rule"`
	Source    string            `json:"source"`
	From      map[string]string `json:"from"`
}

type pyCandidate struct {
	AllVerdicts        map[string]pyVerdict `json:"all_verdicts"`
	PredicateConflicts []string             `json:"predicate_conflicts"`
	DerivedFacts       []struct {
		Pred   string `json:"pred"`
		Val    string `json:"val"`
		RuleID string `json:"rule_id"`
		Source string `json:"source"`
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
	Status          string        `json:"status"`
	Conflicts       []string      `json:"conflicts"`
	MissingCriteria []string      `json:"missing_criteria"`
	Justification   []pyTraceEdge `json:"justification"`
	Backfill        struct {
		Prove              []application.PredVal   `json:"prove"`
		Refute             []application.PredVal   `json:"refute"`
		ProveAlternatives  [][]application.PredVal `json:"prove_alternatives"`
		RefuteAlternatives [][]application.PredVal `json:"refute_alternatives"`
	} `json:"backfill"`
}

// P0 #5 strengthened differential parity: exact unfocused & focused witnesses, alternatives,
// derived facts, traces, next questions, 5-item unfocused batch, AND cold-vs-warm parity.
func TestPythonOracleParityTruthAndBenchmark(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 unavailable")
	}
	clingoDir, err := filepath.Abs(filepath.Join("..", "..", "..", "..", "metamodel", "clingo"))
	if err != nil {
		t.Fatalf("resolve metamodel/clingo: %v", err)
	}
	evalDir := strings.TrimSpace(os.Getenv("ARCLINT_CLINGO_BENCH_DIR"))
	hasEval := false
	if evalDir != "" {
		if _, err := os.Stat(filepath.Join(evalDir, "cases.py")); err != nil {
			t.Fatalf("ARCLINT_CLINGO_BENCH_DIR=%q missing cases.py: %v", evalDir, err)
		}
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

multi5_cands = [
    classifier.CandidateInput(cid="u0", direct_facts=[("identity", "yes", "s0")]),
    classifier.CandidateInput(cid="u1", direct_facts=[("value_equality", "yes", "s1"), ("immutable", "yes", "s1")]),
    classifier.CandidateInput(cid="u2", direct_facts=[("expert_rule", "yes", "s2")]),
    classifier.CandidateInput(cid="u3", direct_facts=[("happened", "yes", "s3")]),
    classifier.CandidateInput(cid="u4", direct_facts=[]),
]
multi5_out = classifier.evaluate_candidates(multi5_cands, meta=meta, rank_questions=True)

multiline_cand = classifier.CandidateInput(
    cid="ml1",
    focus_concepts=["domain_event"],
    direct_facts=[
        ("happened", "yes", "Zulu\nLine"),
        ("expert_interest", "yes", "Alpha\nSecond"),
    ],
)
multiline_out = classifier.evaluate_candidates([multiline_cand], meta=meta, rank_questions=True)["ml1"]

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
        return {"id": cid.lower(), "facts": facts, "out": rep}
    with ThreadPoolExecutor(max_workers=16) as ex:
        bench_out = list(ex.map(run_bench, sorted(eval_cases.cases.items())))

json.dump({"truth_cases": truth_out, "benchmark": bench_out, "multi5": multi5_out, "multiline": multiline_out}, sys.stdout)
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
		batch.Rank, batch.ShowAll = true, true
		goRep, err := native.Classify(batch)
		if err != nil {
			t.Fatalf("truth %s classify: %v", tc.Name, err)
		}
		pyCase := oracle.TruthCases[tc.Name]
		for i, item := range goRep.Items {
			assertItemMatchesPython(t, "truth/"+tc.Name+"/"+item.ID, item, batch.Items[i].Check, pyCase[item.ID])
		}
	}

	// Multi-candidate (5 unfocused items) exact witness, trace, and next-question parity.
	multi5Batch := application.ClassificationBatch{
		Rank: true, ShowAll: true,
		Items: []application.CandidateInput{
			{ID: "u0", Facts: []application.Evidence{{Predicate: "identity", Value: true, Source: "s0"}}},
			{ID: "u1", Facts: []application.Evidence{{Predicate: "value_equality", Value: true, Source: "s1"}, {Predicate: "immutable", Value: true, Source: "s1"}}},
			{ID: "u2", Facts: []application.Evidence{{Predicate: "expert_rule", Value: true, Source: "s2"}}},
			{ID: "u3", Facts: []application.Evidence{{Predicate: "happened", Value: true, Source: "s3"}}},
			{ID: "u4"},
		},
	}
	m5Rep, err := native.Classify(multi5Batch)
	if err != nil {
		t.Fatalf("multi5 classify: %v", err)
	}
	for _, item := range m5Rep.Items {
		assertItemMatchesPython(t, "multi5/"+item.ID, item, nil, oracle.Multi5[item.ID])
	}

	// Cold vs warm session exact JSON parity on focused, unfocused, AND multiline testimony items (P1 #3).
	sess, err := native.NewSession()
	if err != nil {
		t.Fatalf("new warm session: %v", err)
	}
	defer func() { _ = sess.Close() }()
	mlBatch := application.ClassificationBatch{
		Rank: true, ShowAll: true,
		Items: []application.CandidateInput{{
			ID: "ml1", Check: []string{"domain_event"},
			Facts: []application.Evidence{
				{Predicate: "happened", Value: true, Source: "Zulu\nLine"},
				{Predicate: "expert_interest", Value: true, Source: "Alpha\nSecond"},
			},
		}},
	}
	for _, b := range []application.ClassificationBatch{
		{Rank: true, ShowAll: true, Items: []application.CandidateInput{multi5Batch.Items[1]}},
		{Rank: true, ShowAll: true, Items: []application.CandidateInput{{ID: "u1", Check: []string{"value_object", "entity"}, Facts: multi5Batch.Items[1].Facts}}},
		mlBatch,
	} {
		coldRep, err := native.Classify(b)
		if err != nil {
			t.Fatalf("cold classify: %v", err)
		}
		warmRep, err := sess.Classify(b)
		if err != nil {
			t.Fatalf("warm classify: %v", err)
		}
		assertExactJSONEqual(t, "cold-vs-warm", coldRep, warmRep)
		if b.Items[0].ID == "ml1" {
			assertItemMatchesPython(t, "multiline/cold", coldRep.Items[0], b.Items[0].Check, oracle.Multiline)
			assertItemMatchesPython(t, "multiline/warm", warmRep.Items[0], b.Items[0].Check, oracle.Multiline)
		}
	}

	if hasEval {
		if len(oracle.Benchmark) != 52 {
			t.Fatalf("expected 52 benchmark candidates, got %d", len(oracle.Benchmark))
		}
		for _, b := range oracle.Benchmark {
			it := application.CandidateInput{ID: b.ID}
			for _, f := range b.Facts {
				it.Facts = append(it.Facts, application.Evidence{
					Predicate: f[0].(string), Value: f[1].(string) == "yes", Source: f[2].(string),
				})
			}
			goRep, err := native.Classify(application.ClassificationBatch{Rank: true, ShowAll: true, Items: []application.CandidateInput{it}})
			if err != nil {
				t.Fatalf("benchmark %s classify: %v", b.ID, err)
			}
			assertItemMatchesPython(t, "bench/"+b.ID, goRep.Items[0], nil, b.Out)
		}
	}
}

func assertItemMatchesPython(t *testing.T, label string, got application.ItemReport, check []string, want pyCandidate) {
	t.Helper()
	for k, wv := range want.AllVerdicts {
		gv, ok := got.Verdict(k)
		if !ok {
			t.Fatalf("%s.%s missing from Verdicts", label, k)
		}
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
		// Exact witness equality (both focused and unfocused: exact predicates, values, and order).
		if !slices.Equal(gv.ToProve, wv.Backfill.Prove) {
			t.Fatalf("%s.%s to_prove mismatch:\ngo=%v\npy=%v", label, k, gv.ToProve, wv.Backfill.Prove)
		}
		if !slices.Equal(gv.ToRefute, wv.Backfill.Refute) {
			t.Fatalf("%s.%s to_refute mismatch:\ngo=%v\npy=%v", label, k, gv.ToRefute, wv.Backfill.Refute)
		}
		// Exact focused alternative set contents!
		if slices.Contains(check, k) {
			assertAltSetsEqual(t, label+"."+k+".prove_alts", gv.ProveAlternatives, wv.Backfill.ProveAlternatives)
			assertAltSetsEqual(t, label+"."+k+".refute_alts", gv.RefuteAlternatives, wv.Backfill.RefuteAlternatives)
		}
		// Exact trace edges!
		if len(check) == 0 || slices.Contains(check, k) {
			assertTraceMatchesPython(t, label+"."+k+".trace", gv.Why, wv.Justification)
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
	// Exact derived facts (content + order)!
	if len(got.DerivedFacts) != len(want.DerivedFacts) {
		t.Fatalf("%s derived facts len: go=%d py=%d", label, len(got.DerivedFacts), len(want.DerivedFacts))
	}
	for i := range got.DerivedFacts {
		gd, wd := got.DerivedFacts[i], want.DerivedFacts[i]
		if gd.Predicate != wd.Pred || gd.Value != wd.Val || gd.RuleID != wd.RuleID || gd.Source != wd.Source {
			t.Fatalf("%s derived[%d]: go=%+v py=%+v", label, i, gd, wd)
		}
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

func assertAltSetsEqual(t *testing.T, label string, got, want [][]application.PredVal) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s len: go=%d py=%d\ngo=%v\npy=%v", label, len(got), len(want), got, want)
	}
	for i := range got {
		if !slices.Equal(got[i], want[i]) {
			t.Fatalf("%s[%d]: go=%v py=%v", label, i, got[i], want[i])
		}
	}
}

func assertTraceMatchesPython(t *testing.T, label string, got []application.TraceEdge, want []pyTraceEdge) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s len: go=%d py=%d\ngo=%+v\npy=%+v", label, len(got), len(want), got, want)
	}
	for i := range got {
		g, w := got[i], want[i]
		if g.Candidate != w.Candidate || g.Predicate != w.Predicate || g.Value != w.Value || g.Rule != w.Rule || g.Source != w.Source {
			t.Fatalf("%s[%d]: go=%+v py=%+v", label, i, g, w)
		}
		if (g.From == nil) != (len(w.From) == 0) {
			t.Fatalf("%s[%d] from presence mismatch: go=%+v py=%+v", label, i, g.From, w.From)
		}
		if g.From != nil && (g.From[0] != w.From["candidate"] || g.From[1] != w.From["predicate"] || g.From[2] != w.From["value"]) {
			t.Fatalf("%s[%d] from mismatch: go=%+v py=%+v", label, i, g.From, w.From)
		}
	}
}

func TestWarmStreamABAResetAndConcurrentClose(t *testing.T) {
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
			ID: "item-a", Check: []string{"entity", "value_object"},
			Facts: []application.Evidence{
				{Predicate: "identity", Value: true, Source: "id-quote"},
				{Predicate: "continuity", Value: true, Source: "cont-quote"},
			},
		}},
	}
	batchB := application.ClassificationBatch{
		Rank: true,
		Items: []application.CandidateInput{{
			ID: "item-b", Check: []string{"entity", "value_object"},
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
	vb, _ := repB.Items[0].Verdict("entity")
	if vb.Status != vocab.VerdictConflict {
		t.Fatalf("expected Conflict on B, got %s", vb.Status)
	}
	va2, _ := repA2.Items[0].Verdict("entity")
	if va2.Status != vocab.VerdictSupported || len(repA2.Items[0].Conflicts) != 0 {
		t.Fatalf("external state leaked into A2: %+v", repA2.Items[0])
	}
	assertExactJSONEqual(t, "A1-vs-A2", repA1, repA2)

	// Concurrent Close() safety under -race.
	sess2, err := c.NewSession()
	if err != nil {
		t.Fatalf("new session2: %v", err)
	}
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = sess2.Classify(batchA)
		}()
	}
	wg.Add(1)
	go func() {
		defer wg.Done()
		_ = sess2.Close()
	}()
	wg.Wait()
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
			v, _ := rep.Items[0].Verdict(b.Items[0].Check[0])
			if v.Status != vocab.VerdictSupported {
				t.Errorf("concurrent %d: got %s, want Supported", idx, v.Status)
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
	verdictOf := func(cid, k string) application.ConceptVerdict {
		v, _ := byID[cid].Verdict(k)
		return v
	}
	for cid, exp := range tc.Expect {
		for k, st := range exp {
			if got := verdictOf(cid, k).Status; got != vocab.VerdictStatus(st) {
				t.Fatalf("%s.%s = %s, want %s", cid, k, got, st)
			}
		}
	}
	for cid, bad := range tc.MustNot {
		for k, statuses := range bad {
			if got := string(verdictOf(cid, k).Status); slices.Contains(statuses, got) {
				t.Fatalf("%s.%s = %s, forbidden %v", cid, k, got, statuses)
			}
		}
	}
	if len(tc.Realizes) == 3 && !slices.Contains(verdictOf(tc.Realizes[0], tc.Realizes[1]).Realizes, tc.Realizes[2]) {
		t.Fatalf("missing realizes %v", tc.Realizes)
	}
	if len(tc.Next) == 2 {
		qs := byID[tc.Next[0]].NextQuestions
		if len(qs) == 0 || qs[0].Key != tc.Next[1] {
			t.Fatalf("next question = %+v, want %s", qs, tc.Next[1])
		}
	}
	if len(tc.Review) == 3 {
		got, want := slices.Clone(verdictOf(tc.Review[0].(string), tc.Review[1].(string)).Review), anyStrings(tc.Review[2])
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("review = %v, want %v", got, want)
		}
	}
	if len(tc.Conflicts) == 3 {
		got, want := slices.Clone(verdictOf(tc.Conflicts[0].(string), tc.Conflicts[1].(string)).Conflicts), anyStrings(tc.Conflicts[2])
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Fatalf("conflicts = %v, want %v", got, want)
		}
	}
	if len(tc.MissingCriteria) == 3 {
		got, want := slices.Clone(verdictOf(tc.MissingCriteria[0].(string), tc.MissingCriteria[1].(string)).Missing), anyStrings(tc.MissingCriteria[2])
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
	if len(tc.Reason) == 3 && !slices.ContainsFunc(verdictOf(tc.Reason[0], tc.Reason[1]).Reasons, func(r string) bool { return strings.Contains(r, tc.Reason[2]) }) {
		t.Fatalf("reasons = %+v, want %q", verdictOf(tc.Reason[0], tc.Reason[1]).Reasons, tc.Reason[2])
	}
	if len(tc.Trace) >= 3 {
		edges, vals := verdictOf(tc.Trace[0], tc.Trace[1]).Why, map[string]bool{}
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
		v := verdictOf(tc.Minimal[0].(string), tc.Minimal[1].(string))
		if len(v.ToProve) != tc.Minimal[2].(int) || len(v.ToRefute) != tc.Minimal[3].(int) {
			t.Fatalf("minimal prove=%d refute=%d, want %d %d", len(v.ToProve), len(v.ToRefute), tc.Minimal[2], tc.Minimal[3])
		}
	}
	if len(tc.Alternatives) == 4 {
		v := verdictOf(tc.Alternatives[0].(string), tc.Alternatives[1].(string))
		if len(v.ProveAlternatives) != tc.Alternatives[2].(int) || len(v.RefuteAlternatives) != tc.Alternatives[3].(int) {
			t.Fatalf("alternatives prove=%d refute=%d, want %d %d", len(v.ProveAlternatives), len(v.RefuteAlternatives), tc.Alternatives[2], tc.Alternatives[3])
		}
	}
}

func assertExactJSONEqual(t *testing.T, label string, a, b any) {
	t.Helper()
	ja, _ := json.Marshal(a)
	jb, _ := json.Marshal(b)
	if !bytes.Equal(ja, jb) {
		t.Fatalf("%s mismatch:\nA=%s\nB=%s", label, ja, jb)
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
