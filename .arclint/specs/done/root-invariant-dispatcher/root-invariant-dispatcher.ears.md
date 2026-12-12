# root-invariant-dispatcher

- When evaluating `invariant/enforced-at-every-mutation`, the conformance evaluator shall resolve direct `Ensure<Key>` calls against the aggregate root (`EnclosingOwner` and `ResolutionDeclared` check via `reachesCheck`, preserving undetermined fallback on direct calls only).
  - Domain: vocabulary / MetaModel / invariant / invariant/enforced-at-every-mutation
- When a root constructor or command does not call `Ensure<Key>` directly, the conformance evaluator shall accept a 1-hop resolved call to the root's own pure `ensure-invariants` dispatcher (`ensureInvariants`, `EnsureInvariants`, `#ensureInvariants`, `ensure_invariants`, `_ensure_invariants`) that resolves to that invariant's `Ensure<Key>` method on the root.
  - Domain: vocabulary / MetaModel / invariant / invariant/enforced-at-every-mutation
- When a root supports both direct calls and dispatcher calls across operations or invariants (mixed commands), the conformance evaluator shall pass every operation that enforces every recorded invariant by either path.
  - Domain: vocabulary / MetaModel / invariant / invariant/enforced-at-every-mutation
- When evaluating dispatcher purity, the conformance evaluator shall reject any dispatcher containing calls other than `ResolutionDeclared` calls to the aggregate's own `Ensure<Key>` methods (across `ac.recorded.Invariants`) and language-specific return/error-join glue (`errors.Join` in Go; `Ok` / `Result::Ok` in Rust).
  - Domain: vocabulary / MetaModel / invariant / invariant/enforced-at-every-mutation
- When listing aggregate root commands, the conformance evaluator shall exclude exported `ensure-invariants` dispatchers whenever the aggregate records invariants.
  - Domain: vocabulary / MetaModel / invariant / invariant/enforced-at-every-mutation
- When resolving TypeScript calls, the TypeScript language adapter shall resolve `this.#method()` to `ResolutionDeclared` on the enclosing class when `#method` is a declared method on that class.
  - Domain: vocabulary / MetaModel / invariant / invariant/enforced-at-every-mutation
- In `internal/domain/rule/root.go`, `Rule` shall enforce its recorded invariants across `New`, `Reexpand`, `Validate`, `WithSeverity`, `WithTimeLimit`, and `Exclude` through an unexported `ensureInvariants` dispatcher.
  - Domain: vocabulary / MetaModel / invariant / invariant/enforced-at-every-mutation
