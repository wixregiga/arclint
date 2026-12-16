% =============================================================================
% ArcLint DDD Classifier: Bibliography Works & Cited Passages
% =============================================================================

% work(WorkKey, Author, Title, Edition, Standing, License).
work("evans2015", "Eric Evans", "Domain-Driven Design Reference: Definitions and Pattern Summaries", "2015", "Tier 1 · read", "CC BY 4.0").
work("evans-fowler-1997", "Eric Evans, Martin Fowler", "Specifications", "1997", "Tier 1 · read", "All rights reserved").
work("fowler-aggregate", "Martin Fowler", "DDD_Aggregate", "2013-04-23", "Tier 2 · read", "All rights reserved").
work("fowler-bounded-context", "Martin Fowler", "BoundedContext", "2014-01-15", "Tier 2 · read", "All rights reserved").
work("fowler-ubiquitous-language", "Martin Fowler", "UbiquitousLanguage", "2006-10-31", "Tier 2 · read", "All rights reserved").
work("fowler-evans-classification", "Martin Fowler", "EvansClassification", "2005-12-14", "Tier 2 · read", "All rights reserved").
work("fowler-domain-event", "Martin Fowler", "Domain Event", "2005-12-12", "Tier 2 · read", "All rights reserved").
work("fowler-anemic-domain-model", "Martin Fowler", "AnemicDomainModel", "2003-11-25", "Tier 2 · read", "All rights reserved").
work("fowler-cqs", "Martin Fowler", "CommandQuerySeparation", "2005-12-05", "Tier 2 · read", "All rights reserved").
work("stafford-business-logic", "Randy Stafford", "Service Layer, Kinds of Business Logic (Patterns of Enterprise Application Architecture excerpt)", "2002", "Tier 2 · read", "All rights reserved").
work("vernon-iddd-ch1", "Vaughn Vernon", "Getting Started with Domain-Driven Design (Implementing Domain-Driven Design, chapter 1 excerpt)", "2013", "Tier 1 · read", "All rights reserved").
work("vernon-iddd-sample-pages", "Vaughn Vernon", "Implementing Domain-Driven Design, publisher sample pages (front matter, chapter 10 pp. 347-388, index pp. 589-612)", "2013", "Tier 1 · read", "All rights reserved").
work("vernon-effective-aggregate-design-1", "Vaughn Vernon", "Effective Aggregate Design Part I: Modeling a Single Aggregate", "2011", "Tier 1 · read", "All rights reserved").
work("jacobson", "Ivar Jacobson, Ian Spence, Kurt Bittner", "Use-Case 2.0 • The Definitive Guide", "2023 edition", "Primary • read", "All rights reserved").
work("vernon2013", "Vaughn Vernon", "Implementing Domain-Driven Design", "2013", "Tier 1 · carried", "All rights reserved").

% citation(ConceptKey, PredKey, WorkKey, Section, Page, Excerpt).
citation(domain, subject_area, "evans2015", "Definitions", "vi", "A sphere of knowledge, influence, or activity.").
citation(model, abstraction, "evans2015", "Definitions", "vi", "A system of abstractions that describes selected aspects of a domain").
citation(model, solves_problem, "evans2015", "Definitions", "vi", "can be used to solve problems related to that domain").
citation(ubiquitous_language, model_language, "evans2015", "Definitions", "vi", "A language structured around the domain model").
citation(ubiquitous_language, shared_vocabulary, "fowler-ubiquitous-language", "Ubiquitous Language", "", "a common, rigorous language between developers and users").
citation(ubiquitous_language, speech_and_code, "evans2015", "Ubiquitous Language", "4", "in the code").
citation(context, setting, "evans2015", "Definitions", "vi", "The setting in which a word or statement appears that determines its meaning.").
citation(bounded_context, model_boundary, "evans2015", "Definitions", "vi", "within which a particular model is defined and applicable").
citation(bounded_context, consistent_terms, "evans2015", "Bounded Context", "2", "model concepts and terms strictly consistent").
citation(context_map, models_in_play, "evans2015", "Context Map", "29", "Identify each model in play on the project").
citation(context_map, map_contacts, "evans2015", "Context Map", "29", "points of contact").
citation(context_map, current_terrain, "evans2015", "Context Map", "29", "existing terrain").
citation(context_relation, one_relationship, "fowler-bounded-context", "Bounded Context", "", "dividing them into different Bounded Contexts and being explicit about their interrelationships").
citation(partnership, shared_success, "evans2015", "Partnership", "30", "succeed or fail together").
citation(partnership, joint_planning, "evans2015", "Partnership", "30", "coordinated planning").
citation(shared_kernel, shared_subset, "evans2015", "Shared Kernel", "31", "subset of the model").
citation(shared_kernel, consultation, "evans2015", "Shared Kernel", "31", "consultation").
citation(customer_supplier, priorities, "evans2015", "Customer/Supplier Development", "32", "downstream priorities factor into upstream planning").
citation(customer_supplier, customer_role, "evans2015", "Customer/Supplier Development", "32", "downstream priorities factor into upstream planning").
citation(conformist, adopts_model, "evans2015", "Conformist", "33", "adhering to the model of the upstream team").
citation(conformist, translation, "evans2015", "Conformist", "33", "adhering to the model of the upstream team").
citation(anticorruption_layer, translation, "evans2015", "Anticorruption Layer", "34", "the layer translates in one or both directions").
citation(anticorruption_layer, protects_model, "evans2015", "Anticorruption Layer", "34", "your own domain model").
citation(open_host_service, open_protocol, "evans2015", "Open-host Service", "35", "Open the protocol").
citation(published_language, shared_language, "evans2015", "Published Language", "36", "a well-documented shared language that can express the necessary domain information").
citation(published_language, exchange, "evans2015", "Published Language", "36", "a well-documented shared language that can express the necessary domain information").
citation(separate_ways, connected, "evans2015", "Separate Ways", "37", "have no connection").
citation(core_domain, business_asset, "evans2015", "Core Domain", "40", "the real business asset").
citation(core_domain, distilled, "evans2015", "Core Domain", "40", "mass of supporting model and code").
citation(generic_subdomain, project_motivation, "evans2015", "Generic Subdomains", "41", "not the motivation for").
citation(generic_subdomain, generic_model, "evans2015", "Generic Subdomains", "41", "Leave no trace of your specialties").
citation(big_ball_of_mud, mixed_models, "evans2015", "Big Ball of Mud", "38", "models are mixed and boundaries are inconsistent").
citation(big_ball_of_mud, containment, "evans2015", "Big Ball of Mud", "38", "Draw a boundary").
citation(domain_isolation, outside_dependency, "evans2015", "Layered Architecture", "10", "isolate it from the user interface, application, and infrastructure code.").
citation(layered_architecture, partition, "evans2015", "Layered Architecture", "10", "Develop a design within each layer that is cohesive and that depends only on the layers below.").
citation(layered_architecture, cohesive, "evans2015", "Layered Architecture", "10", "Develop a design within each layer that is cohesive and that depends only on the layers below.").
citation(layered_architecture, downward, "evans2015", "Layered Architecture", "10", "Develop a design within each layer that is cohesive and that depends only on the layers below.").
citation(module, concept_group, "evans2015", "Modules", "15", "a cohesive set of concepts").
citation(module, domain_name, "evans2015", "Modules", "15", "part of the ubiquitous language").
citation(module, independent_reasoning, "evans2015", "Modules", "15", "understood and reasoned about independently").
citation(entity, identity, "fowler-evans-classification", "Entity", "", "a distinct identity that runs through time and different representations").
citation(entity, continuity, "fowler-evans-classification", "Entity", "", "a distinct identity that runs through time and different representations").
citation(value_object, identity, "evans2015", "Value Objects", "12", "no conceptual identity").
citation(value_object, value_equality, "fowler-evans-classification", "Value Object", "", "Two value objects with the same values for all their attributes are considered equal.").
citation(value_object, characteristic, "evans2015", "Value Objects", "12", "some characteristic of a thing").
citation(value_object, immutable, "evans2015", "Value Objects", "12", "immutable").
citation(business_rule, expert_rule, "stafford-business-logic", "Kinds of Business Logic", "", "having to do purely with the problem domain").
citation(invariant, observable, "vernon-iddd-sample-pages", "Model True Invariants in Consistency Boundaries", "353", "An invariant is a business rule that must always be consistent.").
citation(assertion, explicit_guarantee, "evans2015", "Assertions", "22", "invariants of classes and aggregates").
citation(assertion, operation_guarantee, "evans2015", "Assertions", "22", "contracts of services and entity modifiers").
citation(specification, predicate, "evans-fowler-1997", "Introduction", "1", "separate the statement of how to match a candidate, from the candidate object that it is matched against").
citation(specification, separate_criterion, "evans-fowler-1997", "Introduction", "1", "separate the statement of how to match a candidate, from the candidate object that it is matched against").
citation(aggregate, cluster, "fowler-aggregate", "DDD Aggregate", "", "a cluster of domain objects that can be treated as a single unit").
citation(aggregate, invariant_boundary, "vernon-iddd-sample-pages", "Model True Invariants in Consistency Boundaries", "353", "An invariant is a business rule that must always be consistent.").
citation(aggregate, atomic_change, "vernon-effective-aggregate-design-1", "Model True Invariants in Consistency Boundaries", "3", "aggregate is synonymous with transactional consistency boundary.").
citation(aggregate, one_root, "fowler-aggregate", "DDD Aggregate", "", "Any references from outside the aggregate should only go to the aggregate root.").
citation(aggregate, enforcement, "evans2015", "Aggregates", "16", "the root or some designated framework mechanism").
citation(aggregate_root, root_entity, "fowler-aggregate", "DDD Aggregate", "", "Any references from outside the aggregate should only go to the aggregate root.").
citation(aggregate_root, temporary_reference, "evans2015", "Aggregates", "16", "for use within a single operation only").
citation(repository, root_access, "evans2015", "Repositories", "17", "Provide repositories only for aggregate roots that actually need direct access").
citation(repository, collection, "evans2015", "Repositories", "17", "in-memory collection of all objects").
citation(repository, storage_hidden, "evans2015", "Repositories", "17", "storage and query technology").
citation(factory, creation_encapsulated, "evans2015", "Factories", "18", "the responsibility for creating instances").
citation(factory, valid_creation, "evans2015", "Factories", "18", "Create an entire aggregate as a piece, enforcing its invariants").
citation(command, changes_state, "fowler-cqs", "Commands", "", "Change the state of a system but do not return a value.").
citation(command, returns_information, "fowler-cqs", "Commands", "", "Change the state of a system but do not return a value.").
citation(query, changes_state, "fowler-cqs", "Queries", "", "Return a result and do not change the observable state of the system").
citation(query, returns_information, "fowler-cqs", "Queries", "", "Return a result and do not change the observable state of the system").
citation(domain_event, happened, "fowler-domain-event", "Domain Event", "", "Captures the memory of something interesting which affects the domain").
citation(domain_event, expert_interest, "evans2015", "Domain Events", "13", "that domain experts care about").
citation(use_case, user_goal, "jacobson", "Glossary of Terms", "51", "A use case is all the ways of using a system to achieve a particular goal for a particular user.").
citation(application_service, use_case_flow, "vernon-iddd-ch1", "How To Do DDD", "", "Each Application Service method would be modified to deal with a single use case flow or user story").
citation(application_service, business_decision, "fowler-anemic-domain-model", "Application Layer, quoting Evans", "", "It does not contain business rules or knowledge, but only coordinates tasks and delegates work to collaborations of domain objects").
citation(application_service, delegation, "fowler-anemic-domain-model", "Application Layer, quoting Evans", "", "It does not contain business rules or knowledge, but only coordinates tasks and delegates work to collaborations of domain objects").
citation(domain_service, standalone, "evans2015", "Services", "14", "significant process or transformation").
citation(domain_service, natural_owner, "evans2015", "Services", "14", "not a natural responsibility of an entity or value object").
citation(domain_service, business_decision, "fowler-anemic-domain-model", "Application Layer, quoting Evans", "", "It does not contain business rules or knowledge, but only coordinates tasks and delegates work to collaborations of domain objects").

paraphrase(dummy_none, dummy_none, "evans2015", "", "", "") :- #false.
citation(supporting_subdomain, project_motivation, "evans2015", "Generic Subdomains", "41", "details that belong to specialties which are not your primary focus but play a supporting role").
citation(supporting_subdomain, generic_model, "evans2015", "Generic Subdomains", "41", "details that belong to specialties which are not your primary focus but play a supporting role").
citation(supporting_subdomain, supports_core, "evans2015", "Core Domain", "40", "Justify investment in any other part by how it supports the distilled core.").
citation(assertion, observable, "evans2015", "Assertions", "22", "invariants of classes and aggregates").
work("vernon-part2", "Vaughn Vernon", "Effective Aggregate Design Part II", "2011", "Tier 1 · read", "All rights reserved").
citation(aggregate, immediate_exclusivity_required, "vernon-part2", "Use Eventual Consistency Outside the Boundary", "PDF 3", "Ask the domain experts if they could tolerate some time delay").
citation(use_case, user_goal, "vernon-iddd-ch1", "How To Do DDD", "", "a single use case flow or user story").
citation(invariant, observable, "evans2015", "Aggregates", "16", "Define properties and invariants for the aggregate as a whole and give enforcement responsibility to the root or some designated framework mechanism.").
citation(assertion, operation_guarantee, "evans2015", "Assertions", "22", "post-conditions of operations").
citation(command, changes_state, "evans2015", "Side-Effect-Free Functions", "21", "Strictly segregate commands (methods which result in modifications to observable state) into very simple operations that do not return domain information.").
citation(command, returns_information, "evans2015", "Side-Effect-Free Functions", "21", "Strictly segregate commands (methods which result in modifications to observable state) into very simple operations that do not return domain information.").
citation(aggregate, one_root, "evans2015", "Aggregates", "16", "Choose one entity to be the root of each aggregate").
citation(aggregate_root, root_entity, "evans2015", "Aggregates", "16", "Choose one entity to be the root of each aggregate").
citation(aggregate_root, root_entity, "vernon-iddd-sample-pages", "Create a Root Entity with Unique Identity", "380", "Model one Entity as the Aggregate Root.").
citation(domain_event, happened, "evans2015", "Domain Events", "13", "A domain event is a full-fledged part of the domain model, a representation of something that happened in the domain.").
citation(K,P,W,S,N,T) :- paraphrase(K,P,W,S,N,T).
