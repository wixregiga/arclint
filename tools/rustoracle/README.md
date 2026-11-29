# Rust resolution oracle

Tools for inspecting ArcLint's Rust `LanguageFacts` output, comparing exported
reference queries against `rust-analyzer`, running offline comparator tests,
and benchmarking repository analysis phases.

## Export raw facts (`tools/rustoracle`)

Run from the repository root with Go installed:

```sh
go run -tags "grammar_subset grammar_subset_typescript grammar_subset_tsx grammar_subset_python grammar_subset_rust" \
  ./tools/rustoracle docs/examples/rs
```

The command walks `<repository-root>` (skipping `.git`, `target`, `node_modules`,
`.claude`, `dist`, and `coverage`), invokes `rust.NewProducer().Facts` for
`FactResolvedCalls` and `FactFieldTypes`, validates `conformance.NewObservations`,
and writes `{Root, Files, Facts}` as JSON to stdout.

## Compare against `rust-analyzer` (`compare.py`)

Run from the repository root with Go, Python 3.11+, and `rust-analyzer`
installed (uses only the Python standard library):

```sh
python3 tools/rustoracle/compare.py docs/examples/rs \
  --output rust-oracle.json \
  --rust-analyzer rust-analyzer
```

The driver invokes `TestExportRustOracle` (build tag `rustoracle`) to export
every `call` Target (`textDocument/definition`), non-zero `receiver`
(`textDocument/typeDefinition`), field/return `Type` (`textDocument/definition`),
and field `holds` (`textDocument/definition`) reference along with exported
`Declarations` into `<output>.queries.json` (including `undetermined` entries,
so nothing is dropped from the denominator). It then opens each `.rs` file once
in `rust-analyzer`, waits for initialization, and checks every resolved query:

- `declared`: LSP target file inside the repository matches `Expected.File`,
  and the exported `Declarations` match the LSP target span and owner/name
  unambiguously.
- `external`: LSP target resolves outside the repository (or in the Rust
  sysroot / Cargo registry) and matches the expected symbol, owner (or known
  stdlib `Deref` target), and crate/package.
- `local`: LSP target resolves to a local binding inside the repository, never
  a file-level item declaration.
- `undetermined`: counted by `Expected.Reason` and never counted as agreement.
- `lsp_unsupported`: resolved ArcLint queries whose LSP request hits a known
  `rust-analyzer` limit (empty definitions for built-in primitives, units,
  slices, tuples, or call-expression receivers, plus stdlib `macro_rules!`
  generated methods and type aliases). Recorded in `counts.lsp_unsupported`
  and the `lsp_unsupported` list, never counted as `agreed` or genuine
  `disagreements`.

Disagreements, ambiguous matches, zero-comparison exports, absent definitions,
or a missing/failing `rust-analyzer` binary exit non-zero and record full details
in the JSON output. Use `--queries` to evaluate an already-exported
`.queries.json` file against `rust-analyzer`.

## Negative control self-test (`--negative`)

Verify that `rust-analyzer` agrees on 4 baseline samples (`declared` target,
`external` target, `declared` receiver, and field `holds`), then corrupts one of
each and verifies `evaluate_queries` rejects all 4:

```sh
python3 tools/rustoracle/compare.py docs/examples/rs --negative
```

## Offline unit tests (`test_compare.py`)

Run the offline `unittest` suite without Go or `rust-analyzer`:

```sh
python3 -I -B -m unittest discover -s tools/rustoracle -p 'test_*.py'
```

## Repository benchmark (`BenchmarkRustRepository`)

The `rustoracle` build tag keeps the exporter and repository benchmark out of
normal `go test` and binary builds. To benchmark `imports`, `syntax`, and
`resolution` phases on a Rust repository:

```sh
ARCLINT_RUST_ORACLE_ROOT=docs/examples/rs \
  go test -tags "rustoracle grammar_subset grammar_subset_typescript grammar_subset_tsx grammar_subset_python grammar_subset_rust" \
  ./internal/infrastructure/language/rust \
  -run '^$' -bench BenchmarkRustRepository -benchmem -benchtime=1s -count=5
```
