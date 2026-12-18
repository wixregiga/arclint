arclint_valid_role(test; any; discuss).
arclint_valid_space(problem_space; solution_space).
arclint_valid_section(top; none; contexts; relations; entities; value_objects; invariants; assertions; specifications; aggregates; events; services; use_cases; questions).
arclint_valid_evaluator("loader"; "domain").
arclint_valid_severity("error"; "warning").
arclint_valid_fact("file_tree"; "imports"; "declarations"; "calls"; "resolved_calls"; "field_types").

arclint_issue(block_not_canonical_or_structural(T)) :- arclint_block(_, T, _, _), not concept(T, _, _, _, _), not arclint_structural_block(T, _, _).
arclint_issue(structural_block_is_canonical(T)) :- arclint_structural_block(T, _, _), concept(T, _, _, _, _).
arclint_issue(canonical_concept_unaccounted(K)) :- concept(K, _, _, _, _), not arclint_block(_, K, _, _), not specializes(K, context_relation), not arclint_unrecorded_concept(K).
arclint_issue(canonical_concept_double_mapped(K)) :- concept(K, _, _, _, _), arclint_block(_, K, _, _), specializes(K, context_relation).
arclint_issue(canonical_concept_double_mapped(K)) :- concept(K, _, _, _, _), arclint_block(_, K, _, _), arclint_unrecorded_concept(K).
arclint_issue(canonical_concept_double_mapped(K)) :- concept(K, _, _, _, _), specializes(K, context_relation), arclint_unrecorded_concept(K).
arclint_issue(unrecorded_concept_missing_canonical(K)) :- arclint_unrecorded_concept(K), not concept(K, _, _, _, _).
arclint_issue(relation_kind_missing_order(K)) :- specializes(K, context_relation), not arclint_relation_kind_order(_, K).
arclint_issue(relation_kind_order_not_specializing(K)) :- arclint_relation_kind_order(_, K), not specializes(K, context_relation).
arclint_issue(concept_target_cardinality(K)) :- concept(K, _, _, _, _), #count { Kind, Name : arclint_concept_target(K, Kind, Name) } != 1.
arclint_issue(citation_unknown_work(Target, W)) :- arclint_citation(Target, _, W, _, _, _, _, _), not work(W, _, _, _, _, _).
arclint_issue(block_invalid_section(T, S)) :- arclint_block(_, T, S, _), not arclint_valid_section(S).
arclint_issue(invariant_unknown_block(T, ID)) :- arclint_invariant(T, _, ID, _, _, _), not arclint_block(_, T, _, _).
arclint_issue(invariant_invalid_evaluator(ID, By)) :- arclint_invariant(_, _, ID, _, By, _), not arclint_valid_evaluator(By).
arclint_issue(invariant_invalid_severity(ID, S)) :- arclint_invariant(_, _, ID, _, _, S), not arclint_valid_severity(S).
arclint_issue(invariant_unknown_fact(ID, F)) :- arclint_invariant_fact(ID, _, F), not arclint_valid_fact(F).
arclint_issue(declined_collides_with_invariant(ID)) :- arclint_declined(_, ID, _, _, _), arclint_invariant(_, _, ID, _, _, _).
arclint_issue(alias_target_not_canonical(A, C)) :- arclint_concept_alias(A, C), not concept(C, _, _, _, _).
arclint_issue(claim_chooser_not_canonical(K)) :- arclint_claim_chooser(_, K), not concept(K, _, _, _, _).
arclint_issue(define_order_unknown_term(T)) :- arclint_define_order(_, T), not arclint_block(_, T, _, _).
arclint_issue(invalid_criterion_role(K, P, R)) :- effective_criterion(K, P, R, _), not arclint_valid_role(R).
arclint_issue(question_missing_turn_order(P, A)) :- formal_question(P, _, A, _), not turn_order(A, _).
arclint_issue(question_invalid_space(P, S)) :- space(P, S), not arclint_valid_space(S).
arclint_issue(question_missing_space(P)) :- formal_question(P, _, _, _), not space(P, _).
arclint_issue(duplicate_block_term(T)) :- arclint_block(S1, T, _, _), arclint_block(S2, T, _, _), S1 != S2.
arclint_issue(duplicate_invariant_id(ID)) :- arclint_invariant(T1, S1, ID, _, _, _), arclint_invariant(T2, S2, ID, _, _, _), (T1, S1) != (T2, S2).
arclint_issue(duplicate_declined_id(ID)) :- arclint_declined(S1, ID, _, _, _), arclint_declined(S2, ID, _, _, _), S1 != S2.
