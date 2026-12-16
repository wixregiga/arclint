% @convention Operational interview parameters projected into the catalog.
% Canonical concept criteria and implications live strictly in canonical/.
convention(boundary, status, "Defer Aggregate and root design when the canonical invariant and immediate exclusivity are established and only developer design questions remain.").
convention(context, propagation, "Transfer canonical boundary, exclusivity, and sole-root evidence unless both contexts are known and differ. Homonym reports compare distinct contexts.").
convention(cues, evidence, "A defeasible cue can make an open role Plausible until stronger evidence retracts it.").
convention(ranking, ordering, "Prefer questions that settle a role, then participant order and cost-adjusted gain. Route deferred boundary design to developers.").
convention(command_result, explanation, "Report a mixed change and result only when both are confirmed. A pure read points to Query.").

% @convention Relative costs and quarter-point weights are local interview
% heuristics. The authors do not prescribe numerical turn priorities.
turn_order(domain_expert, 0). turn_order(team, 1). turn_order(developer, 2).
weight(minimax, 8). weight(expected, 4). weight(split, 6). weight(progress, 1).
ask_cost(P, N) :- formal_question(P, _, _, N).
provenance(ask_cost(P), convention, ranking) :- ask_cost(P, _).
provenance(turn_order(A), convention, ranking) :- turn_order(A, _).
provenance(weight(K), convention, ranking) :- weight(K, _).
