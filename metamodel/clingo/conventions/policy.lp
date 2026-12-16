% =============================================================================
% ArcLint DDD Classifier: Interview Deferral, Explanations & Defeasible Cues
% =============================================================================
% Canonical criteria and implications live exclusively in canonical/.
% This file never adds non-canonical criteria or alters canonical Supported /
% Contradicted verdicts.

% =============================================================================
% 1. Deferred Status (canonical business requirements proven, design open)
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

% Aggregate deferral: canonical business invariant + immediate exclusivity proven;
% remaining transactional boundary and root choices belong to the developer.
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
    deferral_boundary(C, C),
    not hard_contradicted(C, aggregate_root),
    not concept_conflict(C, aggregate_root),
    not has_hard(C, root_entity).

deferred(Root, aggregate_root, "Linked Aggregate boundary exclusivity is proven; Aggregate Root designation is deferred to the developer.") :-
    deferral_boundary(Root, Agg), Root != Agg,
    not hard_contradicted(Root, aggregate_root),
    not concept_conflict(Root, aggregate_root),
    not has_hard(Root, root_entity).

deferral_boundary(C, C) :- deferred(C, aggregate, _).
deferral_boundary(C, A) :- scoped_link(C, root_candidate_of, A), deferred(A, aggregate, _).

% =============================================================================
% 2. Contextual Contrary Reasons (fixes Matrix!F70)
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

% =============================================================================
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
