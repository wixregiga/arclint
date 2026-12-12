Base: 2b8ff4160de12a2d0b507816a087808f93230dac

## Q1 · answered
Which methods on an aggregate root may act as a 1-hop invariant dispatcher for `invariant/enforced-at-every-mutation`?

Context verified in the 4 language adapters (`Declaration.Exported`):
- Go: lowercase method (`ensureInvariants`) is unexported; `EnsureInvariants` is exported.
- TypeScript: `private`, `protected`, or `#name` is unexported; plain `ensureInvariants` is exported.
- Python: leading `_` (`_ensure_invariants`) is unexported; `ensure_invariants` is exported (individual `ensure_<key>` methods are usually unprefixed).
- Rust: `fn ensure_invariants` is unexported; `pub fn ensure_invariants` is exported.

Anti-gaming constraint verified in `check_domain.go`: ArcLint observes `Call` facts, not field assignments. Allowing arbitrary exported methods as dispatchers would let one exported command (`Cancel()`, which mutates a field and calls `EnsureX()`) satisfy invariants for another command (`Archive()`) that calls `Cancel()`. Allowing arbitrary unexported names carries a smaller version of the same edge case for an unexported mutating helper (`applyCancel()` with only field writes and `EnsureX()`).

Options:
- (A) Reserved name `ensure-invariants` only (exported or unexported, spelled in language method case: Go `ensureInvariants` / `EnsureInvariants`, TS `ensureInvariants` / `private ensureInvariants` / `#ensureInvariants`, Python `ensure_invariants` / `_ensure_invariants`, Rust `ensure_invariants` / `pub fn ensure_invariants`), plus strict call purity. If exported, excluded from `commands()` like `Ensure<Key>`.
- (B) Both: any unexported pure-dispatcher method on the root (any name), PLUS the reserved `ensure-invariants` spelling when exported (also pure and excluded from `commands()`).
- (C) Any unexported pure-dispatcher method on the root only (no exported dispatcher, even under `ensure-invariants`).

Recommended: (A), because an aggregate's invariants hold at the end of every mutation (so one full-invariant dispatcher per root suffices), matches ArcLint's intention-revealing `Ensure<Key>` / `Assert<Key>` conventions, works idiomatically across Go, TypeScript, Python, and Rust, and avoids an unexported mutating helper accidentally qualifying as a dispatcher.

Answer: Yes to all others (accepted recommended (A)).

## Q2 · answered
What calls are permitted inside a pure invariant dispatcher body across Go, TypeScript, Python, and Rust?

Context verified in `internal/infrastructure/language/rust/resolve_calls.go`:
- Idiomatic Rust `fn ensure_invariants(&self) -> Result<(), E> { self.ensure_a()?; self.ensure_b()?; Ok(()) }` emits `Ok(())` as a `Call` (`ResolutionExternal`, `std::result` / `core::result`, `Name: "Ok"`).
- Idiomatic Go (`if err := r.EnsureA(); err != nil { return err }`), TypeScript, and Python dispatchers emit zero calls besides the root's own `Ensure<Key>` methods (whereas Go's `errors.Join(...)` emits an external call `errors.Join`).

Options:
- (A) Root's own `Ensure<Key>` methods only (`ResolutionDeclared` against the aggregate's full recorded invariants), plus Rust's `std::result::Ok` / `core::result::Ok` constructor. Any other declared, external (including `errors.Join` / `fmt.Errorf`), local, or undetermined call disqualifies the dispatcher.
- (B) Same as (A), plus Go's stdlib `errors.Join`.
- (C) Broader error-combinator allowlist.

Recommended: (A) for tightest anti-gaming purity across languages (or (B) if you specifically want `errors.Join` in Go).

Answer: On "if you specifically want errors.Join in Go": "I feel like it's obvious that it's A and B with B being for go specifically. Isn't there room for differentiation or stuff for an individual language? I just don't want to get bitten by this decision in the future. The idea is just to represent the invariant rule properly in a way that is both functional and reasonable for all of the target languages. I think it got added by the Go team in `x/errors` or something like that and I've used it before to join errors but I don't know if there are some caveats to it but I'm not 100% certain but I'm pretty certain that it's Idiomatic. You, the agent, should have done that online search somewhere and then did that. I think the answer to this is obvious."

## Q3 · answered
When upgrading `invariant/enforced-at-every-mutation` to `resolved_calls`, how should `ResolutionUndetermined` calls be handled on direct calls vs dispatcher hops?

Context verified in `check_domain.go` (`reachesCheck`) and `check_domain_roles.go` (`judge`):
- `assertion/checked-by-its-operation` uses `reachesCheck` (`run`): rejects `ResolutionDeclared` targeting a different owner/file, rejects `ResolutionExternal` and `ResolutionLocal`, and falls back to callee name matching when `ResolutionUndetermined` (documented in `limitations`).
- Role checks in `check_domain_roles.go` use `judge`, concluding `OutcomeUndetermined` whenever resolution cannot confirm conformance.

Options:
- (A) Hybrid: require strict `ResolutionDeclared` on both dispatcher hops (`op -> dispatcher` and every call inside `dispatcher -> Ensure<Key>`), and reuse `reachesCheck` (+ `EnclosingOwner` match) on direct `op -> Ensure<Key>` calls (exact parity with `assertion/checked-by-its-operation`, documented in `limitations`).
- (B) Strict `judge` everywhere: even on direct calls, an undetermined call spelled `Ensure<Key>` never concludes `conforms` (produces `OutcomeUndetermined` when no violation is proven).
- (C) Strict violation everywhere: an undetermined call never counts, producing a violation.

Recommended: (A), keeping exact parity with `assertion/checked-by-its-operation` for direct calls while keeping the new 1-hop dispatcher completely airtight against undetermined calls.

Answer: Yes to all others (accepted recommended (A)).

## Q4 · answered
Where should the changed rule live in ArcLint's recordings (`metamodel.arclint.yaml` vs `domain.arclint.yaml`)?

Context verified in `domain.arclint.yaml`, `internal/domain/vocab/metamodel.arclint.yaml`, and `VOCAB.yaml`:
- All 27 built-in DDD check rules live solely in `internal/domain/vocab/metamodel.arclint.yaml` (and regenerate `metamodel_gen.go`, `VOCAB.yaml`, `AGENTS.md`, schemas, and docs). None are duplicated in `domain.arclint.yaml`, where `conformance` models evaluation machinery (`Facts`, `Evaluation`, `ContractCoverage`, `Observations`, etc.) and `vocabulary` models `DomainRecording`, `WordLimit`, and `MetaModel`.
- Under the `domain-librarian` litmus test, this change updates `invariant/enforced-at-every-mutation` in `metamodel.arclint.yaml` (quoting ArcLint's convention under `conventions:` per `MetaModel.invariants.conventions-quote-their-entry`) without introducing a new tactical concept in `domain.arclint.yaml`.

Options:
- (A) Update `internal/domain/vocab/metamodel.arclint.yaml` (plus `make generate` outputs) only; add no new entries to `domain.arclint.yaml`.
- (B) Also record a new invariant in `domain.arclint.yaml` via `arclint domain define` (specify which context and owner).

Recommended: (A).

Answer: Yes to all others (accepted recommended (A)).

## Q5 · answered
Approve the exact `internal/domain/vocab/metamodel.arclint.yaml` update for `invariant/enforced-at-every-mutation` and the per-language pure-dispatcher call rules?

Verified per-language idiomatic purity rules (each language gets its own narrow stdlib/native return/combiner glue alongside `ResolutionDeclared` calls to the root's own `Ensure<Key>` methods):
- Go: stdlib `errors.Join` (`Package: "errors"`, `Owner: ""`, `Name: "Join"`, added in Go 1.20 stdlib `errors`, not `x/errors`; returns `nil` when all args are untyped `nil`, supports `errors.Is`/`errors.As` via `Unwrap() []error`; caveats: avoid typed-nil error pointers and use fail-fast `if err := ...` when invariant B assumes invariant A passed).
- Rust: `Ok` / `Result::Ok` (`Package` in `std`/`core`/`std::result`/`core::result`/`std::prelude*`/`core::prelude*`, `Owner` in `""`/`"Result"`, `Name: "Ok"`).
- TypeScript: zero extra calls needed for idiomatic sequential checks (`this.ensureA(); this.ensureB();` or `return this.ensureA() ?? this.ensureB();`; `new AggregateError(...)` is not a call expression). Also resolve `this.#method()` on the enclosing class's own `#method` in `internal/infrastructure/language/typescript/resolve_references.go` (matching existing `this.#field` handling) so `#ensureInvariants()` resolves cleanly under strict `ResolutionDeclared`.
- Python: zero extra calls needed for idiomatic sequential checks (`self.ensure_a(); self.ensure_b()` or `if err := self.ensure_a(): return err; return self.ensure_b()`).

Proposed `internal/domain/vocab/metamodel.arclint.yaml` entry:
```yaml
      - id: invariant/enforced-at-every-mutation
        statement: Every constructor and every command of the root calls the ensure method of the aggregate's invariant, directly or through the root's own pure ensure-invariants dispatcher (ensureInvariants, EnsureInvariants, #ensureInvariants, ensure_invariants, or _ensure_invariants), so the invariant is evaluated at the completion of every state-mutating operation and a violation fails the operation; a root with no constructor has no door at which to enforce it.
        sources:
          - {work: evans2015, page: 16, section: Aggregates}
          - {work: vernon2013, chapter: 10, page: 354}
        conventions: ["calls the ensure method of the aggregate's invariant, directly or through the root's own pure ensure-invariants dispatcher (ensureInvariants, EnsureInvariants, #ensureInvariants, ensure_invariants, or _ensure_invariants)"]
        enforcement:
          by: domain
          facts: [file_tree, declarations, calls, resolved_calls]
          languages: all
          limitations:
            - "a command is an exported method of the root whose result carries an error; a TypeScript or Python command that throws, or a Rust &mut self method returning (), is not seen"
            - "a direct call the language's resolution does not follow counts when its callee is spelled as the ensure method; a call through ensure-invariants requires resolved calls on both hops"
            - "check bodies, non-call statements inside ensure-invariants, error propagation, and execution paths are not evaluated"
```

Recommended: Approve this exact entry and per-language purity rules.

Answer: Confirmed ("If you are handling it correctly we can move on" — both pure-dispatcher enforcement and direct per-invariant enforcement, including mixed commands, pass cleanly).

## Q6 · answered
Approve the violation messages and remedies for the three failure cases (keeping existing no-dispatcher wording unchanged)?

1. `op` calls neither `Ensure<Key>` nor a root `ensure-invariants` dispatcher (unchanged):
   - Message: `aggregate <Agg>: <kind> <Op> does not call <EnsureKey>, so invariant <inv.Key> is not enforced when it completes`
   - Remedy: `call <EnsureKey> from <Op> and fail the operation when it fails`
2. `op` calls a pure root `ensure-invariants` dispatcher that omitted `Ensure<Key>`:
   - Message: `aggregate <Agg>: <kind> <Op> calls <dispatcher>, which does not call <EnsureKey>, so invariant <inv.Key> is not enforced when it completes`
   - Remedy: `call <EnsureKey> from <dispatcher> (or directly from <Op>) and fail the operation when it fails`
3. `op` calls a root `ensure-invariants` dispatcher that is impure (makes a disallowed call `<offending>`):
   - Message: `aggregate <Agg>: <kind> <Op> calls <dispatcher>, which is not a pure invariant dispatcher (calls <offending>), so invariant <inv.Key> is not enforced when it completes`
   - Remedy: `keep <dispatcher> limited to the root's own ensure methods (or call <EnsureKey> directly from <Op>)`

Recommended: Approve all three messages (preserves existing assertions and gives direct diagnostics for both missing-invariant and impure-dispatcher mistakes).

Answer: "I agree but make sure that it makes sense, right? Just make sure that makes sense. The message should be able to direct them correctly... If you are handling it correctly we can move on" (mutually exclusive: at most one applicable diagnostic fires per uncovered `(op, invariant)`).

## Handoff

| Slice | Owner & canonical home | Nearest look-alike / failure mode | Control & unverified gap |
|---|---|---|---|
| Meta-model & generated artifacts | `internal/domain/vocab/metamodel.arclint.yaml` (`invariant/enforced-at-every-mutation`) + `make generate` | `conventions` quote drifts from `statement`, or generated `metamodel_gen.go` / `VOCAB.yaml` / `AGENTS.md` / schemas / docs drift | `TestDDDValidates`, `go test ./internal/domain/vocab/...`, `TestBuiltInEnforcementFollowsTheInvariantsFacts`; human review of prose clarity |
| Conformance evaluator & coverage | `internal/domain/conformance/check_domain.go` (`checkInvariantEnforcedAtMutation`, `commands`) + `internal/domain/conformance/assess_contract_coverage.go` | Checking dispatcher purity only against isolated single invariant instead of full `ac.recorded.Invariants`, allowing cross-type spoofing, 2-hop chains, or treating `EnsureInvariants` as a command | Cross-language tests (Go/TS/Python/Rust) covering direct, pure dispatcher, missing invariant, impure dispatcher, 2-hop, spoofing, and isolated contract coverage; bodies/control-flow/error-propagation unverified |
| TypeScript `#private()` resolution | `internal/infrastructure/language/typescript/resolve_references.go` (`call`) | Only resolving `#method` on `this` in lexical class fails if `other.#method()` or non-method `#field()` leaks | Unit tests for `this.#ensureInvariants()` declared vs non-`this` / missing private method / `#field` value; JS/TS runtime private branding not modeled beyond lexical class |
| Dogfooding on `Rule` aggregate | `internal/domain/rule/root.go` (`ensureInvariants`) | Calling `errors.Join` when invariants have order assumptions, or altering behavior of `New`/`Reexpand`/`Validate`/`WithSeverity`/`WithTimeLimit`/`Exclude` | `arclint check . --no-baseline` + `internal/domain/rule` tests + `arclint domain show Rule` + full `make ci` |
