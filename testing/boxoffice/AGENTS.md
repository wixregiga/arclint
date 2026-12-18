# boxoffice — agent guide

boxoffice is a small box office for live events, governed end to end by arclint.

## Orientation

IMPORTANT: ask arclint before reading around. `make arclint` builds the arclint binary at `.bin/arclint` and runs the check. The command surface, the contracts, and the recorded domain live in the architecture block at the bottom of this file.

## Conventions the rules don't spell out

- Hold expiry is lazy: no timers, no janitors; `now` is passed into the domain, and the clock is injected in app.
- Ids are minted in app (`newID` for holds and orders, `slugify` for events); entities receive them.
- No messaging machinery, ever: contexts meet inside features as plain calls (see placeorder).
- The organizer gate is one bearer token from config; an empty token keeps that side locked.

<!-- arclint:agents:begin -->
## Architecture contracts (arclint)

Enforced from rules.arclint.yaml: 66 rules over languages [go, typescript].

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

3 contexts, 3 aggregates, 6 value objects, 16 invariants.

- **catalog**: aggregates Event; value objects TicketTier, Price
- **ordering**: aggregates Order; value objects OrderLine, Attendee, Refund
- **capacity**: aggregates Capacity; value objects Hold

Relations: catalog → ordering (conformist); catalog → capacity (conformist); capacity → ordering (customer_supplier). Full text: `arclint domain`.

### Zones and their rules

- **composition**: Composition root: flags, wiring, the http server. (paths cmd/**)
  - imports only: app, features, entities, shared, web_embed
  - main-and-seed-present: contains files matching ["cmd/boxoffice/main.go", "cmd/boxoffice/seed.go", "cmd/boxoffice/version_test.go"] Rationale: The boxoffice binary has its main, its seed, and its version test.
- **app**: FSD app layer: chi router, handlers, DTOs, the organizer gate, and the in-memory repositories. (paths internal/app/**)
  - imports only: features, entities, shared
  - surface-tested: contains files matching ["internal/app/app.go", "internal/app/app_test.go", "internal/app/memory/memory.go"] Rationale: The app surface and its memory repositories exist with their tests.
- **features**: FSD features layer: use cases that change the world, one slice per use case, technology-free. (paths internal/features/**)
  - imports only: entities; external imports forbidden
  - use-cases-tested: satisfies extension rule "slice-files" (require: [{slice}.go, {slice}_test.go], root: internal/features) Rationale: Every use-case slice carries its named file and its tests.
  - technology-free (exact for its pattern; rationale not checked): contains no line matching /"net/http"|"log/slog"|"encoding/json"/ Rationale: Use cases name no transport, logging, or JSON package.
  - deterministic (exact for its pattern; rationale not checked): contains no line matching /time\.Now\(|math/rand/ Rationale: Use cases never read the clock or roll dice.
- **entities**: FSD entities layer: the domain aggregates. Domain logic only, enforced. (paths internal/entities/**)
  - imports no other zone; external imports forbidden
  - aggregate-slices (warning): contains files matching ["internal/entities/event/event.go", "internal/entities/event/repository.go", "internal/entities/event/event_test.go", "internal/entities/order/order.go", "internal/entities/order/repository.go", "internal/entities/order/order_test.go", "internal/entities/capacity/capacity.go", "internal/entities/capacity/repository.go", "internal/entities/capacity/capacity_test.go"] (derived from each recorded domain.aggregates) Rationale: Every recorded aggregate owns a slice with its file, its repository interface, and its tests.
  - technology-free (exact for its pattern; rationale not checked): contains no line matching /"net/http"|"log/slog"|"encoding/json"/ Rationale: The entities layer names no transport, logging, or JSON package.
  - no-panic (exact for its pattern; rationale not checked): contains no line matching /\bpanic\(/ Rationale: The entities layer never panics.
  - errors-name-their-subject (exact for its pattern; rationale not checked): contains no line matching /\bErr(NotFound|Invalid|Failed|Exists)\b/ Rationale: Entity errors name their subject; a bare ErrNotFound or ErrInvalid is forbidden.
  - deterministic (exact for its pattern; rationale not checked): contains no line matching /time\.Now\(|math/rand/ Rationale: The entities layer never reads the clock or rolls dice.
  - aggregates-encapsulate: satisfies extension rule "aggregate-encapsulation" (root: internal/entities) Rationale: The struct of every recorded aggregate has no exported fields.
  - no-store-machinery (exact for its pattern; rationale not checked): contains no line matching /"sync"/ Rationale: The entities layer imports no sync machinery.
- **shared**: FSD shared layer: kit the app layer builds on. (paths internal/shared/**)
  - imports no other zone; external imports forbidden
- **server_source**: Source-wide invariants for the Go server. (paths internal/**)
  - slog-only (exact for its pattern; rationale not checked): contains no line matching /\bfmt\.Print|\blog\.(Print|Fatal|Panic)/ Rationale: The server logs through slog only.
  - snake-case: file names use snake_case Rationale: Go file names use snake_case.
- **web_embed**: The built web app carried into the single binary behind the embedweb tag. (paths web/*.go)
  - imports no other zone; external imports forbidden
- **web_app**: FSD app layer on the web: router, providers, entry. (paths web/src/app/**)
  - imports only: web_pages, web_features, web_shared
- **web_pages**: FSD pages layer: one slice per screen. (paths web/src/pages/**)
  - imports only: web_features, web_shared
  - slices-export-public-api: satisfies extension rule "slice-files" (require: [index.ts], root: web/src/pages) Rationale: Every web page slice exports a public API through index.ts.
- **web_features**: FSD features layer: one slice per user interaction. (paths web/src/features/**)
  - imports only: web_shared
  - slices-export-public-api: satisfies extension rule "slice-files" (require: [index.ts], root: web/src/features) Rationale: Every web feature slice exports a public API through index.ts.
- **web_shared**: FSD shared layer: the api client, per-aggregate api files, and the ui kit. (paths web/src/shared/**)
  - imports no other zone
  - aggregates-speak-through-api (warning): contains files matching ["web/src/shared/api/event.ts", "web/src/shared/api/order.ts", "web/src/shared/api/capacity.ts"] (derived from each recorded domain.aggregates) Rationale: Every recorded aggregate owns one api file in the web shared layer.
- **vocabulary**: The recorded Ubiquitous Language of the box office. (paths domain.arclint.cml)
- **toolchain**: The build and lint surfaces the repo promises to keep. (paths Makefile .golangci.yml go.mod web/package.json)
  - gates-present: contains files matching ["Makefile", ".golangci.yml", "go.mod", "web/package.json"] Rationale: The build and lint gates the repo promises are present.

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

- fsd/slice-isolation: satisfies extension rule "fsd-slice-isolation" (layers: [internal/features, internal/entities, web/src/pages, web/src/features]) Rationale: Sibling slices within one FSD layer never import each other.
- dependencies/server-layers: Zones layer highest first as ["app", "features", "entities"]; a Zone never imports a higher layer Rationale: Server dependencies point inward: app, then features, then entities.
- dependencies/web-layers: Zones layer highest first as ["web_app", "web_pages", "web_features", "web_shared"]; a Zone never imports a higher layer Rationale: Web dependencies point inward: app, then pages, then features, then shared.
- dependencies/acyclic: dependencies among ["composition", "app", "features", "entities", "shared", "web_embed", "web_app", "web_pages", "web_features", "web_shared"] contain no cycle Rationale: Dependencies among the layer Zones contain no cycle.

### Extension rules

`.arclint/extensions/boxoffice.ts` default-exports the rule definitions: fsd-slice-isolation, slice-files, aggregate-encapsulation.
<!-- arclint:agents:end -->
