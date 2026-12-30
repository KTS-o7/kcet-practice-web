# Permission to reproduce — the CAT papers

## What was granted

Every source listed below was contacted by email before its material was copied into this
repository, and each owner agreed to the material being reproduced here, on the basis that
this app is not used commercially.

The permission covers: the question text (stems, passages, options, DILR sets and charts),
the answer key, and the extracted question data derived from these files.

No email addresses or other personal contact details are recorded in this repository.

## Sources covered by that permission

| Source | What was taken | Where |
|---|---|---|
| 2IIM Online CAT Coaching — the CAT paper pages for 2017 to 2026 | The question text, the option lists, the passages, the LaTeX and the charts; 2IIM names the right option by its text | `<year>/slot-<n>/2iim-*.html`, `<year>/slot-<n>/questions/` |
| Hitbullseye — "Actual CAT 20xx" booklets | The printed paper: the question numbers as printed and the order of the options a candidate saw | `<year>/booklet-*.pdf` |
| Hitbullseye — "Actual CAT 20xx (Answer Keys)" | The convenor answer key, republished, with the publishers' write-ups | `<year>/key-*.pdf` |
| Career Launcher — "CAT Actual Paper 2025 Slot 1 Q & Sol" | A reproduction of the printed paper and the publisher's worked solutions, used to check the wording and the answers | `2025-slot-1/careerlauncher-slot-1-solved-paper.pdf` |
| Catking / IIMKing — "CAT 2025 Slot 1 Complete Question Paper" | The paper with memory-based solutions, used only as an independent check of the answers | `2025-slot-1/catking-slot-1-paper-and-solutions.pdf` |
| ThinkCAT — the CAT 2025 Slot 1 archive | Per-question option lists and answer letters, used to check the printed option order | `2025-slot-1/thinkcat-slot-1-questions.json` |
| IIM Kozhikode — media release of 17 December 2025 | The official record of the objection window: 187 objections across three sections and three shifts, one QA objection in Shift 1 accepted | `2025-slot-1/iim-kozhikode-media-release-2025-12-17.pdf` |

## How the permission is honoured in the app

- Every question carries the credit of the sources it was taken from (`source.name`, `source.file`
  and `source.key_file` in the corpus, and `checks.credit` on the question).
- The exam profile links back to the public source pages under `resources`.
- Nothing from these files is sold, and the app is not used commercially.

If a source withdraws its permission, delete its files from this folder and the questions that
cite them in `corpus/cat/`.

## One correction the official release forced

The answer key republished by Hitbullseye is the **provisional** key. IIM Kozhikode's media
release of 17 December 2025 records that one QA objection in Shift 1 was accepted: the
logarithm question's key changed from 2 to 0. The app follows the final key, so that question
carries a note saying so (`checks.notes`).
