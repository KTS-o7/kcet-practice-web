"""Write the manifest for the CAT sources: sources/_manifests/cat-<year>.json.

Every file under sources/cat/<year>/ gets an entry: where it came from, when it was fetched,
its hash and what it is for.
"""
from __future__ import annotations

import datetime
import hashlib
import json
import os

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
SRC = os.path.join(ROOT, "sources", "cat")
OUT = os.path.join(ROOT, "sources", "_manifests")

BOOKLET = "https://mba.hitbullseye.com/pdf/Actual-CAT_{year}.pdf"
BOOKLET_SLOT = "https://mba.hitbullseye.com/pdf/Actual-CAT-{year}-Slot-{slot}.pdf"
KEY = "https://mba.hitbullseye.com/pdf/Actual-CAT_{year}-(Answer-Keys).pdf"
KEY_SLOT = "https://mba.hitbullseye.com/pdf/Actual-CAT-{year}-Slot-{slot}-(Answer-Keys).pdf"
PAPER = ("https://online.2iim.com/CAT-question-paper/CAT-{year}-Question-Paper-Slot-{slot}"
         "-{section}/{file}")
SECTION_FILE = {"VARC": "VARC", "DILR": "DILR", "QA": "Quant"}
SLOT_LETTER = {"1": "I", "2": "II", "3": "III"}


def sha256(path):
    h = hashlib.sha256()
    with open(path, "rb") as fh:
        for chunk in iter(lambda: fh.read(1 << 16), b""):
            h.update(chunk)
    return h.hexdigest()


def entry(path, url, kind, notes, **kw):
    size = os.path.getsize(path)
    e = {"path": os.path.relpath(path, ROOT), "url": url, "fetched_at": NOW,
         "sha256": sha256(path), "bytes": size, "kind": kind, "exam": "CAT", "official": False,
         "notes": notes}
    e.update(kw)
    return e


NOW = datetime.datetime.now(datetime.timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ")


def main() -> None:
    os.makedirs(OUT, exist_ok=True)
    for year in sorted(os.listdir(SRC)):
        folder = os.path.join(SRC, year)
        if not os.path.isdir(folder):
            continue
        entries = []
        for root, _, files in os.walk(folder):
            for name in sorted(files):
                path = os.path.join(root, name)
                rel = os.path.relpath(path, folder)
                kind = "source_file"
                url = ""
                notes = ""
                slot = ""
                if name.startswith("booklet-slot-"):
                    slot = name.split("-")[-1][:-4]
                    url = BOOKLET_SLOT.format(year=year, slot=slot)
                    kind = "question_paper"
                    notes = f"the printed CAT {year} Slot {slot} paper: the question numbers as printed and the order of the options"
                elif name.startswith("booklet-hitbullseye"):
                    url = BOOKLET.format(year=year)
                    kind = "question_paper"
                    notes = f"the printed CAT {year} papers for every slot: the question numbers as printed and the order of the options"
                elif name.startswith("key-slot-"):
                    slot = name.split("-")[-1][:-4]
                    url = KEY_SLOT.format(year=year, slot=slot)
                    kind = "answer_key"
                    notes = f"the convenor answer key for CAT {year} Slot {slot}, republished by Hitbullseye"
                elif name.startswith("key-hitbullseye"):
                    url = KEY.format(year=year)
                    kind = "answer_key"
                    notes = f"the convenor answer keys for CAT {year} for every slot, republished by Hitbullseye"
                elif name.startswith("printed-slot-"):
                    slot = name.split("-")[-1][:-5]
                    url = BOOKLET.format(year=year)
                    kind = "extraction"
                    notes = (f"the printed questions of CAT {year} Slot {slot}, read out by hand from the "
                             "booklet because that year's layout cannot be parsed reliably")
                elif name.startswith("key-slot-") or name.startswith("2iim-"):
                    url = ""
                if name.startswith("2iim-") or "/questions/" in rel:
                    section = os.path.basename(path).replace("2iim-", "").replace(".html", "")
                    slot = os.path.basename(os.path.dirname(path)).replace("slot-", "")
                    file = os.path.basename(path)
                    url = PAPER.format(year=year, slot=slot, section=SECTION_FILE.get(section, section),
                                       file=file if "questions" not in rel else file)
                    kind = "question_paper"
                    notes = (f"the CAT {year} Slot {slot} paper as 2IIM prints it: clean wording, LaTeX, "
                             "and the answer named by the option text")
                if not url:
                    url = "see the notes"
                entries.append(entry(path, url, kind, notes))
        if entries:
            with open(os.path.join(OUT, f"cat-{year}.json"), "w", encoding="utf-8") as fh:
                json.dump(entries, fh, indent=2)
            print(f"cat-{year}.json: {len(entries)} files")


if __name__ == "__main__":
    main()
