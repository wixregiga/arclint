% =============================================================================
% ArcLint DDD Classifier — Metamodel Concepts & Criteria (38 Concepts)
% Aligned with internal/domain/vocab/metamodel.arclint.yaml and classification.xlsx
% =============================================================================

% concept(Key, Title, Group, Phase, Summary, MetamodelMapping).
% MetamodelMapping:
%   "building_block:<term>"     — directly in metamodel.arclint.yaml building_blocks
%   "context_relation:<kind>"   — kind of context_relation in metamodel.arclint.yaml
%   "extension:<term>"          — complementary DDD / requirements classification term

% --- Group: Scope and language ---
concept(domain,              "Domain",              "Scope and language",     strategic, "The subject people know and work in.",                                 "building_block:domain").
concept(model,               "Model",               "Scope and language",     strategic, "A useful abstraction of selected aspects of a domain.",                "building_block:model").
concept(ubiquitous_language, "Ubiquitous Language", "Scope and language",     strategic, "The shared language a team uses to express its model.",                "building_block:ubiquitous_language").
concept(context,             "Context",             "Scope and language",     strategic, "The setting that gives a statement its meaning.",                      "building_block:context").
concept(bounded_context,     "Bounded Context",     "Scope and language",     strategic, "The boundary within which one model applies.",                         "building_block:bounded_context").
concept(context_map,         "Context Map",         "Scope and language",     strategic, "A view of the models in play and how they meet.",                      "building_block:context_map").
concept(context_relation,    "Context Relation",    "Scope and language",     strategic, "One connection or explicit separation on a context map.",              "building_block:context_relation").

% --- Group: Relationships ---
concept(partnership,          "Partnership",          "Relationships", strategic, "Teams whose deliveries succeed or fail together.",                      "context_relation:partnership").
concept(shared_kernel,        "Shared Kernel",        "Relationships", strategic, "A deliberately shared part of two teams' models and associated code.",  "context_relation:shared_kernel").
concept(customer_supplier,    "Customer Supplier",    "Relationships", strategic, "A downstream customer whose priorities affect upstream planning.",      "context_relation:customer_supplier").
concept(conformist,           "Conformist",           "Relationships", strategic, "A downstream team that adopts the upstream model.",                     "context_relation:conformist").
concept(anticorruption_layer, "Anticorruption Layer", "Relationships", strategic, "A translation layer that protects a context's own domain model (inbound, outbound, or bidirectional).", "context_relation:anticorruption_layer").
concept(open_host_service,    "Open Host Service",    "Relationships", strategic, "A provider offers an open service protocol to integrating clients.",    "context_relation:open_host_service").
concept(published_language,   "Published Language",   "Relationships", strategic, "A documented shared language for exchanging domain information.",       "context_relation:published_language").
concept(separate_ways,        "Separate Ways",        "Relationships", strategic, "Contexts intentionally left unconnected.",                              "context_relation:separate_ways").

% --- Group: Strategic focus ---
concept(core_domain,          "Core Domain",          "Strategic focus", strategic, "What makes this model especially valuable to the business.",                            "building_block:core_domain").
concept(generic_subdomain,    "Generic Subdomain",    "Strategic focus", strategic, "A supporting subdomain that can be modeled independently of project specialties.",       "building_block:generic_subdomain").
concept(supporting_subdomain, "Supporting Subdomain", "Strategic focus", strategic, "A business-specific subdomain that supports the core without being the differentiator.", "extension:supporting_subdomain").
concept(big_ball_of_mud,      "Big Ball of Mud",      "Strategic focus", strategic, "A system area where distinct models and their boundaries are tangled.",                  "building_block:big_ball_of_mud").

% --- Group: Structure ---
concept(domain_isolation,     "Isolating the Domain", "Structure", tactical, "Keeping the model free of dependencies on other system concerns.", "building_block:domain_isolation").
concept(layered_architecture, "Layered Architecture", "Structure", tactical, "Cohesive layers with dependencies directed downwards.",            "extension:layered_architecture").
concept(module,               "Module",               "Structure", tactical, "A named grouping of cohesive domain concepts.",                    "building_block:module").

% --- Group: Identity and values ---
concept(entity,       "Entity",       "Identity and values", tactical, "An object whose identity persists through change.",        "building_block:entity").
concept(value_object, "Value Object", "Identity and values", tactical, "A description whose attributes determine its value.",      "building_block:value_object").

% --- Group: Rules and guarantees ---
concept(business_rule, "Business Rule", "Rules and guarantees", tactical, "A rule about the business problem itself.",                                      "building_block:business_rule").
concept(invariant,     "Invariant",     "Rules and guarantees", tactical, "A ratified business rule that must remain consistent in every valid state.",     "building_block:invariant").
concept(assertion,     "Assertion",     "Rules and guarantees", tactical, "An explicit statement of an operation's guarantee or an invariant.",             "building_block:assertion").
concept(specification, "Specification", "Rules and guarantees", tactical, "A criterion for matching candidates, expressed separately from the candidates.", "building_block:specification").

% --- Group: Consistency boundaries ---
concept(aggregate,      "Aggregate",      "Consistency boundaries", tactical, "A unit of change with a boundary for consistency and references.", "building_block:aggregate").
concept(aggregate_root, "Aggregate Root", "Consistency boundaries", tactical, "The entity through which outside objects reference the aggregate.", "building_block:aggregate_root").
concept(repository,     "Repository",     "Consistency boundaries", tactical, "Collection-like access to aggregates that need direct lookup.",     "building_block:repository").
concept(factory,        "Factory",        "Consistency boundaries", tactical, "Encapsulated creation of whole aggregates or complex values.",      "building_block:factory").

% --- Group: Operations and events ---
concept(command,             "Command",             "Operations and events", tactical, "An operation that changes observable state under command-query separation.", "building_block:command").
concept(query,               "Query",               "Operations and events", tactical, "An operation that returns a result without observable changes.",              "building_block:query").
concept(domain_event,        "Domain Event",        "Operations and events", tactical, "Something that happened in the domain and matters to domain experts.",        "building_block:domain_event").
concept(use_case,            "Use Case",            "Operations and events", tactical, "An actor-initiated interaction achieving a concrete business goal and outcome.", "extension:use_case").
concept(application_service, "Application Service", "Operations and events", tactical, "An operation that coordinates work for a use case without deciding business rules.", "building_block:application_service").
concept(domain_service,      "Domain Service",      "Operations and events", tactical, "A standalone domain operation without a natural entity or value owner.",      "building_block:domain_service").

% =============================================================================
% Criteria: criterion(Concept, Predicate, Role, ExpectedValue).
% Role in {test, discuss}. ExpectedValue in {yes, no}.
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

% FIX Matrix!R27: protects_model covers inbound, outbound, and bidirectional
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

% 38th concept: Supporting Subdomain (mutually exclusive with Core & Generic)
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
% FIX Y10: separate semantic fit (expert_rule) from policy ratification (policy_adopted)
criterion(business_rule, expert_rule,    test,    yes).
criterion(business_rule, policy_adopted, discuss, yes).

% Invariant inherits expert_rule=yes via specializes(invariant, business_rule)
% and requires both observable=yes and policy_adopted=yes (ratified, not merely proposed).
criterion(invariant, observable,     test, yes).
criterion(invariant, policy_adopted, test, yes).

criterion(assertion, explicit_guarantee,  test,    yes).
criterion(assertion, operation_guarantee, discuss, yes).

criterion(specification, predicate,          test, yes).
criterion(specification, separate_criterion, test, yes).

% Consistency boundaries
% PM proves invariant_boundary + immediate_exclusivity_required;
% developer/architect owns cluster, atomic_change, one_root, root_entity.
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

% FIX Use Case (Y16, Y17, S11, S17): requires actor + goal + concrete outcome
criterion(use_case, actor_initiated, test, yes).
criterion(use_case, user_goal,       test, yes).
criterion(use_case, goal_outcome,    test, yes).

criterion(application_service, use_case_flow,     test, yes).
criterion(application_service, business_decision, test, no).
criterion(application_service, delegation,        test, yes).

criterion(domain_service, standalone,        test,    yes).
criterion(domain_service, natural_owner,     test,    no).
criterion(domain_service, business_decision, discuss, yes).

% =============================================================================
% Contrary messages (when a test fails) — including Matrix!F70 conditional fix
% contrary_msg(Concept, Predicate, Message).
% =============================================================================

contrary_msg(domain, subject_area, "Distinguish the subject from a representation of it.").
contrary_msg(model, abstraction, "Identify what the description represents.").
contrary_msg(model, solves_problem, "Ask which problem this representation helps solve.").
contrary_msg(ubiquitous_language, model_language, "Look for a connection to the model.").
contrary_msg(ubiquitous_language, shared_vocabulary, "A private vocabulary establishes only one group's usage; investigate separate Bounded Contexts.").
contrary_msg(ubiquitous_language, speech_and_code, "Check where the team has to translate.").
contrary_msg(context, setting, "Identify what changes the meaning.").
contrary_msg(bounded_context, model_boundary, "A team or folder name alone leaves the model unclear.").
contrary_msg(bounded_context, consistent_terms, "Check for another model inside the proposed boundary.").
contrary_msg(context_map, models_in_play, "Locate the actual models first.").
contrary_msg(context_map, map_contacts, "A list of contexts leaves their relationships open.").
contrary_msg(context_map, current_terrain, "Separate a proposed change from the current map.").
contrary_msg(context_relation, one_relationship, "A whole landscape may be a context map.").
contrary_msg(partnership, shared_success, "Check whether one team could succeed independently.").
contrary_msg(partnership, joint_planning, "Ask who makes integration decisions.").
contrary_msg(shared_kernel, shared_subset, "A common library alone leaves model sharing open.").
contrary_msg(shared_kernel, consultation, "Check how the teams coordinate changes.").
contrary_msg(customer_supplier, priorities, "Check whether downstream requirements carry any influence.").
contrary_msg(customer_supplier, customer_role, "Check who supplies whom.").
contrary_msg(conformist, adopts_model, "Check whether the downstream model has its own meanings.").
contrary_msg(conformist, translation, "Investigate an Anticorruption Layer.").
contrary_msg(anticorruption_layer, translation, "If both sides share the upstream model directly, consider Conformist.").
contrary_msg(anticorruption_layer, protects_model, "Check whether the translation isolates a context's own domain model (inbound, outbound, or bidirectional).").
contrary_msg(open_host_service, open_protocol, "A bespoke interface for one client leaves openness unclear.").
contrary_msg(published_language, shared_language, "Ask what common language carries the domain information.").
contrary_msg(published_language, exchange, "Ask which parties already speak it.").
contrary_msg(separate_ways, connected, "Identify the chosen integration pattern.").
contrary_msg(core_domain, business_asset, "Investigate whether this is a Supporting or Generic Subdomain.").
contrary_msg(core_domain, distilled, "Ask which concepts deserve focused investment.").
contrary_msg(generic_subdomain, project_motivation, "Consider Core Domain.").
contrary_msg(generic_subdomain, generic_model, "Project-specific knowledge indicates a Supporting Subdomain or Core Domain.").
contrary_msg(supporting_subdomain, project_motivation, "Consider Core Domain.").
contrary_msg(supporting_subdomain, generic_model, "A generic off-the-shelf model indicates a Generic Subdomain.").
contrary_msg(supporting_subdomain, supports_core, "Check how this subdomain justifies investment relative to the Core Domain.").
contrary_msg(big_ball_of_mud, mixed_models, "Find the actual model boundaries.").
contrary_msg(big_ball_of_mud, containment, "An uncontained area can still have mixed models.").
contrary_msg(domain_isolation, outside_dependency, "Trace the dependency that breaks isolation.").
contrary_msg(layered_architecture, partition, "Consider isolation separately from the choice of architecture.").
contrary_msg(layered_architecture, cohesive, "Check which responsibilities the layer combines.").
contrary_msg(layered_architecture, downward, "Trace the upward dependency.").
contrary_msg(module, concept_group, "A folder organized solely by technology needs more evidence.").
contrary_msg(module, domain_name, "Ask the team what they call this group.").
contrary_msg(module, independent_reasoning, "Locate the concept that crosses the proposed division.").
contrary_msg(entity, identity, "Consider Value Object if matching attributes make instances equal.").
contrary_msg(entity, continuity, "Identify what persists over time.").
contrary_msg(value_object, identity, "Consider Entity if identity matters.").
contrary_msg(value_object, value_equality, "Find what distinguishes the instances.").
contrary_msg(value_object, characteristic, "Ask what the value describes.").
contrary_msg(value_object, immutable, "Review mutability separately from identity.").
contrary_msg(business_rule, expert_rule, "Separate business meaning from the mechanics of the application.").
contrary_msg(business_rule, policy_adopted, "This rule is currently Proposed / unratified; confirm owner sign-off before enforcing.").
contrary_msg(invariant, observable, "Check whether the guarantee is limited to an operation or allows temporary violation.").
contrary_msg(invariant, policy_adopted, "An unratified or rejected proposal cannot be enforced as a standing Invariant.").
contrary_msg(assertion, explicit_guarantee, "State what must be true and when.").
contrary_msg(assertion, operation_guarantee, "It may instead state an invariant directly.").
contrary_msg(specification, predicate, "Identify the candidate and the matching condition.").
contrary_msg(specification, separate_criterion, "Decide whether the criterion stands on its own.").
contrary_msg(aggregate, cluster, "Identify the actual unit of change.").
contrary_msg(aggregate, invariant_boundary, "A shared transaction alone supplies no business invariant.").
contrary_msg(aggregate, immediate_exclusivity_required, "If delayed reconciliation or batching is acceptable, model separate aggregates with eventual consistency.").
contrary_msg(aggregate, atomic_change, "If delay is acceptable, reconsider this boundary.").
contrary_msg(aggregate, one_root, "Find the single point of lasting external access.").
contrary_msg(aggregate, enforcement, "Check where consistency is enforced.").
contrary_msg(aggregate_root, root_entity, "Check whether it is an internal member.").
contrary_msg(aggregate_root, temporary_reference, "Investigate retained references to members.").
contrary_msg(repository, root_access, "Check whether this is an internal member.").
contrary_msg(repository, collection, "Check whether it exposes only storage operations.").
contrary_msg(repository, storage_hidden, "Identify which storage details reach the caller.").
contrary_msg(factory, creation_encapsulated, "Find who assembles the parts.").
contrary_msg(factory, valid_creation, "Identify which part of construction the caller must finish.").
contrary_msg(command, changes_state, "Consider Query if it returns information without changing state.").
% NOTE: command/returns_information message is resolved contextually in engine.lp (Matrix!F70 fix)!
contrary_msg(query, changes_state, "Check whether it also performs a Command.").
contrary_msg(query, returns_information, "Identify the result the caller receives.").
contrary_msg(domain_event, happened, "A request or scheduled reminder describes a desired future action, not a past occurrence.").
contrary_msg(domain_event, expert_interest, "Clarify its business significance.").
contrary_msg(use_case, actor_initiated, "Automated system-triggered notifications or background jobs are not actor-initiated Use Cases.").
contrary_msg(use_case, user_goal, "Ask whose goal is served and what success looks like.").
contrary_msg(use_case, goal_outcome, "A passive display screen or read-only preview alone is a Query/View, not a goal-completing Use Case.").
contrary_msg(application_service, use_case_flow, "Distinguish the user's goal from the operation carrying it out.").
contrary_msg(application_service, business_decision, "Consider Domain Service or an operation on an Entity or Value Object.").
contrary_msg(application_service, delegation, "Find who performs the business work.").
contrary_msg(domain_service, standalone, "Check whether it only coordinates work (Application Service).").
contrary_msg(domain_service, natural_owner, "Consider the Entity or Value Object that owns the behavior.").
contrary_msg(domain_service, business_decision, "Check the domain transformation even if it makes no policy decision.").
