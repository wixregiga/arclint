arclint_only_block(question).
arclint_only_block(zone).
arclint_unrecorded_concept(layered_architecture).
arclint_unrecorded_concept(supporting_subdomain).
arclint_unrecorded_concept(use_case).
arclint_concept_alias(relation, context_relation).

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
arclint_define_order(11, invariant).
arclint_define_order(12, assertion).
arclint_define_order(13, question).

arclint_phase(1, strategic, "Strategic design", "The part of Domain-Driven Design that decides which models are in play, where each applies, and how they relate: bounded contexts, the ubiquitous language inside each, the context map between them, and the distillation that separates the core domain from the rest.").
arclint_citation(phase(strategic), 1, "evans2015", 0, "28", "Context Mapping for Strategic Design", "", false).
arclint_citation(phase(strategic), 2, "evans2015", 0, "40", "Core Domain", "", false).
arclint_phase(2, tactical, "Tactical design", "The building blocks a single model is built from and the consistency rules each carries: entities, value objects, aggregates and their invariants, domain events, services, repositories, factories, modules, and the supple-design practices of assertions and specifications.").
arclint_citation(phase(tactical), 1, "evans2015", 0, "9", "Building Blocks of a Model-Driven Design", "", false).
arclint_citation(phase(tactical), 2, "evans2015", 0, "19", "Supple Design", "", false).
arclint_phase(3, structural, "Structural vocabulary", "arclint's own terms for the physical layout of a codebase: what it observes and where its rules apply. They are defined here and not cited, because arclint is their source; they are not part of Domain-Driven Design and never appear in a project's domain file.").

arclint_block(1, domain, "Domain", strategic, "A sphere of knowledge, influence, or activity. The subject area to which the user applies a program is the domain of the software.", top, "A project's domain is the whole of its domain file, the one rules.arclint.yaml names under domain.file or, when it names none, the first of domain.arclint.yaml, domain.arclint.yml and domain.arclint.cml that exists; the file names it once at the top.").
arclint_citation(block(domain), 1, "evans2015", 0, "vi", "Definitions", "", false).
arclint_property(domain, 1, project, true, "The name of the software whose domain the file records.").
arclint_property(domain, 2, description, false, "The domain in a few sentences, as the people in it would tell a newcomer.").
arclint_property(domain, 3, contexts, true, "The bounded contexts in play, a map keyed by context name; one model each.").
arclint_property(domain, 4, relations, false, "The context map: the relations between the recorded contexts, each upstream first.").

arclint_block(2, model, "Model", strategic, "A system of abstractions that describes selected aspects of a domain and can be used to solve problems related to that domain. A model has meaning only inside a bounded context.", none, "One model per bounded context; the context's recorded terms are the model.").
arclint_citation(block(model), 1, "evans2015", 0, "vi", "Definitions", "", false).
arclint_citation(block(model), 2, "evans2015", 0, "2", "Bounded Context", "", false).

arclint_block(3, ubiquitous_language, "Ubiquitous Language", strategic, "A language structured around the domain model and used by all team members within a bounded context to connect all the activities of the team with the software. The model is the backbone of the language; the code uses the same terms as the conversation, and a change in the language is a change to the model.", none, "A project's Ubiquitous Language is the whole of its domain file, one file per repository, written in YAML or in CML, one section per bounded context.").
arclint_citation(block(ubiquitous_language), 1, "evans2015", 0, "vi", "Definitions", "", false).
arclint_citation(block(ubiquitous_language), 2, "evans2015", 0, "4", "Ubiquitous Language", "", false).
arclint_citation(block(ubiquitous_language), 3, "fowler-ubiquitous-language", 0, "", "", "", false).
arclint_citation(block(ubiquitous_language), 4, "evans2003", 2, "24", "", "", false).

arclint_block(4, context, "Context", strategic, "The setting in which a word or statement appears that determines its meaning. Statements about a model can only be understood in a context.", none, "The general notion; a project records bounded contexts.").
arclint_citation(block(context), 1, "evans2015", 0, "vi", "Definitions", "", false).

arclint_block(5, bounded_context, "Bounded Context", strategic, "A description of a boundary, typically a subsystem or the work of a particular team, within which a particular model is defined and applicable. The boundary is set explicitly in terms of team organization, usage within specific parts of the application, and physical manifestations such as code bases and database schemas.", contexts, "A map keyed by context name; the key is the name. The context's code is located from its recorded terms: the declarations that spell them, found in the repository, and the code is the packages or files holding its aggregate roots plus the file of every other term. When rules.arclint.yaml declares a Zone spelled with the context's name, the terms are looked for in that Zone alone and every file of the Zone is the context's code.").
arclint_citation(block(bounded_context), 1, "evans2015", 0, "vi", "Definitions", "", false).
arclint_citation(block(bounded_context), 2, "evans2015", 0, "2", "Bounded Context", "", false).
arclint_citation(block(bounded_context), 3, "fowler-bounded-context", 0, "", "", "", false).
arclint_citation(block(bounded_context), 4, "vernon2013", 2, "62", "", "", false).
arclint_property(bounded_context, 1, name, true, "The context's name, lowercase, part of the ubiquitous language; the map key.").
arclint_property(bounded_context, 2, definition, true, "What the context is responsible for and which model it holds.").
arclint_property(bounded_context, 3, aggregates, false, "The context's aggregates, each with its identity, member entities, invariants, assertions, repository, and factory.").
arclint_property(bounded_context, 4, value_objects, false, "Value objects of the context, each with its invariants.").
arclint_property(bounded_context, 5, events, false, "The context's domain events.").
arclint_property(bounded_context, 6, services, false, "The context's domain services.").
arclint_property(bounded_context, 7, specifications, false, "The context's specifications.").
arclint_property(bounded_context, 8, questions, false, "Open questions about the model, keyed, recorded in place of a guess; a question is never a rule and nothing is enforced from it.").

arclint_block(6, context_map, "Context Map", strategic, "The named bounded contexts in play on a project and the points of contact between their models: the translation for any communication, what is shared, what is isolated, and which way influence runs. It maps the existing terrain; transformations come later.", relations, "The context map is the set of recorded relations; it has no entry of its own.").
arclint_citation(block(context_map), 1, "evans2015", 0, "29", "Context Map", "", false).
arclint_citation(block(context_map), 2, "fowler-bounded-context", 0, "", "", "", false).
arclint_citation(block(context_map), 3, "vernon2013", 3, "87", "", "", false).

arclint_block(7, context_relation, "Context Relation", strategic, "One point of contact on the context map, a relationship between an upstream context, whose actions affect the downstream context's success, and a downstream context, whose actions do not significantly affect the upstream. Its kind is one of the published relationship patterns.", relations, "").
arclint_citation(block(context_relation), 1, "evans2015", 0, "28", "upstream-downstream", "", false).
arclint_citation(block(context_relation), 2, "evans2015", 0, "29", "Context Map", "", false).
arclint_property(context_relation, 1, from, true, "The upstream context.").
arclint_property(context_relation, 2, to, true, "The downstream context.").
arclint_property(context_relation, 3, kind, true, "One of the published kinds below.").
arclint_property(context_relation, 4, description, false, "What passes between the two contexts and which way, in the ubiquitous language.").
arclint_kind(context_relation, 1, partnership, "The two contexts succeed or fail together; the teams coordinate planning and the evolution of their interfaces. Influence runs both ways.").
arclint_citation(kind(context_relation, partnership), 1, "evans2015", 0, "30", "Partnership", "", false).
arclint_kind(context_relation, 2, shared_kernel, "An explicitly bounded subset of the model, and the code and database design associated with it, that the two teams agree to share and change only in consultation. Influence runs both ways.").
arclint_citation(kind(context_relation, shared_kernel), 1, "evans2015", 0, "31", "Shared Kernel", "", false).
arclint_kind(context_relation, 3, customer_supplier, "The downstream team is the upstream team's customer; downstream priorities factor into upstream planning and jointly developed acceptance tests validate the interface.").
arclint_citation(kind(context_relation, customer_supplier), 1, "evans2015", 0, "32", "Customer/Supplier Development", "", false).
arclint_kind(context_relation, 4, conformist, "The downstream team eliminates translation by adhering to the upstream model as it is, sharing the upstream's ubiquitous language.").
arclint_citation(kind(context_relation, conformist), 1, "evans2015", 0, "33", "Conformist", "", false).
arclint_kind(context_relation, 5, anticorruption_layer, "The downstream context isolates itself with a layer that presents the upstream's functionality in terms of the downstream's own model, translating in one or both directions.").
arclint_citation(kind(context_relation, anticorruption_layer), 1, "evans2015", 0, "34", "Anticorruption Layer", "", false).
arclint_kind(context_relation, 6, open_host_service, "The upstream context defines an open protocol giving access to its subsystem as a set of services, augmented by one-off translators only for idiosyncratic clients.").
arclint_citation(kind(context_relation, open_host_service), 1, "evans2015", 0, "35", "Open-host Service", "", false).
arclint_kind(context_relation, 7, published_language, "The two contexts translate through a well-documented shared language that can express the necessary domain information, often combined with an open-host service.").
arclint_citation(kind(context_relation, published_language), 1, "evans2015", 0, "36", "Published Language", "", false).
arclint_kind(context_relation, 8, separate_ways, "The two contexts have no connection at all, so each may find simple, specialized solutions within its own scope.").
arclint_citation(kind(context_relation, separate_ways), 1, "evans2015", 0, "37", "Separate Ways", "", false).

arclint_block(8, core_domain, "Core Domain", strategic, "The critical core of the model, the real business asset, boiled down and kept small so it can be distinguished from the mass of supporting model and code, and where the deepest model and the best developers are invested.", none, "A designation of a context, not a recorded entry; the ruleset's Zones and Rules carry the investment it asks for.").
arclint_citation(block(core_domain), 1, "evans2015", 0, "40", "Core Domain", "", false).

arclint_block(9, generic_subdomain, "Generic Subdomain", strategic, "A cohesive subdomain that is not the motivation for the project, factored out into a separate module as a generic model, kept free of the project's specialties, and developed with lower priority than the core domain.", none, "A designation of a context or Zone, not a recorded entry.").
arclint_citation(block(generic_subdomain), 1, "evans2015", 0, "41", "Generic Subdomains", "", false).

arclint_block(10, big_ball_of_mud, "Big Ball of Mud", strategic, "A part of a system where models are mixed and boundaries are inconsistent, designated as such by drawing a boundary around the whole mess so that no sophisticated modeling is attempted inside it and it is kept from sprawling into other contexts.", none, "A designation of a context; in a ruleset it is a Zone other Zones may not import from.").
arclint_citation(block(big_ball_of_mud), 1, "evans2015", 0, "38", "Big Ball of Mud", "", false).

arclint_block(11, domain_isolation, "Isolating the Domain", tactical, "The expression of the domain model and the business logic kept free of any dependency on infrastructure, user interface, or application logic that is not business logic, so that the domain objects, relieved of displaying, storing, and managing themselves, can be focused on expressing the model. The key goal is isolation; a layered architecture is one way to reach it, and hexagonal and related patterns serve as well or better to the degree that they keep the model's expression free of references to other system concerns. Domain-Driven Design demands the isolation, not any one architecture around it.", none, "The architecture, whichever one, is the Zones of rules.arclint.yaml and the Rules between them; the domain file does not repeat it, and the isolation can only be judged where the ruleset declares Zones. The only demand the meta-model makes of the architecture is the isolation below.").
arclint_citation(block(domain_isolation), 1, "evans2015", 0, "10", "Layered Architecture", "", false).
arclint_citation(block(domain_isolation), 2, "evans2003", 4, "", "Isolating the Domain", "", false).
arclint_citation(block(domain_isolation), 3, "fowler-architecture", 0, "", "", "", false).

arclint_block(12, entity, "Entity", tactical, "An object defined primarily by its identity rather than its attributes: a thread of identity that runs through time and often across distinct representations, whose attributes may change while it stays the same thing. The model defines what it means to be the same thing.", entities, "Every entity is either the root of an aggregate, recorded as the aggregate itself, or a member of one, recorded under that aggregate's entities; there is no entity outside an aggregate. A member's identity is local, distinct only inside its aggregate.").
arclint_citation(block(entity), 1, "evans2015", 0, "11", "Entities", "", false).
arclint_citation(block(entity), 2, "fowler-evans-classification", 0, "", "", "", false).
arclint_citation(block(entity), 3, "vernon2013", 5, "171", "", "", false).
arclint_property(entity, 1, name, true, "The entity's name in the ubiquitous language, the name of its type in the code; the map key.").
arclint_property(entity, 2, definition, true, "What the entity is and what identity means for it.").
arclint_property(entity, 3, identity, false, "The value object that is the member's local identity, when the member has one worth naming.").
arclint_property(entity, 4, aliases, false, "Other names the team uses for the same term.").

arclint_block(13, value_object, "Value Object", tactical, "An object that describes or computes some characteristic of a thing and has no conceptual identity: it matters only as the combination of its attributes, two with the same attribute values are equal, and it is treated as immutable, with every operation a side-effect-free function.", value_objects, "A map keyed by name. An identity named by an aggregate or a member entity is a value object of the context whether or not it is recorded here; record it only when there is more to say than that it identifies its entity.").
arclint_citation(block(value_object), 1, "evans2015", 0, "12", "Value Objects", "", false).
arclint_citation(block(value_object), 2, "fowler-value-object", 0, "", "", "", false).
arclint_citation(block(value_object), 3, "fowler-evans-classification", 0, "", "", "", false).
arclint_citation(block(value_object), 4, "vernon2013", 6, "219", "", "", false).
arclint_property(value_object, 1, name, true, "The value object's name, the name of its type in the code; the map key.").
arclint_property(value_object, 2, definition, true, "What the value describes and what makes two of them equal.").
arclint_property(value_object, 3, aliases, false, "Other names the team uses for the same term.").
arclint_property(value_object, 4, invariants, false, "The conditions a value of this kind always satisfies, a map from key to statement; a value that would violate one is never constructed.").

arclint_block(14, invariant, "Invariant", tactical, "A consistency rule that must hold whenever the objects it constrains can be observed: an aggregate's invariants hold at the end of every operation on the aggregate, and a value object's invariants hold for every value that exists. The aggregate root, or the value object's constructor, is responsible for enforcing it, so that a state violating it is never reachable. In the code an invariant is stated as an assertion.", invariants, "A map from key to statement, or to the statement and verified_by when tests verify it, recorded under the aggregate or value object that owns it; the owner is the nesting, never a reference.").
arclint_citation(block(invariant), 1, "evans2015", 0, "16", "Aggregates", "", false).
arclint_citation(block(invariant), 2, "evans2015", 0, "22", "Assertions", "", false).
arclint_citation(block(invariant), 3, "vernon2013", 10, "353", "", "", false).
arclint_citation(block(invariant), 4, "vernon-iddd-sample-pages", 0, "353", "Rule: Model True Invariants in Consistency Boundaries", "", false).
arclint_property(invariant, 1, key, true, "The rule's name in kebab-case, unique within its owner and stable across edits: it is how a finding, a suppression, and a baseline refer to the rule. For an aggregate's invariant it also names the root method that enforces it: ensure followed by the key, spelled in the language's method case, so lines-frozen is enforced by EnsureLinesFrozen in Go, ensureLinesFrozen in TypeScript, and ensure_lines_frozen in Python and Rust.").
arclint_property(invariant, 2, statement, true, "The rule in the ubiquitous language, as a domain expert would state it.").
arclint_property(invariant, 3, verified_by, false, "The automated tests that verify the rule, each spelled as its file's path from the repository root, a colon, and the test's name, as in internal/order/order_test.go:TestLinesFrozen. The check reads that each test exists, not what it proves.").
arclint_citation(property(invariant, verified_by), 1, "evans2015", 0, "22", "Assertions", "", false).

arclint_block(15, assertion, "Assertion", tactical, "A stated post-condition of an operation or invariant of a class or aggregate, made explicit so that the effect of an operation can be known without tracing its implementation. Assertions define the contracts of services and entity modifiers and the invariants on aggregates; where they cannot be coded directly, they are written as automated unit tests.", assertions, "A map keyed by the assertion's name, recorded under the aggregate whose command it constrains or under the domain service whose operation it constrains; the assertions of a service are its contract.").
arclint_citation(block(assertion), 1, "evans2015", 0, "22", "Assertions", "", false).
arclint_citation(block(assertion), 2, "evans2003", 10, "255", "", "", false).
arclint_citation(block(assertion), 3, "vernon2013", 5, "208", "", "", false).
arclint_property(assertion, 1, key, true, "The assertion's name in kebab-case, unique within its owner; it names the check of this guarantee: the owner's method assert followed by the key, spelled in the language's method case (AssertHasLines, assertHasLines, assert_has_lines).").
arclint_property(assertion, 2, on, true, "The operation the guarantee belongs to: a command of the root, or an operation of the service.").
arclint_property(assertion, 3, statement, true, "The guarantee as the domain expert states it, in the ubiquitous language (Only an active tenant offers an invitation); it is recorded in the expert's words and never rewritten into a post-condition, because on already names the operation.").
arclint_property(assertion, 4, verified_by, false, "The automated tests that verify the guarantee, each spelled as its file's path from the repository root, a colon, and the test's name.").
arclint_citation(property(assertion, verified_by), 1, "evans2015", 0, "22", "Assertions", "", false).
arclint_citation(property(assertion, verified_by), 2, "evans2015", 0, "14", "Services", "", false).

arclint_block(16, specification, "Specification", tactical, "A predicate-like value object that tells whether a candidate object matches some criteria, separating the statement of what kind of objects can be selected from the object that does the selecting. It answers through one operation, isSatisfiedBy, and can be combined with other specifications.", specifications, "").
arclint_citation(block(specification), 1, "evans-fowler-1997", 0, "2", "", "", false).
arclint_citation(block(specification), 2, "evans2015", 0, "25", "Declarative Design", "", false).
arclint_property(specification, 1, name, true, "The specification's name, the name of its type in the code; the map key.").
arclint_property(specification, 2, definition, true, "The criteria it states, in the ubiquitous language.").

arclint_block(17, business_rule, "Business Rule", tactical, "A rule of the business as a domain expert states it, before the model has placed it. Once placed it is an invariant, when it must hold at all times for an aggregate or a value; an assertion, when it is a guarantee of one command of a root or one operation of a domain service; a specification, when experts pass the predicate around as a thing they name; or not a domain rule, when it is a programming guard or an application policy such as notifying or exporting. It is an intake word and is never recorded as its own section.", none, "Recorded as an invariant, an assertion, or a specification with one owner, or left unrecorded as an application policy or a guard.").
arclint_citation(block(business_rule), 1, "evans2015", 0, "22", "Assertions", "", false).
arclint_citation(block(business_rule), 2, "evans2015", 0, "25", "Declarative Design", "", false).
arclint_citation(block(business_rule), 3, "fowler-anemic-domain-model", 0, "", "", "", false).
arclint_citation(block(business_rule), 4, "stafford-business-logic", 0, "", "", "", false).
arclint_citation(block(business_rule), 5, "vernon2013", 10, "353", "", "", false).
arclint_citation(block(business_rule), 6, "vernon-iddd-sample-pages", 0, "353", "Rule: Model True Invariants in Consistency Boundaries", "", false).

arclint_block(18, aggregate, "Aggregate", tactical, "A cluster of entities and value objects with a boundary around it, treated as a single unit for the purpose of data changes. The one boundary is three things at once. It is a consistency boundary: properties and invariants are defined for the aggregate as a whole, the root enforces them, and inside the boundary consistency rules apply synchronously while across it updates are handled asynchronously. It is a transactional boundary: the aggregate is loaded, saved, and removed whole, one transaction changes one aggregate, and transactions do not cross the boundary. It is a reference boundary: one entity is the root, external objects hold references to the root only, a member's identity is local to the aggregate, and what one aggregate keeps of another is that aggregate's identity.", aggregates, "A map keyed by the aggregate's name, which is the root's name; the entry is the root. The aggregate's code is where its root is declared: the package in Go, its directory in Rust, the file in TypeScript and Python.").
arclint_citation(block(aggregate), 1, "evans2015", 0, "16", "Aggregates", "", false).
arclint_citation(block(aggregate), 2, "fowler-aggregate", 0, "", "", "", false).
arclint_citation(block(aggregate), 3, "evans2003", 6, "127", "", "", false).
arclint_citation(block(aggregate), 4, "vernon2013", 10, "347", "", "", false).
arclint_citation(block(aggregate), 5, "vernon-iddd-sample-pages", 0, "347", "Aggregates", "", false).
arclint_property(aggregate, 1, name, true, "The aggregate's name, which is the name of its root entity and of the root's type in the code; the map key.").
arclint_property(aggregate, 2, definition, true, "What the aggregate is and what changes together inside it.").
arclint_property(aggregate, 3, identity, true, "The value object that is the root's global identity, a term of the context.").
arclint_property(aggregate, 4, aliases, false, "Other names the team uses for the same term.").
arclint_property(aggregate, 5, entities, false, "The aggregate's member entities other than the root, a map keyed by name; each has a local identity.").
arclint_property(aggregate, 6, invariants, false, "The aggregate's invariants, a map from key to statement; each key names the rule, and ensure followed by the key names the root method that enforces it.").
arclint_property(aggregate, 7, assertions, false, "Post-conditions of the root's operations, a map keyed by the assertion's name.").
arclint_property(aggregate, 8, repository, false, "The name of the aggregate's repository type when the aggregate needs global access.").
arclint_property(aggregate, 9, factory, false, "The name of the factory that assembles the aggregate when construction is complex.").

arclint_block(19, aggregate_root, "Aggregate Root", tactical, "The one entity of an aggregate that external objects may hold references to, that carries the aggregate's globally unique identity, and that is responsible for enforcing the aggregate's invariants.", aggregates, "The root is the aggregate's entry itself; the aggregate's name is the root's name and the aggregate's identity is the root's.").
arclint_citation(block(aggregate_root), 1, "evans2015", 0, "16", "Aggregates", "", false).
arclint_citation(block(aggregate_root), 2, "fowler-aggregate", 0, "", "", "", false).
arclint_citation(block(aggregate_root), 3, "vernon2013", 10, "380", "", "", false).
arclint_citation(block(aggregate_root), 4, "vernon-iddd-sample-pages", 0, "380", "Create a Root Entity with Unique Identity", "", false).

arclint_block(20, command, "Command", tactical, "An operation of an aggregate root that changes the state of that one aggregate and returns no domain information, named for what it does in the ubiquitous language. It is never a setter, and it is never the request a use case receives.", none, "A command has no entry of its own; its name is the `on` of the assertions recorded under its aggregate.").
arclint_citation(block(command), 1, "evans2015", 0, "21", "Side-Effect-Free Functions", "", false).
arclint_citation(block(command), 2, "fowler-cqs", 0, "", "", "", false).

arclint_block(21, query, "Query", tactical, "An operation of an aggregate or a value object that returns a result and changes no observable state; Evans calls it a side-effect-free function. No operation is both a query and a command.", none, "A query is not recorded; a predicate experts name and pass around is recorded as a specification instead.").
arclint_citation(block(query), 1, "evans2015", 0, "21", "Side-Effect-Free Functions", "", false).
arclint_citation(block(query), 2, "fowler-cqs", 0, "", "", "", false).

arclint_block(22, domain_event, "Domain Event", tactical, "A full-fledged part of the domain model representing something that happened in the domain that domain experts care about, as distinct from a system event. It is ordinarily immutable, being a record of the past, and typically carries the time it occurred and the identities of the entities involved.", events, "A map keyed by the event's name.").
arclint_citation(block(domain_event), 1, "evans2015", 0, "13", "Domain Events", "", false).
arclint_citation(block(domain_event), 2, "fowler-domain-event", 0, "", "", "", false).
arclint_citation(block(domain_event), 3, "vernon2013", 8, "285", "", "", false).
arclint_property(domain_event, 1, name, true, "The event's name, the name of its type in the code, phrased as something that happened; the map key.").
arclint_property(domain_event, 2, definition, true, "What happened and who cares.").
arclint_property(domain_event, 3, raised_by, false, "The aggregate whose operation raises it.").

arclint_block(23, domain_service, "Domain Service", tactical, "A standalone operation in the domain for a significant process or transformation that is not a natural responsibility of an entity or value object, given a name that is part of the ubiquitous language and a contract stated as assertions. It makes a business decision that no one aggregate or value can make alone; it may read through repositories, but it never commits and never publishes.", services, "A map keyed by the service's name; its assertions are its contract, each on one operation of the service.").
arclint_citation(block(domain_service), 1, "evans2015", 0, "14", "Services", "", false).
arclint_citation(block(domain_service), 2, "fowler-evans-classification", 0, "", "", "", false).
arclint_citation(block(domain_service), 3, "vernon2013", 7, "267", "", "", false).
arclint_citation(block(domain_service), 4, "vernon-iddd-sample-pages", 0, "xxxix", "Guide to This Book", "", false).
arclint_convention(block(domain_service), 1, "it never commits and never publishes").
arclint_property(domain_service, 1, name, true, "The service's name, the name of its type in the code; the map key.").
arclint_property(domain_service, 2, definition, true, "The business decision it makes and across which aggregates.").
arclint_property(domain_service, 3, assertions, false, "The service's contract: a map keyed by the assertion's name, each with on (the operation of the service) and statement, checked by the service's method assert followed by the key in the language's method case.").

arclint_block(24, application_service, "Application Service", tactical, "An operation of the application layer that runs one use case flow: it translates the request into domain values, fetches aggregates through repositories, invokes their commands or one domain service, commits, and publishes what happened, holding application logic that is not business logic and never the domain rules themselves. Use case is the same thing seen from the request; the two words are not two kinds.", none, "Application services are the use cases of the application Zone in rules.arclint.yaml; the domain file does not record them, and a business rule found in one is a finding for the librarian, not an entry.").
arclint_citation(block(application_service), 1, "evans2015", 0, "10", "Layered Architecture", "", false).
arclint_citation(block(application_service), 2, "evans2015", 0, "17", "Repositories", "", false).
arclint_citation(block(application_service), 3, "fowler-anemic-domain-model", 0, "", "", "", false).
arclint_citation(block(application_service), 4, "vernon-iddd-ch1", 0, "", "How To Do DDD", "", false).
arclint_citation(block(application_service), 5, "stafford-service-layer", 0, "", "", "", false).

arclint_block(25, repository, "Repository", tactical, "For each type of aggregate that needs global access, a service that provides the illusion of an in-memory collection of all objects of that aggregate's root type, with methods to add and remove objects and to select them by criteria meaningful to domain experts, encapsulating the storage and query technology.", aggregates, "Recorded as the `repository` property of its aggregate; it has no entry of its own.").
arclint_citation(block(repository), 1, "evans2015", 0, "17", "Repositories", "", false).
arclint_citation(block(repository), 2, "vernon2013", 12, "402", "", "", false).

arclint_block(26, factory, "Factory", tactical, "A separate object that encapsulates the creation of an entire, internally consistent aggregate, or of a complex value object, when construction becomes complicated or would reveal too much internal structure; it creates the whole as a piece, enforcing its invariants, without requiring the client to reference the concrete classes being instantiated.", aggregates, "Recorded as the `factory` property of its aggregate; it has no entry of its own.").
arclint_citation(block(factory), 1, "evans2015", 0, "18", "Factories", "", false).
arclint_citation(block(factory), 2, "vernon2013", 11, "389", "", "", false).

arclint_block(27, module, "Module", tactical, "A named partition of the code that tells the story of the system and contains a cohesive set of concepts, its name part of the ubiquitous language and reflecting insight into the domain, chosen so that the concepts inside can be understood and reasoned about independently.", none, "A Module is a partition of the model, and arclint's partition of the code is the Zone. The domain file records nothing for it: an aggregate's code is the package or file its root is declared in, and a context's code is what its recorded terms are declared in.").
arclint_citation(block(module), 1, "evans2015", 0, "15", "Modules", "", false).
arclint_citation(block(module), 2, "vernon2013", 9, "337", "", "", false).

arclint_block(28, zone, "Zone", structural, "A named, physical partition of the codebase resolved via file paths or directory boundaries. It acts as a jurisdictional area where a specific set of architectural rules, technology constraints, and dependency rules are strictly enforced.", none, "Zones are declared in rules.arclint.yaml with the paths they own; the domain file never names one. A Zone spelled with a bounded context's name says the Zone is that context: its terms are looked for there alone and every file of the Zone is the context's code, which is needed when the repository declares a recorded term more than once or when files that declare no recorded term are still the context's.").

arclint_block(29, question, "Open Question", structural, "Something about a bounded context's model that the team has not settled, recorded in the domain file in place of a guess so that the gap is visible and can be answered. A question is never a rule; arclint enforces nothing from it and reports it only when asked what is open.", questions, "A map from key to the question's text, under the context it is about; the loader rejects an empty key, a key that is not kebab-case, or empty text.").
arclint_property(question, 1, key, true, "The question's name in kebab-case, unique within its context; the map key.").
arclint_property(question, 2, text, true, "The question, as the team would ask a domain expert.").

arclint_concept_target(K, aggregate_property, K) :- concept(K, _, _, _, _), arclint_property(aggregate, _, K, _, _).
arclint_concept_target(K, direct, K) :- concept(K, _, _, _, _), arclint_block(_, K, _, _, _, Sec, _), Sec != top, Sec != none, Sec != relations, not arclint_concept_target(K, aggregate_property, _).
arclint_concept_target(K, relation_kind, K) :- concept(K, _, _, _, _), arclint_kind(context_relation, _, K, _).
arclint_concept_target(K, not_recorded, none) :- concept(K, _, _, _, _), not arclint_concept_target(K, direct, _), not arclint_concept_target(K, aggregate_property, _), not arclint_concept_target(K, relation_kind, _).
