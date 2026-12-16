"""Human views of solver atoms. No source files are parsed here."""

import json
from collections import defaultdict

import yaml


class CatalogDumper(yaml.SafeDumper):
    def ignore_aliases(self, data):
        return True


def render(data, fmt):
    if fmt == "json":
        return json.dumps(data, ensure_ascii=False, indent=2) + "\n"
    return yaml.dump(
        data, Dumper=CatalogDumper, sort_keys=False, allow_unicode=True, width=100
    )


def catalog(meta):
    facts = meta["facts"]
    sources = {
        key: dict(author=a, title=t, edition=e, standing=s, license=license_name)
        for key, a, t, e, s, license_name in facts["work"]
    }
    tags = {item: (kind, basis) for item, kind, basis in facts["provenance"]}
    passages = defaultdict(list)
    for row in facts["citation"]:
        k, p, work, section, page, text = row
        field = "paraphrase" if row in facts["paraphrase"] else "excerpt"
        passages[f"passage({k},{p})"].append(
            {"work": work, "section": section, "page": page, field: text}
        )

    def provenance(item):
        kind, basis = tags[item]
        if basis in passages:
            return {"provenance": kind, "citations": passages[basis]}
        if basis.startswith("pair("):
            return {"provenance": kind, "basis": "Both concept definitions"}
        return {"provenance": kind, "basis": basis}

    def question(q):
        key = q["pred"]
        return {
            "key": key,
            "prompt": q["text"],
            "participant": q["role"],
            "participant_basis": provenance(f"participant({key})"),
            "space": meta["space"][key],
            "space_basis": provenance(f"space({key})"),
            "ask_cost": q["cost"],
            "cost_basis": provenance(f"ask_cost({key})"),
        }

    questions = {
        p: question(q)
        for p, q in {**meta["formal_questions"], **meta["obs_questions"]}.items()
    }
    guidance = {(k, p): msg for k, p, msg in facts["contrary_msg"]}
    concepts = {}
    for k, definition in sorted(meta["concepts"].items()):
        rules, gates, prompts = [], [], []
        for child, owner, p, role, v in facts["requirement"]:
            if child != k:
                continue
            rule = {
                "predicate": p,
                "role": role,
                "expected": v,
                **provenance(f"criterion({owner},{p},{role},{v})"),
            }
            if owner != k:
                rule["inherited_from"] = owner
            (gates if rule["provenance"] == "convention" else rules).append(rule)
            bridges = [
                {
                    "ask": b["obs_pred"],
                    "answer": b["obs_val"],
                    "implies": b["formal_val"],
                    "rule": b["rule_id"],
                }
                for b in meta["obs_bridges"]
                if b["formal_pred"] == p
            ]
            prompt = dict(questions[p])
            if bridges:
                prompt["observations"] = bridges
            if (owner, p) in guidance:
                prompt["review"] = guidance[owner, p]
            prompts.append(prompt)
        relations = {}
        for kind, pairs in meta["relations"].items():
            relations[kind] = [
                {"target": b if a == k else a, **provenance(f"{kind}({a},{b})")}
                for a, b in pairs
                if a == k or (kind == "incompatible" and b == k)
            ]
        concepts[k] = {
            **definition,
            **provenance(f"concept({k})"),
            "criteria": rules,
            "relations": relations,
            "interview": {"additional_criteria": gates, "questions": prompts},
        }
    implications, heuristics = [], []
    for p, v, q, w in facts["implies_pred"]:
        item = {
            "if": {p: v},
            "then": {q: w},
            **provenance(f"implies_pred({p},{v},{q},{w})"),
        }
        (heuristics if item["provenance"] == "convention" else implications).append(
            item
        )
    transfers = []
    for link, direction, target, rule in facts["transfer_rule"]:
        for value in sorted({v for r, v, _, _ in facts["transfer_input"] if r == rule}):
            inputs = {
                p: w
                for r, v, p, w in facts["transfer_input"]
                if (r, v) == (rule, value)
            }
            transfers.append(
                {
                    "link": link,
                    "direction": direction,
                    "requires": inputs,
                    "concludes": {target: value},
                    "rule": rule,
                    **provenance(f"transfer({rule})"),
                }
            )
    return {
        "reading_guide": {
            "test": "All tests must pass.",
            "any": "At least one of these alternatives must pass.",
            "discuss": "Advisory only.",
            "implications": "Each implication also applies by contraposition.",
        },
        "concepts": concepts,
        "implications": implications,
        "conventions": {
            "provenance": "convention",
            "policies": {
                k: {"kind": t, "description": s} for k, t, s in facts["convention"]
            },
            "transfers": transfers,
            "implications": heuristics,
            "turn_order": meta["turn_order"],
            "weights_quarter_points": meta["weight"],
            "observations": {key: questions[key] for key in meta["obs_questions"]},
        },
        "sources": sources,
    }


def card(data, key):
    concept = data["concepts"][key]
    title_line = f"{concept['title']}  ({concept['group']}, {concept['phase']})"
    lines = [
        title_line,
        "=" * len(title_line),
        concept["summary"],
        "",
        "Canonical criteria",
    ]
    questions = {q["key"]: q for q in concept["interview"]["questions"]}
    obs_prompts = data["conventions"]["observations"]
    roles = {"test": "Require", "any": "One of", "discuss": "Discuss"}

    def format_source(source):
        work = data["sources"][source["work"]]
        page = f", p. {source['page']}" if source["page"] else ""
        if "paraphrase" in source:
            return (
                f"    {work['author']}, {source['section']}{page} · {work['standing']} "
                f"[paraphrase — not verbatim]: {source['paraphrase']}"
            )
        return (
            f"    {work['author']}, {source['section']}{page} · {work['standing']} "
            f"[verbatim]: “{source['excerpt']}”"
        )

    def append_observations(pred_key):
        q = questions.get(pred_key)
        if not q:
            return
        for obs in q.get("observations", []):
            obs_prompt = obs_prompts.get(obs["ask"], {}).get("prompt", "")
            lines.append(
                f"    fed by observable {obs['ask']} = {obs['answer']} -> {pred_key} = {obs['implies']} ({obs['rule']})"
            )
            if obs_prompt:
                lines.append(f'      prompt: "{obs_prompt}"')

    for rule in concept["criteria"]:
        p = rule["predicate"]
        inherited = ""
        if "inherited_from" in rule:
            parent_title = data["concepts"][rule["inherited_from"]]["title"]
            inherited = f" [inherited from {parent_title} via specializes]"
        lines.append(
            f"  {roles[rule['role']]} {p} = {rule['expected']} ({rule['provenance']}){inherited}"
        )
        for source in rule["citations"]:
            lines.append(format_source(source))
        append_observations(p)
        q = questions.get(p)
        if q and q.get("review"):
            lines.append(f"    if it fails: {q['review']}")

    lines.extend(["", "Relationships (5 DAG fields)"])
    rel_count = 0
    for kind, edges in concept["relations"].items():
        for edge in edges:
            rel_count += 1
            basis = f" — {edge['basis']}" if edge.get("basis") else ""
            lines.append(
                f"  {kind.replace('_', ' ')} {data['concepts'][edge['target']]['title']} ({edge['provenance']}{basis})"
            )
    for other, entry in data["concepts"].items():
        for kind, phrase in (
            ("can_realize", "Can be expressed by"),
            ("can_contain", "Can be part of"),
            ("can_cause", "Can follow"),
        ):
            if any(e["target"] == key for e in entry["relations"][kind]):
                rel_count += 1
                lines.append(f"  {phrase} {entry['title']}")
    if rel_count == 0:
        lines.append("  none declared")

    # Neighbor contrasts: other concepts sharing any test/any predicate
    my_preds = {
        r["predicate"]: (r["role"], r["expected"])
        for r in concept["criteria"] + concept["interview"]["additional_criteria"]
        if r["role"] in ("test", "any")
    }
    contrasts = []
    for other_key, other_entry in data["concepts"].items():
        if other_key == key:
            continue
        other_rules = other_entry["criteria"] + other_entry["interview"]["additional_criteria"]
        shared = []
        for r in other_rules:
            if r["role"] in ("test", "any") and r["predicate"] in my_preds:
                _, my_exp = my_preds[r["predicate"]]
                relation = "agrees on" if my_exp == r["expected"] else "opposes on"
                alt = " (alternative)" if r["role"] == "any" else ""
                shared.append(f"{relation} {r['predicate']}{alt}")
        if shared:
            contrasts.append(f"  {other_entry['title']}: {', '.join(shared)}")
    if contrasts:
        lines.extend(["", "Neighbor contrasts (shared test predicates)"])
        lines.extend(contrasts)

    lines.extend(["", "ArcLint interview conventions"])
    for gate in concept["interview"]["additional_criteria"]:
        p = gate["predicate"]
        lines.append(
            f"  {roles[gate['role']]} {p} = {gate['expected']} (convention: {gate['basis']})"
        )
        lines.append(
            "    " + data["conventions"]["policies"][gate["basis"]]["description"]
        )
        append_observations(p)

    # Deferred gates applicable to this concept
    defer_map = {
        "aggregate": ("deferral", "Deferred to developer once invariant_boundary and immediate_exclusivity_required are proven."),
        "aggregate_root": ("deferral", "Deferred to developer once linked or co-located Aggregate boundary exclusivity is proven."),
        "invariant": ("adoption", "Deferred while policy status is Proposed and awaits owner ratification."),
    }
    if key in defer_map:
        pol_key, note = defer_map[key]
        lines.append(f"  Deferred gate (convention: {pol_key}): {note}")

    lines.append("  Interview questions & canonical tags:")
    for q in questions.values():
        lines.append(
            f"    {q['key']} [{q['participant'].replace('_', ' ')} ({q['participant_basis']['provenance']}), "
            f"{q['space'].replace('_', ' ')} ({q['space_basis']['provenance']}), cost {q['ask_cost']} (convention)]"
        )
        lines.append(f"      {q['prompt']}")
    return "\n".join(lines) + "\n"
