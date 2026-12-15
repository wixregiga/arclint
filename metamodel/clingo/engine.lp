% =============================================================================
% ArcLint DDD Classifier — Open-World, Defeasible, Conflict-Safe ASP Engine
% =============================================================================
%
% Usage modes:
%   1. Strict cautious: clingo --enum-mode=cautious sources.lp metamodel.lp questions.lp bridges.lp relations.lp engine.lp <case.lp>
%   2. Strict brave:    clingo --enum-mode=brave    sources.lp metamodel.lp questions.lp bridges.lp relations.lp engine.lp <case.lp>
%   3. Defeasible cued: add `use_cues.` and run with --enum-mode=cautious
%
% Optional inputs (supplied by caller/case file):
%   candidate(C).
%   direct_fact(C, Pred, yes|no, Source).
%   obs_fact(C, ObsPred, yes|no, Source).
%   cue(C, Pred, yes|no, RuleId, Source).
%   obs_cue(C, ObsPred, yes|no, RuleId, Source).
%   policy_status_input(C, proposed, Source).
%   candidate_link(SourceCand, LinkKind, TargetCand).
%   use_cues.

% Silence Clingo warnings when optional input predicates are absent in a case
#defined direct_fact/4.
#defined obs_fact/4.
#defined cue/5.
#defined obs_cue/4.
#defined policy_status_input/3.
#defined candidate_link/3.
#defined use_cues/0.
#defined focus_concept/2.

% =============================================================================
% 1. Transitive closure of predicate implications (including contrapositives)
% =============================================================================
implies_tr(P1, V1, P2, V2) :- implies_eff(P1, V1, P2, V2).
implies_tr(P1, V1, P3, V3) :- implies_eff(P1, V1, P2, V2), implies_tr(P2, V2, P3, V3).

% All formal predicates in the universe
pred(P) :- effective_criterion(_, P, _, _).
pred(P) :- implies_eff(P, _, _, _).
pred(P) :- implies_eff(_, _, P, _).

% =============================================================================
% 2. Hard evidence collection, propagation & explicit conflict detection
% =============================================================================
ev_raw(C, P, V, direct(Src))          :- direct_fact(C, P, V, Src).
ev_raw(C, P, V, derived(RuleId, Src)) :- derived_fact(C, P, V, RuleId, Src).

ev_hard(C, P, V)  :- ev_raw(C, P, V, _).
ev_hard(C, P2, V2) :- ev_hard(C, P1, V1), implies_eff(P1, V1, P2, V2).

% Explicit conflict/2 — NEVER silently collapses to UNSAT!
conflict(C, P) :- ev_hard(C, P, yes), ev_hard(C, P, no).

pinned_hard(C, P, V) :- ev_hard(C, P, V), not conflict(C, P).
has_hard(C, P)       :- ev_hard(C, P, _).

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

% =============================================================================
% 4. Open-world consistent world exploration via choice rules
% =============================================================================
holds(C, P, V) :- pinned(C, P, V).

1 { holds(C, P, yes); holds(C, P, no) } 1 :-
    candidate(C), pred(P), not has_pinned(C, P).

% Consistent worlds respect ontology implications on all non-conflicted predicates
:- holds(C, P1, V1), implies_eff(P1, V1, P2, V2), not holds(C, P2, V2),
   not conflict(C, P1), not conflict(C, P2).

% =============================================================================
% 5. Concept evaluation per consistent world
% =============================================================================
test_failed(C, K, P) :-
    candidate(C),
    effective_criterion(K, P, test, Exp),
    holds(C, P, Actual),
    Actual != Exp.

concept_conflict(C, K) :-
    candidate(C),
    effective_criterion(K, P, test, _),
    conflict(C, P).

contradicted_in_world(C, K) :-
    candidate(C), concept(K, _, _, _, _, _),
    test_failed(C, K, _),
    not concept_conflict(C, K).

supported_in_world(C, K) :-
    candidate(C), concept(K, _, _, _, _, _),
    not test_failed(C, K, _),
    not concept_conflict(C, K).

% Advisory Discuss flags (never contradict a concept)
discuss_review(C, K, P) :-
    candidate(C),
    effective_criterion(K, P, discuss, Exp),
    pinned_hard(C, P, Actual),
    Actual != Exp.

% =============================================================================
% 6. Policy Adoption Status (separates semantic fit from ratification, e.g. Y10)
% =============================================================================
adoption_status(C, proposed) :-
    candidate(C),
    policy_status_input(C, proposed, _),
    not pinned_hard(C, policy_adopted, yes),
    not pinned_hard(C, policy_adopted, no).
adoption_status(C, adopted)  :- candidate(C), pinned_hard(C, policy_adopted, yes).
adoption_status(C, rejected) :- candidate(C), pinned_hard(C, policy_adopted, no).
adoption_status(C, unconfirmed) :-
    candidate(C),
    not adoption_status(C, proposed),
    not adoption_status(C, adopted),
    not adoption_status(C, rejected).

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

has_unpinned_pm_test(C, K) :-
    candidate(C),
    effective_criterion(K, P, test, _),
    not has_hard(C, P),
    formal_question(P, _, pm, _).

% Aggregate deferral: business invariant + immediate exclusivity proven, remaining tests are architect/developer
deferred(C, aggregate, "Business invariant and immediate exclusivity are proven; transactional boundary and root selection are deferred to architect/developer.") :-
    candidate(C),
    pinned_hard(C, invariant_boundary, yes),
    pinned_hard(C, immediate_exclusivity_required, yes),
    not hard_contradicted(C, aggregate),
    not concept_conflict(C, aggregate),
    has_unpinned_test(C, aggregate),
    not has_unpinned_pm_test(C, aggregate).

% Aggregate Root deferral (on same candidate or linked root candidate):
deferred(C, aggregate_root, "Boundary exclusivity is proven; Aggregate Root designation is deferred to architect/developer.") :-
    deferred(C, aggregate, _),
    not hard_contradicted(C, aggregate_root),
    not concept_conflict(C, aggregate_root),
    not has_hard(C, root_entity).

deferred(Root, aggregate_root, "Linked Aggregate boundary exclusivity is proven; Aggregate Root designation is deferred to architect/developer.") :-
    candidate_link(Root, root_candidate_of, Agg),
    deferred(Agg, aggregate, _),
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
command_returns_reason(C, "Returns information to the caller; strict Commands do not return a value (state change is unconfirmed—consider Query).") :-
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

% Typed DAG role annotations on simultaneously supported concepts
active_realization(C, Realizer, Target) :-
    can_realize(Realizer, Target),
    supported_in_world(C, Realizer),
    supported_in_world(C, Target).

active_specialization(C, Sub, Super) :-
    specializes(Sub, Super),
    supported_in_world(C, Sub),
    supported_in_world(C, Super).

% =============================================================================
% 9. Output projection
% =============================================================================
#show supported_in_world/2.
#show contradicted_in_world/2.
#show concept_conflict/2.
#show conflict/2.
#show deferred/3.
#show adoption_status/2.
#show discuss_review/3.
#show contrary_reason/4.
#show active_cue/4.
#show cue_retracted/4.
#show derived_fact/5.
#show active_realization/3.
#show active_specialization/3.
#show context_split_recommended/3.
