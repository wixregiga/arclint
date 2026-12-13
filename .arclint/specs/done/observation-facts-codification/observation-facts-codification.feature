Feature: Observation facts codification

  @conformance_LanguageFacts_whole_file_failure_invalidates_all_facts
  Scenario: Whole-file parse failure invalidates every per-file fact class
    Given a LanguageFacts value holding imports, declarations, calls, field types, and resolved calls
    When WithParseFailure records a non-empty parse failure reason on that file
    Then Supports returns false for all five per-file fact classes while leaving the original value unchanged

  @conformance_LanguageFacts_resolved_facts_require_base_facts
  Scenario: Observations reject resolved facts or references without their base fact classes
    Given an observed source file
    When NewObservations receives LanguageFacts claiming resolved calls without calls or field types without declarations
    Then NewObservations fails validation rather than accepting inconsistent resolution state

  @conformance_LanguageFacts_unavailable_declarations_preserve_imports
  Scenario: Partial fact availability keeps imports usable without whole-file parse failure
    Given a LanguageFacts value constructed with available imports and no parse failure
    When declarations and calls are not supplied
    Then Supports reports true for imports and false for declarations, calls, field types, and resolved calls across Observations

  @conformance_Evaluation_unresolved_references_prevent_conforms
  Scenario: Unavailable scoped declaration sources keep resolving domain checks undetermined
    Given a TypeScript domain context alongside an observed scoped file whose declarations and calls are unavailable
    When aggregate/root-only-references evaluates the context without violations
    Then the Evaluation concludes undetermined and names the unavailable file instead of conforms

  @conformance_ContractCoverage_partial_scope_never_checked
  Scenario: ContractCoverage refuses structurally checked on failed or partially analyzed context scope
    Given a context Zone holding a valid constructor alongside either a parse-failed file or a file missing declarations
    When value_object/constructed-through-one-door evaluates ContractCoverage
    Then ContractCoverage reports failed on parse failure and undetermined on partial fact availability instead of structurally_checked

  @rule_Enforcement_extension_requires_all_facts
  Scenario: Extension Enforcement requests all six fact classes with heuristic assurance
    Given the built-in Rule enforcement specification for TypeExtension
    When BuiltinEnforcement inspects TypeExtension
    Then the returned Enforcement requires all six normalized fact classes and uses heuristic assurance
