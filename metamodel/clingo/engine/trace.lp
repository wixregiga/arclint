% A verdict depends on its effective criteria. Follow only real evidence,
% never an arbitrary completion of an unknown answer. Set semantics terminate
% even when implication or root synchronization cycles exist.
trace(C,K,C,P,V) :- focus_concept(C,K), effective_criterion(K,P,_,_), ev_hard(C,P,V).
trace(C,K,C,P,V) :- focus_concept(C,K), effective_criterion(K,P,_,_), ev_cued(C,P,V).
trace(C,K,A,P,V) :- trace(C,K,B,Q,W), step(B,Q,W,_,A,P,V).
reason(C,K,B,Q,W,R,A,P,V) :- trace(C,K,B,Q,W), step(B,Q,W,R,A,P,V).
origin(C,K,A,P,V,R,S) :- trace(C,K,A,P,V), leaf(A,P,V,R,S).

step(C,Q,W,implication,C,P,V) :- ev_hard(C,P,V), implies_eff(P,V,Q,W).
step(C,Q,W,implication,C,P,V) :- ev_cued(C,P,V), implies_eff(P,V,Q,W).
leaf(C,P,V,direct,S) :- direct_fact(C,P,V,S).
leaf(C,P,V,R,S) :- use_cues, active_cue(C,P,V,R), cue(C,P,V,R,S), not obs_bridge(_,_,_,_,R).
step(C,P,V,R,C,O,X) :- obs_bridge(O,X,P,V,R), obs_fact(C,O,X,_).
leaf(C,O,X,observation,S) :- obs_fact(C,O,X,S).
step(C,P,V,R,C,O,X) :- use_cues, active_cue(C,P,V,R), obs_bridge(O,X,P,V,R), obs_cue(C,O,X,_).
leaf(C,O,X,cue,S) :- obs_cue(C,O,X,S).
step(B,Q,W,R,A,P,V) :- derived_fact(B,Q,W,R,A), transfer_input(R,W,P,V).

#show origin/7.
#show reason/9.
#show ev_hard/3.

% A root can be deferred because of evidence on a different candidate.
trace(C,aggregate_root,A,P,V) :- focus_concept(C,aggregate_root), deferred(C,aggregate_root,_),
    deferral_boundary(C,A), effective_criterion(aggregate,P,test,_), pinned_hard(A,P,V).
origin(C,K,C,policy_status,proposed,proposal,S) :- focus_concept(C,K), effective_criterion(K,policy_adopted,_,_),
    adoption_status(C,proposed), policy_status_input(C,proposed,S).
leaf(C,policy_adopted,V,owner,S) :- derived_fact(C,policy_adopted,V,owner,S).

% Show the link from a verdict to its expected and actual answers, including
% inherited requirements, unknown answers and conflicting testimony.
answer(C,P,V) :- pinned_hard(C,P,V).
answer(C,P,conflict) :- conflict(C,P).
answer(C,P,unknown) :- focus_concept(C,K), effective_criterion(K,P,_,_), not has_hard(C,P).
test_result(C,K,P,R,V,A) :- focus_concept(C,K), effective_criterion(K,P,R,V), answer(C,P,A).
#show test_result/6.
