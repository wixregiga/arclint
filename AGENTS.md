# Agent guide

Repo-specific instructions for coding agents. The architecture block
below is generated from rules.arclint.yaml; refresh it with
`arclint agents md --write` after changing the ruleset (a test fails when
it drifts). Add hand-written guidance outside the markers.

<!-- arclint:agents:begin -->
## Architecture contracts (arclint)

Enforced from rules.arclint.yaml: 92 rules over languages [go, typescript].

### Workflow

IMPORTANT: work in this order on every change.

1. Run `arclint context <paths>` on the files you will read or change, before opening them. It answers with the zones, contracts and recorded domain that bind them; do not learn the architecture by reading file after file or guessing from folder names.
2. Before editing, state in the project's language:
   - This change does ___.
   - These decisions belong to ___.
   - The caller uses ___.
   - Existing behavior ___ must remain intact.

   Resolve contradictions with the recorded domain and the user's instructions before proceeding. Ask only when an unresolved product decision needs the user's input. This statement is not an approval checkpoint.
3. If the change introduces or changes a meaning, evaluate sourced evidence and record it through the domain workbench (`domain_discover`, `domain_evaluate`, `domain_define`, `domain_remove`, or `arclint domain discover`, `arclint domain evaluate`, `arclint domain define`) before writing code, using the arclint-domain skill. If it does not, say so.
4. Implement one complete behavior path through the zones `arclint context` reported, keeping existing behavior intact unless the task changes it. Keep names and files understandable from their responsibilities: callers use contracts, and implementations own their specific decisions. Evans: "Isolate the expression of the domain model and the business logic, and eliminate any dependency on infrastructure, user interface, or even application logic that is not business logic." The application layer "does not contain business rules or knowledge, but only coordinates tasks and delegates work to collaborations of domain objects in the next layer down." (Eric Evans, Domain-Driven Design Reference: Definitions and Pattern Summaries (2015), p. 10, Layered Architecture (tier 1, read); Martin Fowler, AnemicDomainModel (2003-11-25), quoting Evans 2003, Application Layer (tier 2, read)).
5. Verify the changed behavior through those contracts, then run `arclint check .` and the project's tests before finishing. Fix the findings in the code you changed, including baseline findings there; never weaken rules, baselines or exclusions to clear a finding. Copying code, or moving it only to clear a finding, is not a fix: when a rule refuses what the change needs, report the finding and propose the zone change that would allow it. Report the behavior verified, the checks passed and what remains open, separately.

### Commands

- `arclint context [paths...]`: run before editing under any path: the owning zones, their import contracts, and the recorded domain in one answer (`--zone <names>`, `--format json`)
- `arclint domain`: the ubiquitous language and its recording path: contexts, aggregates, value objects, invariants, relations
- `arclint domain show <name>`: when someone asks which rules enforce something: the invariants and assertions an entry records, the code enforcing each one, and its status from the current check (`--format json`)
- `arclint domain discover --terms <csv> --claims <csv>`: inspect existing terms, cross-context homonyms, open questions, and scoped canonical predicates with revision
- `arclint domain evaluate [file|-]`: evaluate sourced DDD claims without writing, returning statuses, grouped questions, impact diff, and copy-ready define_request
- `arclint domain classify [file|-]`: classify candidate evidence against the canonical DDD meta-model
- `arclint domain define`: record a meaning through validated commands or an evidence-gated batch (`--dry-run` / `--apply`); ArcLint writes the recording's format
- `arclint domain remove`: remove an entry through validated commands
- `arclint map serve`: show the recorded ubiquitous language in a browser and edit it there: each entry stands Accepted, Proposed or Draft against the remote default branch; drafts publish through define and remove (`--addr host:port`)
- `arclint rules [selector]`: every configured rule with its constraint and rationale; one match prints the complete rule
- `arclint check .`: evaluate every rule; the findings are your to-do list; exit 1 on error-severity findings
- `arclint rules test`: run the rule fixtures under `.arclint/tests` after changing any rule
- `arclint sdk init`: regenerate the extension SDK artifacts under `.arclint/extensions`
- `arclint agents hooks install`: write the workflow hooks into Claude Code, Codex and Antigravity user configuration, for every project and worktree (`--project` for this project only); they advise when work skips context, domain recording or the check, and never block
- `arclint agents hooks status`: show which configuration files list the workflow hooks and when a hook event last reached this project; Codex runs them after you trust them in /hooks
- `arclint agents mcp [path]`: serve the deterministic DDD domain workbench (domain_discover, domain_evaluate, domain_define, domain_remove) over stdio MCP
- `arclint agents md --write`: refresh this block after changing rules.arclint.yaml or the vocabulary
- `arclint agents skill`: write the arclint-domain skill to `.agents/skills/arclint-domain/` for Codex and `.claude/skills/arclint-domain/` for Claude Code when your harness lacks it
- `arclint baseline`: manage the committed baseline of adopted findings
- `arclint patterns`: list the Patterns that resolve offline (embedded, vendored, authored); `patterns install <pattern>` extends rules.arclint.yaml with one, `patterns vendor` copies one under `.arclint/patterns`

### The recorded domain

7 contexts, 1 aggregates, 68 value objects, 110 invariants.

- **agent**: value objects Activity, Guidance, Progress; services WorkflowGuide
- **vocabulary**: value objects DomainRecording, WordLimit, MetaModel, UbiquitousLanguage, VerifyingTest, Classification, EvidenceSource
- **rule**: aggregates Rule; value objects RuleID, ZoneName, Rationale, Constraint, Scope, Severity, Language, PatternReference, Expansion, ExpansionSource, TermCase, CaseSpec, DomainFile, Assurance, RuleTest, TimeLimit, Project, Fact, Enforcement, Glob, Subject, Zone, Pattern, Disablement, Exclusion, Suppression, UnknownImportPolicy; services RulesetCheck
- **adoption**: value objects Binding, Override, Installation
- **conformance**: value objects ContractCoverage, DependencyImport, Facts, Violation, ExtensionFailure, NearLimit, TermUse, UndeterminedUse, Outcome, Evaluation, Assessment, Diagnostic, Observations, Carrier, LanguageFacts
- **distribution**: value objects Catalog, Digest, Index, Manifest, PatternFile, PatternSource, Registry, Selection, VendoredPattern, IndexEntry, Available
- **baseline**: value objects Snapshot, Entry

Relations: vocabulary → rule (conformist); vocabulary → conformance (conformist); rule → conformance (conformist); rule → adoption (conformist); rule → distribution (conformist); distribution → adoption (conformist); rule → agent (conformist); conformance → baseline (conformist). Full text: `arclint domain`.

### Zones and their rules

A rule that selects several zones is stated once under Rules shared by several zones; each zone it selects lists its id under shared rules.

- **domain**: Rule aggregate and domain values; stdlib-only. (paths internal/domain/**)
  - imports no other zone; external imports forbidden
  - rule-is-sole-aggregate: contains files matching ["internal/domain/rule/root.go"] and contains no files matching ["internal/domain/architecture/**", "internal/domain/pattern/**", "internal/domain/baseline/root.go", "internal/domain/conformance/root.go", "internal/domain/distribution/root.go"] Rationale: Rule is the only aggregate: it has a root, and no other aggregate root exists.
  - no-panic (exact for its pattern; rationale not checked): contains no line matching /\bpanic\(/ Rationale: Domain code never panics; a representation that cannot become a value is an error.
  - files-speak-the-vocabulary: contains no files matching ["internal/domain/**/model.go", "internal/domain/**/types.go", "internal/domain/**/util.go", "internal/domain/**/utils.go", "internal/domain/**/helpers.go", "internal/domain/**/common.go"] Rationale: Domain files are named for the concept they hold, never for a generic container.
  - errors-name-their-subject (exact for its pattern; rationale not checked): contains no line matching /\bErr(NotFound|Invalid|Failed|Exists)\b/ Rationale: Domain errors name their subject; a bare ErrNotFound or ErrInvalid is forbidden.
  - aggregate-skeleton (warning): contains files matching ["internal/domain/rule/root.go", "internal/domain/rule/repository.go"] (derived from each recorded domain.aggregates) Rationale: Every recorded aggregate owns a home declaring its root and its Repository.
  - shared rules: domain/context-folders-match-recording, architecture/no-adapter-vocabulary-in-core
- **application**: Action-named use cases coordinating domain objects through ports. (paths internal/application/**)
  - imports only: domain; external imports forbidden
  - files-speak-the-vocabulary: contains no files matching ["internal/application/**/model.go", "internal/application/**/models.go", "internal/application/**/types.go", "internal/application/**/util.go", "internal/application/**/utils.go", "internal/application/**/helper.go", "internal/application/**/helpers.go", "internal/application/**/common.go", "internal/application/**/misc.go", "internal/application/**/manager.go", "internal/application/**/handler.go", "internal/application/**/processor.go"] Rationale: Application files are named for a use case, never a generic container.
  - no-panic (exact for its pattern; rationale not checked): contains no line matching /\bpanic\(/ Rationale: Application use cases return errors and never panic in production code.
  - core-actions-present: contains files matching ["internal/application/list_rules.go", "internal/application/assess_conformance.go", "internal/application/capture_baseline.go", "internal/application/list_patterns.go"] Rationale: The core use cases exist under their action names.
  - shared rules: architecture/no-adapter-vocabulary-in-core
- **infrastructure**: Outbound technology adapters implementing inward-owned ports. (paths internal/infrastructure/** metamodel/clingo/embed.go)
  - imports only: application, domain
  - sibling-languages-independent: satisfies extension rule "adapter-folder-isolation" (excludeFolders: [fanout], root: internal/infrastructure/language/) Rationale: Sibling language adapter folders stay decoupled and never import each other.
  - sibling-pattern-sources-independent: satisfies extension rule "adapter-folder-isolation" (excludeFolders: [files], root: internal/infrastructure/pattern/) Rationale: Sibling pattern source adapters stay decoupled and never import each other.
  - sibling-vocab-adapters-independent: satisfies extension rule "adapter-folder-isolation" (root: internal/infrastructure/vocab/) Rationale: Sibling vocabulary adapters under vocab/ stay decoupled.
  - sibling-agent-adapters-independent: satisfies extension rule "adapter-folder-isolation" (root: internal/infrastructure/agents/) Rationale: Sibling coding-agent integration adapters stay decoupled.
  - no-panic (exact for its pattern; rationale not checked): contains no line matching /\bpanic\(/ Rationale: Outbound infrastructure adapters propagate errors instead of panicking, except VM host error propagation.
  - stdlib-table-present: contains files matching ["internal/infrastructure/language/golang/stdlib_gen.go"] Rationale: The Go language adapter embeds its generated stdlib table.
- **delivery**: CLI adapters for inbound command translation and outbound Report rendering. (paths internal/delivery/**)
  - imports only: application, domain
  - no-panic (exact for its pattern; rationale not checked): contains no line matching /\bpanic\(/ Rationale: Delivery handlers and renderers return errors instead of panicking.
  - cli-seal-present: contains files matching ["internal/delivery/cli/cli.go", "internal/delivery/cli/factory/factory.go", "internal/delivery/cli/adapters/cobra/cobra.go", "internal/delivery/cli/report.go", "internal/delivery/cli/reportfactory/factory.go", "internal/delivery/cli/adapters/report/plain/plain.go", "internal/delivery/cli/adapters/report/json/json.go", "internal/delivery/cli/adapters/report/lipgloss/lipgloss.go"] Rationale: The CLI seal and the report seal are both complete.
  - mcp-seal-present: contains files matching ["internal/delivery/mcp/mcp.go", "internal/delivery/mcp/factory/factory.go", "internal/delivery/mcp/adapters/gosdk/gosdk.go"] Rationale: The MCP seal is complete.
- **cli_interface**: Framework-neutral CLI commands, reports, and adapter ports. (paths internal/delivery/cli/*.go)
  - imports only: application, domain; external imports forbidden
- **cli_factory**: Sealed CLI factory selecting an adapter by ArcLint-owned identity. (paths internal/delivery/cli/factory/**)
  - imports only: application, domain, cobra_adapter, delivery; external imports forbidden
- **cobra_adapter**: The only package permitted to import Cobra. (paths internal/delivery/cli/adapters/cobra/**)
  - imports only: application, domain, delivery
- **report_factory**: Sealed report factory selecting a renderer by ArcLint-owned identity. (paths internal/delivery/cli/reportfactory/**)
  - imports only: delivery, plain_report, json_report, lipgloss_report; external imports forbidden
- **plain_report**: Plain-text report renderer adapter. (paths internal/delivery/cli/adapters/report/plain/**)
  - imports only: delivery, application, domain; external imports forbidden
- **json_report**: JSON report renderer adapter. (paths internal/delivery/cli/adapters/report/json/**)
  - imports only: delivery, application, domain; external imports forbidden
- **lipgloss_report**: The only package permitted to import Lipgloss. (paths internal/delivery/cli/adapters/report/lipgloss/**)
  - imports only: delivery, application, domain
- **vocab_codec_adapter**: The YAML/JSON codec and formatter adapter for domain workbench CLI commands. (paths internal/delivery/cli/adapters/vocab/**)
  - imports only: delivery, application, domain
- **mcp_interface**: Framework-neutral MCP tool definitions, schemas, and server adapter port. (paths internal/delivery/mcp/*.go)
  - imports only: application, domain; external imports forbidden
- **mcp_factory**: Sealed MCP factory selecting an adapter by ArcLint-owned identity. (paths internal/delivery/mcp/factory/**)
  - imports only: delivery, mcp_interface, mcp_sdk_adapter; external imports forbidden
- **mcp_sdk_adapter**: The only package permitted to import the Go MCP SDK. (paths internal/delivery/mcp/adapters/gosdk/**)
  - imports only: delivery, mcp_interface, application, domain
- **composition**: Composition roots selecting and connecting concrete adapters: the binary and the generators. (paths cmd/** tools/**)
  - imports only: delivery, infrastructure, application, domain, cli_factory, cobra_adapter, report_factory, vocab_codec_adapter, mcp_interface, mcp_factory
  - main-present: contains files matching ["cmd/arclint/main.go"] Rationale: The arclint binary has a main.
- **source**: Common source invariants for internal packages. (paths internal/**)
  - snake-case: file names use snake_case Rationale: Go file names use snake_case.
- **domain_recording**: Recorded ubiquitous language file kept in business terms free of adapter or vendor names. (paths domain.arclint.yaml)
  - no-adapter-names-in-domain-recording: satisfies extension rule "no-adapter-vocabulary-in-domain" (terms: [cobra, lipgloss, sobek, esbuild, treesitter, gotreesitter, tygo, vite, react, codemirror, opentelemetry, otel, otlp, sqlite, sqlx, modelcontextprotocol, gosdk, clingo, libclingo, purego, ebitengine, wazero]) Rationale: The recorded ubiquitous language stays in business language free of adapter or vendor names.
  - shared rules: domain/context-folders-match-recording
- **vocabulary**: The vocabulary bounded context: the recorded Ubiquitous Language and the meta-model it is checked against. (paths internal/domain/vocab/**)
- **baseline**: The baseline bounded context: immutable snapshots distinguishing adopted findings from new violations. (paths internal/domain/baseline/**)
- **adoption**: The adoption bounded context: Pattern Bindings, Installations, and Overrides. (paths internal/domain/adoption/**)
- **rule**: The rule bounded context: the Rule aggregate's home. (paths internal/domain/rule/**)
- **conformance**: The conformance bounded context, downstream conformist of rule. (paths internal/domain/conformance/**)
- **distribution**: The distribution bounded context: Patterns travelling between repositories. (paths internal/domain/distribution/**)
- **agent**: The agent bounded context: the order of a coding agent's work and the Guidance for skipped steps. (paths internal/domain/agent/**)
- **web**: Web frontend package, build configuration, and public assets. (paths web/**)
  - launch-surfaces-present: contains files matching ["web/package.json", "web/vite.config.ts", "web/index.html", "web/public/manifest.webmanifest", "web/src/app/entrypoints/start-web.ts", "web/src/app/entrypoints/mount-web.ts"] Rationale: Web has separate standalone startup and host-controlled mounting entrypoints, plus an authored web app manifest; presence alone proves no runtime behavior.
- **web_source**: Browser-portable Web source, organized by FSD responsibility. (paths web/src/**)
  - imports no other zone; stdlib imports forbidden
  - source-layout: satisfies extension rule "web-source-layout" Rationale: A reader can find code by FSD layer, slice, and purposeful segment; implementation is not placed beside a slice's public interface.
  - slices-are-independent: satisfies extension rule "web-slice-isolation" Rationale: Sibling slices remain independently understandable; compose their behavior in a higher layer. Native independent skips Zone-owned folders, so this rule uses resolved imports in the selected Web source.
  - public-interfaces: satisfies extension rule "web-public-interfaces" Rationale: Other modules depend on a slice or Shared module's explicit public entry, while its own implementation imports local files directly.
  - files-speak-their-purpose: contains no files matching ["web/src/**/model.ts", "web/src/**/model.tsx", "web/src/**/types.ts", "web/src/**/types.tsx", "web/src/**/util.ts", "web/src/**/util.tsx", "web/src/**/utils.ts", "web/src/**/utils.tsx", "web/src/**/helper.ts", "web/src/**/helper.tsx", "web/src/**/helpers.ts", "web/src/**/helpers.tsx", "web/src/**/common.ts", "web/src/**/common.tsx", "web/src/**/constants.ts", "web/src/**/constants.tsx", "web/src/**/data.ts", "web/src/**/data.tsx", "web/src/**/service.ts", "web/src/**/service.tsx", "web/src/**/services.ts", "web/src/**/services.tsx", "web/src/**/component.ts", "web/src/**/component.tsx", "web/src/**/components.ts", "web/src/**/components.tsx", "web/src/**/hooks.ts", "web/src/**/hooks.tsx", "web/src/**/components/**", "web/src/**/hooks/**", "web/src/**/types/**", "web/src/**/utils/**", "web/src/**/helpers/**", "web/src/**/common/**", "web/src/**/services/**", "web/src/**/index.tsx", "web/src/**/index.test.ts", "web/src/**/index.spec.ts"] Rationale: Implementation filenames identify the concept or action they hold; index.ts is reserved for a public interface, and model remains a segment name rather than a generic file.
  - typescript-source: contains no files matching ["web/src/**/*.js", "web/src/**/*.jsx", "web/src/**/*.mjs", "web/src/**/*.cjs", "web/src/**/*.mts", "web/src/**/*.cts"] Rationale: Web executable source uses the TypeScript and TSX files ArcLint observes; JavaScript and alternate module extensions must not silently escape dependency checks.
  - explicit-public-exports (exact for its pattern; rationale not checked): contains no line matching /^\s*export\s+(type\s+)?\*/ Rationale: A public interface names its exports explicitly. This line check catches wildcard export statements; it does not judge semantic cohesion.
- **web_app**: Web composition, routes, providers, host adapters, and explicit launch entrypoints. (paths web/src/app/**)
- **web_pages**: Screen slices owning their presentation and screen-specific behavior. (paths web/src/pages/**)
- **web_widgets**: Optional reusable screen compositions; introduce only when pages or features do not own them. (paths web/src/widgets/**)
- **web_features**: Reusable user-action slices named for the behavior they provide. (paths web/src/features/**)
- **web_entities**: Reusable Web concepts; an FSD entity slice does not classify a DDD Entity. (paths web/src/entities/**)
- **web_shared**: Purpose-named browser libraries, UI primitives, transport contracts, and configuration without project-domain policy. (paths web/src/shared/**)
- **web_standalone**: Standalone browser startup; chooses the mount target and opts into PWA lifecycle. (paths web/src/app/entrypoints/start-web.ts)
- **web_pwa**: Standalone PWA registration, updates, and worker lifecycle; never implicit in an embedded mount. (paths web/src/app/pwa/**)

### Rules shared by several zones

- domain/context-folders-match-recording: Zones ["domain", "domain_recording"]: satisfies extension rule "context-folders-match-recording" (aliases: [{context: vocabulary, folder: vocab}], domainRoot: internal/domain/) Rationale: Every recorded bounded context has a matching folder under internal/domain/ and no unrecorded folders exist.
- architecture/no-adapter-vocabulary-in-core: Zones ["domain", "application"]: satisfies extension rule "no-adapter-vocabulary-leak" (terms: [cobra, lipgloss, sobek, esbuild, treesitter, gotreesitter, tygo, vite, react, codemirror, opentelemetry, otel, otlp, sqlite, sqlx, modelcontextprotocol, gosdk, clingo, libclingo, purego, ebitengine, wazero]) Rationale: Adapter and vendor names remain inside adapter folders, never in domain or application packages.

### Built-in rules

33 rules built in from the DDD meta-model judge the recorded domain against the code, and 1 rule built in from the word limits of the domain file judges the recorded text; no Pattern distributes them. Change one through an Override under its id in rules.arclint.yaml (severity, or disable with a reason).

- ubiquitous_language/terms-declared-in-code: Every recorded member entity, value object, and identity names one type declaration in the context's code, spelled with the recorded name in the language's type case (in Go, a name the package's own name completes, so rule.ID spells RuleID); a name no declaration spells, or one that two declarations spell with nothing to choose between them, is a finding. Aggregates, events, services, specifications, repositories, and factories state the same for themselves.
- bounded_context/code-held-by-one-context: A file of a bounded context's code belongs to no other context; two contexts hold the same code only under a recorded shared_kernel relation between them, because a boundary two models straddle is not a boundary.
- bounded_context/isolated: Code of one bounded context imports code of another only along a recorded relation between the two; an import between contexts the context map does not relate is a finding.
- context_relation/imports-follow-influence: Under a one-way kind (customer_supplier, conformist, anticorruption_layer, open_host_service, published_language) only the downstream context's code imports the upstream's; under partnership or shared_kernel both may import each other; under separate_ways neither imports the other.
- domain_isolation/model-imports-nothing-outside-itself: Code of a bounded context imports no code of a declared Zone that no context holds; whatever the architecture, dependencies run toward the model and never out of it. Without a declared Zone there is no outside to judge, and the invariant does not apply.
- domain_isolation/model-imports-no-usecase: The model of a bounded context imports no unit that declares a use case, a unit being the package or file that declares it.
- entity/identity: An entity declares a field whose type is its recorded identity, distinguishing it from every other object of its kind regardless of attributes.
- value_object/constructed-through-one-door: A value object with a recorded invariant declares a constructor: a function of its module that returns it, or a constructor or __init__ of its class, or a factory method on it named create, from, of, parse, new, or build (optionally prefixed with try or try_); the invariant is enforced there, so a value that violates it never exists.
- value_object/no-setters: A value object declares no method whose name begins with set; nothing changes a value after construction.
- invariant/enforced-at-every-mutation: Every constructor and every command of the root calls the ensure method of the aggregate's invariant, directly or through the root's own pure ensure-invariants dispatcher (ensureInvariants, EnsureInvariants, #ensureInvariants, ensure_invariants, or _ensure_invariants), so the invariant is evaluated at the completion of every state-mutating operation and a violation fails the operation; a root with no constructor has no door at which to enforce it. ArcLint's own convention, which no cited source states: "calls the ensure method of the aggregate's invariant, directly or through the root's own pure ensure-invariants dispatcher (ensureInvariants, EnsureInvariants, #ensureInvariants, ensure_invariants, or _ensure_invariants)".
- invariant/verifying-tests-declared: Every test an invariant's verified_by names is declared in its file: in Go, a test go test runs; in Python, a def test function or Class.test_name method; in Rust, a #[test] function top-level or inside a #[cfg(test)] module; in TypeScript, the name written in the file. Existence is checked, not proof.
- assertion/checked-by-its-operation: The owner of an assertion, the aggregate's root or the domain service, declares both the operation the assertion names and the checking method (assert followed by the key in the language's method case), and the operation calls the checking method. ArcLint's own convention, which no cited source states: "the checking method (assert followed by the key in the language's method case)".
- assertion/verifying-tests-declared: Every test an assertion's verified_by names is declared in its file: in Go, a test go test runs; in Python, a def test function or Class.test_name method; in Rust, a #[test] function top-level or inside a #[cfg(test)] module; in TypeScript, the name written in the file. Existence is checked, not proof.
- specification/satisfaction-method: A specification is a declared type carrying a satisfaction method (SatisfiedBy, satisfiedBy, satisfied_by, or is_satisfied_by).
- aggregate/protects-an-invariant (warning): An aggregate records at least one invariant; a boundary drawn around nothing that must stay consistent is not yet justified, and the finding asks whether the entry is an aggregate or a value.
- aggregate/root-declared: The root is one declared type spelled with the aggregate's name in the language's type case, found in the context's code; a type that can carry behaviour (a struct or named type in Go, a struct, enum, or named type in Rust, a class in TypeScript and Python) is the root ahead of an interface or alias of the same name, two such declarations with nothing to choose between them are a finding, and none is a finding at the recording.
- aggregate/invariants-enforced-by-root: For every recorded invariant of the aggregate the root declares the method that enforces it, ensure followed by the key in the language's method case (EnsureLinesFrozen, ensureLinesFrozen, ensure_lines_frozen); the enforcement lives on the root and nowhere else. ArcLint's own convention, which no cited source states: "ensure followed by the key in the language's method case (EnsureLinesFrozen, ensureLinesFrozen, ensure_lines_frozen)".
- aggregate/commands-named-for-behavior (warning): The root declares no method whose name begins with set; a change of state is a command named for what it does in the ubiquitous language, and a root made of setters is an anemic model whose rules live somewhere else.
- aggregate/references-by-identity: No constructor or command of one aggregate's root takes or returns another aggregate's root; what one aggregate needs of another it receives as an identity or a value. Field types are not yet observed, so a root held in a field is not seen, and an import alias hides a root of another package.
- aggregate/root-only-references: Nothing outside the aggregate holds a reference to a member other than the root; references to members are passed out for use within a single operation only.
- domain_event/declared: A recorded event is a declared type spelled with the event's name in the language's type case.
- domain_event/no-setters: An event declares no method whose name begins with set; a record of the past is not edited.
- domain_service/declared: A recorded service is a declared type spelled with the service's name in the language's type case.
- domain_service/not-held-by-aggregates: No aggregate root or member entity declares a field whose type is a recorded domain service; a service reaches an aggregate only as a parameter of one command.
- domain_service/records-an-assertion: A recorded domain service records at least one assertion, a guarantee of one of its operations; an invariant holds at all times for an aggregate or a value. The rule reads only the recording, never the code's interfaces or protocols.
- usecase/declared: A recorded use case names one operation of the application layer: a function or method spelled with its name, or a type spelled with its name whose methods run it.
- usecase/changes-one-aggregate (warning): A use case changes at most one aggregate.
- usecase/loaded-aggregates-have-repositories: Every aggregate a use case changes or reads records a repository.
- usecase/lists-every-aggregate-it-uses: A use case's code holds no repository of an aggregate the use case does not list under changes or reads. ArcLint's own convention, which no cited source states: "holds no repository of an aggregate the use case does not list".
- usecase/calls-its-domain-service: A use case that names decided_by calls an operation of that domain service.
- repository/declared: A recorded repository is a declared type (interface, or class in a language without interfaces) spelled with the recorded name in the language's type case, declared in the context's code. ArcLint's own convention, which no cited source states: "(interface, or class in a language without interfaces)".
- repository/not-called-from-aggregates: No method of an aggregate root or of its members calls a repository.
- factory/declared: A recorded factory is a declared type or function spelled with the recorded name in the language's case, declared in the context's code.
- domain_recording/text-within-word-limit: Every recorded text stays within its word limit: 40 words for the definition of an aggregate, entity, value object, domain event, domain service, or specification; 60 for a bounded context's definition; 40 for an invariant's or assertion's statement; 100 for the project description

### Repository-wide rules

- web/layers-point-downward: Zones layer highest first as ["web_app", "web_pages", "web_widgets", "web_features", "web_entities", "web_shared"]; a Zone never imports a higher layer Rationale: Web dependencies run from app through pages, optional widgets, features, entities, and shared; lower layers never import higher layers.
- web/standalone-is-an-entrypoint: Zone "web_standalone" is imported by no other Zone Rationale: No module imports standalone startup; a host invokes mount-web without importing browser auto-start code.
- web/pwa-lifecycle-is-opt-in: Zone "web_pwa" is imported only by ["web_standalone"] Rationale: Only standalone startup imports the PWA lifecycle; embedding Web must not implicitly install a service worker in the host's origin.
- dependencies/application-inward: Zones layer highest first as ["application", "domain"]; a Zone never imports a higher layer Rationale: Dependencies point inward: application, then domain.
- infrastructure/composition-only: Zone "infrastructure" is imported only by ["composition"] Rationale: Only composition imports infrastructure.
- delivery/cobra-factory-only: Zone "cobra_adapter" is imported only by ["cli_factory"] Rationale: Only the CLI factory imports the Cobra adapter.
- delivery/plain-report-factory-only: Zone "plain_report" is imported only by ["report_factory"] Rationale: Only the report factory imports the plain renderer.
- delivery/json-report-factory-only: Zone "json_report" is imported only by ["report_factory"] Rationale: Only the report factory imports the JSON renderer.
- delivery/lipgloss-report-factory-only: Zone "lipgloss_report" is imported only by ["report_factory"] Rationale: Only the report factory imports the Lipgloss renderer.
- delivery/mcp-sdk-factory-only: Zone "mcp_sdk_adapter" is imported only by ["mcp_factory"] Rationale: Only the MCP factory imports the Go MCP SDK adapter.
- delivery/vocab-codec-composition-only: Zone "vocab_codec_adapter" is imported only by ["composition"] Rationale: Only composition imports the domain workbench CLI codec adapter.
- dependencies/acyclic: dependencies among ["composition", "delivery", "infrastructure", "application", "domain"] contain no cycle Rationale: Dependencies among the top-level Zones contain no cycle.

### Extension rules

`.arclint/extensions/anti_slop.ts` default-exports the rule definitions: adapter-folder-isolation, no-adapter-vocabulary-leak, no-adapter-vocabulary-in-domain, context-folders-match-recording.
`.arclint/extensions/web_boundaries.ts` default-exports the rule definitions: web-source-layout, web-slice-isolation, web-public-interfaces.
<!-- arclint:agents:end -->

## Code hygiene

- Write zero code comments except compiler directives (`//go:generate`, `//go:embed`, `//go:build`).
- Never manually create or edit Markdown files unless explicitly requested; update generated documentation only through `make generate`.

## Design review (beta)

Before implementing or delegating a design on arclint, and when reviewing
one, run the `ddd-design-review` skill (`.agents/skills/ddd-design-review/`;
the `.claude/skills` copy comes from `make generate ONLY=skill-copies`).
It names where each decision and each change lives, checks that against
the meta-model and the declined rules, steelmans the opposite, and gives
a verdict per decision with tiered sources. Put its verdicts in every
delegated design brief.

## Finish gate

Before yielding a completed session or goal, run:

```bash
make check
```

or the same pair through mise:

```bash
mise run check
```

For read-only sessions (reviews, audits, anything that must not mutate
the tree), the gate is the non-mutating, network-free variant:

```bash
make check-ro
```

## Before a pull request

Before you open a pull request on arclint, or push more commits to one,
run the domain-sweep skill (`/domain-sweep`, beta) over the branch
against `main`. It reads every documentation, comment, help-text,
test-name and domain-recording line the branch adds or removes, and
places each rule it states through the domain-librarian. Record every
entry it places through `arclint domain define` before the pull request
is opened or updated, and answer each question it raises in the pull
request. The skill's one source is `.agents/skills/domain-sweep`;
`make generate ONLY=skill-copies` copies it to `.claude/skills/domain-sweep`.
