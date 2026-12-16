% @convention Reconcile the three solver passes only after enumeration.
% A plausible interpretation must remain possible without cues.
settled(C,K,"Conflict") :- reviewing(C,K), concept_conflict(C,K).
settled(C,K,"Supported") :- certain(C,K).
settled(C,K,"Contradicted") :- impossible(C,K).
verdict(C,K,S) :- settled(C,K,S).
pending(C,K) :- reviewing(C,K), not settled(C,K,_).
verdict(C,K,"Deferred") :- pending(C,K), deferred(C,K,_).
plausible(C,K) :- possible(C,K), with_cues(C,K).
verdict(C,K,"Plausible") :- pending(C,K), not deferred(C,K,_), plausible(C,K).
verdict(C,K,"Open") :- pending(C,K), not deferred(C,K,_), not plausible(C,K).
#defined custom_request/0.
request(C,K,D) :- pending(C,K), focus_concept(C,K), direction(D), not custom_request.
direction(prove;refute).
