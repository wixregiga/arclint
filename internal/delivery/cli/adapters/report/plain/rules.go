package plain

import (
	"fmt"
	"io"
	"strings"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/delivery/cli/adapters/report/internal/out"
	"github.com/wixregiga/arclint/internal/domain/rule"
)

func writeRuleRows(w io.Writer, rows []application.RuleSummary) error {
	p := &out.Printer{W: w}
	for _, row := range rows {
		marker := ""
		if row.Disabled {
			marker = fmt.Sprintf("  (disabled: %s)", row.DisabledReason)
		}
		p.Printf("%s  [%s/%s/%s]  %s%s%s\n",
			row.ID, row.Type, row.Severity, row.AssuranceLabel, row.Text(), ruleOrigin(row), marker)
	}
	return p.Err
}

// ruleOrigin is the listing's note on where a Rule comes from when it
// is not the repository's own: the Pattern that distributed it, or the
// meta-model arclint composes it from.
func ruleOrigin(row application.RuleSummary) string {
	switch {
	case row.Provenance != "":
		return "  from " + row.Provenance
	case row.BuiltIn:
		return "  " + row.Origin
	}
	return ""
}

func writeRuleDetail(w io.Writer, d application.RuleDetail) error {
	p := &out.Printer{W: w}
	write := func(name, value string) {
		if value != "" {
			p.Printf("%-12s %s\n", name+":", value)
		}
	}
	write("id", d.Summary.ID)
	write("type", d.Summary.Type)
	write("severity", d.Summary.Severity)
	write("constraint", d.Summary.Proposition)
	write("with", d.Summary.FormatWith())
	write("rationale", d.Summary.Rationale)
	if d.EntireRepository {
		write("applies to", "the entire repository")
	} else {
		write("zones", strings.Join(d.Zones, ", "))
		write("files", strings.Join(d.Files, ", "))
	}
	write("time limit", d.TimeLimit)
	write("evidence", d.Evidence)
	write("assurance", d.Summary.AssuranceLabel)
	if d.Summary.Severity == "error" {
		write("when violated", "fails the gate")
	} else {
		write("when violated", fmt.Sprintf("reported as %s without failing the gate", d.Summary.Severity))
	}
	write("languages", strings.Join(d.Languages, ", "))
	write("facts", strings.Join(d.Facts, ", "))
	write("limitations", strings.Join(d.Limitations, "; "))
	write("provenance", d.Summary.Provenance)
	if d.Summary.BuiltIn {
		write("origin", d.Summary.Origin+"; adopt it with an override under its id")
	}
	for _, e := range d.Exclusions {
		write("excluded", fmt.Sprintf("%s (%s)", strings.Join(e.Selectors, ", "), e.Reason))
	}
	for _, s := range d.Suppressions {
		write("suppressed", fmt.Sprintf("%s (%s)", strings.Join(s.Selectors, ", "), s.Reason))
	}
	if d.Summary.Disabled {
		write("disabled", d.Summary.DisabledReason)
	}
	p.Printf("\n%s", d.Schema)
	return p.Err
}

func writeRuleTestResults(w io.Writer, run application.RuleTestRun) error {
	p := &out.Printer{W: w}
	results := run.Results
	if len(results) == 0 {
		p.Println("no rule tests under .arclint/tests")
	}
	passed := 0
	for _, r := range results {
		if r.Passed() {
			passed++
			p.Printf("ok   %s (%s)\n", r.Name, r.RuleID)
			continue
		}
		p.Printf("FAIL %s (%s)\n", r.Name, r.RuleID)
		if r.Err != "" {
			p.Printf("  error: %s\n", r.Err)
		}
		if len(r.Unexpected) > 0 {
			p.Println("  unexpected findings (add intended ones to expect):")
			for _, f := range r.Unexpected {
				writeExpectEntry(p, f.Kind, f.Path, f.Line, f.Message)
			}
		}
		if len(r.Missing) > 0 {
			p.Println("  expected findings that never occurred:")
			for _, e := range r.Missing {
				writeExpectEntry(p, e.Kind, e.Path, e.Line, e.Message)
			}
		}
	}
	if len(run.WithoutFailingCase) > 0 {
		p.Println(out.WithoutFailingCaseHeading)
		for _, id := range run.WithoutFailingCase {
			p.Printf("  %s\n", id)
		}
	}
	if len(results) == 0 && len(run.WithoutFailingCase) == 0 {
		return p.Err
	}
	p.Printf("%d passed · %d failed", passed, len(results)-passed)
	if n := len(run.WithoutFailingCase); n > 0 {
		p.Printf(" · %d content rule(s) without a failing case", n)
	}
	p.Println()
	return p.Err
}

func writeExpectEntry(p *out.Printer, kind rule.FindingKind, path string, line int, message string) {
	p.Printf("    - kind: %s\n      path: %s\n", kind, path)
	if line > 0 {
		p.Printf("      line: %d\n", line)
	}
	p.Printf("      message: %q\n", message)
}
