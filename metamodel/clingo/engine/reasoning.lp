% Closure over the five relationship fields and their predicate consequences.
specializes_tr(A, B) :- specializes(A, B).
specializes_tr(A, C) :- specializes(A, B), specializes_tr(B, C).

% Preserve ownership of a test inherited through the specialization DAG.
requirement(K,K,P,R,V) :- criterion(K,P,R,V).
requirement(K,K,P,R,V) :- interview_criterion(K,P,R,V).
requirement(K,A,P,test,V) :- specializes_tr(K,A), criterion(A,P,test,V).
effective_criterion(K,P,R,V) :- requirement(K,_,P,R,V).

incompatible_sym(A, B) :- incompatible(A, B).
incompatible_sym(B, A) :- incompatible(A, B).

% Contrapositive closure: (P1=V1 -> P2=V2) entails (P2!=V2 -> P1!=V1)
opp(yes, no).
opp(no, yes).
implies_eff(P1, V1, P2, V2) :- implies_pred(P1, V1, P2, V2).
implies_eff(P2, NV2, P1, NV1) :- implies_pred(P1, V1, P2, V2), opp(V1, NV1), opp(V2, NV2).
