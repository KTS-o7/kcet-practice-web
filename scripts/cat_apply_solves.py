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
    print(f"blind solves applied: {total} questions, {agreed} agreed, {flagged} flagged")


if __name__ == "__main__":
    main()
