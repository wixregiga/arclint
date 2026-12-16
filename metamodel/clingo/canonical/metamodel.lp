% concept(Key, Title, Group, Phase, Summary).
% --- Group: Scope and language ---
concept(domain,              "Domain",              "Scope and language",     strategic, "The subject people know and work in.").
concept(model,               "Model",               "Scope and language",     strategic, "A useful abstraction of selected aspects of a domain.").
concept(ubiquitous_language, "Ubiquitous Language", "Scope and language",     strategic, "The shared language a team uses to express its model.").
concept(context,             "Context",             "Scope and language",     strategic, "The setting that gives a statement its meaning.").
concept(bounded_context,     "Bounded Context",     "Scope and language",     strategic, "The boundary within which one model applies.").
concept(context_map,         "Context Map",         "Scope and language",     strategic, "A view of the models in play and how they meet.").
concept(context_relation,    "Context Relation",    "Scope and language",     strategic, "One connection or explicit separation on a context map.").

% --- Group: Relationships ---
concept(partnership,          "Partnership",          "Relationships", strategic, "Teams whose deliveries succeed or fail together.").
concept(shared_kernel,        "Shared Kernel",        "Relationships", strategic, "A deliberately shared part of two teams' models and associated code.").
concept(customer_supplier,    "Customer Supplier",    "Relationships", strategic, "A downstream customer whose priorities affect upstream planning.").
concept(conformist,           "Conformist",           "Relationships", strategic, "A downstream team that adopts the upstream model.").
concept(anticorruption_layer, "Anticorruption Layer", "Relationships", strategic, "A translation layer that protects a context's own domain model (inbound, outbound, or bidirectional).").
concept(open_host_service,    "Open Host Service",    "Relationships", strategic, "A provider offers an open service protocol to integrating clients.").
concept(published_language,   "Published Language",   "Relationships", strategic, "A documented shared language for exchanging domain information.").
concept(separate_ways,        "Separate Ways",        "Relationships", strategic, "Contexts intentionally left unconnected.").

% --- Group: Strategic focus ---
concept(core_domain,          "Core Domain",          "Strategic focus", strategic, "What makes this model especially valuable to the business.").
concept(generic_subdomain,    "Generic Subdomain",    "Strategic focus", strategic, "A supporting subdomain that can be modeled independently of project specialties.").
concept(supporting_subdomain, "Supporting Subdomain", "Strategic focus", strategic, "A business-specific subdomain that supports the core without being the differentiator.").
concept(big_ball_of_mud,      "Big Ball of Mud",      "Strategic focus", strategic, "A system area where distinct models and their boundaries are tangled.").

% --- Group: Structure ---
concept(domain_isolation,     "Isolating the Domain", "Structure", tactical, "Keeping the model free of dependencies on other system concerns.").
concept(layered_architecture, "Layered Architecture", "Structure", tactical, "Cohesive layers with dependencies directed downwards.").
concept(module,               "Module",               "Structure", tactical, "A named grouping of cohesive domain concepts.").

% --- Group: Identity and values ---
concept(entity,       "Entity",       "Identity and values", tactical, "An object whose identity persists through change.").
concept(value_object, "Value Object", "Identity and values", tactical, "A description whose attributes determine its value.").

% --- Group: Rules and guarantees ---
concept(business_rule, "Business Rule", "Rules and guarantees", tactical, "A rule about the business problem itself.").
concept(invariant,     "Invariant",     "Rules and guarantees", tactical, "A consistency rule that must hold in every valid observable state.").
concept(assertion,     "Assertion",     "Rules and guarantees", tactical, "An explicit statement of an operation's guarantee or an invariant.").
concept(specification, "Specification", "Rules and guarantees", tactical, "A criterion for matching candidates, expressed separately from the candidates.").

% --- Group: Consistency boundaries ---
concept(aggregate,      "Aggregate",      "Consistency boundaries", tactical, "A unit of change with a boundary for consistency and references.").
concept(aggregate_root, "Aggregate Root", "Consistency boundaries", tactical, "The entity through which outside objects reference the aggregate.").
concept(repository,     "Repository",     "Consistency boundaries", tactical, "Collection-like access to aggregates that need direct lookup.").
concept(factory,        "Factory",        "Consistency boundaries", tactical, "Encapsulated creation of whole aggregates or complex values.").

% --- Group: Operations and events ---
concept(command,             "Command",             "Operations and events", tactical, "An operation that changes observable state under command-query separation.").
concept(query,               "Query",               "Operations and events", tactical, "An operation that returns a result without observable changes.").
concept(domain_event,        "Domain Event",        "Operations and events", tactical, "Something that happened in the domain and matters to domain experts.").
concept(use_case,            "Use Case",            "Operations and events", tactical, "A way of using a system to achieve a user goal.").
concept(application_service, "Application Service", "Operations and events", tactical, "An operation that coordinates work for a use case without deciding business rules.").
concept(domain_service,      "Domain Service",      "Operations and events", tactical, "A standalone domain operation without a natural entity or value owner.").

% =============================================================================
% Criteria: criterion(Concept, Predicate, Role, ExpectedValue).
% Role in {test, any, discuss}. ExpectedValue in {yes, no}.
% =============================================================================

% Scope and language
criterion(domain, subject_area, test, yes).

criterion(model, abstraction,    test, yes).
criterion(model, solves_problem, test, yes).

criterion(ubiquitous_language, model_language,    test,    yes).
criterion(ubiquitous_language, shared_vocabulary, test,    yes).
criterion(ubiquitous_language, speech_and_code,   discuss, yes).

criterion(context, setting, test, yes).

criterion(bounded_context, model_boundary,   test,    yes).
criterion(bounded_context, consistent_terms, discuss, yes).

criterion(context_map, models_in_play,  test,    yes).
criterion(context_map, map_contacts,    test,    yes).
criterion(context_map, current_terrain, discuss, yes).

criterion(context_relation, one_relationship, test, yes).

% Relationships
criterion(partnership, shared_success, test,    yes).
criterion(partnership, joint_planning, discuss, yes).

criterion(shared_kernel, shared_subset, test,    yes).
criterion(shared_kernel, consultation,  discuss, yes).

criterion(customer_supplier, priorities,    test,    yes).
criterion(customer_supplier, customer_role, discuss, yes).

criterion(conformist, adopts_model, test, yes).
criterion(conformist, translation,  test, no).

% translation protecting a context's own domain model from a foreign model.
criterion(anticorruption_layer, translation,    test, yes).
criterion(anticorruption_layer, protects_model, test, yes).

criterion(open_host_service, open_protocol, test, yes).

criterion(published_language, shared_language, test,    yes).
criterion(published_language, exchange,        discuss, yes).

criterion(separate_ways, connected, test, no).

% Strategic focus
criterion(core_domain, business_asset, test,    yes).
criterion(core_domain, distilled,      discuss, yes).

criterion(generic_subdomain, project_motivation, test, no).
criterion(generic_subdomain, generic_model,      test, yes).

criterion(supporting_subdomain, project_motivation, test,    no).
criterion(supporting_subdomain, generic_model,      test,    no).
criterion(supporting_subdomain, supports_core,      discuss, yes).

criterion(big_ball_of_mud, mixed_models, test,    yes).
criterion(big_ball_of_mud, containment,  discuss, yes).

% Structure
criterion(domain_isolation, outside_dependency, test, no).

criterion(layered_architecture, partition, test, yes).
criterion(layered_architecture, cohesive,  test, yes).
criterion(layered_architecture, downward,  test, yes).

criterion(module, concept_group,         test,    yes).
criterion(module, domain_name,           discuss, yes).
criterion(module, independent_reasoning, discuss, yes).

% Identity and values
criterion(entity, identity,   test, yes).
criterion(entity, continuity, test, yes).

criterion(value_object, identity,       test,    no).
criterion(value_object, value_equality, test,    yes).
criterion(value_object, characteristic, discuss, yes).
criterion(value_object, immutable,      discuss, yes).

% Rules and guarantees
criterion(business_rule, expert_rule,    test,    yes).

criterion(invariant, observable,     test, yes).

criterion(assertion, explicit_guarantee,  test,    yes).
criterion(assertion, operation_guarantee, any, yes).
criterion(assertion, observable, any, yes).

criterion(specification, predicate,          test, yes).
criterion(specification, separate_criterion, test, yes).

% Consistency boundaries
criterion(aggregate, cluster,                        test,    yes).
criterion(aggregate, invariant_boundary,             test,    yes).
criterion(aggregate, immediate_exclusivity_required, test,    yes).
criterion(aggregate, atomic_change,                  test,    yes).
criterion(aggregate, one_root,                       test,    yes).
criterion(aggregate, enforcement,                    discuss, yes).

criterion(aggregate_root, root_entity,         test,    yes).
criterion(aggregate_root, temporary_reference, discuss, yes).

criterion(repository, root_access,    test,    yes).
criterion(repository, collection,     test,    yes).
criterion(repository, storage_hidden, discuss, yes).

criterion(factory, creation_encapsulated, test, yes).
criterion(factory, valid_creation,        test, yes).

% Operations and events
criterion(command, changes_state,       test, yes).
criterion(command, returns_information, test, no).

criterion(query, changes_state,       test, no).
criterion(query, returns_information, test, yes).

criterion(domain_event, happened,        test, yes).
criterion(domain_event, expert_interest, test, yes).

criterion(use_case, user_goal,       test, yes).

criterion(application_service, use_case_flow,     test, yes).
criterion(application_service, business_decision, test, no).
criterion(application_service, delegation,        test, yes).

criterion(domain_service, standalone,        test,    yes).
criterion(domain_service, natural_owner,     test,    no).
criterion(domain_service, business_decision, discuss, yes).
