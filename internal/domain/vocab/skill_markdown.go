package vocab

import (
	"strconv"
	"strings"
)

func SkillMarkdown() string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("name: ")
	b.WriteString(SkillName)
	b.WriteString("\n")
	b.WriteString("description: ")
	b.WriteString(SkillDescription)
	b.WriteString("\n")
	b.WriteString("---\n\n")
	b.WriteString("# ")
	b.WriteString(SkillTitle)
	b.WriteString("\n\n")
	b.WriteString(SkillIntro)
	b.WriteString("\n\n")
	b.WriteString("## Hard Gates\n\n")
	b.WriteString("- Never hand-edit `domain.arclint.yaml` or `domain.arclint.cml`; write only through `domain_define` / `domain_remove` or `arclint domain define` / `remove`.\n")
	b.WriteString("- Never guess tactical DDD kinds or read solver internals; evaluate sourced evidence through the workbench.\n")
	b.WriteString("- Never use DDD or engineering jargon with the owner; never ask the owner for developer or solution-space choices.\n")
	b.WriteString("- Never record an unapproved rule, and never write business rules as authority in READMEs, plans, comments, or spec prose; point to the domain key.\n")
	b.WriteString("- Fail first before implementing: land approved rules, extensions, domain entries, and failing verifying tests first.\n\n")
	b.WriteString("## Workbench (MCP First, CLI Fallback)\n\n")
	b.WriteString("| Step | MCP Tool | CLI Equivalent | Key Inputs | Key Outputs |\n")
	b.WriteString("|---|---|---|---|---|\n")
	b.WriteString("| 1. Discover | `domain_discover` | `arclint domain discover --terms <csv> --claims <csv> --format json` | `terms[]`, `claims[]`, optional `context`, `level` (1..4) | `revision`, `matches[]`, `homonyms[]`, scoped `concepts[]`, scoped `predicates[]`, `suggested_items[]` |\n")
	b.WriteString("| 2. Evaluate | `domain_evaluate` | `arclint domain evaluate - --format json` | `expected_revision`, optional `intent`, `audience`, `items[]`, `project`, `links` | `status`, `items[]`, grouped `questions[]`, `impact` (`diff`, `affected_refs`, `errors`), copy-ready `define_request` |\n")
	b.WriteString("| 3. Define | `domain_define` | `arclint domain define - --apply --format json` | Exact `define_request` (`expected_revision`, `digest`, `items[]`, optional `project`/`links`) | `status`, `applied`, new `revision`, `diff` |\n")
	b.WriteString("| 4. Remove | `domain_remove` | `arclint domain remove <concept> <name>` | `expected_revision`, `concept`, target (`context`/`owner`/`name` or `from`/`to`) | `status`, `removed`, new `revision`, `diff` |\n\n")
	b.WriteString("## Phase Routing\n\n")
	b.WriteString("Load only the reference file needed for your current phase:\n\n")
	b.WriteString("| When you need to... | Load |\n")
	b.WriteString("|---|---|\n")
	b.WriteString("| Clarify requirements, run plain-English owner interview rounds, or persist `questions.md` | [references/interview.md](references/interview.md) |\n")
	b.WriteString("| Run spec-driven delivery (`.arclint/specs/{draft,inprogress,done}/<name>/`), EARS, `.feature`, 3-way promotion, or fail-first handoff | [references/spec-lifecycle.md](references/spec-lifecycle.md) |\n")
	b.WriteString("| Triage bugs or refactors, decide ownership, or add `rules.arclint.yaml` / `.arclint/extensions/` protection | [references/triage-and-protection.md](references/triage-and-protection.md) |\n")
	b.WriteString("| Check canonical recording fields, word limits, distillation rules, declined rules, or bibliography tiers | [references/protocol.md](references/protocol.md) |\n")
	b.WriteString("| Build MCP JSON or `arclint domain` CLI payloads (including `use_case`, deferred boundaries, removals, or short-circuits) | [references/examples.md](references/examples.md) |\n\n")
	b.WriteString("## Protocol\n\n")
	for i, rule := range SkillProtocolRules() {
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(". ")
		b.WriteString(rule)
		b.WriteString("\n")
	}
	b.WriteString("\n## Economy\n\n")
	b.WriteString(SkillEconomy)
	b.WriteString("\n")
	return b.String()
}
