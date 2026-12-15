# Clingo DDD classifier

Start with [the generated catalog](CATALOG.yaml) or inspect a single concept.
The classifier accepts evidence about a domain model. It does not analyze
source code or load the static linter's vocabulary.

Run from the repository root with Python 3.10+, PyYAML 6 and the mise pin
for Clingo 5.8.3. The ownership audit uses that binary's embedded Python
and Clingo AST. No separate Python Clingo wheel is required.

```sh
mise run clingo-verify
mise exec -- python3 metamodel/clingo/classifier.py inspect invariant
mise exec -- python3 metamodel/clingo/classifier.py export-catalog --format yaml --out metamodel/clingo/CATALOG.yaml
mise exec -- python3 metamodel/clingo/classifier.py export-catalog --format json --out /tmp/catalog.json
```

Verification runs the formal audit, compares the checked-in YAML byte for
byte, compares JSON and YAML views, rejects deliberately misplaced and
uncited items, replays proof and refutation witnesses, checks
[plain-language examples](truth_cases.yaml) and runs the [benchmark](BENCHMARK.md).
The last step needs the trusted read-only corpus in `/tmp/classifier-eval/`
with `cases.py` and `results.json`. Run `mise run clingo-audit` and
`mise exec -- python3 -B metamodel/clingo/verify.py` without that corpus.

## Follow one answer

```sh
mise exec -- python3 metamodel/clingo/classifier.py classify /dev/stdin --format yaml --out /tmp/result.yaml <<'JSON'
{
  "candidates": [{
    "cid": "machine",
    "candidate_context": "rentals",
    "focus_concepts": ["entity"],
    "obs_facts": [["obs_tracked_individually", "yes", "serial 42"]]
  }]
}
JSON
```

In `machine.verdicts.entity`, the observation from “serial 42” passes through
`bridge_id_tracked` to establish identity. Continuity is unknown, so Entity
remains Open. Its minimum proof adds `continuity=yes` and its minimum
refutation adds `continuity=no`. The first question asks whether the item
is still the same after edits. These are hypothetical answers. They never
enter the evidence automatically.

Use JSON input with distinct lower-case-initial ASP identifiers for candidate
and cue IDs. Supply `direct_facts`, `obs_facts` and `obs_cues` as triples
of predicate, "yes" or "no", and source. Formal `cues` add a rule ID before
the source. A decision uses `policy_status` (proposed, adopted or rejected)
and `policy_status_src`. Optional top-level `links` are triples of source ID,
link kind and target ID. The catalog describes each transfer. Missing
contexts preserve legacy links. Reports of homonyms can span contexts.

Both output commands accept `--format json|yaml` and `--out`. Defaults are
JSON and standard output. Omit `focus_concepts` to explain all 38 concepts.
The `all_verdicts` index preserves the full set even with narrower focus.
Use `--no-rank` to skip the what-if ranking pass.

## Where decisions live

* **Canonical.** Edit concept descriptions and tests in
  [metamodel.lp](canonical/metamodel.lp), the five directed or symmetric
  fields in [relations.lp](canonical/relations.lp), and their explicit
  [provenance](canonical/provenance.lp) and [sources](canonical/sources.lp).
  Specialization inherits required tests. Specialization and containment
  are acyclic. Incompatibility is symmetric. Possible causation can form
  feedback loops. Realization does not force either role to be supported.
* **Interview.** [Questions](conventions/questions.lp) distinguish design
  space from participant. A quoted participant basis identifies the
  source passage behind the routing decision. The other assignments are
  interpretations. The material contains no author-prescribed routing table.
  [Bridges](conventions/bridges.lp) translate observations and transfer
  evidence. [Policy](conventions/policy.lp) owns extra gates, deferral,
  cues and explanations. [Interview parameters](conventions/interview.lp)
  give costs, ordering and scoring weights. The Python ranker applies them
  to both possible answers simulated in Clingo.
* **Reasoning.** [Requirements](engine/reasoning.lp) feed both the catalog
  and [world evaluation](engine/engine.lp). Cautious support holds across
  all consistent worlds. Brave support needs one. Conflicting evidence
  stays visible. A [Plausible verdict](conventions/verdicts.lp) requires
  brave support and cautious support with surviving cues.
  [Trace edges](engine/trace.lp) connect criteria to evidence across
  implications, bridges and candidates. A graph can contain cycles.
  [Abduction](engine/abduction.lp) finds one smallest set of missing formal
  test answers per direction, breaking ties by ask cost. Equally optimal
  sets may exist. It uses hard evidence and implications, without guessing
  new links, contexts or observations.

## Design review and limits

* **Assertion and Invariant conform.** Evans 2015, pp. 16 and 22 (tier 1,
  read) distinguishes a post-condition from a standing consistency
  requirement. Requiring both would reject a guarantee scoped to a single
  operation. An explicit standing rule may realize an Invariant. Owner
  ratification is a separate interview gate. Classification makes no
  claim about which code operation enforces a contract.
* **Interview separation conforms.** Evans 2015, pp. 2 and 4 (tier 1, read)
  grounds model boundaries and shared language. A universal transfer across
  contexts would discard those boundaries. The fallback for an unspecified
  context and the decision to defer are ArcLint conventions. Vernon 2013,
  chapter 2 (tier 1, carried) supplies the two design spaces.
* **Solver ownership conforms to the experiment.** A hand-edited catalog
  would be easier to change without ASP knowledge. It would require a
  second representation of inheritance, alternatives and optimization.
  The owner chose native ASP and a generated reader view. Edit the solver
  and regenerate the catalog in the same change.

[Audit rules](engine/audit.lp) check references to tier 1 or 2 works,
including the sources of both endpoints of inferred relationships.
[Ownership checks](engine/ownership.lp) inspect canonical predicate use
even in inactive rules. The proofs apply to the encoded model. A citation
check cannot determine whether an interpretation is persuasive or verify
a passage against a book. The bibliography preserves source verification
status. Carried summaries are labeled as paraphrases. The benchmark
measures the encoded interview on the supplied cases, with evidence
enrichments visible in [benchmark.py](benchmark.py).
