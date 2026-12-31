"""Check the CAT corpus for the things that make a paper unusable.

    python3 scripts/cat_check.py

The Go loader checks the shape of the corpus. This checks the things a student would
notice: every question has an explanation, every option list has four options, every
answer points at one of them, no two questions share an id, and the source file of every
question is in the repository.
"""
from __future__ import annotations

import glob
import json
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def main() -> int:
    problems: list[str] = []
    seen: dict[str, str] = {}
    total = 0
    papers: set[str] = set()
    for path in sorted(glob.glob(os.path.join(ROOT, "corpus", "cat", "questions", "*", "*.json"))):
        rel = os.path.relpath(path, ROOT)
        for q in json.load(open(path)):
            total += 1
            qid = q.get("id", "")
            if qid in seen:
                problems.append(f"{qid}: also in {seen[qid]}")
            seen[qid] = rel
            typed = q.get("selection") == "typed"
            options = q.get("options") or []
            if typed:
                if options:
                    problems.append(f"{qid}: a typed question has options")
                if not q.get("accepted_text"):
                    problems.append(f"{qid}: a typed question has no accepted text")
                if not q.get("scoring"):
                    problems.append(f"{qid}: a typed question has no scoring")
            else:
                if len(options) != 4:
                    problems.append(f"{qid}: {len(options)} options")
                answer = q.get("answer")
                if not isinstance(answer, int) or not 0 <= answer < len(options):
                    problems.append(f"{qid}: the answer does not point at an option")
            if not (q.get("stem") or "").strip():
                problems.append(f"{qid}: no wording")
            if not (q.get("explanation") or "").strip():
                problems.append(f"{qid}: no explanation")
            source = q.get("source") or {}
            for key in ("file", "key_file"):
                name = source.get(key)
                if name and not os.path.exists(os.path.join(ROOT, name)):
                    problems.append(f"{qid}: the source {name} is not in the repository")
            version = source.get("version")
            if version:
                papers.add(f"{source.get('year')} {version}")
    print(f"cat: {total} questions, {len(papers)} papers")
    for p in problems[:40]:
        print("  !", p)
    if len(problems) > 40:
        print(f"  ... and {len(problems) - 40} more")
    if problems:
        print(f"{len(problems)} problems")
        return 1
    print("no problems")
    return 0


if __name__ == "__main__":
    sys.exit(main())
