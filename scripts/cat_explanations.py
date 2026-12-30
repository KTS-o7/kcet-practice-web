"""Pull the publishers' write-ups out of the answer-key files.

The key PDFs print a solution after every answer, which the app can show once a student has
answered. This reads them out and attaches them to the questions.

    python3 scripts/cat_explanations.py --year 2021 --slot 1

The key PDF's own section headings are not always there, so the blocks are lined up with the
question list of the key file that was read out by hand (`key-slot-<L>.json`): both list the
questions of a slot in the same order, section by section.
"""
from __future__ import annotations

import argparse
import json
import os
import re
import sys

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from cat_import import pdf_text, twoiim_questions  # noqa: E402

SECTION_FILE = {"VARC": "VARC", "DILR": "DILR", "QA": "Quant"}


def tidy(text: str) -> str:
    text = re.sub(r"\s+", " ", text).strip()
    return re.sub(r"^Explanation\s*:-\s*", "", text, flags=re.I)


def blocks_of(text: str) -> list[tuple[int, str, str]]:
    """Every "QNo:- n ,Correct Answer:- X" block with its explanation."""
    out = []
    parts = re.split(r"(?=QNo:-\s*\d{1,3}\s*,?\s*Correct Answer:)", text)
    for part in parts:
        m = re.search(r"QNo:-\s*(\d{1,3})\s*,?\s*Correct Answer:-\s*([^\n]*)", part)
        if not m:
            continue
        n = int(m.group(1))
        answer = m.group(2).strip()
        tail = part[m.end():]
        exp = tidy(tail)
        out.append((n, answer, exp))
    return out


def numbered_blocks(text: str) -> dict[int, str]:
    """The explanation section of a key table: "21.   <text>" per question."""
    out: dict[int, str] = {}
    current = None
    for line in text.split("\n"):
        m = re.match(r"^\s{0,4}(\d{1,3})\.\s{2,}(\S.*)$", line)
        if m:
            current = int(m.group(1))
            out[current] = tidy(m.group(2))
            continue
        if current and line.strip():
            out[current] = (out[current] + " " + line.strip()).strip()
        elif current and not line.strip():
            current = None
    return out


def key_questions(folder: str, letter: str, year: int, slot: int):
    """The questions of one slot, in the order the key file lists them."""
    path = os.path.join(folder, f"key-slot-{letter}.json")
    if os.path.exists(path):
        data = json.load(open(path))
        out = []
        for section in ("VARC", "DILR", "QA"):
            for n, entry in data["sections"].get(section, {}).items():
                out.append((section, int(n), entry["answer"]))
        return out
    # no key file: fall back to the 2IIM pages, which list the questions in the same order
    out = []
    for section in ("VARC", "DILR", "QA"):
        for i, _ in enumerate(twoiim_questions(year, slot, SECTION_FILE[section]), start=1):
            out.append((section, i, None))
    return out


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--year", type=int, required=True)
    ap.add_argument("--slot", type=int, required=True)
    args = ap.parse_args()
    year, slot = args.year, args.slot
    letter = {1: "I", 2: "II", 3: "III"}[slot]
    folder = os.path.join(ROOT, "sources", "cat", str(year))
    key_pdf = os.path.join(folder, f"key-slot-{letter}.pdf")
    if not os.path.exists(key_pdf):
        key_pdf = os.path.join(folder, "key-hitbullseye.pdf")
    text = pdf_text(key_pdf)

    questions = key_questions(folder, letter, year, slot)
    explanations = {}
    if "QNo:-" in text:
        blocks = blocks_of(text)
        per_slot = max(1, len(blocks) // max(1, len(questions) // max(1, len(questions))))
        # the blocks repeat for every slot; line them up with the questions of this slot
        chunk = len(questions)
        start = 0
        # find the chunk that belongs to this slot: compare the answer values
        best, best_score = None, -1
        for i in range(0, len(blocks) - chunk + 1, chunk or 1):
            score = sum(1 for (sec, n, answer), (bn, banswer, _) in
                        zip(questions, blocks[i:i + chunk])
                        if answer is not None and answer == banswer)
            if score > best_score:
                best, best_score = i, score
        start = best or 0
        for (sec, n, answer), (bn, banswer, exp) in zip(questions, blocks[start:start + chunk]):
            if len(exp) > 20:
                explanations[explanation_number(sec, n, year, slot)] = exp
    else:
        per_number = numbered_blocks(text)
        for (sec, n, _), number in zip(questions, numbers_for(questions, year, slot)):
            exp = per_number.get(number)
            if exp and len(exp) > 20:
                explanations[number] = exp

    total = 0
    for section in ("varc", "dilr", "qa"):
        path = os.path.join(ROOT, "corpus", "cat", "questions", section, f"{year}-slot-{slot}.json")
        if not os.path.exists(path):
            continue
        qs = json.load(open(path))
        changed = False
        for q in qs:
            n = q["source"]["number"]
            exp = explanations.get(n)
            if exp and len(exp) > 20:
                q["explanation"] = exp
                q.setdefault("checks", {})["explanation_source"] = "publisher's write-up in the answer key"
                changed = True
                total += 1
        if changed:
            with open(path, "w", encoding="utf-8") as fh:
                json.dump(qs, fh, indent=2, ensure_ascii=False)
                fh.write("\n")
    print(f"{year} slot {slot}: {total} explanations attached")


def numbers_for(questions, year, slot):
    """The printed number of each question in the key's order."""
    counts = {sec: len(twoiim_questions(year, slot, SECTION_FILE[sec])) for sec in ("VARC", "DILR", "QA")}
    offsets = {"VARC": 0, "DILR": counts["VARC"], "QA": counts["VARC"] + counts["DILR"]}
    return [offsets[sec] + n for sec, n, _ in questions]


def explanation_number(section, n, year, slot):
    counts = {sec: len(twoiim_questions(year, slot, SECTION_FILE[sec])) for sec in ("VARC", "DILR", "QA")}
    offsets = {"VARC": 0, "DILR": counts["VARC"], "QA": counts["VARC"] + counts["DILR"]}
    return offsets[section] + n


if __name__ == "__main__":
    main()
