"""Fold the blind solves into the corpus: the explanation, and what the solve said.

    python3 scripts/cat_apply_solves.py

A question whose blind solve names a different option than the key keeps the key (the key is
what the convenor published) but is marked "flagged" so the mismatch is on the record.
"""
from __future__ import annotations

import glob
import json
import os
import re

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SOLVES = os.path.join(ROOT, ".scratch", "cat-solves")


def norm(s):
    s = (s or "").replace("’", "'").replace("‘", "'").replace("“", '"').replace("”", '"')
    s = s.replace("—", "-").replace("–", "-").replace("−", "-")
    return re.sub(r"\s+", " ", s).strip()


def key_of(s):
    return re.sub(r"[^a-z0-9]+", "", norm(s).lower())


def main() -> None:
    total = agreed = flagged = 0
    for path in sorted(glob.glob(os.path.join(SOLVES, "*.json"))):
        name = os.path.basename(path)[:-5]              # 2021-slot-1
        if name.startswith("typed-"):
            continue
        if name.startswith("new-"):        # the questions that are new since the last release
            name = name[4:]
        if name.startswith("todo-"):       # the questions a later round picked up
            name = name[5:]
        year, _, slot = name.partition("-slot-")
        solve = json.load(open(path))
        if isinstance(solve, list):          # a solver wrote a bare list
            solve = {"answers": solve}
        answers = {a["idx"]: a for a in solve.get("answers", [])}
        for section in ("varc", "dilr", "qa"):
            f = os.path.join(ROOT, "corpus", "cat", "questions", section, f"{year}-slot-{slot}.json")
            if not os.path.exists(f):
                continue
            questions = json.load(open(f))
            changed = False
            for q in questions:
                n = q["source"]["number"]
                a = answers.get(n)
                if not a:
                    continue
                total += 1
                q["explanation"] = a.get("why", "") or q.get("explanation", "")
                checks = q.setdefault("checks", {})
                if q.get("selection") == "typed":
                    # a typed answer: the student types the number the key gives
                    value = a.get("value")
                    checks["blind_solve"] = value
                    if value is None:
                        checks["verify"] = "not independently solved"
                        checks["solver_agrees"] = []
                        continue
                    same = key_of(str(value)) == key_of(q["accepted_text"][0])
                    if same:
                        agreed += 1
                        checks["solver_agrees"] = ["blind-solve"]
                        checks["verify"] = "agreed"
                    else:
                        flagged += 1
                        checks["solver_agrees"] = []
                        checks["verify"] = "flagged"
                        checks["notes"] = (checks.get("notes", "") + " " +
                                            f"a blind solve typed {value!r}, the key says "
                                            f"{q['accepted_text'][0]!r}; the key stands").strip()
                    changed = True
                    continue
                checks["blind_solve"] = a.get("option_text")
                if a.get("option_text") is None:
                    checks["verify"] = "not independently solved"
                    checks["solver_agrees"] = []
                    continue
                key_text = key_of(q["options"][q["answer"]])
                solved = key_of(a["option_text"])
                same = key_text == solved or (key_text and solved and (key_text.startswith(solved[:40]) or solved.startswith(key_text[:40])))
                if same:
                    agreed += 1
                    checks["solver_agrees"] = ["blind-solve"]
                    checks["verify"] = "agreed"
                else:
                    flagged += 1
                    checks["solver_agrees"] = []
                    checks["verify"] = "flagged"
                    checks["notes"] = (checks.get("notes", "") + " " +
                                        f"a blind solve chose {a['option_text'][:60]!r}, the key says "
                                        f"{q['options'][q['answer']][:60]!r}; the key stands").strip()
                changed = True
            if changed:
                with open(f, "w", encoding="utf-8") as fh:
                    json.dump(questions, fh, indent=2, ensure_ascii=False)
                    fh.write("\n")
    # the typed answers come in their own files, one for a group of years
    typed_total = typed_agreed = typed_flagged = 0
    for path in sorted(glob.glob(os.path.join(SOLVES, "typed-*.json"))):
        data = json.load(open(path))
        if isinstance(data, list):          # a solver wrote a bare list
            data = {"answers": data}
        for a in data.get("answers", []):
            slot, section, idx = a.get("slot"), a.get("section"), a.get("idx")
            # the year may be in the entry, or the file name may name a range of years
            if a.get("year"):
                years = [a["year"]]
            else:
                found = sorted({int(y) for y in re.findall(r"\d{4}", os.path.basename(path))})
                years = list(range(found[0], found[-1] + 1)) if len(found) > 1 else found
            qid = None
            questions = None
            for year in years:
                path_q = os.path.join(ROOT, "corpus", "cat", "questions", section, f"{year}-slot-{slot}.json")
                if not os.path.exists(path_q):
                    continue
                found = [q for q in json.load(open(path_q)) if q["id"] == f"cat-{year}-s{slot}-q{idx:02d}"]
                if found:
                    qid, questions = found[0]["id"], json.load(open(path_q))
                    break
            if qid is None:
                continue
            for q in questions:
                if q["id"] != qid or q.get("selection") != "typed":
                    continue
                typed_total += 1
                checks = q.setdefault("checks", {})
                checks["blind_solve"] = a.get("value")
                if a.get("value") is None:
                    checks["verify"] = "not independently solved"
                    checks["solver_agrees"] = []
                    break
                same = key_of(str(a["value"])) == key_of(q["accepted_text"][0])
                if same:
                    typed_agreed += 1
                    checks["solver_agrees"] = ["blind-solve"]
                    checks["verify"] = "agreed"
                else:
                    typed_flagged += 1
                    checks["solver_agrees"] = []
                    checks["verify"] = "flagged"
                    checks["notes"] = (checks.get("notes", "") + " " +
                                        f"a blind solve typed {a['value']!r}, the key says "
                                        f"{q['accepted_text'][0]!r}; the key stands").strip()
                if a.get("why"):
                    q["explanation"] = a["why"]
                break
            with open(path_q, "w", encoding="utf-8") as fh:
                json.dump(questions, fh, indent=2, ensure_ascii=False)
                fh.write("\n")
    print(f"blind solves applied: {total} questions, {agreed} agreed, {flagged} flagged")
    print(f"typed answers checked: {typed_total}, {typed_agreed} agreed, {typed_flagged} flagged")


if __name__ == "__main__":
    main()
