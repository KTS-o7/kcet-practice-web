"""Write the blind-solve sheets: the questions of each CAT paper without any answer.

    python3 scripts/cat_blind_sheets.py [--year 2025]

The sheets go to .scratch/cat-blind/<year>-slot-<n>.json so that a solver can be handed one
paper at a time and cannot see a key.
"""
from __future__ import annotations

import argparse
import glob
import json
import os

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
OUT = os.path.join(ROOT, ".scratch", "cat-blind")


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--year", type=int)
    args = ap.parse_args()
    os.makedirs(OUT, exist_ok=True)
    files = sorted(glob.glob(os.path.join(ROOT, "corpus", "cat", "questions", "*", "20*-slot-*.json")))
    if args.year:
        files = [f for f in files if f"-slot-" in f and f"/{args.year}-slot-" in f.replace(os.sep, "/")]
    total = 0
    for f in files:
        name = os.path.basename(f)[:-5]                    # 2025-slot-1
        year, _, slot = name.partition("-slot-")
        section = os.path.basename(os.path.dirname(f))
        questions = json.load(open(f))
        sheet = [{"idx": q["source"]["number"], "stem": q["stem"], "options": q["options"],
                  "chapter": q["chapter"], "subject": section} for q in questions]
        path = os.path.join(OUT, f"{year}-slot-{slot}-{section}.json")
        with open(path, "w", encoding="utf-8") as fh:
            json.dump(sheet, fh, indent=1, ensure_ascii=False)
        total += len(sheet)
        print(f"{path}: {len(sheet)} questions")
    print("TOTAL", total)


if __name__ == "__main__":
    main()
