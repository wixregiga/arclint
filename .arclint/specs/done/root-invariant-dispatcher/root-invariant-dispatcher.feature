Feature: Root invariant dispatcher

  @vocabulary_MetaModel_invariant_enforced_at_every_mutation
  Scenario: Direct Ensure<Key> calls reject cross-type, external, local, and cross-enclosing spoofing
    Given a root with recorded invariants and resolved call facts
    When an operation calls a collaborator's, external, or local Ensure<Key>, or only another type's method calls the root's Ensure<Key>
    Then invariant/enforced-at-every-mutation reports a violation on the operation

  @vocabulary_MetaModel_invariant_enforced_at_every_mutation
  Scenario: Pure 1-hop ensure-invariants dispatcher conforms across Go, TypeScript, Python, and Rust
    Given an aggregate root with multiple recorded invariants
    And all constructors and commands call the root's own pure ensure-invariants dispatcher
    And the dispatcher calls every recorded invariant's Ensure<Key> method plus optional language-permitted glue (Go errors.Join or Rust Result Ok)
    When conformance runs across Go, TypeScript (including #ensureInvariants), Python, and Rust
    Then invariant/enforced-at-every-mutation conforms and an exported EnsureInvariants dispatcher is not flagged as an uncovered command

  @vocabulary_MetaModel_invariant_enforced_at_every_mutation
  Scenario: Mixed direct and dispatcher enforcement on the same root conforms
    Given an aggregate root with multiple recorded invariants
    When one operation calls the dispatcher and another calls all Ensure<Key> directly or combines both
    Then invariant/enforced-at-every-mutation conforms

  @vocabulary_MetaModel_invariant_enforced_at_every_mutation
  Scenario: Missing invariant, impure dispatcher, 2-hop chain, or non-reserved helper is rejected
    Given an aggregate root with multiple recorded invariants
    When a pure dispatcher omits an invariant, calls any non-Ensure helper or wrong-language glue, relies on 2-hop forwarding, or uses a non-reserved name
    Then invariant/enforced-at-every-mutation reports the single applicable diagnostic per uncovered operation and invariant

  @vocabulary_MetaModel_invariant_enforced_at_every_mutation
  Scenario: Isolated contract coverage keeps sibling Ensure<Key> calls pure
    Given an aggregate root with three invariants enforced through ensureInvariants
    When contract coverage evaluates each invariant in isolation
    Then every invariant reports structurally_checked

  @vocabulary_MetaModel_invariant_enforced_at_every_mutation
  Scenario: Rule aggregate dogfoods ensureInvariants across all operations
    Given Rule in internal/domain/rule/root.go delegates invariant checks to ensureInvariants
    When arclint check . --no-baseline and arclint domain show Rule run
    Then Rule invariants are structurally_checked with zero violations
