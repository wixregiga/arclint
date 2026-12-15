# ArcLint DDD Classifier — Clingo (ASP) Prototype

Answer Set Programming (Potassco `clingo`, pinned in `mise.toml` as `"conda:clingo" = "5.8.3"`) prototype of the ArcLint DDD classifier.

## Files

- `sources.lp`: Bibliography (`work/6`) and cited DDD passages (`citation/6`) from Evans (2015), Fowler, Vernon, Stafford, and Jacobson.
- `metamodel.lp`: All 38 concepts (all 37 from `classification.xlsx` + `supporting_subdomain`), aligned with `internal/domain/vocab/metamodel.arclint.yaml`, formal `criterion/4` (`test` vs `discuss`), and contrary explanations.
- `questions.lp`: Two-layer question catalog — all 77 formal DDD predicates (`formal_question/4`) with respondent routing (`pm`, `shared`, `developer`, `architect`) and 18 humanized observable PM questions (`obs_question/4`) free of transaction/DDD jargon.
- `bridges.lp`: Traceable observable-to-formal bridge rules (`obs_bridge/5`), defeasible cue rules, and cross-candidate propagation (`candidate_link/3`, including `governs_boundary`, `exclusivity_for`, `root_candidate_of`, and `homonym_splits`).
- `relations.lp`: Typed Concept Relationship DAG (`specializes/2`, `incompatible/2`, `can_realize/2`, `can_contain/2`, `can_cause/2`), predicate implications with contrapositive closure (`implies_eff/4`), and bidirectional `Aggregate.one_root <-> Aggregate Root.root_entity` sync.
- `engine.lp`: Open-world choice rules, conflict-safe `conflict/2` detection (contradictory evidence never collapses to `UNSAT`), defeasible cue retraction, `Deferred` status derivation, `Adopted`/`Proposed` policy status, and contextual `Command` contrary reasons (fixing `Matrix!F70`).
- `audit.lp`: Structural reachability, citation coverage, bridge integrity, and DAG acyclicity checks.
- `classifier.py`: Zero-dependency Python 3 runner implementing cautious/brave/defeasible evaluation, automated 6-part Clingo self-audit, and minimax/split next-question ranking.
- `benchmark.py`: Read-only evaluator against the 52-candidate PM benchmark corpus (`/tmp/classifier-eval/`), producing `BENCHMARK.md`.

## Quick start

```sh
# Verify pinned Clingo
mise exec -- clingo --version

# Run the automated 6-part metamodel self-audit (SAT/UNSAT formal proofs)
mise run clingo-audit

# Run the 52-candidate PM benchmark comparison against Excel
mise run clingo-bench

# Run Clingo directly on a custom candidate snippet
mise exec -- clingo --enum-mode=cautious \
  metamodel/clingo/sources.lp \
  metamodel/clingo/metamodel.lp \
  metamodel/clingo/questions.lp \
  metamodel/clingo/bridges.lp \
  metamodel/clingo/relations.lp \
  metamodel/clingo/engine.lp - <<'EOF'
candidate(netsuite_sync).
obs_fact(netsuite_sync, obs_external_schema_translation, yes, "NetSuite uses different IDs and GL codes; we need a translation layer.").
EOF
```
