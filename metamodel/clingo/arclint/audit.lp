arclint_valid_role(test; any; discuss).
arclint_valid_space(problem_space; solution_space).
arclint_valid_section(top; none; contexts; relations; entities; value_objects; invariants; assertions; specifications; aggregates; events; services; questions).
arclint_valid_verification(text; fetched; carried).
arclint_valid_evaluator(""; "loader"; "domain"; "planned").
arclint_valid_severity("error"; "warning").
arclint_valid_tier(1; 2; 3).

arclint_issue(missing_model_header) :- #count { N : arclint_model(N, _, _) } != 1.
arclint_issue(block_not_canonical_or_only(T)) :- arclint_block(_, T, _, _, _, _, _), not concept(T, _, _, _, _), not arclint_only_block(T).
arclint_issue(only_block_is_canonical(T)) :- arclint_only_block(T), concept(T, _, _, _, _).
arclint_issue(canonical_concept_unaccounted(K)) :- concept(K, _, _, _, _), not arclint_block(_, K, _, _, _, _, _), not arclint_kind(context_relation, _, K, _), not arclint_unrecorded_concept(K).
arclint_issue(canonical_concept_double_mapped(K)) :- concept(K, _, _, _, _), arclint_block(_, K, _, _, _, _, _), arclint_kind(context_relation, _, K, _).
arclint_issue(canonical_concept_double_mapped(K)) :- concept(K, _, _, _, _), arclint_block(_, K, _, _, _, _, _), arclint_unrecorded_concept(K).
arclint_issue(canonical_concept_double_mapped(K)) :- concept(K, _, _, _, _), arclint_kind(context_relation, _, K, _), arclint_unrecorded_concept(K).
arclint_issue(unrecorded_concept_missing_canonical(K)) :- arclint_unrecorded_concept(K), not concept(K, _, _, _, _).
arclint_issue(relation_kind_not_canonical(K)) :- arclint_kind(context_relation, _, K, _), not concept(K, _, _, _, _).
arclint_issue(relation_kind_not_specializing(K)) :- arclint_kind(context_relation, _, K, _), not specializes(K, context_relation).
arclint_issue(concept_target_cardinality(K)) :- concept(K, _, _, _, _), #count { Kind, Name : arclint_concept_target(K, Kind, Name) } != 1.
arclint_issue(canonical_work_unmapped(W)) :- work(W, _, _, _, _, _), not arclint_work(_, W, _, _, _, _, _, _, _, _, _), not arclint_work_alias(W, _), not arclint_canonical_work_unmapped(W).
arclint_issue(work_alias_target_missing(W, T)) :- arclint_work_alias(W, T), not arclint_work(_, T, _, _, _, _, _, _, _, _, _).
arclint_issue(citation_unknown_work(Target, W)) :- arclint_citation(Target, _, W, _, _, _, _, _), not arclint_work(_, W, _, _, _, _, _, _, _, _, _).
arclint_issue(work_invalid_tier(W, T)) :- arclint_work(_, W, _, _, _, _, _, _, _, T, _), not arclint_valid_tier(T).
arclint_issue(work_invalid_verification(W, V)) :- arclint_work(_, W, _, _, _, _, _, _, _, _, V), not arclint_valid_verification(V).
arclint_issue(block_unknown_phase(T, P)) :- arclint_block(_, T, _, P, _, _, _), not arclint_phase(_, P, _, _).
arclint_issue(block_invalid_section(T, S)) :- arclint_block(_, T, _, _, _, S, _), not arclint_valid_section(S).
arclint_issue(invariant_unknown_block(T, ID)) :- arclint_invariant(T, _, ID, _, _, _, _), not arclint_block(_, T, _, _, _, _, _).
arclint_issue(invariant_invalid_evaluator(ID, By)) :- arclint_invariant(_, _, ID, _, By, _, _), not arclint_valid_evaluator(By).
arclint_issue(invariant_invalid_severity(ID, S)) :- arclint_invariant(_, _, ID, _, _, _, S), not arclint_valid_severity(S).
arclint_issue(invariant_unknown_fact(ID, F)) :- arclint_invariant_fact(ID, _, F), not arclint_fact(_, F, _).
arclint_issue(invariant_unknown_milestone(ID, M)) :- arclint_invariant(_, _, ID, _, _, M, _), M != "", not arclint_milestone(_, M, _).
arclint_issue(invariant_milestone_not_unlocked(ID, M)) :- arclint_invariant(_, _, ID, _, _, M, _), M != "", not arclint_milestone_unlock(M, _, ID).
arclint_issue(milestone_unlocks_unknown(M, ID)) :- arclint_milestone_unlock(M, _, ID), not arclint_invariant(_, _, ID, _, _, M, _).
arclint_issue(declined_collides_with_invariant(ID)) :- arclint_declined(_, ID, _, _, _), arclint_invariant(_, _, ID, _, _, _, _).
arclint_issue(alias_target_not_canonical(A, C)) :- arclint_concept_alias(A, C), not concept(C, _, _, _, _).
arclint_issue(claim_chooser_not_canonical(K)) :- arclint_claim_chooser(_, K), not concept(K, _, _, _, _).
arclint_issue(define_order_unknown_term(T)) :- arclint_define_order(_, T), not arclint_block(_, T, _, _, _, _, _).
arclint_issue(invalid_criterion_role(K, P, R)) :- effective_criterion(K, P, R, _), not arclint_valid_role(R).
arclint_issue(question_missing_turn_order(P, A)) :- formal_question(P, _, A, _), not turn_order(A, _).
arclint_issue(question_invalid_space(P, S)) :- space(P, S), not arclint_valid_space(S).
arclint_issue(question_missing_space(P)) :- formal_question(P, _, _, _), not space(P, _).
arclint_issue(duplicate_work_key(W)) :- arclint_work(S1, W, _, _, _, _, _, _, _, _, _), arclint_work(S2, W, _, _, _, _, _, _, _, _, _), S1 != S2.
arclint_issue(duplicate_block_term(T)) :- arclint_block(S1, T, _, _, _, _, _), arclint_block(S2, T, _, _, _, _, _), S1 != S2.
arclint_issue(duplicate_invariant_id(ID)) :- arclint_invariant(T1, S1, ID, _, _, _, _), arclint_invariant(T2, S2, ID, _, _, _, _), (T1, S1) != (T2, S2).
arclint_issue(duplicate_declined_id(ID)) :- arclint_declined(S1, ID, _, _, _), arclint_declined(S2, ID, _, _, _), S1 != S2.
