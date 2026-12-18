# ArcLint Canonical Domain Protocol Reference

Generated from ArcLint's canonical Clingo meta-model. Use `domain_discover` for live project terms and scoped predicates; load this file when checking word limits, recording fields, declined rules, or bibliography standing.

## Contents

- [Word Limits](#word-limits)
- [Recording Shape](#recording-shape)
- [Context Relation Kinds](#context-relation-kinds)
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
