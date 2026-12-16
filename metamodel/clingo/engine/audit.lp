% =============================================================================
% ArcLint DDD Classifier: Metamodel Self-Audit Queries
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
    concept(K, _, _, _, _),
    not effective_criterion(K, _, test, _).

concept_missing_citation(K) :-
    concept(K, _, _, _, _),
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

% @audit Canonical module vocabulary is closed. Interview gates never belong here.
allowed(("concept",5);("criterion",4);("citation",6);("paraphrase",6);("work",6);("provenance",3)).
allowed(("specializes",2);("incompatible",2);("can_realize",2);("can_contain",2);("can_cause",2)).
allowed(("implies_pred",4)).
issue(leak(F,S)) :- canonical_use(F,S), not allowed(S).
issue(overlap(K,P)) :- criterion(K,P,_,_), interview_criterion(K,P,_,_).


edge(specializes(A,B),A,B) :- specializes(A,B).
edge(incompatible(A,B),A,B) :- incompatible(A,B).
edge(can_realize(A,B),A,B) :- can_realize(A,B).
edge(can_contain(A,B),A,B) :- can_contain(A,B).
edge(can_cause(A,B),A,B) :- can_cause(A,B).
canonical(concept(K)) :- concept(K,_,_,_,_).
canonical(criterion(K,P,R,V)) :- criterion(K,P,R,V).
canonical(I) :- edge(I,_,_).
canonical(implies_pred(P,V,Q,W)) :- implies_pred(P,V,Q,W), not interview_implication(P,V,Q,W).
read_tier("Tier 1 · read";"Tier 2 · read";"Primary · read").
verbatim_cited(K,P) :-
    citation(K,P,W,S,_,T), not paraphrase(K,P,W,S,_,T),
    work(W,_,_,_,D,_), read_tier(D), S != "", T != "".
cited(K,P) :- verbatim_cited(K,P).
issue(paraphrase_only(K,P)) :- criterion(K,P,_,_), not verbatim_cited(K,P), paraphrase(K,P,_,_,_,_).
issue(carried_only(K,P)) :- criterion(K,P,_,_), not verbatim_cited(K,P), citation(K,P,W,_,_,_), work(W,_,_,_,"Tier 1 · carried",_).
grounded(passage(K,P)) :- cited(K,P).
grounded(pair(A,B)) :- edge(_,A,B), canonical(concept(A)), canonical(concept(B)),
    provenance(concept(A),_,passage(A,P)), cited(A,P),
    provenance(concept(B),_,passage(B,Q)), cited(B,Q).
source_kind(quoted;inferred).
sourced(I) :- provenance(I,T,B), source_kind(T), grounded(B).
issue(uncited(I)) :- canonical(I), not sourced(I).
issue(wrong_passage(K,P)) :- criterion(K,P,R,V), not provenance(criterion(K,P,R,V),_,passage(K,P)).
issue(wrong_endpoints(I)) :- edge(I,A,B), not provenance(I,_,pair(A,B)).
issue(bad_tag(I,T,B)) :- canonical(I), provenance(I,T,B), not source_kind(T).
issue(bad_basis(I,B)) :- canonical(I), provenance(I,_,B), not grounded(B).
issue(unknown_work(W)) :- citation(_,_,W,_,_,_), not work(W,_,_,_,_,_).
issue(unknown_convention(I,B)) :- provenance(I,convention,B), not convention(B,_,_).
issue(missing_gate(K,P)) :- interview_criterion(K,P,R,V), not provenance(criterion(K,P,R,V),convention,_).
issue(bad_count) :- #count { K : concept(K,_,_,_,_) } != 38.
issue(unknown_owner(K)) :- effective_criterion(K,_,_,_), not concept(K,_,_,_,_).
issue(missing_endpoint(I)) :- edge(I,A,_), not canonical(concept(A)).
issue(missing_endpoint(I)) :- edge(I,_,B), not canonical(concept(B)).
issue(bad_question(P)) :- ask_cost(P,_), #count { A : participant(P,A), turn_order(A,_) } != 1.
issue(bad_space(P)) :- ask_cost(P,_), #count { S : space(P,S), dimension(S) } != 1.
dimension(problem_space;solution_space).
issue(untagged(P)) :- ask_cost(P,_), not provenance(participant(P),_,_).
issue(uncited_participant(P)) :- provenance(participant(P),quoted,B), not grounded(B).
issue(bad_cost(P)) :- ask_cost(P,N), N <= 0.
issue(unpriced(P)) :- ask_cost(P,_), not provenance(ask_cost(P),convention,ranking).
issue(bad_weight(K)) :- weight(K,_), not provenance(weight(K),convention,ranking).
issue(bad_turn(A)) :- turn_order(A,_), not provenance(turn_order(A),convention,ranking).
issue(ambiguous_bridge(Id)) :- obs_bridge(O,V,P,W,Id), obs_bridge(A,B,C,D,Id), (O,V,P,W) != (A,B,C,D).
#show issue/1.

% Search for counterexamples only in proof mode. A missing counterexample
% proves the universal statement after the separate satisfiability check.
#defined prove/1.
bad(A,B) :- prove(incompatibility), incompatible_sym(A,B), supported_in_world(audit,A), supported_in_world(audit,B).
bad(A,B) :- prove(specialization), specializes(A,B), supported_in_world(audit,A), not supported_in_world(audit,B).
:- prove(_), not bad(_,_).
#show bad/2.

% Every formal item has one meaning, including the class of an alternative.
valid_role(test;any;discuss).
issue(invalid_role(K,P,R)) :- effective_criterion(K,P,R,_), not valid_role(R).
issue(invalid_value(K,P,V)) :- effective_criterion(K,P,_,V), not opp(V,_).
issue(ambiguous_origin(I)) :- provenance(I,T,B), provenance(I,U,C), (T,B) != (U,C).
issue(bad_concept_basis(K)) :- canonical(concept(K)), not provenance(concept(K),_,passage(K,_)).
issue(missing_prompt(P)) :- used_pred(P), not formal_question(P,_,_,_).
issue(missing_bridge(O)) :- obs_question(O,_,_,_), not obs_bridge(O,_,_,_,_).
issue(missing_speaker(P)) :- ask_cost(P,_), participant(P,A), A != team, A != developer, A != domain_expert.
issue(missing_dimension(P)) :- ask_cost(P,_), not provenance(space(P),_,_).
issue(duplicate_cost(P)) :- ask_cost(P,N), ask_cost(P,M), N != M.
issue(invalid_dimension(P,S)) :- space(P,S), not dimension(S).
issue(bad_implication(P,Q)) :- implies_pred(P,_,Q,_), not formal_question(P,_,_,_).
issue(bad_implication(P,Q)) :- implies_pred(P,_,Q,_), not formal_question(Q,_,_,_).
contains_tr(A,B) :- can_contain(A,B).
contains_tr(A,C) :- contains_tr(A,B), can_contain(B,C).
issue(containment_cycle(K)) :- contains_tr(K,K).

% Check both necessity and sufficiency over every completion, independently
% of the role assignments in the criteria table.
contract :- holds(audit,explicit_guarantee,yes), holds(audit,operation_guarantee,yes).
contract :- holds(audit,explicit_guarantee,yes), holds(audit,observable,yes).
bad(assertion,missing) :- prove(contract), contract, not supported_in_world(audit,assertion).
bad(assertion,spurious) :- prove(contract), not contract, supported_in_world(audit,assertion).
bad(invariant,operation_only) :- prove(contract), holds(audit,observable,no), supported_in_world(audit,invariant).
