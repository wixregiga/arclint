% One independent hypothesis space per (candidate, concept, direction).
% Only ask for unknown formal tests. Propagate through the same implications
% as hard evidence. No holds/3 guess from a possible world counts as proof.
goal(g(C,K,D),C,K,D) :- request(C,K,D).
need(G,P,R,V) :- goal(G,_,K,_), effective_criterion(K,P,R,V), R != discuss.
{ assume(G,P,V) } :- goal(G,C,_,prove), need(G,P,_,V), not has_hard(C,P).
{ assume(G,P,W) } :- goal(G,C,_,refute), need(G,P,_,V), opp(V,W), not has_hard(C,P).
known(G,P,V) :- goal(G,C,_,_), pinned_hard(C,P,V).
known(G,P,V) :- assume(G,P,V).
known(G,Q,W) :- known(G,P,V), implies_eff(P,V,Q,W), goal(G,C,_,_), not conflict(C,Q).
:- known(G,P,yes), known(G,P,no).

% Every test and one alternative must hold. To refute, falsify a test or
% falsify every alternative. Unknown alternatives cannot count as false.
:- goal(G,_,_,prove), need(G,P,test,V), not known(G,P,V).
one_met(G) :- need(G,P,any,V), known(G,P,V).
:- goal(G,_,_,prove), need(G,_,any,_), not one_met(G).
failed(G) :- need(G,P,test,V), known(G,P,W), V != W.
failed(G) :- need(G,_,any,_), known(G,P,W) : need(G,P,any,V), opp(V,W).
:- goal(G,_,_,refute), not failed(G).

% Minimize cardinality first. Break ties by interview effort only.
#minimize { 1@2,G,P,V : assume(G,P,V) }.
:~ assume(G,P,V), ask_cost(P,N). [N@1,G,P,V]
witness(C,K,D,P,V) :- goal(G,C,K,D), assume(G,P,V).
#show witness/5.
