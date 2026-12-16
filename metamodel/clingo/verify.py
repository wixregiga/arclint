"""Verify public views, canonical purity, source hygiene and plain-language examples."""

from concurrent.futures import ThreadPoolExecutor
from dataclasses import replace
import json
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory

import yaml

from classifier import (
    AUDIT_FILE,
    ENGINE,
    HERE,
    MODEL,
    CandidateInput,
    evaluate_candidates,
    extract_atoms,
    load_metamodel_metadata,
    run_clingo,
)


def verify_case(case, meta):
    candidates = [
        CandidateInput(**c, focus_concepts=list(case["expect"].get(c["cid"], ())))
        for c in case["candidates"]
    ]
    results = evaluate_candidates(
        candidates, case.get("links"), meta, rank_questions="next" in case
    )
    for cid, expected in case["expect"].items():
        for key, status in expected.items():
            actual = results[cid]["verdicts"][key]
            assert actual["status"] == status, (cid, actual, status)
    for cid, forbidden in case.get("must_not", {}).items():
        for key, bad_statuses in forbidden.items():
            actual = results[cid]["all_verdicts"][key]["status"]
            assert actual not in bad_statuses, (cid, key, actual, bad_statuses)
    if "realizes" in case:
        cid, key, target = case["realizes"]
        assert target in results[cid]["verdicts"][key]["realizes"]
    if "next" in case:
        cid, key = case["next"]
        qs = results[cid]["next_questions"]
        assert qs and qs[0]["key"] == key, (cid, key, qs)
    if "review" in case:
        cid, key, preds = case["review"]
        assert sorted(results[cid]["verdicts"][key].get("discuss_review", [])) == sorted(
            preds
        ), (cid, key, results[cid]["verdicts"][key])
    if "conflicts" in case:
        cid, key, preds = case["conflicts"]
        assert sorted(results[cid]["verdicts"][key].get("conflicts", [])) == sorted(
            preds
        ), (cid, key, results[cid]["verdicts"][key])
    if "missing_criteria" in case:
        cid, key, preds = case["missing_criteria"]
        assert sorted(
            results[cid]["verdicts"][key].get("missing_criteria", [])
        ) == sorted(preds), (cid, key, results[cid]["verdicts"][key])
    if "splits" in case:
        cid, ctx_a, ctx_b = case["splits"]
        assert {"context_a": ctx_a, "context_b": ctx_b} in results[cid][
            "context_splits"
        ], results[cid]["context_splits"]
    if "link_diag" in case:
        cid, snippet = case["link_diag"]
        assert any(
            snippet in d for d in results[cid].get("link_diagnostics", [])
        ), (cid, snippet, results[cid].get("link_diagnostics"))
    if "reason" in case:
        cid, key, text = case["reason"]
        assert any(
            text in r["message"] for r in results[cid]["verdicts"][key]["reasons"]
        )
    if "trace" in case:
        cid, key, *steps = case["trace"]
        graph = results[cid]["verdicts"][key]["justification"]
        assert set(steps) <= {
            value for e in graph for value in (e["rule"], e.get("source"))
        }, graph
    if "retracted" in case:
        cid, rule = case["retracted"]
        assert rule in {cue["rule_id"] for cue in results[cid]["retracted_cues"]}
    for cid in case.get("no_transfer", []):
        assert not any(
            f["rule_id"].startswith("xcand_") for f in results[cid]["derived_facts"]
        ), results[cid]["derived_facts"]
    if "acyclic" in case:
        cid, key = case["acyclic"]
        graph = results[cid]["verdicts"][key]["justification"]
        adj: dict[tuple[str, str, str], list[tuple[str, str, str]]] = {}
        for edge in graph:
            if "from" in edge:
                dst = (edge["candidate"], edge["predicate"], edge["value"])
                src = (
                    edge["from"]["candidate"],
                    edge["from"]["predicate"],
                    edge["from"]["value"],
                )
                adj.setdefault(dst, []).append(src)
        visiting: set[tuple[str, str, str]] = set()
        visited: set[tuple[str, str, str]] = set()

        def dfs(node):
            assert node not in visiting, f"Cycle in justification graph at {node}: {graph}"
            if node in visited:
                return
            visiting.add(node)
            for nxt in adj.get(node, []):
                dfs(nxt)
            visiting.remove(node)
            visited.add(node)

        for n in list(adj):
            dfs(n)
    if "minimal" in case:
        cid, key, prove, refute = case["minimal"]
        (original,) = candidates
        for direction, size, status in (
            ("prove", prove, "Supported"),
            ("refute", refute, "Contradicted"),
        ):
            witness = results[cid]["verdicts"][key]["backfill"][direction]
            assert len(witness) == size, witness
            extra = [(a["predicate"], a["value"], "witness") for a in witness]
            replay = replace(original, direct_facts=original.direct_facts + extra)
            result = evaluate_candidates([replay], meta=meta, rank_questions=False)[cid]
            assert result["verdicts"][key]["status"] == status, result
    if "alternatives" in case:
        cid, key, prove_n, refute_n = case["alternatives"]
        (original,) = candidates
        bf = results[cid]["verdicts"][key]["backfill"]
        for direction, count, status in (
            ("prove", prove_n, "Supported"),
            ("refute", refute_n, "Contradicted"),
        ):
            alts = bf[f"{direction}_alternatives"]
            assert len(alts) == count, (direction, alts)
            for alt in alts:
                extra = [(a["predicate"], a["value"], "witness") for a in alt]
                replay = replace(original, direct_facts=original.direct_facts + extra)
                result = evaluate_candidates([replay], meta=meta, rank_questions=False)[cid]
                assert result["verdicts"][key]["status"] == status, (alt, result)


def cli(*args):
    return subprocess.check_output(
        [sys.executable, "-B", HERE / "classifier.py", *args], text=True
    )


def replay_all_concepts(meta):
    """Independently check the optimal witnesses against cautious enumeration."""
    empty = evaluate_candidates(
        [CandidateInput("blank")], meta=meta, rank_questions=False
    )
    probes = []
    expected = {}
    for key, row in empty["blank"]["verdicts"].items():
        for direction, status in (("prove", "Supported"), ("refute", "Contradicted")):
            facts = [
                (a["predicate"], a["value"], "witness")
                for a in row["backfill"][direction]
            ]
            cid = f"{direction}_{key}"
            probes.append(CandidateInput(cid, focus_concepts=[key], direct_facts=facts))
            expected[cid] = (key, status)
    results = evaluate_candidates(probes, meta=meta, rank_questions=False)
    for cid, (key, status) in expected.items():
        assert results[cid]["verdicts"][key]["status"] == status, cid
    print(f"[PASS] {len(probes)} proof and refutation witnesses replayed")


def verify():
    if not __debug__:
        raise RuntimeError("Run verification with Python assertions enabled")
    meta = load_metamodel_metadata()
    import views

    catalog = views.catalog(meta)
    generated = views.render(catalog, "yaml")
    if generated != (HERE / "CATALOG.yaml").read_text():
        raise SystemExit(
            "CATALOG.yaml drift. Regenerate with export-catalog --format yaml."
        )
    assert catalog == yaml.safe_load(generated)
    assert len(catalog["concepts"]) == 38
    inv_card = views.card(catalog, "invariant")
    for expected_snippet in (
        "Can be expressed by Assertion",
        "[verbatim]",
        "inherited from Business Rule",
        "Neighbor contrasts",
        "Interview questions & canonical tags:",
    ):
        assert expected_snippet in inv_card, (expected_snippet, inv_card)
    assert "\u2014" not in inv_card, "Em dash found in inspect output"
    assert "[paraphrase" not in inv_card, "Invariant must be 100% verbatim-sourced"
    assert "fed by observable" not in inv_card, "Inspect card must stay rules-only"
    assert "policy_adopted" not in inv_card, "Non-canonical policy_adopted leaked into invariant"
    agg_card = views.card(catalog, "aggregate")
    assert "immediate_exclusivity_required = yes (inferred)" in agg_card, agg_card
    assert "Deferred gate" in agg_card, agg_card
    schema_md = views.schema_markdown(meta)
    schema_js = views.schema_data(meta)
    assert len(schema_js["concepts"]) == 38
    assert "Formal Rule Predicates" in schema_md
    assert "governs_boundary" in schema_md
    assert "shared_vocabulary=no" in schema_md
    assert "sole linked root candidate" in schema_md
    questions_text = (HERE / "conventions" / "questions.lp").read_text()
    for forbidden in (
        "engine hours",
        "dollar amount",
        "overlapping shifts",
        "booking the same machine",
        "approval and payout",
        "policy_adopted",
        "actor_initiated",
        "goal_outcome",
    ):
        assert forbidden not in schema_md, forbidden
        assert forbidden not in questions_text, forbidden
    for entry in catalog["concepts"].values():
        assert set(entry["relations"]) == {
            "specializes",
            "incompatible",
            "can_realize",
            "can_contain",
            "can_cause",
        }
        assert "additional_criteria" not in entry["interview"]
        for rule in entry["criteria"]:
            assert rule["citations"] and rule["provenance"] in ("quoted", "inferred")
        for q in entry["interview"]["questions"]:
            assert q["participant"] in ("team", "domain_expert", "developer")
            assert q["space"] in ("problem_space", "solution_space")
            direct = q["key"] in {
                "expert_rule",
                "expert_interest",
                "immediate_exclusivity_required",
            }
            assert q["participant_basis"]["provenance"] == (
                "quoted" if direct else "inferred"
            )
    print("[PASS] 38 canonical concept cards, YAML/JSON parity, 0 catalog drift")
    examples = yaml.safe_load((HERE / "truth_cases.yaml").read_text())
    with TemporaryDirectory() as tmp:
        path = Path(tmp) / "input.json"
        path.write_text(
            json.dumps({"candidates": [{"cid": "asset", "focus_concepts": ["entity"]}]})
        )
        outputs = []
        for fmt in ("yaml", "json"):
            out = path.with_suffix(".out")
            cli("classify", path, "--format", fmt, "--out", out)
            outputs.append(yaml.safe_load(out.read_text()))
        assert outputs[0] == outputs[1] and outputs[0]["asset"]["next_questions"]
        assert all(
            q["kind"] == "formal" for q in outputs[0]["asset"]["next_questions"]
        ), outputs[0]["asset"]["next_questions"]
        md_report = cli("classify", path, "--format", "md")
        assert "## `asset`" in md_report and "**Next rule questions:**" in md_report
        bad_lp = Path(tmp) / "bad.lp"
        bad_lp.write_text('convention(rogue,test,"misplaced") :- absent.\n')
        probe = (
            f'canonical_file("{bad_lp}"). '
            "can_cause(domain,entity). "
            "interview_criterion(use_case,fake_gate,test,yes). "
            "interview_implication(one_root,yes,root_entity,yes)."
        )
        atoms = extract_atoms(
            run_clingo(MODEL + [ENGINE / "ownership.lp", AUDIT_FILE], probe)
        )
        assert any(a.startswith("issue(leak(") for a in atoms), atoms
        assert "issue(uncited(can_cause(domain,entity)))" in atoms, atoms
        assert "issue(non_canonical_criterion(use_case,fake_gate))" in atoms, atoms
        assert "issue(non_canonical_implication(one_root,root_entity))" in atoms, atoms
        # Negative D16 check: paraphrase-only criterion must fail audit
        para_probe = 'criterion(domain,dummy_p,test,yes). paraphrase(domain,dummy_p,"evans2015","Definitions","vi","summary").'
        para_atoms = extract_atoms(run_clingo(MODEL + [AUDIT_FILE], para_probe))
        assert "issue(paraphrase_only(domain,dummy_p))" in para_atoms, para_atoms
    print("[PASS] Classification parity and negative canonical-purity audit controls")
    # Fast deterministic pairwise closure check over all 703 concept pairs
    implies_map: dict[tuple[str, str], set[tuple[str, str]]] = {}
    opp = {"yes": "no", "no": "yes"}
    for p, v, q, w in meta["facts"]["implies_pred"]:
        implies_map.setdefault((p, v), set()).add((q, w))
        implies_map.setdefault((q, opp[w]), set()).add((p, opp[v]))

    def close_assignments(reqs: list[tuple[str, str]]) -> dict[str, str] | None:
        assigned: dict[str, str] = {}
        queue = list(reqs)
        while queue:
            p, v = queue.pop()
            if p in assigned:
                if assigned[p] != v:
                    return None
                continue
            assigned[p] = v
            for np, nv in implies_map.get((p, v), ()):
                queue.append((np, nv))
        return assigned

    concept_reqs: dict[str, list[list[tuple[str, str]]]] = {}
    for k in meta["concepts"]:
        tests = [
            (c["pred"], c["expected"])
            for c in meta["criteria"].get(k, [])
            if c["role"] == "test"
        ]
        anys = [
            (c["pred"], c["expected"])
            for c in meta["criteria"].get(k, [])
            if c["role"] == "any"
        ]
        concept_reqs[k] = [tests + [a] for a in anys] if anys else [tests]

    def can_co_support(a: str, b: str) -> bool:
        for ra in concept_reqs[a]:
            for rb in concept_reqs[b]:
                if close_assignments(ra + rb) is not None:
                    return True
        return False

    for a, b in meta["relations"]["incompatible"]:
        assert not can_co_support(a, b), f"Incompatible pair co-supportable: {(a, b)}"
    for op in ("command", "query", "use_case", "application_service", "domain_service"):
        assert not can_co_support("domain_event", op), f"domain_event overlaps {op}"
    assert not can_co_support("aggregate", "value_object"), "aggregate overlaps value_object"
    print(
        f"[PASS] Deterministic pairwise exclusion check ({len(meta['relations']['incompatible'])} incompatible pairs verified)"
    )
    replay_all_concepts(meta)
    with ThreadPoolExecutor(max_workers=8) as pool:
        futs = [(case["name"], pool.submit(verify_case, case, meta)) for case in examples]
        for name, fut in futs:
            try:
                fut.result()
            except Exception as exc:
                raise AssertionError(name) from exc
    print(f"[PASS] {len(examples)} truth cases including minimal witness replay")


if __name__ == "__main__":
    verify()
