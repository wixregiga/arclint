package baseline_test

import (
	"strings"
	"testing"
	"time"

	"github.com/wixregiga/arclint/internal/domain/baseline"
	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

// assess runs a one-rule naming check over the given file names.
func assess(t *testing.T, paths ...string) conformance.Assessment {
	t.Helper()
	glob, err := rule.NewGlob("m/**")
	if err != nil {
		t.Fatalf("NewGlob: %v", err)
	}
	zone, err := rule.NewZone("m", "", []rule.Glob{glob})
	if err != nil {
		t.Fatalf("NewZone: %v", err)
	}
	files := make([]conformance.ObservedFile, 0, len(paths))
	for _, p := range paths {
		files = append(files, conformance.ObservedFile{Path: p})
	}
	obs, err := conformance.NewObservations(files, nil)
	if err != nil {
		t.Fatalf("NewObservations: %v", err)
	}
	snake, err := rule.NewCaseSpec("snake_case")
	if err != nil {
		t.Fatalf("NewCaseSpec: %v", err)
	}
	scope, err := rule.ZoneScope([]rule.ZoneName{"m"})
	if err != nil {
		t.Fatalf("ZoneScope: %v", err)
	}
	r, err := rule.New(rule.Spec{
		ID:     "t/p:m/snake",
		Type:   rule.TypeNaming,
		Params: rule.NamingParams{Case: snake},
		Scope:  scope,
	})
	if err != nil {
		t.Fatalf("rule.New: %v", err)
	}
	a, err := conformance.Run(conformance.Request{
		Rules:        []rule.Rule{r},
		Zones:        []rule.Zone{zone},
		Observations: obs,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return a
}

func TestCaptureAndApply(t *testing.T) {
	before := assess(t, "m/BadName.go", "m/ok.go")
	if got := len(before.ActiveViolations()); got != 1 {
		t.Fatalf("scenario produced %d active violations, want 1", got)
	}

	snapshot, err := baseline.Capture(before, "")
	if err != nil {
		t.Fatalf("Capture: %v", err)
	}
	if len(snapshot.CapturedRules()) != 1 || snapshot.CapturedRules()[0] != "t/p:m/snake" {
		t.Errorf("captured rules = %v", snapshot.CapturedRules())
	}
	if !snapshot.Covers(before.ActiveViolations()[0]) {
		t.Errorf("snapshot must cover the finding it captured")
	}

	after, stale, err := snapshot.Apply(before)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}
	if len(stale) != 0 {
		t.Errorf("stale = %v, want none", stale)
	}
	if len(after.ActiveViolations()) != 0 || len(after.BaselinedViolations()) != 1 {
		t.Errorf("apply: active %d baselined %d, want 0 and 1",
			len(after.ActiveViolations()), len(after.BaselinedViolations()))
	}
	if after.HasErrors() {
		t.Errorf("a fully baselined assessment must pass the gate")
	}
	if before.ActiveViolations()[0].Status() != conformance.StatusActive {
		t.Errorf("Apply mutated the original assessment")
	}
}

func TestStaleEntriesSignalRefresh(t *testing.T) {
	before := assess(t, "m/BadName.go", "m/ok.go")
	snapshot, err := baseline.Capture(before, "")
	if err != nil {
		t.Fatalf("Capture: %v", err)
	}
	fixed := assess(t, "m/good_name.go", "m/ok.go")
	stale, err := snapshot.StaleEntries(fixed)
	if err != nil {
		t.Fatalf("StaleEntries: %v", err)
	}
	if len(stale) != 1 || stale[0].RuleID() != "t/p:m/snake" || stale[0].Count() != 1 {
		t.Errorf("stale = %v, want the captured finding once", stale)
	}
}

func TestAmbiguousIdentitiesRejected(t *testing.T) {
	e, err := baseline.NewEntry("t/p:m/snake", "m/BadName.go", "broken", 1)
	if err != nil {
		t.Fatalf("NewEntry: %v", err)
	}
	if _, err := baseline.New(nil, []baseline.Entry{e, e}, ""); err == nil {
		t.Errorf("duplicate fingerprints must be rejected")
	}
	if _, err := baseline.NewEntry("t/p:m/snake", "", "broken", 1); err == nil {
		t.Errorf("partial finding identity must be rejected")
	}
}

// stopper is an Extension mechanism whose Extension runs past its limit.
type stopper struct{ failure conformance.ExtensionFailure }

func (s stopper) Evaluate(string, map[string]any, rule.TimeLimit, conformance.Facts, vocab.UbiquitousLanguage) (conformance.ExtensionRun, error) {
	return conformance.ExtensionRun{}, s.failure
}

// assessStopped runs the snake Rule plus an extension Rule its
// Extension stops.
func assessStopped(t *testing.T, paths ...string) conformance.Assessment {
	t.Helper()
	glob, err := rule.NewGlob("m/**")
	if err != nil {
		t.Fatal(err)
	}
	zone, err := rule.NewZone("m", "", []rule.Glob{glob})
	if err != nil {
		t.Fatal(err)
	}
	files := make([]conformance.ObservedFile, 0, len(paths))
	for _, p := range paths {
		files = append(files, conformance.ObservedFile{Path: p})
	}
	obs, err := conformance.NewObservations(files, nil)
	if err != nil {
		t.Fatal(err)
	}
	snake, err := rule.NewCaseSpec("snake_case")
	if err != nil {
		t.Fatal(err)
	}
	scope, err := rule.ZoneScope([]rule.ZoneName{"m"})
	if err != nil {
		t.Fatal(err)
	}
	naming, err := rule.New(rule.Spec{ID: "t/p:m/snake", Type: rule.TypeNaming, Params: rule.NamingParams{Case: snake}, Scope: scope})
	if err != nil {
		t.Fatal(err)
	}
	spin, err := rule.New(rule.Spec{ID: "m/spin", Type: rule.TypeExtension, Params: rule.ExtensionParams{Uses: "spin"}, Scope: scope})
	if err != nil {
		t.Fatal(err)
	}
	failure, err := conformance.NewExtensionFailure(conformance.ExtensionFailureSpec{
		Source: ".arclint/extensions/spin.ts", Phase: conformance.PhaseCheck,
		Limit: 5 * time.Second, Elapsed: 5 * time.Second, TimedOut: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	a, err := conformance.Run(conformance.Request{
		Rules: []rule.Rule{naming, spin}, Zones: []rule.Zone{zone},
		Observations: obs, Extensions: stopper{failure},
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return a
}

// A Rule that was not evaluated has unknown findings: its adopted
// entries are not stale, and no Baseline is captured over the gap.
func TestNotEvaluatedRuleKeepsItsBaseline(t *testing.T) {
	spinEntry, err := baseline.NewEntry("m/spin", "m/a.go", "spun", 2)
	if err != nil {
		t.Fatal(err)
	}
	goneEntry, err := baseline.NewEntry("t/p:m/snake", "m/Gone.go", "file name \"Gone.go\" violates naming rule snake_case", 1)
	if err != nil {
		t.Fatal(err)
	}
	snap, err := baseline.New([]string{"m/spin", "t/p:m/snake"}, []baseline.Entry{spinEntry, goneEntry}, "")
	if err != nil {
		t.Fatal(err)
	}
	stopped := assessStopped(t, "m/a.go")
	stale, err := snap.StaleEntries(stopped)
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) != 1 || stale[0].RuleID() != "t/p:m/snake" {
		t.Errorf("stale = %v, want only the evaluated Rule's absent finding", stale)
	}
	if _, err := baseline.Capture(stopped, ""); err == nil || !strings.Contains(err.Error(), "m/spin") {
		t.Errorf("Capture over a Rule not evaluated = %v, want a refusal naming m/spin", err)
	}
}

func TestSnapshotPruneNeverAddsNewFindings(t *testing.T) {
	before := assess(t, "m/BadOne.go", "m/BadKeep.go")
	snapshot, err := baseline.Capture(before, "rev-1")
	if err != nil {
		t.Fatalf("Capture: %v", err)
	}
	after := assess(t, "m/good_one.go", "m/BadKeep.go", "m/NewBad.go")
	pruned, stale, err := snapshot.Prune(after)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if pruned.Identity() != "rev-1" {
		t.Errorf("Identity = %q, want rev-1", pruned.Identity())
	}
	if len(stale) != 1 || stale[0].Subject() != "m/BadOne.go" {
		t.Errorf("stale = %+v, want m/BadOne.go", stale)
	}
	entries := pruned.Entries()
	if len(entries) != 1 || entries[0].Subject() != "m/BadKeep.go" {
		t.Errorf("pruned entries = %+v, want only m/BadKeep.go", entries)
	}
}

func TestSnapshotPruneReducesCountAndDropsResolved(t *testing.T) {
	dup, err := baseline.NewEntry("t/p:m/snake", "m/BadKeep.go", "file name \"BadKeep.go\" violates naming rule snake_case", 3)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := baseline.New([]string{"t/p:m/snake"}, []baseline.Entry{dup}, "")
	if err != nil {
		t.Fatal(err)
	}
	after := assess(t, "m/BadKeep.go")
	pruned, stale, err := snapshot.Prune(after)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if len(stale) != 1 || stale[0].Count() != 2 {
		t.Errorf("stale = %+v, want count 2 dropped", stale)
	}
	if got := pruned.Entries(); len(got) != 1 || got[0].Count() != 1 {
		t.Errorf("pruned entries = %+v, want count 1 retained", got)
	}
}

func TestSnapshotPruneRefusesIncomplete(t *testing.T) {
	snapshot, err := baseline.New([]string{"t/p:m/snake"}, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	stopped := assessStopped(t, "m/a.go")
	if _, _, err := snapshot.Prune(stopped); err == nil || !strings.Contains(err.Error(), "m/spin") {
		t.Errorf("Prune over incomplete assessment = %v, want refusal naming m/spin", err)
	}
}

func TestSnapshotPruneRefusesFailedEvaluations(t *testing.T) {
	entry, err := baseline.NewEntry("t/p:m/imports", "m/bad.go", "forbidden import", 1)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := baseline.New([]string{"t/p:m/imports"}, []baseline.Entry{entry}, "")
	if err != nil {
		t.Fatal(err)
	}
	glob, err := rule.NewGlob("m/**")
	if err != nil {
		t.Fatal(err)
	}
	zone, err := rule.NewZone("m", "", []rule.Glob{glob})
	if err != nil {
		t.Fatal(err)
	}
	allow, err := rule.NewAllowList()
	if err != nil {
		t.Fatal(err)
	}
	scope, err := rule.ZoneScope([]rule.ZoneName{"m"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := rule.New(rule.Spec{
		ID:     "t/p:m/imports",
		Type:   rule.TypeConsumes,
		Params: rule.ConsumesParams{Internal: &allow, External: rule.ImportForbid},
		Scope:  scope,
	})
	if err != nil {
		t.Fatal(err)
	}
	obs, err := conformance.NewObservations(
		[]conformance.ObservedFile{{Path: "m/bad.go"}},
		map[string]conformance.LanguageFacts{
			"m/bad.go": {Language: rule.LanguageGo, ImportsAvailable: true, ParseFailure: "syntax error"},
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	failed, err := conformance.Run(conformance.Request{
		Rules:        []rule.Rule{r},
		Zones:        []rule.Zone{zone},
		Observations: obs,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !failed.Complete() {
		t.Fatal("parse failure must not set incomplete; it yields OutcomeFailed")
	}
	if _, _, err := snapshot.Prune(failed); err == nil || !strings.Contains(err.Error(), "failed evaluations") {
		t.Errorf("Prune over failed evaluation = %v, want refusal naming failed evaluations", err)
	}
}
