package vocab

import (
	"fmt"
	"strings"
)

const (
	// AgentsSkillDirectory is the default project-relative Codex/Antigravity skill directory.
	AgentsSkillDirectory = ".agents/skills/" + SkillName
	// ClaudeSkillDirectory is the default project-relative Claude Code skill directory.
	ClaudeSkillDirectory = ".claude/skills/" + SkillName
)

// SkillDirectories returns every directory the skill is written into by default, in write order.
func SkillDirectories() []string {
	return []string{AgentsSkillDirectory, ClaudeSkillDirectory}
}

const (
	// SkillProtocolFile is the skill entrypoint filename.
	SkillProtocolFile = "SKILL.md"
	// SkillVocabularyFile is the VOCAB.yaml filename.
	SkillVocabularyFile = "VOCAB.yaml"
	// SkillExamplesFile is the executable reference examples path relative to the skill directory.
	SkillExamplesFile = "references/examples.md"
)

const (
	// SchemaDirectory is the project-relative directory where ArcLint writes generated JSON Schemas.
	SchemaDirectory = ".arclint/schemas"
	// SchemaFileName is the Ubiquitous Language schema filename.
	SchemaFileName = "domain.arclint.schema.json"
	// SchemaPath is the relative path to the generated domain schema.
	SchemaPath = SchemaDirectory + "/" + SchemaFileName
)

const (
	// SkillName is the unified generated ArcLint domain skill identifier.
	SkillName = "domain-librarian"
	// SkillDescription is the skill frontmatter description for agent discovery.
	SkillDescription = "Drive domain discovery, plain-English owner interviews, canonical DDD classification, Ubiquitous Language recording or removal, and test-first domain implementation with ArcLint's deterministic domain workbench (MCP tools domain_discover, domain_evaluate, domain_define, domain_remove or arclint meta CLI). Use when adding or changing domain features, fixing domain bugs, categorizing DDD concepts (bounded_context, aggregate, entity, value_object, invariant, assertion, specification, domain_event, domain_service, context_relation), or maintaining a project's Ubiquitous Language."
)

const (
	// SkillTitle is the top-level heading of SKILL.md.
	SkillTitle = "Domain Librarian"

	// SkillIntro introduces the unified black-box domain workbench workflow.
	SkillIntro = "Maintain the project's Ubiquitous Language and implement domain changes through ArcLint's deterministic domain workbench. Treat the classification engine as a black box: never guess tactical DDD kinds from prose, never read solver internals, and never hand-edit `domain.arclint.yaml` or `domain.arclint.cml`."

	// SkillReference tells the agent when to load each supporting skill reference file.
	SkillReference = "- Load `VOCAB.yaml` (same directory) when checking canonical definitions, bibliography tiers, `declined_rules`, `distillation_rules`, `classification_workbench` predicates, or word limits.\n- Load [references/examples.md](references/examples.md) when building MCP JSON or `arclint meta` CLI payloads for `domain_discover`, `domain_evaluate`, `domain_define`, `domain_remove`, deferred boundaries, or non-domain short-circuits."

	// SkillEconomy summarizes tool economy and black-box discipline.
	SkillEconomy = "Prefer connected `arclint` MCP tools (`domain_discover`, `domain_evaluate`, `domain_define`, `domain_remove`) over shell calls; use `arclint meta` / `arclint domain` CLI only when no MCP server is connected. If an MCP tool returns an error or refusal, fix the input and retry through MCP instead of silently switching to CLI. Do not launch `arclint agents mcp` from a shell inside a session; configure it in the host (`command: arclint`, `args: [\"agents\", \"mcp\"]`). Never ask what the input already answers."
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

// SkillProtocolRules returns the ordered SKILL.md protocol rules derived from the meta-model.
func SkillProtocolRules() []string {
	return []string{
		"**Orient and discover first.** Run `arclint context . --format json` (and `arclint context <paths>` before opening or editing target files) to see owning zones, contracts, and the recording path. Call `domain_discover` with candidate `terms` and tentative canonical `claims` (" + claimChooserInline() + "; `relation` resolves to `context_relation`) to inspect live `revision`, existing `matches`, `open_questions`, cross-context `homonyms`, and scoped `predicates` (`participant` and `space`).",
		"**Evidence before claim, separated by provenance.** `claim` is a hypothesis to test; `evidence[].yes` and `evidence[].no` carry bare predicate names backed by exact quotes. Allowed `source_kind` values: " + evidenceSourcesInline() + ". Use `owner_answer` or `customer_quote` only for `problem_space` facts stated directly by the owner or stakeholder, `developer_decision` only for `solution_space` design choices, and `code`, `test`, or `recording` for existing repository artifacts. Never submit `assumption`, never fabricate quotes, and never relabel provenance to bypass `EVIDENCE_SOURCE_MISMATCH`. Omit `evidence` on `claim: \"question\"` items. Use `links` (`governs_boundary`, `exclusivity_for`, `root_candidate_of`, `homonym_splits`) inside blocks whose `source_kind` matches the transferred predicate's authority.",
		"**Short-circuit non-domain work.** For pure UI or infrastructure changes with no business-rule change, call `domain_evaluate` with `intent: \"presentation\"` or `intent: \"technical\"` (allowed intents: `" + strings.Join(ClassificationIntents(), "`, `") + "`) to obtain `status: \"no_domain_change\"` and `required_changes: []` without running classification solves.",
		"**Plain-English owner interviews with zero jargon.** Call `domain_evaluate` with `expected_revision` and `audience: \"owner\"` (allowed audiences: `" + strings.Join(Audiences(), "`, `") + "`). Paraphrase unresolved `domain_expert` / `problem_space` prompts into concise numbered plain-English business questions. Keep every owner-visible message (interviews, approval summaries, and completion reports) completely free of DDD and engineering jargon (no aggregate, entity, value object, invariant, assertion, domain event, domain service, repository, bounded context, single root, atomic transaction, or lock/mutex terms) and never ask the owner for `developer` / `solution_space` decisions (external vendors, file layout, or internal method names). Surface every `conflict` with verbatim stakeholder quotes and every `classification_disagreement` or cross-context homonym explicitly before deciding.",
		"**Litmus discipline and recovery.** Re-test inherited labels against evidence, keep carried values as attributes rather than separate objects unless independently justified, never treat existing code alone as business approval, and never read structural rules backwards as classification evidence. Recover honestly from workbench statuses: `stale_revision` reloads `domain_discover`; `review_changed` re-runs `domain_evaluate`; `needs_details` fills missing recording fields (`definition`, `statement`, `identity`, `owner`, `on`); `deferred` supplies genuine `developer_decision` or `code` evidence for remaining solution-space predicates without asking the owner; undecided business questions become `claim: \"question\"` (lowercase kebab-case `name` + `text`).",
		"**Declined rules and sourced literature.** Before proposing a rule about the model or checks, check `declined_rules` in `VOCAB.yaml`. If declined, refuse it and cite the entry id, reason, and basis (work tier + page, or owner issue link). When a meaning rests on literature, cite a `VOCAB.yaml` bibliography key with its tier and read/unverified standing; tier 3 works only illustrate, and convention labels quote words no cited source states.",
		"**Invariant gate and behavior ownership.** Record every distinct business rule explicitly as an `invariant` (holding in every valid observable state) or `assertion` (operation guarantee with `on`), or as a `specification` when experts pass the predicate around as a thing; never fold distinct rules silently into a definition. Keep commands, queries, application services, and unresolved business rules unrecorded. Record a `domain_service` only when no entity or value object naturally owns the business decision.",
		"**Atomic commit, removal, and description style.** After plain-English owner approval of business meanings and rules, call `domain_define` with the exact unmodified `define_request` (`expected_revision`, `digest`, `items`) from `domain_evaluate`, and use `domain_remove` with `expected_revision` (or `arclint domain remove`) to delete obsolete entries or relations. Keep definitions and statements as plain human sentences free of adapter/vendor names and em dashes, using exact code spellings (`TermCase`, `RuleID`). " + skillWordLimits(),
		"**Test-first implementation and honest verification.** Write failing tests covering every new invariant, assertion, entity identity, value object, and refusal edge case before production code, and attach `verified_by` (`path/to/file_test.go:TestName`) via a clean workbench pass. Enforce aggregate invariants from the aggregate root on every constructor and mutator, keep domain logic isolated from infrastructure and UI, run `arclint check .` (`0 active finding(s)`) and the full test suite, and separate plain-English owner reports from technical diagnostics.",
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

// LibraryFile holds the library_file section of VOCAB.yaml.
type LibraryFile struct {
	Purpose      string
	Shape        string
	ShapeComment string
	Rules        []string
}

// LibraryFileSpec describes the recorded model independent of YAML or CML syntax.
func LibraryFileSpec() LibraryFile {
	return LibraryFile{
		Purpose:      "The project's shared domain language. Inspect with domain_discover or arclint context/domain; evaluate evidence with domain_evaluate or arclint meta evaluate; commit with domain_define / domain_remove or arclint meta define / arclint domain commands so ArcLint validates and writes the format.",
		ShapeComment: "model fields, not file syntax; optional fields marked ?",
		Shape: `    project: name and description?
    contexts: named responsibilities, each with a definition
      aggregates: definition, identity, aliases?, repository?, factory?
        entities: definition, identity?, aliases?
        invariants: keyed statements enforced by the root, verified_by tests?
        assertions: keyed guarantees with on naming the operation, statement, verified_by tests?
      value_objects: definition, aliases?, keyed invariants with verified_by tests?
      events: definition, raised_by aggregate?
      services: definition, keyed assertions with on, statement, verified_by tests?
      specifications: definition
      questions: keyed unresolved decisions
    relations: from context, to context, kind, description?
      kind: one published context_relation_kinds key
`,
		Rules: []string{
			"Record changes through domain_define (or arclint meta define / arclint domain define) and remove obsolete entries through domain_remove (or arclint domain remove); never hand-write the domain file.",
			"Every term carries a definition; no definition, no entry.",
			"A term lives in exactly one context; same word elsewhere is a second term.",
			"Aliases point at the canonical term; never duplicate definitions.",
			"Every entity lives under the aggregate that owns it; an aggregate names its identity; an invariant lives under the one aggregate or value object that enforces it.",
			"Unresolved classifications are never written; an open question is written under `questions`, keyed, and nothing is enforced from it.",
			"Definitions read as plain human sentences, without em dashes or adapter/vendor names.",
			"Established vocabulary may be explained in context definitions without tactical entries; tactical classifications require their own evidence.",
			"A term matching a code object uses the code's exact spelling (TermCase, RuleID), never a prose-spaced variant.",
		},
	}
}

// VOCABHeaderComment is line 1 of VOCAB.yaml.
const VOCABHeaderComment = "# domain-librarian core reference: canonical DDD vocabulary, workbench predicates, distillation rules, declined rules, clarification protocol, and bibliography."

const (
	// SchemaID is the published JSON Schema $id for domain.arclint.schema.json.
	SchemaID = "https://raw.githubusercontent.com/wixregiga/arclint/main/docs/schemas/" + SchemaFileName
	// SchemaDraft is the JSON Schema meta-schema URI.
	SchemaDraft = "https://json-schema.org/draft/2020-12/schema"
	// SchemaTitle is the published title of domain.arclint.schema.json.
	SchemaTitle = "ArcLint ubiquitous-language domain recording"
	// SchemaDescription describes domain.arclint.schema.json.
	SchemaDescription = "The project's recorded Ubiquitous Language, organized by bounded context and validated against ArcLint's canonical DDD meta-model. Record changes through the domain workbench (domain_discover, domain_evaluate, domain_define, domain_remove) or arclint meta/domain commands rather than hand-editing. Every term carries a definition and lives in one context. Every entity belongs to its aggregate, and every invariant lives under the term that enforces it. Aliases point at the canonical term. Unresolved classifications stay under questions."
	// SchemaVersionDescription describes the version property in domain.arclint.schema.json.
	SchemaVersionDescription = "Document version. This library accepts version 1 only."
)

// SkillAgentWorkflow connects classification to the workflow order that workflow hooks advise on.
const SkillAgentWorkflow = `When the user requests workflow hooks, run arclint agents hooks install and check arclint agents hooks status. Installation writes one hook command, which runs the installing arclint by its path with agents hooks event, into each host's user configuration, so the hooks run in every project and worktree; --project writes the project's personal files instead. Claude Code runs the hooks in sessions that start after installation; Codex runs them after the user trusts them in /hooks. Status reports the last hook event that reached the project, which is the evidence that a host ran them. A request to review a domain does not itself request installation.

Work in the order the Workflow section of AGENTS.md states, which the hooks repeat at session start: arclint context for the paths, a short statement of the change, a new or changed meaning evaluated and recorded before code, one complete implementation path, then verification with arclint check . and the project's tests. The hooks advise once when observed work skips a step. They never block a tool call, and repeating an action does not repeat the advice.

Keep contributor duties and host guarantees distinct. Apply application-service-holds-no-rule: if removing orchestration also removes a product decision, place that decision under its domain owner. Decisions delivered to a host must not live unowned in host adapters. A justified domain service records its operation guarantees as assertions, with real enforcement. WorkflowGuide.Advise is ArcLint's example: the host adapter reports activities, and the domain service decides which Guidance they call for. Not every obligation is an invariant, but that is not permission to leave domain behavior only in prose.

Verify behavior, run arclint check . and the project's required finish gate, and assess representative semantic responses separately. Generated-file equality proves synchronization; arclint agents hooks status shows the configuration files and the last hook event that reached the project. Report observed activity and remaining gaps without claiming activation or completion that was not verified.`
