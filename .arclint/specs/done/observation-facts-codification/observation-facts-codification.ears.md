# observation-facts-codification

- When a language adapter constructs `LanguageFacts`, it shall record a whole-file failure via `WithParseFailure` so `Supports` reports false for every fact class on that file.
  - Domain: conformance / LanguageFacts / invariant / whole-file-failure-invalidates-all-facts
- When constructing `LanguageFacts` or assembling `Observations`, `LanguageFacts` shall report resolved calls only with calls and field types only with declarations, rejecting unresolved or mismatched references.
  - Domain: conformance / LanguageFacts / invariant / resolved-facts-require-base-facts
- When declarations or calls are unavailable without a whole-file parse failure, `LanguageFacts` shall preserve available imports for import checks.
  - Domain: conformance / LanguageFacts / invariant / unavailable-declarations-preserve-imports
- When reference resolution cannot confirm conformance, a findingless `Evaluation` shall conclude `undetermined` instead of `conforms` (including unavailable scoped declaration sources on resolving domain checks).
  - Domain: conformance / Evaluation / invariant / unresolved-references-prevent-conforms
- When any analyzed file in a context scope failed to parse or lacked a required fact, `ContractCoverage` shall never report a recorded contract as structurally checked.
  - Domain: conformance / ContractCoverage / invariant / partial-scope-never-checked
- When composing the built-in `Enforcement` for an extension rule, `BuiltinEnforcement` shall require all six fact classes with heuristic assurance.
  - Domain: rule / Enforcement / invariant / extension-requires-all-facts

Note: Open domain questions derived directly from these recorded invariants are stored under `Domain: conformance / question / syntax-error-failure-mode` and `Domain: conformance / question / partial-scope-parse-failure-evaluations`.
