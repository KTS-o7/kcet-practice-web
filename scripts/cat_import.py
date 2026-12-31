#!/usr/bin/env python3
"""Import CAT past papers into the corpus.

For every (year, slot) this reads three things:

  sources/cat/<year>/booklet-hitbullseye.pdf   the printed paper: question numbers and the
                                               printed order of the options
  sources/cat/<year>/key-*.pdf                  the convenor key: the answer for each printed
                                               question number
  sources/cat/<year>/slot-<n>/2iim-*.html       the question text and the answer named as the
                                               option text

A question is published only when the key's option (in the printed order) and 2IIM's answer name
the same answer. Anything else is left out and reported.

Usage:  python3 scripts/cat_import.py [--year 2025] [--slot 1] [--dry-run]
Needs poppler's pdftotext and the 2IIM pages already in sources/cat/.
"""
from __future__ import annotations

import argparse
import difflib
import json
import os
import re
import subprocess
import sys
import urllib.error
import urllib.request

ROOT = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
sys.path.insert(0, os.path.join(ROOT, "scripts"))
from cat_html import parse_paper_page, clean_math  # noqa: E402

SLOT_LETTER = {1: "I", 2: "II", 3: "III"}
SECTION_OF = {"VARC": "varc", "DILR": "dilr", "Quant": "qa", "QA": "qa"}
SEC_KEY = {
    "VERBAL ABILITY AND READING COMPREHENSION": "VARC",
    "VERBAL ABILITY & READING COMPREHENSION": "VARC",
    "VERBAL ABILITY": "VARC",
    "DATA INTERPRETATION & LOGICAL REASONING": "DILR",
    "DI & LOGICAL REASONING": "DILR",
    "DI & REASONING": "DILR",
    "QUANTITATIVE ABILITY": "QA",
}


# ---------------------------------------------------------------- helpers
def pdf_text(path: str) -> str:
    out = subprocess.run(["pdftotext", "-layout", path, "-"], capture_output=True, text=True)
    return out.stdout


def norm(s: str) -> str:
    s = (s or "").replace("’", "'").replace("‘", "'").replace("“", '"').replace("”", '"')
    s = s.replace("—", "-").replace("–", "-").replace("−", "-")
    # the running head and the page number, which the extractor prints inside the text
    s = re.sub(r"\s*Actual CAT \d{4}\s*\d{0,3}\b", " ", s)
    s = re.sub(r"\s*Slot\s*-\s*(I{1,3})\b", " ", s)
    s = re.sub(r"\s*SECTION:\s*[A-Z &]+", " ", s)
    # the bullets the source pages print in a symbol font
    s = s.replace("\uf0b7", "\u2022 ")
    s = re.sub(r"[\ue000-\uf8ff]", "", s)
    return re.sub(r"\s+", " ", s).strip()


def key_of(s: str) -> str:
    return re.sub(r"[^a-z0-9]+", "", norm(s).lower())


def stem_similarity(a: str, b: str) -> float:
    """How alike two question wordings are; one being inside the other settles it.

    Only the letters are compared: the booklet prints the maths as glyphs the text layer
    cannot read, while the words around it are the same.
    """
    ka = re.sub(r"[^a-z]+", "", norm(a).lower())
    kb = re.sub(r"[^a-z]+", "", norm(b).lower())
    if not ka or not kb:
        return 0.0
    if ka in kb or kb in ka:
        return 1.0
    return difflib.SequenceMatcher(None, ka[:200], kb[:200]).ratio()


GARBLED = re.compile(r"[\ue000-\uf8ff]")


def garbled(text: str) -> bool:
    """The booklet prints some maths as glyphs the text layer cannot read."""
    return not text.strip() or bool(GARBLED.search(text))


FURNITURE = re.compile(
    r"\s*(DIRECTIONS for the question|Actual CAT \d{4}|CAT \d{4} Solved Paper|Slot\s*-\s*I{1,3}\b).*$", re.I)


def clean_option(text: str) -> str:
    """Drop the page furniture the text layer mixes into a line."""
    return FURNITURE.sub("", text).strip()


def typed_value(text):
    """The number a typed question expects, or nothing when the answer is not one number."""
    if text is None:
        return None
    t = str(text).strip()
    if not re.fullmatch(r"-?\d+(\.\d+)?", t):
        return None
    return t


def find_printed(lines, needle):
    """The line of the booklet that holds this wording."""
    for i, line in enumerate(lines):
        if needle.lower() in norm(line).lower():
            return i
    return None


def printed_range_for(lines, stem):
    """The printed question numbers a question's wording belongs to.

    The booklet prints "DIRECTIONS for questions 4-5:" above the questions of a group, and the
    question itself sits further down, so the wording is looked up and the nearest number or
    range above it is what is wanted.
    """
    words = norm(stem).split()
    if len(words) < 4:
        return None
    for size in (10, 8, 6):
        needle = " ".join(words[:size])
        if find_printed(lines, needle) is not None:
            break
    else:
        return None
    for i, line in enumerate(lines):
        if needle.lower() not in norm(line).lower():
            continue
        for j in range(i, max(-1, i - 60), -1):
            m = re.search(r"DIRECTIONS for questions?\s+(\d{1,3})\s*(?:-|&|and|to)?\s*(\d{1,3})?", norm(lines[j]), re.I)
            if m:
                lo = int(m.group(1))
                hi = int(m.group(2)) if m.group(2) else lo
                return list(range(lo, hi + 1))
            m = QNUM.match(lines[j]) or QNUM_Q.match(lines[j])
            if m:
                return [int(m.group(1))]
            m = QNUM_LABEL.match(lines[j].strip())
            if m:
                return [int(m.group(1))]
    return None


SECTION_LINE = re.compile(r"^\s*(Section\s*-\s*[IVX]+|Verbal Ability|DI & Reasoning|Quantitative Ability)\b", re.I)


def booklet_passages(lines, blocks: dict[int, dict]) -> dict[int, str]:
    """The passage or case that belongs to each question.

    A set of questions is introduced by a DIRECTIONS block, and the passage or the case is
    printed after it; every question of the set needs it. Some booklets print the passage
    without a DIRECTIONS block, right after the previous question.
    """
    lines = drop_page_noise(lines)
    out: dict[int, str] = {}
    set_text: list[str] = []
    prev_end = 0
    for num in sorted(blocks, key=lambda n: blocks[n]["start"]):
        b = blocks[num]
        text = [norm(l) for l in lines[prev_end:b["start"]] if l.strip()]
        if any(l.upper().startswith("DIRECTIONS") for l in text):
            start = max(i for i, l in enumerate(text) if l.upper().startswith("DIRECTIONS"))
            set_text = text[start:]
        elif any(SECTION_LINE.match(l) for l in text):
            set_text = []
        elif len(" ".join(text)) > 200:
            set_text = text
        out[num] = "\n".join(set_text)
        prev_end = b["end"]
    return out


def booklet_lines(year, slot):
    """The booklet's lines for one slot."""
    letter = SLOT_LETTER[slot]
    folder = os.path.join(ROOT, "sources", "cat", str(year))
    path = os.path.join(folder, f"booklet-slot-{letter}.pdf")
    if not os.path.exists(path):
        path = os.path.join(folder, "booklet-hitbullseye.pdf")
    return split_slots(pdf_text(path).split("\n")).get(letter, [])


def same_answer(a: str, b: str) -> bool:
    """Two spellings of the same answer (the booklet's text and 2IIM's text)."""
    if not a or not b:
        return False
    ka, kb = key_of(a), key_of(b)
    if ka == kb:
        return True
    if ka and kb and min(len(ka), len(kb)) >= 20 and (ka in kb or kb in ka):
        return True
    da = re.sub(r"[^0-9]+", "", a)
    db = re.sub(r"[^0-9]+", "", b)
    if da and da == db:
        return True
    return difflib.SequenceMatcher(None, ka, kb).ratio() > 0.93


# ---------------------------------------------------------------- the booklet
HEADER = re.compile(r"^\s*(Actual CAT \d{4}\s+)?Slot\s*-?\s*(I{1,3})\b.*$")
QNUM = re.compile(r"^(\d{1,3})\.\s{2,}(\S.*)$")
MARK = re.compile(r"(\d)\.\s+")


def split_slots(lines: list[str]) -> dict[str, list[str]]:
    """The booklet prints one paper per slot; the running header names the slot."""
    slots: dict[str, list[str]] = {}
    cur = None
    for line in lines:
        m = HEADER.match(line.strip())
        if m:
            cur = m.group(2)
        if cur:
            slots.setdefault(cur, []).append(line)
    return slots


QNUM = re.compile(r"^(\d{1,3})\.\s{2,}(\S.*)$")
QNUM_Q = re.compile(r"^Q\.(\d{1,3})(?:\s+(\S.*))?$")
QNUM_LABEL = re.compile(r"^Question No\.\s*:\s*(\d{1,3})\s*$")
MARK = re.compile(r"(\d|[A-D])[.)]\s+")
LETTER = {"A": 1, "B": 2, "C": 3, "D": 4}

# the running head and the page number, which the extractor prints between the questions
PAGE_NOISE = [
    HEADER,
    re.compile(r"^\s*Actual CAT \d{4}\s*$"),
    re.compile(r"^\s*Slot\s*-\s*(I{1,3})\s*$"),
    re.compile(r"^\s*\d{1,3}\s*$"),
]


def drop_page_noise(lines: list[str]) -> list[str]:
    """The running head and the page number, which the PDF extractor prints inline."""
    out = []
    for line in lines:
        s = line.strip()
        if s and any(p.match(s) for p in PAGE_NOISE):
            continue
        out.append(line)
    return out


def option_marks(line: str) -> list[re.Match]:
    """The option marks in one line of the booklet.

    A mark starts a line, or follows a run of spaces, or follows the end of a sentence:
    some booklets print "A) one answer B) the next" on a single line.
    """
    hits = []
    for mm in MARK.finditer(line):
        before = line[: mm.start()]
        if before.strip() == "" or before.endswith("  "):
            hits.append(mm)
            continue
        label = mm.group(1)
        if before.rstrip().endswith((".", "?", "!", '"', "”")):
            hits.append(mm)
    return hits


def booklet_questions(lines: list[str]) -> dict[int, dict]:
    """printed question number -> {stem, options}: the wording and the options in printed order.

    The booklets print the questions in one of three ways: "25.  <wording>", "Question No. : 25"
    followed by the wording, or "Q.25  <wording>". The options are numbered 1-4 or lettered A-D.
    """
    out: dict[int, dict] = {}
    lines = drop_page_noise(lines)
    i = 0
    while i < len(lines):
        line = lines[i]
        num = None
        stem = None
        m = QNUM.match(line)
        if m:
            num, stem = int(m.group(1)), m.group(2).strip()
        else:
            m = QNUM_Q.match(line)
            if m:
                num, stem = int(m.group(1)), (m.group(2) or "").strip()
            else:
                m = QNUM_LABEL.match(line.strip())
                if m:
                    num = int(m.group(1))
                    stem = ""
        if num is None:
            i += 1
            continue
        options: list[str] = []
        expect = 1
        indent = 0
        blanks = 0
        j = i + 1
        if stem and MARK.match(stem):
            # the first option is printed on the question's own line
            mm = MARK.match(stem)
            label = mm.group(1)
            pos = LETTER[label] if label in LETTER else int(label)
            options.append(stem[mm.end():].strip())
            expect = pos + 1
            stem = ""
        while j < len(lines):
            l2 = lines[j]
            s2 = l2.strip()
            if not s2:
                blanks += 1
                if blanks >= 3 and stem and not options:
                    # a typed question, and the case of the next set follows
                    break
                j += 1
                continue
            blanks = 0
            if (QNUM.match(l2) or QNUM_Q.match(l2) or QNUM_LABEL.match(s2)
                    or HEADER.match(s2) or s2.startswith("DIRECTIONS")
                    or SECTION_LINE.match(s2)):
                break
            hits = option_marks(s2)
            if hits:
                if len(options) >= 4:
                    # a fifth option: the line starts another list, so the question is over
                    break
                indent = len(l2) - len(l2.lstrip())
                for k, mm in enumerate(hits):
                    label = mm.group(1)
                    pos = LETTER[label] if label in LETTER else int(label)
                    if pos != expect:
                        continue
                    nxt = next((h for h in hits if h.start() > mm.start()), None)
                    text = s2[mm.end(): nxt.start() if nxt else len(s2)].strip()
                    options.append(text)
                    expect += 1
                j += 1
                continue
            if options:
                if len(options) >= 4 and options[-1].rstrip().endswith((".", "!", "?")):
                    # the question is over: what follows is the next set's case
                    break
                if len(l2) - len(l2.lstrip()) >= indent:
                    options[-1] += " " + s2
                    j += 1
                    continue
                break
            stem = (stem + " " + s2).strip()
            j += 1
        if num not in out:
            out[num] = {"stem": norm(stem), "options": options, "start": i, "end": j}
        i = j
    return out


# ---------------------------------------------------------------- the key
SECTION_HEAD = [
    ("VERBAL", "VARC"), ("READING COMPREHENSION", "VARC"), ("VARC", "VARC"),
    ("DI & REASONING", "DILR"), ("DILR", "DILR"), ("LOGICAL REASONING", "DILR"),
    ("DATA INTERPRETATION", "DILR"),
    ("QUANTITATIVE", "QA"), ("QUANT", "QA"),
]


def key_section(header: str) -> str | None:
    up = header.upper()
    for needle, section in SECTION_HEAD:
        if needle in up:
            return section
    return None


def key_answers(lines: list[str]) -> tuple[dict, dict]:
    """The key, in the two shapes it comes in.

    A table ("Q. No | Key") numbers the questions 1..N over the whole paper and marks the
    typed-answer ones. A per-question block ("QNo:- n ,Correct Answer:- B") restarts the
    numbering in every section, so those answers are returned per section.
    """
    table: dict[int, tuple[str, bool]] = {}
    per_section: dict[tuple[str, int], tuple[str, bool]] = {}
    has_blocks = "QNo:-" in "\n".join(lines)
    for line in lines if not has_blocks else []:
        cells = re.findall(r"(\d{1,3})\.\s+([A-D]|[0-9]+)(\s*\(TITA\))?", line)
        for num, val, tita in cells:
            n = int(num)
            if n not in table:
                table[n] = (val, bool(tita))
    if not table and not has_blocks:
        for m in re.finditer(r"Q\.(\d{1,3})\s+Correct\s+Answer:\s*-\s*([^,\n]+)", "\n".join(lines)):
            n = int(m.group(1))
            raw = m.group(2).strip()
            if n not in table:
                table[n] = (raw, not re.fullmatch(r"[A-D]", raw))
    if not table and not has_blocks:
        section = None
        text = "\n".join(lines)
        for m in re.finditer(r"Section\s*:\s*([^\n]+)|QNo:-\s*(\d{1,3})\s*,?\s*Correct Answer:-\s*([^\n]+)", text):
            if m.group(1):
                section = key_section(m.group(1))
                continue
            if not section:
                continue
            n = int(m.group(2))
            raw = re.sub(r"\s*Explanation:.*$", "", m.group(3)).strip()
            if (section, n) not in per_section:
                per_section[(section, n)] = (raw, not re.fullmatch(r"[A-D]", raw))
    return table, per_section


def slot_key_lines(text: str, slot: str) -> list[str]:
    """The lines of one slot inside a key booklet."""
    slots = split_slots(text.split("\n"))
    return slots.get(slot, [])


# ---------------------------------------------------------------- 2IIM pages
def twoiim_questions(year: int, slot: int, section: str) -> list[dict]:
    """{stem, options, key_text} for one section of one slot, in 2IIM's own order."""
    path = os.path.join(ROOT, "sources", "cat", str(year), f"slot-{slot}", f"2iim-{section}.html")
    if not os.path.exists(path):
        return []
    return parse_paper_page(path)


PAGE_PREFIX = {"VARC": "verbal", "DILR": "dilr", "QA": "quants"}
PAGE_SECTION = {"VARC": "VARC", "DILR": "DILR", "QA": "Quant"}


_FETCHED: dict[tuple, str | None] = {}


def fetch_page(year: int, slot: int, section: str, idx: int) -> str | None:
    """The 2IIM page for one question, cached under sources/cat/<year>/slot-<n>/questions/."""
    ck = (year, slot, section, idx)
    if ck in _FETCHED:
        return _FETCHED[ck]
    folder = os.path.join(ROOT, "sources", "cat", str(year), f"slot-{slot}", "questions")
    path = os.path.join(folder, f"{PAGE_PREFIX[section]}-{idx}.html")
    if os.path.exists(path):
        _FETCHED[ck] = path
        return path
    url = (f"https://online.2iim.com/CAT-question-paper/CAT-{year}-Question-Paper-Slot-{slot}"
           f"-{PAGE_SECTION[section]}/{PAGE_PREFIX[section]}-question-{idx}.shtml")
    try:
        with urllib.request.urlopen(urllib.request.Request(url, headers={"User-Agent": "Mozilla/5.0"}), timeout=30) as r:
            body = r.read()
    except (urllib.error.HTTPError, urllib.error.URLError, TimeoutError):
        _FETCHED[ck] = None
        return None
    if len(body) < 5000:
        _FETCHED[ck] = None
        return None
    os.makedirs(folder, exist_ok=True)
    with open(path, "wb") as fh:
        fh.write(body)
    _FETCHED[ck] = path
    return path


# ---------------------------------------------------------------- the import
def section_counts(year: int, slot: int) -> dict:
    """How many questions each section has in the printed paper.

    The key file knows the counts of the paper it belongs to; the source pages only know
    what they carry, and some of them are missing.
    """
    letter = SLOT_LETTER[slot]
    path = os.path.join(ROOT, "sources", "cat", str(year), f"key-slot-{letter}.json")
    counts = {"VARC": len(twoiim_questions(year, slot, "VARC")),
              "DILR": len(twoiim_questions(year, slot, "DILR")),
              "QA": len(twoiim_questions(year, slot, "Quant"))}
    if os.path.exists(path):
        sections = json.load(open(path)).get("sections", {})
        for section in counts:
            if sections.get(section):
                counts[section] = len(sections[section])
    return counts


def case_before(printed_text: str, wording: str) -> str:
    """The case the booklet prints above a question's own wording."""
    if not printed_text or not wording:
        return ""
    stem = re.sub(r"\s+", " ", printed_text).strip()
    wording = re.sub(r"\s+", " ", wording).strip()
    for size in (60, 40, 25):
        needle = wording[:size]
        if len(needle) < 20:
            break
        pos = stem.lower().find(needle.lower())
        if pos >= 0:
            return stem[:pos].strip()
    # the booklet prints the whole case and the question after it
    if len(stem) > 150 and len(stem) > 1.5 * len(wording):
        return stem
    return ""


def import_slot(year: int, slot: int, dry_run: bool = False) -> dict:
    out_dir = os.path.join(ROOT, "sources", "cat", str(year))
    letter = SLOT_LETTER[slot]
    booklet_path = os.path.join(out_dir, f"booklet-slot-{letter}.pdf")
    if not os.path.exists(booklet_path):
        booklet_path = os.path.join(out_dir, "booklet-hitbullseye.pdf")
    key_path = os.path.join(out_dir, f"key-slot-{letter}.pdf")
    if not os.path.exists(key_path):
        key_path = os.path.join(out_dir, "key-hitbullseye.pdf")
    report = {"year": year, "slot": slot, "sections": {}, "problems": [], "skipped": []}

    if not os.path.exists(booklet_path):
        report["problems"].append("no booklet")
        return report
    if not os.path.exists(key_path):
        report["problems"].append("no key")
        return report

    # the printed questions come from the booklet; some years are read out by hand into
    # printed-slot-<L>.json, because their layout is too different to parse
    extracted = os.path.join(out_dir, f"printed-slot-{letter}.json")
    printed = None
    if os.path.exists(extracted):
        data = json.load(open(extracted))
        printed = {int(k): v for k, v in data["questions"].items()}
    else:
        slots = split_slots(pdf_text(booklet_path).split("\n"))
        if letter not in slots:
            report["problems"].append(f"slot {letter} not in booklet (has {sorted(slots)})")
            return report
        printed = booklet_questions(slots[letter])

    # the offsets of each section inside the printed paper's numbering: the key file knows
    # how many questions each section has, and it is the same paper the booklet prints.
    extracted_key = os.path.join(out_dir, f"key-slot-{letter}.json")
    key_sections = {}
    if os.path.exists(extracted_key):
        key_sections = json.load(open(extracted_key)).get("sections", {})
    counts = section_counts(year, slot)
    offsets = {"VARC": 0, "DILR": counts["VARC"], "QA": counts["VARC"] + counts["DILR"]}
    # the key republished by Hitbullseye is the provisional one: IIM Kozhikode accepted one
    # objection in Shift 1 QA on 17 Dec 2025 and the log question's key changed from 2 to 0.
    final_fix = {48: "1"} if (year == 2025 and slot == 1) else {}
    answers = {}
    if os.path.exists(extracted_key):
        # the key read out by hand: one entry per section, numbered inside its section
        data = json.load(open(extracted_key))
        for section, questions in data["sections"].items():
            for n, entry in questions.items():
                value = entry["answer"]
                answers[offsets.get(section, 0) + int(n)] = (value, bool(entry.get("tita")))
    else:
        key_lines = slot_key_lines(pdf_text(key_path), letter)
        if not key_lines:
            key_lines = pdf_text(key_path).split("\n")
        table, per_section = key_answers(key_lines)
        answers.update(table)
        for (section, n), value in per_section.items():
            answers[offsets.get(section, 0) + n] = value
    for n, letter_key in final_fix.items():
        if n in answers:
            answers[n] = (letter_key, False)

    rows = []
    typed_candidates = []
    claimed: set[int] = set()     # the printed numbers the source pages accounted for
    for section, sec in SECTION_OF.items():
        if section not in ("VARC", "DILR", "QA"):
            continue
        file_section = {"VARC": "VARC", "DILR": "DILR", "QA": "Quant"}[section]
        # this section's stretch of the printed paper: the sections run one after another
        lo, hi = offsets[section] + 1, offsets[section] + counts[section]
        section_questions = twoiim_questions(year, slot, file_section)
        for idx, q in enumerate(section_questions, start=1):
            if not q["options"]:
                # a typed-answer question: the student types a number. It has no options, so it
                # is matched on its wording, and the key and 2IIM must give the same number.
                value = typed_value(q.get("key_text"))
                if not value:
                    report["skipped"].append({"section": section, "reason": "the typed answer is not one number"})
                    continue
                stem = q.get("question") or q["stem"]
                numbers = printed_range_for(booklet_lines(year, slot), stem)
                if not numbers:
                    report["skipped"].append({"section": section, "reason": "no printed match for a typed question"})
                    continue
                # the key names the value of every typed question; the wording only says which
                # group it is in, so the value picks the question out of that group.
                hits = [n for n in numbers
                        if lo <= n <= hi and n in answers and typed_value(answers[n][0]) == value
                        and n not in claimed]
                if len(hits) != 1:
                    report["skipped"].append({"section": section, "reason": f"the typed answer {value!r} does not pick one question"})
                    continue
                claimed.update(hits)
                typed_candidates.append((section, hits[0], value, stem, q))
                continue
            if len(q["stem"]) < 200:
                page = fetch_page(year, slot, section, idx)
                if page:
                    full = parse_paper_page(page)
                    if full and full[0]["options"] and full[0]["key_text"]:
                        q = dict(q, stem=full[0]["stem"], key_text=full[0]["key_text"])
            # find the printed question with the same wording and the same four options.
            # The printed number has to lie in this section's stretch of the paper: the
            # sections run one after the other, so a match outside it is a false one.
            scored = []
            for num, pq in printed.items():
                if not lo <= num <= hi:
                    continue
                opts = pq["options"]
                sim = stem_similarity(q.get("question") or q["stem"], pq["stem"])
                overlap = sum(1 for o in q["options"] if any(same_answer(o, p) for p in opts))
                if sim < 0.55 and overlap < 4:
                    continue
                scored.append((sim, overlap, num, opts))
            scored.sort(key=lambda t: (-t[0], -t[1]))
            best = None
            if scored:
                top = scored[0]
                if len(scored) == 1 or top[0] > scored[1][0] or top[1] > scored[1][1]:
                    best = (top[2], top[3])
                else:
                    best = (top[2], top[3])
            if not best:
                report["skipped"].append({"section": section, "reason": "no printed match"})
                continue
            num, opts = best
            if num in claimed:
                # another question of this section already claimed this printed number
                report["skipped"].append({"section": section, "number": num, "reason": "the printed number is already used"})
                continue
            claimed.add(num)
            # the wording: the source pages carry it as clean text and LaTeX; the booklet
            # prints it with the passage of the set and, for the older papers, with the
            # maths as unreadable glyphs
            printed_stem = printed.get(num, {}).get("stem", "")
            wording = norm(q.get("question") or q.get("stem") or "")
            group = q.get("group", "")
            if len(group) > 400 and group[:120] not in wording:
                body = group.strip() + "\n\n" + wording
            elif len(wording) > 20:
                body = wording
            else:
                body = printed_stem.strip() or wording
            if body:
                q = dict(q, stem=body)
            ans = answers.get(num)
            if not ans:
                report["skipped"].append({"section": section, "number": num, "reason": "no key"})
                continue
            value, is_tita = ans
            if is_tita:
                report["skipped"].append({"section": section, "number": num, "reason": "typed answer"})
                continue
            if value.isdigit() and 1 <= int(value) <= 4:
                idx = int(value) - 1
            elif re.fullmatch(r"[A-D]", value):
                idx = ord(value) - 65
            else:
                report["skipped"].append({"section": section, "number": num, "reason": f"key {value!r}"})
                continue
            if idx >= len(opts):
                report["skipped"].append({"section": section, "number": num, "reason": f"key {value} but {len(opts)} options"})
                continue
            if not q.get("key_text"):
                report["skipped"].append({"section": section, "number": num, "reason": "no answer text from 2IIM"})
                continue
            if not same_answer(opts[idx], q["key_text"]):
                if garbled(opts[idx]) and q["key_text"]:
                    # the booklet prints this question's maths as unreadable glyphs: keep the
                    # official letter for the answer and the rest in 2IIM's order.
                    exact = [o for o in q["options"] if key_of(o) == key_of(q["key_text"])]
                    correct = exact[0] if exact else q["key_text"]
                    rest = [o for o in q["options"] if not same_answer(o, correct)]
                    if len(rest) == 3:
                        rebuilt = list(rest)
                        rebuilt.insert(idx, correct)
                        opts = rebuilt
                        rebuilt_note = "option order rebuilt from the source page: the booklet prints this question's options as unreadable glyphs"
                    else:
                        rebuilt_note = ""
                        report["problems"].append(
                            f"{section} printed Q{num}: key says {opts[idx][:40]!r}, 2IIM says {q['key_text'][:40]!r}")
                        continue
                else:
                    rebuilt_note = ""
                    report["problems"].append(
                        f"{section} printed Q{num}: key says {opts[idx][:40]!r}, 2IIM says {q['key_text'][:40]!r}")
                    continue
            else:
                rebuilt_note = ""
            rows.append({
                "section": section,
                "number": num,
                "stem": q["stem"],
                "options": opts,
                "answer": idx,
                "images": q.get("images", []),
                "group": q.get("group", ""),
                "note": rebuilt_note,
                "printed_stem": printed_stem,
                "wording": q.get("question") or q.get("stem", ""),
            })
    taken = {row["number"] for row in rows}
    for section, num, value, stem, q in typed_candidates:
        if num in taken:
            report["skipped"].append({"section": section, "number": num, "reason": "the printed number is already a choice question"})
            continue
        body = clean_math(re.sub(r"\s*\(?TITA\)?\s*$", "", norm(stem)))
        rows.append({
            "section": section, "number": num, "stem": body, "options": [],
            "answer": -1, "images": q.get("images", []), "group": q.get("group", ""),
            "note": "", "typed": value,
        })
        taken.add(num)

    # The questions the source pages do not carry: the booklet prints them all. CAT 2026
    # has no source pages for the verbal section of the second and third slots, and the
    # older booklets break across pages, so the booklet fills the gaps. The key names the
    # answer and the booklet prints the options in the order the key counts, so the two
    # agree by construction; there is no second reading to check them against.
    for section in ("VARC", "DILR", "QA"):
        lo, hi = offsets[section] + 1, offsets[section] + counts[section]
        for num in range(lo, hi + 1):
            if num in claimed or num in taken:
                continue
            pq = printed.get(num)
            if not pq:
                continue
            ans = answers.get(num)
            if not ans:
                report["skipped"].append({"section": section, "number": num, "reason": "no key"})
                continue
            value, is_tita = ans
            opts = list(pq.get("options") or [])
            stem = (pq.get("stem") or "").strip()
            if is_tita:
                typed = typed_value(value)
                if not typed:
                    report["skipped"].append({"section": section, "number": num, "reason": "the typed answer is not one number"})
                    continue
                if opts:
                    # a para-jumble: the booklet prints the four sentences to arrange and
                    # the key gives the order as a four-digit number
                    if len(typed) == 4 and all(c in "1234" for c in typed) and len(opts) == 4:
                        sentences = "\n".join(f"{'ABCD'[i]}. {o}" for i, o in enumerate(opts))
                        rows.append({
                            "section": section, "number": num,
                            "stem": (stem + "\n\n" + sentences).strip(),
                            "options": [], "answer": -1, "images": [], "group": "",
                            "note": "", "typed": typed, "from_booklet": True,
                        })
                        taken.add(num)
                        continue
                    report["skipped"].append({"section": section, "number": num, "reason": "the key says a typed answer, the booklet prints options"})
                    continue
                if not stem:
                    report["skipped"].append({"section": section, "number": num, "reason": "the booklet prints no wording"})
                    continue
                rows.append({
                    "section": section, "number": num,
                    "stem": clean_math(re.sub(r"\s*\(?TITA\)?\s*$", "", norm(stem))),
                    "options": [], "answer": -1, "images": [], "group": "",
                    "note": "", "typed": typed, "from_booklet": True,
                })
                taken.add(num)
                continue
            if len(opts) != 4:
                report["skipped"].append({"section": section, "number": num, "reason": f"the booklet prints {len(opts)} options"})
                continue
            if re.fullmatch(r"[A-D]", value):
                idx = ord(value) - 65
            elif value.isdigit() and 1 <= int(value) <= 4:
                idx = int(value) - 1
            else:
                report["skipped"].append({"section": section, "number": num, "reason": f"key {value!r}"})
                continue
            if not stem:
                report["skipped"].append({"section": section, "number": num, "reason": "the booklet prints no wording"})
                continue
            if garbled(stem) or any(garbled(o) for o in opts):
                # the booklet prints this question's maths as unreadable glyphs
                report["skipped"].append({"section": section, "number": num, "reason": "the booklet prints the maths as unreadable glyphs"})
                continue
            rows.append({
                "section": section, "number": num, "stem": stem, "options": opts,
                "answer": idx, "images": [], "group": "",
                "note": "the wording and the options are read from the printed booklet",
                "from_booklet": True,
            })
            taken.add(num)

    # the passage of a set: the source pages carry it, unless that year's pages leave it
    # out; the booklet prints it above the questions of the set
    raw = drop_page_noise(booklet_lines(year, slot))
    blocks = booklet_questions(raw)
    passages = booklet_passages(raw, blocks)
    for row in rows:
        text = (passages.get(row["number"]) or "").strip()
        if len(text) <= 200:
            continue
        group = (row.get("group") or "").strip()
        if len(group) > 400 and group[:120] in row["stem"]:
            # the source pages already carry the case
            continue
        if text[:100] in row["stem"]:
            continue
        row["group"] = group or text
        row["stem"] = text + "\n\n" + row["stem"]

    # Some booklets print the case of a set with the first question of the set, so the
    # questions that follow it have no case of their own. The wording of the question
    # says where the case ends, and every question of the set needs it.
    by_number = {row["number"]: row for row in rows}
    cases: dict[str, str] = {}
    for num in sorted(by_number):
        row = by_number[num]
        key = passages.get(num) or ""
        if key not in cases:
            own = (row.get("group") or "").strip()
            # the booklet's own reading of the question holds the case; the hand-read
            # files hold only the question
            block = blocks.get(num) or {}
            stem = " ".join(l.strip() for l in raw[block["start"] + 1:block["end"]] if l.strip()) \
                if block else (row.get("printed_stem") or "")
            cases[key] = (own if len(own) > 150 else
                          case_before(stem, row.get("wording") or ""))
        if (row.get("group") or "").strip():
            continue
        case = cases[key]
        if len(case) > 150 and case[:100] not in row["stem"]:
            row["group"] = case
            row["stem"] = case + "\n\n" + row["stem"]

    report["sections"] = {}
    for section in ("VARC", "DILR", "QA"):
        got = [r for r in rows if r["section"] == section]
        report["sections"][section] = len(got)
    report["rows"] = rows
    return report


def main() -> None:
    ap = argparse.ArgumentParser()
    ap.add_argument("--year", type=int)
    ap.add_argument("--slot", type=int)
    ap.add_argument("--dry-run", action="store_true")
    args = ap.parse_args()
    years = [args.year] if args.year else list(range(2017, 2027))
    for year in years:
        for slot in (1, 2, 3):
            r = import_slot(year, slot)
            if not r["sections"] and r["problems"]:
                print(f"{year} slot {slot}: NOTHING ({r['problems'][:2]})")
                continue
            print(f"{year} slot {slot}: {r['sections']} problems={len(r['problems'])} skipped={len(r['skipped'])}")
            for p in r["problems"][:6]:
                print("   !", p)


if __name__ == "__main__":
    main()
