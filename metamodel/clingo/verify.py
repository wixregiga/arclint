"""Verify public views, source hygiene and plain-language examples."""

import json
import subprocess
import sys
from dataclasses import replace
from pathlib import Path
from tempfile import TemporaryDirectory

import yaml

from classifier import (
    HERE,
    ENGINE,
    MODEL,
    AUDIT_FILE,
    CandidateInput,
    evaluate_candidates,
    load_metamodel_metadata,
    run_clingo,
    extract_atoms,
)


def verify_case(case, meta):
    candidates = [
        CandidateInput(**c, focus_concepts=list(case["expect"][c["cid"]]))
        for c in case["candidates"]
    ]
    results = evaluate_candidates(
        candidates, case.get("links"), meta, rank_questions="next" in case
    )
    for cid, expected in case["expect"].items():
        for key, status in expected.items():
            actual = results[cid]["verdicts"][key]
            assert actual["status"] == status, (cid, actual, status)
    if "realizes" in case:
        cid, key, target = case["realizes"]
        assert target in results[cid]["verdicts"][key]["realizes"]
    if "adoption" in case:
        cid, status = case["adoption"]
        assert results[cid]["adoption_status"] == status
    if "next" in case:
        cid, key = case["next"]
        assert results[cid]["next_questions"][0]["key"] == key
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
        )
    if "acyclic" in case:
        cid, key = case["acyclic"]
        graph = results[cid]["verdicts"][key]["justification"]
        adj: dict[tuple[str, str, str], list[tuple[str, str, str]]] = {}
        for edge in graph:
            if "from" in edge:
                dst = (edge["candidate"], edge["predicate"], edge["value"])
                src = (edge["from"]["candidate"], edge["from"]["predicate"], edge["from"]["value"])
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
    generated = cli("export-catalog", "--format", "yaml")
    if generated != (HERE / "CATALOG.yaml").read_text():
        raise SystemExit(
            "CATALOG.yaml drift. Regenerate with export-catalog --format yaml."
        )
    catalog = json.loads(cli("export-catalog"))
    assert catalog == yaml.safe_load(generated)
    assert len(catalog["concepts"]) == 38
    inv_card = cli("inspect", "invariant")
    for expected_snippet in (
        "Can be expressed by Assertion",
        "[verbatim]",
        "[paraphrase — not verbatim]",
        "inherited from Business Rule",
        "fed by observable",
        "Neighbor contrasts",
        "Deferred gate",
    ):
        assert expected_snippet in inv_card, (expected_snippet, inv_card)
    for entry in catalog["concepts"].values():
        assert set(entry["relations"]) == {
            "specializes",
            "incompatible",
            "can_realize",
            "can_contain",
            "can_cause",
        }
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
    print("[PASS] 38 concept cards, YAML/JSON parity, 0 catalog drift")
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
        path = Path(tmp) / "bad.lp"
        path.write_text('convention(rogue,test,"misplaced") :- absent.\n')
        probe = f'canonical_file("{path}"). can_cause(domain,entity).'
        atoms = extract_atoms(
            run_clingo(MODEL + [ENGINE / "ownership.lp", AUDIT_FILE], probe)
        )
        assert any(a.startswith("issue(leak(") for a in atoms), atoms
        assert "issue(uncited(can_cause(domain,entity)))" in atoms, atoms
    print("[PASS] Classification parity and negative audit controls")
    meta = load_metamodel_metadata()
    replay_all_concepts(meta)
    for case in examples:
        try:
            verify_case(case, meta)
        except Exception as exc:
            raise AssertionError(case["name"]) from exc
    print(f"[PASS] {len(examples)} truth cases including minimal witness replay")


if __name__ == "__main__":
    verify()
