arclint_invariant(ubiquitous_language, 1, "ubiquitous_language/terms-carry-definitions", "Every recorded term carries a non-empty definition; an identity an aggregate or entity names is the one term recorded without an entry of its own.", "loader", "error").
arclint_invariant_lang("ubiquitous_language/terms-carry-definitions", 1, "all").
arclint_citation(invariant("ubiquitous_language/terms-carry-definitions"), 1, "evans2015", 0, "4", "Ubiquitous Language", "", false).
arclint_invariant(ubiquitous_language, 2, "ubiquitous_language/one-meaning-per-name", "A name is recorded once within a bounded context, whatever the section; the same name recorded as an aggregate and again as a value object, or as an identity and again as an event, is rejected, because one context has one model. A name recorded twice in one section is rejected by the parser before the loader sees it.", "loader", "error").
arclint_invariant_lang("ubiquitous_language/one-meaning-per-name", 1, "all").
arclint_citation(invariant("ubiquitous_language/one-meaning-per-name"), 1, "evans2015", 0, "2", "Bounded Context", "", false).
arclint_citation(invariant("ubiquitous_language/one-meaning-per-name"), 2, "evans2015", 0, "vi", "Definitions", "", false).
arclint_invariant(ubiquitous_language, 3, "ubiquitous_language/terms-declared-in-code", "Every recorded member entity, value object, and identity names one type declaration in the context's code, spelled with the recorded name in the language's type case (in Go, a name the package's own name completes, so rule.ID spells RuleID); a name no declaration spells, or one that two declarations spell with nothing to choose between them, is a finding. Aggregates, events, services, specifications, repositories, and factories state the same for themselves.", "domain", "error").
arclint_invariant_fact("ubiquitous_language/terms-declared-in-code", 1, "file_tree").
arclint_invariant_fact("ubiquitous_language/terms-declared-in-code", 2, "declarations").
arclint_invariant_lang("ubiquitous_language/terms-declared-in-code", 1, "all").
arclint_citation(invariant("ubiquitous_language/terms-declared-in-code"), 1, "evans2015", 0, "4", "Ubiquitous Language", "", false).
arclint_citation(invariant("ubiquitous_language/terms-declared-in-code"), 2, "evans2015", 0, "20", "Intention-Revealing Interfaces", "", false).

arclint_invariant(bounded_context, 1, "bounded_context/named-once", "A bounded context has a non-empty name, and no two contexts share one.", "loader", "error").
arclint_invariant_lang("bounded_context/named-once", 1, "all").
arclint_citation(invariant("bounded_context/named-once"), 1, "evans2015", 0, "29", "Context Map", "", false).
arclint_invariant(bounded_context, 2, "bounded_context/code-held-by-one-context", "A file of a bounded context's code belongs to no other context; two contexts hold the same code only under a recorded shared_kernel relation between them, because a boundary two models straddle is not a boundary.", "domain", "error").
arclint_invariant_fact("bounded_context/code-held-by-one-context", 1, "file_tree").
arclint_invariant_fact("bounded_context/code-held-by-one-context", 2, "declarations").
arclint_invariant_lang("bounded_context/code-held-by-one-context", 1, "all").
arclint_citation(invariant("bounded_context/code-held-by-one-context"), 1, "evans2015", 0, "2", "Bounded Context", "", false).
arclint_citation(invariant("bounded_context/code-held-by-one-context"), 2, "evans2015", 0, "31", "Shared Kernel", "", false).
arclint_invariant(bounded_context, 3, "bounded_context/isolated", "Code of one bounded context imports code of another only along a recorded relation between the two; an import between contexts the context map does not relate is a finding.", "domain", "error").
arclint_invariant_fact("bounded_context/isolated", 1, "file_tree").
arclint_invariant_fact("bounded_context/isolated", 2, "declarations").
arclint_invariant_fact("bounded_context/isolated", 3, "imports").
arclint_invariant_lang("bounded_context/isolated", 1, "all").
arclint_citation(invariant("bounded_context/isolated"), 1, "evans2015", 0, "2", "Bounded Context", "", false).
arclint_citation(invariant("bounded_context/isolated"), 2, "evans2015", 0, "28", "upstream-downstream", "", false).

arclint_invariant(context_map, 1, "context_map/relations-name-recorded-contexts", "A relation names two recorded bounded contexts, upstream first, and the same relation is not recorded twice.", "loader", "error").
arclint_invariant_lang("context_map/relations-name-recorded-contexts", 1, "all").
arclint_citation(invariant("context_map/relations-name-recorded-contexts"), 1, "evans2015", 0, "29", "Context Map", "", false).
arclint_invariant(context_map, 2, "context_map/one-relation-per-pair", "A relation joins two distinct contexts, and one pair of contexts carries at most one relation; a context related to itself, or a pair recorded under two kinds, is rejected.", "loader", "error").
arclint_invariant_lang("context_map/one-relation-per-pair", 1, "all").
arclint_citation(invariant("context_map/one-relation-per-pair"), 1, "evans2015", 0, "29", "Context Map", "", false).
arclint_citation(invariant("context_map/one-relation-per-pair"), 2, "evans2015", 0, "28", "upstream-downstream", "", false).

arclint_invariant(context_relation, 1, "context_relation/published-kind", "A relation's kind is one of the published kinds; any other spelling is rejected.", "loader", "error").
arclint_invariant_lang("context_relation/published-kind", 1, "all").
arclint_citation(invariant("context_relation/published-kind"), 1, "evans2015", 0, "29", "Context Map", "", false).
arclint_invariant(context_relation, 2, "context_relation/imports-follow-influence", "Under a one-way kind (customer_supplier, conformist, anticorruption_layer, open_host_service, published_language) only the downstream context's code imports the upstream's; under partnership or shared_kernel both may import each other; under separate_ways neither imports the other.", "domain", "error").
arclint_invariant_fact("context_relation/imports-follow-influence", 1, "file_tree").
arclint_invariant_fact("context_relation/imports-follow-influence", 2, "declarations").
arclint_invariant_fact("context_relation/imports-follow-influence", 3, "imports").
arclint_invariant_lang("context_relation/imports-follow-influence", 1, "all").
arclint_citation(invariant("context_relation/imports-follow-influence"), 1, "evans2015", 0, "28", "upstream-downstream", "", false).
arclint_citation(invariant("context_relation/imports-follow-influence"), 2, "evans2015", 0, "37", "Separate Ways", "", false).

arclint_invariant(domain_isolation, 1, "domain_isolation/model-imports-nothing-outside-itself", "Code of a bounded context imports no code of a declared Zone that no context holds; whatever the architecture, dependencies run toward the model and never out of it. Without a declared Zone there is no outside to judge, and the invariant does not apply.", "domain", "error").
arclint_invariant_fact("domain_isolation/model-imports-nothing-outside-itself", 1, "file_tree").
arclint_invariant_fact("domain_isolation/model-imports-nothing-outside-itself", 2, "declarations").
arclint_invariant_fact("domain_isolation/model-imports-nothing-outside-itself", 3, "imports").
arclint_invariant_lang("domain_isolation/model-imports-nothing-outside-itself", 1, "all").
arclint_citation(invariant("domain_isolation/model-imports-nothing-outside-itself"), 1, "evans2015", 0, "10", "Layered Architecture", "", false).
arclint_invariant(domain_isolation, 2, "domain_isolation/model-imports-no-usecase", "The model of a bounded context imports no unit that declares a use case, a unit being the package or file that declares it.", "domain", "error").
arclint_invariant_fact("domain_isolation/model-imports-no-usecase", 1, "file_tree").
arclint_invariant_fact("domain_isolation/model-imports-no-usecase", 2, "declarations").
arclint_invariant_fact("domain_isolation/model-imports-no-usecase", 3, "imports").
arclint_invariant_lang("domain_isolation/model-imports-no-usecase", 1, "all").
arclint_citation(invariant("domain_isolation/model-imports-no-usecase"), 1, "evans2015", 0, "10", "Layered Architecture", "", false).

arclint_invariant(entity, 1, "entity/identity", "An entity declares a field whose type is its recorded identity, distinguishing it from every other object of its kind regardless of attributes.", "domain", "error").
arclint_invariant_fact("entity/identity", 1, "file_tree").
arclint_invariant_fact("entity/identity", 2, "declarations").
arclint_invariant_fact("entity/identity", 3, "field_types").
arclint_invariant_lang("entity/identity", 1, "all").
arclint_citation(invariant("entity/identity"), 1, "evans2015", 0, "11", "Entities", "", false).
arclint_citation(invariant("entity/identity"), 2, "vernon2013", 5, "173", "", "", false).

arclint_invariant(value_object, 1, "value_object/constructed-through-one-door", "A value object with a recorded invariant declares a constructor: a function of its module that returns it, or a constructor or __init__ of its class, or a factory method on it named create, from, of, parse, new, or build (optionally prefixed with try or try_); the invariant is enforced there, so a value that violates it never exists.", "domain", "error").
arclint_invariant_fact("value_object/constructed-through-one-door", 1, "file_tree").
arclint_invariant_fact("value_object/constructed-through-one-door", 2, "declarations").
arclint_invariant_lang("value_object/constructed-through-one-door", 1, "all").
arclint_citation(invariant("value_object/constructed-through-one-door"), 1, "evans2015", 0, "12", "Value Objects", "", false).
arclint_citation(invariant("value_object/constructed-through-one-door"), 2, "evans2015", 0, "18", "Factories", "", false).
arclint_citation(invariant("value_object/constructed-through-one-door"), 3, "vernon2013", 6, "221", "", "", false).
arclint_invariant(value_object, 2, "value_object/no-setters", "A value object declares no method whose name begins with set; nothing changes a value after construction.", "domain", "error").
arclint_invariant_fact("value_object/no-setters", 1, "file_tree").
arclint_invariant_fact("value_object/no-setters", 2, "declarations").
arclint_invariant_lang("value_object/no-setters", 1, "all").
arclint_citation(invariant("value_object/no-setters"), 1, "evans2015", 0, "12", "Value Objects", "", false).
arclint_citation(invariant("value_object/no-setters"), 2, "fowler-evans-classification", 0, "", "", "", false).
arclint_citation(invariant("value_object/no-setters"), 3, "vernon2013", 6, "221", "", "", false).

arclint_invariant(invariant, 1, "invariant/owned-by-aggregate-or-value-object", "An invariant is owned by exactly one recorded aggregate or value object; an invariant written under a member entity, an event, or under nothing, is rejected.", "loader", "error").
arclint_invariant_lang("invariant/owned-by-aggregate-or-value-object", 1, "all").
arclint_citation(invariant("invariant/owned-by-aggregate-or-value-object"), 1, "evans2015", 0, "16", "Aggregates", "", false).
arclint_citation(invariant("invariant/owned-by-aggregate-or-value-object"), 2, "evans2015", 0, "22", "Assertions", "", false).
arclint_invariant(invariant, 2, "invariant/keyed-within-owner", "Every invariant carries a kebab-case key, unique within its owner and distinct from the owner's assertion keys; the parser rejects a key recorded twice under one owner, and the loader rejects an empty key or an empty statement.", "loader", "error").
arclint_invariant_lang("invariant/keyed-within-owner", 1, "all").
arclint_citation(invariant("invariant/keyed-within-owner"), 1, "evans2015", 0, "22", "Assertions", "", false).
arclint_citation(invariant("invariant/keyed-within-owner"), 2, "vernon2013", 10, "353", "", "", false).
arclint_invariant(invariant, 3, "invariant/key-names-the-rule", "An invariant's key names the rule it protects, in the ubiquitous language; a key that names only the act of checking (validate, check, verify, is-valid, check-rules, ensure, assert, guard) is rejected, because a name that describes the means says nothing about the effect.", "loader", "error").
arclint_invariant_lang("invariant/key-names-the-rule", 1, "all").
arclint_citation(invariant("invariant/key-names-the-rule"), 1, "evans2015", 0, "20", "Intention-Revealing Interfaces", "", false).
arclint_citation(invariant("invariant/key-names-the-rule"), 2, "evans2015", 0, "4", "Ubiquitous Language", "", false).
arclint_invariant(invariant, 4, "invariant/enforced-at-every-mutation", "Every constructor and every command of the root calls the ensure method of the aggregate's invariant, directly or through the root's own pure ensure-invariants dispatcher (ensureInvariants, EnsureInvariants, #ensureInvariants, ensure_invariants, or _ensure_invariants), so the invariant is evaluated at the completion of every state-mutating operation and a violation fails the operation; a root with no constructor has no door at which to enforce it.", "domain", "error").
arclint_invariant_fact("invariant/enforced-at-every-mutation", 1, "file_tree").
arclint_invariant_fact("invariant/enforced-at-every-mutation", 2, "declarations").
arclint_invariant_fact("invariant/enforced-at-every-mutation", 3, "calls").
arclint_invariant_fact("invariant/enforced-at-every-mutation", 4, "resolved_calls").
arclint_invariant_lang("invariant/enforced-at-every-mutation", 1, "all").
arclint_invariant_limitation("invariant/enforced-at-every-mutation", 1, "a command is an exported method of the root whose result carries an error; a TypeScript or Python command that throws, or a Rust &mut self method returning (), is not seen").
arclint_invariant_limitation("invariant/enforced-at-every-mutation", 2, "a direct call the language's resolution does not follow counts when its callee is spelled as the ensure method; a call through ensure-invariants requires resolved calls on both hops").
arclint_invariant_limitation("invariant/enforced-at-every-mutation", 3, "check bodies, non-call statements inside ensure-invariants, error propagation, and execution paths are not evaluated").
arclint_citation(invariant("invariant/enforced-at-every-mutation"), 1, "evans2015", 0, "16", "Aggregates", "", false).
arclint_citation(invariant("invariant/enforced-at-every-mutation"), 2, "vernon2013", 10, "354", "", "", false).
arclint_convention(invariant("invariant/enforced-at-every-mutation"), 1, "calls the ensure method of the aggregate's invariant, directly or through the root's own pure ensure-invariants dispatcher (ensureInvariants, EnsureInvariants, #ensureInvariants, ensure_invariants, or _ensure_invariants)").
arclint_invariant(invariant, 5, "invariant/verified-by-names-tests", "Every entry of an invariant's verified_by names one test: its file's path from the repository root, a colon, and its name. An entry missing either part, a path absolute or outside the repository, or a repeated entry is rejected.", "loader", "error").
arclint_invariant_lang("invariant/verified-by-names-tests", 1, "all").
arclint_citation(invariant("invariant/verified-by-names-tests"), 1, "evans2015", 0, "22", "Assertions", "", false).
arclint_invariant(invariant, 6, "invariant/verifying-tests-declared", "Every test an invariant's verified_by names is declared in its file: in Go, a test go test runs; in Python, a def test function or Class.test_name method; in Rust, a #[test] function top-level or inside a #[cfg(test)] module; in TypeScript, the name written in the file. Existence is checked, not proof.", "domain", "error").
arclint_invariant_fact("invariant/verifying-tests-declared", 1, "file_tree").
arclint_invariant_fact("invariant/verifying-tests-declared", 2, "imports").
arclint_invariant_fact("invariant/verifying-tests-declared", 3, "declarations").
arclint_invariant_lang("invariant/verifying-tests-declared", 1, "all").
arclint_invariant_limitation("invariant/verifying-tests-declared", 1, "a TypeScript test name is matched as text anywhere in its file, so a comment or a string that repeats the name is taken for the test").
arclint_invariant_limitation("invariant/verifying-tests-declared", 2, "a test file scan.exclude leaves out is read for this check alone, because verified_by names it; no other rule, Zone, or context sees it, and a file Exclusion of this rule still keeps it unread").
arclint_citation(invariant("invariant/verifying-tests-declared"), 1, "evans2015", 0, "22", "Assertions", "", false).

arclint_invariant(assertion, 1, "assertion/names-owner-operation-and-check", "An assertion carries a statement, names the operation it constrains, and carries a key naming the method that checks it.", "loader", "error").
arclint_invariant_lang("assertion/names-owner-operation-and-check", 1, "all").
arclint_citation(invariant("assertion/names-owner-operation-and-check"), 1, "evans2015", 0, "22", "Assertions", "", false).
arclint_invariant(assertion, 2, "assertion/owned-by-an-aggregate-or-service", "An assertion is recorded under one aggregate or one domain service; an assertion under a value object, a member entity, or nothing is rejected.", "loader", "error").
arclint_invariant_lang("assertion/owned-by-an-aggregate-or-service", 1, "all").
arclint_citation(invariant("assertion/owned-by-an-aggregate-or-service"), 1, "evans2015", 0, "22", "Assertions", "", false).
arclint_invariant(assertion, 3, "assertion/checked-by-its-operation", "The owner of an assertion, the aggregate's root or the domain service, declares both the operation the assertion names and the checking method (assert followed by the key in the language's method case), and the operation calls the checking method.", "domain", "error").
arclint_invariant_fact("assertion/checked-by-its-operation", 1, "file_tree").
arclint_invariant_fact("assertion/checked-by-its-operation", 2, "declarations").
arclint_invariant_fact("assertion/checked-by-its-operation", 3, "calls").
arclint_invariant_fact("assertion/checked-by-its-operation", 4, "resolved_calls").
arclint_invariant_fact("assertion/checked-by-its-operation", 5, "field_types").
arclint_invariant_lang("assertion/checked-by-its-operation", 1, "all").
arclint_invariant_limitation("assertion/checked-by-its-operation", 1, "a call the language's resolution does not follow counts when its callee is spelled as the checking method").
arclint_invariant_limitation("assertion/checked-by-its-operation", 2, "check bodies, error propagation, and execution paths are not evaluated").
arclint_citation(invariant("assertion/checked-by-its-operation"), 1, "evans2015", 0, "14", "Services", "", false).
arclint_citation(invariant("assertion/checked-by-its-operation"), 2, "evans2015", 0, "22", "Assertions", "", false).
arclint_convention(invariant("assertion/checked-by-its-operation"), 1, "the checking method (assert followed by the key in the language's method case)").
arclint_invariant(assertion, 4, "assertion/verified-by-names-tests", "Every entry of an assertion's verified_by names one test: its file's path from the repository root, a colon, and its name. An entry missing either part, a path absolute or outside the repository, or a repeated entry is rejected.", "loader", "error").
arclint_invariant_lang("assertion/verified-by-names-tests", 1, "all").
arclint_citation(invariant("assertion/verified-by-names-tests"), 1, "evans2015", 0, "22", "Assertions", "", false).
arclint_invariant(assertion, 5, "assertion/verifying-tests-declared", "Every test an assertion's verified_by names is declared in its file: in Go, a test go test runs; in Python, a def test function or Class.test_name method; in Rust, a #[test] function top-level or inside a #[cfg(test)] module; in TypeScript, the name written in the file. Existence is checked, not proof.", "domain", "error").
arclint_invariant_fact("assertion/verifying-tests-declared", 1, "file_tree").
arclint_invariant_fact("assertion/verifying-tests-declared", 2, "imports").
arclint_invariant_fact("assertion/verifying-tests-declared", 3, "declarations").
arclint_invariant_lang("assertion/verifying-tests-declared", 1, "all").
arclint_invariant_limitation("assertion/verifying-tests-declared", 1, "a TypeScript test name is matched as text anywhere in its file, so a comment or a string that repeats the name is taken for the test").
arclint_invariant_limitation("assertion/verifying-tests-declared", 2, "a test file scan.exclude leaves out is read for this check alone, because verified_by names it; no other rule, Zone, or context sees it, and a file Exclusion of this rule still keeps it unread").
arclint_citation(invariant("assertion/verifying-tests-declared"), 1, "evans2015", 0, "22", "Assertions", "", false).

arclint_invariant(specification, 1, "specification/satisfaction-method", "A specification is a declared type carrying a satisfaction method (SatisfiedBy, satisfiedBy, satisfied_by, or is_satisfied_by).", "domain", "error").
arclint_invariant_fact("specification/satisfaction-method", 1, "file_tree").
arclint_invariant_fact("specification/satisfaction-method", 2, "declarations").
arclint_invariant_lang("specification/satisfaction-method", 1, "all").
arclint_citation(invariant("specification/satisfaction-method"), 1, "evans-fowler-1997", 0, "2", "", "", false).

arclint_invariant(aggregate, 1, "aggregate/one-root", "An aggregate entry is its root, an entity spelled with the aggregate's name and carrying the aggregate's identity; a name is never both an aggregate and a member entity, in its own aggregate or another.", "loader", "error").
arclint_invariant_lang("aggregate/one-root", 1, "all").
arclint_citation(invariant("aggregate/one-root"), 1, "evans2015", 0, "16", "Aggregates", "", false).
arclint_citation(invariant("aggregate/one-root"), 2, "fowler-aggregate", 0, "", "", "", false).
arclint_citation(invariant("aggregate/one-root"), 3, "vernon2013", 10, "380", "", "", false).
arclint_citation(invariant("aggregate/one-root"), 4, "vernon-iddd-sample-pages", 0, "380", "Create a Root Entity with Unique Identity", "", false).
arclint_invariant(aggregate, 2, "aggregate/identity-recorded", "An aggregate names its identity, and the identity is a value object of the same context, recorded there or implied by the naming; an aggregate without an identity, or whose identity is recorded as anything but a value object, is rejected.", "loader", "error").
arclint_invariant_lang("aggregate/identity-recorded", 1, "all").
arclint_citation(invariant("aggregate/identity-recorded"), 1, "evans2015", 0, "11", "Entities", "", false).
arclint_citation(invariant("aggregate/identity-recorded"), 2, "evans2015", 0, "16", "Aggregates", "", false).
arclint_citation(invariant("aggregate/identity-recorded"), 3, "vernon2013", 5, "173", "", "", false).
arclint_invariant(aggregate, 3, "aggregate/every-entity-has-an-aggregate", "Every entity is an aggregate or a member of exactly one aggregate; an entity recorded outside every aggregate is rejected, because the cluster with no boundary around it is what aggregates exist to prevent.", "loader", "error").
arclint_invariant_lang("aggregate/every-entity-has-an-aggregate", 1, "all").
arclint_citation(invariant("aggregate/every-entity-has-an-aggregate"), 1, "evans2015", 0, "16", "Aggregates", "", false).
arclint_invariant(aggregate, 4, "aggregate/protects-an-invariant", "An aggregate records at least one invariant; a boundary drawn around nothing that must stay consistent is not yet justified, and the finding asks whether the entry is an aggregate or a value.", "domain", "warning").
arclint_invariant_lang("aggregate/protects-an-invariant", 1, "all").
arclint_citation(invariant("aggregate/protects-an-invariant"), 1, "evans2015", 0, "16", "Aggregates", "", false).
arclint_citation(invariant("aggregate/protects-an-invariant"), 2, "vernon2013", 10, "353", "", "", false).
arclint_citation(invariant("aggregate/protects-an-invariant"), 3, "vernon-iddd-sample-pages", 0, "353", "Rule: Model True Invariants in Consistency Boundaries", "", false).
arclint_invariant(aggregate, 5, "aggregate/root-declared", "The root is one declared type spelled with the aggregate's name in the language's type case, found in the context's code; a type that can carry behaviour (a struct or named type in Go, a struct, enum, or named type in Rust, a class in TypeScript and Python) is the root ahead of an interface or alias of the same name, two such declarations with nothing to choose between them are a finding, and none is a finding at the recording.", "domain", "error").
arclint_invariant_fact("aggregate/root-declared", 1, "file_tree").
arclint_invariant_fact("aggregate/root-declared", 2, "declarations").
arclint_invariant_lang("aggregate/root-declared", 1, "all").
arclint_citation(invariant("aggregate/root-declared"), 1, "evans2015", 0, "16", "Aggregates", "", false).
arclint_citation(invariant("aggregate/root-declared"), 2, "evans2015", 0, "4", "Ubiquitous Language", "", false).
arclint_invariant(aggregate, 6, "aggregate/invariants-enforced-by-root", "For every recorded invariant of the aggregate the root declares the method that enforces it, ensure followed by the key in the language's method case (EnsureLinesFrozen, ensureLinesFrozen, ensure_lines_frozen); the enforcement lives on the root and nowhere else.", "domain", "error").
arclint_invariant_fact("aggregate/invariants-enforced-by-root", 1, "file_tree").
arclint_invariant_fact("aggregate/invariants-enforced-by-root", 2, "declarations").
arclint_invariant_lang("aggregate/invariants-enforced-by-root", 1, "all").
arclint_citation(invariant("aggregate/invariants-enforced-by-root"), 1, "evans2015", 0, "16", "Aggregates", "", false).
arclint_citation(invariant("aggregate/invariants-enforced-by-root"), 2, "evans2015", 0, "20", "Intention-Revealing Interfaces", "", false).
arclint_citation(invariant("aggregate/invariants-enforced-by-root"), 3, "vernon2013", 10, "354", "", "", false).
arclint_convention(invariant("aggregate/invariants-enforced-by-root"), 1, "ensure followed by the key in the language's method case (EnsureLinesFrozen, ensureLinesFrozen, ensure_lines_frozen)").
arclint_invariant(aggregate, 7, "aggregate/commands-named-for-behavior", "The root declares no method whose name begins with set; a change of state is a command named for what it does in the ubiquitous language, and a root made of setters is an anemic model whose rules live somewhere else.", "domain", "warning").
arclint_invariant_fact("aggregate/commands-named-for-behavior", 1, "file_tree").
arclint_invariant_fact("aggregate/commands-named-for-behavior", 2, "declarations").
arclint_invariant_lang("aggregate/commands-named-for-behavior", 1, "all").
arclint_citation(invariant("aggregate/commands-named-for-behavior"), 1, "evans2015", 0, "20", "Intention-Revealing Interfaces", "", false).
arclint_citation(invariant("aggregate/commands-named-for-behavior"), 2, "evans2015", 0, "21", "Side-Effect-Free Functions", "", false).
arclint_citation(invariant("aggregate/commands-named-for-behavior"), 3, "fowler-anemic-domain-model", 0, "", "", "", false).
arclint_invariant(aggregate, 8, "aggregate/references-by-identity", "No constructor or command of one aggregate's root takes or returns another aggregate's root; what one aggregate needs of another it receives as an identity or a value. Field types are not yet observed, so a root held in a field is not seen, and an import alias hides a root of another package.", "domain", "error").
arclint_invariant_fact("aggregate/references-by-identity", 1, "file_tree").
arclint_invariant_fact("aggregate/references-by-identity", 2, "declarations").
arclint_invariant_fact("aggregate/references-by-identity", 3, "imports").
arclint_invariant_lang("aggregate/references-by-identity", 1, "all").
arclint_citation(invariant("aggregate/references-by-identity"), 1, "evans2015", 0, "16", "Aggregates", "", false).
arclint_citation(invariant("aggregate/references-by-identity"), 2, "fowler-aggregate", 0, "", "", "", false).
arclint_citation(invariant("aggregate/references-by-identity"), 3, "vernon2013", 10, "359", "", "", false).
arclint_citation(invariant("aggregate/references-by-identity"), 4, "vernon-iddd-sample-pages", 0, "361", "Making Aggregates Work Together through Identity References", "", false).
arclint_citation(invariant("aggregate/references-by-identity"), 5, "vernon-part2", 0, "8", "Rule: Reference Other Aggregates By Identity", "", false).
arclint_invariant(aggregate, 9, "aggregate/root-only-references", "Nothing outside the aggregate holds a reference to a member other than the root; references to members are passed out for use within a single operation only.", "domain", "error").
arclint_invariant_fact("aggregate/root-only-references", 1, "file_tree").
arclint_invariant_fact("aggregate/root-only-references", 2, "declarations").
arclint_invariant_fact("aggregate/root-only-references", 3, "field_types").
arclint_invariant_lang("aggregate/root-only-references", 1, "all").
arclint_citation(invariant("aggregate/root-only-references"), 1, "evans2015", 0, "16", "Aggregates", "", false).
arclint_citation(invariant("aggregate/root-only-references"), 2, "fowler-aggregate", 0, "", "", "", false).

arclint_invariant(domain_event, 1, "domain_event/raised-by-an-aggregate", "An event that records what raises it names an aggregate of its own context; an event raised by a value object, a service, or a name the context does not record is rejected.", "loader", "error").
arclint_invariant_lang("domain_event/raised-by-an-aggregate", 1, "all").
arclint_citation(invariant("domain_event/raised-by-an-aggregate"), 1, "evans2015", 0, "13", "Domain Events", "", false).
arclint_citation(invariant("domain_event/raised-by-an-aggregate"), 2, "vernon2013", 8, "287", "", "", false).
arclint_invariant(domain_event, 2, "domain_event/declared", "A recorded event is a declared type spelled with the event's name in the language's type case.", "domain", "error").
arclint_invariant_fact("domain_event/declared", 1, "file_tree").
arclint_invariant_fact("domain_event/declared", 2, "declarations").
arclint_invariant_lang("domain_event/declared", 1, "all").
arclint_citation(invariant("domain_event/declared"), 1, "evans2015", 0, "13", "Domain Events", "", false).
arclint_invariant(domain_event, 3, "domain_event/no-setters", "An event declares no method whose name begins with set; a record of the past is not edited.", "domain", "error").
arclint_invariant_fact("domain_event/no-setters", 1, "file_tree").
arclint_invariant_fact("domain_event/no-setters", 2, "declarations").
arclint_invariant_lang("domain_event/no-setters", 1, "all").
arclint_citation(invariant("domain_event/no-setters"), 1, "evans2015", 0, "13", "Domain Events", "", false).
arclint_citation(invariant("domain_event/no-setters"), 2, "fowler-domain-event", 0, "", "", "", false).
arclint_citation(invariant("domain_event/no-setters"), 3, "vernon2013", 8, "291", "", "", false).

arclint_invariant(domain_service, 1, "domain_service/declared", "A recorded service is a declared type spelled with the service's name in the language's type case.", "domain", "error").
arclint_invariant_fact("domain_service/declared", 1, "file_tree").
arclint_invariant_fact("domain_service/declared", 2, "declarations").
arclint_invariant_lang("domain_service/declared", 1, "all").
arclint_citation(invariant("domain_service/declared"), 1, "evans2015", 0, "14", "Services", "", false).
arclint_invariant(domain_service, 2, "domain_service/not-held-by-aggregates", "No aggregate root or member entity declares a field whose type is a recorded domain service; a service reaches an aggregate only as a parameter of one command.", "domain", "error").
arclint_invariant_fact("domain_service/not-held-by-aggregates", 1, "file_tree").
arclint_invariant_fact("domain_service/not-held-by-aggregates", 2, "declarations").
arclint_invariant_fact("domain_service/not-held-by-aggregates", 3, "field_types").
arclint_invariant_lang("domain_service/not-held-by-aggregates", 1, "all").
arclint_citation(invariant("domain_service/not-held-by-aggregates"), 1, "vernon-iddd-sample-pages", 0, "387", "Avoid Dependency Injection", "", false).
arclint_citation(invariant("domain_service/not-held-by-aggregates"), 2, "vernon-iddd-sample-pages", 0, "363", "Rule: Reference Other Aggregates by Identity", "", false).
arclint_invariant(domain_service, 3, "domain_service/records-an-assertion", "A recorded domain service records at least one assertion, a guarantee of one of its operations; an invariant holds at all times for an aggregate or a value. The rule reads only the recording, never the code's interfaces or protocols.", "domain", "error").
arclint_invariant_lang("domain_service/records-an-assertion", 1, "all").
arclint_citation(invariant("domain_service/records-an-assertion"), 1, "evans2015", 0, "14", "Services", "", false).
arclint_citation(invariant("domain_service/records-an-assertion"), 2, "evans2015", 0, "22", "Assertions", "", false).

arclint_invariant(repository, 1, "repository/for-aggregate-roots-only", "A repository is recorded on an aggregate; a repository for an entity that is not an aggregate root, or for a value object, is rejected.", "loader", "error").
arclint_invariant_lang("repository/for-aggregate-roots-only", 1, "all").
arclint_citation(invariant("repository/for-aggregate-roots-only"), 1, "evans2015", 0, "17", "Repositories", "", false).
arclint_invariant(repository, 2, "repository/declared", "A recorded repository is a declared type (interface, or class in a language without interfaces) spelled with the recorded name in the language's type case, declared in the context's code.", "domain", "error").
arclint_invariant_fact("repository/declared", 1, "file_tree").
arclint_invariant_fact("repository/declared", 2, "declarations").
arclint_invariant_lang("repository/declared", 1, "all").
arclint_citation(invariant("repository/declared"), 1, "evans2015", 0, "17", "Repositories", "", false).
arclint_convention(invariant("repository/declared"), 1, "(interface, or class in a language without interfaces)").
arclint_invariant(repository, 3, "repository/not-called-from-aggregates", "No method of an aggregate root or of its members calls a repository.", "domain", "error").
arclint_invariant_fact("repository/not-called-from-aggregates", 1, "file_tree").
arclint_invariant_fact("repository/not-called-from-aggregates", 2, "declarations").
arclint_invariant_fact("repository/not-called-from-aggregates", 3, "calls").
arclint_invariant_fact("repository/not-called-from-aggregates", 4, "resolved_calls").
arclint_invariant_lang("repository/not-called-from-aggregates", 1, "all").
arclint_citation(invariant("repository/not-called-from-aggregates"), 1, "vernon2013", 7, "266", "", "", false).
arclint_citation(invariant("repository/not-called-from-aggregates"), 2, "vernon2013", 10, "387", "", "", false).
arclint_citation(invariant("repository/not-called-from-aggregates"), 3, "vernon-iddd-sample-pages", 0, "387", "Avoid Dependency Injection", "", false).
arclint_citation(invariant("repository/not-called-from-aggregates"), 4, "vernon-part2", 0, "8", "Model Navigation", "", false).

arclint_invariant(factory, 1, "factory/declared", "A recorded factory is a declared type or function spelled with the recorded name in the language's case, declared in the context's code.", "domain", "error").
arclint_invariant_fact("factory/declared", 1, "file_tree").
arclint_invariant_fact("factory/declared", 2, "declarations").
arclint_invariant_lang("factory/declared", 1, "all").
arclint_citation(invariant("factory/declared"), 1, "evans2015", 0, "18", "Factories", "", false).

arclint_invariant(use_case, 1, "usecase/changes-and-reads-its-own-aggregates", "A use case lists under changes and reads only aggregates of its own bounded context, each once.", "loader", "error").
arclint_invariant_lang("usecase/changes-and-reads-its-own-aggregates", 1, "all").
arclint_citation(invariant("usecase/changes-and-reads-its-own-aggregates"), 1, "evans2015", 0, "2", "Bounded Context", "", false).
arclint_citation(invariant("usecase/changes-and-reads-its-own-aggregates"), 2, "evans2015", 0, "16", "Aggregates", "", false).
arclint_invariant(use_case, 2, "usecase/decided-by-its-own-service", "A use case's decided_by names a domain service of its own bounded context.", "loader", "error").
arclint_invariant_lang("usecase/decided-by-its-own-service", 1, "all").
arclint_citation(invariant("usecase/decided-by-its-own-service"), 1, "evans2015", 0, "2", "Bounded Context", "", false).
arclint_citation(invariant("usecase/decided-by-its-own-service"), 2, "evans2015", 0, "14", "Services", "", false).
arclint_invariant(use_case, 3, "usecase/declared", "A recorded use case names one operation of the application layer: a function or method spelled with its name, or a type spelled with its name whose methods run it.", "domain", "error").
arclint_invariant_fact("usecase/declared", 1, "file_tree").
arclint_invariant_fact("usecase/declared", 2, "declarations").
arclint_invariant_lang("usecase/declared", 1, "all").
arclint_invariant_limitation("usecase/declared", 1, "it is looked for in every observed file, and an operation of a recorded aggregate, entity, value object, domain service or specification is never taken for it").
arclint_invariant_limitation("usecase/declared", 2, "a method declared by an interface, and any declaration in a test file, is never taken for it").
arclint_citation(invariant("usecase/declared"), 1, "evans2015", 0, "10", "Layered Architecture", "", false).
arclint_citation(invariant("usecase/declared"), 2, "evans2015", 0, "17", "Repositories", "", false).
arclint_invariant(use_case, 4, "usecase/changes-one-aggregate", "A use case changes at most one aggregate.", "domain", "warning").
arclint_invariant_lang("usecase/changes-one-aggregate", 1, "all").
arclint_citation(invariant("usecase/changes-one-aggregate"), 1, "evans2015", 0, "16", "Aggregates", "", false).
arclint_citation(invariant("usecase/changes-one-aggregate"), 2, "vernon-iddd-sample-pages", 0, "360", "Rule: Reference Other Aggregates by Identity", "", false).
arclint_citation(invariant("usecase/changes-one-aggregate"), 3, "vernon-part2", 0, "10", "Reasons To Break the Rules", "", false).
arclint_invariant(use_case, 5, "usecase/loaded-aggregates-have-repositories", "Every aggregate a use case changes or reads records a repository.", "domain", "error").
arclint_invariant_lang("usecase/loaded-aggregates-have-repositories", 1, "all").
arclint_citation(invariant("usecase/loaded-aggregates-have-repositories"), 1, "evans2015", 0, "17", "Repositories", "", false).
arclint_invariant(use_case, 6, "usecase/lists-every-aggregate-it-uses", "A use case's code holds no repository of an aggregate the use case does not list under changes or reads.", "domain", "error").
arclint_invariant_fact("usecase/lists-every-aggregate-it-uses", 1, "file_tree").
arclint_invariant_fact("usecase/lists-every-aggregate-it-uses", 2, "declarations").
arclint_invariant_fact("usecase/lists-every-aggregate-it-uses", 3, "calls").
arclint_invariant_fact("usecase/lists-every-aggregate-it-uses", 4, "resolved_calls").
arclint_invariant_fact("usecase/lists-every-aggregate-it-uses", 5, "field_types").
arclint_invariant_lang("usecase/lists-every-aggregate-it-uses", 1, "all").
arclint_invariant_limitation("usecase/lists-every-aggregate-it-uses", 1, "a use case spelled as a type is judged by the fields of that type; one spelled as a function or method by the repository calls inside it").
arclint_invariant_limitation("usecase/lists-every-aggregate-it-uses", 2, "a repository passed in as a parameter and never called is not seen").
arclint_citation(invariant("usecase/lists-every-aggregate-it-uses"), 1, "evans2015", 0, "4", "Ubiquitous Language", "", false).
arclint_citation(invariant("usecase/lists-every-aggregate-it-uses"), 2, "evans2015", 0, "17", "Repositories", "", false).
arclint_convention(invariant("usecase/lists-every-aggregate-it-uses"), 1, "holds no repository of an aggregate the use case does not list").
arclint_invariant(use_case, 7, "usecase/calls-its-domain-service", "A use case that names decided_by calls an operation of that domain service.", "domain", "error").
arclint_invariant_fact("usecase/calls-its-domain-service", 1, "file_tree").
arclint_invariant_fact("usecase/calls-its-domain-service", 2, "declarations").
arclint_invariant_fact("usecase/calls-its-domain-service", 3, "calls").
arclint_invariant_fact("usecase/calls-its-domain-service", 4, "resolved_calls").
arclint_invariant_lang("usecase/calls-its-domain-service", 1, "all").
arclint_citation(invariant("usecase/calls-its-domain-service"), 1, "evans2015", 0, "14", "Services", "", false).
arclint_citation(invariant("usecase/calls-its-domain-service"), 2, "evans2015", 0, "10", "Layered Architecture", "", false).
