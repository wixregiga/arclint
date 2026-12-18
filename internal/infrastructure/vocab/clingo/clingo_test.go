package clingo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/vocab"
	clingoprogram "github.com/wixregiga/arclint/metamodel/clingo"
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

func TestCanonicalSelfAuditAndPurity(t *testing.T) {
	t.Parallel()
	c := NewClassifier()
	if _, err := c.loadMeta(); err != nil || c.lib == nil {
		t.Fatalf("load embedded clingo 5.8.3: err=%v lib=%v", err, c.lib)
	}
	auditBytes, err := fs.ReadFile(clingoprogram.Files, "engine/audit.lp")
	if err != nil {
		t.Fatalf("read audit.lp: %v", err)
	}
	auditProg := c.progs.model + string(auditBytes) + "\n"
	canonicalFacts := scanCanonicalUses(t)

	atoms, err := c.lib.solve(auditProg + canonicalFacts)
	if err != nil {
		t.Fatalf("solve canonical audit: %v", err)
	}
	if len(atoms) != 0 {
		t.Fatalf("canonical self-audit reported issues: %v", atoms)
	}

	proofBase := c.progs.model + c.progs.engine + string(auditBytes) + "\ncandidate(audit).\n"
	for _, proof := range []string{"incompatibility", "specialization", "contract"} {
		if _, err := c.lib.solve(proofBase + fmt.Sprintf("prove(%s).\n", proof)); err == nil {
			t.Fatalf("expected prove(%s) to be UNSAT (zero counterexamples)", proof)
		}
	}

	probe := strings.Join([]string{
		`canonical_use("bad.lp",("convention",0)).`,
		`can_cause(domain,entity).`,
		`interview_criterion(use_case,fake_gate,test,yes).`,
		`interview_implication(one_root,yes,root_entity,yes).`,
		`criterion(domain,dummy_p,test,yes).`,
		`paraphrase(domain,dummy_p,"evans2015","Definitions","vi","summary").`,
	}, "\n") + "\n"
	negAtoms, err := c.lib.solve(auditProg + probe)
	if err != nil {
		t.Fatalf("solve negative audit probe: %v", err)
	}
	for _, want := range []string{
		`issue(leak("bad.lp",("convention",0)))`,
		`issue(uncited(can_cause(domain,entity)))`,
		`issue(non_canonical_criterion(use_case,fake_gate))`,
		`issue(non_canonical_implication(one_root,root_entity))`,
		`issue(paraphrase_only(domain,dummy_p))`,
	} {
		if !slices.Contains(negAtoms, want) {
			t.Fatalf("negative audit probe missing %s in %v", want, negAtoms)
		}
	}
}

func scanCanonicalUses(t *testing.T) string {
	t.Helper()
	files, err := fs.Glob(clingoprogram.Files, "canonical/*.lp")
	if err != nil {
		t.Fatalf("glob canonical/*.lp: %v", err)
	}
	sort.Strings(files)
	var b strings.Builder
	for _, f := range files {
		raw, err := fs.ReadFile(clingoprogram.Files, f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		seen := map[string]bool{}
		for _, line := range strings.Split(string(raw), "\n") {
			code := stripASPCommentAndStrings(line)
			if strings.TrimSpace(code) == "" {
				continue
			}
			for _, tok := range extractTopLevelAtoms(code) {
				if !seen[tok] {
					seen[tok] = true
					fmt.Fprintf(&b, "canonical_use(%q,%s).\n", f, tok)
				}
			}
		}
	}
	return b.String()
}

func extractTopLevelAtoms(code string) []string {
	var out []string
	depth := 0
	for i := 0; i < len(code); i++ {
		ch := code[i]
		if ch == '(' {
			depth++
			continue
		}
		if ch == ')' {
			depth--
			continue
		}
		if depth != 0 || ch < 'a' || ch > 'z' {
			continue
		}
		if i > 0 && isIdentChar(code[i-1]) {
			continue
		}
		j := i + 1
		for j < len(code) && isIdentChar(code[j]) {
			j++
		}
		name := code[i:j]
		if j < len(code) && code[j] == '(' {
			if arity, ok := countCallArity(code[j:]); ok {
				out = append(out, fmt.Sprintf("(%q,%d)", name, arity))
			}
		} else if name == "convention" || name == "interview_criterion" || name == "interview_implication" {
			out = append(out, fmt.Sprintf("(%q,0)", name))
		}
		i = j - 1
	}
	return out
}

func isIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

func stripASPCommentAndStrings(line string) string {
	var b strings.Builder
	inStr, esc := false, false
	for i := range len(line) {
		ch := line[i]
		if inStr {
			if esc {
				esc = false
				continue
			}
			if ch == '\\' {
				esc = true
				continue
			}
			if ch == '"' {
				inStr = false
				b.WriteString(`""`)
			}
			continue
		}
		if ch == '%' {
			break
		}
		if ch == '"' {
			inStr = true
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}

func countCallArity(s string) (int, bool) {
	if len(s) == 0 || s[0] != '(' {
		return 0, false
	}
	depth, commas, hasContent := 0, 0, false
	for i := range len(s) {
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				if !hasContent {
					return 0, true
				}
				return commas + 1, true
			}
		case ',':
			if depth == 1 {
				commas++
			}
		default:
			if depth == 1 && s[i] != ' ' && s[i] != '\t' {
				hasContent = true
			}
		}
	}
	return 0, false
}

func TestAllConceptsWitnessReplay(t *testing.T) {
	t.Parallel()
	c := NewClassifier()
	empty, err := c.Classify(application.ClassificationBatch{
		ShowAll: true,
		Items:   []application.CandidateInput{{ID: "blank"}},
	})
	if err != nil {
		t.Fatalf("classify blank: %v", err)
	}
	if len(empty.Items[0].Verdicts) != 38 {
		t.Fatalf("expected 38 canonical concepts, got %d", len(empty.Items[0].Verdicts))
	}
	var probes []application.CandidateInput
	want := map[string][2]string{}
	for _, v := range empty.Items[0].Verdicts {
		if v.Status != vocab.VerdictOpen {
			t.Fatalf("blank %s = %s, want Open", v.Concept, v.Status)
		}
		for _, tc := range []struct {
			dir  string
			want vocab.VerdictStatus
			pvs  []application.PredVal
		}{
			{"prove", vocab.VerdictSupported, v.ToProve},
			{"refute", vocab.VerdictContradicted, v.ToRefute},
		} {
			var facts []application.Evidence
			for _, pv := range tc.pvs {
				facts = append(facts, application.Evidence{Predicate: pv.Predicate, Value: pv.Value == valYes, Source: "witness"})
			}
			cid := tc.dir + "_" + v.Concept
			probes = append(probes, application.CandidateInput{ID: cid, Check: []string{v.Concept}, Facts: facts})
			want[cid] = [2]string{v.Concept, string(tc.want)}
		}
	}
	rep, err := c.Classify(application.ClassificationBatch{Compact: true, Items: probes})
	if err != nil {
		t.Fatalf("replay witnesses: %v", err)
	}
	for _, it := range rep.Items {
		exp := want[it.ID]
		if v, _ := it.Verdict(exp[0]); string(v.Status) != exp[1] {
			t.Fatalf("%s.%s = %s, want %s", it.ID, exp[0], v.Status, exp[1])
		}
	}
}

func TestTruthCasesNative(t *testing.T) {
	t.Parallel()
	cases := loadTruthCases(t)
	native := NewClassifier()
	if _, err := native.loadMeta(); err != nil || native.lib == nil {
		t.Fatalf("expected embedded clingo 5.8.3 backend, got err=%v lib=%v", err, native.lib)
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
			assertTruthCase(t, native, tc, batch, rep)
		})
	}
}

func TestReverseBridgeRequiresCleanEvidence(t *testing.T) {
	t.Parallel()
	c := NewClassifier()
	rep, err := c.Classify(application.ClassificationBatch{
		Items: []application.CandidateInput{
			{
				ID:    "agg",
				Check: []string{"aggregate"},
				Facts: []application.Evidence{
					{Predicate: "identity", Value: true, Source: "a"},
					{Predicate: "identity", Value: false, Source: "b"},
				},
			},
			{
				ID:    "root",
				Check: []string{"aggregate_root", "entity"},
			},
		},
		Links: []application.CandidateLink{{From: "root", Kind: "root_candidate_of", To: "agg"}},
	})
	if err != nil {
		t.Fatalf("classify: %v", err)
	}
	for _, df := range rep.Items[1].DerivedFacts {
		if df.Predicate == "root_entity" && df.Value == valNo {
			t.Fatalf("conflicted identity must not transfer root_entity=no: %+v", rep.Items[1].DerivedFacts)
		}
	}
	if v, _ := rep.Items[1].Verdict("aggregate_root"); v.Status == vocab.VerdictContradicted {
		t.Fatalf("aggregate_root should remain Open, got %+v", v)
	}
}

func TestRankingProbePreservesConflictingDerivedPolarity(t *testing.T) {
	t.Parallel()
	c := NewClassifier()
	rep, err := c.Classify(application.ClassificationBatch{
		Rank: true,
		Items: []application.CandidateInput{
			{
				ID:    "agg",
				Check: []string{"aggregate"},
				Facts: []application.Evidence{{Predicate: "one_root", Value: false, Source: "no root"}},
			},
			{
				ID:    "root",
				Check: []string{"entity"},
				Facts: []application.Evidence{{Predicate: "root_entity", Value: true, Source: "direct root"}},
			},
		},
		Links: []application.CandidateLink{{From: "root", Kind: "root_candidate_of", To: "agg"}},
	})
	if err != nil {
		t.Fatalf("classify: %v", err)
	}
	for _, q := range rep.Items[1].NextQuestions {
		if q.Key == "continuity" && slices.Contains(q.IfYes["supported"], "entity") {
			t.Fatalf("probe dropped conflicting derived root_entity=no and falsely promised entity support: %+v", q)
		}
	}
}

func TestDeepCrossCandidateTraceChain(t *testing.T) {
	t.Parallel()
	c := NewClassifier()
	var items []application.CandidateInput
	var links []application.CandidateLink
	for i := range 10 {
		it := application.CandidateInput{ID: fmt.Sprintf("c%d", i), Check: []string{"aggregate"}}
		if i == 0 {
			it.Facts = []application.Evidence{{Predicate: "root_entity", Value: true, Source: "root"}}
		}
		items = append(items, it)
		if i > 0 {
			links = append(links, application.CandidateLink{
				From: fmt.Sprintf("c%d", i-1),
				Kind: "root_candidate_of",
				To:   fmt.Sprintf("c%d", i),
			})
		}
	}
	if _, err := c.Classify(application.ClassificationBatch{Items: items, Links: links}); err != nil {
		t.Fatalf("10-node cross-candidate chain should trace without unjustified failure: %v", err)
	}
}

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
	if vReal.Status != vocab.VerdictSupported || vFake.Status != vocab.VerdictOpen {
		t.Fatalf("real=%s fake=%s, want Supported/Open", vReal.Status, vFake.Status)
	}
}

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
	if vb, _ := repB.Items[0].Verdict("entity"); vb.Status != vocab.VerdictConflict {
		t.Fatalf("expected Conflict on B, got %s", vb.Status)
	}
	assertExactJSONEqual(t, "A1-vs-A2", repA1, repA2)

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
			if v, _ := rep.Items[0].Verdict(b.Items[0].Check[0]); v.Status != vocab.VerdictSupported {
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
			item.Facts = append(item.Facts, application.Evidence{Predicate: df[0], Value: df[1] == valYes, Source: df[2]})
		}
		for _, q := range c.Cues {
			item.Cues = append(item.Cues, application.Evidence{Predicate: q[0], Value: q[1] == valYes, RuleID: q[2], Source: q[3]})
		}
		batch.Items = append(batch.Items, item)
	}
	for _, l := range tc.Links {
		batch.Links = append(batch.Links, application.CandidateLink{From: l[0], Kind: l[1], To: l[2]})
	}
	return batch
}

func assertTruthCase(t *testing.T, native *Classifier, tc truthCase, orig application.ClassificationBatch, rep application.ClassificationReport) {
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
	if len(tc.Acyclic) == 2 {
		assertTraceAcyclic(t, verdictOf(tc.Acyclic[0], tc.Acyclic[1]).Why)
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
		cid, key := tc.Minimal[0].(string), tc.Minimal[1].(string)
		v := verdictOf(cid, key)
		if len(v.ToProve) != tc.Minimal[2].(int) || len(v.ToRefute) != tc.Minimal[3].(int) {
			t.Fatalf("minimal prove=%d refute=%d, want %d %d", len(v.ToProve), len(v.ToRefute), tc.Minimal[2], tc.Minimal[3])
		}
		replayWitness(t, native, orig.Items[0], key, v.ToProve, vocab.VerdictSupported)
		replayWitness(t, native, orig.Items[0], key, v.ToRefute, vocab.VerdictContradicted)
	}
	if len(tc.Alternatives) == 4 {
		cid, key := tc.Alternatives[0].(string), tc.Alternatives[1].(string)
		v := verdictOf(cid, key)
		if len(v.ProveAlternatives) != tc.Alternatives[2].(int) || len(v.RefuteAlternatives) != tc.Alternatives[3].(int) {
			t.Fatalf("alternatives prove=%d refute=%d, want %d %d", len(v.ProveAlternatives), len(v.RefuteAlternatives), tc.Alternatives[2], tc.Alternatives[3])
		}
		for _, alt := range v.ProveAlternatives {
			replayWitness(t, native, orig.Items[0], key, alt, vocab.VerdictSupported)
		}
		for _, alt := range v.RefuteAlternatives {
			replayWitness(t, native, orig.Items[0], key, alt, vocab.VerdictContradicted)
		}
	}
}

func replayWitness(t *testing.T, native *Classifier, orig application.CandidateInput, concept string, witness []application.PredVal, want vocab.VerdictStatus) {
	t.Helper()
	item := orig
	item.Check = []string{concept}
	item.Facts = slices.Clone(orig.Facts)
	for _, pv := range witness {
		item.Facts = append(item.Facts, application.Evidence{Predicate: pv.Predicate, Value: pv.Value == valYes, Source: "witness"})
	}
	rep, err := native.Classify(application.ClassificationBatch{Compact: true, Items: []application.CandidateInput{item}})
	if err != nil {
		t.Fatalf("replay witness: %v", err)
	}
	if v, _ := rep.Items[0].Verdict(concept); v.Status != want {
		t.Fatalf("replay %s = %s, want %s (witness=%+v)", concept, v.Status, want, witness)
	}
}

func assertTraceAcyclic(t *testing.T, edges []application.TraceEdge) {
	t.Helper()
	adj := map[[3]string][][3]string{}
	for _, e := range edges {
		if e.From != nil {
			dst := [3]string{e.Candidate, e.Predicate, e.Value}
			adj[dst] = append(adj[dst], *e.From)
		}
	}
	visiting, visited := map[[3]string]bool{}, map[[3]string]bool{}
	var dfs func([3]string)
	dfs = func(n [3]string) {
		if visiting[n] {
			t.Fatalf("cycle in justification graph at %v", n)
		}
		if visited[n] {
			return
		}
		visiting[n] = true
		for _, nxt := range adj[n] {
			dfs(nxt)
		}
		delete(visiting, n)
		visited[n] = true
	}
	for n := range adj {
		dfs(n)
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

func TestEmbeddedWasmBackendSolvesAndSessions(t *testing.T) {
	wb, err := loadWasmBackend()
	if err != nil {
		t.Fatalf("loadWasmBackend: %v", err)
	}
	cls := &Classifier{lib: wb}
	rep, err := cls.Classify(application.ClassificationBatch{
		Rank: true,
		Items: []application.CandidateInput{
			{
				ID:    "submit-order",
				Check: []string{"use_case"},
				Facts: []application.Evidence{{Predicate: "user_goal", Value: true, Source: "owner"}},
			},
			{
				ID:    "money",
				Check: []string{"value_object", "entity"},
				Facts: []application.Evidence{
					{Predicate: "identity", Value: false, Source: "owner"},
					{Predicate: "value_equality", Value: true, Source: "owner"},
				},
			},
		},
	})
	if err != nil {
		t.Fatalf("wasm cold Classify: %v", err)
	}
	if v, ok := rep.Items[0].Verdict("use_case"); !ok || v.Status != vocab.VerdictSupported {
		t.Fatalf("wasm use_case verdict = %+v ok=%v, want Supported", v, ok)
	}
	if v, ok := rep.Items[1].Verdict("value_object"); !ok || v.Status != vocab.VerdictSupported {
		t.Fatalf("wasm value_object verdict = %+v ok=%v, want Supported", v, ok)
	}
	if v, ok := rep.Items[1].Verdict("entity"); !ok || v.Status != vocab.VerdictContradicted {
		t.Fatalf("wasm entity verdict = %+v ok=%v, want Contradicted", v, ok)
	}
	sess, err := cls.NewSession()
	if err != nil {
		t.Fatalf("wasm NewSession: %v", err)
	}
	defer func() { _ = sess.Close() }()
	srep, err := sess.Classify(application.ClassificationBatch{
		Rank:    true,
		Compact: true,
		Items: []application.CandidateInput{{
			ID:    "money-warm",
			Check: []string{"value_object", "entity"},
			Facts: []application.Evidence{
				{Predicate: "identity", Value: false, Source: "owner"},
				{Predicate: "value_equality", Value: true, Source: "owner"},
			},
		}},
	})
	if err != nil {
		t.Fatalf("wasm warm Classify: %v", err)
	}
	if v, ok := srep.Items[0].Verdict("value_object"); !ok || v.Status != vocab.VerdictSupported {
		t.Fatalf("wasm warm value_object verdict = %+v ok=%v, want Supported", v, ok)
	}
}

func TestWasmBackendIdlePoolClosesEvictedInstances(t *testing.T) {
	wb, err := loadWasmBackend()
	if err != nil {
		t.Fatalf("loadWasmBackend: %v", err)
	}
	bounded := &wasmBackend{rt: wb.rt, compiled: wb.compiled, maxIdle: 1}
	first, err := bounded.acquireInstance()
	if err != nil {
		t.Fatalf("acquire first: %v", err)
	}
	second, err := bounded.acquireInstance()
	if err != nil {
		first.close()
		t.Fatalf("acquire second: %v", err)
	}
	bounded.releaseInstance(first)
	bounded.releaseInstance(second)
	if len(bounded.idle) != 1 || bounded.idle[0] != first {
		t.Fatalf("idle pool = %d, want 1 retaining first", len(bounded.idle))
	}
	if second.mod != nil {
		t.Fatalf("evicted instance was not closed")
	}
	reused, err := bounded.acquireInstance()
	if err != nil {
		t.Fatalf("reacquire first: %v", err)
	}
	if reused != first {
		t.Fatalf("expected pooled instance reuse")
	}
	reused.close()
}
