#!/usr/bin/env python3
"""ArcLint DDD Classifier — Clingo (ASP) Runner, Self-Audit & Next-Question Ranker.

Uses Clingo (pinned via `mise` as `conda:clingo`) with zero external Python dependencies.
"""

from __future__ import annotations

import argparse
import json
import re
import shutil
import subprocess
import sys
from dataclasses import dataclass, field
from pathlib import Path
from typing import Any

HERE = Path(__file__).resolve().parent
BASE_FILES = [
    HERE / "sources.lp",
    HERE / "metamodel.lp",
    HERE / "questions.lp",
    HERE / "bridges.lp",
    HERE / "relations.lp",
    HERE / "engine.lp",
]
AUDIT_FILE = HERE / "audit.lp"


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
    probe = """
    #show concept/6.
    #show effective_criterion/4.
    #show formal_question/4.
    #show obs_question/4.
    #show obs_bridge/5.
    #show citation/6.
    #show specializes/2.
    #show incompatible/2.
    #show can_realize/2.
    #show can_contain/2.
    #show can_cause/2.
    """
    data = run_clingo(BASE_FILES[:-1], stdin_program=probe)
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
    for atom in atoms:
        pred, args = parse_atom(atom)
        if pred == "concept":
            k, title, grp, phase, summary, mapping = args
            meta["concepts"][k] = {
                "key": k,
                "title": title,
                "group": grp,
                "phase": phase,
                "summary": summary,
                "metamodel_mapping": mapping,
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
    return meta


@dataclass
class CandidateInput:
    cid: str
    label: str = ""
    focus_concepts: list[str] = field(default_factory=list)
    direct_facts: list[tuple[str, str, str]] = field(default_factory=list)  # (pred, yes|no, src)
    obs_facts: list[tuple[str, str, str]] = field(default_factory=list)  # (obs_pred, yes|no, src)
    cues: list[tuple[str, str, str, str]] = field(default_factory=list)  # (pred, yes|no, rule_id, src)
    obs_cues: list[tuple[str, str, str]] = field(default_factory=list)  # (obs_pred, yes|no, src)
    policy_status: str | None = None  # e.g. "proposed"
    policy_status_src: str = ""


def candidate_to_lp(cand: CandidateInput, cid_override: str | None = None) -> list[str]:
    cid = cid_override or cand.cid
    lines = [f"candidate({cid})."]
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

    prog_lines: list[str] = []
    for c in candidates:
        prog_lines.extend(candidate_to_lp(c))
    prog_lines.extend(links_to_lp(links))
    base_prog = "\n".join(prog_lines) + "\n"

    # Pass 1: Strict Cautious (holds in ALL consistent worlds)
    cautious_json = run_clingo(
        BASE_FILES, stdin_program=base_prog, extra_args=["--enum-mode=cautious"]
    )
    if cautious_json["Result"] != "SATISFIABLE":
        raise RuntimeError(f"Unexpected UNSAT in strict cautious pass: {cautious_json}")
    cautious_atoms = extract_atoms(cautious_json)

    # Pass 2: Strict Brave (holds in AT LEAST ONE consistent world)
    brave_json = run_clingo(
        BASE_FILES, stdin_program=base_prog, extra_args=["--enum-mode=brave"]
    )
    brave_atoms = extract_atoms(brave_json)

    # Pass 3: Defeasible Cued Cautious (holds in ALL worlds when non-contradicted cues apply)
    cued_json = run_clingo(
        BASE_FILES,
        stdin_program=base_prog + "use_cues.\n",
        extra_args=["--enum-mode=cautious"],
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
            "cued_contradicted": set(),
            "concept_conflicts": set(),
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

    for atom in cautious_atoms:
        pred, args = parse_atom(atom)
        if pred == "supported_in_world" and args[0] in parsed:
            parsed[args[0]]["cautious_supported"].add(args[1])
        elif pred == "contradicted_in_world" and args[0] in parsed:
            parsed[args[0]]["cautious_contradicted"].add(args[1])
        elif pred == "concept_conflict" and args[0] in parsed:
            parsed[args[0]]["concept_conflicts"].add(args[1])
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
        elif pred == "contradicted_in_world" and args[0] in parsed:
            parsed[args[0]]["cued_contradicted"].add(args[1])

    # Assemble final verdicts per candidate
    all_concepts = sorted(meta["concepts"].keys())
    results: dict[str, Any] = {}
    for c in candidates:
        p = parsed[c.cid]
        verdicts: dict[str, dict[str, Any]] = {}
        for k in all_concepts:
            if k in p["concept_conflicts"]:
                status = "Conflict"
            elif k in p["cautious_contradicted"]:
                status = "Contradicted"
            elif k in p["cautious_supported"]:
                status = "Supported"
            elif k in p["deferred"]:
                status = "Deferred"
            elif k in p["cued_supported"] and k in p["brave_supported"]:
                status = "Plausible"
            else:
                status = "Open"

            entry: dict[str, Any] = {
                "concept": k,
                "title": meta["concepts"][k]["title"],
                "status": status,
            }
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
            if verdicts[r["realizer"]]["status"] == "Supported" and verdicts[r["target"]]["status"] == "Supported":
                realizer_map.setdefault(r["realizer"], []).append(r["target"])

        spec_map = {}
        for s in p["active_specializations"]:
            if verdicts[s["sub"]]["status"] == "Supported" and verdicts[s["super"]]["status"] == "Supported":
                spec_map.setdefault(s["sub"], []).append(s["super"])

        for k in focus:
            if k in realizer_map:
                verdicts[k]["realizes"] = sorted(set(realizer_map[k]))
            if k in spec_map:
                verdicts[k]["specializes"] = sorted(set(spec_map[k]))

        results[c.cid] = {
            "cid": c.cid,
            "label": c.label,
            "focus_concepts": c.focus_concepts,
            "verdicts": {k: verdicts[k] for k in focus},
            "all_verdicts": verdicts,
            "adoption_status": p["adoption_status"],
            "predicate_conflicts": sorted(p["predicate_conflicts"]),
            "active_cues": p["active_cues"],
            "retracted_cues": p["retracted_cues"],
            "derived_facts": p["derived_facts"],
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
    weighted by respondent cost (PM observable questions strongly preferred first).
    """
    focus = cand.focus_concepts if cand.focus_concepts else sorted(meta["concepts"].keys())
    surviving = [
        k
        for k in focus
        if cand_result["all_verdicts"][k]["status"] in ("Open", "Plausible", "Deferred")
    ]
    if not surviving:
        return []

    # Predicates already hard-pinned on this candidate
    known_formal = {p for p, _, _ in cand.direct_facts}
    known_formal.update(df["pred"] for df in cand_result["derived_facts"])
    known_obs = {op for op, _, _ in cand.obs_facts}

    # Find all unpinned test predicates needed by surviving concepts
    needed_formal: set[str] = set()
    for k in surviving:
        for crit in meta["criteria"].get(k, []):
            if crit["role"] == "test" and crit["pred"] not in known_formal:
                needed_formal.add(crit["pred"])

    if not needed_formal:
        return []

    # Candidate questions to probe:
    # 1. Observable PM questions whose bridge touches at least one needed_formal predicate
    obs_to_formal: dict[str, set[str]] = {}
    for b in meta["obs_bridges"]:
        if b["formal_pred"] in needed_formal and b["obs_pred"] not in known_obs:
            obs_to_formal.setdefault(b["obs_pred"], set()).add(b["formal_pred"])

    probes: list[dict[str, Any]] = []
    covered_by_pm_obs: set[str] = set()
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
        if oq["role"] == "pm":
            covered_by_pm_obs.update(obs_to_formal[op])

    # 2. Formal questions for needed predicates (especially those not already covered by a PM observable question,
    #    or developer/architect questions for deferred boundaries)
    for fp in sorted(needed_formal):
        fq = meta["formal_questions"][fp]
        # Skip raw formal PM jargon if a humanized observable PM question already covers it cleanly
        if fq["role"] == "pm" and fp in covered_by_pm_obs:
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
        extra_args=["--enum-mode=cautious"],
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

    ranked_items: list[dict[str, Any]] = []
    for i, pr in enumerate(probes):
        y_id = f"probe_{i}_yes"
        n_id = f"probe_{i}_no"

        # Skip incoherent questions where either answer directly contradicts already-known hard facts
        if y_id in probe_conflicts or n_id in probe_conflicts:
            continue

        # When all surviving concepts are architecturally deferred (Aggregate / Aggregate Root),
        # route directly to architect/developer boundary questions rather than re-asking PM questions.
        if arch_deferred and pr["respondent"] == "pm":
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
        split_bonus = 1.5 if (y_con and n_con and y_con != n_con) else 0.0
        # Ratification priority when policy is explicitly Proposed (e.g., Y10)
        ratify_bonus = 1.5 if (is_proposed and "policy_adopted" in pr["targets"]) else 0.0
        # Progress floor for multi-test concepts where one answer makes partial progress without yet settling
        progress_floor = 0.25 * len(pr["targets"])

        raw_leverage = 2.0 * minimax_gain + expected_gain + split_bonus + ratify_bonus + progress_floor
        # Prefer questions that actually settle >=1 concept on at least one branch over 0-settlement probes
        settles_any = 0 if (y_settled > 0 or n_settled > 0) else 1
        # Strongly prefer PM-answerable questions whenever any PM question settles ambiguity
        role_tier = 0 if pr["respondent"] == "pm" else (1 if pr["respondent"] == "shared" else 2)
        weighted_score = round(raw_leverage * (10.0 / pr["cost"]), 3)

        ranked_items.append(
            {
                "key": pr["key"],
                "kind": pr["kind"],
                "respondent": pr["respondent"],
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

    # Sort: settles >=1 concept first, then PM-answerable first (unless architecturally deferred), then highest score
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
    """Run the 6-part automated Clingo metamodel self-audit."""
    meta = load_metamodel_metadata()
    n_concepts = len(meta["concepts"])
    all_passed = True
    checks: list[tuple[str, bool, str]] = []

    # 1. Structural audit (audit.lp)
    struct_json = run_clingo(BASE_FILES[:-1] + [AUDIT_FILE])
    struct_atoms = extract_atoms(struct_json)
    ok_struct = len(struct_atoms) == 0
    checks.append(
        (
            "Structural & Reachability Audit (predicates, tests, citations, DAG acyclicity, bridges)",
            ok_struct,
            "0 issues" if ok_struct else f"Issues found: {struct_atoms}",
        )
    )

    # 2. Concept Satisfiability (all 38 concepts supported in >=1 conflict-free world)
    brave_json = run_clingo(
        BASE_FILES, stdin_program="candidate(empty).\n", extra_args=["--enum-mode=brave"]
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
        BASE_FILES, stdin_program="candidate(empty).\n", extra_args=["--enum-mode=cautious"]
    )
    cautious_atoms = extract_atoms(cautious_json)
    forced_sup = [a for a in cautious_atoms if a.startswith("supported_in_world(")]
    forced_con = [a for a in cautious_atoms if a.startswith("contradicted_in_world(")]
    ok_neutral = not forced_sup and not forced_con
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
    incompat_prog = """
    candidate(audit).
    bad(A, B) :- incompatible_sym(A, B), supported_in_world(audit, A), supported_in_world(audit, B).
    :- not bad(_, _).
    #show bad/2.
    """
    incompat_json = run_clingo(BASE_FILES, stdin_program=incompat_prog)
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
    spec_prog = """
    candidate(audit).
    bad(Sub, Super) :- specializes(Sub, Super), supported_in_world(audit, Sub), not supported_in_world(audit, Super).
    :- not bad(_, _).
    #show bad/2.
    """
    spec_json = run_clingo(BASE_FILES, stdin_program=spec_prog)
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

    # 6. Conflict Safety & Defeasible Cue Retraction Regression
    conflict_cand = CandidateInput(
        cid="conflict_test",
        focus_concepts=["entity", "value_object", "anticorruption_layer", "separate_ways"],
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

    p_cls = sub.add_parser("classify", help="Classify candidates from a JSON file")
    p_cls.add_argument("input_json", type=Path, help="Path to JSON file with candidates and links")
    p_cls.add_argument("--no-rank", action="store_true", help="Skip next-question ranking")

    args = parser.parse_args()
    if args.cmd == "audit":
        ok = run_self_audit(verbose=True)
        return 0 if ok else 1
    if args.cmd == "classify":
        raw = json.loads(args.input_json.read_text())
        cands = [
            CandidateInput(
                cid=c["cid"],
                label=c.get("label", ""),
                focus_concepts=c.get("focus_concepts", []),
                direct_facts=[tuple(x) for x in c.get("direct_facts", [])],
                obs_facts=[tuple(x) for x in c.get("obs_facts", [])],
                cues=[tuple(x) for x in c.get("cues", [])],
                obs_cues=[tuple(x) for x in c.get("obs_cues", [])],
                policy_status=c.get("policy_status"),
                policy_status_src=c.get("policy_status_src", ""),
            )
            for c in raw.get("candidates", [])
        ]
        links = [tuple(x) for x in raw.get("links", [])]
        res = evaluate_candidates(cands, links=links, rank_questions=not args.no_rank)
        print(json.dumps(res, indent=2))
        return 0
    return 0


if __name__ == "__main__":
    sys.exit(main())
