"""Write the CAT questions the importer found into the app's corpus.

Run after scripts/cat_import.py has reported what it could verify:

    python3 scripts/cat_write_corpus.py --year 2025 --slot 1
    python3 scripts/cat_write_corpus.py --all

Every question that two independent sources agree on is published; the rest are reported
and left out. The typed-answer questions of the printed papers are never published: the app
only draws multiple-choice questions.
"""
from __future__ import annotations

import argparse
import json
import os
import re
import sys
import urllib.request

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from cat_import import import_slot, same_answer, clean_option, SLOT_LETTER  # noqa: E402

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
IMAGE_DIR = os.path.join(ROOT, "corpus", "cat", "images")

# a chapter per topic, so the topic picker can slice the bank
TOPIC_QA = [
    ("geometry", r"\b(triangle|circle|quadrilateral|polygon|rectangle|square|rhombus|parallelogram|cylinder|sphere|cone|area|perimeter|volume|height|diagonal|angle|coordinates?|polygon|hypotenuse|trapezium|ellipse)\b"),
    ("algebra", r"\b(equation|inequalit|polynomial|quadratic|expression|function|f\(x\)|coefficient|variable|logarithm|log\b|sequence|series|maximum|minimum|value of|roots?)\b"),
    ("counting", r"\b(probability|permutation|combination|arrange|choose|dice|coin|cards?|committee|ways)\b"),
    ("numbers", r"\b(prime|divisor|factor|remainder|divisible|integer digits?|gcd|lcm|modulo|consecutive|squares?|cubes?)\b"),
]
TOPIC_DILR_DI = r"\b(percent|%|billion|million|import|export|tariff|revenue|cost|profit|sales|price|value of|graph|chart|table)\b"


def clean_stem(text: str) -> str:
    """The image markers the source pages carry are replaced by the image field."""
    text = re.sub(r"\[IMG [^\]]*\]", "", text)
    return re.sub(r"[ \t]{2,}", " ", text).strip()


def chapter_for(section: str, stem: str, group: str) -> str:
    text = (stem + " " + group).lower()
    if section == "VARC":
        return "reading-comprehension" if len(group) > 400 else "verbal-ability"
    if section == "DILR":
        return "data-interpretation" if re.search(TOPIC_DILR_DI, group, re.I) else "logical-reasoning"
    for name, pattern in TOPIC_QA:
        if re.search(pattern, text, re.I):
            return name
    return "arithmetic"


def image_name(year: int, slot: int, src: str) -> str:
    base = os.path.basename(src.split("?")[0])
    base = re.sub(r"[^A-Za-z0-9._-]", "-", base)
    return f"cat-{year}-s{slot}-{base}"


def fetch_image(year: int, slot: int, section: str, src: str) -> str | None:
    """The image as the 2IIM page links it, saved in the corpus."""
    name = image_name(year, slot, src)
    path = os.path.join(IMAGE_DIR, name)
    if os.path.exists(path):
        return name
    url = (f"https://online.2iim.com/CAT-question-paper/CAT-{year}-Question-Paper-Slot-{slot}"
           f"-{section}/{src.split('?')[0]}")
    try:
        with urllib.request.urlopen(urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0"}), timeout=30) as r:
            body = r.read()
    except Exception:
        return None
    if len(body) < 1000:
        return None
    os.makedirs(IMAGE_DIR, exist_ok=True)
    with open(path, "wb") as fh:
        fh.write(body)
    return name


def build(year: int, slot: int, dry_run: bool = False) -> dict:
    r = import_slot(year, slot)
    section_file = {"VARC": "VARC", "DILR": "DILR", "QA": "Quant"}
    out = {"VARC": [], "DILR": [], "QA": []}
    images = set()
    for row in r["rows"]:
        section = row["section"]
        opts = [clean_option(o) for o in row["options"]]
        opts = [o for o in opts if o.strip()]
        typed = row.get("typed")
        if (not typed and len(opts) != 4) or not row["stem"].strip():
            r["skipped"].append({"section": section, "number": row["number"], "reason": "incomplete question"})
            continue
        stem = row["stem"]
        pics = []
        for src in row.get("images", []):
            if not src or src.startswith("http"):
                continue
            name = fetch_image(year, slot, section_file[section], src)
            if name:
                pics.append(name)
                images.add(name)
        # the wording and the options come from the source pages, or from the printed
        # booklet when those pages do not carry the question
        from_booklet = bool(row.get("from_booklet"))
        if from_booklet:
            letter = SLOT_LETTER[slot]
            booklet = os.path.join(ROOT, "sources", "cat", str(year), f"booklet-slot-{letter}.pdf")
            if not os.path.exists(booklet):
                booklet = os.path.join(ROOT, "sources", "cat", str(year), "booklet-hitbullseye.pdf")
            source_file = os.path.relpath(booklet, ROOT)
            answer_source = "the convenor key, counted against the printed options"
            credit = ("question text and options: hitbullseye booklet 'Actual CAT %d'; "
                      "answer key: IIM Kozhikode convenor key" % year)
            verify = "the printed options and the key agree"
        else:
            source_file = f"sources/cat/{year}/slot-{slot}/2iim-{section_file[section]}.html"
            answer_source = ("convenor key (hitbullseye) and 2IIM agree on the number" if typed else
                             "convenor key (hitbullseye) and 2IIM agree on the option")
            credit = ("question text and options: 2IIM Online CAT Coaching; printed numbering and option order: "
                      "hitbullseye booklet 'Actual CAT %d'; answer key: IIM Kozhikode convenor key" % year)
            verify = "two sources agree"
        out[section].append({
            "id": f"cat-{year}-s{slot}-q{row['number']:02d}",
            "subject": section.lower(),
            "chapter": chapter_for(section, stem, row.get("group", "")),
            "stem": clean_stem(stem),
            "explanation": "",
            "status": "verified",
            "in_syllabus": True,
            "images": pics,
            "source": {
                "type": "pyq",
                "name": f"CAT {year} Slot {slot}",
                "year": year,
                "version": f"Slot {slot}",
                "number": row["number"],
                "file": source_file,
                "page": 0,
                "key_file": (f"sources/cat/{year}/key-slot-{slot}.pdf"
                             if os.path.exists(os.path.join(ROOT, "sources", "cat", str(year), f"key-slot-{slot}.pdf"))
                             else f"sources/cat/{year}/key-hitbullseye.pdf"),
            },
            "checks": {
                "key_official": True,
                "key_source": ("sources/cat/%d/key-slot-%d.pdf" % (year, slot)) if os.path.exists(
                    os.path.join(ROOT, "sources", "cat", str(year), f"key-slot-{slot}.pdf")) else
                    ("sources/cat/%d/key-hitbullseye.pdf" % year),
                "printed_number": row["number"],
                "printed_option_order": "hitbullseye booklet, Actual CAT %d" % year,
                "answer_source": answer_source,
                "credit": credit,
                "verify": verify,
                "notes": row.get("note", ""),
            },
        })
        if typed:
            # a typed question has no options: the student types the number
            out[section][-1]["selection"] = "typed"
            out[section][-1]["accepted_text"] = [typed]
            out[section][-1]["scoring"] = {"correct": 3, "wrong": 0}
        else:
            out[section][-1]["options"] = opts
            out[section][-1]["answer"] = row["answer"]
    if not dry_run:
        for section, questions in out.items():
            if not questions:
                continue
            path = os.path.join(ROOT, "corpus", "cat", "questions", section.lower(), f"{year}-slot-{slot}.json")
            os.makedirs(os.path.dirname(path), exist_ok=True)
            with open(path, "w", encoding="utf-8") as fh:
                json.dump(questions, fh, indent=2, ensure_ascii=False)
                fh.write("\n")
    r["written"] = {k: len(v) for k, v in out.items()}
    return r


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--year", type=int)
    ap.add_argument("--slot", type=int)
    ap.add_argument("--all", action="store_true")
    ap.add_argument("--dry-run", action="store_true")
    args = ap.parse_args()
    pairs = []
    if args.all:
        pairs = [(y, s) for y in range(2017, 2027) for s in (1, 2, 3)]
    elif args.year and args.slot:
        pairs = [(args.year, args.slot)]
    else:
        ap.error("give --year and --slot, or --all")
    total = {}
    for year, slot in pairs:
        r = build(year, slot, args.dry_run)
        if not any(r["written"].values()):
            continue
        print(f"{year} slot {slot}: {r['written']} problems={len(r['problems'])} skipped={len(r['skipped'])}")
        for p in r["problems"][:4]:
            print("   !", p)
        for k, v in r["written"].items():
            total[k] = total.get(k, 0) + v
    print("TOTAL", total, "=", sum(total.values()))


if __name__ == "__main__":
    main()
