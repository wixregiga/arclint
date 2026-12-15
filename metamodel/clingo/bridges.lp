% =============================================================================
% ArcLint DDD Classifier — Observable-to-Formal Bridge Rules & Cross-Candidate Links
% =============================================================================

#defined obs_fact/4.
#defined obs_cue/4.
#defined candidate_link/3.
#defined ev_hard/3.

% obs_bridge(ObsPred, ObsVal, FormalPred, FormalVal, RuleId).
% Every bridge is explicit, inspectable, and traceable in answer sets.

% --- Concurrency & exclusivity (PM never sees "transaction consistency") ---
obs_bridge(obs_simultaneous_conflict_blocked, yes, immediate_exclusivity_required, yes, bridge_excl_yes).
obs_bridge(obs_simultaneous_conflict_blocked, no,  immediate_exclusivity_required, no,  bridge_excl_no).
obs_bridge(obs_same_step_vs_batch,            yes, immediate_exclusivity_required, yes, bridge_batch_atomic).
obs_bridge(obs_same_step_vs_batch,            no,  immediate_exclusivity_required, no,  bridge_batch_eventual).

% --- Identity vs Value Object ---
obs_bridge(obs_tracked_individually,     yes, identity,       yes, bridge_id_tracked).
obs_bridge(obs_tracked_individually,     no,  identity,       no,  bridge_id_not_tracked).
obs_bridge(obs_same_thing_after_edits,   yes, continuity,     yes, bridge_cont_yes).
obs_bridge(obs_same_thing_after_edits,   no,  continuity,     no,  bridge_cont_no).
obs_bridge(obs_interchangeable_by_specs, yes, identity,       no,  bridge_interchange_no_id).
obs_bridge(obs_interchangeable_by_specs, yes, value_equality, yes, bridge_interchange_eq).
obs_bridge(obs_interchangeable_by_specs, no,  identity,       yes, bridge_non_interchange_id).
obs_bridge(obs_interchangeable_by_specs, no,  value_equality, no,  bridge_non_interchange_neq).
% Duplicate receipt/record policy: yes = same value (VO), no = distinct tracked records (Entity)
obs_bridge(obs_duplicate_identity_policy, yes, identity,       no,  bridge_dup_same_val).
obs_bridge(obs_duplicate_identity_policy, yes, value_equality, yes, bridge_dup_val_eq).
obs_bridge(obs_duplicate_identity_policy, no,  identity,       yes, bridge_dup_distinct_id).

% --- Operations, Use Cases, Commands & Queries ---
obs_bridge(obs_changes_business_records,   yes, changes_state,       yes, bridge_state_yes).
obs_bridge(obs_changes_business_records,   no,  changes_state,       no,  bridge_state_no).
obs_bridge(obs_readonly_screen_or_preview, yes, changes_state,       no,  bridge_ro_no_state).
obs_bridge(obs_readonly_screen_or_preview, yes, returns_information, yes, bridge_ro_returns).
obs_bridge(obs_readonly_screen_or_preview, yes, goal_outcome,        no,  bridge_ro_not_uc_outcome).
obs_bridge(obs_readonly_screen_or_preview, no,  changes_state,       yes, bridge_non_ro_mutates).
obs_bridge(obs_human_triggers_interaction, yes, actor_initiated,     yes, bridge_actor_yes).
obs_bridge(obs_human_triggers_interaction, no,  actor_initiated,     no,  bridge_actor_no).
obs_bridge(obs_completes_business_outcome, yes, goal_outcome,        yes, bridge_outcome_yes).
obs_bridge(obs_completes_business_outcome, no,  goal_outcome,        no,  bridge_outcome_no).

% --- Business Rules, Invariants, Specifications ---
obs_bridge(obs_hard_never_allow_rule,   yes, expert_rule,        yes, bridge_prohib_rule).
obs_bridge(obs_hard_never_allow_rule,   yes, observable,         yes, bridge_prohib_inv).
obs_bridge(obs_hard_never_allow_rule,   no,  observable,         no,  bridge_not_prohib).
obs_bridge(obs_owner_signed_off_policy, yes, policy_adopted,     yes, bridge_policy_adopted).
obs_bridge(obs_owner_signed_off_policy, no,  policy_adopted,     no,  bridge_policy_rejected).
obs_bridge(obs_eligibility_matching_rule, yes, predicate,          yes, bridge_elig_pred).
obs_bridge(obs_eligibility_matching_rule, yes, separate_criterion, yes, bridge_elig_sep).
obs_bridge(obs_eligibility_matching_rule, no,  predicate,          no,  bridge_elig_no).

% --- Contexts & External Integration (fixes outbound/bidirectional ACL) ---
obs_bridge(obs_external_schema_translation, yes, connected,        yes, bridge_acl_connected).
obs_bridge(obs_external_schema_translation, yes, translation,      yes, bridge_acl_translation).
obs_bridge(obs_external_schema_translation, yes, protects_model,   yes, bridge_acl_protects).
obs_bridge(obs_external_schema_translation, yes, one_relationship, yes, bridge_acl_rel).
obs_bridge(obs_external_schema_translation, no,  translation,      no,  bridge_no_translation).

obs_bridge(obs_teams_use_word_differently, yes, shared_vocabulary, no,  bridge_homonym_no_ul).
obs_bridge(obs_teams_use_word_differently, no,  shared_vocabulary, yes, bridge_shared_vocab).

% --- Domain Events ---
obs_bridge(obs_past_business_fact, yes, happened,        yes, bridge_event_happened).
obs_bridge(obs_past_business_fact, yes, expert_interest, yes, bridge_event_interest).
obs_bridge(obs_past_business_fact, no,  happened,        no,  bridge_event_not_past).

% --- Strategic Subdomains ---
obs_bridge(obs_competitive_differentiator, yes, business_asset,     yes, bridge_core_asset).
obs_bridge(obs_competitive_differentiator, yes, project_motivation, yes, bridge_core_motiv).
obs_bridge(obs_competitive_differentiator, no,  business_asset,     no,  bridge_non_core_asset).
obs_bridge(obs_competitive_differentiator, no,  project_motivation, no,  bridge_non_core_motiv).
obs_bridge(obs_off_the_shelf_commodity,    yes, generic_model,      yes, bridge_generic_yes).
obs_bridge(obs_off_the_shelf_commodity,    no,  generic_model,      no,  bridge_generic_no).

% =============================================================================
% Bridge firing rules (hard observable facts & defeasible observable cues)
% =============================================================================

derived_fact(C, FormalP, FormalV, RuleId, Src) :-
    obs_fact(C, ObsP, ObsV, Src),
    obs_bridge(ObsP, ObsV, FormalP, FormalV, RuleId).

cue(C, FormalP, FormalV, RuleId, Src) :-
    obs_cue(C, ObsP, ObsV, Src),
    obs_bridge(ObsP, ObsV, FormalP, FormalV, RuleId).

% =============================================================================
% Cross-candidate evidence propagation (e.g., YardDesk Y06 -> Y07, C13 -> C14)
% candidate_link(SourceCand, LinkKind, TargetCand).
% LinkKind:
%   governs_boundary      — Source rule/invariant governs Target boundary candidate
%   exclusivity_for       — Source simultaneous-conflict rule proves immediate exclusivity for Target
%   root_candidate_of     — Source entity candidate is the root candidate for Target aggregate boundary
%   homonym_splits        — Two contexts using the same word differently undermine Target cross-team UL
% =============================================================================

% Proven invariant (or hard observable business rule) feeds invariant_boundary=yes into boundary candidate
derived_fact(Target, invariant_boundary, yes, xcand_invariant_boundary, Source) :-
    candidate_link(Source, governs_boundary, Target),
    ev_hard(Source, expert_rule, yes),
    ev_hard(Source, observable, yes),
    ev_hard(Source, policy_adopted, yes).

% Proven immediate exclusivity on source rule feeds Target boundary candidate
derived_fact(Target, immediate_exclusivity_required, yes, xcand_exclusivity, Source) :-
    candidate_link(Source, exclusivity_for, Target),
    ev_hard(Source, immediate_exclusivity_required, yes).

% Bidirectional Aggregate.one_root <-> Aggregate Root.root_entity link
% Within the same candidate (when evaluating both Aggregate and Aggregate Root on one candidate):
derived_fact(C, root_entity, V, sync_one_root_to_root_entity, C) :-
    ev_hard(C, one_root, V).
derived_fact(C, one_root, V, sync_root_entity_to_one_root, C) :-
    ev_hard(C, root_entity, V).

% Across linked candidates (RootCand is root_candidate_of AggCand):
derived_fact(Agg, one_root, V, xcand_root_to_agg, Root) :-
    candidate_link(Root, root_candidate_of, Agg),
    ev_hard(Root, root_entity, V).
derived_fact(Root, root_entity, V, xcand_agg_to_root, Agg) :-
    candidate_link(Root, root_candidate_of, Agg),
    ev_hard(Agg, one_root, V).

% Context homonym split signal: if two distinct contexts (setting=yes) collide on a term,
% flag a context-split recommendation linking the two contexts to the contradicted UL candidate.
context_split_recommended(CtxA, CtxB, ULCand) :-
    candidate_link(CtxA, homonym_splits, ULCand),
    candidate_link(CtxB, homonym_splits, ULCand),
    CtxA < CtxB,
    ev_hard(CtxA, setting, yes),
    ev_hard(CtxB, setting, yes),
    ev_hard(ULCand, shared_vocabulary, no).
