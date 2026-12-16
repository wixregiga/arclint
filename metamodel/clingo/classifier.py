#!/usr/bin/env python3
"""ArcLint DDD Classifier — Clingo (ASP) Runner, Self-Audit & Next-Question Ranker.

Uses Clingo (pinned via `mise` as `conda:clingo`) with PyYAML for human views.
"""

from __future__ import annotations

import argparse
from collections import defaultdict
import json
import re
import shutil
import subprocess
import sys
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

import views

HERE = Path(__file__).resolve().parent
CANONICAL = sorted((HERE / "canonical").glob("*.lp"))
INTERVIEW = sorted((HERE / "conventions").glob("*.lp"))
ENGINE = HERE / "engine"
MODEL = CANONICAL + INTERVIEW + [ENGINE / "reasoning.lp"]
BASE_FILES = MODEL + [ENGINE / "engine.lp"]
AUDIT_FILE = ENGINE / "audit.lp"


def clingo_cmd() -> list[str]:
    """Resolve `clingo` directly if on PATH (e.g. inside `mise exec`), else via `mise exec`."""
    if shutil.which("clingo"):
        return ["clingo"]
    if shutil.which("mise"):
        return ["mise", "exec", "--", "clingo"]
    raise RuntimeError("clingo not found on PATH and mise is unavailable")


def run_clingo(
    lp_files: list[Path],
    stdin_program: str = "",
    extra_args: list[str] | None = None,
) -> dict[str, Any]:
    """Run Clingo with JSON output (`--outf=2`) and return parsed JSON."""
    cmd = clingo_cmd() + ["-Wno-atom-undefined", "--outf=2"]
    if extra_args:
        cmd.extend(extra_args)
    cmd.extend(str(p) for p in lp_files)
    if stdin_program:
        cmd.append("-")

    proc = subprocess.run(
        cmd,
        input=stdin_program,
        text=True,
        capture_output=True,
        check=False,
    )
    # Clingo exit codes: 0=ok, 10=SAT, 20=UNSAT, 30=SAT+exhausted/optimum
    if proc.returncode not in (0, 10, 20, 30):
        raise RuntimeError(
            f"clingo failed (exit {proc.returncode}):\nSTDOUT:\n{proc.stdout}\nSTDERR:\n{proc.stderr}"
        )
    return json.loads(proc.stdout)


def extract_atoms(clingo_json: dict[str, Any]) -> list[str]:
    """Return final witness atoms (exact cautious/brave consequences or single model)."""
    calls = clingo_json.get("Call", [])
    if not calls:
        return []
    witnesses = calls[-1].get("Witnesses", [])
    if not witnesses:
        return []
    return list(witnesses[-1].get("Value", []))


def extract_optimal_models(clingo_json: dict[str, Any]) -> list[list[str]]:
    """Return every optimal witness atom list from an `--opt-mode=optN` run."""
    calls = clingo_json.get("Call", [])
    if not calls:
        return []
    witnesses = calls[-1].get("Witnesses", [])
    if not witnesses:
        return []
    # Under --opt-mode=optN, Clasp outputs improving models first, then all optimal ones.
    # Keep only witnesses matching the final minimum Cost vector.
    best_cost = witnesses[-1].get("Costs")
    optimal: list[list[str]] = []
    seen: set[tuple[str, ...]] = set()
    for w in witnesses:
        if best_cost is not None and w.get("Costs") != best_cost:
            continue
        vals = sorted(w.get("Value", []))
        key = tuple(vals)
        if key not in seen:
            seen.add(key)
            optimal.append(vals)
    return optimal


def enumerate_minimal_alternatives(
    base_prog: str,
    cid: str,
    concept: str,
    direction: str,
    meta: dict[str, Any],
    max_models: int = 16,
) -> list[list[dict[str, str]]]:
    """Enumerate all cardinality-minimal witness sets for one (cid, concept, direction),
    sorted by total interview ask cost (lowest effort first)."""
    probe = (
        base_prog
        + "custom_request.\n"
        + "enumerate_all.\n"
        + f"request({cid},{concept},{direction}).\n"
    )
    sol = run_clingo(
        BASE_FILES + [ENGINE / "abduction.lp"],
        probe,
        ["--opt-mode=optN", "--project", f"--models={max_models}", "--opt-strategy=usc"],
    )
    if sol["Result"] not in ("SATISFIABLE", "OPTIMUM FOUND"):
        return []
    costs = {p: q["cost"] for p, q in meta["formal_questions"].items()}
    sets: list[list[dict[str, str]]] = []
    seen_sets: set[tuple[tuple[str, str], ...]] = set()
    for atoms in extract_optimal_models(sol):
        items: list[dict[str, str]] = []
        for atom in atoms:
            pred, args = parse_atom(atom)
            if pred == "witness" and args[0] == cid and args[1] == concept and args[2] == direction:
                items.append({"predicate": args[3], "value": args[4]})
        items.sort(key=lambda x: (costs.get(x["predicate"], 999), x["predicate"], x["value"]))
        sig = tuple((x["predicate"], x["value"]) for x in items)
        if sig not in seen_sets:
            seen_sets.add(sig)
            sets.append(items)
    sets.sort(
        key=lambda s: (
            len(s),
            sum(costs.get(x["predicate"], 999) for x in s),
            [(x["predicate"], x["value"]) for x in s],
        )
    )
    return sets


def split_top_level_args(arg_str: str) -> list[str]:
    """Split ASP predicate arguments respecting quotes and nested parentheses."""
    args: list[str] = []
    buf: list[str] = []
    depth = 0
    in_str = False
    escape = False
    for ch in arg_str:
        if in_str:
            buf.append(ch)
            if escape:
                escape = False
            elif ch == "\\":
                escape = True
            elif ch == '"':
                in_str = False
        else:
            if ch == '"':
                in_str = True
                buf.append(ch)
            elif ch == "(":
                depth += 1
                buf.append(ch)
            elif ch == ")":
                depth -= 1
                buf.append(ch)
            elif ch == "," and depth == 0:
                args.append("".join(buf).strip())
                buf = []
            else:
                buf.append(ch)
    if buf:
        args.append("".join(buf).strip())
    return [unquote(a) for a in args]


def unquote(s: str) -> str:
    if len(s) >= 2 and s[0] == '"' and s[-1] == '"':
        return s[1:-1].replace('\\"', '"').replace("\\\\", "\\")
    return s


def asp_quote(s: str) -> str:
    return '"' + s.replace("\\", "\\\\").replace('"', '\\"').replace("\n", " ") + '"'


def parse_atom(atom: str) -> tuple[str, list[str]]:
    if "(" not in atom:
        return atom, []
    idx = atom.index("(")
    return atom[:idx], split_top_level_args(atom[idx + 1 : -1])


def load_metamodel_metadata() -> dict[str, Any]:
    """Query Clingo directly for concept metadata, criteria, questions, bridges, and citations."""
    data = run_clingo(MODEL + [ENGINE / "projection.lp"])
    atoms = extract_atoms(data)
    meta: dict[str, Any] = {
        "concepts": {},
        "criteria": {},
        "formal_questions": {},
        "obs_questions": {},
        "obs_bridges": [],
        "citations": {},
        "relations": {
            "specializes": [],
            "incompatible": [],
            "can_realize": [],
            "can_contain": [],
            "can_cause": [],
        },
    }
    facts = defaultdict(list)
    for atom in sorted(atoms):
        pred, args = parse_atom(atom)
        facts[pred].append(args)
        if pred == "concept":
            k, title, grp, phase, summary = args
            meta["concepts"][k] = {
                "key": k,
                "title": title,
                "group": grp,
                "phase": phase,
                "summary": summary,
            }
        elif pred == "effective_criterion":
            k, p, role, exp = args
            meta["criteria"].setdefault(k, []).append(
                {"pred": p, "role": role, "expected": exp}
            )
        elif pred == "formal_question":
            p, text, role, cost = args
            meta["formal_questions"][p] = {
                "pred": p,
                "text": text,
                "role": role,
                "cost": int(cost),
            }
        elif pred == "obs_question":
            p, text, role, cost = args
            meta["obs_questions"][p] = {
                "pred": p,
                "text": text,
                "role": role,
                "cost": int(cost),
            }
        elif pred == "obs_bridge":
            op, ov, fp, fv, rid = args
            meta["obs_bridges"].append(
                {
                    "obs_pred": op,
                    "obs_val": ov,
                    "formal_pred": fp,
                    "formal_val": fv,
                    "rule_id": rid,
                }
            )
        elif pred == "citation":
            ck, pk, work, sec, pg, ex = args
            meta["citations"].setdefault(ck, []).append(
                {
                    "pred": pk,
                    "work": work,
                    "section": sec,
                    "page": pg,
                    "excerpt": ex,
                }
            )
        elif pred in meta["relations"]:
            meta["relations"][pred].append(tuple(args))
    for name in ("weight", "turn_order"):
        meta[name] = {key: int(n) for key, n in facts[name]}
    meta["facts"] = facts
    meta["space"] = dict(facts["space"])
    return meta


@dataclass
class CandidateInput:
    cid: str
    label: str = ""
    focus_concepts: list[str] = field(default_factory=list)
    direct_facts: list[tuple[str, str, str]] = field(
        default_factory=list
    )  # (pred, yes|no, src)
    obs_facts: list[tuple[str, str, str]] = field(
        default_factory=list
    )  # (obs_pred, yes|no, src)
    cues: list[tuple[str, str, str, str]] = field(
        default_factory=list
    )  # (pred, yes|no, rule_id, src)
    obs_cues: list[tuple[str, str, str]] = field(
        default_factory=list
    )  # (obs_pred, yes|no, src)
    policy_status: str | None = None  # e.g. "proposed"
    policy_status_src: str = ""
    candidate_context: str | None = None


def validate_batch(candidates, links, meta):
    """Only identifiers and known answers may enter unquoted ASP positions."""
    ids = {c.cid for c in candidates}
    if len(ids) != len(candidates) or not ids:
        raise ValueError("Supply at least one candidate, each with a distinct id")
    for c in candidates:
        if not re.fullmatch("[a-z][A-Za-z0-9_]*", c.cid):
            raise ValueError(f"Invalid candidate id {c.cid!r}")
        if c.policy_status not in (None, "proposed", "adopted", "rejected"):
            raise ValueError(f"Unknown owner decision {c.policy_status!r}")
        if set(c.focus_concepts) - meta["concepts"].keys():
            raise ValueError(f"Unknown focus concept for {c.cid}")
        for answers, questions in (
            (c.direct_facts, "formal_questions"),
            (c.cues, "formal_questions"),
            (c.obs_facts, "obs_questions"),
            (c.obs_cues, "obs_questions"),
        ):
            for p, v, *_ in answers:
                if p not in meta[questions] or v not in ("yes", "no"):
                    raise ValueError(f"Unknown answer {p}={v} for {c.cid}")
        for _, _, rid, _ in c.cues:
            if not re.fullmatch("[a-z][A-Za-z0-9_]*", rid):
                raise ValueError(f"Invalid cue id {rid!r}")
    kinds = {row[0] for row in meta["facts"]["transfer_rule"]} | {"homonym_splits"}
    for src, kind, dst in links:
        if src not in ids or dst not in ids or kind not in kinds:
            raise ValueError(f"Invalid link {src} {kind} {dst}")


def candidate_to_lp(cand: CandidateInput, cid_override: str | None = None) -> list[str]:
    cid = cid_override or cand.cid
    lines = [f"candidate({cid})."]
    if cand.candidate_context:
        lines.append(f"candidate_context({cid}, {asp_quote(cand.candidate_context)}).")
    for p, v, src in cand.direct_facts:
        lines.append(f"direct_fact({cid}, {p}, {v}, {asp_quote(src)}).")
    for op, v, src in cand.obs_facts:
        lines.append(f"obs_fact({cid}, {op}, {v}, {asp_quote(src)}).")
    for p, v, rid, src in cand.cues:
        lines.append(f"cue({cid}, {p}, {v}, {rid}, {asp_quote(src)}).")
    for op, v, src in cand.obs_cues:
        lines.append(f"obs_cue({cid}, {op}, {v}, {asp_quote(src)}).")
    if cand.policy_status:
        lines.append(
            f"policy_status_input({cid}, {cand.policy_status}, {asp_quote(cand.policy_status_src)})."
        )
    return lines


def links_to_lp(links: list[tuple[str, str, str]]) -> list[str]:
    return [f"candidate_link({src}, {kind}, {dst})." for src, kind, dst in links]


def trace_graph(atoms):
    """Project the solver's finite graph, preserving shared and cyclic edges."""
    graph = defaultdict(list)
    for atom in sorted(atoms):
        pred, args = parse_atom(atom)
        if pred not in ("origin", "reason"):
            continue
        cid, key, owner, predicate, value, rule, *parent = args
        edge = {
            "candidate": owner,
            "predicate": predicate,
            "value": value,
            "rule": rule,
        }
        if pred == "origin":
            edge["source"] = parent[0]
        else:
            edge["from"] = dict(zip(("candidate", "predicate", "value"), parent))
        graph[cid, key].append(edge)
    return graph


def evaluate_candidates(
    candidates: list[CandidateInput],
    links: list[tuple[str, str, str]] | None = None,
    meta: dict[str, Any] | None = None,
    rank_questions: bool = True,
) -> dict[str, Any]:
    """Evaluate a batch of (possibly linked) candidates using strict cautious, strict brave, and cued cautious passes."""
    if meta is None:
        meta = load_metamodel_metadata()
    links = links or []
    validate_batch(candidates, links, meta)

    prog_lines: list[str] = []
    for c in candidates:
        for k in c.focus_concepts or meta["concepts"]:
            prog_lines.append(f"focus_concept({c.cid},{k}).")
        prog_lines.extend(candidate_to_lp(c))
    prog_lines.extend(links_to_lp(links))
    base_prog = "\n".join(prog_lines) + "\n"

    # Pass 1: Strict Cautious (holds in ALL consistent worlds)
    cautious_json = run_clingo(
        BASE_FILES + [ENGINE / "trace.lp"],
        base_prog,
        ["--enum-mode=cautious", "--quiet=1"],
    )
    if cautious_json["Result"] != "SATISFIABLE":
        raise RuntimeError(f"Unexpected UNSAT in strict cautious pass: {cautious_json}")
    cautious_atoms = extract_atoms(cautious_json)

    # Pass 2: Strict Brave (holds in AT LEAST ONE consistent world)
    brave_json = run_clingo(
        BASE_FILES,
        stdin_program=base_prog,
        extra_args=["--enum-mode=brave", "--quiet=1"],
    )
    brave_atoms = extract_atoms(brave_json)

    if brave_json["Result"] != "SATISFIABLE":
        raise RuntimeError("Brave evaluation failed")

    # Pass 3: Defeasible Cued Cautious (holds in ALL worlds when non-contradicted cues apply)
    cued_json = run_clingo(
        BASE_FILES + [ENGINE / "trace.lp"],
        stdin_program=base_prog + "use_cues.\n",
        extra_args=["--enum-mode=cautious", "--quiet=1"],
    )
    if cued_json["Result"] != "SATISFIABLE":
        raise RuntimeError(f"Unexpected UNSAT in cued cautious pass: {cued_json}")
    cued_atoms = extract_atoms(cued_json)

    # Parse atoms per candidate
    parsed: dict[str, dict[str, Any]] = {}
    for c in candidates:
        parsed[c.cid] = {
            "cid": c.cid,
            "label": c.label,
            "focus_concepts": c.focus_concepts,
            "cautious_supported": set(),
            "cautious_contradicted": set(),
            "brave_supported": set(),
            "cued_supported": set(),
            "hard": set(),
            "checks": defaultdict(list),
            "predicate_conflicts": set(),
            "deferred": {},
            "adoption_status": "unconfirmed",
            "discuss_review": {},
            "contrary_reasons": {},
            "active_cues": [],
            "retracted_cues": [],
            "derived_facts": [],
            "active_realizations": [],
            "active_specializations": [],
            "context_splits": [],
        }

    for atom in sorted(cautious_atoms):
        pred, args = parse_atom(atom)
        if pred == "unjustified":
            raise RuntimeError(f"Unjustified hard evidence without well-founded trace: {atom}")
        if pred == "supported_in_world" and args[0] in parsed:
            parsed[args[0]]["cautious_supported"].add(args[1])
        elif pred == "contradicted_in_world" and args[0] in parsed:
            parsed[args[0]]["cautious_contradicted"].add(args[1])
        elif pred == "test_result":
            cid, key, test, role, expected, actual = args
            parsed[cid]["checks"][key].append(
                {
                    "predicate": test,
                    "role": role,
                    "expected": expected,
                    "hard_evidence": actual,
                }
            )
        elif pred == "ev_hard":
            parsed[args[0]]["hard"].add(args[1])
        elif pred == "conflict" and args[0] in parsed:
            parsed[args[0]]["predicate_conflicts"].add(args[1])
        elif pred == "deferred" and args[0] in parsed:
            parsed[args[0]]["deferred"][args[1]] = args[2]
        elif pred == "adoption_status" and args[0] in parsed:
            parsed[args[0]]["adoption_status"] = args[1]
        elif pred == "discuss_review" and args[0] in parsed:
            parsed[args[0]]["discuss_review"].setdefault(args[1], []).append(args[2])
        elif pred == "contrary_reason" and args[0] in parsed:
            parsed[args[0]]["contrary_reasons"].setdefault(args[1], []).append(
                {"pred": args[2], "message": args[3]}
            )
        elif pred == "active_cue" and args[0] in parsed:
            parsed[args[0]]["active_cues"].append(
                {"pred": args[1], "val": args[2], "rule_id": args[3]}
            )
        elif pred == "cue_retracted" and args[0] in parsed:
            parsed[args[0]]["retracted_cues"].append(
                {"pred": args[1], "val": args[2], "rule_id": args[3]}
            )
        elif pred == "derived_fact" and args[0] in parsed:
            parsed[args[0]]["derived_facts"].append(
                {"pred": args[1], "val": args[2], "rule_id": args[3], "source": args[4]}
            )
        elif pred == "active_realization" and args[0] in parsed:
            parsed[args[0]]["active_realizations"].append(
                {"realizer": args[1], "target": args[2]}
            )
        elif pred == "active_specialization" and args[0] in parsed:
            parsed[args[0]]["active_specializations"].append(
                {"sub": args[1], "super": args[2]}
            )
        elif pred == "context_split_recommended" and args[2] in parsed:
            parsed[args[2]]["context_splits"].append(
                {"context_a": args[0], "context_b": args[1]}
            )

    for atom in brave_atoms:
        pred, args = parse_atom(atom)
        if pred == "supported_in_world" and args[0] in parsed:
            parsed[args[0]]["brave_supported"].add(args[1])

    for atom in cued_atoms:
        pred, args = parse_atom(atom)
        if pred == "supported_in_world" and args[0] in parsed:
            parsed[args[0]]["cued_supported"].add(args[1])

    all_concepts = sorted(meta["concepts"])
    summaries = [base_prog, "#show verdict/3."]
    for cid, row in parsed.items():
        for k in all_concepts:
            summaries.append(f"reviewing({cid},{k}).")
        for key, predicate in (
            ("cautious_supported", "certain"),
            ("cautious_contradicted", "impossible"),
            ("brave_supported", "possible"),
            ("cued_supported", "with_cues"),
        ):
            summaries.extend(f"{predicate}({cid},{k})." for k in sorted(row[key]))
    solution = run_clingo(
        BASE_FILES + [ENGINE / "abduction.lp"],
        "\n".join(summaries),
        ["--opt-strategy=usc", "--quiet=1"],
    )
    if solution["Result"] not in ("SATISFIABLE", "OPTIMUM FOUND"):
        raise RuntimeError("No consistent abductive completion")
    statuses = {}
    witnesses = defaultdict(lambda: {"prove": [], "refute": []})
    for atom in sorted(extract_atoms(solution)):
        pred, args = parse_atom(atom)
        if pred == "verdict":
            cid, k, status = args
            statuses[cid, k] = status
        if pred == "witness":
            cid, k, direction, test, value = args
            witnesses[cid, k][direction].append({"predicate": test, "value": value})
    strict_trace = trace_graph(cautious_atoms)
    cue_trace = trace_graph(cued_atoms)
    results: dict[str, Any] = {}
    for c in candidates:
        p = parsed[c.cid]
        verdicts: dict[str, dict[str, Any]] = {}
        for k in all_concepts:
            status = statuses[c.cid, k]
            entry: dict[str, Any] = {
                "concept": k,
                "title": meta["concepts"][k]["title"],
                "status": status,
            }
            if not c.focus_concepts or k in c.focus_concepts:
                entry["criteria"] = p["checks"][k]
                trace = cue_trace if status == "Plausible" else strict_trace
                entry["justification"] = trace.get((c.cid, k), [])
                if status in ("Open", "Plausible", "Deferred"):
                    bf: dict[str, Any] = dict(witnesses[c.cid, k])
                    if c.focus_concepts:
                        prove_alts = enumerate_minimal_alternatives(
                            base_prog, c.cid, k, "prove", meta
                        )
                        refute_alts = enumerate_minimal_alternatives(
                            base_prog, c.cid, k, "refute", meta
                        )
                        if prove_alts:
                            bf["prove"] = prove_alts[0]
                            bf["prove_alternatives"] = prove_alts
                        if refute_alts:
                            bf["refute"] = refute_alts[0]
                            bf["refute_alternatives"] = refute_alts
                    entry["backfill"] = bf
            if status == "Deferred":
                entry["reason"] = p["deferred"][k]
            elif status == "Contradicted" and k in p["contrary_reasons"]:
                entry["reasons"] = p["contrary_reasons"][k]
            elif status == "Supported" and k == "business_rule":
                entry["adoption_status"] = p["adoption_status"].capitalize()
            if k in p["discuss_review"]:
                entry["discuss_review"] = p["discuss_review"][k]
            verdicts[k] = entry

        # Structured role summary for focus concepts (or all non-Open concepts)
        focus = c.focus_concepts if c.focus_concepts else all_concepts
        realizer_map = {}
        for r in p["active_realizations"]:
            if (
                verdicts[r["realizer"]]["status"] == "Supported"
                and verdicts[r["target"]]["status"] == "Supported"
            ):
                realizer_map.setdefault(r["realizer"], []).append(r["target"])

        spec_map = {}
        for s in p["active_specializations"]:
            if (
                verdicts[s["sub"]]["status"] == "Supported"
                and verdicts[s["super"]]["status"] == "Supported"
            ):
                spec_map.setdefault(s["sub"], []).append(s["super"])

        for k in focus:
            if k in realizer_map:
                verdicts[k]["realizes"] = sorted(set(realizer_map[k]))
            if k in spec_map:
                verdicts[k]["specializes"] = sorted(set(spec_map[k]))

        results[c.cid] = {
            "cid": c.cid,
            "label": c.label,
            "candidate_context": c.candidate_context,
            "focus_concepts": c.focus_concepts,
            "verdicts": {k: verdicts[k] for k in focus},
            "all_verdicts": verdicts,
            "adoption_status": p["adoption_status"],
            "predicate_conflicts": sorted(p["predicate_conflicts"]),
            "active_cues": p["active_cues"],
            "retracted_cues": p["retracted_cues"],
            "derived_facts": p["derived_facts"],
            "known_predicates": sorted(p["hard"]),
            "active_realizations": p["active_realizations"],
            "active_specializations": p["active_specializations"],
            "context_splits": p["context_splits"],
            "next_questions": [],
        }

    # Dynamic Next-Question Ranking via batched Clingo what-if probes
    if rank_questions:
        for c in candidates:
            res = results[c.cid]
            ranked = rank_next_questions(c, res, candidates, links, meta)
            res["next_questions"] = ranked

    return results


def rank_next_questions(
    cand: CandidateInput,
    cand_result: dict[str, Any],
    all_candidates: list[CandidateInput],
    links: list[tuple[str, str, str]],
    meta: dict[str, Any],
    top_k: int = 5,
) -> list[dict[str, Any]]:
    """Rank highest-leverage next questions using surviving Clingo answer sets.

    Uses minimax remaining ambiguity + expected settlement + concept-splitting bonus,
    weighted by respondent cost (domain expert observable questions strongly preferred first).
    """
    focus = (
        cand.focus_concepts if cand.focus_concepts else sorted(meta["concepts"].keys())
    )
    surviving = [
        k
        for k in focus
        if cand_result["all_verdicts"][k]["status"] in ("Open", "Plausible", "Deferred")
    ]
    if not surviving:
        return []

    # Predicates already hard-pinned on this candidate
    known_formal = set(cand_result["known_predicates"])
    known_obs = {op for op, _, _ in cand.obs_facts}

    # Find all unpinned test predicates needed by surviving concepts
    needed_formal: set[str] = set()
    for k in surviving:
        for crit in meta["criteria"].get(k, []):
            if crit["role"] in ("test", "any") and crit["pred"] not in known_formal:
                needed_formal.add(crit["pred"])

    if not needed_formal:
        return []

    # Candidate questions to probe:
    # 1. Observable domain expert questions whose bridge touches at least one needed_formal predicate
    obs_to_formal: dict[str, set[str]] = {}
    for b in meta["obs_bridges"]:
        if b["formal_pred"] in needed_formal and b["obs_pred"] not in known_obs:
            obs_to_formal.setdefault(b["obs_pred"], set()).add(b["formal_pred"])

    probes: list[dict[str, Any]] = []
    covered_by_observation: set[str] = set()
    for op in sorted(obs_to_formal.keys()):
        oq = meta["obs_questions"][op]
        probes.append(
            {
                "kind": "observable",
                "key": op,
                "prompt": oq["text"],
                "respondent": oq["role"],
                "cost": oq["cost"],
                "targets": sorted(obs_to_formal[op]),
            }
        )
        if oq["role"] == "domain_expert":
            covered_by_observation.update(obs_to_formal[op])

    # 2. Formal questions for needed predicates (especially those not already covered by a domain expert observable question,
    #    or developer questions for deferred boundaries)
    for fp in sorted(needed_formal):
        fq = meta["formal_questions"][fp]
        # Skip raw formal domain expert jargon if a humanized observable domain expert question already covers it cleanly
        if fq["role"] == "domain_expert" and fp in covered_by_observation:
            continue
        probes.append(
            {
                "kind": "formal",
                "key": fp,
                "prompt": fq["text"],
                "respondent": fq["role"],
                "cost": fq["cost"],
                "targets": [fp],
            }
        )

    if not probes:
        return []

    # Batch all what-if probes (yes & no) into ONE Clingo cautious call!
    # Include any already-derived facts on `cand` (e.g. from cross-candidate links) so probes are self-contained.
    base_direct = list(cand.direct_facts)
    for df in cand_result["derived_facts"]:
        if df["pred"] not in {p for p, _, _ in base_direct}:
            base_direct.append((df["pred"], df["val"], f"derived:{df['rule_id']}"))

    prog_lines: list[str] = []
    probe_ids: list[tuple[int, str, str]] = []  # (probe_idx, branch_val, probe_cid)
    for i, pr in enumerate(probes):
        for val in ("yes", "no"):
            pcid = f"probe_{i}_{val}"
            probe_ids.append((i, val, pcid))
            pc = CandidateInput(
                cid=pcid,
                direct_facts=list(base_direct),
                obs_facts=list(cand.obs_facts),
                policy_status=cand.policy_status,
                policy_status_src=cand.policy_status_src,
            )
            if pr["kind"] == "observable":
                pc.obs_facts.append((pr["key"], val, "probe"))
            else:
                pc.direct_facts.append((pr["key"], val, "probe"))
            prog_lines.extend(candidate_to_lp(pc))

    probe_json = run_clingo(
        BASE_FILES,
        stdin_program="\n".join(prog_lines) + "\n",
        extra_args=["--enum-mode=cautious", "--quiet=1"],
    )
    atoms = extract_atoms(probe_json)

    settled_sup: dict[str, set[str]] = {}
    settled_con: dict[str, set[str]] = {}
    settled_def: dict[str, set[str]] = {}
    probe_conflicts: set[str] = set()
    for atom in atoms:
        pred, args = parse_atom(atom)
        if pred == "supported_in_world":
            settled_sup.setdefault(args[0], set()).add(args[1])
        elif pred == "contradicted_in_world":
            settled_con.setdefault(args[0], set()).add(args[1])
        elif pred == "deferred":
            settled_def.setdefault(args[0], set()).add(args[1])
        elif pred == "conflict":
            probe_conflicts.add(args[0])

    surviving_set = set(surviving)
    n_surv = len(surviving_set)
    # Check whether ALL surviving concepts are already Deferred
    all_deferred = all(
        cand_result["all_verdicts"][k]["status"] == "Deferred" for k in surviving
    )
    arch_deferred = all_deferred and all(
        k in ("aggregate", "aggregate_root") for k in surviving
    )
    is_proposed = cand_result.get("adoption_status") == "proposed"

    weights = {key: n / 4 for key, n in meta["weight"].items()}
    ranked_items: list[dict[str, Any]] = []
    for i, pr in enumerate(probes):
        y_id = f"probe_{i}_yes"
        n_id = f"probe_{i}_no"

        # Skip incoherent questions where either answer directly contradicts already-known hard facts
        if y_id in probe_conflicts or n_id in probe_conflicts:
            continue

        # When all surviving concepts are architecturally deferred (Aggregate / Aggregate Root),
        # route directly to developer boundary questions rather than re-asking domain expert questions.
        if arch_deferred and pr["respondent"] == "domain_expert":
            continue

        y_sup = settled_sup.get(y_id, set()) & surviving_set
        y_con = settled_con.get(y_id, set()) & surviving_set
        y_def = settled_def.get(y_id, set()) & surviving_set
        n_sup = settled_sup.get(n_id, set()) & surviving_set
        n_con = settled_con.get(n_id, set()) & surviving_set
        n_def = settled_def.get(n_id, set()) & surviving_set

        # Newly settled counts (if already deferred, only count actual Supported/Contradicted as progress)
        if all_deferred:
            y_settled = len(y_sup | y_con)
            n_settled = len(n_sup | n_con)
        else:
            y_settled = len(y_sup | y_con | y_def)
            n_settled = len(n_sup | n_con | n_def)

        rem_yes = n_surv - y_settled
        rem_no = n_surv - n_settled
        minimax_rem = max(rem_yes, rem_no)
        minimax_gain = n_surv - minimax_rem
        expected_gain = (y_settled + n_settled) / 2.0

        # Direct split bonus: answering yes contradicts >=1 concept AND answering no contradicts >=1 different concept
        split_bonus = weights["split"] if (y_con and n_con and y_con != n_con) else 0.0
        # Ratification priority when policy is explicitly Proposed (e.g., Y10)
        ratify_bonus = (
            weights["ratify"]
            if (is_proposed and "policy_adopted" in pr["targets"])
            else 0.0
        )
        # Progress floor for multi-test concepts where one answer makes partial progress without yet settling
        progress_floor = weights["progress"] * len(pr["targets"])

        raw_leverage = (
            weights["minimax"] * minimax_gain
            + weights["expected"] * expected_gain
            + split_bonus
            + ratify_bonus
            + progress_floor
        )
        # Prefer questions that actually settle >=1 concept on at least one branch over 0-settlement probes
        settles_any = 0 if (y_settled > 0 or n_settled > 0) else 1
        # Strongly prefer domain expert-answerable questions whenever any domain expert question settles ambiguity
        role_tier = meta["turn_order"][pr["respondent"]]
        weighted_score = round(raw_leverage * (10.0 / pr["cost"]), 3)

        ranked_items.append(
            {
                "key": pr["key"],
                "kind": pr["kind"],
                "respondent": pr["respondent"],
                "participant": pr["respondent"],
                "space": meta["space"][pr["key"]],
                "cost_provenance": "convention",
                "cost": pr["cost"],
                "prompt": pr["prompt"],
                "targets": pr["targets"],
                "minimax_remaining": minimax_rem,
                "minimax_gain": minimax_gain,
                "expected_settled": round(expected_gain, 2),
                "split_bonus": split_bonus,
                "score": weighted_score,
                "settles_any": settles_any,
                "role_tier": role_tier,
                "if_yes": {
                    "supported": sorted(y_sup),
                    "contradicted": sorted(y_con),
                    "deferred": sorted(y_def),
                },
                "if_no": {
                    "supported": sorted(n_sup),
                    "contradicted": sorted(n_con),
                    "deferred": sorted(n_def),
                },
            }
        )

    # Sort: settles >=1 concept first, then domain expert-answerable first (unless architecturally deferred), then highest score
    ranked_items.sort(
        key=lambda x: (
            x["settles_any"],
            0 if arch_deferred else x["role_tier"],
            -x["score"],
            x["minimax_remaining"],
            x["cost"],
            x["key"],
        )
    )
    for item in ranked_items:
        item.pop("role_tier", None)
        item.pop("settles_any", None)
    return ranked_items[:top_k]


def run_self_audit(verbose: bool = True) -> bool:
    """Run the automated Clingo metamodel self-audit."""
    meta = load_metamodel_metadata()
    n_concepts = len(meta["concepts"])
    all_passed = True
    checks: list[tuple[str, bool, str]] = []

    # 1. Structural audit (audit.lp)
    paths = "".join(f"canonical_file({asp_quote(str(f))}).\n" for f in CANONICAL)
    struct_json = run_clingo(MODEL + [ENGINE / "ownership.lp", AUDIT_FILE], paths)
    struct_atoms = extract_atoms(struct_json)
    ok_struct = struct_json["Result"] == "SATISFIABLE" and not struct_atoms
    checks.append(
        (
            "Structural & Reachability Audit (predicates, tests, citations, DAG acyclicity, bridges)",
            ok_struct,
            "0 issues, 0 uncited canonical items, 0 convention leaks"
            if ok_struct
            else f"Issues found: {struct_atoms}",
        )
    )

    # 2. Concept Satisfiability (all 38 concepts supported in >=1 conflict-free world)
    brave_json = run_clingo(
        BASE_FILES,
        stdin_program="candidate(empty).\n",
        extra_args=["--enum-mode=brave", "--quiet=1"],
    )
    brave_sup = {
        parse_atom(a)[1][1]
        for a in extract_atoms(brave_json)
        if a.startswith("supported_in_world(")
    }
    unsat_concepts = sorted(set(meta["concepts"].keys()) - brave_sup)
    ok_sat = len(unsat_concepts) == 0 and len(brave_sup) == n_concepts
    checks.append(
        (
            f"Concept Satisfiability ({len(brave_sup)}/{n_concepts} concepts satisfiable)",
            ok_sat,
            f"All {n_concepts} concepts have >=1 consistent supporting world"
            if ok_sat
            else f"Unsatisfiable concepts: {unsat_concepts}",
        )
    )

    # 3. Empty-Evidence Neutrality (0 cautiously Supported, 0 cautiously Contradicted)
    cautious_json = run_clingo(
        BASE_FILES,
        stdin_program="candidate(empty).\n",
        extra_args=["--enum-mode=cautious", "--quiet=1"],
    )
    cautious_atoms = extract_atoms(cautious_json)
    forced_sup = [a for a in cautious_atoms if a.startswith("supported_in_world(")]
    forced_con = [a for a in cautious_atoms if a.startswith("contradicted_in_world(")]
    ok_neutral = (
        cautious_json["Result"] == "SATISFIABLE" and not forced_sup and not forced_con
    )
    checks.append(
        (
            "Empty-Evidence Neutrality (all 38 concepts Open with zero evidence)",
            ok_neutral,
            "0 forced Supported, 0 forced Contradicted"
            if ok_neutral
            else f"Forced sup={forced_sup}, con={forced_con}",
        )
    )

    # 4. Incompatibility Soundness (UNSAT proof across all conflict-free worlds)
    incompat_json = run_clingo(
        BASE_FILES + [AUDIT_FILE], "candidate(audit). prove(incompatibility)."
    )
    ok_incompat = incompat_json["Result"] == "UNSATISFIABLE"
    checks.append(
        (
            f"Incompatibility Soundness ({len(meta['relations']['incompatible'])} pairs, Clingo UNSAT proof)",
            ok_incompat,
            "PROVEN UNSAT: no conflict-free world supports any incompatible pair"
            if ok_incompat
            else f"Counterexample: {extract_atoms(incompat_json)}",
        )
    )

    # 5. Specialization Soundness (UNSAT proof across all conflict-free worlds)
    spec_json = run_clingo(
        BASE_FILES + [AUDIT_FILE], "candidate(audit). prove(specialization)."
    )
    ok_spec = spec_json["Result"] == "UNSATISFIABLE"
    checks.append(
        (
            f"Specialization Soundness ({len(meta['relations']['specializes'])} edges, Clingo UNSAT proof)",
            ok_spec,
            "PROVEN UNSAT: every specializes(Sub, Super) is entailed in all worlds"
            if ok_spec
            else f"Counterexample: {extract_atoms(spec_json)}",
        )
    )

    contract = run_clingo(
        BASE_FILES + [AUDIT_FILE], "candidate(audit). prove(contract)."
    )
    checks.append(
        (
            "Assertion alternatives and standing Invariant",
            contract["Result"] == "UNSATISFIABLE",
            f"Clingo counterexample search: {contract['Result']}",
        )
    )

    # 6. Conflict Safety & Defeasible Cue Retraction Regression
    conflict_cand = CandidateInput(
        cid="conflict_test",
        focus_concepts=[
            "entity",
            "value_object",
            "anticorruption_layer",
            "separate_ways",
        ],
        direct_facts=[
            ("identity", "yes", "tracked individually"),
            ("identity", "no", "interchangeable"),
            ("translation", "yes", "translation layer"),
            ("connected", "no", "separate ways"),
        ],
        cues=[("continuity", "yes", "cue_test", "engine hours")],
    )
    retract_cand = CandidateInput(
        cid="retract_test",
        focus_concepts=["query", "command"],
        direct_facts=[("changes_state", "yes", "updates record")],
        cues=[("changes_state", "no", "cue_ro", "screen display")],
    )
    res_reg = evaluate_candidates(
        [conflict_cand, retract_cand], meta=meta, rank_questions=False
    )
    c_res = res_reg["conflict_test"]
    r_res = res_reg["retract_test"]
    ok_conflict = (
        "identity" in c_res["predicate_conflicts"]
        and "connected" in c_res["predicate_conflicts"]
        and "translation" in c_res["predicate_conflicts"]
        and c_res["verdicts"]["entity"]["status"] == "Conflict"
        and c_res["verdicts"]["value_object"]["status"] == "Conflict"
        and c_res["verdicts"]["separate_ways"]["status"] == "Conflict"
        and any(rc["rule_id"] == "cue_ro" for rc in r_res["retracted_cues"])
        and r_res["verdicts"]["query"]["status"] == "Contradicted"
    )
    checks.append(
        (
            "Conflict Safety (never UNSAT) & Defeasible Cue Retraction",
            ok_conflict,
            "Contradictory facts produce explicit conflict/2; contradicted cues retract cleanly"
            if ok_conflict
            else f"Unexpected: conflict={c_res['predicate_conflicts']}, retracted={r_res['retracted_cues']}",
        )
    )

    for name, ok, detail in checks:
        all_passed = all_passed and ok
        if verbose:
            mark = "PASS" if ok else "FAIL"
            print(f"[{mark}] {name}\n       {detail}")
    return all_passed


def main() -> int:
    parser = argparse.ArgumentParser(description="ArcLint Clingo DDD Classifier")
    sub = parser.add_subparsers(dest="cmd", required=True)

    sub.add_parser("audit", help="Run automated Clingo metamodel self-audit")

    classify = sub.add_parser("classify", help="Classify a JSON candidate batch")
    classify.add_argument("input_json", type=Path)
    classify.add_argument("--no-rank", action="store_true")
    export = sub.add_parser("export-catalog", help="Project the Clingo model")
    for command in (classify, export):
        command.add_argument("--out", type=Path)
        command.add_argument("--format", choices=["json", "yaml"], default="json")
    inspect = sub.add_parser("inspect", help="Read a concept card")
    inspect.add_argument("concept")
    args = parser.parse_args()
    if args.cmd == "audit":
        return 0 if run_self_audit() else 1

    meta = load_metamodel_metadata()
    if args.cmd == "inspect":
        if args.concept not in meta["concepts"]:
            parser.error(f"Unknown concept {args.concept}")
        sys.stdout.write(views.card(views.catalog(meta), args.concept))
        return 0
    if args.cmd == "export-catalog":
        data = views.catalog(meta)
    else:
        raw = json.loads(args.input_json.read_text())
        candidates = [CandidateInput(**c) for c in raw["candidates"]]
        try:
            data = evaluate_candidates(
                candidates, raw.get("links"), meta, not args.no_rank
            )
        except ValueError as exc:
            parser.error(str(exc))
    output = views.render(data, args.format)
    if args.out:
        args.out.write_text(output)
    else:
        sys.stdout.write(output)
    return 0


if __name__ == "__main__":
    sys.exit(main())
