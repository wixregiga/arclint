% =============================================================================
% ArcLint DDD Classifier: Cross-Candidate Evidence Propagation Links
% =============================================================================

#defined candidate_link/3.
#defined ev_hard/3.

% candidate_link(SourceCand, LinkKind, TargetCand).
% LinkKind:
%   governs_boundary     : Source cross-object invariant governs Target boundary candidate
%   exclusivity_for      : Source immediate-exclusivity rule proves immediate exclusivity for Target
%   root_candidate_of    : Source entity candidate is the root candidate for Target aggregate boundary
%   homonym_splits       : Two contexts using the same word differently undermine Target cross-team UL

% @convention A missing context permits legacy links. Homonym reports
% intentionally compare different contexts and bypass this gate.
#defined candidate_context/2.
different_context(A,B) :- candidate_link(A,_,B), candidate_context(A,X), candidate_context(B,Y), X != Y.
scoped_link(A,L,B) :- candidate_link(A,L,B), not different_context(A,B).

% @convention A transfer requires every listed input. The same inputs
% are the edges used by the justification graph.
transfer_input(xcand_invariant_boundary,yes,expert_rule,yes).
transfer_input(xcand_invariant_boundary,yes,observable,yes).
transfer_input(xcand_invariant_boundary,yes,policy_adopted,yes).
transfer_input(xcand_exclusivity,yes,immediate_exclusivity_required,yes).
transfer_input(xcand_root_to_agg,V,root_entity,V) :- opp(V,_).
transfer_input(xcand_agg_to_root,V,one_root,V) :- opp(V,_).

transfer_rule(governs_boundary,forward,invariant_boundary,xcand_invariant_boundary).
transfer_rule(exclusivity_for,forward,immediate_exclusivity_required,xcand_exclusivity).
transfer_rule(root_candidate_of,forward,one_root,xcand_root_to_agg).
transfer_rule(root_candidate_of,reverse,root_entity,xcand_agg_to_root).
transfer(A,B,P,R) :- scoped_link(A,L,B), transfer_rule(L,forward,P,R).
transfer(B,A,P,R) :- scoped_link(A,L,B), transfer_rule(L,reverse,P,R).
provenance(transfer(R),convention,context) :- transfer_rule(_,_,_,R).

derived_fact(B,Q,W,R,A) :- transfer(A,B,Q,R), transfer_input(R,W,_,_),
    ev_hard(A,P,V) : transfer_input(R,W,P,V).

% Context homonym split signal: if two distinct contexts (setting=yes) collide on a term,
% flag a context-split recommendation linking the two contexts to the contradicted UL candidate.
context_split_recommended(CtxA, CtxB, ULCand) :-
    candidate_link(CtxA, homonym_splits, ULCand),
    candidate_link(CtxB, homonym_splits, ULCand),
    CtxA < CtxB,
    ev_hard(CtxA, setting, yes),
    ev_hard(CtxB, setting, yes),
    ev_hard(ULCand, shared_vocabulary, no).
