package lipgloss

import (
	"fmt"
	"strings"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/delivery/cli/adapters/report/internal/out"
	"github.com/wixregiga/arclint/internal/domain/rule"
)

func writeRuleRows(p *out.Printer, th Theme, rows []application.RuleSummary) {
	for _, row := range rows {
		marker := ""
		if row.Disabled {
			marker = th.Muted.Render(fmt.Sprintf("  (disabled: %s)", row.DisabledReason))
		}
		provenance := ""
		switch {
		case row.Provenance != "":
			provenance = th.Muted.Render("  from " + row.Provenance)
		case row.BuiltIn:
			provenance = th.Muted.Render("  " + row.Origin)
		}
		meta := th.Muted.Render("[") +
			th.Muted.Render(row.Type+"/") +
			th.severity(row.Severity).Render(row.Severity) +
			th.Muted.Render("/"+row.AssuranceLabel+"]")
		p.Printf("%s  %s  %s%s%s\n", th.Muted.Render(row.ID), meta, row.Text(), provenance, marker)
	}
}

func writeRuleDetail(p *out.Printer, th Theme, d application.RuleDetail) {
	write := func(name, value string) {
		if value == "" {
			return
		}
		label := fmt.Sprintf("%-12s", name+":")
		p.Printf("%s %s\n", th.Bold.Render(label), value)
	}
	write("id", th.Muted.Render(d.Summary.ID))
	write("type", d.Summary.Type)
	if d.Summary.Severity != "" {
		label := fmt.Sprintf("%-12s", "severity:")
		p.Printf("%s %s\n", th.Bold.Render(label), th.severity(d.Summary.Severity).Render(d.Summary.Severity))
	}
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
	write("provenance", th.Muted.Render(d.Summary.Provenance))
	if d.Summary.BuiltIn {
		write("origin", th.Muted.Render(d.Summary.Origin+"; adopt it with an override under its id"))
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
}

func writeRuleTestResults(p *out.Printer, th Theme, run application.RuleTestRun) {
	results := run.Results
	if len(results) == 0 {
		p.Println(th.Muted.Render("no rule tests under .arclint/tests"))
	}
	passed := 0
	for _, r := range results {
		if r.Passed() {
			passed++
			p.Printf("%s   %s (%s)\n", th.OK.Render("ok"), r.Name, th.Muted.Render(r.RuleID))
			continue
		}
		p.Printf("%s %s (%s)\n", th.Fail.Render("FAIL"), r.Name, th.Muted.Render(r.RuleID))
		if r.Err != "" {
			p.Printf("  %s: %s\n", th.Error.Render("error"), r.Err)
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
		p.Println(th.Fail.Render(out.WithoutFailingCaseHeading))
		for _, id := range run.WithoutFailingCase {
			p.Printf("  %s\n", id)
		}
	}
	if len(results) == 0 && len(run.WithoutFailingCase) == 0 {
		return
	}
	failed := len(results) - passed
	passTok := th.OK.Render(itoa(passed))
	failTok := itoa(failed)
	if failed > 0 {
		failTok = th.Error.Render(failTok)
	} else {
		failTok = th.Muted.Render(failTok)
	}
	p.Printf("%s passed · %s failed", passTok, failTok)
	if n := len(run.WithoutFailingCase); n > 0 {
		p.Printf(" · %s content rule(s) without a failing case", th.Error.Render(itoa(n)))
	}
	p.Println()
}

func writeExpectEntry(p *out.Printer, kind rule.FindingKind, path string, line int, message string) {
	p.Printf("    - kind: %s\n      path: %s\n", kind, path)
	if line > 0 {
		p.Printf("      line: %d\n", line)
	}
	p.Printf("      message: %q\n", message)
}
