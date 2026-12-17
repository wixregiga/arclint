package metaadapter

import (
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/wixregiga/arclint/internal/application"
	"github.com/wixregiga/arclint/internal/domain/vocab"
)

const schemaExamples = "## Classify Example\n```yaml\nitems:\n" +
	"  - {id: lending/Loan, label: Active book loan, context: lending, check: [aggregate_root, entity, value_object], facts: {identity: [true, \"tracked by loan id\"], continuity: [true, \"persists across renewals\"]}, cues: {immutable: [false, \"due date updates\"]}}\n" +
	"  - {id: lending/one-active-loan, context: lending, check: [invariant], facts: {expert_rule: true, observable: true, immediate_exclusivity_required: true}}\n" +
	"  - {id: lending/Loan#boundary, context: lending, check: [aggregate], facts: {cluster: true, one_root: true, atomic_change: true, temporary_reference: true, enforcement: true}}\n" +
	"links:\n  - [lending/one-active-loan, governs_boundary, lending/Loan#boundary]\n  - [lending/one-active-loan, exclusivity_for, lending/Loan#boundary]\n  - [lending/Loan, root_candidate_of, lending/Loan#boundary]\n```\n\n" +
	"## Conflict Encoding\n```yaml\nitems:\n  - id: lending/Copy\n    facts:\n      identity:\n        - [true, \"Stakeholder A: tracked by copy barcode\"]\n        - [false, \"Stakeholder B: interchangeable copies\"]\n```\n\n" +
	"## Define Example\n```yaml\nproject: {name: library, description: Community catalog and lending system.}\nitems:\n" +
	"  - {id: catalog, concept: bounded_context, name: catalog, definition: Bibliographic titles and holdings., evidence: [{source_kind: owner_answer, source: Owner, quote: Catalog manages bibliographic titles., yes: [setting]}, {source_kind: developer_decision, source: Design, quote: Catalog is a separate model boundary., yes: [model_boundary, consistent_terms]}]}\n" +
	"  - {id: lending, concept: bounded_context, name: lending, definition: Member loans and fines., evidence: [{source_kind: owner_answer, source: Owner, quote: Lending manages member loans., yes: [setting]}, {source_kind: developer_decision, source: Design, quote: Lending is its own model boundary., yes: [model_boundary, consistent_terms]}]}\n" +
	"  - {id: lending/Loan, concept: aggregate, context: lending, name: Loan, definition: Active checkout of one copy., identity: LoanID, evidence: [{source_kind: owner_answer, source: Owner, quote: Conflicting checkouts must be blocked immediately., yes: [immediate_exclusivity_required, invariant_boundary]}, {source_kind: developer_decision, source: Design, quote: Loan is the single transactional root., yes: [cluster, one_root, atomic_change, temporary_reference, enforcement]}]}\n" +
	"  - {id: lending/LoanRepository, concept: repository, context: lending, owner: Loan, name: LoanRepository, evidence: [{source_kind: developer_decision, source: Design, quote: Collection-style root store hiding persistence., yes: [root_access, collection, storage_hidden]}]}\n" +
	"  - {id: lending/LoanFactory, concept: factory, context: lending, owner: Loan, name: LoanFactory, evidence: [{source_kind: developer_decision, source: Design, quote: Encapsulates valid Loan creation., yes: [creation_encapsulated, valid_creation]}]}\n" +
	"  - {id: lending/LoanItem, concept: entity, context: lending, owner: Loan, name: LoanItem, definition: Checked-out copy inside a loan., identity: CopyID, evidence: [{source_kind: owner_answer, source: Owner, quote: Each loaned copy is tracked by barcode., yes: [identity, continuity]}]}\n" +
	"  - {id: lending/CallNumber, concept: value_object, context: lending, name: CallNumber, definition: Shelf locator code for holdings., evidence: [{source_kind: owner_answer, source: Owner, quote: Equal by code text with no separate ID., yes: [value_equality, characteristic], no: [identity]}, {source_kind: developer_decision, source: Design, quote: Replaced rather than mutated., yes: [immutable]}]}\n" +
	"  - {id: lending/non-empty-call-number, concept: invariant, context: lending, owner: CallNumber, name: non-empty-call-number, statement: Every CallNumber carries a non-blank classification code., evidence: [{source_kind: owner_answer, source: Owner, quote: Every CallNumber has a non-blank code., yes: [expert_rule, observable]}]}\n" +
	"  - {id: lending/one-active-loan, concept: invariant, context: lending, owner: Loan, name: one-active-loan, statement: One copy has at most one active loan., evidence: [{source_kind: owner_answer, source: Owner, quote: A copy never has two active loans., yes: [expert_rule, observable]}]}\n" +
	"  - {id: lending/LoanReturned, concept: domain_event, context: lending, name: LoanReturned, definition: A borrowed copy was returned., raised_by: Loan, evidence: [{source_kind: owner_answer, source: Owner, quote: Staff care when a copy was returned., yes: [happened, expert_interest]}]}\n" +
	"  - {id: lending/FineCalculator, concept: domain_service, context: lending, name: FineCalculator, definition: Computes overdue fines from policy., evidence: [{source_kind: owner_answer, source: Owner, quote: Decides overdue fines from policy., yes: [business_decision]}, {source_kind: developer_decision, source: Design, quote: Standalone service with no natural owner., yes: [standalone], no: [natural_owner, use_case_flow]}]}\n" +
	"  - {id: lending/zero-fine-on-time, concept: assertion, context: lending, owner: FineCalculator, name: zero-fine-on-time, on: CalculateFine, statement: On-time returns incur zero fine., evidence: [{source_kind: owner_answer, source: Owner, quote: On-time returns always incur zero fine., yes: [expert_rule]}, {source_kind: developer_decision, source: Design, quote: Explicit operation guarantee on CalculateFine., yes: [explicit_guarantee, operation_guarantee]}]}\n" +
	"  - {id: lending/OverduePolicy, concept: specification, context: lending, name: OverduePolicy, definition: Identifies active loans past due date., evidence: [{source_kind: owner_answer, source: Owner, quote: Matches loans past due date., yes: [predicate]}, {source_kind: developer_decision, source: Design, quote: Separate reusable criterion., yes: [separate_criterion]}]}\n" +
	"  - {id: lending/grace-period-days, concept: question, context: lending, name: grace-period-days, text: \"Does a three-day grace period apply before fines accrue?\"}\n" +
	"relations:\n  - {from: catalog, to: lending, kind: conformist, description: Lending adopts catalog titles as published., evidence: [{source_kind: developer_decision, source: Design, quote: Lending adopts catalog titles without translation., yes: [one_relationship, connected, adopts_model], no: [translation, shared_subset, shared_language]}]}\n```\n"

// ValidateFormat checks output format before executing any command side effects.
func (Codec) ValidateFormat(subcmd, format string) error {
	if format == "" || format == "md" || format == "json" || (format == "yaml" && subcmd == "classify") {
		return nil
	}
	allowed := "md, json"
	if subcmd == "classify" {
		allowed = "md, json, yaml"
	}
	return fmt.Errorf("unknown format %q for meta %s (%s)", format, subcmd, allowed)
}

// WriteSchema writes the executable black-box schema in md or json.
func (Codec) WriteSchema(w io.Writer, doc application.SchemaDocument, format string) error {
	return render(w, doc, format, false, func(b *strings.Builder) {
		if len(doc.LinkKinds) == 0 && len(doc.ConceptsDetail) > 0 {
			b.WriteString("# ArcLint Meta Concept Schema\n\n")
			for _, spec := range doc.ConceptsDetail {
				fmt.Fprintf(b, "## `%s` (`%s`)\n", spec.Key, spec.ArclintKind)
				if spec.Summary != "" {
					fmt.Fprintf(b, "%s\n", spec.Summary)
				}
				writeTagList(b, "Tests", spec.Tests)
				writeTagList(b, "Any of", spec.AnyOf)
				writeTagList(b, "Discuss", spec.Discuss)
				writeTagList(b, "Incompatible", spec.Incompatible)
				writeTagList(b, "Specializes", spec.Specializes)
				writeTagList(b, "Can realize", spec.CanRealize)
				writeTagList(b, "Can contain", spec.CanContain)
				b.WriteByte('\n')
			}
			writePredicatesMD(b, doc.Predicates)
			return
		}
		audiences := strings.Join(vocab.Audiences(), "|")
		fmt.Fprintf(b, "# ArcLint Meta Contract\n\nCommands: `meta schema [--concepts <csv>]`, `meta discover [--terms <csv>] [--claims <csv>] [--context <name>] [--level 1..4]`, `meta evaluate [file|-] [--audience %s] [--expected-revision <rev>]`, `meta classify [file|-] [--compact] [--audience %s] [--all] [--no-rank] [--stream]`, `meta intake [--classify] [--all]`, `meta define [file|-] [--dry-run|--apply] [--expected-revision <rev>] [--digest <hash>]` (`--format md|json`, plus `yaml` on classify).\n\n%s\n", audiences, audiences, schemaExamples)
		writeRequiredFieldsMD(b)
		b.WriteString("\n## Link Kinds (from canonical transfer rules)\n")
		for _, k := range slices.Sorted(maps.Keys(doc.LinkKinds)) {
			fmt.Fprintf(b, "- `%s`: %s\n", k, strings.Join(doc.LinkKinds[k], "; "))
		}
		groups := map[string][]string{}
		for _, key := range doc.Concepts {
			kind := application.ArclintKind(key)
			switch {
			case kind == vocab.RecordingKindNotRecorded:
				groups["excl"] = append(groups["excl"], "`"+key+"`")
			case strings.HasPrefix(kind, "aggregate."):
				groups["prop"] = append(groups["prop"], "`"+key+"`->`"+kind+"`")
			case strings.HasPrefix(kind, "relation."):
				groups["rel"] = append(groups["rel"], "`"+key+"`")
			default:
				groups["rec"] = append(groups["rec"], "`"+key+"`")
			}
		}
		fmt.Fprintf(b, "\n## Concepts -> arclint_kind\n- Recordable: %s\n- Aggregate props: %s\n- Relations (`relation.<kind>`): %s\n- Not recorded: %s\n\n",
			strings.Join(groups["rec"], ", "), strings.Join(groups["prop"], ", "), strings.Join(groups["rel"], ", "), strings.Join(groups["excl"], ", "))
		writePredicatesMD(b, doc.Predicates)
	})
}

func writeTagList(b *strings.Builder, label string, items []string) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(b, "- %s: `%s`\n", label, strings.Join(items, "`, `"))
}

func writeRequiredFieldsMD(b *strings.Builder) {
	model := vocab.DDD()
	b.WriteString("## Required Fields (meta define)\n")
	for _, term := range model.DefineOrder {
		if term == "aggregate_root" {
			continue
		}
		if term == "repository" || term == "factory" {
			fmt.Fprintf(b, "- `%s`: `context`, `owner` (aggregate), `name`\n", term)
			continue
		}
		block, ok := model.Block(term)
		if !ok {
			continue
		}
		var req []string
		if term != "bounded_context" {
			req = append(req, "`context`")
		}
		if term == "entity" || term == "invariant" || term == "assertion" {
			req = append(req, "`owner`")
		}
		for _, prop := range block.Records.Properties {
			if !prop.Required {
				continue
			}
			name := prop.Name
			if name == "key" {
				name = "name"
			}
			req = append(req, "`"+name+"`")
		}
		if len(req) > 0 {
			fmt.Fprintf(b, "- `%s`: %s\n", term, strings.Join(req, ", "))
		}
	}
	if rel, ok := model.Block("context_relation"); ok {
		var req []string
		for _, prop := range rel.Records.Properties {
			if prop.Required {
				req = append(req, "`"+prop.Name+"`")
			}
		}
		req = append(req, "`evidence`")
		fmt.Fprintf(b, "- `relations[]`: %s\n", strings.Join(req, ", "))
	}
}

func writePredicatesMD(b *strings.Builder, predicates []application.SchemaPredicate) {
	b.WriteString("## Predicates (`[P]` problem_space, `[S]` solution_space)\n")
	byRole := map[string][]string{}
	for _, p := range predicates {
		sp := "P"
		if p.Space == "solution_space" {
			sp = "S"
		}
		byRole[p.Participant] = append(byRole[p.Participant], fmt.Sprintf("`%s`[%s] %s", p.Key, sp, p.Prompt))
	}
	for _, role := range vocab.DDD().Participants {
		if len(byRole[role]) > 0 {
			fmt.Fprintf(b, "**%s:** %s\n\n", role, strings.Join(byRole[role], "; "))
		}
	}
}

// WriteDiscover writes a discovery result in md or json.
func (Codec) WriteDiscover(w io.Writer, res application.DiscoverResult, format string) error {
	return render(w, res, format, false, func(b *strings.Builder) {
		fmt.Fprintf(b, "# Domain Discover: `%s`\n\n- Revision: `%s`\n", res.Source, res.Revision)
		if len(res.Contexts) > 0 {
			fmt.Fprintf(b, "- Contexts: `%s`\n", strings.Join(res.Contexts, "`, `"))
		}
		for _, h := range res.Homonyms {
			fmt.Fprintf(b, "- **Homonym** `%s`: contexts `%s`\n", h.Term, strings.Join(h.Contexts, "`, `"))
		}
		if len(res.Matches) > 0 {
			b.WriteString("\n## Matches\n")
			for _, m := range res.Matches {
				fmt.Fprintf(b, "- `%s/%s` (`%s`, %s)", m.Context, m.Name, m.Concept, m.MatchKind)
				if m.Definition != "" {
					fmt.Fprintf(b, ": %s", m.Definition)
				} else if m.Statement != "" {
					fmt.Fprintf(b, ": %s", m.Statement)
				}
				b.WriteByte('\n')
				if len(m.RelatedRefs) > 0 {
					fmt.Fprintf(b, "  - Related: `%s`\n", strings.Join(m.RelatedRefs, "`, `"))
				}
			}
		}
		if len(res.Concepts) > 0 {
			b.WriteString("\n## Scoped Concepts\n")
			for _, spec := range res.Concepts {
				fmt.Fprintf(b, "### `%s` (`%s`)\n", spec.Key, spec.ArclintKind)
				if spec.Summary != "" {
					fmt.Fprintf(b, "%s\n", spec.Summary)
				}
				writeTagList(b, "Tests", spec.Tests)
				writeTagList(b, "Any of", spec.AnyOf)
				writeTagList(b, "Discuss", spec.Discuss)
				writeTagList(b, "Incompatible", spec.Incompatible)
				writeTagList(b, "Specializes", spec.Specializes)
				writeTagList(b, "Can realize", spec.CanRealize)
				writeTagList(b, "Can contain", spec.CanContain)
			}
		}
		if len(res.Predicates) > 0 {
			b.WriteByte('\n')
			writePredicatesMD(b, res.Predicates)
		}
		if res.NextAction != "" {
			fmt.Fprintf(b, "\n**Next:** %s\n", res.NextAction)
		}
	})
}

// WriteEvaluate writes an evaluation result in md or json.
func (Codec) WriteEvaluate(w io.Writer, res application.EvaluateResult, format string) error {
	return render(w, res, format, false, func(b *strings.Builder) {
		fmt.Fprintf(b, "# Domain Evaluate (`%s`): `%s`\n\n- Revision: `%s`\n", res.Status, res.Source, res.Revision)
		for _, e := range res.Errors {
			fmt.Fprintf(b, "- Error: %s\n", e)
		}
		for _, h := range res.Homonyms {
			fmt.Fprintf(b, "- **Homonym** `%s`: contexts `%s`\n", h.Term, strings.Join(h.Contexts, "`, `"))
		}
		if len(res.CanonicalClaims) > 0 {
			fmt.Fprintf(b, "- Canonical claims: `%s`\n", strings.Join(res.CanonicalClaims, "`, `"))
		}
		for _, it := range res.Items {
			fmt.Fprintf(b, "\n## `%s` (`%s`)\n", it.ID, it.ModelStatus)
			writeConflicts(b, "- **Conflict**", it.Conflicts)
			if len(it.Verdicts) > 0 {
				b.WriteString("\n| Concept | Status | Action | Kind | Details |\n|---|---|---|---|---|\n")
				for _, v := range it.Verdicts {
					fmt.Fprintf(b, "| `%s` | **%s** | `%s` | `%s` | %s |\n", v.Concept, v.Status, v.Action, v.ArclintKind, verdictDetails(v))
				}
			}
		}
		if len(res.Questions) > 0 {
			b.WriteString("\n## Questions\n")
			for i, q := range res.Questions {
				targets := make([]string, len(q.Targets))
				for j, t := range q.Targets {
					targets[j] = fmt.Sprintf("%s#%d(%.3g)", t.ID, t.Rank, t.Score)
				}
				fmt.Fprintf(b, "%d. `%s` [%s/%s] (%s): %s\n", i+1, q.Key, q.Participant, q.Space, strings.Join(targets, ", "), q.Prompt)
			}
		}
		if res.Impact != nil {
			b.WriteString("\n## Impact Preview\n")
			if len(res.Impact.Diff.Created) > 0 {
				fmt.Fprintf(b, "- Created: %s\n", strings.Join(res.Impact.Diff.Created, ", "))
			}
			if len(res.Impact.Diff.Updated) > 0 {
				fmt.Fprintf(b, "- Updated: %s\n", strings.Join(res.Impact.Diff.Updated, ", "))
			}
			if len(res.Impact.Diff.Removed) > 0 {
				fmt.Fprintf(b, "- Removed: %s\n", strings.Join(res.Impact.Diff.Removed, ", "))
			}
			if len(res.Impact.AffectedRefs) > 0 {
				fmt.Fprintf(b, "- Affected: %s\n", strings.Join(res.Impact.AffectedRefs, ", "))
			}
			for _, e := range res.Impact.Errors {
				fmt.Fprintf(b, "- Error: %s\n", e)
			}
		}
		if res.DefineRequest != nil {
			fmt.Fprintf(b, "\n- Ready digest: `%s`\n", res.DefineRequest.Digest)
		}
		if res.NextAction != "" {
			fmt.Fprintf(b, "\n**Next:** %s\n", res.NextAction)
		}
	})
}

// WriteReport writes a classification report in md, json, or yaml.
func (Codec) WriteReport(w io.Writer, rep application.ClassificationReport, format string, compactJSON bool) error {
	return render(w, rep, format, compactJSON, func(b *strings.Builder) { formatReportMD(b, rep) })
}

// WriteIntake writes an intake result in md or json.
func (Codec) WriteIntake(w io.Writer, res application.IntakeResult, format string) error {
	return render(w, res, format, false, func(b *strings.Builder) {
		if !res.Found {
			fmt.Fprintf(b, "No domain recording found at `%s`.\n", res.Source)
			return
		}
		if res.Report != nil {
			formatReportMD(b, *res.Report)
		} else {
			fmt.Fprintf(b, "# Domain Intake: `%s` (%d items, %d links, %d open questions)\n\n", res.Source, len(res.Batch.Items), len(res.Batch.Links), len(res.OpenQuestions))
			for _, it := range res.Batch.Items {
				fmt.Fprintf(b, "- `%s` (`%s`): %s\n", it.ID, it.Context, strings.Join(it.Check, ", "))
			}
		}
		if len(res.OpenQuestions) > 0 {
			b.WriteString("\n## Open Questions\n")
			for _, q := range res.OpenQuestions {
				fmt.Fprintf(b, "- `%s/%s`: %s\n", q.Context, q.Key, q.Text)
			}
		}
	})
}

// WriteDefine writes a define dry-run or apply result in md or json.
func (Codec) WriteDefine(w io.Writer, res application.DefineResult, format string) error {
	return render(w, res, format, false, func(b *strings.Builder) {
		mode := "Dry-Run"
		if res.Applied {
			mode = "Applied"
		}
		fmt.Fprintf(b, "# Meta Define (%s): `%s`\n\n", mode, res.Source)
		if res.Revision != "" {
			fmt.Fprintf(b, "- Revision: `%s`\n", res.Revision)
		}
		if res.Digest != "" {
			fmt.Fprintf(b, "- Digest: `%s`\n", res.Digest)
		}
		if res.Diff != nil && !res.Diff.Empty() {
			if len(res.Diff.Created) > 0 {
				fmt.Fprintf(b, "- Created: %s\n", strings.Join(res.Diff.Created, ", "))
			}
			if len(res.Diff.Updated) > 0 {
				fmt.Fprintf(b, "- Updated: %s\n", strings.Join(res.Diff.Updated, ", "))
			}
			if len(res.Diff.Removed) > 0 {
				fmt.Fprintf(b, "- Removed: %s\n", strings.Join(res.Diff.Removed, ", "))
			}
			for _, ch := range res.Diff.Changes {
				fmt.Fprintf(b, "  - `%s.%s`: %q -> %q\n", ch.Path, ch.Field, ch.Before, ch.After)
			}
		}
		for _, r := range res.Refusals {
			fmt.Fprintf(b, "- Refused `%s` as `%s` (**%s**): %s\n", r.ID, r.Concept, r.Status, r.Reason)
			if len(r.Missing) > 0 {
				fmt.Fprintf(b, "  - Missing: %s\n", strings.Join(r.Missing, ", "))
			}
			writeConflicts(b, "  - Conflict", r.Conflicts)
			if len(r.NextQuestions) > 0 {
				q := r.NextQuestions[0]
				fmt.Fprintf(b, "  - Next: `%s` [%s/%s]: %s\n", q.Key, q.Participant, q.Space, q.Prompt)
			}
		}
		for _, e := range res.Errors {
			fmt.Fprintf(b, "- Error: %s\n", e)
		}
		for _, p := range res.Planned {
			kind := string(p.Concept)
			if kind == "" {
				kind = p.Target
			}
			fmt.Fprintf(b, "- %s %s `%s`\n", p.Outcome, kind, p.Name)
		}
	})
}

func writeConflicts(b *strings.Builder, prefix string, list []application.ConflictQuote) {
	for _, cf := range list {
		fmt.Fprintf(b, "%s `%s`: yes=[%s] vs no=[%s]\n", prefix, cf.Predicate, strings.Join(cf.YesSources, "; "), strings.Join(cf.NoSources, "; "))
	}
}

func formatReportMD(b *strings.Builder, rep application.ClassificationReport) {
	b.WriteString("# Meta Classification Report\n\n")
	for _, it := range rep.Items {
		fmt.Fprintf(b, "## `%s`", it.ID)
		if it.Context != "" {
			fmt.Fprintf(b, " (`%s`)", it.Context)
		}
		if it.Label != "" {
			fmt.Fprintf(b, ": %s", it.Label)
		}
		b.WriteByte('\n')
		writeConflicts(b, "- **Conflict**", it.Conflicts)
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
			for i, q := range it.NextQuestions {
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
	add("", v.Reasons)
	add("conflict: ", v.Conflicts)
	add("missing: ", v.Missing)
	add("review: ", v.Review)
	for _, pv := range []struct {
		p  string
		xs []application.PredVal
	}{{"prove: ", v.ToProve}, {"refute: ", v.ToRefute}} {
		if len(pv.xs) > 0 {
			s := make([]string, len(pv.xs))
			for i, x := range pv.xs {
				s[i] = fmt.Sprintf("`%s=%s`", x.Predicate, x.Value)
			}
			parts = append(parts, pv.p+strings.Join(s, ", "))
		}
	}
	if len(v.Why) > 0 {
		w := make([]string, len(v.Why))
		for i, e := range v.Why {
			w[i] = fmt.Sprintf("%s=%s(%s)", e.Predicate, e.Value, e.Rule)
		}
		parts = append(parts, "why: "+strings.Join(w, ", "))
	}
	if len(parts) == 0 {
		return "-"
	}
	return strings.Join(parts, "; ")
}

func render(w io.Writer, v any, format string, compactJSON bool, md func(*strings.Builder)) error {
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
