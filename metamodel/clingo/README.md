# Clingo DDD classifier

Start with [the generated catalog](CATALOG.yaml) or inspect a single concept.
The classifier accepts evidence about a domain model. It does not analyze
source code or load the static linter's vocabulary.

Run from the repository root with Python 3.10+, PyYAML 6 and the mise pin
for Clingo 5.8.3. The ownership audit uses that binary's embedded Python
and Clingo AST. No separate Python Clingo wheel is required.

```sh
mise run clingo-verify
mise exec -- python3 metamodel/clingo/classifier.py schema
mise exec -- python3 metamodel/clingo/classifier.py inspect invariant
mise exec -- python3 metamodel/clingo/classifier.py export-catalog --format yaml --out metamodel/clingo/CATALOG.yaml
```

Verification runs the formal audit, compares the checked-in YAML byte for
byte, compares JSON and YAML views, rejects deliberately misplaced, uncited,
or non-canonical items, replays proof and refutation witnesses, checks
[plain-language examples](truth_cases.yaml) and runs the [benchmark](BENCHMARK.md).
The last step needs the trusted read-only corpus in `/tmp/classifier-eval/`
with `cases.py` and `results.json`. Run `mise run clingo-audit` and
`mise exec -- python3 -B metamodel/clingo/verify.py` without that corpus.

## Follow one answer

```sh
mise exec -- python3 metamodel/clingo/classifier.py classify - --format md <<'JSON'
{
  "candidates": [{
    "cid": "machine",
    "candidate_context": "rentals",
    "focus_concepts": ["entity"],
    "direct_facts": [["identity", "yes", "serial 42"]]
  }]
}
JSON
```

In `machine.verdicts.entity`, `identity=yes` comes directly from “serial 42”.
Continuity is unknown, so Entity remains Open. Its minimum proof adds
`continuity=yes` and its minimum refutation adds `continuity=no`. The top
question asks the formal rule predicate `continuity` directly. These are
hypothetical answers; they never enter the evidence automatically.

Use JSON input with distinct lower-case-initial ASP identifiers for candidate
and cue IDs. Run `classifier.py schema` for the complete input contract,
concept keys, link preconditions, and canonical rule predicates. Supply
`direct_facts` as triples of predicate, `"yes"` or `"no"`, and source.
Defeasible `cues` add a rule ID before the source. Optional top-level `links`
are triples of source ID, link kind and target ID.

`classify` accepts `--format md|json|yaml`, `--out`, and `-` for stdin. Omit
`focus_concepts` to explain all 38 concepts. Use `--no-rank` to skip the
what-if ranking pass.

## Where decisions live

* **Canonical.** Every concept criterion and predicate implication lives
  exclusively in [metamodel.lp](canonical/metamodel.lp),
  [relations.lp](canonical/relations.lp), [provenance.lp](canonical/provenance.lp),
  and [sources.lp](canonical/sources.lp). Every criterion carries verbatim
  Tier 1, Tier 2, or Primary `read` citations; non-canonical criteria and
  non-canonical implications are forbidden by [audit.lp](engine/audit.lp).
  Specialization inherits required tests. Specialization and containment are
  acyclic. Incompatibility is symmetric. Possible causation can form feedback
  loops. Realization does not force either role to be supported.
* **Interview mechanics.** [Questions](conventions/questions.lp) map each
  canonical predicate to its rule question, design space, participant, and ask
  cost. A quoted participant basis identifies the source passage behind the
  routing decision; other assignments are interpretations.
  [Bridges](conventions/bridges.lp) transfer canonical cross-candidate evidence
  (respecting context boundaries and Evans p. 16 sole-root rules).
  [Policy](conventions/policy.lp) owns developer-routing deferral for proven
  aggregate invariants, contextual contrary explanations, and defeasible cues;
  it never adds criteria or alters canonical Supported or Contradicted verdicts.
  [Interview parameters](conventions/interview.lp) give costs, ordering, and
  scoring weights for next-question ranking.
* **Reasoning.** [Requirements](engine/reasoning.lp) feed both the catalog
  and [world evaluation](engine/engine.lp). Cautious support holds across
  all consistent worlds. Brave support needs one. Conflicting evidence stays
  visible without propagating one-sided hard facts. A [Plausible verdict](conventions/verdicts.lp)
  requires brave support and cautious support with surviving cues.
  [Trace edges](engine/trace.lp) connect criteria to evidence across
  implications and candidates without cycles.
  [Abduction](engine/abduction.lp) finds all minimal sets of missing canonical
  test answers per direction, breaking ties by ask cost.

[Audit rules](engine/audit.lp) reject uncited canonical items, paraphrase-only
or carried-only criteria, unused questions, and any non-canonical criteria or
implications. [Ownership checks](engine/ownership.lp) inspect canonical
predicate use even in inactive rules.
