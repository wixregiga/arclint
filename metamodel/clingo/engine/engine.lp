% =============================================================================
% ArcLint DDD Classifier: Open-World, Defeasible, Conflict-Safe ASP Engine
% =============================================================================
%
% Optional inputs (supplied by caller/case file):
%   candidate(C).
%   direct_fact(C, Pred, yes|no, Source).
%   cue(C, Pred, yes|no, RuleId, Source).
%   policy_status_input(C, proposed|adopted|rejected, Source).
%   candidate_link(SourceCand, LinkKind, TargetCand).
%   use_cues.

% Silence Clingo warnings when optional input predicates are absent in a case
#defined direct_fact/4.
#defined cue/5.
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

% Explicit conflict/2: NEVER silently collapses to UNSAT!
conflict(C, P) :- ev_hard(C, P, yes), ev_hard(C, P, no).

pinned_hard(C, P, V) :- ev_hard(C, P, V), not conflict(C, P).
has_hard(C, P)       :- ev_hard(C, P, _).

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

% All test criteria and at least one alternative when a concept offers alternatives.
alternative_met(C, K) :- effective_criterion(K, P, any, V), holds(C, P, V).
test_failed(C, K, alternatives) :- candidate(C), effective_criterion(K, _, any, _), not alternative_met(C, K).
concept_conflict(C, K) :- effective_criterion(K, P, any, _), conflict(C, P).

concept_conflict(C, K) :-
    candidate(C),
    effective_criterion(K, P, test, _),
    conflict(C, P).

contradicted_in_world(C, K) :-
    candidate(C), concept(K, _, _, _, _),
    test_failed(C, K, _),
    not concept_conflict(C, K).

supported_in_world(C, K) :-
    candidate(C), concept(K, _, _, _, _),
    not test_failed(C, K, _),
    not concept_conflict(C, K).

% Advisory Discuss flags (never contradict a concept, but surface conflicts too)
discuss_review(C, K, P) :-
    candidate(C),
    effective_criterion(K, P, discuss, Exp),
    pinned_hard(C, P, Actual),
    Actual != Exp.
discuss_review(C, K, P) :-
    candidate(C),
    effective_criterion(K, P, discuss, _),
    conflict(C, P).

% =============================================================================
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
