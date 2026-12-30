# Adding an exam

An exam is a **folder** under `corpus/`. The Go loader reads it when the binary starts, so a bad
folder stops the app instead of shipping a half-finished exam. This page is the contract the
loader enforces and the steps to get an exam in front of students.

Everything here is what the loader does. The code that decides is `exam.go` (the profile and the
folders), `scoring.go` (selection, scoring, subsections, marking) and `corpus.go` (the question
record).

## The shape of an exam

```
corpus/<exam-id>/
  exam.json                     # required: everything about the exam that is not a question
  chapters.json                 # optional: chapter names per section
  images/                       # optional: diagrams, one file per name used in a question
  questions/<section-id>/       # one folder per section of the profile
    <anything>.json             # a JSON array of questions
```

- The folder name is the exam id: lower-case letters, digits and dashes (`^[a-z0-9-]+$`). `all` is
  reserved for full attempts and cannot be an exam or a section id.
- Every question file is a JSON **array** of questions. Files under `questions/` are read
  recursively, but a question must sit in the folder of its own section: a question with
  `"subject": "physics"` belongs in `questions/physics/`, whatever the file is called.
- Only `.json` files are read. Other files in the folders are ignored.

## The profile: `exam.json`

One object. **Unknown keys are rejected**, so a typo is an error, not a silent no-op.

| Key | Type | Default | What it does |
|---|---|---|---|
| `id` | string | required | The exam id. Must equal the folder name. |
| `name` | string | required | Short name, e.g. `"KCET"`. Shown in the chooser and on the login page. |
| `full_label` | string | required | Title of a full test, e.g. `"Full KCET"`. |
| `sections` | array | required | One entry per section, in the order the paper runs. Not empty. |
| `paper` | object | required | `{questions, duration_s}`. The default paper for the exam and for every section without its own. Both numbers must be positive. |
| `paper_label` | string | empty | Words added to the title of every year paper, e.g. `"(MCQs only)"` gives the paper the title `CAT 2025 Slot 1 (MCQs only)`. Use it when the year paper is not the whole paper. |
| `paper_by_version` | boolean | `false` | `true` keeps one paper per version instead of one per year and section. The version comes from the question's `source.version` (a slot, say), and the paper id becomes `<exam-id>-<year>-<version>-<section-id>`. |
| `practice_note` | string | empty | Short disclosure shown on the exam home and setup screens. Use it to explain any format differences or repeated content. |
| `resources` | array | empty | Optional external references on the exam home page. Each entry needs a nonempty `label` and an HTTPS `url` without credentials. |
| `quick` | object | required | `{seconds_per_question, counts, default_count, max_count}` for quick drills. |
| `past_paper_source_type` | string | required | The `source.type` that builds year papers, e.g. `"pyq"`. Must not be blank. |
| `scoring` | object | `{correct: 1, wrong: 0}` | Marks for the exam. See [Scoring](#scoring). |
| `selection` | string | `"single"` | `"single"`, `"multiple"` or `"typed"`. The exam's default for every question. |
| `timing` | string | `"shared"` | `"shared"` (one clock for the whole test) or `"section"` (each section opens in order on fixed server times). |
| `chapter_groups` | array | `[]` | `{key, label}` headings for the chapter picker. The key is compared with the chapter's `class` as text. |
| `features` | object | `{}` | `{out_of_syllabus: boolean}`. Shows the out-of-syllabus toggle. |
| `labels` | object | see below | The words the app uses for an exam's parts. |

`quick` is checked hard: `seconds_per_question` and `max_count` must be positive, `counts` must not
be empty and must rise strictly, every count must sit between 1 and `max_count`, and
`default_count` must sit between 1 and `max_count`.

### Sections

| Key | Type | Default | What it does |
|---|---|---|---|
| `id` | string | required | The section id. Letters, digits, `_` and `-`; must start with a letter or a digit. Unique in the exam. |
| `name` | string | required | Full name, e.g. `"Physics"`. |
| `short_name` | string | required | Short name for chips, e.g. `"Phy"`. |
| `color` | string | required | One of `amber`, `teal`, `purple`, `blue`, `rose`, `green`. |
| `selection` | string | inherit | `"single"`, `"multiple"` or `"typed"`. Empty means "use the exam's". |
| `scoring` | object | inherit | Marks for this section. |
| `paper` | object | the exam's `paper` | `{questions, duration_s}` for this section only. Both positive. |
| `subsections` | array | `[]` | Ordered parts of the section. See below. |

A section's paper comes from its own `paper` when it has one, otherwise from the exam's `paper`.
Either way `questions` and `duration_s` must be positive.

### Subsections

| Key | Type | Default | What it does |
|---|---|---|---|
| `id` | string | required | The subsection id. Same shape as a section id. Unique in the section. |
| `name` | string | required | Shown to the student, e.g. `"Part B"`. |
| `questions` | number | required | How many questions this subsection contributes. Must be positive. |
| `answer_limit` | number | none | Answer any **K** of the subsection's questions. Between 1 and `questions`. |
| `selection` | string | inherit | `"single"`, `"multiple"` or `"typed"`. |
| `scoring` | object | inherit | Marks for this subsection. |

When a section has subsections, their `questions` must add up to the section's `paper.questions`.
Every question of that section must then name one of them in its `subsection` field.

### Scoring

```json
"scoring": { "correct": 4, "wrong": -1, "partial": 1 }
```

| Key | Type | Default | What it does |
|---|---|---|---|
| `correct` | number | required | Marks for a correct answer. Must be positive. |
| `wrong` | number | required | Marks for a wrong answer. Must not be positive (0 or negative). |
| `partial` | number | `0` | Marks per selected correct option when the set is incomplete. Must not be negative. |

Marks are numbers with at most two decimals (`2`, `2.5`, `-0.25`). `wrong` must be present
whenever you write a `scoring` object: leaving it out is an error, not zero.

`partial` only counts for a **multiple** selection question answered with a strict subset of the
accepted options and no wrong option. A partial answer never counts as a correct answer. If
`partial` is `0`, an incomplete set is marked wrong instead.

The loader also refuses a multiple question where the partial marks could reach the full marks
(`partial × (accepted − 1) >= correct`), because then a half answer would be worth as much as a
right one.

The exam's default is `correct: 1, wrong: 0` — one mark for a right answer, nothing for a wrong
one or a skip.

### Labels

| Key | Default |
|---|---|
| `section` | `"Section"` |
| `section_plural` | `"Sections"` |
| `chapter` | `"Chapter"` |
| `chapter_plural` | `"Chapters"` |
| `answer_key_kind` | `"official"` |
| `paper_note` | `""` |

The first five must not be blank. `paper_note` is the short line shown with the paper.

## The questions

Each entry of a question file is one question.

| Key | Type | Default | What it does |
|---|---|---|---|
| `id` | string | required | Unique in the whole corpus, not just this exam. Letters, digits, `_` and `-`; must start with a letter or a digit. |
| `subject` | string | required | The section id. Must match the folder the file sits in. |
| `chapter` | string | `""` | The chapter id. If it is not in `chapters.json`, the app shows the id with dashes turned into spaces. |
| `subsection` | string | `""` | The subsection id. Required when the section has subsections. |
| `stem` | string | required | The question. Markdown, with `$…$` or `$$…$$` for LaTeX. |
| `options` | array of strings | required | 2 to 26 options. None may be blank. Left out of a typed question. |
| `answer` | number | first accepted | The index of the main correct option, counting from 0. |
| `accepted` | array of numbers | `[answer]` | Every option index that is correct. Alternate answers live here. |
| `accepted_text` | array of strings | — | Typed questions only: every number that is correct, e.g. `["42"]`. See [Typed answers](#typed-answers). |
| `images` | array of strings | `[]` | File names in this exam's `images/` folder. |
| `status` | string | `""` | `"verified"` questions are checked and drawn. Anything else (e.g. `"flagged"`) is kept in the bank, counted as flagged, and never drawn. A question with no `status` is not verified, so it is never drawn. |
| `in_syllabus` | boolean | `true` | `false` marks it out of syllabus: kept out of the draw unless the student asks for out-of-syllabus questions. |
| `source` | object | `{}` | `{type, name, year, version, number, file, page, key_file}`. |
| `selection` | string | inherit | Per-question `"single"`, `"multiple"` or `"typed"`. |
| `scoring` | object | inherit | Per-question marks. |
| `explanation` | string | empty | Plain text solution returned only after a practice reveal or submission. |
| `checks` | anything | — | Extra notes. The loader keeps them and ignores them. |

A question's rules are resolved in this order, each step overriding the one before:
**exam → section → subsection → question**. `answer_limit` comes from the subsection only.

### Typed answers

A question with `"selection": "typed"` has no options. The student types a number, as in CAT's
type-in-the-answer questions, and `accepted_text` holds the key:

```json
{
  "id": "cat-2025-s1-qa-52", "subject": "qa", "stem": "…",
  "selection": "typed", "scoring": { "correct": 3, "wrong": 0 }, "accepted_text": ["42"]
}
```

- Leave out `options`, `answer` and `accepted`. The loader refuses a typed question that has them.
- An answer is right when it is **exactly** one of the accepted numbers. Only the spelling is
  forgiven: spaces around it, leading zeros and trailing decimal zeros, so `042`, `42.0` and `42`
  are the same answer. There is no rounding and no tolerance: `0.33` is not `1/3`. List every
  form the official key accepts.
- An answer is a plain decimal number of up to 20 characters: digits, one `.`, a leading `-`.
  Words, fractions, commas and units are refused. An order such as `3142` is a number too.
- CAT takes no marks off for a wrong typed answer, so write `"wrong": 0`. When a question makes
  itself typed in an exam with negative marking it must state its own `scoring`, so the penalty is
  never inherited by accident.

Year papers are built from the questions whose `source.type` equals `past_paper_source_type` and
whose `source.year` is above zero. They are ordered by `source.number`, one paper per year and
section, and the paper id is `<exam-id>-<year>-<section-id>`. With `paper_by_version` the paper
also splits on the question's `source.version`, so an exam that keeps one paper per slot has one
paper per slot: `<exam-id>-<year>-<version>-<section-id>`.

Only **verified** questions are checked for a stem, options, answers and images. A question that
is not verified still needs a valid id of its own and a `subject` that matches its folder.

### `chapters.json` (optional)

```json
{
  "physics": [
    { "id": "mechanics", "name": "Mechanics", "class": 11, "in_syllabus": true }
  ]
}
```

One key per section id. `id` and `name` are required, `class` and `in_syllabus` are optional.
Chapter ids are unique inside a section, and the same id may mean different chapters in two
sections.

### `images/` (optional)

A file name must start with a letter or a digit and may then hold letters, digits, `.`, `_` and
`-`. Every name a question uses must exist as a non-empty file in this exam's `images/` folder.
They are served at `/img/<exam-id>/<name>` and need a signed-in session. Browsers cache them for a
year, so a **replacement needs a new file name**.

## What the validator rejects

`-check-corpus` fails, with the reason on stderr and exit code 1, when:

- the profile has an unknown key, or trailing data after it;
- the id does not match the folder name, or is not lower-case letters, digits and dashes, or is
  `all`;
- `name`, `full_label` or `past_paper_source_type` is blank;
- `selection` is not `single`, `multiple` or `typed`, or `timing` is not `shared` or `section`;
- a label is blank, or a chapter group has a blank key or label, or two groups share a key;
- there are no sections, a section id is repeated, is `all`, or has a bad shape;
- a section's `color` is not one of the six palette names;
- a paper has zero or fewer questions, or zero or fewer seconds;
- a subsection is invalid or repeated, has no name, or asks for zero questions;
- an `answer_limit` is below 1 or above the subsection's `questions`;
- a section's subsection counts do not add up to the section's `paper.questions`;
- `quick` counts are empty, not rising, or outside 1..`max_count`, or `default_count` is outside
  1..`max_count`;
- a `scoring` object has no positive `correct`, a missing or positive `wrong`, a negative
  `partial`, or more than two decimals;
- a section folder is missing for a section, or a folder under `questions/` is not a section;
- a question id is repeated, has a bad shape, or names a subject that is not a section of the exam
  or does not match the folder it sits in;
- a verified question has no stem, fewer than 2 or more than 26 options, a blank option, an
  accepted option that is out of range or repeated, or an answer that is out of range or not an
  accepted option;
- a typed question has options, `answer` or `accepted`, has no `accepted_text`, has one that is not
  a number or is repeated, or inherits negative marking without its own `scoring`; or a choice
  question has `accepted_text`;
- a multiple-selection question has no accepted options, or its partial marks could reach its
  full marks;
- a question names a subsection that does not exist, or a section with subsections has a question
  without one;
- a question uses an image that is missing or empty;
- `chapters.json` names a section that does not exist, or a chapter with a bad or repeated id, or
  a blank name.

## Check it locally

```sh
go build -o /tmp/kcet .        # needs web/dist: cd web && bunx vite build, if it is missing
/tmp/kcet -check-corpus        # the corpus embedded in the binary
/tmp/kcet -check-corpus -corpus path/to/folder-of-exam-folders
```

It prints one line per exam and stops:

```
kcet: 3 sections, 7870 questions (13 flagged), 57 papers
demo-exam: 2 sections, 9 questions (1 flagged), 2 papers
```

Exit code 0 means every exam loaded. Exit code 1 means one did not, and the loader's message is
on stderr. There is no database, no server and no account involved, so it is safe to run anywhere.

To check an exam that is not in the shipped corpus yet, point `-corpus` at a folder that holds
exam folders, for example `dev/sample-corpus`.

## Try it without shipping it

`dev/sample-corpus/` is a corpus folder that holds a small KCET and a synthetic `demo-exam`. The
demo exam is built to show what a second exam needs: two sections, a per-section paper, a
subsection with an answer limit, multiple selection with partial marks, a typed answer, a
wrong-answer penalty and `"timing": "section"`.

```sh
go run . -dev -corpus dev/sample-corpus -db /tmp/kcet-dev.db -addr 127.0.0.1:8080
```

`-dev` serves the corpus from disk, so edits show up on the next restart, and the cookie is not
marked Secure. Sign up with a throwaway name (this is a local database, never production) and the
exam chooser lists both exams. Use the demo exam to check the exam chooser, the setup screen, the
section clock, the marking and the review.

To try an exam of your own, drop a copy of its folder into `dev/sample-corpus/` next to `kcet`
and start the server the same way.

## Ship it

1. Put the exam in `corpus/<exam-id>/`, the same folder you tested. `dev/` is not shipped: the
   deploy script exports only the Go files, `web/` and `corpus/`.
2. Check it: `/tmp/kcet -check-corpus -corpus corpus` (the folder of exam folders) and
   `/tmp/kcet -check-corpus` (the embedded corpus, after a rebuild).
3. Open a pull request. The reviewer checks the profile against this page, the question ids are
   unique, and the counts in the `-check-corpus` output look right.
4. Merge to `main` the way the repository does it: squash merge, no trailers.
5. Deploy: `scripts/deploy.sh`. It builds exactly the commit on GitHub's `main`, ships the binary
   and rolls back if the new one does not come up. The database is never touched.
6. Check `https://<site>/healthz`: it reports the version, the question count and the exam ids.

A new exam is added, never swapped: the exams in the corpus are listed in id order and the
student picks one. Nothing about KCET changes.
