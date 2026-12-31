# CAT sources

Everything the CAT questions in `corpus/cat/questions/` were built from. Nothing here is edited
by hand except the two JSON files marked "read out by hand" below, which are extractions of the
PDFs next to them.

```
<year>/
  booklet-hitbullseye.pdf     the printed paper (all slots) with the printed option order
  booklet-slot-<L>.pdf        the printed paper of one slot, for the years with per-slot files
  key-hitbullseye.pdf         the convenor answer key, all slots
  key-slot-<L>.pdf            the convenor answer key of one slot
  printed-slot-<L>.json       the printed questions of one slot, read out by hand (some years)
  key-slot-<L>.json           the answer key of one slot, read out by hand (some years)
  slot-<n>/
    2iim-<section>.html       the paper as 2IIM prints it: clean wording, LaTeX, and the key
    questions/                the same paper's per-question pages, for the questions whose
                              wording the paper page leaves out
```

- The **booklet** is what a candidate saw: the question numbers and the order of the options.
- The **key** is the convenor's answer key, republished by Hitbullseye.
- The **2IIM pages** carry the wording and the maths as LaTeX, and name the right option by its
  text, which is how the two sources are checked against each other.

A question is published only when the key's option and 2IIM's answer name the same answer. Where
2IIM does not carry a question at all — CAT 2026 has no verbal pages for the second and third
slots — the booklet's own wording and options are published, and the key's letter picks the answer
out of them; those questions say so in their `checks`. See `scripts/cat_import.py` (reads the
sources, matches them), `scripts/cat_write_corpus.py` (writes the corpus), `scripts/cat_check.py`
(checks what a student would notice) and `scripts/cat_apply_solves.py` (folds in the blind
solves).

`PERMISSION.md` records the permission to reproduce these files.
