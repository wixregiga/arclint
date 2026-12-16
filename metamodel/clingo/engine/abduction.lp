% One independent hypothesis space per (candidate, concept, direction).
% Only asks for unknown canonical test/any predicates. Propagates through the
% same canonical implications as hard evidence. Never requires engine.lp's
% exponential open-world holds/3 choice rule.
%
% Modes:
%   default            minimize cardinality (@2), break ties by ask_cost (@1)
%   enumerate_all.     minimize cardinality only so --opt-mode=optN returns
%                      every cardinality-minimal witness set (sorted by cost in Python)

#defined enumerate_all/0.
#defined pinned_hard/3.
#defined conflict/2.
#defined concept_conflict/2.
#defined deferred/3.
#defined focus_concept/2.
#defined reviewing/2.
#defined certain/2.
#defined impossible/2.
#defined possible/2.
#defined with_cues/2.
#defined request/3.

has_hard_abduct(C, P) :- pinned_hard(C, P, _).
has_hard_abduct(C, P) :- conflict(C, P).

goal(g(C, K, D), C, K, D) :- request(C, K, D).
need(G, P, R, V) :- goal(G, _, K, _), effective_criterion(K, P, R, V), R != discuss.

% Candidate assumptions: unknown canonical test/any predicates
cand_assume(G, P, V) :- goal(G, C, _, prove), need(G, P, _, V), not has_hard_abduct(C, P).
cand_assume(G, P, W) :- goal(G, C, _, refute), need(G, P, _, V), opp(V, W), not has_hard_abduct(C, P).

{ assume(G, P, V) } :- cand_assume(G, P, V).
known(G, P, V) :- goal(G, C, _, _), pinned_hard(C, P, V).
known(G, P, V) :- assume(G, P, V).
known(G, Q, W) :- known(G, P, V), implies_eff(P, V, Q, W), goal(G, C, _, _), not conflict(C, Q).
:- known(G, P, yes), known(G, P, no).

% Every test and one alternative must hold. To refute, falsify a test or
% falsify every alternative. Unknown alternatives cannot count as false.
:- goal(G, _, _, prove), need(G, P, test, V), not known(G, P, V).
one_met(G) :- need(G, P, any, V), known(G, P, V).
:- goal(G, _, _, prove), need(G, _, any, _), not one_met(G).
failed(G) :- need(G, P, test, V), known(G, P, W), V != W.
failed(G) :- need(G, _, any, _), known(G, P, W) : need(G, P, any, V), opp(V, W).
:- goal(G, _, _, refute), not failed(G).

% Minimize cardinality first; break ties by interview effort unless enumerating all optimal sets.
#minimize { 1@2, G, P, V : assume(G, P, V) }.
:~ not enumerate_all, assume(G, P, V), ask_cost(P, N). [N@1, G, P, V]

witness(C, K, D, P, V) :- goal(G, C, K, D), assume(G, P, V).
#project witness/5.
#show witness/5.
