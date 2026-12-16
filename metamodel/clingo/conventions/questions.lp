% @convention Prompts and costs belong to the interview.
% formal_question(Predicate, Text, Participant, AskCost).
% The space is independent of who answers. Routing is an interpretation
% unless a named source directly identifies the relevant participant.
% Scope and language
formal_question(subject_area, "Is this the field of activity the software serves?", domain_expert, 10).
space(subject_area, problem_space).
formal_question(abstraction, "Does this represent selected aspects of the domain through abstractions?", team, 15).
space(abstraction, solution_space).
formal_question(solves_problem, "Can people use these abstractions to solve a problem in that domain?", team, 15).
space(solves_problem, problem_space).
formal_question(model_language, "Do these terms and relationships express the model?", team, 15).
space(model_language, solution_space).
formal_question(shared_vocabulary, "Do the people developing and using the software share this language?", team, 15).
space(shared_vocabulary, solution_space).
formal_question(speech_and_code, "Do people use the same vocabulary in conversation and in code?", team, 15).
space(speech_and_code, solution_space).
formal_question(setting, "Does this setting determine what a word or statement means?", team, 15).
space(setting, problem_space).
formal_question(model_boundary, "Does this boundary specify where one particular model applies?", team, 15).
space(model_boundary, solution_space).
formal_question(consistent_terms, "Do concepts and terms retain consistent meanings inside it?", team, 15).
space(consistent_terms, solution_space).
formal_question(models_in_play, "Does this describe the models in play on the project?", team, 15).
space(models_in_play, solution_space).
formal_question(map_contacts, "Does it show how the models meet or remain separate?", team, 15).
space(map_contacts, solution_space).
formal_question(current_terrain, "Does it describe today's relationships?", team, 15).
space(current_terrain, solution_space).
formal_question(one_relationship, "Does this describe the relationship between particular bounded contexts?", team, 15).
space(one_relationship, solution_space).

% Relationships
formal_question(shared_success, "Would delivery failure on either side mean failure for both?", team, 15).
space(shared_success, problem_space).
formal_question(joint_planning, "Do both teams plan their integration together?", team, 15).
space(joint_planning, problem_space).
formal_question(shared_subset, "Have the teams agreed to share a bounded part of their model?", team, 15).
space(shared_subset, solution_space).
formal_question(consultation, "Are changes discussed with the other team first?", team, 15).
space(consultation, solution_space).
formal_question(customer_role, "Is the downstream team a customer of the upstream team?", team, 15).
space(customer_role, problem_space).
formal_question(priorities, "Do downstream priorities affect upstream planning?", team, 15).
space(priorities, problem_space).
formal_question(adopts_model, "Does the downstream team follow the upstream model as given?", developer, 30).
space(adopts_model, solution_space).
formal_question(translation, "Does a team translate between the two models?", team, 15).
space(translation, solution_space).
formal_question(protects_model, "Does this translation layer isolate a context's own domain model from a foreign model (inbound, outbound, or bidirectional)?", developer, 30).
space(protects_model, solution_space).
formal_question(open_protocol, "Can clients integrate through a common service protocol the provider makes available to them?", developer, 30).
space(open_protocol, solution_space).
formal_question(shared_language, "Is this a documented shared language for exchanging domain information?", developer, 30).
space(shared_language, solution_space).
formal_question(exchange, "Do participants translate into or out of this language where necessary?", developer, 30).
space(exchange, solution_space).
formal_question(connected, "Have the contexts chosen to integrate with each other?", team, 15).
space(connected, solution_space).

% Strategic focus
formal_question(business_asset, "Does this capture the distinctive business value of the model?", domain_expert, 10).
space(business_asset, problem_space).
formal_question(distilled, "Can the team distinguish it from supporting concepts?", team, 15).
space(distilled, solution_space).
formal_question(project_motivation, "Is this subdomain itself the primary motivation for the project?", domain_expert, 10).
space(project_motivation, problem_space).
formal_question(generic_model, "Can this part be modeled independently of the project's specialties?", team, 15).
space(generic_model, problem_space).
formal_question(supports_core, "Does this subdomain exist specifically to support the Core Domain?", domain_expert, 10).
space(supports_core, problem_space).
formal_question(mixed_models, "Are different models mixed together with inconsistent boundaries?", developer, 30).
space(mixed_models, solution_space).
formal_question(containment, "Has the team drawn a boundary around the mixed area?", developer, 30).
space(containment, solution_space).

% Structure
formal_question(outside_dependency, "Does the model depend on infrastructure, UI or application logic unrelated to the business?", developer, 30).
space(outside_dependency, solution_space).
formal_question(partition, "Is the program divided into layers?", developer, 30).
space(partition, solution_space).
formal_question(cohesive, "Is the design inside each layer cohesive?", developer, 30).
space(cohesive, solution_space).
formal_question(downward, "Does each layer depend only on layers below it?", developer, 30).
space(downward, solution_space).
formal_question(concept_group, "Does this grouping bring together a cohesive set of domain concepts?", team, 15).
space(concept_group, solution_space).
formal_question(domain_name, "Does its name belong to the team's shared language?", team, 15).
space(domain_name, solution_space).
formal_question(independent_reasoning, "Can people reason about these concepts independently?", team, 15).
space(independent_reasoning, solution_space).

% Identity and values
formal_question(identity, "Must two instances with the same attributes still be distinguished by identity?", domain_expert, 10).
space(identity, problem_space).
formal_question(continuity, "Does it remain the same thing through changes in its attributes?", domain_expert, 10).
space(continuity, problem_space).
formal_question(value_equality, "Do two instances with the same attribute values count as equal?", domain_expert, 10).
space(value_equality, problem_space).
formal_question(characteristic, "Does it describe or compute a characteristic of a thing?", team, 15).
space(characteristic, problem_space).
formal_question(immutable, "Do changes replace the value instead of modifying it in place?", developer, 30).
space(immutable, solution_space).

% Rules and guarantees
formal_question(expert_rule, "Does the rule govern the problem domain itself?", domain_expert, 10).
space(expert_rule, problem_space).
formal_question(policy_adopted, "Has the business finalized and adopted this rule (rather than leaving it as a draft proposal)?", domain_expert, 10).
space(policy_adopted, problem_space).
formal_question(observable, "Must the rule hold in every valid state that observers can see?", domain_expert, 10).
space(observable, problem_space).
formal_question(explicit_guarantee, "Does this statement explicitly say what must be true after an operation or in every valid state?", developer, 30).
space(explicit_guarantee, solution_space).
formal_question(operation_guarantee, "Does the statement specify the contract of a service or a change to an entity?", developer, 30).
space(operation_guarantee, solution_space).
formal_question(predicate, "Can the condition determine whether a candidate matches?", team, 15).
space(predicate, problem_space).
formal_question(separate_criterion, "Can the condition be described separately from the candidate it tests?", team, 15).
space(separate_criterion, solution_space).

% Consistency boundaries
formal_question(cluster, "Are these domain objects treated as one unit for changes?", developer, 30).
space(cluster, solution_space).
formal_question(invariant_boundary, "Is there a business invariant that requires these parts to stay consistent together?", domain_expert, 10).
space(invariant_boundary, problem_space).
formal_question(immediate_exclusivity_required, "Must conflicting changes be prevented immediately rather than reconciled later?", domain_expert, 10).
space(immediate_exclusivity_required, problem_space).
formal_question(atomic_change, "Does that rule require consistency inside this boundary in the same transaction?", developer, 30).
space(atomic_change, solution_space).
formal_question(one_root, "Is one entity the root through which outside objects keep references?", developer, 30).
space(one_root, solution_space).
formal_question(enforcement, "Does the root or a designated framework mechanism enforce the invariant?", developer, 30).
space(enforcement, solution_space).
formal_question(root_entity, "Is this the one entity through which external objects keep references to the aggregate?", developer, 30).
space(root_entity, solution_space).
formal_question(temporary_reference, "Are any outside references to internal members confined to a single operation?", developer, 30).
space(temporary_reference, solution_space).
formal_question(root_access, "Do callers need direct access to aggregates of this root type?", developer, 30).
space(root_access, solution_space).
formal_question(collection, "Does it offer collection-like access to those roots?", developer, 30).
space(collection, solution_space).
formal_question(storage_hidden, "Does it hide storage and query technology from callers?", developer, 30).
space(storage_hidden, solution_space).
formal_question(creation_encapsulated, "Does this encapsulate construction of a complex object or aggregate?", developer, 30).
space(creation_encapsulated, solution_space).
formal_question(valid_creation, "Does creation deliver a whole valid aggregate or complex value?", developer, 30).
space(valid_creation, solution_space).

% Operations and events
formal_question(changes_state, "Does the operation change observable state?", domain_expert, 10).
space(changes_state, problem_space).
formal_question(returns_information, "Does the operation return a result to the caller?", developer, 30).
space(returns_information, solution_space).
formal_question(happened, "Does this describe something that has already happened?", domain_expert, 10).
space(happened, problem_space).
formal_question(expert_interest, "Do domain experts care about this occurrence?", domain_expert, 10).
space(expert_interest, problem_space).
formal_question(actor_initiated, "Does a particular user or external actor initiate this interaction?", domain_expert, 10).
space(actor_initiated, problem_space).
formal_question(user_goal, "Does this describe a particular user's goal and how the system helps achieve it?", domain_expert, 10).
space(user_goal, problem_space).
formal_question(goal_outcome, "Does this interaction achieve a concrete business outcome beyond passively viewing a screen?", domain_expert, 10).
space(goal_outcome, problem_space).
formal_question(use_case_flow, "Does the operation coordinate work for a particular use case?", developer, 30).
space(use_case_flow, solution_space).
formal_question(business_decision, "Does this operation itself decide a business rule?", team, 15).
space(business_decision, problem_space).
formal_question(delegation, "Does it delegate the domain work to domain objects?", developer, 30).
space(delegation, solution_space).
formal_question(standalone, "Is this a standalone domain operation for a significant process or transformation?", developer, 30).
space(standalone, solution_space).
formal_question(natural_owner, "Is the operation a natural responsibility of an entity or value object?", developer, 30).
space(natural_owner, solution_space).

% =============================================================================
% Layer 1: Humanized Observable domain expert Questions (never expose DDD/transaction jargon!)
% obs_question(ObsPred, HumanPrompt, Respondent, AskCost).
% =============================================================================

obs_question(obs_simultaneous_conflict_blocked,
    "If two people act on this at the exact same moment (e.g., booking the same machine or grabbing overlapping shifts), must the system block the second action immediately, or is fixing conflicts afterward acceptable?",
    domain_expert, 8).

obs_question(obs_same_step_vs_batch,
    "Must these two steps (e.g., approval and payout) happen together in one indivisible step, or can the second step run later in a separate batch?",
    domain_expert, 8).

obs_question(obs_tracked_individually,
    "Does the business track each item individually (by serial number, asset tag, claim ID, or case number) so two items with identical details are still different records?",
    domain_expert, 8).

obs_question(obs_same_thing_after_edits,
    "When details on this record change over time (like engine hours, status, maintenance history, or assigned shop), is it still considered the exact same item?",
    domain_expert, 8).

obs_question(obs_interchangeable_by_specs,
    "If two of these have the exact same attributes (such as spec, date, or dollar amount), are they completely interchangeable to the business?",
    domain_expert, 8).

obs_question(obs_duplicate_identity_policy,
    "If two uploads or records arrive with the exact same date and dollar amount, should the business treat them as duplicates of the same value or as distinct tracked records?",
    domain_expert, 9).

obs_question(obs_changes_business_records,
    "Does performing this action create, update, approve, cancel, or lock business records that people will see afterward?",
    domain_expert, 8).

obs_question(obs_readonly_screen_or_preview,
    "Is this purely a screen, dashboard, report, or preview for viewing information without modifying any business records?",
    domain_expert, 8).

obs_question(obs_human_triggers_interaction,
    "Does a person actively initiate this action to accomplish a task, or does the system send/trigger it automatically on a schedule or event?",
    domain_expert, 8).

obs_question(obs_completes_business_outcome,
    "Does this interaction complete a concrete business transaction or state change for the user (rather than only displaying read-only information)?",
    domain_expert, 8).

obs_question(obs_domain_problem_rule,
    "Would a domain expert state this rule as part of the business problem even if no software existed?",
    domain_expert, 8).

obs_question(obs_hard_never_allow_rule,
    "Must this condition hold in every valid state that observers can see, even when no operation is running?",
    domain_expert, 8).

obs_question(obs_owner_signed_off_policy,
    "Has the business owner finalized and approved this rule, or is it still an open proposal awaiting a decision?",
    domain_expert, 8).

obs_question(obs_eligibility_matching_rule,
    "Is this a named set of business criteria used to check whether a claim, machine, shift, or customer qualifies?",
    domain_expert, 8).

obs_question(obs_external_schema_translation,
    "Does integrating with this external system require translating between different models to keep your own model's terms isolated from the external model (inbound, outbound, or bidirectional)?",
    domain_expert, 8).

obs_question(obs_teams_use_word_differently,
    "Do different teams use the exact same word to mean different things and talk past each other when sharing one tool?",
    domain_expert, 8).

obs_question(obs_past_business_fact,
    "Does this describe a business event that has already happened and that other teams or systems need to know about?",
    domain_expert, 8).

obs_question(obs_competitive_differentiator,
    "Is this capability a core competitive differentiator and a primary reason for building custom software?",
    domain_expert, 8).

obs_question(obs_off_the_shelf_commodity,
    "Could a generic off-the-shelf product handle this area without encoding your company's special business rules?",
    domain_expert, 8).

space(P,problem_space) :- obs_question(P,_,_,_).
participant(P,A) :- formal_question(P,_,A,_).
participant(P,A) :- obs_question(P,_,A,_).
provenance(space(P),inferred,"Vernon 2013, chapter 2, Problem Space and Solution Space") :- space(P,_).
participant_basis(expert_interest,passage(domain_event,expert_interest)).
participant_basis(immediate_exclusivity_required,passage(aggregate,immediate_exclusivity_required)).
participant_basis(expert_rule,passage(business_rule,expert_rule)).
provenance(participant(P),quoted,B) :- participant_basis(P,B).
provenance(participant(P),inferred,"Evans, Hands-on Modelers and Ubiquitous Language") :-
    formal_question(P,_,_,_), not participant_basis(P,_).
provenance(participant(P),convention,observable) :- obs_question(P,_,_,_).
