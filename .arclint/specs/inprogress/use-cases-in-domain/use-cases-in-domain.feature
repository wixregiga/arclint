Feature: Use cases in the domain recording

  @vocabulary_MetaModel_usecase_changes_and_reads_its_own_aggregates
  Scenario: A use case names an entity, a value object, or another context's aggregate
    Given a context recording the aggregate Order, its entity OrderLine and the value object Money
    When a use case lists OrderLine, Money, or an aggregate of another context under changes or reads, or lists Order twice
    Then the domain file does not load and the error names the use case and the name

  @vocabulary_MetaModel_usecase_decided_by_its_own_service
  Scenario: A use case decided by something that is not its context's domain service
    Given a context recording the aggregate Order and the domain service Pricing
    When a use case's decided_by names Order
    Then the domain file does not load and the error names the use case

  @vocabulary_MetaModel_usecase_declared
  Scenario Outline: A use case is found in code as a function, a method, or a type
    Given a context recording the use case PlaceOrder
    When the code declares PlaceOrder as <shape> outside the context's folder
    Then usecase/declared conforms

    Examples:
      | shape                                        |
      | a function                                   |
      | a method of an application service type      |
      | a type whose methods run it                  |

  @vocabulary_MetaModel_usecase_declared
  Scenario: A use case no code spells
    Given a context recording the use case CancelOrder
    When no function, method or type spells CancelOrder
    Then usecase/declared reports CancelOrder at its recording

  @vocabulary_MetaModel_usecase_changes_one_aggregate
  Scenario: A use case changes two aggregates
    Given a use case that lists Cart and Order under changes
    When arclint check runs
    Then usecase/changes-one-aggregate warns, and the gate does not fail

  @vocabulary_MetaModel_usecase_loaded_aggregates_have_repositories
  Scenario: A use case reads an aggregate with no repository
    Given a use case that reads Catalog, which records no repository
    When arclint check runs
    Then usecase/loaded-aggregates-have-repositories reports Catalog at the use case's recording

  @vocabulary_MetaModel_usecase_lists_every_aggregate_it_uses
  Scenario: A use case holds a repository it does not list
    Given a use case PlaceOrder that lists Order and holds the repository of Cart
    When arclint check runs
    Then usecase/lists-every-aggregate-it-uses reports the field

  @vocabulary_MetaModel_usecase_calls_its_domain_service
  Scenario: A use case decided by Pricing never calls Pricing
    Given a use case PlaceOrder decided by Pricing
    When none of its code calls an operation of Pricing
    Then usecase/calls-its-domain-service reports PlaceOrder

  @vocabulary_MetaModel_domain_isolation_model_imports_no_usecase
  Scenario: The model imports a use case in the same Zone
    Given a Zone song over internal/song and a use case AddSong declared in internal/song/application
    When internal/song/domain imports internal/song/application
    Then domain_isolation/model-imports-no-usecase reports the import

  @vocabulary_MetaModel_usecase_changes_and_reads_its_own_aggregates
  Scenario: Removing an aggregate a use case names
    Given a use case that changes Order
    When the aggregate Order is removed
    Then the removal is refused, names the use case, and changes nothing

  @vocabulary_MetaModel_usecase_decided_by_its_own_service
  Scenario: Removing the domain service that decides for a use case
    Given a use case decided by Pricing
    When the domain service Pricing is removed
    Then the removal is refused, names the use case, and changes nothing

  @delivery_cli_define
  Scenario: Setting a use case's lists
    Given a recorded use case
    When arclint domain define usecase runs with --changes Order --reads Cart, or with --clear-reads
    Then the lists are replaced, or recorded empty

  @delivery_cli_guided_define
  Scenario: Guided define offers a use case
    When arclint domain define --guided runs
    Then a use case can be chosen and its definition, who starts it, its deciding service and its aggregates are asked

  @delivery_json_domain_report
  Scenario: A domain file without use cases keeps its JSON output
    Given a domain file that records no use case
    When arclint domain and arclint domain show print JSON
    Then the output carries no useCases key

  @delivery_cml_recording
  Scenario: A CML recording refuses use cases
    Given a language that records a use case
    When it is written to a CML recording
    Then the write is refused, the context is named, and no file is written
