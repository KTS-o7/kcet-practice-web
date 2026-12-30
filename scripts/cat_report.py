"""Summarise the CAT import: what is published, what was left out, and what the blind solves said.

    python3 scripts/cat_report.py [--json]
"""
from __future__ import annotations

import argparse
import collections
import glob
import json
import os

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--json", action="store_true")
    args = ap.parse_args()
    files = sorted(glob.glob(os.path.join(ROOT, "corpus", "cat", "questions", "*", "20*-slot-*.json")))
    per_paper = collections.OrderedDict()
    per_section = collections.Counter()
    verify = collections.Counter()
    flagged = []
    without_explanation = []
    total = 0
    for f in files:
        name = os.path.basename(f)[:-5]
        section = os.path.basename(os.path.dirname(f))
        questions = json.load(open(f))
        per_paper[name] = len(questions)
        per_section[section] += len(questions)
        total += len(questions)
        for q in questions:
            v = q.get("checks", {}).get("verify", "?")
            verify[v] += 1
            if v == "flagged":
                key = q["accepted_text"][0] if q.get("selection") == "typed" else q["options"][q["answer"]]
                flagged.append((q["id"], key, q["checks"].get("blind_solve")))
            if not q.get("explanation"):
                without_explanation.append(q["id"])
    if args.json:
        print(json.dumps({"total": total, "per_paper": per_paper, "per_section": dict(per_section),
                          "verify": dict(verify)}, indent=1))
        return
    print(f"CAT papers published: {len(per_paper)}")
    print(f"questions: {total} {dict(per_section)}")
    print(f"checks: {dict(verify)}")
    print(f"without an explanation: {len(without_explanation)}")
    print(f"flagged (the key stands): {len(flagged)}")
    for qid, key, solved in flagged:
        print(f"  {qid}: key {key[:60]!r} vs blind solve {str(solved)[:60]!r}")


if __name__ == "__main__":
    main()
