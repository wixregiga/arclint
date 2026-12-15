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
    lines = [concept["title"], concept["summary"], "", "Canonical criteria"]
    questions = {q["key"]: q for q in concept["interview"]["questions"]}
    roles = {"test": "Require", "any": "One of", "discuss": "Discuss"}
    for rule in concept["criteria"]:
        p = rule["predicate"]
        lines.append(
            f"  {roles[rule['role']]} {p} = {rule['expected']} ({rule['provenance']})"
        )
        for source in rule["citations"]:
            work = data["sources"][source["work"]]
            page = f", p. {source['page']}" if source["page"] else ""
            text = source.get("paraphrase") or "“" + source["excerpt"] + "”"
            lines.append(
                f"    {work['author']}, {source['section']}{page} · {work['standing']} · {text}"
            )
    lines.extend(["", "Relationships"])
    for kind, edges in concept["relations"].items():
        for edge in edges:
            lines.append(
                f"  {kind.replace('_', ' ')} {data['concepts'][edge['target']]['title']} ({edge['provenance']})"
            )
    for other, entry in data["concepts"].items():
        for kind, phrase in (
            ("can_realize", "Can be expressed by"),
            ("can_contain", "Can be part of"),
            ("can_cause", "Can follow"),
        ):
            if any(e["target"] == key for e in entry["relations"][kind]):
                lines.append(f"  {phrase} {entry['title']}")
    lines.extend(["", "ArcLint interview conventions"])
    for gate in concept["interview"]["additional_criteria"]:
        lines.append(
            f"  {roles[gate['role']]} {gate['predicate']} = {gate['expected']}"
        )
        lines.append(
            "    " + data["conventions"]["policies"][gate["basis"]]["description"]
        )
    for q in questions.values():
        lines.append(
            f"  {q['participant'].replace('_', ' ')} ({q['participant_basis']['provenance']}, {q['space'].replace('_', ' ')})"
        )
        lines.append(f"    {q['prompt']}")
    return "\n".join(lines) + "\n"
