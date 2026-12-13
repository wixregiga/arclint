package lipgloss

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"
	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/delivery/cli"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

func ansiRenderer() cli.Renderer {
	return NewWithRendererSetup(func(r *lipgloss.Renderer) {
		r.SetColorProfile(termenv.ANSI)
	})
}

func TestLipglossInitPreservesGrammar(t *testing.T) {
	var buf bytes.Buffer
	err := ansiRenderer().Render(&buf, cli.InitReport{Path: "rules.arclint.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	raw := buf.String()
	if !strings.Contains(raw, "\x1b[") {
		t.Fatalf("expected ANSI styling, got %q", raw)
	}
	out := stripANSI(raw)
	if !strings.Contains(out, "rules.arclint.yaml") {
		t.Fatalf("path missing: %q", out)
	}
	if !strings.Contains(out, "arclint check .") {
		t.Fatalf("next-step grammar changed: %q", out)
	}
	if out != "wrote rules.arclint.yaml\nnext: declare your zones, then run `arclint check .`\n" {
		t.Fatalf("stripped grammar = %q", out)
	}
}

func TestLipglossBaselineGrammarAndBoldCounts(t *testing.T) {
	var buf bytes.Buffer
	err := ansiRenderer().Render(&buf, cli.BaselineCaptureReport{
		Result: application.CaptureBaselineResult{Findings: 1, Rules: 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := buf.String()
	if !strings.Contains(raw, "\x1b[") {
		t.Fatalf("expected ANSI styling for counts: %q", raw)
	}
	if !strings.Contains(raw, "\x1b[1m1\x1b[0m") {
		t.Fatalf("summary count is not bold: %q", raw)
	}
	out := stripANSI(raw)
	if !strings.Contains(out, "baseline captured:") {
		t.Fatalf("grammar changed: %q", out)
	}
	if !strings.Contains(out, "1 finding(s) across 1 applied rule(s)") {
		t.Fatalf("counts grammar changed: %q", out)
	}
}

func TestLipglossRuleListMutesIDAndColorsSeverity(t *testing.T) {
	var buf bytes.Buffer
	err := ansiRenderer().Render(&buf, cli.RuleListReport{
		Rules: []application.RuleSummary{{
			ID: "arclint:demo", Type: "structure", Severity: "error",
			Proposition: "constraint text", Assurance: "exact", AssuranceLabel: "exact", Provenance: "ns/n@1",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := buf.String()
	if !strings.Contains(raw, "\x1b[") {
		t.Fatalf("expected ANSI styling: %q", raw)
	}
	if !strings.Contains(raw, "\x1b[2marclint:demo\x1b[0m") {
		t.Fatalf("rule ID is not muted: %q", raw)
	}
	if !strings.Contains(raw, "\x1b[31merror\x1b[0m") {
		t.Fatalf("error severity is not colored: %q", raw)
	}
	if !strings.Contains(raw, "\x1b[2m  from ns/n@1\x1b[0m") {
		t.Fatalf("provenance is not muted: %q", raw)
	}
	out := stripANSI(raw)
	want := "arclint:demo  [structure/error/exact]  constraint text  from ns/n@1\n"
	if out != want {
		t.Fatalf("stripped grammar = %q, want %q", out, want)
	}
}

func TestLipglossRuleListMutesTheBuiltInOrigin(t *testing.T) {
	var buf bytes.Buffer
	err := ansiRenderer().Render(&buf, cli.RuleListReport{
		Rules: []application.RuleSummary{{
			ID: "aggregate/root-declared", Type: "domain", Severity: "error",
			Proposition: "composed", Assurance: "exact", AssuranceLabel: "exact", BuiltIn: true, Origin: "built in from the DDD meta-model",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw := buf.String()
	if !strings.Contains(raw, "\x1b[2m  built in from the DDD meta-model\x1b[0m") {
		t.Fatalf("built-in origin is not muted: %q", raw)
	}
	want := "aggregate/root-declared  [domain/error/exact]  composed  built in from the DDD meta-model\n"
	if out := stripANSI(raw); out != want {
		t.Fatalf("stripped grammar = %q, want %q", out, want)
	}
}

func TestLipglossRuleDetailSeparatesConstraintAndOptionalRationale(t *testing.T) {
	for _, rationale := range []string{"", "Keep technology outside the domain."} {
		var buf bytes.Buffer
		err := ansiRenderer().Render(&buf, cli.RuleDetailReport{Detail: application.RuleDetail{
			Summary: application.RuleSummary{ID: "r1", Proposition: "dependencies point inward", Rationale: rationale},
		}})
		if err != nil {
			t.Fatal(err)
		}
		text := stripANSI(buf.String())
		if !strings.Contains(text, "constraint:  dependencies point inward\n") {
			t.Fatalf("constraint missing: %q", text)
		}
		if strings.Contains(text, "rationale:") != (rationale != "") {
			t.Fatalf("rationale presence changed: %q", text)
		}
		if rationale != "" && !strings.Contains(text, rationale) {
			t.Fatalf("authored rationale missing: %q", text)
		}
	}
}

func TestLipglossShortWrite(t *testing.T) {
	err := ansiRenderer().Render(&shortWriter{n: 1}, cli.SDKInitReport{Paths: []string{"a.d.ts"}})
	if err == nil {
		t.Fatal("expected short-write error")
	}
	if err != io.ErrShortWrite {
		t.Fatalf("err = %v, want ErrShortWrite", err)
	}
}

// shortWriter accepts at most n bytes then returns n < len with nil error.
type shortWriter struct{ n int }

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

func stripANSI(s string) string {
	var b strings.Builder
	inEsc := false
	for i := range len(s) {
		c := s[i]
		if c == 0x1b {
			inEsc = true
			continue
		}
		if inEsc {
			if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') {
				inEsc = false
			}
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

// Explain keeps the plain grammar: bold section headers, sources muted
// between the meaning and the questions.
func TestLipglossDomainExplainPrintsSources(t *testing.T) {
	var buf bytes.Buffer
	doc := vocab.ConceptAggregate.Doc()
	if len(doc.Sources) == 0 {
		t.Fatal("aggregate cites no source in the meta-model")
	}
	err := ansiRenderer().Render(&buf, cli.DomainExplainReport{Docs: []vocab.ConceptDoc{doc}, Single: true})
	if err != nil {
		t.Fatal(err)
	}
	out := stripANSI(buf.String())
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
}

func TestLipglossDomainMissingNamesTheProjectsDomainFile(t *testing.T) {
	for name, report := range map[string]cli.Report{
		"missing report":  cli.DomainMissingReport{Source: "docs/model.cml"},
		"empty listing":   cli.DomainListReport{Listing: application.DomainListing{Source: "docs/model.cml"}},
		"missing summary": cli.DomainOverviewReport{Overview: application.DomainOverview{Source: "docs/model.cml"}},
	} {
		var buf bytes.Buffer
		if err := ansiRenderer().Render(&buf, report); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		out := stripANSI(buf.String())
		if !strings.Contains(out, "No recorded Ubiquitous Language found at docs/model.cml.\n") {
			t.Errorf("%s: guidance does not name the project's domain file: %q", name, out)
		}
	}
}

func TestLipglossMapServePreservesGrammar(t *testing.T) {
	var buf bytes.Buffer
	err := ansiRenderer().Render(&buf, cli.MapServeReport{URL: "http://127.0.0.1:7380", Project: "clinic", Source: "domain.arclint.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	raw := buf.String()
	if !strings.Contains(raw, "\x1b[") {
		t.Fatalf("expected ANSI styling, got %q", raw)
	}
	want := "Serving the domain of clinic from domain.arclint.yaml at http://127.0.0.1:7380\nOpen the URL in a browser. Ctrl+C stops the server.\n"
	if got := stripANSI(raw); got != want {
		t.Fatalf("words = %q, want %q", got, want)
	}
}

func TestLipglossRuleDetailShowsExtensionWithWhenPresent(t *testing.T) {
	var withBuf bytes.Buffer
	if err := ansiRenderer().Render(&withBuf, cli.RuleDetailReport{Detail: application.RuleDetail{
		Summary: application.RuleSummary{
			ID:          "r1",
			Type:        "extension",
			Proposition: `satisfies extension rule "forbid-packages"`,
			Rationale:   "Keep domain pure.",
			With:        map[string]any{"packages": []any{"os", "net"}},
		},
	}}); err != nil {
		t.Fatal(err)
	}
	withText := stripANSI(withBuf.String())
	if !strings.Contains(withText, "constraint:  satisfies extension rule \"forbid-packages\"\nwith:        packages: [os, net]\nrationale:   Keep domain pure.\n") {
		t.Fatalf("detail with params = %q", withText)
	}

	var emptyBuf bytes.Buffer
	if err := ansiRenderer().Render(&emptyBuf, cli.RuleDetailReport{Detail: application.RuleDetail{
		Summary: application.RuleSummary{
			ID:          "r2",
			Type:        "extension",
			Proposition: `satisfies extension rule "layout-check"`,
		},
	}}); err != nil {
		t.Fatal(err)
	}
	if emptyText := stripANSI(emptyBuf.String()); strings.Contains(emptyText, "with:") {
		t.Fatalf("detail without params should omit with row: %q", emptyText)
	}
}
