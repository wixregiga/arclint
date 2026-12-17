% =============================================================================
% ArcLint DDD Classifier: Cross-Candidate Evidence Propagation Links
% =============================================================================

#defined candidate_link/3.
#defined local_all/3.
#defined local_clean/3.
#defined local_conflict/2.
#defined stage2_all/3.
#defined stage2_conflict/2.
#defined stage2_concept_conflict/2.
#defined pinned_hard/3.

% candidate_link(SourceCand, LinkKind, TargetCand).
% LinkKind:
%   governs_boundary     : Source canonical invariant governs Target aggregate boundary
%   exclusivity_for      : Source immediate-exclusivity rule proves immediate exclusivity for Target
%   root_candidate_of    : Source entity candidate is a candidate root for Target aggregate boundary
%   homonym_splits       : Two contexts using the same word differently undermine Target cross-team UL

% @convention A missing context permits unscoped links. Homonym reports
% intentionally compare different contexts and bypass this gate.
#defined candidate_context/2.
different_context(A, B) :- candidate_link(A, _, B), candidate_context(A, X), candidate_context(B, Y), X != Y.
scoped_link(A, L, B) :- candidate_link(A, L, B), not different_context(A, B).

% Evans 2015 p. 16: "Choose one entity to be the root of each aggregate"
sole_root_candidate(Root, Agg) :-
    scoped_link(Root, root_candidate_of, Agg),
    #count { R : scoped_link(R, root_candidate_of, Agg) } = 1.

% @convention A transfer requires every listed canonical input. The same inputs
% are the edges used by the justification graph.
transfer_input(xcand_invariant_boundary, yes, expert_rule, yes).
transfer_input(xcand_invariant_boundary, yes, observable, yes).
transfer_input(xcand_exclusivity, yes, immediate_exclusivity_required, yes).
transfer_input(xcand_root_to_agg, yes, root_entity, yes).
transfer_input(xcand_agg_to_root, no, one_root, no).
transfer_input(xcand_agg_to_root, yes, cluster, yes).
transfer_input(xcand_agg_to_root, yes, invariant_boundary, yes).
transfer_input(xcand_agg_to_root, yes, immediate_exclusivity_required, yes).
transfer_input(xcand_agg_to_root, yes, atomic_change, yes).
transfer_input(xcand_agg_to_root, yes, one_root, yes).

transfer_rule(governs_boundary, forward, invariant_boundary, xcand_invariant_boundary).
transfer_rule(exclusivity_for, forward, immediate_exclusivity_required, xcand_exclusivity).
transfer_rule(root_candidate_of, forward, one_root, xcand_root_to_agg).
transfer_rule(root_candidate_of, reverse, root_entity, xcand_agg_to_root).
transfer(A, B, P, R) :- scoped_link(A, L, B), transfer_rule(L, forward, P, R).
transfer(B, A, P, R) :- scoped_link(A, L, B), transfer_rule(L, reverse, P, R).
provenance(transfer(R), convention, context) :- transfer_rule(_, _, _, R).

% Stratum 2a: upstream transfers and negative root refutation (gated on conflict-free local inputs)
stage2_transfer(A, B, P, R) :- transfer(A, B, P, R), R != xcand_agg_to_root.
stage2_derived(B, Q, W, R, A) :-
    stage2_transfer(A, B, Q, R),
    transfer_input(R, W, _, _),
    local_clean(A, P, V) : transfer_input(R, W, P, V);
    not local_conflict(A, P) : transfer_input(R, W, P, _).
stage2_derived(B, root_entity, no, xcand_agg_to_root, A) :-
    transfer(A, B, root_entity, xcand_agg_to_root),
    local_clean(A, one_root, no),
    not local_conflict(A, one_root).

% Stratum 2b: positive Agg -> Root designation ONLY when Agg is fully proven,
% conflict-free, and Root is the sole linked root candidate for Agg.
derived_fact(B, Q, W, R, A) :- stage2_derived(B, Q, W, R, A).
derived_fact(B, root_entity, yes, xcand_agg_to_root, A) :-
    transfer(A, B, root_entity, xcand_agg_to_root),
    sole_root_candidate(B, A),
    not local_all(B, root_entity, yes),
    not stage2_concept_conflict(A, aggregate),
    stage2_all(A, P, V) : transfer_input(xcand_agg_to_root, yes, P, V);
    not stage2_conflict(A, P) : transfer_input(xcand_agg_to_root, yes, P, _).

% Context homonym split signal: if two distinct contexts (setting=yes or model_boundary=yes)
% collide on a term whose shared_vocabulary is refuted, flag a context-split recommendation.
context_split_recommended(CtxA, CtxB, ULCand) :-
    candidate_link(CtxA, homonym_splits, ULCand),
    candidate_link(CtxB, homonym_splits, ULCand),
    CtxA < CtxB,
    pinned_hard(CtxA, setting, yes),
    pinned_hard(CtxB, setting, yes),
    pinned_hard(ULCand, shared_vocabulary, no).
