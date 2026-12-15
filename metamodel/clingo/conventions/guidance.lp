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
