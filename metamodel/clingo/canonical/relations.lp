% =============================================================================
% ArcLint DDD Classifier: Typed Concept Relationship DAG & Ontology Coherence
% =============================================================================

% -----------------------------------------------------------------------------
% 1. specializes(SubConcept, SuperConcept): strict taxonomy (acyclic DAG)
% -----------------------------------------------------------------------------
specializes(invariant,            business_rule).
specializes(aggregate_root,       entity).
specializes(bounded_context,      context).

specializes(partnership,          context_relation).
specializes(shared_kernel,        context_relation).
specializes(customer_supplier,    context_relation).
specializes(conformist,           context_relation).
specializes(anticorruption_layer, context_relation).
specializes(open_host_service,    context_relation).
specializes(published_language,   context_relation).
specializes(separate_ways,        context_relation).

specializes(core_domain,          domain).
specializes(generic_subdomain,    domain).
specializes(supporting_subdomain, domain).

% -----------------------------------------------------------------------------
% 2. incompatible(ConceptA, ConceptB): mutually exclusive roles on one candidate
% -----------------------------------------------------------------------------
incompatible(entity,              value_object).
incompatible(command,             query).
incompatible(conformist,          anticorruption_layer).
incompatible(separate_ways,       partnership).
incompatible(separate_ways,       shared_kernel).
incompatible(separate_ways,       customer_supplier).
incompatible(separate_ways,       conformist).
incompatible(separate_ways,       anticorruption_layer).
incompatible(separate_ways,       open_host_service).
incompatible(separate_ways,       published_language).
incompatible(core_domain,         generic_subdomain).
incompatible(core_domain,         supporting_subdomain).
incompatible(generic_subdomain,   supporting_subdomain).
incompatible(domain_event,        command).
incompatible(domain_event,        query).
incompatible(domain_event,        use_case).
incompatible(domain_event,        application_service).
incompatible(domain_event,        domain_service).
incompatible(aggregate,           value_object).
incompatible(application_service, domain_service).

% -----------------------------------------------------------------------------
% 3. can_realize(Realizer, Target): tactical pattern expressing/realizing a role
% -----------------------------------------------------------------------------
can_realize(specification,        invariant).
can_realize(specification,        business_rule).
can_realize(assertion,            invariant).
can_realize(assertion,            business_rule).
can_realize(application_service,  use_case).
can_realize(command,              use_case).
can_realize(query,                use_case).
can_realize(factory,              aggregate).
can_realize(repository,           aggregate).
can_realize(layered_architecture, domain_isolation).

% -----------------------------------------------------------------------------
% 4. can_contain(Whole, Part): structural containment hierarchy
% -----------------------------------------------------------------------------
can_contain(domain,          bounded_context).
can_contain(domain,          core_domain).
can_contain(domain,          supporting_subdomain).
can_contain(domain,          generic_subdomain).
can_contain(bounded_context, ubiquitous_language).
can_contain(bounded_context, aggregate).
can_contain(bounded_context, value_object).
can_contain(bounded_context, domain_event).
can_contain(bounded_context, domain_service).
can_contain(bounded_context, specification).
can_contain(bounded_context, repository).
can_contain(bounded_context, factory).
can_contain(bounded_context, module).
can_contain(aggregate,       aggregate_root).
can_contain(aggregate,       entity).
can_contain(aggregate,       value_object).
can_contain(aggregate,       invariant).
can_contain(context_map,     bounded_context).
can_contain(context_map,     context_relation).

% -----------------------------------------------------------------------------
% 5. can_cause(Trigger, Effect): behavioral / causal flow
% -----------------------------------------------------------------------------
can_cause(use_case,     command).
can_cause(use_case,     query).
can_cause(command,      domain_event).
can_cause(domain_event, application_service).
can_cause(domain_event, command).

% -----------------------------------------------------------------------------
% 6. Formal predicate implications ensuring logical coherence of DAG relations
%    implies_pred(P1, V1, P2, V2): whenever P1=V1 holds, P2=V2 must also hold.
% -----------------------------------------------------------------------------

% Context relations that integrate imply connected=yes and one_relationship=yes
implies_pred(shared_success,  yes, connected,        yes).
implies_pred(shared_subset,   yes, connected,        yes).
implies_pred(priorities,      yes, connected,        yes).
implies_pred(adopts_model,    yes, connected,        yes).
implies_pred(translation,     yes, connected,        yes).
implies_pred(open_protocol,   yes, connected,        yes).
implies_pred(shared_language, yes, connected,        yes).

implies_pred(shared_success,  yes, one_relationship, yes).
implies_pred(shared_subset,   yes, one_relationship, yes).
implies_pred(priorities,      yes, one_relationship, yes).
implies_pred(adopts_model,    yes, one_relationship, yes).
implies_pred(translation,     yes, one_relationship, yes).
implies_pred(open_protocol,   yes, one_relationship, yes).
implies_pred(shared_language, yes, one_relationship, yes).

% Strategic subdomains: Core implies project_motivation=yes (and domain inheritance via specializes)
implies_pred(business_asset, yes, project_motivation, yes).

% Past Domain Event is an occurrence in the past, not an operation or user goal
implies_pred(happened, yes, changes_state, no).
implies_pred(happened, yes, returns_information, no).
implies_pred(happened, yes, user_goal, no).
implies_pred(happened, yes, use_case_flow, no).
implies_pred(happened, yes, standalone, no).

% Aggregate Root is an Entity with unique identity (Evans p. 16; Vernon p. 380)
implies_pred(root_entity, yes, identity, yes).
implies_pred(one_root, yes, identity, yes).

% Standalone Domain Service is distinct from pure Application Service coordination
implies_pred(standalone, yes, use_case_flow, no).

% Bounded Context implies Context (setting=yes)
implies_pred(model_boundary, yes, setting, yes).
