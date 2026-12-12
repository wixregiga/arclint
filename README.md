# ArcLint

**Keep the decisions behind your code visible.**

ArcLint is an architecture and domain linter for developers and coding agents. It ships as a single offline static binary for Go, TypeScript, Python, and Rust: it shows what rules apply before you edit a file, and checks the result against the architecture boundaries and domain model you keep in the repository.

## Would you know what not to simplify?

Imagine you're changing a voting bot. A group can raise the number of times someone may be nominated again. You find two checks side by side in `Renominate`:

```go
if err := next.AssertBannedPersonNeverRenominated(person); err != nil {
    return nil, err
}
if err := next.AssertRenominatedWithinRenominationLimit(person); err != nil {
    return nil, err
}
```

Why keep both? Because raising the limit should **never lift a permanent ban**. The count can change what someone is allowed to do today. It can't undo a decision made last month.

That distinction is easy to lose. When this behavior was designed, an agent recommended the simpler option: just count against the current limit. The product owner chose otherwise.

You didn't need that design discussion to spot the distinction in the code. That's the point.

## What ArcLint checks

Those checks are backed by assertions recorded in the repository's domain file (`domain.arclint.yaml`):

```yaml
assertions:
  banned-person-never-renominated:
    on: Renominate
    statement: A Person banned from renomination may never be renominated again.
    verified_by:
      - internal/nominations/domain/group_test.go:TestBannedPersonNeverRenominated
  renominated-within-renomination-limit:
    on: Renominate
    statement: A Person may only be renominated while they have fewer renominations than the Group's renomination limit.
    verified_by:
      - internal/nominations/domain/group_test.go:TestRenominatedWithinRenominationLimit
  final-rejection-bans-renomination:
    on: Finalize
    statement: Rejecting a Person's final allowed renomination permanently bans them from renomination.
    verified_by:
      - internal/nominations/infra/sqlite/renomination_store_test.go:TestRenominationBanIsPermanent
```

Before anyone edits `nominate.go`, `arclint context internal/nominations/domain/nominate.go` surfaces the governing zones, rules, and both assertions anchored on `Renominate`, so neither check looks like accidental duplication.

After an edit, ArcLint's built-in domain rules verify that the aggregate root declares `Renominate` and each `Assert<Key>` method, and that `Renominate` itself calls each check on its owner. Remove one of those calls while the contract still requires it, and `arclint check .` fails (exit `1`) with a finding pointing at `Renominate` and the missing assertion check.

A method with the right name can still have the wrong body. ArcLint checks declarations and call wiring, not whether a method's implementation enforces its statement. For tests listed under `verified_by`, ArcLint verifies that each named test is declared in its test file, without running it or judging what it tests. That is why `final-rejection-bans-renomination` names `TestRenominationBanIsPermanent` (a persistence test that reopens the store with a higher limit): ArcLint catches a deleted or renamed test, and `go test` proves the behavior at runtime.

ArcLint evaluates two kinds of contracts, independently or together:

- **Architecture rules** in `rules.arclint.yaml`: zone import boundaries, dependency layers, protected zones, acyclicity, sibling independence, required or forbidden paths, file naming, forbidden line patterns, and sandboxed TypeScript extensions.
- **Built-in domain contracts** from `domain.arclint.yaml` or `domain.arclint.cml`: the moment you record bounded contexts, aggregates, entities, value objects, invariants, assertions, services, specifications, events, or context-map relations, 27 built-in DDD meta-model rules and a word-limit rule apply automatically, with no pattern to install.

## Start with one decision

You don't need a domain model to start. Pick one boundary you keep explaining in code review, such as "the domain must never import infrastructure or third-party packages." Define a zone for the domain and restrict its imports. New files matching that zone inherit the rule.

```sh
arclint init                                       # Draft a rules file, then edit it
arclint context internal/payment/domain/payment.go # See what governs a file before editing
arclint check .                                    # Check the implementation
```

- **Working with agents?** Generate guidance from the rules you enforce with `arclint agents md --write`, install the domain-librarian skill with `arclint agents skill`, and add [workflow hooks](docs/site/content/docs/agent-hooks.md) that remind Claude Code, Codex, and Antigravity to consult context, record domain changes, and run checks.
- **Modeling a domain?** Record terms, aggregates, invariants, and assertions in YAML or CML. Explore, edit, and draft features against your ubiquitous language in ArcLint Studio with `arclint map serve`. See [Domain contracts](docs/site/content/docs/contracts.md).
- **Adopting an existing codebase?** Capture a reviewable baseline with `arclint baseline capture` so only new findings fail checks while adopted debt stays counted.
- **Sharing conventions?** Start with the built-in `arclint/hexagonal` or `arclint/vertical` pattern, test your own rules with `arclint rules test`, or add a sandboxed TypeScript extension (no Node or npm required).

## Install

Beta releases currently provide static Linux binaries for amd64 and arm64.
Choose a version from [GitHub Releases](https://github.com/wixregiga/arclint/releases),
then download and verify the archive for the current machine:

```bash
version="0.1.0-beta.1"
case "$(uname -m)" in
  x86_64) arch="amd64" ;;
  aarch64 | arm64) arch="arm64" ;;
  *) echo "unsupported architecture: $(uname -m)" >&2; exit 1 ;;
esac

base="https://github.com/wixregiga/arclint/releases/download/v${version}"
archive="arclint_${version}_linux_${arch}.tar.gz"
curl -fLO "${base}/${archive}"
curl -fLO "${base}/checksums.txt"
sha256sum --ignore-missing -c checksums.txt

mkdir -p "$HOME/.local/bin"
tar -xzf "$archive"
install -m 0755 arclint "$HOME/.local/bin/arclint"
rm arclint "$archive" checksums.txt
arclint --version
```

`$HOME/.local/bin` must be on `PATH`. Beta releases are prereleases and may
change before arclint reaches a stable version. On macOS or other platforms,
build the static binary from source (`make build`) or run it in Docker
(`make docker`); see [Getting started](docs/site/content/docs/getting-started.md).

## Quickstart

```bash
arclint init       # draft a commented starter rules.arclint.yaml
arclint check .    # evaluate it
```

Grow the starter zone by zone. A zone is logical, not a folder:
`internal/*/domain/**` is the domain layer of every vertical slice, and
a list of globs gathers files from as many roots as you like. A real
contract set is one map of rules, each keyed by its id, each carrying
one Constraint and, optionally, an authored Rationale explaining why it
belongs in the architecture:

```yaml
runtime: [go]

zones:
  domain:
    paths: "internal/domain/**"
    description: "Aggregates and domain values; stdlib-only."
  application:
    paths: "internal/application/**"
    description: "Use cases coordinating domain objects through ports."
  infrastructure: "internal/infrastructure/**"
  composition: "cmd/**"

rules:
  domain/stdlib-only:
    rationale: "The domain imports no other Zone and no third-party package."
    on: domain
    imports:
      internal: []        # may import no other declared zone
      external: forbid

  domain/no-panic:
    rationale: "Domain code never panics."
    on: domain
    files: "internal/domain/**/*.go"
    content:
      forbid: '\bpanic\('

  application/inward:
    rationale: "Use cases import only the domain."
    on: application
    imports:
      internal: [domain]
      external: forbid

  infrastructure/composition-only:
    rationale: "Only composition imports infrastructure."
    on: infrastructure
    imported_by: [composition]

  dependencies/acyclic:
    rationale: "Zone dependencies contain no cycle."
    acyclic: {}
```

A Rule's `rationale` records the author's reason for the Constraint.
ArcLint derives the checkable proposition from the Constraint and its
scope. When no Rationale is supplied, none is invented.

Or adopt a pattern by reference and bind its zones to your tree. Two
are built in: `arclint/hexagonal`, ports and adapters for Go,
TypeScript (Effect v4 opts in), Python, and Rust, and `arclint/vertical`,
feature slices for Go. `arclint patterns install vertical` writes this for
you; its rules load under its namespace, and you override them in
place:

```yaml
runtime: [go]

extends:
  - pattern: arclint/vertical@0.1.0
    bind:
      domain: "internal/*/domain/**"
      application: "internal/*/application/**"
      infra: "internal/*/infra/**"
      app: "internal/app/**"
      shared: "internal/shared/**"
      composition: "cmd/**"

rules:
  arclint/vertical:shared/concerns:
    severity: warning
  arclint/vertical:domain/no-context:
    disable: "context is threaded through domain services on purpose"
```

## Rule types

The finite, arclint-owned set. Extensions plug into it; they never
extend it. The constraint key a rule carries decides its type:

| constraint key | type | constraint shape |
|---|---|---|
| `imports` | consumes | what a zone may import: internal allow-list, external and stdlib policy |
| `structure` | structure | files a zone must contain or must not contain (globs; `each:` expands them per recorded domain term) |
| `naming` | naming | file-name case vocabulary (`snake_case`, `kebab-case`, `camelCase`, `PascalCase`, `regex:`) |
| `content` | content | no line of the selected files matches a regular expression |
| `uses` + `with` | extension | enforcement supplied by a TypeScript extension |
| `imported_by` | protected | who may import one zone |
| `layers` | layers | zones ordered highest first; imports go same-or-lower only |
| `independent` | independence | sibling folders never import each other |
| `acyclic` | acyclic | no dependency cycles among declared zones |

Built-in `domain` rules (27 rules from the DDD meta-model) and the built-in
`word_limit` rule carry no constraint key: they compose automatically whenever
a domain file records terms or text, and are configured only through Overrides
under their rule IDs (severity, `disable` with a reason, `exclude`, or
`suppress`).

Import analysis is exact, never heuristic: Go classification follows
the toolchain (embedded `go list std` table, module-path ownership,
replace directives, go.work), TypeScript follows its manifests and the
`paths` and `baseUrl` aliases of the `tsconfig.json` or `jsconfig.json`
that owns each file, chosen the way the TypeScript editor chooses it,
Python follows its manifests, Rust follows `Cargo.toml` workspaces and
crates (`mod`, `use`, `pub use`, `extern crate`, unshadowed
root-qualified inline paths, and the built-in standard crate roots
`std`, `core`, `alloc`, `proc_macro`, and `test`), and Go, TypeScript,
and Python embed generated stdlib tables, an obligation the ruleset
itself enforces for Go.

## Authoring rules

The loop is schema-guided, trialed live, then pinned:

1. **Edit with the schema.** [docs/schemas/rules.arclint.schema.json](docs/schemas/rules.arclint.schema.json)
   describes the complete accepted rules.arclint.yaml grammar. It is also
   printed by `arclint rules schema`, and drift-tested so runtime
   validation and the published schema accept the same documents.
   `arclint rules schema --write` puts a local copy at
   `.arclint/schemas/rules.arclint.schema.json`, and `arclint init`
   points a fresh ruleset's modeline at whichever copy exists:

   ```yaml
   # yaml-language-server: $schema=.arclint/schemas/rules.arclint.schema.json
   ```

2. **Trial it on the real repository.** `arclint check --only <id>`
   evaluates just that rule; patterns like `domain/*` work (and the
   prefix `arclint/vertical:` narrows to what that extended pattern
   distributes), and observation narrows to the facts the selected
   rules declare.

3. **Write a test for it.** A rule test is one YAML file under
   `.arclint/tests/`: a set of inline example files plus the complete
   findings you expect the rule to produce on them, run through the
   real parsers by `arclint rules test`. Start with an empty
   `expect: []`; failures print ready-to-paste entries, and you adopt
   the intended ones. An empty list that stays empty asserts complete
   conformance. This repository's own tests under
   [.arclint/tests](.arclint/tests) were authored exactly this way:

   ```yaml
   # .arclint/tests/sole-aggregate-forbids-second.yaml
   rule: "domain/rule-is-sole-aggregate"
   files:
     internal/domain/rule/root.go: |
       package rule
     internal/domain/pattern/pattern.go: |
       package pattern
   expect:
     - kind: violation
       path: internal/domain/pattern/pattern.go
       message: "path forbidden by structure rule \"internal/domain/pattern/**\" of Zone \"domain\""
   ```

## Extensions

Custom enforcement is TypeScript under `.arclint/extensions/`,
transpiled in-process by esbuild and executed on a deterministic
sandbox (sobek): no npm, no Node, no filesystem or network access, and
host-controlled clock and randomness. Parameters are validated
host-side against the schema the extension publishes, before any
extension code runs. The showcase in this repository,
[.arclint/extensions/web_boundaries.ts](.arclint/extensions/web_boundaries.ts),
registers `web-source-layout`, `web-slice-isolation`, and
`web-public-interfaces` using `ctx.files()` and `ctx.imports()` to enforce
FSD boundaries on `web_source` in `rules.arclint.yaml`:

```yaml
web/slices-are-independent:
  rationale: "Sibling slices remain independently understandable; compose their behavior in a higher layer."
  on: web_source
  uses: web-slice-isolation
```

Patterns carry their own extensions: extend `arclint/vertical@0.1.0`
and its rules find `vertical/forbid-imports` without any file landing
in your tree.

Extensions see exactly the subjects the rule's scope selects;
findings outside that scope are rejected. The capability surface is
one interface for every language: `ctx.files`, `ctx.read`,
`ctx.imports`, `ctx.facts`, `ctx.zones`, `ctx.zoneOf`, `ctx.domain`,
and `ctx.caseTerm`, with the same normalized shapes for Go, TypeScript,
Python, and Rust. Declarations use a closed cross-language vocabulary:
`go/parser` and Go's standard type checker for Go, and pinned
tree-sitter grammars for TypeScript, Python, and Rust (embedded per the
Makefile's grammar-subset tags), deterministic everywhere. Extension
evidence is treated as heuristic: findings gate as suspected
violations, and absence of findings is undetermined, never proof of
conformance.

## Working with agents

Install the workflow hooks for Claude Code, Codex and Antigravity in a project using ArcLint:

```sh
arclint agents hooks install
arclint agents hooks status
```

The hooks advise the agent when observed work skips a step of the workflow:
`arclint context` before changing files, recording a new or changed meaning in
the domain file before implementing it, and `arclint check .` before
finishing. Each reminder is given once, and the hooks never block a tool call.
In a git work tree, files changed through the shell get the same advice right
after the command in Claude Code, and at the next prompt, edit or turn end in
Codex. Antigravity delivers advice at the next model invocation. Installation writes one
command, which runs the installing `arclint` by its path, into each host's user configuration, so the hooks run in
every project and worktree, and keeps every other setting. Codex runs it after
you trust it in `/hooks`. See
[agent hooks](docs/site/content/docs/agent-hooks.md).

Three commands do the agent-facing work:

- `arclint context <paths...>`: give it the files an agent touched
  (and/or `--zone <names>`) and one payload answers what governs the
  set: each path mapped to its owning zones, each involved zone
  once, and the union of applicable rules with the scope parts that
  pulled them in, boundary rules included. With a recorded domain it
  adds the contexts, terms, and contracts that anchor into those
  files (each contract marked with the declaration carrying it or
  `missing` or `unanchorable`), lists `used here` (recorded entries the
  scope's code calls or holds, with the lines that reach them), and
  closes with the unanchored contracts so they cannot be skimmed past;
  `--full` lists the whole model. Bare `arclint context` explains the
  repository instead: every zone and its import policy, the rule kinds
  in use with their meanings, the unknown-imports posture, and the whole
  recorded domain (`--dependencies` adds observed imports across
  configured languages).
- `arclint agents md --write`: generates the AGENTS.md block from the
  ruleset (this repository's [AGENTS.md](AGENTS.md) is produced this
  way), so the agent-facing context cannot drift from the enforced
  contract. `arclint agents skill` writes the domain-librarian skill
  where Codex (`.agents/skills`) and Claude Code (`.claude/skills`)
  load project skills.
- `arclint domain`: inspects and maintains the project's ubiquitous
  language in a committed domain file: bounded contexts,
  entities, aggregates, value objects, invariants, and events, with a
  published JSON Schema for YAML domain files (`arclint domain schema`).

The domain file is the one `rules.arclint.yaml` names under `domain.file`;
when it names none, it is the first of `domain.arclint.yaml`,
`domain.arclint.yml` and `domain.arclint.cml` that exists, and
`domain.arclint.yaml` when none does. It can be written in YAML or in CML, the
language of [Context Mapper](https://contextmapper.org/), so Context
Mapper's tools read the same model. arclint parses CML itself, with no Java
or Context Mapper installation. `arclint domain convert domain.arclint.cml`
moves a project to CML, and `arclint domain export` writes a copy. See
[Domain files in CML](docs/site/content/docs/cml.md).

## Outcomes and exit codes

A good linter answers some basic questions about its rules:

- Can I ignore this? Severity is configured per rule and decides
  whether a finding gates: `error`, `warning`, or `info`.
- Is this a false positive? Every rule type states its assurance.
  Built-in import, tree, graph, and domain rules are `exact`. Content
  rules are `exact for its pattern; rationale not checked`. Extension
  findings are always treated as `heuristic` and gate as suspected
  violations.
- Does it check what it says it checks? Every evaluation ends in
  exactly one outcome: `conforms`, `violates`, `suspected_violation`,
  `undetermined`, `unsupported`, `not_applicable`, or `failed`. What
  wasn't checked shows up as `undetermined` or `unsupported` instead
  of passing quietly.

These questions are answered on every run, for every rule. Severity
and assurance are independent.

Exit codes: `0` clean, `1` error-severity findings, `2` configuration
or usage error, `3` when `check` printed its report but an extension
rule timed out or failed and was not evaluated. `3` wins over `1`.

## Baseline

Adopted debt lives in a committed, reviewable baseline
(`.arclint/baseline.v2.json`): `baseline capture` adopts current
findings, `check` reports only new ones and counts the covered rest,
`baseline refresh` drops entries that no longer occur.

## Commands

```
check [path]        evaluate the repository (--no-baseline, --only/--exclude <selectors>)
rules [selector]    list the configured rules; one match shows the complete rule
rules schema        print the JSON Schema for rules.arclint.yaml; --write puts it under .arclint/schemas (--dir)
rules test [name]   run the rule tests under .arclint/tests; failures exit 1
context [paths...]  the architecture, or everything binding the given paths (--zone, --full, --dependencies)
domain              inspect and maintain the project's ubiquitous language (init/overview/list/show/explain/define/remove/convert/export/schema)
map serve [path]    serve ArcLint Studio (Language, Map, and Features views) in a browser (--addr)
agents hooks        install/status the Claude Code, Codex and Antigravity workflow hooks; event answers a host
agents md           architecture block; --write installs it in AGENTS.md
agents skill        domain-librarian skill for Codex and Claude Code, and the domain schema
baseline capture    adopt current findings   ·  baseline refresh: drop stale entries
patterns            list the patterns that resolve offline: embedded, vendored, authored (--remote lists a registry)
patterns install    extend rules.arclint.yaml with one pattern; vendors it first when it came from the registry
patterns vendor     copy one pattern under .arclint/patterns/<namespace>/<name>/ with its manifest
patterns export     publish one pattern into a registry tree on disk (--dir)
sdk init            write arclint.d.ts + tsconfig.json for extension authors
init                draft a starter rules.arclint.yaml (--pattern bare|<reference> --languages go,ts,py,rs --domain <path> --force)
completion <shell>  shell completion with live rule ids and zone names (bash|zsh|fish|powershell)
```

`--format human|json` selects one renderer for every semantic command
report. Human output uses color only on a terminal; `--no-color` or
`NO_COLOR` selects the byte-stable plain renderer. Schema and generated
markdown commands keep their raw output contracts.

A selector is an exact rule id, an id prefix, or a `path.Match`
pattern (`domain/*`, or the prefix `arclint/vertical:`); an exact id
wins over expansion, and a selector matching nothing is a loud error,
never a silent no-op.
`--only` and `--exclude` take several, comma or space separated, with
exclusion winning.

## Developing

Studio opens with `arclint map serve` in the adopting project. Its Language
view writes the configured domain recording, Map shows the same concepts and
connections, and Features drafts feature prose under `.arclint/studio/features`
with that language at hand. A project can start without a domain file.
Installed binaries include Studio and need no Node runtime.

```bash
mise install             # pinned Go tooling and Node for Web development
make web-install         # locked Studio development dependencies
cd web && npx playwright install chromium && cd ..
make ci                  # Go, Web, browser, schema and architecture checks
go test -short ./...     # the quick loop, network suite skipped
make bench               # cold start and large-repo timings
make generate ONLY=web   # rebuild and embed Studio after Web source edits
```

This repository is checked by its own ruleset on every CI run
(the self-check in `make ci`), so the architecture below is enforced, not just
described. The codebase follows the rules it ships:

- `internal/domain`: the Rule aggregate, vocabulary and meta-model,
  conformance, adoption, baseline, distribution, and agent workflow
  guidance; stdlib-only, invalid values unconstructible.
- `internal/application`: action-named use cases behind ports.
- `internal/infrastructure`: outbound adapters: ruleset loading,
  observation, language facts, baselines, patterns, the extension
  runtime.
- `internal/delivery`: the framework-neutral CLI; Cobra is sealed
  inside one adapter behind a factory.
- `cmd/arclint`: the composition root.
- `web`: ArcLint Studio, a Vite/React/TypeScript browser app organized by
  FSD layers, embedded into the Go binary, and checked by the same
  `rules.arclint.yaml`.
- Verification lives beside what it verifies: the Go adapter carries
  a toolchain suite proving classification against `go list` over
  pinned real repositories (part of the normal test run, skipped under
  `-short`), and the domain glob matcher carries a committed reference
  truth table.

Product documentation lives under [docs/site](docs/site). The generated
[AGENTS.md](AGENTS.md) carries the architecture contracts for agents.
