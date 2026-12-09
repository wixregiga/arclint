+++
title = "Rule reference"
description = "Every published Rule Type: its constraint key in rules.arclint.yaml, and a paste-ready example."
weight = 3
+++

The supported Constraints form a finite ArcLint-owned set. Configure them
in `rules.arclint.yaml`; Extensions do not add new types. The same shapes power
`arclint rules schema`, editor completion, and `arclint rules <id>`
detail output.

## The shape of a Rule

`rules:` is a map keyed by Rule ID. Every entry carries exactly one
constraint key, and the constraint key decides the Rule Type; an entry
with no constraint key is an Override of a Pattern rule or of a
[built-in rule](/docs/contracts/), keyed by that rule's id:

| constraint key | Rule Type | judges |
|---|---|---|
| `imports` | consumes | the Zones under `on` |
| `structure` | structure | the Zones under `on` |
| `naming` | naming | the Zones under `on`, narrowed by `files` |
| `content` | content | the Zones under `on` or the repository, narrowed by `files` |
| `uses` (+ `with`) | extension | the Zones under `on` or the repository, narrowed by `files` |
| `imported_by` | protected | the one Zone under `on` |
| `layers` | layers | the repository (the key names its Zones) |
| `independent` | independence | the repository (the key names its folders) |
| `acyclic` | acyclic | the repository (the key names its Zones) |

The common keys beside the constraint:

| key | meaning |
|---|---|
| `rationale` | optional authored reason for requiring the Constraint; it stays absent when none is supplied |
| `severity` | `error` (default), `warning`, or `info`; independent from Assurance |
| `time_limit` | `uses` only: how long the extension's check may run, such as `10s` or `1m30s`; default `5s` |
| `on` | one Zone name or a list; required, optional, or forbidden per the table above |
| `files` | one glob or a list narrowing the judged files; accepted by naming, content, and uses only |
| `exclude` | `{paths, zones, reason}`: files the Rule does not judge |
| `suppress` | `{paths, reason}`: files whose findings are kept but not active |

ArcLint derives the checkable proposition from the Constraint and its
scope. Rule detail prints it as `constraint`, separately from any authored
`rationale`.

A Rule ID is `LOCAL` or `NAMESPACE/NAME:LOCAL`, where the local part is
`segment/segment` in lower-case kebab. Repository Rules use bare local
IDs (`domain/stdlib-only`); Rules an extended Pattern distributes carry
the Pattern's namespace/name (`arclint/vertical:domain/stdlib-only`), so
two Patterns may distribute the same local ID without colliding. An
entry with no constraint key is an Override of a Pattern Rule; see
[Patterns](/docs/patterns/).

## zones

Name the parts of your repository; Rules refer to these names.

- where: top-level `zones:`

A Zone is a named set of files selected by path globs. A glob matches
files directly, and a glob naming a directory owns the whole subtree.
A Zone is logical: its globs may span many roots, and `*` in a
middle segment selects the same layer inside every slice of a
vertically sliced tree. Overlapping Zones are legal: a file may
belong to several at once. Three spellings are accepted: one glob, a
list of globs, or an object with `paths` and `description`. The
description is what `arclint context` and the generated `AGENTS.md` say
about the Zone, so give real Zones one.

```yaml
zones:
  cmd: "cmd/**"
  toolchain: ["Makefile", "go.mod", ".golangci.yml"]
  entities:
    paths: "internal/*/domain/**"
    description: "Every slice's domain layer; depends on nothing."
  transport: ["internal/*/http/**", "internal/*/grpc/**"]
```

Inspect declared Zones with `arclint context` (repository scope) or
`arclint context --zone <name>`.

## imports

What a Zone may import: other Zones, third-party, stdlib.

- constraint key: `imports`
- Rule Type: `consumes`
- Assurance: `exact`
- `on`: required

`internal` names declared Zones this Zone may import; absent means
unrestricted internal imports, and `[]` means no other declared Zone.
The owning Zone is always permitted implicitly. `external` and
`stdlib` are `allow` (default) or `forbid`.

```yaml
rules:
  entities/stdlib-only:
    rationale: "The entities layer imports no other Zone and no third-party package."
    on: entities
    imports:
      internal: []
      external: forbid
```

## structure

Paths that must exist (`require`) or must not (`forbid`).

- constraint key: `structure`
- Rule Type: `structure`
- Assurance: `exact`
- `on`: required

At least one non-empty `require` or `forbid` list is required. Each
`require` glob must match at least one member file; no member file may
match a `forbid` glob.

```yaml
rules:
  composition/entrypoint:
    rationale: "Every binary has a main.go, and the legacy tree is gone."
    on: composition
    structure:
      require: ["cmd/**/main.go"]
      forbid: ["internal/legacy/**"]
```

`each` derives the globs from a recorded vocabulary collection in
the domain file, resolving `{name:<case>}` once per recorded
term. The published sources are `domain.aggregates`, `domain.entities`,
`domain.value_objects`, `domain.events`, `domain.contexts`,
`domain.invariants`, `domain.assertions`, and `domain.specifications`;
the cases are `flatcase`, `snake_case`, `kebab-case`, `camelCase`, and
`PascalCase`. When nothing is recorded the Rule holds vacuously and its
proposition says so. Expansion recomputes that proposition while preserving
any Rationale the author supplied.

```yaml
rules:
  entities/aggregate-slices:
    rationale: "Every recorded aggregate owns a slice with its file, its repository interface, and its tests."
    on: entities
    structure:
      each: domain.aggregates
      require:
        - "internal/entities/{name:flatcase}/{name:flatcase}.go"
        - "internal/entities/{name:flatcase}/repository.go"
```

## naming

File names follow a case convention or regex.

- constraint key: `naming`
- Rule Type: `naming`
- Assurance: `exact`
- `on`: required; `files` accepted

Applies to the file stem (base name minus the final extension). Cases:
`kebab-case`, `snake_case`, `camelCase`, `PascalCase`, or
`regex:<pattern>`; combine alternatives with `|`. The constraint is the
case spec itself, or `{case: ...}`.

```yaml
rules:
  source/snake-case:
    rationale: "Go file names use snake_case."
    on: source
    files: "internal/**/*.go"
    naming: snake_case
```

## content

No line of a selected file matches a regular expression.

- constraint key: `content`
- Rule Type: `content`
- Assurance: `exact` for its pattern; rationale not checked
- `on`: optional (absent means the whole repository); `files` accepted

`forbid` is an RE2 pattern matched against every line of every
selected file. A match is a line-anchored Violation. This covers the
technology fences that used to need an Extension: no `panic`, no
`net/http` in the domain, one logging voice.

The check finds every line the pattern matches. Nothing checks that
the pattern covers what the `rationale` explains, so `rules`,
`context`, AGENTS.md, and `check` coverage say so beside the Rule. A
pattern narrower than its rationale passes in silence. `arclint rules
test` names every enabled content Rule without a failing case: write
at least one Rule Test whose `expect` holds a violation drawn from the
rationale.

```yaml
rules:
  domain/no-panic:
    rationale: "Domain code never panics; a representation that cannot become a value is an error."
    on: domain
    files: "internal/domain/**/*.go"
    content:
      forbid: '\bpanic\('

  source/slog-only:
    rationale: "The server logs through slog only."
    on: source
    files: "internal/**/*.go"
    content:
      forbid: '\bfmt\.Print|\blog\.(Print|Fatal|Panic)'
```

## built-in domain rules

Composed from the recorded domain, never spelled.

- constraint key: none; the id is the meta-model invariant (`aggregate/root-declared`, `invariant/enforced-at-every-mutation`, ...)
- Rule Type: `domain`
- Assurance: `exact`
- `on`: none; the recorded contexts and their aggregates locate the code, narrowed by a Zone only when the ruleset declares one spelled with the context's name

When the domain file records at least one context, the built-in
rules apply on their own: the aggregate has a root, the root declares
and calls an `Ensure` method per invariant key and an `Assert` method
per assertion key, a value object with an invariant has one
constructor, contexts import each other only along recorded relations.
`arclint rules` lists them with the origin `built in from the DDD
meta-model`. An entry under the id adopts one: severity, `disable`
with a reason, `exclude`, or `suppress`. See
[Domain Contracts](/docs/contracts/).

```yaml
rules:
  aggregate/protects-an-invariant:
    severity: error
  aggregate/references-by-identity:
    disable: "the legacy Order.Fulfill(Shipment) signature predates this rule; tracked in ISSUE-142"
```

## built-in word limit

Composed once the domain file holds any text it judges, the project
description alone included; never spelled.

- constraint key: none; the id is `domain_recording/text-within-word-limit`
- Rule Type: `word_limit`
- Severity: `error`
- Assurance: `exact`
- `on`: none; the Subject is the domain file

Every recorded text stays within its word limit: 40 words for the
definition of an aggregate, entity, value object, domain event, domain
service, or specification; 60 for a bounded context's definition; 40
for an invariant's or assertion's statement; 100 for the project
description. Each text over its limit is one finding at the line of
its entry in the domain file. `arclint domain define` refuses longer
text before it is written. `arclint rules` lists the rule with the
origin `built in from the word limits of the domain file`, and an entry
under its id adopts it the way it adopts a built-in domain rule. See
[Domain Contracts](/docs/contracts/).

## uses

Delegate enforcement to a named Extension.

- constraint key: `uses` with optional `with`
- Rule Type: `extension`
- Assurance: `heuristic`
- `on`: optional (absent means the whole repository); `files` accepted

`uses` is the extension rule name registered under
`.arclint/extensions` or supplied by an extended Pattern. `with` holds
parameters validated host-side against the extension's published
schema before any extension code runs. `time_limit` raises or lowers
how long the check may run (default `5s`); a check that runs out of
time is reported as not evaluated. See
[TypeScript extensions](/docs/extensions/).

```yaml
rules:
  entities/aggregates-encapsulate:
    rationale: "The struct of every recorded aggregate has no exported fields."
    on: entities
    files: "internal/entities/**/*.go"
    uses: aggregate-encapsulation
    with:
      root: "internal/entities"
```

## imported_by

Who may import one Zone.

- constraint key: `imported_by`
- Rule Type: `protected`
- Assurance: `exact`
- `on`: required, exactly one Zone

Protection is checked from the importer side. The Zone under `on`
may import itself; each Zone in the list may also import it. A file
is an allowed importer when any of its Zones is in that set. `[]`
means nothing else imports it.

```yaml
rules:
  infrastructure/composition-only:
    rationale: "Only composition imports infrastructure."
    on: infrastructure
    imported_by: [composition]
```

## layers

An ordered stack: a Zone imports only same or lower layers.

- constraint key: `layers`
- Rule Type: `layers`
- Assurance: `exact`
- `on`: not accepted

Orders Zones highest first. A Zone may import its own layer or
lower layers, never a higher one. At least two Zones, no duplicates.

```yaml
rules:
  dependencies/application-inward:
    rationale: "Dependencies point inward: application, then domain."
    layers: [application, domain]
```

## independent

Sibling folders selected by globs may not import each other.

- constraint key: `independent`
- Rule Type: `independence`
- Assurance: `exact`
- `on`: not accepted

Each glob selects member folders from observed files. A candidate is
dropped when a declared Zone owns that folder's subtree. When fewer
than two sibling folders remain (including when declared Zones exclude
candidates), the Rule evaluates as `not_applicable` rather than
conforming and emits a coverage diagnostic naming the matched folder
count and any owning Zones that excluded candidates.

```yaml
rules:
  features/independent:
    rationale: "Feature folders never import each other."
    independent: ["internal/*"]
```

## acyclic

No import cycles among the named Zones.

- constraint key: `acyclic`
- Rule Type: `acyclic`
- Assurance: `exact`
- `on`: not accepted

A list names the Zones to check (at least two); `{}` covers every
declared Zone. Inside a Pattern file, `{}` covers every Zone the
Pattern declares and nothing the adopting repository or another
extended Pattern adds, so a distributed Rule never judges Zones its
author never saw.

```yaml
rules:
  dependencies/acyclic:
    rationale: "Dependencies among the layer Zones contain no cycle."
    acyclic: [composition, delivery, infrastructure, application, domain]
```

## exclude and suppress

Both keys sit beside any constraint, and both are the whole content of
an Override. An Exclusion removes files from what the Rule judges; a
Suppression keeps the finding in the Assessment and in JSON output but
takes it out of the active count. Each carries a `reason` so the
decision stays inspectable in `arclint rules <id>`.

```yaml
rules:
  source/snake-case:
    rationale: "Go file names use snake_case."
    on: source
    files: "internal/**/*.go"
    naming: snake_case
    exclude:
      paths: ["internal/generated/**"]
      reason: "generated code keeps the generator's names"
    suppress:
      paths: ["internal/legacy/OldHandler.go"]
      reason: "renamed in the next release; tracked in AL-40"
```

## scan

Walk policy: excludes, testdata, unknown-import severity.

- where: top-level `scan:`

Tunes the tree walk and classification policy. `exclude` adds glob
patterns to the built-in skip set (`.git`, `.hg`, `.svn`, `.arclint`,
`vendor`, `node_modules`, and `testdata` unless included). The walker
never follows symlinks. `include_testdata: true` observes `testdata`
directories. `unknown_imports` sets what happens when an import
classifies neither internal, external, nor stdlib: `warn` (default),
`error`, or `ignore`.

```yaml
scan:
  exclude: ["gen/**"]
  include_testdata: false
  unknown_imports: error
```

## runtime

Which language targets produce Language Facts.

- where: top-level `runtime:`

A list of `go`, `ts`, `py`, and/or `rs`. `arclint init --languages` drafts
this block from the languages you select.

```yaml
runtime: [go, ts]
```

## domain

Which file records the project's Ubiquitous Language.

- where: top-level `domain:`, repository rulesets only

`file` is the path of the domain file from the directory that holds
`rules.arclint.yaml`, written with slashes and staying inside that
directory. Its extension names the format it is written in: `.yaml` or
`.yml` for YAML, `.cml` for CML. It is never `rules.arclint.yaml` itself,
not even through a link.

A ruleset that names no file records in the first of `domain.arclint.yaml`,
`domain.arclint.yml` and `domain.arclint.cml` that exists, and in
`domain.arclint.yaml` when none does. YAML comes first because YAML is the
preferred format. A default-named file that is not the domain file is
ignored, and every command says so on stderr: it names the ignored file and
the domain file, and asks you to name the one to use under `domain.file`,
or to remove the other. A ruleset that names a file uses it: the file is
the project's own choice, so every default-named file beside it is ignored
without a word.

Every command, hook, finding and report that names the domain file names
the one the project records in. `arclint init --domain <file>` writes the
key for every file it is given, `domain.arclint.yaml` included, because
naming the file is an explicit choice. `arclint domain convert <file>` moves a recorded domain to
another file and settles the key: it removes the key when the project finds
the new file by its name, and writes it otherwise. A
`.cml` file is read and edited as described in
[Domain files in CML](/docs/cml/); the JSON Schema for the domain file
applies to YAML domain files only. A Pattern never chooses a
repository's domain file, so a Pattern distribution file does not accept
`domain`.

```yaml
domain:
  file: docs/model.arclint.yaml
```

## extends

Adopt a Pattern's Rules by reference, binding its Zones to paths.

- where: top-level `extends:`

Each entry names one Pattern by exact reference and binds every Zone
the Pattern lists to the paths it owns here. The Pattern's Rules then
load under their namespaced IDs, and Overrides under those IDs adjust
severity or an extension Rule's `time_limit`, disable with a reason,
exclude, or suppress. The complete
adoption grammar lives in [Patterns](/docs/patterns/).

```yaml
extends:
  - pattern: arclint/vertical@0.1.0
    bind:
      domain: "internal/*/domain/**"
      application: "internal/*/application/**"
      infra: "internal/*/infra/**"
      app: "internal/app/**"
      shared: "internal/shared/**"
      composition: "cmd/**"
```
