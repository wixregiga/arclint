% =============================================================================
% ArcLint DDD Classifier — Formal Questions & Humanized Observable PM Questions
% =============================================================================

% Respondent routing costs (lower = ask earlier; PM questions strongly preferred)
% role_cost(Role, Cost).
role_cost(pm,        10).
role_cost(shared,    15).
role_cost(developer, 30).
role_cost(architect, 35).

% =============================================================================
% Layer 2: Formal DDD Questions (all 72 from classification.xlsx + 5 extensions)
% formal_question(Pred, PromptText, OwnerRole, AskCost).
% =============================================================================

% Scope and language
formal_question(subject_area,      "Is this the field of activity the software serves?",                                                   pm,        10).
formal_question(abstraction,       "Does this represent selected aspects of the domain through abstractions?",                             shared,    15).
formal_question(solves_problem,    "Can people use these abstractions to solve a problem in that domain?",                                 shared,    15).
formal_question(model_language,    "Do these terms and relationships express the model?",                                                  shared,    15).
formal_question(shared_vocabulary, "Do the people developing and using the software share this language?",                                 pm,        10).
formal_question(speech_and_code,   "Do people use the same vocabulary in conversation and in code?",                                       shared,    15).
formal_question(setting,           "Does this setting determine what a word or statement means?",                                          pm,        10).
formal_question(model_boundary,    "Does this boundary specify where one particular model applies?",                                       architect, 35).
formal_question(consistent_terms,  "Do concepts and terms retain consistent meanings inside it?",                                          shared,    15).
formal_question(models_in_play,    "Does this describe the models in play on the project?",                                                architect, 35).
formal_question(map_contacts,      "Does it show how the models meet or remain separate?",                                                 architect, 35).
formal_question(current_terrain,   "Does it describe today's relationships?",                                                              shared,    15).
formal_question(one_relationship,  "Does this describe the relationship between particular bounded contexts?",                             architect, 35).

% Relationships
formal_question(shared_success,    "Would delivery failure on either side mean failure for both?",                                         pm,        10).
formal_question(joint_planning,    "Do both teams plan their integration together?",                                                       pm,        10).
formal_question(shared_subset,     "Have the teams agreed to share a bounded part of their model?",                                        architect, 35).
formal_question(consultation,      "Are changes discussed with the other team first?",                                                     shared,    15).
formal_question(customer_role,     "Is the downstream team a customer of the upstream team?",                                              pm,        10).
formal_question(priorities,        "Do downstream priorities affect upstream planning?",                                                   pm,        10).
formal_question(adopts_model,      "Does the downstream team follow the upstream model as given?",                                         architect, 35).
formal_question(translation,       "Does a team translate between the two models?",                                                        shared,    15).
formal_question(protects_model,    "Does this translation layer isolate a context's own domain model from a foreign model (inbound, outbound, or bidirectional)?", architect, 35).
formal_question(open_protocol,     "Can clients integrate through a common service protocol the provider makes available to them?",        architect, 35).
formal_question(shared_language,   "Is this a documented shared language for exchanging domain information?",                              architect, 35).
formal_question(exchange,          "Do participants translate into or out of this language where necessary?",                              architect, 35).
formal_question(connected,         "Have the contexts chosen to integrate with each other?",                                               pm,        10).

% Strategic focus
formal_question(business_asset,     "Does this capture the distinctive business value of the model?",                                      pm,        10).
formal_question(distilled,          "Can the team distinguish it from supporting concepts?",                                               shared,    15).
formal_question(project_motivation, "Is this subdomain itself the primary motivation for the project?",                                    pm,        10).
formal_question(generic_model,      "Can this part be modeled independently of the project's specialties?",                                shared,    15).
formal_question(supports_core,      "Does this subdomain exist specifically to support the Core Domain?",                                  pm,        10).
formal_question(mixed_models,       "Are different models mixed together with inconsistent boundaries?",                                   architect, 35).
formal_question(containment,        "Has the team drawn a boundary around the mixed area?",                                                architect, 35).

% Structure
formal_question(outside_dependency, "Does the model depend on infrastructure, UI or application logic unrelated to the business?",         architect, 35).
formal_question(partition,          "Is the program divided into layers?",                                                                 architect, 35).
formal_question(cohesive,           "Is the design inside each layer cohesive?",                                                           architect, 35).
formal_question(downward,           "Does each layer depend only on layers below it?",                                                     architect, 35).
formal_question(concept_group,      "Does this grouping bring together a cohesive set of domain concepts?",                                shared,    15).
formal_question(domain_name,        "Does its name belong to the team's shared language?",                                                 shared,    15).
formal_question(independent_reasoning, "Can people reason about these concepts independently?",                                            shared,    15).

% Identity and values
formal_question(identity,       "Must two instances with the same attributes still be distinguished by identity?",                         pm,        10).
formal_question(continuity,     "Does it remain the same thing through changes in its attributes?",                                        pm,        10).
formal_question(value_equality, "Do two instances with the same attribute values count as equal?",                                         pm,        10).
formal_question(characteristic, "Does it describe or compute a characteristic of a thing?",                                                shared,    15).
formal_question(immutable,      "Do changes replace the value instead of modifying it in place?",                                          developer, 30).

% Rules and guarantees
formal_question(expert_rule,         "Does the rule govern the problem domain itself?",                                                    pm,        10).
formal_question(policy_adopted,      "Has the business finalized and adopted this rule (rather than leaving it as a draft proposal)?",     pm,        10).
formal_question(observable,          "Must the rule hold in every valid state that observers can see?",                                    pm,        10).
formal_question(explicit_guarantee,  "Does this statement explicitly say what must be true after an operation or in every valid state?",   developer, 30).
formal_question(operation_guarantee, "Does the statement specify the contract of a service or a change to an entity?",                     developer, 30).
formal_question(predicate,           "Can the condition determine whether a candidate matches?",                                           shared,    15).
formal_question(separate_criterion,  "Can the condition be described separately from the candidate it tests?",                             shared,    15).

% Consistency boundaries
formal_question(cluster,                        "Are these domain objects treated as one unit for changes?",                               architect, 35).
formal_question(invariant_boundary,             "Is there a business invariant that requires these parts to stay consistent together?",    pm,        10).
formal_question(immediate_exclusivity_required, "Must conflicting changes be prevented immediately rather than reconciled later?",         pm,        10).
formal_question(atomic_change,                  "Does that rule require consistency inside this boundary in the same transaction?",        architect, 35).
formal_question(one_root,                       "Is one entity the root through which outside objects keep references?",                   architect, 35).
formal_question(enforcement,                    "Does the root or a designated framework mechanism enforce the invariant?",                developer, 30).
formal_question(root_entity,                    "Is this the one entity through which external objects keep references to the aggregate?", architect, 35).
formal_question(temporary_reference,            "Are any outside references to internal members confined to a single operation?",          developer, 30).
formal_question(root_access,                    "Do callers need direct access to aggregates of this root type?",                          developer, 30).
formal_question(collection,                     "Does it offer collection-like access to those roots?",                                    developer, 30).
formal_question(storage_hidden,                 "Does it hide storage and query technology from callers?",                                 developer, 30).
formal_question(creation_encapsulated,          "Does this encapsulate construction of a complex object or aggregate?",                    developer, 30).
formal_question(valid_creation,                 "Does creation deliver a whole valid aggregate or complex value?",                         developer, 30).

% Operations and events
formal_question(changes_state,       "Does the operation change observable state?",                                                        pm,        10).
formal_question(returns_information, "Does the operation return a result to the caller?",                                                  developer, 30).
formal_question(happened,            "Does this describe something that has already happened?",                                            pm,        10).
formal_question(expert_interest,     "Do domain experts care about this occurrence?",                                                      pm,        10).
formal_question(actor_initiated,     "Does a particular user or external actor initiate this interaction?",                                pm,        10).
formal_question(user_goal,           "Does this describe a particular user's goal and how the system helps achieve it?",                   pm,        10).
formal_question(goal_outcome,        "Does this interaction achieve a concrete business outcome beyond passively viewing a screen?",       pm,        10).
formal_question(use_case_flow,       "Does the operation coordinate work for a particular use case?",                                      developer, 30).
formal_question(business_decision,   "Does this operation itself decide a business rule?",                                                 shared,    15).
formal_question(delegation,          "Does it delegate the domain work to domain objects?",                                                developer, 30).
formal_question(standalone,          "Is this a standalone domain operation for a significant process or transformation?",                 developer, 30).
formal_question(natural_owner,       "Is the operation a natural responsibility of an entity or value object?",                            developer, 30).

% =============================================================================
% Layer 1: Humanized Observable PM Questions (never expose DDD/transaction jargon!)
% obs_question(ObsPred, HumanPrompt, Respondent, AskCost).
% =============================================================================

obs_question(obs_simultaneous_conflict_blocked,
    "If two people act on this at the exact same moment (e.g., booking the same machine or grabbing overlapping shifts), must the system block the second action immediately, or is fixing conflicts afterward acceptable?",
    pm, 8).

obs_question(obs_same_step_vs_batch,
    "Must these two steps (e.g., approval and payout) happen together in one indivisible step, or can the second step run later in a separate batch?",
    pm, 8).

obs_question(obs_tracked_individually,
    "Does the business track each item individually (by serial number, asset tag, claim ID, or case number) so two items with identical details are still different records?",
    pm, 8).

obs_question(obs_same_thing_after_edits,
    "When details on this record change over time (like engine hours, status, maintenance history, or assigned shop), is it still considered the exact same item?",
    pm, 8).

obs_question(obs_interchangeable_by_specs,
    "If two of these have the exact same attributes (such as spec, date, or dollar amount), are they completely interchangeable to the business?",
    pm, 8).

obs_question(obs_duplicate_identity_policy,
    "If two uploads or records arrive with the exact same date and dollar amount, should the business treat them as duplicates of the same value or as distinct tracked records?",
    pm, 9).

obs_question(obs_changes_business_records,
    "Does performing this action create, update, approve, cancel, or lock business records that people will see afterward?",
    pm, 8).

obs_question(obs_readonly_screen_or_preview,
    "Is this purely a screen, dashboard, report, or preview for viewing information without modifying any business records?",
    pm, 8).

obs_question(obs_human_triggers_interaction,
    "Does a person actively initiate this action to accomplish a task, or does the system send/trigger it automatically on a schedule or event?",
    pm, 8).

obs_question(obs_completes_business_outcome,
    "Does this interaction complete a concrete business transaction or state change for the user (rather than only displaying read-only information)?",
    pm, 8).

obs_question(obs_hard_never_allow_rule,
    "Is this a strict 'must never happen' business prohibition that the system must reject in every valid state?",
    pm, 8).

obs_question(obs_owner_signed_off_policy,
    "Has the business owner finalized and approved this rule, or is it still an open proposal awaiting a decision?",
    pm, 8).

obs_question(obs_eligibility_matching_rule,
    "Is this a named set of business criteria used to check whether a claim, machine, shift, or customer qualifies?",
    pm, 8).

obs_question(obs_external_schema_translation,
    "Does an external system use different IDs, account codes, or part numbers than our business, so we need a translation layer to keep our internal terms clean (sending out, pulling in, or both)?",
    pm, 8).

obs_question(obs_teams_use_word_differently,
    "Do different teams use the exact same word to mean different things and talk past each other when sharing one tool?",
    pm, 8).

obs_question(obs_past_business_fact,
    "Does this describe a business event that has already happened and that other teams or systems need to know about?",
    pm, 8).

obs_question(obs_competitive_differentiator,
    "Is this capability a core competitive differentiator and a primary reason for building custom software?",
    pm, 8).

obs_question(obs_off_the_shelf_commodity,
    "Could a generic off-the-shelf product handle this area without encoding your company's special business rules?",
    pm, 8).
