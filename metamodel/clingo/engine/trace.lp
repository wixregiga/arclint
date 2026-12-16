% Well-founded, cycle-free back-tracing over real evidence (never open-world guesses).
% Each hard or cued fact receives the earliest derivation depth at which it is reached:
%   depth 0   direct quote, observable bridge from a quote, owner decision, or cue leaf
%   depth N+1 implication or cross-candidate transfer from facts already reached at depth N
% Retaining only edges entering a fact at its first_level guarantees every trace is
% strictly acyclic even when implications are bidirectional (one_root <-> root_entity).

#const max_trace_depth = 16.
trace_depth(0..max_trace_depth).

% Leaf facts (depth 0)
leaf(C,P,V,direct,S) :- direct_fact(C,P,V,S).
leaf(C,O,X,observation,S) :- obs_fact(C,O,X,S).
leaf(C,P,V,owner,S) :- derived_fact(C,P,V,owner,S).
leaf(C,P,V,R,S) :- use_cues, active_cue(C,P,V,R), cue(C,P,V,R,S), not obs_bridge(_,_,_,_,R).
leaf(C,O,X,cue,S) :- use_cues, obs_cue(C,O,X,S).

% Direct bridge steps (level 0 -> level 1 for derived formal predicate)
raw_bridge(C,P,V,R,O,X) :- obs_bridge(O,X,P,V,R), obs_fact(C,O,X,_).
raw_cue_bridge(C,P,V,R,O,X) :- use_cues, active_cue(C,P,V,R), obs_bridge(O,X,P,V,R), obs_cue(C,O,X,_).

% Level-indexed reachability for hard evidence
reached(C,P,V,0) :- direct_fact(C,P,V,_).
reached(C,P,V,0) :- derived_fact(C,P,V,owner,_).
reached(C,O,X,0) :- obs_fact(C,O,X,_).
reached(C,P,V,1) :- raw_bridge(C,P,V,_,O,X), reached(C,O,X,0).
reached(C,P,V,N+1) :- reached(C,P,V,N), trace_depth(N+1).
reached(C,Q,W,N+1) :-
    reached(C,P,V,N), implies_eff(P,V,Q,W), ev_hard(C,Q,W), trace_depth(N+1).
reached(B,Q,W,N+1) :-
    derived_fact(B,Q,W,R,A), transfer_input(R,W,_,_),
    reached(A,P,V,N) : transfer_input(R,W,P,V);
    trace_depth(N), trace_depth(N+1).

first_level(C,P,V,N) :- reached(C,P,V,N), not reached(C,P,V,N-1).
unjustified(C,P,V) :- ev_hard(C,P,V), not reached(C,P,V,max_trace_depth).

% Level-indexed reachability for defeasible cues (when use_cues is active)
creached(C,P,V,0) :- use_cues, active_cue(C,P,V,R), cue(C,P,V,R,_), not obs_bridge(_,_,_,_,R).
creached(C,O,X,0) :- use_cues, obs_cue(C,O,X,_).
creached(C,P,V,1) :- raw_cue_bridge(C,P,V,_,O,X), creached(C,O,X,0).
creached(C,P,V,N+1) :- creached(C,P,V,N), trace_depth(N+1).
creached(C,Q,W,N+1) :-
    creached(C,P,V,N), implies_eff(P,V,Q,W), ev_cued(C,Q,W), trace_depth(N+1).

cfirst_level(C,P,V,N) :- creached(C,P,V,N), not creached(C,P,V,N-1).

% Strictly acyclic derivation edges (only enter target at its first_level > 0)
step(C,P,V,R,C,O,X) :-
    first_level(C,P,V,1), raw_bridge(C,P,V,R,O,X), reached(C,O,X,0).
step(C,Q,W,implication,C,P,V) :-
    first_level(C,Q,W,N), N > 0, implies_eff(P,V,Q,W), reached(C,P,V,N-1).
step(B,Q,W,R,A,P,V) :-
    first_level(B,Q,W,N), N > 0, derived_fact(B,Q,W,R,A),
    transfer_input(R,W,P,V),
    reached(A,TP,TV,N-1) : transfer_input(R,W,TP,TV).

step(C,P,V,R,C,O,X) :-
    cfirst_level(C,P,V,1), not has_hard(C,P), raw_cue_bridge(C,P,V,R,O,X), creached(C,O,X,0).
step(C,Q,W,implication,C,P,V) :-
    cfirst_level(C,Q,W,N), N > 0, not has_hard(C,Q), implies_eff(P,V,Q,W), creached(C,P,V,N-1).

% Walk backward from each focused concept's criteria along strictly acyclic edges
trace(C,K,C,P,V) :- focus_concept(C,K), effective_criterion(K,P,_,_), ev_hard(C,P,V).
trace(C,K,C,P,V) :- focus_concept(C,K), effective_criterion(K,P,_,_), ev_cued(C,P,V).
trace(C,K,A,P,V) :- trace(C,K,B,Q,W), step(B,Q,W,_,A,P,V).
reason(C,K,B,Q,W,R,A,P,V) :- trace(C,K,B,Q,W), step(B,Q,W,R,A,P,V).
origin(C,K,A,P,V,R,S) :- trace(C,K,A,P,V), leaf(A,P,V,R,S).

% A root can be deferred because of evidence on a different candidate.
trace(C,aggregate_root,A,P,V) :- focus_concept(C,aggregate_root), deferred(C,aggregate_root,_),
    deferral_boundary(C,A), effective_criterion(aggregate,P,test,_), pinned_hard(A,P,V).
origin(C,K,C,policy_status,proposed,proposal,S) :- focus_concept(C,K), effective_criterion(K,policy_adopted,_,_),
    adoption_status(C,proposed), policy_status_input(C,proposed,S).

% Show the link from a verdict to its expected and actual answers, including
% inherited requirements, unknown answers and conflicting testimony.
answer(C,P,V) :- pinned_hard(C,P,V).
answer(C,P,conflict) :- conflict(C,P).
answer(C,P,unknown) :- focus_concept(C,K), effective_criterion(K,P,_,_), not has_hard(C,P).
test_result(C,K,P,R,V,A) :- focus_concept(C,K), effective_criterion(K,P,R,V), answer(C,P,A).

#show origin/7.
#show reason/9.
#show ev_hard/3.
#show test_result/6.
#show unjustified/3.
