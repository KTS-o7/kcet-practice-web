"""Finish the CAT import: fold in the blind solves, then drop anything left without a solution.

    python3 scripts/cat_finalize.py

A question with no explanation is of no use to a student in practice mode, so it is left out
rather than shipped empty. The report says what was dropped.
"""
from __future__ import annotations

import glob
import json
import os
import subprocess
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))


def main() -> None:
    here = os.path.dirname(os.path.abspath(__file__))
    subprocess.run([sys.executable, os.path.join(here, "cat_apply_solves.py")], check=True)
    dropped = []
    for f in sorted(glob.glob(os.path.join(ROOT, "corpus", "cat", "questions", "*", "20*-slot-*.json"))):
        questions = json.load(open(f))
        kept = [q for q in questions if q.get("explanation")]
        if len(kept) != len(questions):
            dropped += [(q["id"], q["source"]["name"], q["source"]["number"]) for q in questions if not q.get("explanation")]
            with open(f, "w", encoding="utf-8") as fh:
                json.dump(kept, fh, indent=2, ensure_ascii=False)
                fh.write("\n")
    print(f"dropped {len(dropped)} questions without a solution")
    for qid, paper, n in dropped:
        print(f"  {qid} ({paper} printed Q{n})")


if __name__ == "__main__":
    main()
