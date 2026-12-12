package plain

import (
	"bytes"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/delivery/cli"
	"github.com/wixregiga/arclint/internal/domain/conformance"
	"github.com/wixregiga/arclint/internal/domain/rule"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func TestPlainInitBytes(t *testing.T) {
	var buf bytes.Buffer
	err := New().Render(&buf, cli.InitReport{Path: "rules.arclint.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	want := "wrote rules.arclint.yaml\nnext: declare your zones, then run `arclint check .`\n"
	if buf.String() != want {
		t.Fatalf("bytes = %q, want %q", buf.String(), want)
	}
}

// A listing says where a Rule comes from when it is not the
// repository's own: the Pattern that distributed it, or the meta-model
// arclint composes it from; a local Rule carries no note.
func TestPlainRuleListNamesTheOrigin(t *testing.T) {
	var buf bytes.Buffer
	err := New().Render(&buf, cli.RuleListReport{
		Rules: []application.RuleSummary{
			{ID: "ns/n:x", Type: "structure", Severity: "error", Proposition: "distributed", Assurance: "exact", AssuranceLabel: "exact", Provenance: "ns/n@1"},
			{ID: "aggregate/root-declared", Type: "domain", Severity: "error", Proposition: "composed", Assurance: "exact", AssuranceLabel: "exact", BuiltIn: true, Origin: "built in from the DDD meta-model"},
			{ID: "domain_recording/text-within-word-limit", Type: "word_limit", Severity: "error", Proposition: "limited", Assurance: "exact", AssuranceLabel: "exact", BuiltIn: true, Origin: "built in from the word limits of the domain file"},
			{ID: "local/own", Type: "content", Severity: "warning", Proposition: "written here", Assurance: "exact", AssuranceLabel: "exact for its pattern; rationale not checked"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "ns/n:x  [structure/error/exact]  distributed  from ns/n@1\n" +
		"aggregate/root-declared  [domain/error/exact]  composed  built in from the DDD meta-model\n" +
		"domain_recording/text-within-word-limit  [word_limit/error/exact]  limited  built in from the word limits of the domain file\n" +
		"local/own  [content/warning/exact for its pattern; rationale not checked]  written here\n"
	if buf.String() != want {
		t.Fatalf("bytes = %q, want %q", buf.String(), want)
	}
}

func TestPlainRuleDetailOfABuiltInSaysHowToAdoptIt(t *testing.T) {
	var buf bytes.Buffer
	err := New().Render(&buf, cli.RuleDetailReport{Detail: application.RuleDetail{
		Summary:          application.RuleSummary{ID: "aggregate/root-declared", Type: "domain", Severity: "error", Proposition: "composed", Assurance: "exact", AssuranceLabel: "exact", BuiltIn: true, Origin: "built in from the DDD meta-model"},
		EntireRepository: true,
		Schema:           "schema",
	}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "origin:      built in from the DDD meta-model; adopt it with an override under its id\n") {
		t.Fatalf("detail = %q", buf.String())
	}
}

func TestPlainRuleDetailSeparatesConstraintAndOptionalRationale(t *testing.T) {
	for _, rationale := range []string{"", "Keep technology outside the domain."} {
		var buf bytes.Buffer
		err := New().Render(&buf, cli.RuleDetailReport{Detail: application.RuleDetail{
			Summary: application.RuleSummary{ID: "r1", Proposition: "dependencies point inward", Rationale: rationale},
		}})
		if err != nil {
			t.Fatal(err)
		}
		text := buf.String()
		if !strings.Contains(text, "constraint:  dependencies point inward\n") {
			t.Fatalf("constraint missing: %q", text)
		}
		if strings.Contains(text, "rationale:") != (rationale != "") {
			t.Fatalf("rationale presence changed: %q", text)
		}
		if rationale != "" && !strings.Contains(text, rationale) {
			t.Fatalf("authored rationale missing: %q", text)
		}
		if strings.Contains(text, "claim:") || strings.Contains(text, "asserts:") {
			t.Fatalf("legacy rule terminology leaked: %q", text)
		}
	}
}

func TestPlainBaselineCaptureBytes(t *testing.T) {
	var buf bytes.Buffer
	err := New().Render(&buf, cli.BaselineCaptureReport{
		Result: application.CaptureBaselineResult{Findings: 3, Rules: 2},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "baseline captured: 3 finding(s) across 2 applied rule(s)\n"
	if buf.String() != want {
		t.Fatalf("bytes = %q, want %q", buf.String(), want)
	}
}

func TestPlainAgentsStatusBytes(t *testing.T) {
	var buf bytes.Buffer
	err := New().Render(&buf, cli.ArtifactStatusReport{
		Writes: []cli.ArtifactWrite{
			{Changed: true, Path: "AGENTS.md"},
			{Changed: false, Path: "SKILL.md"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := "wrote AGENTS.md\nSKILL.md already current\n"
	if buf.String() != want {
		t.Fatalf("bytes = %q, want %q", buf.String(), want)
	}
}

func TestPlainDomainMissingBytes(t *testing.T) {
	var buf bytes.Buffer
	err := New().Render(&buf, cli.DomainOverviewReport{
		Overview: application.DomainOverview{Found: false, Source: "docs/model.arclint.yaml"},
	})
	if err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	if !strings.Contains(out, "No recorded Ubiquitous Language found at docs/model.arclint.yaml.") {
		t.Fatalf("missing guidance absent: %q", out)
	}
	if !strings.Contains(out, "arclint domain init") {
		t.Fatalf("init guidance absent: %q", out)
	}
}

func TestPlainShortWrite(t *testing.T) {
	err := New().Render(&shortWriter{n: 3}, cli.InitReport{Path: "rules.arclint.yaml"})
	if err == nil {
		t.Fatal("expected short-write error")
	}
	if !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("err = %v, want ErrShortWrite", err)
	}
}

// shortWriter accepts at most n bytes then returns n < len with nil error.
type shortWriter struct {
	n int
}

func (s *shortWriter) Write(p []byte) (int, error) {
	if s.n <= 0 {
		return 0, nil
	}
	if len(p) > s.n {
		n := s.n
		s.n = 0
		return n, nil
	}
	s.n -= len(p)
	return len(p), nil
}

// Explain prints the meta-model's sources for the concept between the
// meaning and the questions, one reference per line.
func TestPlainDomainExplainPrintsSources(t *testing.T) {
	var buf bytes.Buffer
	doc := vocab.ConceptAggregate.Doc()
	if len(doc.Sources) == 0 {
		t.Fatal("aggregate cites no source in the meta-model")
	}
	err := New().Render(&buf, cli.DomainExplainReport{Docs: []vocab.ConceptDoc{doc}, Single: true})
	if err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	sources := strings.Index(out, "\nSources:\n\n")
	ask := strings.Index(out, "\nAsk:\n\n")
	if sources < 0 || ask < 0 || sources > ask {
		t.Fatalf("Sources must come before Ask:\n%s", out)
	}
	for _, s := range doc.Sources {
		if !strings.Contains(out, "  "+s.String()+"\n") {
			t.Fatalf("missing source %q:\n%s", s, out)
		}
	}
	// A carried page reaches the reader marked unverified beside its
	// tier, and a checked one marked read.
	for _, want := range []string{
		"Vaughn Vernon, Implementing Domain-Driven Design (2013), ch. 10, p. 347 (tier 1, unverified page)\n",
		"Domain-Driven Design Reference: Definitions and Pattern Summaries (2015), p. 16, Aggregates <https://www.domainlanguage.com/wp-content/uploads/2016/05/DDD_Reference_2015-03.pdf> (tier 1, read)\n",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("explain lacks %q:\n%s", want, out)
		}
	}
}

func TestPlainDomainMissingNamesTheProjectsDomainFile(t *testing.T) {
	for name, report := range map[string]cli.Report{
		"missing report":  cli.DomainMissingReport{Source: "docs/model.cml"},
		"empty listing":   cli.DomainListReport{Listing: application.DomainListing{Source: "docs/model.cml"}},
		"missing summary": cli.DomainOverviewReport{Overview: application.DomainOverview{Source: "docs/model.cml"}},
	} {
		var buf bytes.Buffer
		if err := New().Render(&buf, report); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if !strings.Contains(buf.String(), "No recorded Ubiquitous Language found at docs/model.cml.\n") {
			t.Errorf("%s: guidance does not name the project's domain file: %q", name, buf.String())
		}
		if strings.Contains(buf.String(), vocab.DefaultDomainRecordingPath) {
			t.Errorf("%s: guidance names the default file: %q", name, buf.String())
		}
	}
}

// A conversion says what happened to domain.file: the setting removed
// because the project finds the new file by its name, absent already,
// written, or already there.
func TestPlainDomainConvertSaysWhatBecameOfDomainFile(t *testing.T) {
	recording := func(file string) vocab.DomainRecording {
		t.Helper()
		if file == "" {
			return vocab.DomainRecording{}
		}
		r, err := vocab.NewDomainRecording(file)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, tc := range []struct {
		name    string
		target  string
		named   string
		changed bool
		want    string
	}{
		{"setting removed", "domain.arclint.cml", "", true, "rules.arclint.yaml no longer names a domain file: domain.arclint.cml is found by its name.\n"},
		{"setting absent already", "domain.arclint.cml", "", false, "rules.arclint.yaml names no domain file: domain.arclint.cml is found by its name.\n"},
		{"setting written", "docs/model.cml", "docs/model.cml", true, "rules.arclint.yaml now names docs/model.cml under domain.file.\n"},
		{"setting there already", "docs/model.cml", "docs/model.cml", false, "rules.arclint.yaml already named docs/model.cml.\n"},
	} {
		result := application.ConvertDomainRecordingResult{
			ExportDomainRecordingResult: application.ExportDomainRecordingResult{Source: recording("domain.arclint.yaml"), Target: recording(tc.target)},
			Named:                       recording(tc.named),
			RulesetChanged:              tc.changed,
		}
		var buf bytes.Buffer
		if err := New().Render(&buf, cli.DomainConvertReport{Result: result}); err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if !strings.Contains(buf.String(), tc.want) {
			t.Errorf("%s: report:\n%swant a line %q", tc.name, buf.String(), tc.want)
		}
	}
}

func TestPlainMapServeBytes(t *testing.T) {
	var buf bytes.Buffer
	err := New().Render(&buf, cli.MapServeReport{URL: "http://127.0.0.1:7380", Project: "clinic", Source: "domain.arclint.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	want := "Serving the domain of clinic from domain.arclint.yaml at http://127.0.0.1:7380\nOpen the URL in a browser. Ctrl+C stops the server.\n"
	if buf.String() != want {
		t.Fatalf("bytes = %q, want %q", buf.String(), want)
	}
}

func TestPlainCheckAndDomainShowRenderCodeLessCoverage(t *testing.T) {
	builtIn, err := rule.BuiltIn()
	if err != nil {
		t.Fatal(err)
	}
	coreGlob, err := rule.NewGlob("core/**")
	if err != nil {
		t.Fatal(err)
	}
	coreZone, err := rule.NewZone("core", "", []rule.Glob{coreGlob})
	if err != nil {
		t.Fatal(err)
	}
	lang, err := vocab.NewUbiquitousLanguage("shop", "", []vocab.BoundedContext{
		{Name: "external_upstream", Definition: "External product."},
		{Name: "core", Definition: "Core."},
	}, []vocab.ContextRelation{
		{From: "external_upstream", To: "core", Kind: vocab.RelationAnticorruptionLayer},
	})
	if err != nil {
		t.Fatal(err)
	}
	obs, err := conformance.NewObservations([]conformance.ObservedFile{{Path: "core/core.go"}}, map[string]conformance.LanguageFacts{
		"core/core.go": {Language: rule.LanguageGo, ImportsAvailable: true, DeclarationsAvailable: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	assess, err := conformance.Run(conformance.Request{
		Rules: builtIn, Zones: []rule.Zone{coreZone}, Observations: obs, Knowledge: lang,
	})
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := New().Render(&buf, cli.AssessmentReport{Assessment: assess}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	wantCov := "coverage: relation external_upstream -> core (anticorruption_layer) is not evaluated: context external_upstream holds no code in this repository\n"
	if !strings.Contains(out, wantCov) {
		t.Fatalf("check output lacks relation coverage:\n%s", out)
	}
	if !strings.Contains(out, "contracts: external_upstream: holds no code in this repository\n") {
		t.Fatalf("check output lacks code-less per-context line:\n%s", out)
	}
	if strings.Contains(out, "contracts: external_upstream: 0 invariant(s)") {
		t.Fatalf("check output kept misleading invariants note for code-less context:\n%s", out)
	}
	if !strings.Contains(out, "contracts: core: 0 invariant(s), 0 assertion(s); 0 structurally checked\n  no named contracts to check; coverage is not established\n") {
		t.Fatalf("check output changed per-context line for code-holding context:\n%s", out)
	}

	buf.Reset()
	err = New().Render(&buf, cli.DomainShowReport{
		View: application.DomainEntryView{
			Concept:          vocab.ConceptBoundedContext,
			Context:          "external_upstream",
			Name:             "external_upstream",
			BoundedContext:   vocab.BoundedContext{Name: "external_upstream", Definition: "External product."},
			Relations:        []vocab.ContextRelation{{From: "external_upstream", To: "core", Kind: vocab.RelationAnticorruptionLayer}},
			RelationCoverage: []string{"relation external_upstream -> core (anticorruption_layer) is not evaluated: context external_upstream holds no code in this repository"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "    coverage: relation external_upstream -> core (anticorruption_layer) is not evaluated: context external_upstream holds no code in this repository\n") {
		t.Fatalf("domain show output lacks relation coverage:\n%s", buf.String())
	}
}
