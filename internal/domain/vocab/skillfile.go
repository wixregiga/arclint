package vocab

import (
	"fmt"
	"strings"
)

const (
	AgentsSkillDirectory = ".agents/skills/" + SkillName
	ClaudeSkillDirectory = ".claude/skills/" + SkillName
)

func SkillDirectories() []string {
	return []string{AgentsSkillDirectory, ClaudeSkillDirectory}
}

const (
	SkillProtocolFile   = "SKILL.md"
	SkillOpenAIYAMLFile = "agents/openai.yaml"
	SkillInterviewFile  = "references/interview.md"
	SkillSpecFile       = "references/spec-lifecycle.md"
	SkillTriageFile     = "references/triage-and-protection.md"
	SkillRefProtocol    = "references/protocol.md"
	SkillExamplesFile   = "references/examples.md"
)

type SkillArtifact struct {
	Path   string
	Render func() string
}

func SkillArtifacts() []SkillArtifact {
	return []SkillArtifact{
		{Path: SkillProtocolFile, Render: SkillMarkdown},
		{Path: SkillOpenAIYAMLFile, Render: SkillOpenAIYAML},
		{Path: SkillInterviewFile, Render: SkillInterviewMarkdown},
		{Path: SkillSpecFile, Render: SkillSpecLifecycleMarkdown},
		{Path: SkillTriageFile, Render: SkillTriageMarkdown},
		{Path: SkillRefProtocol, Render: SkillProtocolReferenceMarkdown},
		{Path: SkillExamplesFile, Render: SkillExamplesMarkdown},
	}
}

const (
	SchemaDirectory = ".arclint/schemas"
	SchemaFileName  = "domain.arclint.schema.json"
	SchemaPath      = SchemaDirectory + "/" + SchemaFileName
)

const (
	SkillName        = "arclint-domain"
	SkillDescription = "Drive domain discovery, plain-English owner interviews, spec lifecycle, canonical DDD classification, Ubiquitous Language recording or removal, architectural protection, and test-first domain implementation with ArcLint's deterministic domain workbench (MCP tools domain_discover, domain_evaluate, domain_define, domain_remove or arclint domain CLI). Use when adding features, fixing bugs, refactoring, clarifying implicit requirements, or maintaining a project's domain model."
)

const (
	SkillTitle = "ArcLint Domain"

	SkillIntro = "Interview the owner in plain English, classify domain concepts through ArcLint's deterministic workbench, record approved Ubiquitous Language entries, and drive every change test-first with ArcLint and named tests failing before code and passing after. Treat the classification engine as a black box: never guess tactical DDD kinds from prose, never read solver internals, and never hand-edit `domain.arclint.yaml` or `domain.arclint.cml`."

	SkillEconomy = "Prefer connected `arclint` MCP tools (`domain_discover`, `domain_evaluate`, `domain_define`, `domain_remove`) over shell calls; use `arclint domain` CLI only when no MCP server is connected. If an MCP tool returns an error or refusal, fix the input and retry through MCP instead of silently switching to CLI. Do not launch `arclint agents mcp` from a shell inside a session; configure it in the host (`command: arclint`, `args: [\"agents\", \"mcp\"]`). Never ask what the codebase or input already answers."
)

func evidenceSourcesInline() string {
	srcs := EvidenceSources()
	parts := make([]string, len(srcs))
	for i, s := range srcs {
		parts[i] = "`" + string(s) + "`"
	}
	return strings.Join(parts, ", ")
}

func claimChooserInline() string {
	claims := DDD().ClaimChooser
	parts := make([]string, len(claims))
	for i, c := range claims {
		parts[i] = "`" + c + "`"
	}
	return strings.Join(parts, ", ")
}

func SkillProtocolRules() []string {
	return []string{
		"**Orient and discover first.** Run `arclint context . --format json` (and `arclint context <paths>` before opening target files) to see owning zones, contracts, and the recording path. Call `domain_discover` with candidate `terms` and tentative canonical `claims` (" + claimChooserInline() + "; `relation` resolves to `context_relation`, `usecase` resolves to `use_case`) to inspect live `revision`, existing `matches`, `open_questions`, cross-context `homonyms`, and scoped `predicates` (`participant` and `space`).",
		"**Evidence before claim, separated by provenance.** `claim` is a hypothesis to test; `evidence[].yes` and `evidence[].no` carry bare predicate names backed by exact quotes. Allowed `source_kind` values: " + evidenceSourcesInline() + ". Use `owner_answer` or `customer_quote` only for `problem_space` facts stated directly by the owner or stakeholder, `developer_decision` only for `solution_space` design choices, and `code`, `test`, or `recording` for existing repository artifacts. Never submit `assumption`, never fabricate quotes, and never relabel provenance to bypass `EVIDENCE_SOURCE_MISMATCH`. Omit `evidence` on `claim: \"question\"` items.",
		"**Short-circuit non-domain work.** For pure UI or infrastructure changes with no business-rule change, call `domain_evaluate` with `intent: \"presentation\"` or `intent: \"technical\"` (allowed intents: `" + strings.Join(ClassificationIntents(), "`, `") + "`) to obtain `status: \"no_domain_change\"` and `required_changes: []` without running classification solves.",
		"**Plain-English owner interviews with zero jargon.** Call `domain_evaluate` with `expected_revision` and `audience: \"owner\"` (allowed audiences: `" + strings.Join(Audiences(), "`, `") + "`). Paraphrase unresolved `domain_expert` / `problem_space` prompts into concise numbered plain-English business questions with a recommended answer. Keep every owner-visible message completely free of DDD and engineering jargon (no aggregate, entity, value object, invariant, assertion, domain event, domain service, repository, bounded context, single root, atomic transaction, or lock/mutex terms) and never ask the owner for `developer` / `solution_space` decisions.",
		"**Litmus discipline and honest recovery.** Re-test inherited labels against evidence, keep carried values as attributes unless independently justified, never treat existing code alone as business approval, and never read structural rules backwards as classification evidence. Recover honestly from workbench statuses: `stale_revision` reloads `domain_discover`; `review_changed` re-runs `domain_evaluate`; `needs_details` fills missing recording fields (`definition`, `statement`, `identity`, `owner`, `on`); `deferred` supplies genuine `developer_decision` or `code` evidence for remaining solution-space predicates without asking the owner; undecided business questions become `claim: \"question\"`.",
		"**Invariant gate, use cases, and declined rules.** Record every distinct business rule explicitly as an `invariant` (every valid observable state), `assertion` (operation guarantee with `on`), or `specification` (when experts pass the predicate around as a thing); never fold rules into prose definitions or comments. Record `use_case` with `started_by`, `decided_by`, `changes`, and `reads` when naming a user goal; keep commands, queries, and application services unrecorded. Check `references/protocol.md` declined rules before proposing model checks, and keep business rules only in the domain recording.",
		"**Atomic commit, removal, and wording limits.** After plain-English owner approval of exact meanings and rules, call `domain_define` with the unmodified `define_request` from `domain_evaluate`, and use `domain_remove` with `expected_revision` to delete obsolete entries. Keep definitions and statements as plain neutral sentences free of adapter/vendor names and em dashes, using exact code spellings (`TermCase`, `RuleID`). " + skillWordLimits(),
		"**Fail-first implementation and honest verification.** Write failing verifying tests covering every new invariant, assertion, entity identity, value object, use case, and refusal edge case before production code, attach `verified_by` (`path/to/file_test.go:TestName`), and confirm `arclint check .` and the named tests fail before implementing. Enforce invariants from the aggregate root on every constructor and mutator, keep domain logic isolated from infrastructure and UI, run `arclint check .` (`0 active finding(s)`) and the full test suite, and report verified behavior and remaining open gaps separately.",
	}
}

func skillWordLimits() string {
	definition, _ := WordLimitOf(TextDefinition)
	context, _ := WordLimitOf(TextContextDefinition)
	statement, _ := WordLimitOf(TextStatement)
	description, _ := WordLimitOf(TextProjectDescription)
	return fmt.Sprintf("A definition holds at most %d words (%d for a bounded context, %d for the project description), and a statement holds at most %d; `arclint domain define` and `domain_define` refuse longer text and `arclint check` reports it.",
		definition.Words(), context.Words(), description.Words(), statement.Words())
}

const (
	SchemaID                 = "https://raw.githubusercontent.com/wixregiga/arclint/main/docs/schemas/" + SchemaFileName
	SchemaDraft              = "https://json-schema.org/draft/2020-12/schema"
	SchemaTitle              = "ArcLint ubiquitous-language domain recording"
	SchemaDescription        = "The project's recorded Ubiquitous Language, organized by bounded context and validated against ArcLint's canonical DDD meta-model. Record changes through the domain workbench (domain_discover, domain_evaluate, domain_define, domain_remove) or arclint domain commands rather than hand-editing. Every term carries a definition and lives in one context. Every entity belongs to its aggregate, and every invariant lives under the term that enforces it. Aliases point at the canonical term. Unresolved classifications stay under questions."
	SchemaVersionDescription = "Document version. This library accepts version 1 only."
)
