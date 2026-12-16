% @source All concept descriptions and test formulations are interpretations.
% passage(K,P) selects citation/6, including explicitly marked paraphrases.
% pair(A,B) grounds an inferred relationship in both endpoint definitions.
% No inference here claims the authors wrote this taxonomy or test matrix.


provenance(concept(domain),inferred,passage(domain,subject_area)).
provenance(criterion(domain,subject_area,test,yes),inferred,passage(domain,subject_area)).

provenance(concept(model),inferred,passage(model,abstraction)).
provenance(criterion(model,abstraction,test,yes),inferred,passage(model,abstraction)).
provenance(criterion(model,solves_problem,test,yes),inferred,passage(model,solves_problem)).

provenance(concept(ubiquitous_language),inferred,passage(ubiquitous_language,model_language)).
provenance(criterion(ubiquitous_language,model_language,test,yes),inferred,passage(ubiquitous_language,model_language)).
provenance(criterion(ubiquitous_language,shared_vocabulary,test,yes),inferred,passage(ubiquitous_language,shared_vocabulary)).
provenance(criterion(ubiquitous_language,speech_and_code,discuss,yes),inferred,passage(ubiquitous_language,speech_and_code)).

provenance(concept(context),inferred,passage(context,setting)).
provenance(criterion(context,setting,test,yes),inferred,passage(context,setting)).

provenance(concept(bounded_context),inferred,passage(bounded_context,model_boundary)).
provenance(criterion(bounded_context,model_boundary,test,yes),inferred,passage(bounded_context,model_boundary)).
provenance(criterion(bounded_context,consistent_terms,discuss,yes),inferred,passage(bounded_context,consistent_terms)).

provenance(concept(context_map),inferred,passage(context_map,models_in_play)).
provenance(criterion(context_map,models_in_play,test,yes),inferred,passage(context_map,models_in_play)).
provenance(criterion(context_map,map_contacts,test,yes),inferred,passage(context_map,map_contacts)).
provenance(criterion(context_map,current_terrain,discuss,yes),inferred,passage(context_map,current_terrain)).

provenance(concept(context_relation),inferred,passage(context_relation,one_relationship)).
provenance(criterion(context_relation,one_relationship,test,yes),inferred,passage(context_relation,one_relationship)).

provenance(concept(partnership),inferred,passage(partnership,shared_success)).
provenance(criterion(partnership,shared_success,test,yes),inferred,passage(partnership,shared_success)).
provenance(criterion(partnership,joint_planning,discuss,yes),inferred,passage(partnership,joint_planning)).

provenance(concept(shared_kernel),inferred,passage(shared_kernel,shared_subset)).
provenance(criterion(shared_kernel,shared_subset,test,yes),inferred,passage(shared_kernel,shared_subset)).
provenance(criterion(shared_kernel,consultation,discuss,yes),inferred,passage(shared_kernel,consultation)).

provenance(concept(customer_supplier),inferred,passage(customer_supplier,priorities)).
provenance(criterion(customer_supplier,priorities,test,yes),inferred,passage(customer_supplier,priorities)).
provenance(criterion(customer_supplier,customer_role,discuss,yes),inferred,passage(customer_supplier,customer_role)).

provenance(concept(conformist),inferred,passage(conformist,adopts_model)).
provenance(criterion(conformist,adopts_model,test,yes),inferred,passage(conformist,adopts_model)).
provenance(criterion(conformist,translation,test,no),inferred,passage(conformist,translation)).

provenance(concept(anticorruption_layer),inferred,passage(anticorruption_layer,translation)).
provenance(criterion(anticorruption_layer,translation,test,yes),inferred,passage(anticorruption_layer,translation)).
provenance(criterion(anticorruption_layer,protects_model,test,yes),inferred,passage(anticorruption_layer,protects_model)).

provenance(concept(open_host_service),inferred,passage(open_host_service,open_protocol)).
provenance(criterion(open_host_service,open_protocol,test,yes),inferred,passage(open_host_service,open_protocol)).

provenance(concept(published_language),inferred,passage(published_language,shared_language)).
provenance(criterion(published_language,shared_language,test,yes),inferred,passage(published_language,shared_language)).
provenance(criterion(published_language,exchange,discuss,yes),inferred,passage(published_language,exchange)).

provenance(concept(separate_ways),inferred,passage(separate_ways,connected)).
provenance(criterion(separate_ways,connected,test,no),inferred,passage(separate_ways,connected)).

provenance(concept(core_domain),inferred,passage(core_domain,business_asset)).
provenance(criterion(core_domain,business_asset,test,yes),inferred,passage(core_domain,business_asset)).
provenance(criterion(core_domain,distilled,discuss,yes),inferred,passage(core_domain,distilled)).

provenance(concept(generic_subdomain),inferred,passage(generic_subdomain,project_motivation)).
provenance(criterion(generic_subdomain,project_motivation,test,no),inferred,passage(generic_subdomain,project_motivation)).
provenance(criterion(generic_subdomain,generic_model,test,yes),inferred,passage(generic_subdomain,generic_model)).

provenance(concept(supporting_subdomain),inferred,passage(supporting_subdomain,project_motivation)).
provenance(criterion(supporting_subdomain,project_motivation,test,no),inferred,passage(supporting_subdomain,project_motivation)).
provenance(criterion(supporting_subdomain,generic_model,test,no),inferred,passage(supporting_subdomain,generic_model)).
provenance(criterion(supporting_subdomain,supports_core,discuss,yes),inferred,passage(supporting_subdomain,supports_core)).

provenance(concept(big_ball_of_mud),inferred,passage(big_ball_of_mud,mixed_models)).
provenance(criterion(big_ball_of_mud,mixed_models,test,yes),inferred,passage(big_ball_of_mud,mixed_models)).
provenance(criterion(big_ball_of_mud,containment,discuss,yes),inferred,passage(big_ball_of_mud,containment)).

provenance(concept(domain_isolation),inferred,passage(domain_isolation,outside_dependency)).
provenance(criterion(domain_isolation,outside_dependency,test,no),inferred,passage(domain_isolation,outside_dependency)).

provenance(concept(layered_architecture),inferred,passage(layered_architecture,partition)).
provenance(criterion(layered_architecture,partition,test,yes),inferred,passage(layered_architecture,partition)).
provenance(criterion(layered_architecture,cohesive,test,yes),inferred,passage(layered_architecture,cohesive)).
provenance(criterion(layered_architecture,downward,test,yes),inferred,passage(layered_architecture,downward)).

provenance(concept(module),inferred,passage(module,concept_group)).
provenance(criterion(module,concept_group,test,yes),inferred,passage(module,concept_group)).
provenance(criterion(module,domain_name,discuss,yes),inferred,passage(module,domain_name)).
provenance(criterion(module,independent_reasoning,discuss,yes),inferred,passage(module,independent_reasoning)).

provenance(concept(entity),inferred,passage(entity,identity)).
provenance(criterion(entity,identity,test,yes),inferred,passage(entity,identity)).
provenance(criterion(entity,continuity,test,yes),inferred,passage(entity,continuity)).

provenance(concept(value_object),inferred,passage(value_object,identity)).
provenance(criterion(value_object,identity,test,no),inferred,passage(value_object,identity)).
provenance(criterion(value_object,value_equality,test,yes),inferred,passage(value_object,value_equality)).
provenance(criterion(value_object,characteristic,discuss,yes),inferred,passage(value_object,characteristic)).
provenance(criterion(value_object,immutable,discuss,yes),inferred,passage(value_object,immutable)).

provenance(concept(business_rule),inferred,passage(business_rule,expert_rule)).
provenance(criterion(business_rule,expert_rule,test,yes),inferred,passage(business_rule,expert_rule)).

provenance(concept(invariant),inferred,passage(invariant,observable)).
provenance(criterion(invariant,observable,test,yes),inferred,passage(invariant,observable)).

provenance(concept(assertion),inferred,passage(assertion,explicit_guarantee)).
provenance(criterion(assertion,explicit_guarantee,test,yes),inferred,passage(assertion,explicit_guarantee)).
provenance(criterion(assertion,operation_guarantee,any,yes),inferred,passage(assertion,operation_guarantee)).
provenance(criterion(assertion,observable,any,yes),inferred,passage(assertion,observable)).

provenance(concept(specification),inferred,passage(specification,predicate)).
provenance(criterion(specification,predicate,test,yes),inferred,passage(specification,predicate)).
provenance(criterion(specification,separate_criterion,test,yes),inferred,passage(specification,separate_criterion)).

provenance(concept(aggregate),inferred,passage(aggregate,cluster)).
provenance(criterion(aggregate,cluster,test,yes),inferred,passage(aggregate,cluster)).
provenance(criterion(aggregate,invariant_boundary,test,yes),inferred,passage(aggregate,invariant_boundary)).
provenance(criterion(aggregate,immediate_exclusivity_required,test,yes),inferred,passage(aggregate,immediate_exclusivity_required)).
provenance(criterion(aggregate,atomic_change,test,yes),inferred,passage(aggregate,atomic_change)).
provenance(criterion(aggregate,one_root,test,yes),inferred,passage(aggregate,one_root)).
provenance(criterion(aggregate,enforcement,discuss,yes),inferred,passage(aggregate,enforcement)).

provenance(concept(aggregate_root),inferred,passage(aggregate_root,root_entity)).
provenance(criterion(aggregate_root,root_entity,test,yes),inferred,passage(aggregate_root,root_entity)).
provenance(criterion(aggregate_root,temporary_reference,discuss,yes),inferred,passage(aggregate_root,temporary_reference)).

provenance(concept(repository),inferred,passage(repository,root_access)).
provenance(criterion(repository,root_access,test,yes),inferred,passage(repository,root_access)).
provenance(criterion(repository,collection,test,yes),inferred,passage(repository,collection)).
provenance(criterion(repository,storage_hidden,discuss,yes),inferred,passage(repository,storage_hidden)).

provenance(concept(factory),inferred,passage(factory,creation_encapsulated)).
provenance(criterion(factory,creation_encapsulated,test,yes),inferred,passage(factory,creation_encapsulated)).
provenance(criterion(factory,valid_creation,test,yes),inferred,passage(factory,valid_creation)).

provenance(concept(command),inferred,passage(command,changes_state)).
provenance(criterion(command,changes_state,test,yes),inferred,passage(command,changes_state)).
provenance(criterion(command,returns_information,test,no),inferred,passage(command,returns_information)).

provenance(concept(query),inferred,passage(query,changes_state)).
provenance(criterion(query,changes_state,test,no),inferred,passage(query,changes_state)).
provenance(criterion(query,returns_information,test,yes),inferred,passage(query,returns_information)).

provenance(concept(domain_event),inferred,passage(domain_event,happened)).
provenance(criterion(domain_event,happened,test,yes),inferred,passage(domain_event,happened)).
provenance(criterion(domain_event,expert_interest,test,yes),inferred,passage(domain_event,expert_interest)).

provenance(concept(use_case),inferred,passage(use_case,user_goal)).
provenance(criterion(use_case,user_goal,test,yes),inferred,passage(use_case,user_goal)).

provenance(concept(application_service),inferred,passage(application_service,use_case_flow)).
provenance(criterion(application_service,use_case_flow,test,yes),inferred,passage(application_service,use_case_flow)).
provenance(criterion(application_service,business_decision,test,no),inferred,passage(application_service,business_decision)).
provenance(criterion(application_service,delegation,test,yes),inferred,passage(application_service,delegation)).

provenance(concept(domain_service),inferred,passage(domain_service,standalone)).
provenance(criterion(domain_service,standalone,test,yes),inferred,passage(domain_service,standalone)).
provenance(criterion(domain_service,natural_owner,test,no),inferred,passage(domain_service,natural_owner)).
provenance(criterion(domain_service,business_decision,discuss,yes),inferred,passage(domain_service,business_decision)).
provenance(specializes(invariant,business_rule),inferred,pair(invariant,business_rule)).
provenance(specializes(aggregate_root,entity),inferred,pair(aggregate_root,entity)).
provenance(specializes(bounded_context,context),inferred,pair(bounded_context,context)).
provenance(specializes(partnership,context_relation),inferred,pair(partnership,context_relation)).
provenance(specializes(shared_kernel,context_relation),inferred,pair(shared_kernel,context_relation)).
provenance(specializes(customer_supplier,context_relation),inferred,pair(customer_supplier,context_relation)).
provenance(specializes(conformist,context_relation),inferred,pair(conformist,context_relation)).
provenance(specializes(anticorruption_layer,context_relation),inferred,pair(anticorruption_layer,context_relation)).
provenance(specializes(open_host_service,context_relation),inferred,pair(open_host_service,context_relation)).
provenance(specializes(published_language,context_relation),inferred,pair(published_language,context_relation)).
provenance(specializes(separate_ways,context_relation),inferred,pair(separate_ways,context_relation)).
provenance(specializes(core_domain,domain),inferred,pair(core_domain,domain)).
provenance(specializes(generic_subdomain,domain),inferred,pair(generic_subdomain,domain)).
provenance(specializes(supporting_subdomain,domain),inferred,pair(supporting_subdomain,domain)).
provenance(incompatible(entity,value_object),inferred,pair(entity,value_object)).
provenance(incompatible(command,query),inferred,pair(command,query)).
provenance(incompatible(conformist,anticorruption_layer),inferred,pair(conformist,anticorruption_layer)).
provenance(incompatible(separate_ways,partnership),inferred,pair(separate_ways,partnership)).
provenance(incompatible(separate_ways,shared_kernel),inferred,pair(separate_ways,shared_kernel)).
provenance(incompatible(separate_ways,customer_supplier),inferred,pair(separate_ways,customer_supplier)).
provenance(incompatible(separate_ways,conformist),inferred,pair(separate_ways,conformist)).
provenance(incompatible(separate_ways,anticorruption_layer),inferred,pair(separate_ways,anticorruption_layer)).
provenance(incompatible(separate_ways,open_host_service),inferred,pair(separate_ways,open_host_service)).
provenance(incompatible(separate_ways,published_language),inferred,pair(separate_ways,published_language)).
provenance(incompatible(core_domain,generic_subdomain),inferred,pair(core_domain,generic_subdomain)).
provenance(incompatible(core_domain,supporting_subdomain),inferred,pair(core_domain,supporting_subdomain)).
provenance(incompatible(generic_subdomain,supporting_subdomain),inferred,pair(generic_subdomain,supporting_subdomain)).
provenance(incompatible(domain_event,command),inferred,pair(domain_event,command)).
provenance(incompatible(domain_event,query),inferred,pair(domain_event,query)).
provenance(incompatible(domain_event,use_case),inferred,pair(domain_event,use_case)).
provenance(incompatible(domain_event,application_service),inferred,pair(domain_event,application_service)).
provenance(incompatible(domain_event,domain_service),inferred,pair(domain_event,domain_service)).
provenance(incompatible(aggregate,value_object),inferred,pair(aggregate,value_object)).
provenance(incompatible(application_service,domain_service),inferred,pair(application_service,domain_service)).
provenance(can_realize(specification,invariant),inferred,pair(specification,invariant)).
provenance(can_realize(specification,business_rule),inferred,pair(specification,business_rule)).
provenance(can_realize(assertion,invariant),inferred,pair(assertion,invariant)).
provenance(can_realize(assertion,business_rule),inferred,pair(assertion,business_rule)).
provenance(can_realize(application_service,use_case),inferred,pair(application_service,use_case)).
provenance(can_realize(command,use_case),inferred,pair(command,use_case)).
provenance(can_realize(query,use_case),inferred,pair(query,use_case)).
provenance(can_realize(factory,aggregate),inferred,pair(factory,aggregate)).
provenance(can_realize(repository,aggregate),inferred,pair(repository,aggregate)).
provenance(can_realize(layered_architecture,domain_isolation),inferred,pair(layered_architecture,domain_isolation)).
provenance(can_contain(domain,bounded_context),inferred,pair(domain,bounded_context)).
provenance(can_contain(domain,core_domain),inferred,pair(domain,core_domain)).
provenance(can_contain(domain,supporting_subdomain),inferred,pair(domain,supporting_subdomain)).
provenance(can_contain(domain,generic_subdomain),inferred,pair(domain,generic_subdomain)).
provenance(can_contain(bounded_context,ubiquitous_language),inferred,pair(bounded_context,ubiquitous_language)).
provenance(can_contain(bounded_context,aggregate),inferred,pair(bounded_context,aggregate)).
provenance(can_contain(bounded_context,value_object),inferred,pair(bounded_context,value_object)).
provenance(can_contain(bounded_context,domain_event),inferred,pair(bounded_context,domain_event)).
provenance(can_contain(bounded_context,domain_service),inferred,pair(bounded_context,domain_service)).
provenance(can_contain(bounded_context,specification),inferred,pair(bounded_context,specification)).
provenance(can_contain(bounded_context,repository),inferred,pair(bounded_context,repository)).
provenance(can_contain(bounded_context,factory),inferred,pair(bounded_context,factory)).
provenance(can_contain(bounded_context,module),inferred,pair(bounded_context,module)).
provenance(can_contain(aggregate,aggregate_root),inferred,pair(aggregate,aggregate_root)).
provenance(can_contain(aggregate,entity),inferred,pair(aggregate,entity)).
provenance(can_contain(aggregate,value_object),inferred,pair(aggregate,value_object)).
provenance(can_contain(aggregate,invariant),inferred,pair(aggregate,invariant)).
provenance(can_contain(context_map,bounded_context),inferred,pair(context_map,bounded_context)).
provenance(can_contain(context_map,context_relation),inferred,pair(context_map,context_relation)).
provenance(can_cause(use_case,command),inferred,pair(use_case,command)).
provenance(can_cause(use_case,query),inferred,pair(use_case,query)).
provenance(can_cause(command,domain_event),inferred,pair(command,domain_event)).
provenance(can_cause(domain_event,application_service),inferred,pair(domain_event,application_service)).
provenance(can_cause(domain_event,command),inferred,pair(domain_event,command)).
provenance(implies_pred(shared_success,yes,connected,yes),inferred,passage(partnership,shared_success)).
provenance(implies_pred(shared_subset,yes,connected,yes),inferred,passage(shared_kernel,shared_subset)).
provenance(implies_pred(priorities,yes,connected,yes),inferred,passage(customer_supplier,priorities)).
provenance(implies_pred(adopts_model,yes,connected,yes),inferred,passage(conformist,adopts_model)).
provenance(implies_pred(translation,yes,connected,yes),inferred,passage(anticorruption_layer,translation)).
provenance(implies_pred(open_protocol,yes,connected,yes),inferred,passage(open_host_service,open_protocol)).
provenance(implies_pred(shared_language,yes,connected,yes),inferred,passage(published_language,shared_language)).
provenance(implies_pred(shared_success,yes,one_relationship,yes),inferred,passage(partnership,shared_success)).
provenance(implies_pred(shared_subset,yes,one_relationship,yes),inferred,passage(shared_kernel,shared_subset)).
provenance(implies_pred(priorities,yes,one_relationship,yes),inferred,passage(customer_supplier,priorities)).
provenance(implies_pred(adopts_model,yes,one_relationship,yes),inferred,passage(conformist,adopts_model)).
provenance(implies_pred(translation,yes,one_relationship,yes),inferred,passage(anticorruption_layer,translation)).
provenance(implies_pred(open_protocol,yes,one_relationship,yes),inferred,passage(open_host_service,open_protocol)).
provenance(implies_pred(shared_language,yes,one_relationship,yes),inferred,passage(published_language,shared_language)).
provenance(implies_pred(business_asset,yes,project_motivation,yes),inferred,passage(core_domain,business_asset)).
provenance(implies_pred(happened,yes,changes_state,no),inferred,passage(domain_event,happened)).
provenance(implies_pred(happened,yes,returns_information,no),inferred,passage(domain_event,happened)).
provenance(implies_pred(happened,yes,user_goal,no),inferred,passage(domain_event,happened)).
provenance(implies_pred(happened,yes,use_case_flow,no),inferred,passage(domain_event,happened)).
provenance(implies_pred(happened,yes,standalone,no),inferred,passage(domain_event,happened)).
provenance(implies_pred(root_entity,yes,identity,yes),inferred,passage(aggregate_root,root_entity)).
provenance(implies_pred(one_root,yes,identity,yes),inferred,passage(aggregate,one_root)).
provenance(implies_pred(standalone,yes,use_case_flow,no),inferred,passage(domain_service,standalone)).
provenance(implies_pred(model_boundary,yes,setting,yes),inferred,passage(bounded_context,model_boundary)).
