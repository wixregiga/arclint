# ArcLint Canonical Domain Protocol Reference

Generated from ArcLint's canonical Clingo meta-model. Use `domain_discover` for live project terms and scoped predicates; load this file when checking word limits, recording fields, distillation rules, declined rules, or bibliography standing.

## Contents

- [Word Limits](#word-limits)
- [Recording Shape](#recording-shape)
- [Context Relation Kinds](#context-relation-kinds)
- [Distillation Rules](#distillation-rules)
- [Declined Rules](#declined-rules)
- [Source Tiers and Bibliography](#source-tiers-and-bibliography)

## Word Limits

| Field | Max Words |
|---|---|
| Entry definition (aggregate, entity, value object, event, service, specification, use case) | 40 |
| Bounded context definition | 60 |
| Invariant or assertion statement | 40 |
| Project description | 100 |

## Recording Shape

```yaml
project: name and optional description
contexts: named bounded contexts, each with a definition
  aggregates: definition, identity, aliases?, repository?, factory?
    entities: definition, identity?, aliases?
    invariants: keyed statements enforced by the root, verified_by tests?
    assertions: keyed guarantees with on naming the operation, statement, verified_by tests?
  value_objects: definition, aliases?, keyed invariants with verified_by tests?
  events: definition, raised_by aggregate?
  services: definition, keyed assertions with on, statement, verified_by tests?
  specifications: definition
  usecases: definition, started_by?, decided_by?, changes?, reads?
  questions: keyed unresolved decisions
relations: from context, to context, kind, description?
```

## Context Relation Kinds

| Kind | Meaning |
|---|---|
| `partnership` | Teams whose deliveries succeed or fail together. |
| `shared_kernel` | A deliberately shared part of two teams' models and associated code. |
| `customer_supplier` | A downstream customer whose priorities affect upstream planning. |
| `conformist` | A downstream team that adopts the upstream model. |
| `anticorruption_layer` | A translation layer that protects a context's own domain model (inbound, outbound, or bidirectional). |
| `open_host_service` | A provider offers an open service protocol to integrating clients. |
| `published_language` | A documented shared language for exchanging domain information. |
| `separate_ways` | Contexts intentionally left unconnected. |

## Distillation Rules

| ID | Rule | Example |
|---|---|---|
| `identity-test` | Concept keeps its business identity while attributes change -> entity. | order keeps its number when status changes |
| `identity-regardless-of-history` | Define a means of distinguishing each object regardless of its form or history. The model decides what sameness is. An identifier may come from outside the system, or it may be a symbol created for the system. A part that can change while the object stays the same is not part of its identity. | an order keeps its id when its status changes; a username is the identity only when no operation changes it |
| `value-test` | Two instances with identical values are interchangeable -> value_object. | any two USD 10 amounts are the same money |
| `invariant-ownership` | First establish a domain consistency rule and its capable owner; must-always/must-never wording alone does not establish one. Contributor workflow, host guarantees, delivery validation and programming guards are not automatically invariants or assertions. A justified rule holding at all observable times -> the owner's invariants, keyed; a justified guarantee of a named domain operation -> the owner's assertions, keyed, with on: the aggregate's for its command, the domain service's for its operation. A value object's key names value integrity checked at construction; an aggregate's key names the root method that enforces the cluster rule. | total = sum of lines -> Order.invariants.total-is-sum-of-lines; every tier priced before Publish -> Order.assertions.tiers-priced on Publish |
| `specification-as-thing` | Experts pass the predicate around as a thing -> specifications, a type with SatisfiedBy; never a flag on a value object and never an invariant. | preferred customer is handed to pricing as a spec, not inlined as a must-always |
| `language-not-guards` | Record only what you would say to an expert who never saw the language; programming-only guards are not domain contracts. | nil receiver check is not an invariant; a Price is never negative is |
| `transaction-boundary` | Smallest cluster consistent in one transaction -> one aggregate; everything else by ID, eventually. | reject: customer and all orders save together |
| `thing-first` | A behavior goes to the entity or value that naturally owns it before any service is considered; a service that could be a method on one root is a wrong home. | Tenant.Deactivate, not TenantService.Deactivate(tenant) |
| `command-vs-query` | Changes the state of one aggregate and returns no domain information -> a command of that root; changes nothing and answers a question -> a query of the root or value; never both in one operation. Neither is recorded. | Tenant.Deactivate is a command; Tenant.IsRegistrationAvailableThrough is a query |
| `domain-service-when-no-owner` | Does it make a business decision that no one aggregate can make alone? Yes -> domain_service, recorded under services with its contract; it may read through repositories, never commits, never publishes. ArcLint's own convention, which no cited source states: "never commits, never publishes". | TenantProvisioningService over Tenant, User, and Role; Encrypter for knowledge no aggregate holds |
| `application-service-holds-no-rule` | If I delete every step here, is any business decision lost? No -> usecase: loading, invoking, committing, publishing, notifying, translating; recorded under its context's usecases with no rule. Yes -> the decision is placed under its owner and reported as a finding. | the ProvisionTenant use case runs the service in one unit of work and publishes; it holds no rule |
| `usecase-test` | Someone or something outside the context starts it, and their goal is met when it ends -> a use case under its context, named for the action; a step toward that goal -> a command of a root or an operation of a domain service. | UninstallItems is a use case; InstallTargets.Decide is a step of InstallItems |
| `contract-of-a-service` | A guarantee of one operation of a domain service -> the service's assertions, keyed, with on naming the operation; the set is the service's contract. | TenantProvisioningService.assertions.tenant-name-unique on ProvisionTenant |
| `verified-by-tests` | An invariant or assertion the code cannot state in a body (an effect the model cannot see) -> its verified_by, each test as path:name from the repository root; arclint checks the test exists, never that it proves the statement. | Discounter.assertions.never-exceeds-total on Discount, verified_by internal/pricing/discounter_test.go:TestDiscountNeverExceedsTotal |
| `precondition-as-assertion` | A rule that holds only when one named command runs, not at every instant -> the owner's assertions with on that command; the statement stays as the expert said it and is never rewritten into a post-condition. | Tenant.assertions.invites-only-while-active on OfferRegistrationInvitation, not a Tenant invariant, because a deactivated tenant is legal |
| `not-a-domain-rule` | A promise about delivery (notify, export, retry, transaction control) or a programming guard -> no entry; the application service or the code does it. | notify billing on TenantProvisioned is a subscriber, not an assertion |
| `intention-revealing-name` | Name a service and its operations for effect and purpose in the ubiquitous language, never for the means; a name ending in Manager, Helper, Handler, or Processor is a finding to rename, not a kind. An application service's input is named for the request, never with the word command. ArcLint's own convention, which no cited source states: "never with the word command". | TenantProvisioningService.ProvisionTenant, not TenantManager.Handle; ProvisionTenantRequest, not ProvisionTenantCommand |
| `event-detection` | State change experts say in past tense -> domain_event; technical changes are not events. | OrderConfirmed yes, RowUpdated no |
| `context-split` | Same word, materially different meaning per team -> separate bounded_contexts + relation. | Product: price in Catalog, weight in Shipping |
| `language-fidelity` | Record terms exactly as experts say them; reject developer jargon. | policy renewal, not ContractUpdateManager |
| `synonym-collapse` | One meaning, one canonical term per context; synonyms become aliases. | client/customer/account -> customer |
| `repository-gate` | Repositories only for aggregate roots; inner entity wanting one = wrong boundary. | reject OrderLineRepository; reject "we must list comps, so Comp is a root" |
| `minimal-evidence` | Classify on the fewest deciding facts; two plausible kinds -> ask, never guess. | 'we track shipments' alone decides nothing -> ask |

## Declined Rules

Before proposing a rule about the model or checks, verify it is not listed below. New tier 1 or 2 literature or a new owner decision reopens an entry; a request alone does not.

| ID | Declined Statement | Reason | Basis |
|---|---|---|---|
| `factory/required-for-every-aggregate` | Every recorded aggregate names a factory. | Evans calls for a factory only "When creation of an entire, internally consistent aggregate, or a large value object, becomes complicated or reveals too much of the internal structure". An aggregate whose root constructs it plainly needs none. A factory an aggregate does record is still checked by factory/declared. | evans2015 (tier 1, text) p. 18 Factories |
| `repository/required-for-every-aggregate` | Every recorded aggregate names a repository. | Evans says "Provide repositories only for aggregate roots that actually need direct access". An aggregate that nothing looks up directly needs none. A repository an aggregate does record is still checked by repository/for-aggregate-roots-only and repository/declared. | evans2015 (tier 1, text) p. 17 Repositories |
| `value_object/records-an-invariant` | Every recorded value object records at least one invariant. | No source requires a value object to carry a rule. The pattern asks a value object to express the meaning of its attributes, to be immutable, and to offer side-effect-free functions; it asks for no rule. Assertions allow "invariants of classes" without requiring one. A value object may record invariants, and value_object/constructed-through-one-door checks the ones it records. | evans2015 (tier 1, text) p. 12 Value Objects; evans2015 (tier 1, text) p. 22 Assertions |
| `assertion/owned-by-an-application-operation` | An assertion is recorded on an operation of an application service. | An assertion is a business guarantee, and the application layer holds none: it "does not contain business rules or knowledge, but only coordinates tasks and delegates work to collaborations of domain objects" (Evans, quoted by Fowler), and its logic is what Stafford calls "workflow logic". Evans isolates the domain model from "the user interface, application, and infrastructure code". An assertion belongs to an aggregate or a domain service, and the domain file records no application service. | evans2015 (tier 1, text) p. 10 Layered Architecture; fowler-anemic-domain-model (tier 2, text); stafford-business-logic (tier 2, text) |
| `assertion/checked-before-any-change` | An operation calls the method that checks its assertion before any call that changes state. | The check would need to know which calls change things, and no fact arclint observes says so in every language. | Owner decision: https://github.com/wixregiga/arclint/issues/128 |
| `domain_service/no-effect-parameters` | A domain operation takes no function parameter that carries out an effect. | Evans asks the domain to decide without side effects (DDD Reference 2015, p. 21) but does not name function-typed parameters; a built-in rule would rest on functional-style guidance, which belongs in a Pattern. The design review flags the callback shape instead. | Owner decision: https://github.com/wixregiga/arclint/issues/169 |
| `ubiquitous_language/normative-wording-is-a-rule` | A definition worded with must, always, or never is reported as a rule recorded in the wrong place. | Must-always or must-never wording alone does not establish a rule; the librarian places a rule only after establishing domain consistency and an owner, as its invariant-ownership distillation rule says. A limit on the length of definitions and statements keeps rules out of long definitions instead. | Owner decision: https://github.com/wixregiga/arclint/issues/125 |
| `business_rule/waived-when-missing` | A recorded term that lacks a rule it is asked to record, such as an aggregate with no invariant, carries a waiver that silences the finding. | A missing rule is reported, never waived. A finding at warning severity does not fail a check, and the owner monitors it instead. An Override still changes the severity of a built-in rule or disables it with a reason, as for every built-in rule. | Owner decision: https://github.com/wixregiga/arclint/issues/129 |
| `bounded_context/checks-derived-from-ownership` | Checks are derived from recorded ownership, a bounded context owning terms, their spellings, and policy values, and a Zone owning conventions and shared mechanisms. | The owner closed the design as not planned: term ownership as shown was forced and barely solved the case it was meant for, and the derived ownership checks did not look good overall. It reopens only with a different design. | Owner decision: https://github.com/wixregiga/arclint/issues/137 |

## Source Tiers and Bibliography

| Tier | Rule |
|---|---|
| 1 (Tier 1) | the canonical works: Evans 2015, Vernon 2013 and his papers, Evans and Fowler 1997, Jacobson 2023 |
| 2 (Tier 2) | published books and Fowler's bliki |
| 3 (Tier 3) | practitioner blogs, which may only illustrate |

| Key | Work | Tier | Standing |
|---|---|---|---|
| `evans-fowler-1997` | Eric Evans, Martin Fowler, Specifications (1997) | 1 | text |
| `evans2015` | Eric Evans, Domain-Driven Design Reference: Definitions and Pattern Summaries (2015) | 1 | text |
| `fowler-aggregate` | Martin Fowler, DDD_Aggregate | 2 | text |
| `fowler-anemic-domain-model` | Martin Fowler, AnemicDomainModel | 2 | text |
| `fowler-bounded-context` | Martin Fowler, BoundedContext | 2 | text |
| `fowler-cqs` | Martin Fowler, CommandQuerySeparation | 2 | text |
| `fowler-domain-event` | Martin Fowler, Domain Event | 2 | text |
| `fowler-evans-classification` | Martin Fowler, EvansClassification | 2 | text |
| `fowler-ubiquitous-language` | Martin Fowler, UbiquitousLanguage | 2 | text |
| `jacobson` | Ivar Jacobson, Ian Spence, Kurt Bittner, Use-Case 2.0 • The Definitive Guide | 1 | text |
| `stafford-business-logic` | Randy Stafford, Service Layer, Kinds of Business Logic (Patterns of Enterprise Application Architecture excerpt) (2002) | 2 | text |
| `vernon-effective-aggregate-design-1` | Vaughn Vernon, Effective Aggregate Design Part I: Modeling a Single Aggregate (2011) | 1 | text |
| `vernon-iddd-ch1` | Vaughn Vernon, Getting Started with Domain-Driven Design (Implementing Domain-Driven Design, chapter 1 excerpt) (2013) | 1 | text |
| `vernon-iddd-sample-pages` | Vaughn Vernon, Implementing Domain-Driven Design, publisher sample pages (front matter, chapter 10 pp. 347-388, index pp. 589-612) (2013) | 1 | text |
| `vernon-part2` | Vaughn Vernon, Effective Aggregate Design Part II (2011) | 1 | text |
| `vernon2013` | Vaughn Vernon, Implementing Domain-Driven Design (2013) | 1 | carried |
