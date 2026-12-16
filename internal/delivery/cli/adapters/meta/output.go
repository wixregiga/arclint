package metaadapter

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/wixregiga/arclint/internal/application"
)

// WriteSchema writes the compact black-box schema (<2k tokens) in md or json.
func (Codec) WriteSchema(w io.Writer, doc application.SchemaDocument, format string) error {
	return render(w, doc, format, false, false, func(b *strings.Builder) {
		b.WriteString("# ArcLint Meta Contract\n\nCommands: `meta schema [--format md|json]`, `meta classify [file|-] [--format md|json|yaml] [--all] [--no-rank] [--stream]`, `meta intake [--classify] [--format md|json]`, `meta define [file|-] [--dry-run|--apply] [--format md|json]`.\n\n")
		b.WriteString("## Input (JSON/YAML)\n```yaml\nitems:\n  - id: Invoice\n    context: billing\n    check: [entity, value_object]\n    facts: {identity: [true, \"tracked by id\"], observable: [[true, \"A\"], [false, \"B\"]]}\n    cues: {continuity: [true, \"status changes\"]}\nlinks: [[rule_id, governs_boundary, agg_id]]\n```\nFacts: `bool`, `[bool, \"quote\"]`, `[[true, \"A\"], [false, \"B\"]]`, or `[[pred, \"yes\"|\"no\", \"quote\"]]`. Links: `[from, kind, to]` or `{from, kind, to}`.\n\n## Link Kinds\n")
		for _, lk := range doc.LinkKinds {
			fmt.Fprintf(b, "- `%s`: %s\n", lk.Kind, lk.Description)
		}
		var rec, prop, rel, excl []string
		for _, c := range doc.Concepts {
			switch {
			case c.ArclintKind == "not_recorded":
				excl = append(excl, "`"+c.Key+"`")
			case strings.HasPrefix(c.ArclintKind, "aggregate."):
				prop = append(prop, "`"+c.Key+"`->`"+c.ArclintKind+"`")
			case strings.HasPrefix(c.ArclintKind, "relation."):
				rel = append(rel, "`"+c.Key+"`")
			default:
				rec = append(rec, "`"+c.Key+"`")
			}
		}
		fmt.Fprintf(b, "\n## Concepts -> arclint_kind\n- Recordable: %s\n- Aggregate props: %s\n- Relations (`relation.<kind>`): %s\n- Not recorded: %s\n\n## Predicates (`[P]` problem_space, `[S]` solution_space)\n",
			strings.Join(rec, ", "), strings.Join(prop, ", "), strings.Join(rel, ", "), strings.Join(excl, ", "))
		for _, role := range []string{"domain_expert", "team", "developer"} {
			var parts []string
			for _, p := range doc.Predicates {
				if p.Participant != role {
					continue
				}
				sp := "P"
				if p.Space == "solution_space" {
					sp = "S"
				}
				parts = append(parts, fmt.Sprintf("`%s`[%s] %s", p.Key, sp, trimPrompt(p.Prompt)))
			}
			fmt.Fprintf(b, "**%s:** %s\n\n", role, strings.Join(parts, "; "))
		}
	})
}

func trimPrompt(s string) string {
	s = strings.TrimSuffix(strings.TrimSpace(s), "?")
	for _, pfx := range []string{"Does this ", "Is this ", "Does the ", "Is the ", "Do ", "Are "} {
		if strings.HasPrefix(s, pfx) {
			return strings.TrimPrefix(s, pfx)
		}
	}
	return s
}

// WriteReport writes a classification report in md, json, or yaml.
func (Codec) WriteReport(w io.Writer, rep application.ClassificationReport, format string, compactJSON bool) error {
	return render(w, rep, format, true, compactJSON, func(b *strings.Builder) { formatReportMD(b, rep) })
}

// WriteIntake writes an intake result in md or json.
func (Codec) WriteIntake(w io.Writer, res application.IntakeResult, format string) error {
	return render(w, res, format, false, false, func(b *strings.Builder) {
		if !res.Found {
			fmt.Fprintf(b, "No domain recording found at `%s`.\n", res.Source)
			return
		}
		if res.Report != nil {
			formatReportMD(b, *res.Report)
			return
		}
		fmt.Fprintf(b, "# Domain Intake: `%s` (%d items, %d links)\n\n", res.Source, len(res.Batch.Items), len(res.Batch.Links))
		for _, it := range res.Batch.Items {
			fmt.Fprintf(b, "- `%s` (`%s`): %s\n", it.ID, it.Context, strings.Join(it.Check, ", "))
		}
	})
}

// WriteDefine writes a define dry-run or apply result in md or json.
func (Codec) WriteDefine(w io.Writer, res application.DefineResult, format string) error {
	return render(w, res, format, false, false, func(b *strings.Builder) {
		mode := "Dry-Run"
		if res.Applied {
			mode = "Applied"
		}
		fmt.Fprintf(b, "# Meta Define (%s): `%s`\n\n", mode, res.Source)
		for _, r := range res.Refusals {
			fmt.Fprintf(b, "- Refused `%s` as `%s` (**%s**): %s\n", r.ID, r.Concept, r.Status, r.Reason)
			if len(r.Missing) > 0 {
				fmt.Fprintf(b, "  - Missing: %s\n", strings.Join(r.Missing, ", "))
			}
			for _, cf := range r.Conflicts {
				fmt.Fprintf(b, "  - Conflict `%s`: yes=[%s] vs no=[%s]\n", cf.Predicate, strings.Join(cf.YesSources, "; "), strings.Join(cf.NoSources, "; "))
			}
			if len(r.NextQuestions) > 0 {
				q := r.NextQuestions[0]
				fmt.Fprintf(b, "  - Next: `%s` [%s/%s]: %s\n", q.Key, q.Participant, q.Space, q.Prompt)
			}
		}
		for _, e := range res.Errors {
			fmt.Fprintf(b, "- Error: %s\n", e)
		}
		for _, p := range res.Planned {
			fmt.Fprintf(b, "- %s %s `%s`\n", p.Outcome, pickStr(string(p.Concept), p.Target), p.Name)
		}
	})
}

func formatReportMD(b *strings.Builder, rep application.ClassificationReport) {
	b.WriteString("# Meta Classification Report\n\n")
	for _, it := range rep.Items {
		fmt.Fprintf(b, "## `%s`", it.ID)
		if it.Context != "" {
			fmt.Fprintf(b, " (`%s`)", it.Context)
		}
		b.WriteByte('\n')
		for _, cf := range it.Conflicts {
			fmt.Fprintf(b, "- **Conflict** `%s`: yes=[%s] vs no=[%s]\n", cf.Predicate, strings.Join(cf.YesSources, "; "), strings.Join(cf.NoSources, "; "))
		}
		for _, d := range it.DerivedFacts {
			fmt.Fprintf(b, "- **Derived:** `%s=%s` via `%s` from `%s`\n", d.Predicate, d.Value, d.RuleID, d.Source)
		}
		for _, sp := range it.Splits {
			fmt.Fprintf(b, "- **Split:** `%s` vs `%s`\n", sp[0], sp[1])
		}
		for _, warn := range it.LinkWarnings {
			fmt.Fprintf(b, "- **Link warning:** %s\n", warn)
		}
		if len(it.Verdicts) > 0 {
			b.WriteString("\n| Concept | Status | Action | Kind | Details |\n|---|---|---|---|---|\n")
			for _, v := range it.Verdicts {
				fmt.Fprintf(b, "| `%s` | **%s** | `%s` | `%s` | %s |\n", v.Concept, v.Status, v.Action, v.ArclintKind, verdictDetails(v))
			}
		}
		if len(it.NextQuestions) > 0 {
			b.WriteString("\n**Next questions:**\n")
			for i, q := range it.NextQuestions[:min(3, len(it.NextQuestions))] {
				fmt.Fprintf(b, "%d. `%s` [%s/%s] (score `%.3g`): %s\n", i+1, q.Key, q.Participant, q.Space, q.Score, q.Prompt)
			}
		}
		b.WriteByte('\n')
	}
}

func verdictDetails(v application.ConceptVerdict) string {
	var parts []string
	add := func(pfx string, xs []string) {
		if len(xs) > 0 {
			parts = append(parts, pfx+strings.Join(xs, ", "))
		}
	}
	add("specializes ", v.Specializes)
	add("realizes ", v.Realizes)
	if v.Reason != "" {
		parts = append(parts, v.Reason)
	}
	for _, r := range v.Reasons {
		parts = append(parts, r.Predicate+": "+r.Message)
	}
	add("conflict: ", v.Conflicts)
	add("missing: ", v.Missing)
	add("review: ", v.Review)
	for _, pv := range []struct {
		p  string
		xs []application.PredVal
	}{{"prove: ", v.ToProve}, {"refute: ", v.ToRefute}} {
		if len(pv.xs) == 0 {
			continue
		}
		s := make([]string, len(pv.xs))
		for i, x := range pv.xs {
			s[i] = fmt.Sprintf("`%s=%s`", x.Predicate, x.Value)
		}
		parts = append(parts, pv.p+strings.Join(s, ", "))
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, "; ")
}

func render(w io.Writer, v any, format string, allowYAML, compactJSON bool, md func(*strings.Builder)) error {
	var out []byte
	var err error
	switch format {
	case "json":
		if compactJSON {
			out, err = json.Marshal(v)
		} else {
			out, err = json.MarshalIndent(v, "", "  ")
		}
		out = append(out, '\n')
	case "yaml":
		if !allowYAML {
			return fmt.Errorf("unknown format %q (md, json)", format)
		}
		var generic any
		if out, err = json.Marshal(v); err == nil {
			_ = json.Unmarshal(out, &generic)
			out, err = yaml.Marshal(generic)
		}
	case "md", "":
		var b strings.Builder
		md(&b)
		out = []byte(b.String())
	default:
		return fmt.Errorf("unknown format %q", format)
	}
	if err != nil {
		return fmt.Errorf("encode %s: %w", format, err)
	}
	if _, err := w.Write(out); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}
