#!/usr/bin/env python3
"""ArcLint DDD Classifier: Clingo (ASP) Runner, Self-Audit & Next-Question Ranker.

Uses Clingo (pinned via `mise` as `conda:clingo`) with PyYAML for human views.
"""

from __future__ import annotations

import argparse
from collections import defaultdict
from concurrent.futures import ThreadPoolExecutor
from dataclasses import dataclass, field
from functools import lru_cache
import json
from pathlib import Path
import re
import shutil
import subprocess
import sys
from typing import Any

import views

HERE = Path(__file__).resolve().parent
CANONICAL = sorted((HERE / "canonical").glob("*.lp"))
INTERVIEW = sorted((HERE / "conventions").glob("*.lp"))
ENGINE = HERE / "engine"
MODEL = CANONICAL + INTERVIEW + [ENGINE / "reasoning.lp"]
BASE_FILES = MODEL + [ENGINE / "engine.lp"]
AUDIT_FILE = ENGINE / "audit.lp"


@lru_cache(maxsize=1)
def clingo_cmd() -> tuple[str, ...]:
    """Resolve `clingo` once per process (avoid repeating `mise exec` overhead)."""
    direct = shutil.which("clingo")
    if direct:
        return (direct,)
    if shutil.which("mise"):
        proc = subprocess.run(
            ["mise", "which", "clingo"],
            text=True,
            capture_output=True,
            check=False,
        )
        resolved = proc.stdout.strip()
        if proc.returncode == 0 and resolved and Path(resolved).is_file():
            return (resolved,)
        return ("mise", "exec", "--", "clingo")
    raise RuntimeError("clingo not found on PATH and mise is unavailable")


def run_clingo(
    lp_files: list[Path],
    stdin_program: str = "",
    extra_args: list[str] | None = None,
) -> dict[str, Any]:
    """Run Clingo with JSON output (`--outf=2`) and return parsed JSON."""
    cmd = [*clingo_cmd(), "-Wno-atom-undefined", "--outf=2"]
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
    cand_abduct_prog: str,
    cid: str,
    concept: str,
    direction: str,
    meta: dict[str, Any],
    max_models: int = 16,
) -> list[list[dict[str, str]]]:
    """Enumerate all cardinality-minimal witness sets for one (cid, concept, direction),
    sorted by total interview ask cost (lowest effort first)."""
    probe = (
        cand_abduct_prog
        + "custom_request.\n"
        + "enumerate_all.\n"
        + f"request({cid},{concept},{direction}).\n"
    )
    sol = run_clingo(
        MODEL + [ENGINE / "abduction.lp"],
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
    """Query Clingo directly for concept metadata, criteria, questions, and citations."""
    data = run_clingo(MODEL + [ENGINE / "projection.lp"])
    atoms = extract_atoms(data)
    meta: dict[str, Any] = {
        "concepts": {},
        "criteria": {},
        "formal_questions": {},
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
    cues: list[tuple[str, str, str, str]] = field(
        default_factory=list
    )  # (pred, yes|no, rule_id, src)
    candidate_context: str | None = None


def validate_batch(candidates, links, meta):
    """Only identifiers and known answers may enter unquoted ASP positions."""
    ids = {c.cid for c in candidates}
    if len(ids) != len(candidates) or not ids:
        raise ValueError("Supply at least one candidate, each with a distinct id")
    for c in candidates:
        if not re.fullmatch("[a-z][A-Za-z0-9_]*", c.cid):
            raise ValueError(f"Invalid candidate id {c.cid!r}")
        if set(c.focus_concepts) - meta["concepts"].keys():
            raise ValueError(f"Unknown focus concept for {c.cid}")
        for answers in (c.direct_facts, c.cues):
            for p, v, *_ in answers:
                if p not in meta["formal_questions"] or v not in ("yes", "no"):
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
    for p, v, rid, src in cand.cues:
        lines.append(f"cue({cid}, {p}, {v}, {rid}, {asp_quote(src)}).")
    return lines


def links_to_lp(links: list[tuple[str, str, str]]) -> list[str]:
    return [f"candidate_link({src}, {kind}, {dst})." for src, kind, dst in links]


def trace_graph(atoms):
    """Project the solver's finite graph, preserving shared edges."""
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


def _collect_link_diagnostics(
    candidates: list[CandidateInput],
    links: list[tuple[str, str, str]],
    parsed: dict[str, dict[str, Any]],
) -> dict[str, list[str]]:
    """Surface clear explanations when caller-supplied links do not fire."""
    by_id = {c.cid: c for c in candidates}
    diags: dict[str, list[str]] = defaultdict(list)
    homonym_by_target: dict[str, list[str]] = defaultdict(list)
    root_by_agg: dict[str, list[str]] = defaultdict(list)

    for src, kind, dst in links:
        if kind == "homonym_splits":
            homonym_by_target[dst].append(src)
        elif kind == "root_candidate_of":
            root_by_agg[dst].append(src)

    for dst, sources in homonym_by_target.items():
        if parsed[dst]["context_splits"]:
            continue
        uniq_sources = sorted(set(sources))
        setting_sources = [
            s for s in uniq_sources if parsed[s]["pinned_hard"].get("setting") == "yes"
        ]
        reasons = []
        if len(uniq_sources) < 2:
            reasons.append("requires >=2 distinct source context candidates linked to target")
        elif len(setting_sources) < 2:
            missing = [s for s in uniq_sources if s not in setting_sources]
            reasons.append(
                f"source context(s) {', '.join(missing)} lack setting=yes (or model_boundary=yes)"
            )
        if parsed[dst]["pinned_hard"].get("shared_vocabulary") != "no":
            reasons.append("target lacks shared_vocabulary=no")
        if reasons:
            diags[dst].append(f"homonym_splits did not fire: {'; '.join(reasons)}")

    for src, kind, dst in links:
        if kind == "homonym_splits":
            continue
        ctx_s = by_id[src].candidate_context
        ctx_d = by_id[dst].candidate_context
        if ctx_s and ctx_d and ctx_s != ctx_d:
            diags[dst].append(
                f"{kind} ({src} -> {dst}) blocked by different candidate_context ({ctx_s} != {ctx_d})"
            )
            continue
        if kind == "root_candidate_of":
            derived_on_src = {
                (d["rule_id"], d["source"]) for d in parsed[src]["derived_facts"]
            }
            derived_on_dst = {
                (d["rule_id"], d["source"]) for d in parsed[dst]["derived_facts"]
            }
            if (
                ("xcand_agg_to_root", dst) not in derived_on_src
                and ("xcand_root_to_agg", src) not in derived_on_dst
                and parsed[dst]["pinned_hard"].get("one_root") == "yes"
                and parsed[src]["pinned_hard"].get("root_entity") != "yes"
            ):
                same_ctx_roots = [
                    r
                    for r in set(root_by_agg[dst])
                    if not (
                        by_id[r].candidate_context
                        and ctx_d
                        and by_id[r].candidate_context != ctx_d
                    )
                ]
                if len(same_ctx_roots) > 1:
                    diags[src].append(
                        f"root_candidate_of ({src} -> {dst}) did not designate root_entity: "
                        f"multiple competing root candidates ({', '.join(sorted(same_ctx_roots))})"
                    )
                elif "aggregate" not in parsed[dst]["cautious_supported"]:
                    diags[src].append(
                        f"root_candidate_of ({src} -> {dst}) did not designate root_entity: "
                        f"target aggregate {dst} is not fully Supported"
                    )
    return diags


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

    # Run Passes 1, 2, 3 concurrently (all 3 read the exact same base_prog!)
    has_any_cues = any(c.cues for c in candidates)
    with ThreadPoolExecutor(max_workers=3) as pool:
        f_cautious = pool.submit(
            run_clingo,
            BASE_FILES + [ENGINE / "trace.lp"],
            base_prog,
            ["--enum-mode=cautious", "--quiet=1"],
        )
        f_brave = pool.submit(
            run_clingo,
            BASE_FILES,
            base_prog,
            ["--enum-mode=brave", "--quiet=1"],
        )
        f_cued = (
            pool.submit(
                run_clingo,
                BASE_FILES + [ENGINE / "trace.lp"],
                base_prog + "use_cues.\n",
                ["--enum-mode=cautious", "--quiet=1"],
            )
            if has_any_cues
            else None
        )
        cautious_json = f_cautious.result()
        brave_json = f_brave.result()
        cued_json = f_cued.result() if f_cued is not None else cautious_json

    if cautious_json["Result"] != "SATISFIABLE":
        raise RuntimeError(f"Unexpected UNSAT in strict cautious pass: {cautious_json}")
    cautious_atoms = extract_atoms(cautious_json)

    if brave_json["Result"] != "SATISFIABLE":
        raise RuntimeError("Brave evaluation failed")
    brave_atoms = extract_atoms(brave_json)

    if cued_json["Result"] != "SATISFIABLE":
        raise RuntimeError(f"Unexpected UNSAT in cued cautious pass: {cued_json}")
    cued_atoms = extract_atoms(cued_json) if has_any_cues else cautious_atoms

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
            "concept_conflicts": set(),
            "pinned_hard": {},
            "hard": set(),
            "checks": defaultdict(list),
            "predicate_conflicts": set(),
            "deferred": {},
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
        elif pred == "concept_conflict" and args[0] in parsed:
            parsed[args[0]]["concept_conflicts"].add(args[1])
        elif pred == "pinned_hard" and args[0] in parsed:
            parsed[args[0]]["pinned_hard"][args[1]] = args[2]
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
        elif pred == "ev_hard" and args[0] in parsed:
            parsed[args[0]]["hard"].add(args[1])
        elif pred == "conflict" and args[0] in parsed:
            parsed[args[0]]["predicate_conflicts"].add(args[1])
        elif pred == "deferred" and args[0] in parsed:
            parsed[args[0]]["deferred"][args[1]] = args[2]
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

    # Build lightweight abduction facts (pinned_hard + conflict + verdicts) WITHOUT engine.lp's holds/3!
    all_concepts = sorted(meta["concepts"])
    cand_abduct_progs: dict[str, str] = {}
    summaries = ["#show verdict/3."]
    for c in candidates:
        cid = c.cid
        row = parsed[cid]
        c_lines = []
        for p_key, p_val in sorted(row["pinned_hard"].items()):
            c_lines.append(f"pinned_hard({cid},{p_key},{p_val}).")
        for p_key in sorted(row["predicate_conflicts"]):
            c_lines.append(f"conflict({cid},{p_key}).")
        cand_abduct_progs[cid] = "\n".join(c_lines) + "\n"
        summaries.extend(c_lines)
        for k in c.focus_concepts or all_concepts:
            summaries.append(f"focus_concept({cid},{k}).")
        for k in all_concepts:
            summaries.append(f"reviewing({cid},{k}).")
        for k in sorted(row["concept_conflicts"]):
            summaries.append(f"concept_conflict({cid},{k}).")
        for k, msg in sorted(row["deferred"].items()):
            summaries.append(f"deferred({cid},{k},{asp_quote(msg)}).")
        for key, predicate in (
            ("cautious_supported", "certain"),
            ("cautious_contradicted", "impossible"),
            ("brave_supported", "possible"),
            ("cued_supported", "with_cues"),
        ):
            summaries.extend(f"{predicate}({cid},{k})." for k in sorted(row[key]))

    solution = run_clingo(
        MODEL + [ENGINE / "abduction.lp"],
        "\n".join(summaries) + "\n",
        ["--opt-strategy=usc", "--quiet=1"],
    )
    if solution["Result"] not in ("SATISFIABLE", "OPTIMUM FOUND"):
        raise RuntimeError("No consistent abductive completion")
    statuses: dict[tuple[str, str], str] = {}
    witnesses: dict[tuple[str, str], dict[str, list[dict[str, str]]]] = defaultdict(
        lambda: {"prove": [], "refute": []}
    )
    for atom in sorted(extract_atoms(solution)):
        pred, args = parse_atom(atom)
        if pred == "verdict":
            cid, k, status = args
            statuses[cid, k] = status
        elif pred == "witness":
            cid, k, direction, test, value = args
            witnesses[cid, k][direction].append({"predicate": test, "value": value})

    # Enumerate all minimal backfill alternatives concurrently using lightweight abduction-only Clingo calls
    alt_jobs: list[tuple[str, str, str]] = []
    for c in candidates:
        if not c.focus_concepts:
            continue
        for k in c.focus_concepts:
            if statuses[c.cid, k] in ("Open", "Plausible", "Deferred"):
                alt_jobs.append((c.cid, k, "prove"))
                alt_jobs.append((c.cid, k, "refute"))

    alt_results: dict[tuple[str, str, str], list[list[dict[str, str]]]] = {}
    if alt_jobs:
        with ThreadPoolExecutor(max_workers=min(8, len(alt_jobs))) as pool:
            futs = {
                (cid, k, d): pool.submit(
                    enumerate_minimal_alternatives,
                    cand_abduct_progs[cid],
                    cid,
                    k,
                    d,
                    meta,
                )
                for cid, k, d in alt_jobs
            }
            for job_key, fut in futs.items():
                alt_results[job_key] = fut.result()

    strict_trace = trace_graph(cautious_atoms)
    cue_trace = trace_graph(cued_atoms)
    link_diags = _collect_link_diagnostics(candidates, links, parsed)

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
                        prove_alts = alt_results.get((c.cid, k, "prove"), [])
                        refute_alts = alt_results.get((c.cid, k, "refute"), [])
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
            elif status == "Conflict":
                c_preds = sorted(
                    {
                        crit["pred"]
                        for crit in meta["criteria"].get(k, [])
                        if crit["role"] in ("test", "any")
                        and crit["pred"] in p["predicate_conflicts"]
                    }
                )
                m_preds = sorted(
                    {
                        crit["pred"]
                        for crit in meta["criteria"].get(k, [])
                        if crit["role"] in ("test", "any")
                        and crit["pred"] not in p["hard"]
                    }
                )
                entry["conflicts"] = c_preds
                if m_preds:
                    entry["missing_criteria"] = m_preds
            if k in p["discuss_review"]:
                entry["discuss_review"] = p["discuss_review"][k]
            verdicts[k] = entry

        # Structured role summary for focus concepts (or all non-Open concepts)
        focus = c.focus_concepts if c.focus_concepts else all_concepts
        realizer_map: dict[str, list[str]] = {}
        for r in p["active_realizations"]:
            if (
                verdicts[r["realizer"]]["status"] == "Supported"
                and verdicts[r["target"]]["status"] == "Supported"
            ):
                realizer_map.setdefault(r["realizer"], []).append(r["target"])

        spec_map: dict[str, list[str]] = {}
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
            "predicate_conflicts": sorted(p["predicate_conflicts"]),
            "active_cues": p["active_cues"],
            "retracted_cues": p["retracted_cues"],
            "derived_facts": p["derived_facts"],
            "known_predicates": sorted(p["hard"]),
            "active_realizations": p["active_realizations"],
            "active_specializations": p["active_specializations"],
            "context_splits": p["context_splits"],
            "link_diagnostics": link_diags.get(c.cid, []),
            "next_questions": [],
        }

    # Dynamic Next-Question Ranking via ONE batched Clingo what-if call across all candidates
    if rank_questions:
        ranked_map = rank_all_next_questions(candidates, results, meta)
        for c in candidates:
            results[c.cid]["next_questions"] = ranked_map.get(c.cid, [])

    return results


def rank_all_next_questions(
    candidates: list[CandidateInput],
    results: dict[str, dict[str, Any]],
    meta: dict[str, Any],
    top_k: int = 5,
) -> dict[str, list[dict[str, Any]]]:
    """Rank highest-leverage next questions for all candidates in ONE batched Clingo pass."""
    cand_plans: list[dict[str, Any]] = []
    prog_lines: list[str] = []

    for c_idx, cand in enumerate(candidates):
        cand_result = results[cand.cid]
        focus = (
            cand.focus_concepts if cand.focus_concepts else sorted(meta["concepts"].keys())
        )
        surviving = [
            k
            for k in focus
            if cand_result["all_verdicts"][k]["status"] in ("Open", "Plausible", "Deferred")
        ]
        if not surviving:
            continue

        known_formal = set(cand_result["known_predicates"])
        needed_formal: set[str] = set()
        for k in surviving:
            for crit in meta["criteria"].get(k, []):
                if crit["role"] in ("test", "any") and crit["pred"] not in known_formal:
                    needed_formal.add(crit["pred"])
        if not needed_formal:
            continue

        probes: list[dict[str, Any]] = []
        for fp in sorted(needed_formal):
            fq = meta["formal_questions"][fp]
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

        base_direct = list(cand.direct_facts)
        existing_direct_preds = {p for p, _, _ in base_direct}
        for df in cand_result["derived_facts"]:
            if df["pred"] not in existing_direct_preds:
                base_direct.append((df["pred"], df["val"], f"derived:{df['rule_id']}"))
                existing_direct_preds.add(df["pred"])

        cand_probe_blocks: list[str] = []
        for p_idx, pr in enumerate(probes):
            for val in ("yes", "no"):
                pcid = f"probe_{c_idx}_{p_idx}_{val}"
                pc = CandidateInput(
                    cid=pcid,
                    direct_facts=list(base_direct) + [(pr["key"], val, "probe")],
                )
                cand_probe_blocks.append("\n".join(candidate_to_lp(pc)))
        prog_lines.extend(cand_probe_blocks)

        cand_plans.append(
            {
                "c_idx": c_idx,
                "cid": cand.cid,
                "cand_result": cand_result,
                "surviving": surviving,
                "probes": probes,
            }
        )

    if not cand_plans:
        return {}

    # Chunk independent probes into small parallel Clingo calls so cautious SAT stays linear.
    chunk_size = 16
    chunks = [
        "\n".join(prog_lines[i : i + chunk_size]) + "\n"
        for i in range(0, len(prog_lines), chunk_size)
    ]
    if len(chunks) == 1:
        atoms = extract_atoms(
            run_clingo(
                BASE_FILES,
                stdin_program=chunks[0],
                extra_args=["--enum-mode=cautious", "--quiet=1"],
            )
        )
    else:
        atoms = []
        with ThreadPoolExecutor(max_workers=min(8, len(chunks))) as pool:
            futs = [
                pool.submit(
                    run_clingo,
                    BASE_FILES,
                    chunk,
                    ["--enum-mode=cautious", "--quiet=1"],
                )
                for chunk in chunks
            ]
            for fut in futs:
                atoms.extend(extract_atoms(fut.result()))

    settled_sup: dict[str, set[str]] = {}
    settled_con: dict[str, set[str]] = {}
    settled_def: dict[str, set[str]] = {}
    probe_conflict_preds: dict[str, set[str]] = {}
    for atom in atoms:
        pred, args = parse_atom(atom)
        if pred == "supported_in_world":
            settled_sup.setdefault(args[0], set()).add(args[1])
        elif pred == "contradicted_in_world":
            settled_con.setdefault(args[0], set()).add(args[1])
        elif pred == "deferred":
            settled_def.setdefault(args[0], set()).add(args[1])
        elif pred == "conflict":
            probe_conflict_preds.setdefault(args[0], set()).add(args[1])

    weights = {key: n / 4 for key, n in meta["weight"].items()}
    out: dict[str, list[dict[str, Any]]] = {}

    for plan in cand_plans:
        c_idx = plan["c_idx"]
        cand_result = plan["cand_result"]
        surviving = plan["surviving"]
        surviving_set = set(surviving)
        n_surv = len(surviving_set)
        existing_conflicts = set(cand_result["predicate_conflicts"])
        all_deferred = all(
            cand_result["all_verdicts"][k]["status"] == "Deferred" for k in surviving
        )
        arch_deferred = all_deferred and all(
            k in ("aggregate", "aggregate_root") for k in surviving
        )

        ranked_items: list[dict[str, Any]] = []
        for p_idx, pr in enumerate(plan["probes"]):
            y_id = f"probe_{c_idx}_{p_idx}_yes"
            n_id = f"probe_{c_idx}_{p_idx}_no"

            # Skip only when a branch introduces a NEW conflict beyond pre-existing conflicts (fixes Bug #2)
            new_y_conflicts = probe_conflict_preds.get(y_id, set()) - existing_conflicts
            new_n_conflicts = probe_conflict_preds.get(n_id, set()) - existing_conflicts
            if new_y_conflicts or new_n_conflicts:
                continue

            if arch_deferred and pr["respondent"] == "domain_expert":
                continue

            y_sup = settled_sup.get(y_id, set()) & surviving_set
            y_con = settled_con.get(y_id, set()) & surviving_set
            y_def = settled_def.get(y_id, set()) & surviving_set
            n_sup = settled_sup.get(n_id, set()) & surviving_set
            n_con = settled_con.get(n_id, set()) & surviving_set
            n_def = settled_def.get(n_id, set()) & surviving_set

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

            split_bonus = weights["split"] if (y_con and n_con and y_con != n_con) else 0.0
            progress_floor = weights["progress"] * len(pr["targets"])

            raw_leverage = (
                weights["minimax"] * minimax_gain
                + weights["expected"] * expected_gain
                + split_bonus
                + progress_floor
            )
            settles_any = 0 if (y_settled > 0 or n_settled > 0) else 1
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
        out[plan["cid"]] = ranked_items[:top_k]

    return out


def run_self_audit(verbose: bool = True) -> bool:
    """Run the automated Clingo metamodel self-audit."""
    meta = load_metamodel_metadata()
    n_concepts = len(meta["concepts"])
    all_passed = True
    checks: list[tuple[str, bool, str]] = []

    paths = "".join(f"canonical_file({asp_quote(str(f))}).\n" for f in CANONICAL)
    with ThreadPoolExecutor(max_workers=6) as pool:
        f_struct = pool.submit(
            run_clingo, MODEL + [ENGINE / "ownership.lp", AUDIT_FILE], paths
        )
        f_brave = pool.submit(
            run_clingo, BASE_FILES, "candidate(empty).\n", ["--enum-mode=brave", "--quiet=1"]
        )
        f_cautious = pool.submit(
            run_clingo, BASE_FILES, "candidate(empty).\n", ["--enum-mode=cautious", "--quiet=1"]
        )
        f_incompat = pool.submit(
            run_clingo, BASE_FILES + [AUDIT_FILE], "candidate(audit). prove(incompatibility)."
        )
        f_spec = pool.submit(
            run_clingo, BASE_FILES + [AUDIT_FILE], "candidate(audit). prove(specialization)."
        )
        f_contract = pool.submit(
            run_clingo, BASE_FILES + [AUDIT_FILE], "candidate(audit). prove(contract)."
        )
        struct_json = f_struct.result()
        brave_json = f_brave.result()
        cautious_json = f_cautious.result()
        incompat_json = f_incompat.result()
        spec_json = f_spec.result()
        contract = f_contract.result()

    # 1. Structural audit (audit.lp)
    struct_atoms = extract_atoms(struct_json)
    ok_struct = struct_json["Result"] == "SATISFIABLE" and not struct_atoms
    checks.append(
        (
            "Structural & Canonical Purity Audit (predicates, tests, citations, DAG acyclicity, zero non-canonical gates)",
            ok_struct,
            "0 issues, 0 uncited canonical items, 0 non-canonical criteria or implications"
            if ok_struct
            else f"Issues found: {struct_atoms}",
        )
    )

    # 2. Concept Satisfiability (all 38 concepts supported in >=1 conflict-free world)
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
            "context_relation",
        ],
        direct_facts=[
            ("identity", "yes", "tracked individually"),
            ("identity", "no", "interchangeable"),
            ("translation", "yes", "translation layer"),
            ("connected", "no", "separate ways"),
        ],
        cues=[("continuity", "yes", "cue_test", "lifecycle tracking")],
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
        and c_res["verdicts"]["context_relation"]["status"] == "Open"
        and any(rc["rule_id"] == "cue_ro" for rc in r_res["retracted_cues"])
        and r_res["verdicts"]["query"]["status"] == "Contradicted"
    )
    checks.append(
        (
            "Conflict Safety (never UNSAT, no conflicted propagation) & Defeasible Cue Retraction",
            ok_conflict,
            "Contradictory facts produce explicit conflict/2 without one-sided propagation; contradicted cues retract cleanly"
            if ok_conflict
            else f"Unexpected: conflict={c_res['predicate_conflicts']}, ctx_rel={c_res['verdicts']['context_relation']['status']}, retracted={r_res['retracted_cues']}",
        )
    )

    for name, ok, detail in checks:
        all_passed = all_passed and ok
        if verbose:
            mark = "PASS" if ok else "FAIL"
            print(f"[{mark}] {name}\n       {detail}")
    return all_passed


def main() -> int:
    parser = argparse.ArgumentParser(
        description="ArcLint Clingo DDD Classifier",
        epilog=(
            "Black-box usage: run `classifier.py schema` for the input JSON contract, "
            "concept keys, and formal rule predicates; run `classifier.py classify "
            "input.json --format md` for a compact report. Do not read solver source files."
        ),
    )
    sub = parser.add_subparsers(dest="cmd", required=True)

    sub.add_parser("audit", help="Run automated Clingo metamodel self-audit")

    schema_cmd = sub.add_parser(
        "schema", help="Print the black-box input JSON contract and formal rule predicates"
    )
    schema_cmd.add_argument("--format", choices=["md", "json"], default="md")
    schema_cmd.add_argument("--out", type=Path)

    classify = sub.add_parser(
        "classify",
        help="Classify a JSON candidate batch (pass `-` for stdin; use `--format md` for compact output)",
    )
    classify.add_argument("input_json", help="Path to JSON input file, or `-` for stdin")
    classify.add_argument("--no-rank", action="store_true")
    classify.add_argument("--out", type=Path)
    classify.add_argument("--format", choices=["json", "yaml", "md"], default="json")

    export = sub.add_parser("export-catalog", help="Project the Clingo model")
    export.add_argument("--out", type=Path)
    export.add_argument("--format", choices=["json", "yaml"], default="json")

    inspect = sub.add_parser("inspect", help="Read a concept card")
    inspect.add_argument("concept")
    args = parser.parse_args()
    if args.cmd == "audit":
        return 0 if run_self_audit() else 1

    meta = load_metamodel_metadata()
    if args.cmd == "schema":
        output = (
            views.schema_markdown(meta)
            if args.format == "md"
            else views.render(views.schema_data(meta), "json")
        )
        if args.out:
            args.out.write_text(output)
        else:
            sys.stdout.write(output)
        return 0
    if args.cmd == "inspect":
        if args.concept not in meta["concepts"]:
            parser.error(f"Unknown concept {args.concept}")
        sys.stdout.write(views.card(views.catalog(meta), args.concept))
        return 0
    if args.cmd == "export-catalog":
        data = views.catalog(meta)
        output = views.render(data, args.format)
    else:
        raw_text = (
            sys.stdin.read()
            if args.input_json == "-"
            else Path(args.input_json).read_text()
        )
        raw = json.loads(raw_text)
        candidates = [CandidateInput(**c) for c in raw["candidates"]]
        try:
            data = evaluate_candidates(
                candidates, raw.get("links"), meta, not args.no_rank
            )
        except ValueError as exc:
            parser.error(str(exc))
        output = (
            views.classify_markdown(data)
            if args.format == "md"
            else views.render(data, args.format)
        )
    if args.out:
        args.out.write_text(output)
    else:
        sys.stdout.write(output)
    return 0


if __name__ == "__main__":
    sys.exit(main())
