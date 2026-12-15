% @convention These explanations and parameters are projected into the catalog.
convention(ratification, status, "A proposal can be a Business Rule. An Invariant requires owner adoption. A proposal with an established business rule is Deferred.").
convention(boundary, status, "Defer Aggregate and root design when the invariant and immediate exclusivity are established and only design questions remain.").
convention(workflow, test, "Require a person initiating a use case and a completed business outcome. A passive screen or an automatic alert alone fails.").
convention(context, propagation, "Transfer boundary, exclusivity and root evidence unless both contexts are known and differ. Homonym reports compare contexts.").
convention(root_sync, propagation, "Synchronize root designation and single-root evidence for a candidate or a linked root and boundary.").
convention(observable, evidence, "Translate observations through the listed bridges. A cue can make an open role Plausible until stronger evidence retracts it.").
convention(ranking, ordering, "Prefer questions that settle a role, then participant order and cost-adjusted gain. Route deferred boundary design to developers.").
convention(command_result, explanation, "Report a mixed change and result only when both are confirmed. A pure read points to Query.").
gate_basis(policy_adopted,ratification).
gate_basis(immediate_exclusivity_required,boundary).
gate_basis(actor_initiated,workflow).
gate_basis(goal_outcome,workflow).
provenance(criterion(K,P,R,V),convention,B) :- interview_criterion(K,P,R,V), gate_basis(P,B).
provenance(implies_pred(P,V,Q,W),convention,root_sync) :- interview_implication(P,V,Q,W).
provenance(bridge(Id),convention,observable) :- obs_bridge(_,_,_,_,Id).

% @convention Relative costs and quarter-point weights are local interview
% heuristics. The authors do not prescribe numerical turn priorities.
turn_order(domain_expert,0). turn_order(team,1). turn_order(developer,2).
weight(minimax,8). weight(expected,4). weight(split,6). weight(ratify,6). weight(progress,1).
ask_cost(P,N) :- formal_question(P,_,_,N).
ask_cost(P,N) :- obs_question(P,_,_,N).
provenance(ask_cost(P),convention,ranking) :- ask_cost(P,_).
provenance(turn_order(A),convention,ranking) :- turn_order(A,_).
provenance(weight(K),convention,ranking) :- weight(K,_).
