package vocab

import (
	"strconv"
	"strings"
)

// SkillMarkdown returns the generated domain-librarian SKILL.md content.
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
	b.WriteString("## Workbench (MCP First, CLI Fallback)\n\n")
	b.WriteString("| Step | MCP Tool | CLI Equivalent | Key Inputs | Key Outputs |\n")
	b.WriteString("|---|---|---|---|---|\n")
	b.WriteString("| 1. Discover | `domain_discover` | `arclint domain discover --terms <csv> --claims <csv> --format json` | `terms[]`, `claims[]`, optional `context`, `level` (1..4) | `revision`, `matches[]`, `homonyms[]`, scoped `concepts[]`, scoped `predicates[]`, `suggested_items[]` |\n")
	b.WriteString("| 2. Evaluate | `domain_evaluate` | `arclint domain evaluate - --format json` | `expected_revision`, optional `intent`, `audience`, `items[]`, `project`, `links` | `status`, `items[]`, grouped `questions[]`, `impact` (`diff`, `affected_refs`, `errors`), copy-ready `define_request` |\n")
	b.WriteString("| 3. Define | `domain_define` | `arclint domain define - --apply --format json` | Exact `define_request` (`expected_revision`, `digest`, `items[]`, optional `project`/`links`) | `status`, `applied`, new `revision`, `diff` |\n")
	b.WriteString("| 4. Remove | `domain_remove` | `arclint domain remove <concept> <name>` | `expected_revision`, `concept`, target (`context`/`owner`/`name` or `from`/`to`) | `status`, `removed`, new `revision`, `diff` |\n\n")
	b.WriteString("## Reference\n\n")
	b.WriteString(SkillReference)
	b.WriteString("\n\n")
	b.WriteString("## Protocol\n\n")
	for i, rule := range SkillProtocolRules() {
		b.WriteString(strconv.Itoa(i + 1))
		b.WriteString(". ")
		b.WriteString(rule)
		b.WriteString("\n")
	}
	b.WriteString("\n")
	b.WriteString("## ArcLint setup and review\n\n")
	b.WriteString(SkillAgentWorkflow)
	b.WriteString("\n\n")
	b.WriteString("## Economy\n\n")
	b.WriteString(SkillEconomy)
	b.WriteString("\n")
	return b.String()
}
