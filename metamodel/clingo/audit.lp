% =============================================================================
% ArcLint DDD Classifier — Metamodel Self-Audit Queries
% =============================================================================
% Used by the audit runner to formally prove:
%   1. Every concept is satisfiable (at least one conflict-free world supports it).
%   2. No conflict-free world simultaneously supports two incompatible concepts.
%   3. Every specializes(Sub, Super) edge is logically entailed in all worlds.
%   4. Every formal predicate in any criterion is reachable via a question/bridge,
%      every concept has at least one test criterion and citation, and specializes is acyclic.
%   5. Under empty evidence, every concept is strictly Open (neither Supported nor Contradicted).

% Structural audit checks (evaluated on metamodel facts directly)
used_pred(P) :- effective_criterion(_, P, _, _).
reachable_pred(P) :- formal_question(P, _, _, _).
reachable_pred(P) :- obs_bridge(_, _, P, _, _).
unreachable_pred(P) :- used_pred(P), not reachable_pred(P).

concept_missing_test(K) :-
    concept(K, _, _, _, _, _),
    not effective_criterion(K, _, test, _).

concept_missing_citation(K) :-
    concept(K, _, _, _, _, _),
    not citation(K, _, _, _, _, _).

criterion_missing_citation(K, P) :-
    criterion(K, P, _, _),
    not citation(K, P, _, _, _, _).

specializes_cycle(K) :- specializes_tr(K, K).

obs_bridge_missing_question(ObsP) :-
    obs_bridge(ObsP, _, _, _, _),
    not obs_question(ObsP, _, _, _).

obs_bridge_unknown_formal(P) :-
    obs_bridge(_, _, P, _, _),
    not formal_question(P, _, _, _).

#show unreachable_pred/1.
#show concept_missing_test/1.
#show concept_missing_citation/1.
#show criterion_missing_citation/2.
#show specializes_cycle/1.
#show obs_bridge_missing_question/1.
#show obs_bridge_unknown_formal/1.
