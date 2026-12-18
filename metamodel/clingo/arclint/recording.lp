arclint_structural_block(zone, "Zone", "A named, physical partition of the codebase resolved via file paths or directory boundaries. It acts as a jurisdictional area where a specific set of architectural rules, technology constraints, and dependency rules are strictly enforced.").
arclint_structural_block(question, "Open Question", "Something about a bounded context's model that the team has not settled, recorded in the domain file in place of a guess so that the gap is visible and can be answered. A question is never a rule; arclint enforces nothing from it and reports it only when asked what is open.").

arclint_unrecorded_concept(layered_architecture).
arclint_unrecorded_concept(supporting_subdomain).
arclint_concept_alias(relation, context_relation).
arclint_concept_alias(usecase, use_case).

arclint_claim_chooser(1, bounded_context).
arclint_claim_chooser(2, aggregate).
arclint_claim_chooser(3, aggregate_root).
arclint_claim_chooser(4, entity).
arclint_claim_chooser(5, value_object).
arclint_claim_chooser(6, invariant).
arclint_claim_chooser(7, assertion).
arclint_claim_chooser(8, specification).
arclint_claim_chooser(9, domain_event).
arclint_claim_chooser(10, domain_service).
arclint_claim_chooser(11, application_service).
arclint_claim_chooser(12, repository).
arclint_claim_chooser(13, factory).
arclint_claim_chooser(14, context_relation).
arclint_claim_chooser(15, use_case).

arclint_define_order(1, bounded_context).
arclint_define_order(2, aggregate).
arclint_define_order(3, aggregate_root).
arclint_define_order(4, repository).
arclint_define_order(5, factory).
arclint_define_order(6, entity).
arclint_define_order(7, value_object).
arclint_define_order(8, domain_service).
arclint_define_order(9, domain_event).
arclint_define_order(10, specification).
arclint_define_order(11, use_case).
arclint_define_order(12, invariant).
arclint_define_order(13, assertion).
arclint_define_order(14, question).

arclint_relation_kind_order(1, partnership).
arclint_relation_kind_order(2, shared_kernel).
arclint_relation_kind_order(3, customer_supplier).
arclint_relation_kind_order(4, conformist).
arclint_relation_kind_order(5, anticorruption_layer).
arclint_relation_kind_order(6, open_host_service).
arclint_relation_kind_order(7, published_language).
arclint_relation_kind_order(8, separate_ways).

arclint_block(1, domain, top, "A project's domain is the whole of its domain file, the one rules.arclint.yaml names under domain.file or, when it names none, the first of domain.arclint.yaml, domain.arclint.yml and domain.arclint.cml that exists; the file names it once at the top.").
arclint_property(domain, 1, project, true, "The name of the software whose domain the file records.").
arclint_property(domain, 2, description, false, "The domain in a few sentences, as the people in it would tell a newcomer.").
arclint_property(domain, 3, contexts, true, "The bounded contexts in play, a map keyed by context name; one model each.").
arclint_property(domain, 4, relations, false, "The context map: the relations between the recorded contexts, each upstream first.").

arclint_block(2, model, none, "One model per bounded context; the context's recorded terms are the model.").
arclint_block(3, ubiquitous_language, none, "A project's Ubiquitous Language is the whole of its domain file, one file per repository, written in YAML or in CML, one section per bounded context.").
arclint_block(4, context, none, "The general notion; a project records bounded contexts.").

arclint_block(5, bounded_context, contexts, "A map keyed by context name; the key is the name. The context's code is located from its recorded terms, or from a Zone spelled with the context's name when declared in rules.arclint.yaml.").
arclint_property(bounded_context, 1, name, true, "The context's name, lowercase, part of the ubiquitous language; the map key.").
arclint_property(bounded_context, 2, definition, true, "What the context is responsible for and which model it holds.").
arclint_property(bounded_context, 3, aggregates, false, "The context's aggregates, each with its identity, member entities, invariants, assertions, repository, and factory.").
arclint_property(bounded_context, 4, value_objects, false, "Value objects of the context, each with its invariants.").
arclint_property(bounded_context, 5, events, false, "The context's domain events.").
arclint_property(bounded_context, 6, services, false, "The context's domain services.").
arclint_property(bounded_context, 7, specifications, false, "The context's specifications.").
arclint_property(bounded_context, 8, usecases, false, "The context's use cases, each naming the aggregates it changes and reads and the one domain service that decides for it.").
arclint_property(bounded_context, 9, questions, false, "Open questions about the model, keyed, recorded in place of a guess; a question is never a rule and nothing is enforced from it.").

arclint_block(6, context_map, relations, "The context map is the set of recorded relations; it has no entry of its own.").

arclint_block(7, context_relation, relations, "").
arclint_property(context_relation, 1, from, true, "The upstream context.").
arclint_property(context_relation, 2, to, true, "The downstream context.").
arclint_property(context_relation, 3, kind, true, "One of the published kinds below.").
arclint_property(context_relation, 4, description, false, "What passes between the two contexts and which way, in the ubiquitous language.").

arclint_block(8, core_domain, none, "A designation of a context, not a recorded entry; the ruleset's Zones and Rules carry the investment it asks for.").
arclint_block(9, generic_subdomain, none, "A designation of a context or Zone, not a recorded entry.").
arclint_block(10, big_ball_of_mud, none, "A designation of a context; in a ruleset it is a Zone other Zones may not import from.").
arclint_block(11, domain_isolation, none, "The architecture, whichever one, is the Zones of rules.arclint.yaml and the Rules between them; the domain file does not repeat it.").

arclint_block(12, entity, entities, "Every entity is either the root of an aggregate, recorded as the aggregate itself, or a member of one, recorded under that aggregate's entities; there is no entity outside an aggregate.").
arclint_property(entity, 1, name, true, "The entity's name in the ubiquitous language, the name of its type in the code; the map key.").
arclint_property(entity, 2, definition, true, "What the entity is and what identity means for it.").
arclint_property(entity, 3, identity, false, "The value object that is the member's local identity, when the member has one worth naming.").
arclint_property(entity, 4, aliases, false, "Other names the team uses for the same term.").

arclint_block(13, value_object, value_objects, "A map keyed by name. An identity named by an aggregate or a member entity is a value object of the context whether or not it is recorded here.").
arclint_property(value_object, 1, name, true, "The value object's name, the name of its type in the code; the map key.").
arclint_property(value_object, 2, definition, true, "What the value describes and what makes two of them equal.").
arclint_property(value_object, 3, aliases, false, "Other names the team uses for the same term.").
arclint_property(value_object, 4, invariants, false, "The conditions a value of this kind always satisfies, a map from key to statement; a value that would violate one is never constructed.").

arclint_block(14, invariant, invariants, "A map from key to statement, or to the statement and verified_by when tests verify it, recorded under the aggregate or value object that owns it; the owner is the nesting, never a reference.").
arclint_property(invariant, 1, key, true, "The rule's name in kebab-case, unique within its owner and stable across edits. For an aggregate's invariant it also names the root method that enforces it: ensure followed by the key, spelled in the language's method case.").
arclint_property(invariant, 2, statement, true, "The rule in the ubiquitous language, as a domain expert would state it.").
arclint_property(invariant, 3, verified_by, false, "The automated tests that verify the rule, each spelled as its file's path from the repository root, a colon, and the test's name.").
arclint_citation(property(invariant, verified_by), 1, "evans2015", 0, "22", "Assertions", "", false).

arclint_block(15, assertion, assertions, "A map keyed by the assertion's name, recorded under the aggregate whose command it constrains or under the domain service whose operation it constrains; the assertions of a service are its contract.").
arclint_property(assertion, 1, key, true, "The assertion's name in kebab-case, unique within its owner; it names the check of this guarantee: the owner's method assert followed by the key, spelled in the language's method case.").
arclint_property(assertion, 2, on, true, "The operation the guarantee belongs to: a command of the root, or an operation of the service.").
arclint_property(assertion, 3, statement, true, "The guarantee as the domain expert states it, in the ubiquitous language.").
arclint_property(assertion, 4, verified_by, false, "The automated tests that verify the guarantee, each spelled as its file's path from the repository root, a colon, and the test's name.").
arclint_citation(property(assertion, verified_by), 1, "evans2015", 0, "22", "Assertions", "", false).
arclint_citation(property(assertion, verified_by), 2, "evans2015", 0, "14", "Services", "", false).

arclint_block(16, specification, specifications, "").
arclint_property(specification, 1, name, true, "The specification's name, the name of its type in the code; the map key.").
arclint_property(specification, 2, definition, true, "The criteria it states, in the ubiquitous language.").

arclint_block(17, business_rule, none, "Recorded as an invariant, an assertion, or a specification with one owner, or left unrecorded as an application policy or a guard.").

arclint_block(18, aggregate, aggregates, "A map keyed by the aggregate's name, which is the root's name; the entry is the root. The aggregate's code is where its root is declared.").
arclint_property(aggregate, 1, name, true, "The aggregate's name, which is the name of its root entity and of the root's type in the code; the map key.").
arclint_property(aggregate, 2, definition, true, "What the aggregate is and what changes together inside it.").
arclint_property(aggregate, 3, identity, true, "The value object that is the root's global identity, a term of the context.").
arclint_property(aggregate, 4, aliases, false, "Other names the team uses for the same term.").
arclint_property(aggregate, 5, entities, false, "The aggregate's member entities other than the root, a map keyed by name; each has a local identity.").
arclint_property(aggregate, 6, invariants, false, "The aggregate's invariants, a map from key to statement; each key names the rule, and ensure followed by the key names the root method that enforces it.").
arclint_property(aggregate, 7, assertions, false, "Post-conditions of the root's operations, a map keyed by the assertion's name.").
arclint_property(aggregate, 8, repository, false, "The name of the aggregate's repository type when the aggregate needs global access.").
arclint_property(aggregate, 9, factory, false, "The name of the factory that assembles the aggregate when construction is complex.").

arclint_block(19, aggregate_root, aggregates, "The root is the aggregate's entry itself; the aggregate's name is the root's name and the aggregate's identity is the root's.").
arclint_block(20, command, none, "A command has no entry of its own; its name is the `on` of the assertions recorded under its aggregate.").
arclint_block(21, query, none, "A query is not recorded; a predicate experts name and pass around is recorded as a specification instead.").

arclint_block(22, domain_event, events, "A map keyed by the event's name.").
arclint_property(domain_event, 1, name, true, "The event's name, the name of its type in the code, phrased as something that happened; the map key.").
arclint_property(domain_event, 2, definition, true, "What happened and who cares.").
arclint_property(domain_event, 3, raised_by, false, "The aggregate whose operation raises it.").

arclint_block(23, domain_service, services, "A map keyed by the service's name; its assertions are its contract, each on one operation of the service.").
arclint_property(domain_service, 1, name, true, "The service's name, the name of its type in the code; the map key.").
arclint_property(domain_service, 2, definition, true, "The business decision it makes and across which aggregates.").
arclint_property(domain_service, 3, assertions, false, "The service's contract: a map keyed by the assertion's name, each with on and statement.").

arclint_block(24, use_case, usecases, "A map keyed by the use case's name, under the bounded context it belongs to. A use case is a term of its context. It names the aggregates it changes and reads and the one domain service that decides for it, and records no rule of its own.").
arclint_property(use_case, 1, name, true, "The action the use case performs, in the ubiquitous language, and the name its operation carries in the code; the map key.").
arclint_property(use_case, 2, definition, true, "The goal the use case reaches, as the one who starts it would say it.").
arclint_property(use_case, 3, started_by, false, "Who or what starts the use case: a person, an external system, a schedule, or an event of another context.").
arclint_property(use_case, 4, decided_by, false, "The one domain service of the context whose operation makes the business decision the use case carries out.").
arclint_property(use_case, 5, changes, false, "The aggregates of the context whose instances the use case adds, saves, or removes.").
arclint_property(use_case, 6, reads, false, "The aggregates of the context the use case loads and does not change.").

arclint_block(25, application_service, none, "Application services are the use cases of the application Zone in rules.arclint.yaml; the domain file does not record them.").
arclint_block(26, repository, aggregates, "Recorded as the `repository` property of its aggregate; it has no entry of its own.").
arclint_block(27, factory, aggregates, "Recorded as the `factory` property of its aggregate; it has no entry of its own.").
arclint_block(28, module, none, "A Module is a partition of the model, and arclint's partition of the code is the Zone.").
arclint_block(29, zone, none, "Zones are declared in rules.arclint.yaml with the paths they own; the domain file never names one.").

arclint_block(30, question, questions, "A map from key to the question's text, under the context it is about; the loader rejects an empty key, a key that is not kebab-case, or empty text.").
arclint_property(question, 1, key, true, "The question's name in kebab-case, unique within its context; the map key.").
arclint_property(question, 2, text, true, "The question, as the team would ask a domain expert.").

arclint_concept_target(K, aggregate_property, K) :- concept(K, _, _, _, _), arclint_property(aggregate, _, K, _, _).
arclint_concept_target(K, direct, K) :- concept(K, _, _, _, _), arclint_block(_, K, Sec, _), Sec != top, Sec != none, Sec != relations, not arclint_concept_target(K, aggregate_property, _).
arclint_concept_target(K, relation_kind, K) :- concept(K, _, _, _, _), specializes(K, context_relation).
arclint_concept_target(K, not_recorded, none) :- concept(K, _, _, _, _), not arclint_concept_target(K, direct, _), not arclint_concept_target(K, aggregate_property, _), not arclint_concept_target(K, relation_kind, _).
