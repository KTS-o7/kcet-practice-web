# Multi-exam Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Make the KCET practice app exam-agnostic, so a new four-option MCQ exam is added by adding `corpus/<exam-id>/`, with no visible change for KCET students.

**Architecture:** Each exam is a folder under `corpus/` holding an `exam.json` profile, chapters, questions and images. The Go binary loads every exam, scopes the API and the attempts table to an exam, and the React app reads sections, names, colours, timings and labels from the profile.

**Tech Stack:** Go 1.27 with `modernc.org/sqlite`; React 19, Vite 8, Tailwind v4 and TanStack Query in `web/`; one binary embedding `web/dist` and `corpus`.

**Spec:** `docs/superpowers/specs/2026-12-24-multi-exam-design.md`

## Global Constraints

- KCET students see no change: same URLs, copy, colours, timings, titles and scores.
- No exam data in code. A search for `physics`, `chemistry` or `mathematics` in `*.go`, `*.ts`, `*.tsx`, `*.css` and `web/index.html` finds nothing. A search for `KCET` in those files finds only `KCET_SECRET`, `KCET_ADMINS`, `KCET_BACKEND`, `kcet_session`, `kcet.db`, module `kcet`, package `kcet-web` and the `kcet.shenthar.me` host check in `web/src/lib/analytics.ts`.
- Four options, one mark per right answer, no negative marking. `all` is reserved: no exam id or section id may be `all`.
- Question ids are unique across every exam; a duplicate is a startup error naming both files.
- Database changes are additive (`addColumn`). The old binary must start on a migrated database.
- The corpus JSON format is unchanged: questions keep `subject`, `chapters.json` keeps its shape, `images` on a question stays a bare filename.
- The pre-commit hook (`.githooks/pre-commit`, React Plumber 0.10.0) runs on every commit that stages `web/`. Never commit with `--no-verify`. Fix new drift; if a finding is intended, record it with `node node_modules/.bin/plumber ledger accept <key> --why "..."` in `web/` and commit `web/.plumber/ledger.jsonl`.
- Commits carry no Co-Authored-By or other attribution lines.
- A fresh worktree needs `bun install` and `bun run build` in `web/` before any Go build, because `main.go` embeds `web/dist`.

## Lanes

The tasks are independent enough to run in parallel worktrees, branched from the commit that finishes Task 1.

| Lane | Tasks | Notes |
|---|---|---|
| Backend | Task 2, then Task 3 | One agent, in order: Task 3 needs Task 2's types. |
| Frontend | Task 4 | Develops against the contract below; runtime check happens in Task 6. |
| Scripts and docs | Task 5 | Independent of the Go and TypeScript work. |
| Verification | Task 6 | Owned by the orchestrator; the "before" capture can start as soon as this plan is committed. |

## Review Focus

Five conditions the spec implies that no task's own checks exercise, each pinned in the task that owns the code:

- **A section that no longer exists in the profile, on an old attempt.** History, Results, Progress and the admin pages must show the raw id and a neutral colour, not crash or print `undefined`. Pinned in Task 4.
- **An unknown exam id or section id in a request.** The API answers 404 for the exam and 400 for the section; it never creates an empty test or panics. Pinned in Task 3.
- **A question id or image name that exists in two exams.** The loader refuses to start on a duplicate id, and images are served per exam. Pinned in Task 2.
- **A rollback after the migration.** A binary built from `75800e4` starts on the migrated database and lists the same attempts. Pinned in Task 6.
- **A section with no verified questions.** Setup shows its empty state, the attempt endpoint answers 409 "No questions available for that yet.", and nothing panics. Pinned in Task 3.

---

### Task 1: Move the corpus and add the KCET profile

**Files:**
- Move: `corpus/questions/` → `corpus/kcet/questions/`, `corpus/chapters.json` → `corpus/kcet/chapters.json`, `corpus/images/` → `corpus/kcet/images/`, `corpus/review.md` → `corpus/kcet/review.md`
- Create: `corpus/kcet/exam.json`

**Interfaces:**
- Produces: the layout every later task reads, and the profile schema below.

- [ ] **Step 1: Move the four paths with `git mv`**

- [ ] **Step 2: Create `corpus/kcet/exam.json` with exactly this content**

```json
{
  "id": "kcet",
  "name": "KCET",
  "full_label": "Full KCET",
  "sections": [
    { "id": "physics", "name": "Physics", "short_name": "Phy", "color": "amber" },
    { "id": "chemistry", "name": "Chemistry", "short_name": "Chem", "color": "teal" },
    { "id": "mathematics", "name": "Mathematics", "short_name": "Maths", "color": "purple" }
  ],
  "paper": { "questions": 60, "duration_s": 4200 },
  "quick": { "seconds_per_question": 60, "counts": [10, 20, 30, 45], "default_count": 20, "max_count": 180 },
  "past_paper_source_type": "pyq",
  "chapter_groups": [
    { "key": "11", "label": "Class 11" },
    { "key": "12", "label": "Class 12" }
  ],
  "features": { "out_of_syllabus": true },
  "labels": {
    "section": "Subject",
    "section_plural": "Subjects",
    "chapter": "Chapter",
    "chapter_plural": "Chapters",
    "answer_key_kind": "official",
    "paper_note": "like the OMR window"
  }
}
```

- [ ] **Step 3: Check the move**

Run: `git status --short | grep -c '^R'` and `ls corpus corpus/kcet`
Expected: renames only, and `corpus/kcet/` holds `exam.json`, `chapters.json`, `images/`, `questions/`, `review.md`.

- [ ] **Step 4: Commit**

```bash
git add -A corpus
git commit -m "Move the KCET corpus under corpus/kcet and add its profile"
```

The Go binary does not start at this commit: the old loader still looks for `corpus/questions`. Task 2 fixes that.

---

### Task 2: Exam model, loader, images and selection

**Files:**
- Create: `exam.go`, `exam_test.go`
- Modify: `corpus.go` (record types stay; `Corpus` and `LoadCorpus` go), `select.go`, `main.go`

**Interfaces:**
- Produces (Task 3, Task 6 rely on these exact names):

```go
type Section struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	ShortName string `json:"short_name"`
	Color     string `json:"color"`
}
type PaperSpec struct {
	Questions int `json:"questions"`
	DurationS int `json:"duration_s"`
}
type QuickSpec struct {
	SecondsPerQuestion int   `json:"seconds_per_question"`
	Counts             []int `json:"counts"`
	DefaultCount       int   `json:"default_count"`
	MaxCount           int   `json:"max_count"`
}
type ChapterGroup struct {
	Key   string `json:"key"`
	Label string `json:"label"`
}
type Features struct {
	OutOfSyllabus bool `json:"out_of_syllabus"`
}
type Labels struct {
	Section       string `json:"section"`
	SectionPlural string `json:"section_plural"`
	Chapter       string `json:"chapter"`
	ChapterPlural string `json:"chapter_plural"`
	AnswerKeyKind string `json:"answer_key_kind"`
	PaperNote     string `json:"paper_note"`
}
type Profile struct {
	ID                   string         `json:"id"`
	Name                 string         `json:"name"`
	FullLabel            string         `json:"full_label"`
	Sections             []Section      `json:"sections"`
	Paper                PaperSpec      `json:"paper"`
	Quick                QuickSpec      `json:"quick"`
	PastPaperSourceType  string         `json:"past_paper_source_type"`
	ChapterGroups        []ChapterGroup `json:"chapter_groups"`
	Features             Features       `json:"features"`
	Labels               Labels         `json:"labels"`
}

type Exam struct {
	Profile   Profile
	Questions map[string]*Question   // every question of this exam
	BySection map[string][]*Question // verified, four options
	Chapters  map[string][]Chapter   // by section
	Papers    []Paper
	Flagged   int
}
func (e *Exam) Section(id string) (Section, bool)
func (e *Exam) ChapterLabel(section, chapter string) string // "Uncategorised" for an empty id, the id with dashes as spaces when unknown

type Exams struct {
	List      []*Exam               // lexical order of id
	ByID      map[string]*Exam
	Questions map[string]*Question  // every question of every exam, keyed by id
}
func LoadExams(fsys fs.FS) (*Exams, error)
func (x *Exams) ExamOf(qid string) *Exam // nil when the id is unknown; used by admin reports and suspects
```

- `pickMock(c *Corpus, ...)` and `pickRandom(c *Corpus, ...)` in `select.go` become `pickMock(e *Exam, section string, n int, includeOOS bool, h pickHistory) []*Question` and `pickRandom(e *Exam, section string, chapters map[string]bool, n int, includeOOS bool, h pickHistory) []*Question`. The rules do not change; `eligible` takes `*Exam`.
- `App` in `api.go` holds `exams *Exams` in place of `corpus *Corpus`; Task 3 rewires the handlers.
- `main.go` logs one line per exam: `exam kcet: 7870 questions (13 flagged), 57 papers`.

- [ ] **Step 1: Write the loader test in `exam_test.go`**

Use `testing/fstest.MapFS`. Five cases, each its own test function:

- `TestLoadExamsTwoExams`: two exams with different section ids, one question each; asserts `List` order, `ByID`, `Questions` has both ids, each exam's `BySection` has its own question.
- `TestLoadExamsRejectsBadProfile`: a profile whose `id` differs from its folder name, and one with a section id of `all`; both must return an error.
- `TestLoadExamsRejectsOrphanQuestionsFolder`: a `questions/<section>/` folder the profile does not list returns an error.
- `TestLoadExamsRejectsDuplicateQuestionID`: the same question id in both exams returns an error whose text contains both file paths.
- `TestLoadExamsRejectsUnknownSectionOnQuestion`: a question whose `subject` is not a section of its exam returns an error.

- [ ] **Step 2: Run the test and see it fail**

Run: `go test ./...`
Expected: FAIL, `LoadExams` undefined.

- [ ] **Step 3: Implement `exam.go`**

`LoadExams` reads the directory entries of the root, sorts them by name, and for each directory requires `exam.json`. Validation, all fatal:

- `id` equals the folder name, matches `^[a-z0-9-]+$`, and is not `all`.
- Section ids are unique, none is `all`, each has a `questions/<section>/` directory; a questions directory with no matching section is an error.
- `color` is one of `amber`, `teal`, `purple`, `blue`, `rose`, `green`.
- `paper.questions`, `paper.duration_s`, `quick.seconds_per_question` and `quick.max_count` are positive; `quick.default_count` and every entry of `quick.counts` are between 1 and `quick.max_count`.
- Every question's `subject` is a section of the exam. A `subject` that differs from the question's folder is logged with `log.Printf` and otherwise accepted.
- A question id seen in an earlier exam is an error naming both files.
- `chapters.json` is optional. Chapter names are stored per section, so the same chapter id in two sections is fine.
- A question is "live" when `status == "verified"` and it has exactly four options; only live questions reach `BySection` and papers. `Flagged` counts `status == "flagged"`.
- Papers are built from `source.type == profile.past_paper_source_type` and `source.year > 0`. Paper id is `<exam id>-<year>-<section>` and name is `<exam name> <year>`. Order inside a paper is by `source.number`; papers are sorted by year descending, then section id.
- The root must contain at least one exam.

- [ ] **Step 4: Run the test and see it pass**

Run: `go test ./...`
Expected: PASS, five tests.

- [ ] **Step 5: Rewire `select.go` and `main.go`**

`select.go` takes `*Exam`. `main.go` calls `LoadExams`, logs one line per exam, and serves images at `GET /img/{exam}/{name}` behind `app.authedHandler`, with `Cache-Control: private, max-age=31536000, immutable`, 404 for an unknown exam or a missing file, and `http.FileServer` over that exam's `images` directory. The app must start when an exam has no `images` directory. `Corpus.Public` moves to `Exam.Public`: its `Images` become `/img/<exam>/<name>` paths, and its other fields are unchanged. `-dev` and `-corpus` keep their meaning: `-corpus` points at the folder that holds the exam folders.

- [ ] **Step 6: Check the app starts on the real corpus**

Run: `bun install && bun run build` in `web/`, then `go run . -dev -addr 127.0.0.1:8099 -db /tmp/kcet-dev.db` from the repo root.
Expected: a log line `exam kcet: 7870 questions (13 flagged), 57 papers` and `listening on http://127.0.0.1:8099`. The API will not work until Task 3; that is expected.

- [ ] **Step 7: Commit**

```bash
git add exam.go exam_test.go corpus.go select.go main.go
git commit -m "Load every exam from corpus/<id>/exam.json"
```

---

### Task 3: Exam column, exam-scoped API and admin

**Files:**
- Modify: `store.go`, `api.go`, `admin.go`

**Interfaces:**
- Consumes: `Exams`, `Exam`, `Profile` and the pick functions from Task 2.
- Produces: the HTTP contract Task 4 and Task 6 build against.

| Method and path | Auth | Response |
|---|---|---|
| `GET /api/exams` | public | `[{"id":"kcet","name":"KCET","full_label":"Full KCET"}]`, sorted by id |
| `GET /api/exams/{exam}/meta` | session | `{"exam": <profile>, "subjects": [...], "papers": [...], "flagged": 13}` |
| `POST /api/exams/{exam}/attempts` | session | `{"id": "..."}` |
| `GET /api/exams/{exam}/attempts` | session | array of attempts, each with `exam` |
| `GET /api/exams/{exam}/stats` | session | today's stats shape |
| `GET /api/attempts/{id}` | session | today's detail shape; the attempt object gains `exam` |
| `DELETE /api/attempts/{id}` | session | `{"ok": true}` |
| `PUT /api/attempts/{id}/responses/{qid}` | session | `{"ok": true}` |
| `POST /api/attempts/{id}/reveal/{qid}` | session | today's review item |
| `POST /api/attempts/{id}/submit` | session | the attempt |
| `POST /api/reports` | session | `{"ok": true}` |
| `GET /api/admin/overview` | admin | today's shape plus `exams` |
| `GET /api/admin/students/{id}?exam=<id>` | admin | today's shape for that exam |
| `GET /healthz` | public | `{"ok":true,"questions":7870,"version":"...","exams":["kcet"]}` |

`/api/meta`, `POST /api/attempts`, `GET /api/attempts` and `GET /api/stats` are removed.

- [ ] **Step 1: Add the column in `store.go`**

After the existing `addColumn` calls: `addColumn(db, "attempts", "exam", "TEXT NOT NULL DEFAULT 'kcet'")`. `Attempt` gains `Exam string \`json:"exam"\``. `CreateAttempt`, `attemptCols` and `scanAttempt` carry it. `ListAttempts(userID int64, limit int, exam string)`, `History(userID int64, exam string)` and `SeenInAttempts(userID int64, exam string)` filter by `attempts.exam`; an empty `exam` means every exam.

- [ ] **Step 2: Rewire `api.go`**

- A helper resolves `{exam}` to `*Exam`; an unknown id answers 404 `{"error":"unknown exam"}`.
- `meta` walks `exam.Profile.Sections` in order and returns the same per-section and per-chapter numbers as today, plus `exam: exam.Profile`.
- `createAttempt` keeps the five modes. A section that is not in the profile answers 400. The count is clamped to `1..quick.max_count`, falling back to `quick.default_count`. Titles and durations come from the profile:

| Mode | Questions | Title | Duration in seconds |
|---|---|---|---|
| `mock` | `paper.questions` from the section | `<section name> mock` | `paper.duration_s` |
| `full` | `paper.questions` per section, sections in profile order | `<full_label> mock` | `len(sections) * paper.duration_s` |
| `quick`, `chapter` | `count` | `<section name> · N questions`, or the chapter names for `chapter` | `N * quick.seconds_per_question` when timed, or when `quick` and not practice |
| `year` | the paper's questions | `<paper name> <section name>` | `paper.duration_s * N / paper.questions` unless practice and not timed |

  `full` stores `subject = "all"`, as today. Mock and full in practice without a timer get duration 0, as today. No questions answers 409 `{"error":"No questions available for that yet."}`. The two validation messages use the profile labels in lower case: `pick a <section>` and `pick at least one <chapter>`.
- `history`, `finish`, `getAttempt`, `reveal`, `saveResponse` and `statsFor` resolve questions through the attempt's exam. A question id that is not in that exam is treated as removed, exactly as a deleted question is today.
- `statsFor(userID int64, exam *Exam)` seeds from the profile's sections and keys chapters by section and chapter id.
- `listAttempts` finishes expired attempts as today, then returns the exam's attempts.
- The analytics call sites are unchanged; the frontend adds the `exam` property.

- [ ] **Step 3: Rewire `admin.go`**

`buildOverview` keeps signups, activity, retention, `modes`, `kinds` and the student list global. The subject mix becomes a list of `{exam, subject, started, finished}`, and `hardest`, `suspects` and `reports` each gain `exam`. The exam for a report or a suspect comes from `Exams.ExamOf(qid)`; a report whose question is gone keeps an empty `exam`. A new `exams` list gives `{key, started, finished}` per exam. `adminStudent` requires `exam`; a missing or unknown value answers 400.

- [ ] **Step 4: Check the contract by hand**

With the app from Task 2 running on a copy of a database that has attempts:

```bash
curl -s localhost:8099/healthz
curl -s localhost:8099/api/exams
curl -s -b jar -c jar -X POST localhost:8099/api/login -d '{"username":"...","password":"..."}'
curl -s -b jar localhost:8099/api/exams/kcet/meta | head -c 600
curl -s -b jar localhost:8099/api/exams/nope/meta
curl -s -b jar -X POST localhost:8099/api/exams/kcet/attempts -d '{"mode":"mock","subject":"physics","practice":false,"timed":true,"include_oos":false}'
curl -s -b jar -X POST localhost:8099/api/exams/kcet/attempts -d '{"mode":"mock","subject":"biology","practice":false,"timed":true,"include_oos":false}'
```

Expected: `questions` 7870 and `exams` `["kcet"]`; the exam list; meta with an `exam` block; 404 for `nope`; a new attempt id; 400 for `biology`. Stop the app afterwards.

- [ ] **Step 5: Commit**

```bash
git add store.go api.go admin.go
git commit -m "Scope attempts, API and admin to an exam"
```

---

### Task 4: Frontend reads the exam from the profile

**Files:**
- Modify: `web/index.html`, `web/src/index.css`, `web/src/lib/types.ts`, `web/src/lib/format.ts`, `web/src/lib/api.ts`, `web/src/lib/queries.ts`, `web/src/components/Shell.tsx`, `web/src/components/ui.tsx`, `web/src/components/AttemptRow.tsx`, `web/src/components/QuestionImages.tsx`, `web/src/components/test/Palette.tsx`, `web/src/router.tsx`, `web/src/routes/Home.tsx`, `web/src/routes/Setup.tsx`, `web/src/routes/Test.tsx`, `web/src/routes/Results.tsx`, `web/src/routes/History.tsx`, `web/src/routes/Progress.tsx`, `web/src/routes/Admin.tsx`, `web/src/routes/AdminStudent.tsx`, `web/src/routes/Login.tsx`
- Create: `web/src/lib/exam.tsx`

**Interfaces:**
- Consumes: the HTTP contract in Task 3.
- Produces: an exam context.

```ts
export type SectionColor = 'amber' | 'teal' | 'purple' | 'blue' | 'rose' | 'green'
export interface ExamProfile {
  id: string
  name: string
  full_label: string
  sections: { id: string; name: string; short_name: string; color: SectionColor }[]
  paper: { questions: number; duration_s: number }
  quick: { seconds_per_question: number; counts: number[]; default_count: number; max_count: number }
  past_paper_source_type: string
  chapter_groups: { key: string; label: string }[]
  features: { out_of_syllabus: boolean }
  labels: {
    section: string
    section_plural: string
    chapter: string
    chapter_plural: string
    answer_key_kind: string
    paper_note: string
  }
}
export interface ExamSummary { id: string; name: string; full_label: string }
```

`useExam()` returns the loaded profile plus `sectionName(id)`, `sectionShort(id)` and the colour class helpers. For a section id that is not in the profile, `sectionName` returns the raw id and the colour helpers return the neutral `bg-muted` / `text-muted` classes.

- [ ] **Step 1: Types and API**

`SubjectId` and `AttemptSubject` become `string`. `Meta` gains `exam: ExamProfile`; `Attempt` gains `exam: string`. `api.ts` gains `exams()` for `GET /api/exams`, and `meta`, `stats`, `attempts`, `createAttempt` and `adminStudent` take the exam id and call the exam-scoped paths. `test_started`, `test_submitted` and `question_reported` send `exam`. Query keys in `queries.ts` include the exam id.

- [ ] **Step 2: Exam context**

`web/src/lib/exam.tsx` exports an `ExamProvider` and `useExam()`. The provider sits inside `RequireAuth` in `components/Shell.tsx`, so it also covers `/test/:id`. It loads `GET /api/exams`, uses the first exam until a picker exists, and loads that exam's meta. `Login.tsx` is outside `RequireAuth`: it reads the name from `GET /api/exams` for its line `ಕಾಗದ · <name> practice`. `web/index.html` title becomes `Kaagada`, and the app sets `Kaagada · <name> practice` once the list has loaded.

- [ ] **Step 3: Palette**

In `index.css`, replace `--color-physics`, `--color-chemistry` and `--color-mathematics` with `--color-amber`, `--color-teal` and `--color-purple` holding the same light and dark values, and add `--color-blue`, `--color-rose` and `--color-green` chosen to match the existing three's contrast against paper and surface in both themes. Colour helpers map a profile colour to `bg-<name>`, `text-<name>` and `var(--color-<name>)`. Delete `subjectText` and `subjectBg` in `ui.tsx` and `strokeVar` in `Progress.tsx`.

- [ ] **Step 4: Delete the hard-coded subject tables and rewire every caller**

Delete `SUBJECTS`, `subjectName`, `subjectShort` and `isSubject` from `format.ts`. `modeName` becomes a function of the profile: `full` is `full_label`, `chapter` is `<labels.chapter>-wise`, the other three keep their text. `retakeHref` keeps `/practice/<section>`, where the section comes from the attempt. Every caller listed in Files uses `useExam()`; `AttemptRow`, `SubjectChip` and `Palette` read names and colours from it.

- [ ] **Step 5: Copy**

Every sentence that names KCET or a section is computed from the profile or uses a label. The rendered KCET text must be identical to today's. The sentences to replace:

| File | Today | Source |
|---|---|---|
| `Home.tsx` | `Full KCET` (heading and `aria-label`) | `full_label` |
| `Home.tsx` | `180 questions, 3 h 30 min, all three papers back to back` | sections, `paper` |
| `Home.tsx` | `Being checked against the official keys first.` | `labels.answer_key_kind` |
| `Home.tsx` | fallback section `physics`, warm-up `count=10` | first section with questions, `quick.counts[0]` |
| `Setup.tsx` | `Physics, Chemistry and Mathematics back to back — 60 questions each, 3 h 30 min.` | section names, `paper` |
| `Setup.tsx` | `N from past KCET papers` | `name` |
| `Setup.tsx` | `60 questions · 70 min`, `10–45 questions · 1 min each` | `paper`, `quick` |
| `Setup.tsx` | `Real exam pace — 70 min to answer, like the OMR window.` | `paper.duration_s`, `labels.paper_note` |
| `Setup.tsx` | `Questions from topics dropped from the current KCET syllabus.` | `name` |
| `Setup.tsx` | `Three 60-question papers, Physics then Chemistry then Mathematics, in one sitting.` | sections, `paper` |
| `Setup.tsx` | `Each paper is spread across chapters the way past KCET papers are.` | `name` |
| `Setup.tsx` | `60 questions spread across chapters in the same proportion as past KCET papers.` | `paper`, `name` |
| `Setup.tsx` | `Drawn from the whole subject, unseen questions first.` | `labels.section`, lower case |
| `Setup.tsx` | `A minute per question when timed — a touch faster than the KCET pace of 70 seconds.` | `quick`, `name`, `paper.duration_s / paper.questions` |
| `Setup.tsx` | `Pick at least one chapter.`, `N chapters` | `labels.chapter`, `labels.chapter_plural` |
| `Setup.tsx` | `Every question is checked against the official answer key before it shows up here.` | `labels.answer_key_kind` |
| `Setup.tsx` | `Past KCET papers appear here once they're checked.` | `name` |
| `Setup.tsx` | counts `COUNTS = [10,20,30,45]`, cap 180, plan maths `60`, `210*60`, `70*60`, `n*60`, `70*60*n/60` | `quick`, `paper` |
| `Test.tsx` | `Full KCET · <section>` | `full_label` |
| `History.tsx` | `Full KCET` | `full_label` |
| `Progress.tsx` | `How each subject is going`, `Subject`, `All subjects · last 8 weeks` | `labels.section`, `labels.section_plural` |
| `AdminStudent.tsx` | `By subject` | `labels.section` |
| `Login.tsx` | `ಕಾಗದ · KCET practice` | `name` |

- [ ] **Step 6: Setup page behaviour**

The live summary uses the profile numbers. The chapter picker groups by `chapter_groups`, comparing each group's `key` with the string form of a chapter's `class`; a chapter that matches no group goes into a trailing "Other" group, as today; with no `chapter_groups` the list is flat. The out-of-syllabus switch is hidden when `features.out_of_syllabus` is false. An unknown `:subject` in the URL redirects to `/`, as today.

- [ ] **Step 7: Check**

Run in `web/`: `bunx tsc -b --noEmit`, `bun run lint`, `bun run build`.
Expected: all three exit 0. Then run the searches in Global Constraints; both must come back clean apart from the allowed product names.

- [ ] **Step 8: Commit**

```bash
git add web
git commit -m "Read sections, names, colours and timings from the exam profile"
```

If the pre-commit hook blocks the commit, fix the finding or record it as intended; never use `--no-verify`.

---

### Task 5: Scripts, docs and the dev corpus

**Files:**
- Modify: `scripts/assemble.py`, `scripts/build_bank_corpus.py`, `scripts/apply_resolve.py`, `scripts/bank_report.py`, `scripts/bank_summary.py`, `scripts/make_adjudication_batches.py`, `scripts/make_second_solve_batches.py`, `scripts/workflows/extract.js`, `scripts/latex_fix.py` (docstring), `scripts/bank_chapters.py` (docstring), `sources/manual/bank/README.md`, `docs/api.md`, `docs/design.md`, `docs/deploy.md`, `docs/analytics.md`
- Move: `dev/sample-corpus` contents into the new shape

**Interfaces:**
- Consumes: the layout from Task 1.
- Produces: nothing other tasks import.

- [ ] **Step 1: Re-point the corpus paths**

Every reference to `corpus/questions`, `corpus/chapters.json`, `corpus/images` and `corpus/review.md` becomes the `corpus/kcet/...` path, including the text `assemble.py` writes into `review.md`. The scripts' own logic, the hard-coded subject triple and the `bank-kcet.json` filename stay.

- [ ] **Step 2: Check that the pipeline still reproduces the corpus**

Run: `python3 scripts/assemble.py` from the repo root, then `git status --short corpus`. `work/` is gitignored and absent from a fresh worktree; link it first with `ln -s <path to the main checkout>/work work`.
Expected: no output from `git status`. If anything differs, stop and report the diff instead of committing it.

- [ ] **Step 3: Dev corpus**

Give `dev/sample-corpus` the new shape: an exam folder with `exam.json`, `chapters.json`, `questions/<section>/` and `images/`, so that `-dev -corpus <folder holding it>` starts. The runtime check belongs to Task 6, because the loader lands in Task 2; here, check that every JSON file under the sample corpus parses, and say which folder `-corpus` should point at.

- [ ] **Step 4: Docs**

`docs/api.md`: the endpoints in Task 3, the profile fields, `/img/<exam>/<name>`, the attempt `exam` field. `docs/design.md`: the palette names instead of the subject tokens, and no "KCET practice" wordmark. `docs/deploy.md`: `corpus/kcet/...` paths. `docs/analytics.md`: the `exam` property on `test_started`, `test_submitted` and `question_reported`.

- [ ] **Step 5: Commit**

```bash
git add scripts sources docs dev
git commit -m "Point the KCET pipeline and docs at corpus/kcet"
```

---

### Task 6: Verify no change for KCET, then a second exam

**Files:** none in the repo. Everything runs in a scratch directory.

**Interfaces:**
- Consumes: the integrated branch.
- Produces: the evidence for the PR.

- [ ] **Step 1: Capture "before" from `main` as it is after PR #11 (`74ee617`)**

Build that commit, start it with `-dev` on a fresh SQLite file, sign up a user through the API, create one attempt in each of the five modes with the same inputs, answer a few questions, submit some, and save: `/healthz`, `/api/meta`, `/api/stats`, `/api/attempts`, each created attempt's id, question count, duration and title, and the database file. Take screenshots of Home, a section's Setup page, a test, Results, History, Progress and Admin at 1366×768 at 125% zoom and at a 390-pixel width.

- [ ] **Step 2: Compare the API on the integrated branch**

Start the integrated branch against a copy of that database. `GET /api/exams/kcet/meta` must equal the saved `/api/meta` plus the `exam` block. `/api/exams/kcet/stats` and `/api/exams/kcet/attempts` must equal the saved ones apart from the new `exam` field. Five new attempts with the same inputs must have the same counts, durations and titles. Paper ids, paper names and section order must be unchanged. No row may be rewritten: compare the attempts and responses tables before and after the first start.

- [ ] **Step 3: Rollback check**

Build `75800e4` and start it against the migrated copy. It must start and list the same attempts.

- [ ] **Step 4: Compare the screens**

Repeat the screenshots and compare with Step 1 at layout level: same components, labels, counts and order. A running clock, relative dates and the random draw of questions may differ.

- [ ] **Step 5: Production data**

Fetch the latest `/opt/kcet/backups/kcet-*.db` from the server read-only into the scratch directory. Start the integrated branch on a copy: the 4 attempts and 80 responses must still be there with the same scores.

- [ ] **Step 6: A second exam with no code change**

Add `corpus/demo/` with a profile named `demo`, two sections, a handful of four-option verified questions and one image. Start the app: `/api/exams` lists `demo` and `kcet`; a full attempt on `demo` works from create to submit to stats through the API; a KCET attempt is unaffected. A question id repeated in both exams must stop startup. Remove `corpus/demo/` afterwards.

- [ ] **Step 7: Full checks**

Run: `go vet ./...`, `go test ./...`, `go build ./...`, and in `web/` `bunx tsc -b --noEmit`, `bun run lint`, `bun run build`, then `python3 scripts/assemble.py` and `git status --short corpus`, then `scripts/deploy.sh --build-only`.
Expected: every command exits 0 and `git status` prints nothing.

- [ ] **Step 8: Report**

Write up what each step showed, with the commands and their output, and anything that differs from the spec.
