+++
title = "Getting started"
description = "Install, init, check: contracts enforced in two minutes."
weight = 1
+++

## Install

arclint is one static binary (CGO disabled). Build it from source with
Go:

```bash
git clone https://github.com/wixregiga/arclint && cd arclint
make build   # produces ./arclint
```

Or run it as a container. The image is built from `scratch` (the binary
is self-contained; the TypeScript extension runtime is in-process), and
the default command checks the mounted repository:

```bash
make docker
docker run --rm -v "$PWD":/repo "arclint:$(cat cmd/arclint/VERSION)"
```

The CLI binary and image tag both use `cmd/arclint/VERSION`.

## Initialize a repository

```bash
cd ~/projects/your-repo
arclint init
```

`init` drafts a `rules.arclint.yaml` from explicit language choices. It does not
scan the tree. The no-flag default is `--pattern bare`: a commented
single-zone draft. Default languages is `go`. Pass others with
`--languages`:

```bash
arclint init --languages go,ts
```

Adopt a Pattern instead of starting bare:

```bash
arclint init --pattern arclint/hexagonal@0.1.0-beta.3   # or --pattern hexagonal, or --pattern vertical
```

That writes a `rules.arclint.yaml` whose `extends` block pins the Pattern by
exact reference and binds each Pattern Zone to the paths the Pattern
suggests; edit the bindings to match your tree. Nothing is copied into
`.arclint/extensions`: the Pattern's Rules and Extensions load by
reference on every run. `--pattern bare` writes only the draft ruleset.
An existing `rules.arclint.yaml` is refused unless you pass `--force`.

A repository that already has a `rules.arclint.yaml` adds a Pattern with
`install` instead, which extends the file in place and keeps its
comments:

```bash
arclint patterns                      # what resolves offline
arclint patterns install vertical     # extend rules.arclint.yaml with an embedded Pattern
arclint patterns install acme/layers  # fetched from the Registry, vendored, then extended
```

A Pattern the binary does not embed is vendored under
`.arclint/patterns/<namespace>/<name>/` with a manifest before the
ruleset extends it, so `arclint check` never touches the network. See
[Patterns](/docs/patterns/) for vendoring, Registries, and publishing
your own.

Accepted values for `--languages` are `go`, `ts`, `py`, and `rs`
(comma-separated).

On success:

```
wrote /path/to/rules.arclint.yaml
next: declare your zones, then run `arclint check .`
```

The bare draft sets `runtime`, one Zone `source` covering `**`, and
one vacuously satisfied `imports` Rule so the file loads and `check`
stays clean until you split Zones:

```yaml
# ArcLint architecture contracts.
# Grow this file zone by zone: declare real Zones under `zones`,
# then state what each may import under `rules`.
# Query commands: arclint rules [selector] · arclint context <path>

runtime: [go]

scan:
  # error | warn | ignore for imports that classify neither stdlib,
  # internal, nor declared in the dependency manifest.
  unknown_imports: warn

zones:
  # A Zone is a name and the paths it owns: one glob, a list of globs,
  # or {paths, description}. Split into real Zones as the architecture
  # takes shape.
  source: "**"

rules:
  # Every Rule has an id, the Zone(s) it judges under `on`, and exactly
  # one constraint: imports, structure, naming, content, layers,
  # imported_by, independent, acyclic, or uses.
  source/dependencies:
    rationale: "Source imports no other declared Zone."
    on: source
    imports:
      # An allow-list of other declared Zones. Empty means this Zone
      # may import no other declared Zone; with one Zone this is
      # vacuously true and starts binding the moment you split Zones.
      internal: []
```

A grown file reads the same way, one Rule per Constraint. An optional
`rationale` explains why the author requires it. Rule `description`, used
in the examples here, remains a deprecated alias; using both keys is
rejected. Zone descriptions are unchanged:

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
      internal: []
      external: forbid

  domain/no-panic:
    rationale: "Domain code never panics."
    on: domain
    files: "internal/domain/**/*.go"
    content:
      forbid: '\bpanic\('

  application/through-ports:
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

When you add TypeScript Extensions later, `arclint sdk init` writes
`arclint.d.ts` and `tsconfig.json` under `.arclint/extensions`.

## Check

```bash
arclint check .
arclint check . --format json   # Diagnostic array for CI
```

Human output lists active Violations and operational or coverage
Diagnostics, then a summary line:

```
0 active finding(s) · 0 suppressed · 0 baselined · 1 rule(s) applied
```

Exit codes: `0` clean, `1` when the gate fails (an active error-severity
Violation or an error-severity operational Diagnostic), `2`
configuration or usage error, `3` when an extension Rule timed out or
failed and was not evaluated (the rest of the report still prints).

Optional flags: `--only` / `--exclude` (Rule ids, prefixes, or patterns)
and `--no-baseline` to evaluate without subtracting the committed
baseline.

## Adopt an existing repository

A repo with history usually has Violations on day one. Capture them
instead of fixing everything first:

```bash
arclint baseline capture   # writes .arclint/baseline.v2.json
arclint check .
```

`baseline capture` reports how many findings it adopted, for example
`baseline captured: 1 finding(s) across 1 applied rule(s)`. After
capture, a clean human summary looks like
`0 active finding(s) · 0 suppressed · 1 baselined · 1 rule(s) applied`.

Commit the baseline file. From then on only new findings fail the run;
baselined findings stay counted. When adopted findings disappear, check
prints a coverage note so you can shrink the snapshot:

```
coverage: baseline: 1 adopted finding(s) no longer occur; refresh the baseline
```

```bash
arclint baseline refresh   # drops stale entries after comparison
```

## Adjust the zones

Zone boundaries are yours. Edit the `zones:` block in `rules.arclint.yaml`,
then inspect what binds where:

```bash
arclint context                          # repository scope
arclint context path/to/file.go          # everything binding a path
arclint context --zone source            # one declared Zone
arclint context path/to/file.go --full   # the whole recorded domain too
```

`context` reports scope, languages, configured Rule count, each Zone's
paths and import allow-list, and the Rules that apply. With a domain
file present (the one `rules.arclint.yaml` names under `domain.file`, else
the first of `domain.arclint.yaml`, `domain.arclint.yml` and
`domain.arclint.cml` that exists) it also lists the part of the recorded
domain declared in the scope, each contract ending with the
declaration that carries it or the word `missing` or `unanchorable`,
then, under `used here`, the recorded entries the scope's code calls or
holds with the lines that reach them, and closes with the unanchored
contracts grouped by owner and cause; `--full` lists the whole model. Re-run `arclint check .` when the
Zones look right.

## Inspect Rules and schema

```bash
arclint rules                          # one line per configured Rule
arclint rules source/dependencies      # full detail for one Rule
arclint rules schema                   # JSON Schema for rules.arclint.yaml
```

For editor completion, write a local copy of the schema and point a YAML
language server at it:

```bash
arclint rules schema --write           # .arclint/schemas/rules.arclint.schema.json
```

```yaml
# yaml-language-server: $schema=.arclint/schemas/rules.arclint.schema.json
```

`arclint init` writes that modeline when the local copy exists;
otherwise it names the published copy, kept identical to
`arclint rules schema` by a drift test:

```yaml
# yaml-language-server: $schema=https://raw.githubusercontent.com/wixregiga/arclint/main/docs/schemas/rules.arclint.schema.json
```

`arclint domain schema --write` does the same for a YAML domain file
(`domain.arclint.yaml` by default). The schema applies to YAML domain files
only; a domain file can also be written in CML, the Context Mapper language,
which has no JSON Schema (see [Domain files in CML](/docs/cml/)).

## Local agent setup

To keep a coding agent on the domain workflow, run
`arclint agents hooks install` in your project. The
[agent hooks](../agent-hooks/) advise Claude Code, Codex and Antigravity when observed
work skips `arclint context`, the domain recording or `arclint check`. The
guide explains host trust, WSL projects and what the hooks observe. ArcLint
uses this same feature for its own development.

`arclint init` remains ruleset-only.
