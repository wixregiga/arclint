% @convention Interview thresholds. These tests supplement the sourced criteria.
% A business rule can be proposed. Enforcing it as an invariant needs sign-off.
% Ask for immediate exclusivity before choosing a boundary. Require a human
% actor and a completed outcome to distinguish workflows from displays or alerts.
interview_criterion(business_rule, policy_adopted, discuss, yes).
interview_criterion(invariant, policy_adopted, test, yes).
interview_criterion(aggregate, immediate_exclusivity_required, test,    yes).
interview_criterion(use_case, actor_initiated, test, yes).
interview_criterion(use_case, goal_outcome,    test, yes).

% @convention A single candidate may be discussed as a boundary and its root.
interview_implication(one_root,    yes, root_entity, yes).
interview_implication(root_entity, yes, one_root,    yes).

implies_pred(P,V,Q,W) :- interview_implication(P,V,Q,W).

% 6. Policy Adoption Status (separates semantic fit from ratification, e.g. Y10)
% =============================================================================
adoption_status(C, proposed) :-
    candidate(C),
    policy_status_input(C, proposed, _),
    not pinned_hard(C, policy_adopted, yes),
    not pinned_hard(C, policy_adopted, no).
adoption_status(C, adopted)    :- candidate(C), pinned_hard(C, policy_adopted, yes).
adoption_status(C, rejected)   :- candidate(C), pinned_hard(C, policy_adopted, no).
adoption_status(C, conflicted) :- candidate(C), conflict(C, policy_adopted).
adoption_status(C, unconfirmed) :-
    candidate(C),
    not adoption_status(C, proposed),
    not adoption_status(C, adopted),
    not adoption_status(C, rejected),
    not adoption_status(C, conflicted).

% =============================================================================
% 7. Deferred Status (business requirement proven, design/ratification open)
% =============================================================================
hard_contradicted(C, K) :-
    candidate(C),
    effective_criterion(K, P, test, Exp),
    pinned_hard(C, P, Actual),
    Actual != Exp.

has_unpinned_test(C, K) :-
    candidate(C),
    effective_criterion(K, P, test, _),
    not has_hard(C, P).

has_unpinned_expert_test(C, K) :-
    candidate(C),
    effective_criterion(K, P, test, _),
    not has_hard(C, P),
    formal_question(P, _, domain_expert, _).

% Aggregate deferral: business invariant + immediate exclusivity proven, remaining tests belong to the developer
deferred(C, aggregate, "Business invariant and immediate exclusivity are proven; transactional boundary and root selection are deferred to the developer.") :-
    candidate(C),
    pinned_hard(C, invariant_boundary, yes),
    pinned_hard(C, immediate_exclusivity_required, yes),
    not hard_contradicted(C, aggregate),
    not concept_conflict(C, aggregate),
    has_unpinned_test(C, aggregate),
    not has_unpinned_expert_test(C, aggregate).

% Aggregate Root deferral (on same candidate or linked root candidate):
deferred(C, aggregate_root, "Boundary exclusivity is proven; Aggregate Root designation is deferred to the developer.") :-
    deferral_boundary(C,C),
    not hard_contradicted(C, aggregate_root),
    not concept_conflict(C, aggregate_root),
    not has_hard(C, root_entity).

deferred(Root, aggregate_root, "Linked Aggregate boundary exclusivity is proven; Aggregate Root designation is deferred to the developer.") :-
    deferral_boundary(Root,Agg), Root != Agg,
    not hard_contradicted(Root, aggregate_root),
    not concept_conflict(Root, aggregate_root),
    not has_hard(Root, root_entity).

% Invariant policy-ratification deferral (e.g. Y10):
deferred(C, invariant, "Business rule subject matter is established, but policy is Proposed and awaits owner ratification before enforcing as an Invariant.") :-
    candidate(C),
    pinned_hard(C, expert_rule, yes),
    adoption_status(C, proposed),
    not hard_contradicted(C, invariant),
    not concept_conflict(C, invariant).

% =============================================================================
% 8. Contextual Contrary Reasons (fixes Matrix!F70) & DAG Role Annotations
% =============================================================================
command_returns_reason(C, "It combines a change and a result under strict command-query separation.") :-
    candidate(C), pinned_hard(C, returns_information, yes), pinned_hard(C, changes_state, yes).
command_returns_reason(C, "Pure read returning a result without changing state; classify as Query instead of Command.") :-
    candidate(C), pinned_hard(C, returns_information, yes), pinned_hard(C, changes_state, no).
command_returns_reason(C, "Returns information to the caller; strict Commands do not return a value (state change is unconfirmed; consider Query).") :-
    candidate(C), pinned_hard(C, returns_information, yes), not has_hard(C, changes_state).

contrary_reason(C, command, returns_information, Msg) :-
    command_returns_reason(C, Msg).
contrary_reason(C, K, P, Msg) :-
    candidate(C),
    effective_criterion(K, P, test, Exp),
    pinned_hard(C, P, Actual),
    Actual != Exp,
    contrary_msg(K, P, Msg),
    (K, P) != (command, returns_information).
contrary_reason(C, K, P, Msg) :-
    candidate(C),
    requirement(K, Owner, P, test, Exp),
    pinned_hard(C, P, Actual),
    Actual != Exp,
    contrary_msg(Owner, P, Msg),
    not contrary_msg(K, P, _),
    (K, P) != (command, returns_information).

% 3. Defeasible cues (retracted cleanly if contradicted by hard evidence or cues)
% =============================================================================
cue_conflict(C, P) :- cue(C, P, yes, _, _), cue(C, P, no, _, _).

% A cue is blocked if it (or anything it transitively implies) contradicts hard evidence
cue_blocked(C, P, V) :-
    cue(C, P, V, _, _),
    pinned_hard(C, P, V2),
    V != V2.
cue_blocked(C, P, V) :-
    cue(C, P, V, _, _),
    implies_tr(P, V, P2, V2),
    pinned_hard(C, P2, V3),
    V2 != V3.
% Or if two cues transitively contradict each other
cue_blocked(C, P1, V1) :-
    cue(C, P1, V1, _, _),
    implies_tr(P1, V1, P2, V2),
    cue(C, P2, V3, _, _),
    V2 != V3.

active_cue(C, P, V, RuleId) :-
    cue(C, P, V, RuleId, _),
    not has_hard(C, P),
    not cue_conflict(C, P),
    not cue_blocked(C, P, V).

cue_retracted(C, P, V, RuleId) :-
    cue(C, P, V, RuleId, _),
    not active_cue(C, P, V, RuleId).

% Propagate active cues only when use_cues is active
ev_cued(C, P, V)   :- use_cues, active_cue(C, P, V, _).
ev_cued(C, P2, V2) :- use_cues, ev_cued(C, P1, V1), implies_eff(P1, V1, P2, V2).
cued_conflict(C, P) :- ev_cued(C, P, yes), ev_cued(C, P, no).

pinned(C, P, V) :- pinned_hard(C, P, V).
pinned(C, P, V) :-
    use_cues,
    ev_cued(C, P, V),
    not has_hard(C, P),
    not cued_conflict(C, P),
    not conflict(C, P).
has_pinned(C, P) :- pinned(C, P, _).

% =============================================================================

% @convention An explicit owner decision carries the same weight as sign-off.
derived_fact(C,policy_adopted,yes,owner,S) :- policy_status_input(C,adopted,S).
derived_fact(C,policy_adopted,no,owner,S) :- policy_status_input(C,rejected,S).
deferral_boundary(C,C) :- deferred(C,aggregate,_).
deferral_boundary(C,A) :- scoped_link(C,root_candidate_of,A), deferred(A,aggregate,_).
