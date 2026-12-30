# API (Go server, same origin, JSON, cookie session)

All `/api/*` except signup, login, reset and `GET /api/exams` return 401 `{"error"}` when not logged in. Errors: `{"error": "human readable message"}`.

## Auth
- `POST /api/signup` `{username, password}` → 201 `User {id, name}` (sets HttpOnly cookie). 409 name taken, 400 bad name / password < 6 chars, 429 too many tries.
- `POST /api/login` `{username, password}` → `User {id, name}` (sets cookie). 401 wrong name or password, 429 too many tries.
- `POST /api/logout` → `{ok}`
- `GET /api/me` → `User & {admin: boolean}`
- `POST /api/signup` also returns `recovery_code` (shown once), and `GET /api/me` includes `has_recovery`.
- `POST /api/reset` `{username, code, password}` (not logged in) → `User & {recovery_code}`. Checks the one-time
  recovery code (any case, dashes optional). Sets the new password, issues a fresh code (the used one is spent), signs
  out every other device, and logs this one in. 401 `"Name or recovery code isn't right."`. Same per-IP limit and
  per-account lockout as login.
- `POST /api/account/recovery` `{current}` → `{recovery_code}`. Needs the current password (403 if wrong). Replaces
  the old code.
- `POST /api/account/password` `{current, password}` → `{ok}`. Needs the current password (403 if wrong, 400 if the new
  one isn't 6–72 characters). Bumps the account's session generation, which signs out every other device, and
  re-issues this device's cookie.

Limits: 8 failed logins or sign-ups per IP per 15 minutes (429). Separately, 10 wrong passwords for one account
name within an hour, from any IP, lock that name for 15 minutes after the last wrong try (429, even with the right
password). Unknown names are counted the same way, so the response doesn't reveal whether an account exists. Wrong
"current password" tries on `/api/account/password` count too. Counts are in memory and reset on restart.

Sessions: the cookie carries the account's session generation. Every authenticated request checks it against
`users.session_gen`, so a password change (or a deleted account) ends old logins. Cookies from before this existed
count as generation 0 and keep working until the first password change.

## Exams
`GET /api/exams` (no session) → `{ id, name, full_label }[]`, sorted by id. Exam names only; counts, chapters and
questions stay behind a session.

## Meta
`GET /api/exams/{exam}/meta` → 404 `{"error":"unknown exam"}` for an unknown id
```ts
{
  exam: Profile,
  subjects: { id: string /*section id*/, count: number /*in-syllabus verified*/, pyq: number,
              chapters: { id, name, class: 11|12, in_syllabus: boolean, count, pyq, out_of_syllabus }[],
              subsections?: { id, count, out_of_syllabus }[], mixed_scoring?: boolean }[],
  papers: { id: string /*"kcet-2024-physics"*/, subject, year, name /*"KCET 2024"*/, count }[],  // newest first
  flagged: number
}
```
`exam` is the exam's profile, the same object as `corpus/<exam>/exam.json`:
```ts
Profile = {
  id: string /*folder name, e.g. "kcet"*/, name /*"KCET"*/, full_label /*"Full KCET"*/,
  sections: { id, name, short_name, color: "amber"|"teal"|"purple"|"blue"|"rose"|"green",
              selection?: "single"|"multiple"|"typed" /*absent = the exam's*/,
              scoring?: { correct: number, wrong: number, partial?: number } /*absent = the exam's*/,
              paper?: { questions: number, duration_s: number } /*absent = the exam's paper*/,
              subsections?: { id, name, questions: number, answer_limit?: number /*answer any K of them*/,
                              selection?: "single"|"multiple"|"typed",
                              scoring?: { correct: number, wrong: number, partial?: number } }[] /*in paper order*/ }[] /*paper order*/,
  paper: { questions: number /*60*/, duration_s: number /*4200 = 70 min*/ },
  quick: { seconds_per_question: number /*60*/, counts: number[] /*[10,20,30,45]*/, default_count: number /*20*/, max_count: number /*180*/ },
  past_paper_source_type: string /*"pyq": which questions build year papers*/,
  chapter_groups: { key: string /*compared with String(chapter.class)*/, label: string }[] /*absent = flat list*/,
  features: { out_of_syllabus: boolean },
  labels: { section, section_plural, chapter, chapter_plural, answer_key_kind, paper_note: string },
  scoring: { correct: number /*1*/, wrong: number /*0*/, partial?: number /*0*/ } /*marks*/,
  selection: "single"|"multiple"|"typed" /*the exam's default*/,
  timing: "shared"|"section" /*one clock for the test, or one clock per section*/
}
```
Marks are numbers with at most two decimals. A rule is resolved exam → section → subsection →
question, each step overriding the one before; `answer_limit` comes from the subsection only.
`timing: "section"` gives a full attempt one `section_windows` entry per section. The full data
contract is in [adding-an-exam.md](adding-an-exam.md).

## Attempts
- `POST /api/exams/{exam}/attempts` →
  `{mode: "mock"|"full"|"quick"|"chapter"|"year", subject?, count?, chapters?: string[], paper?: string, practice: boolean, timed: boolean, include_oos: boolean}`
  → 201 `{id}`. 409 `{error}` if no questions. 404 for an unknown exam, 400 for a `subject` that is not one of its sections.
  - mock: `paper.questions` Q in `paper.duration_s` (KCET: 60 Q, 70 min; practice && !timed → untimed). full: `paper.questions`
    per section in profile order (KCET: 180 Q), `sections × paper.duration_s` (KCET: 210 min).
  - quick: `count` Q at `quick.seconds_per_question` each (KCET: 1 min each; untimed if practice && !timed). chapter: needs
    `chapters`; timed only if `timed`.
  - year: `paper` id; the real paper in original order; `paper.duration_s × N ÷ paper.questions` (KCET: 70 min) unless
    practice && !timed.
  - `?detail=1` → 201 with the whole attempt detail (the same body as `GET /api/attempts/{id}`), so the runner needs
    no second request. Without it → 201 `{id}`.
- `GET /api/exams/{exam}/attempts` → `Attempt[]` (incl. `answered` count) newest first (expired ones are auto-submitted).
- `GET /api/attempts/{id}` →
```ts
{
  attempt: Attempt,
  questions: { id, subject, chapter, chapter_name, stem /*markdown + $latex$ / $$latex$$*/, options: string[] /*2 to 26, same format*/,
               images: string[] /*served at /img/<exam>/<name>*/, source_label /*"KCET 2024 · Q17"*/,
               selection: "single"|"multiple"|"typed", scoring: { correct, wrong, partial? },
               subsection?: string, subsection_name?: string, answer_limit?: number }[],
  responses: { qid, choice: 0|1|2|3|null, choices: number[] /*every option the student picked*/, text?: string /*the number typed*/, marked: boolean, time_ms: number, revealed: boolean }[],
  review: Record<qid, { qid, answer: number, accepted: number[], accepted_text?: string[] /*typed questions*/, correct: boolean, choice: number|null, choices: number[], text?: string, marks: number }>,  // all Qs once submitted; revealed Qs in practice mode
  deadline: number /*unix s, 0 = untimed*/, now: number /*server unix s, use to correct clock skew*/
}
Attempt = { id, exam: string /*"kcet"*/, subject: string /*section id or all*/, mode, practice, title, duration_s, started_at, submitted_at: number|null, score: number|null, max_score: number /*marks*/, total, answered,
            scoring: { correct, wrong, partial? } /*the attempt's marks, frozen at creation*/,
            paper?: string /*the year paper's id*/, chapters?: string[] /*the chapters picked*/, include_oos: boolean,
            section_windows?: { subject, starts_at, ends_at }[] /*unix s; only when the exam's timing is "section"*/,
            section_scores?: Record<section, { score, max_score, total }> /*per section marks of a submitted full test*/ }
```
  `choice` is the first option the student picked and is kept for older clients; `choices` holds them all. Marks are
  numbers with at most two decimals. A skipped question is worth zero and a wrong answer can be negative.
  `max_score` and `section_scores` are marks, not the number of right answers.
  Attempt-by-id routes stay flat: the attempt carries its `exam` and the handler resolves questions in that exam. A
  question id that is not in it is treated as removed, exactly like a deleted question.
- `DELETE /api/attempts/{id}` → discard an unsubmitted attempt.
- `PUT /api/attempts/{id}/responses/{qid}` `{choices: number[], choice?: number, text?: string /*typed questions: a decimal number, '' clears it*/, marked: boolean, time_ms: number /*cumulative on this question*/}` → `{ok}`. 409 after submit. Revealed answers can't change. 400 when a single-choice question gets more than one choice, 422 when the subsection's `answer_limit` is reached.
- `POST /api/attempts/{id}/reveal/{qid}` `{choices, text?, time_ms}` (practice only) → `{qid, answer, accepted, accepted_text?, correct, choice, choices, text?, marks}`; locks that answer.
- `POST /api/attempts/{id}/submit` → `Attempt` (with score). Server auto-submits once the deadline passes (10 s grace).
  `?detail=1` → 200 with the whole attempt detail (the same body as `GET /api/attempts/{id}`); without it → 200 `Attempt`.

## Stats
`GET /api/exams/{exam}/stats` →
```ts
{
  subjects: Record<subject, { answered, correct, skipped, unique, time_ms }>,
  chapters: { subject, chapter, name, answered, correct, skipped, time_ms }[],
  attempts: Attempt[] /*submitted, newest first*/,
  days: Record<"YYYY-MM-DD", number /*questions answered*/>
}
```

## Reports
`POST /api/reports` `{qid, note}` → `{ok}` ("this question looks wrong").

## Admin (owner dashboard)
`GET /api/admin/overview` → everything the `/admin` page shows, computed on demand (days in IST):
`today`/`week` totals (sign-ups, active students, tests finished, questions answered), `days` (last 30),
`retention` (by sign-up week, % active in weeks 1–4 after joining; `null` until that week is over),
`modes`/`subjects`/`kinds` usage, `hardest` chapters (30+ answers), `suspects` (8+ students, under 25%
match our key, one other option ≥ 50%), `reports`, `students`. One page over every exam: sign-ups, activity, retention,
`modes`, `kinds` and the student list stay global; the subject mix is `{exam, subject, started, finished}`, `hardest`,
`suspects` and `reports` each carry `exam`, and `exams` gives `{key, started, finished}` per exam.

`GET /api/admin/students/{id}?exam=<id>` → `{student: {id, name, joined, last_active}, stats, tests}`: one student's
progress in that exam. `stats` has the same shape as `/api/exams/{exam}/stats`; `tests` is every test they started
(finished or not), newest first. 404 `"No such student."` for an unknown id; 400 when `exam` is missing or unknown.

`POST /api/admin/students/{id}/recovery` → `{name, recovery_code}`: a new code for a student who lost theirs. Their
old code stops working. It doesn't change their password or sign them out. Logged server-side.

Access: only account **ids** listed in `KCET_ADMINS` (comma-separated, in `/opt/kcet/.env`). Anyone else
gets 404; logged out gets 401. Ids, not names, because anyone can sign up and claim a listed name.
Take an id off the list before deleting that account (SQLite can hand the last id to the next sign-up).

## Static
`/img/<exam>/<name>` question images (auth required; 404 for an unknown exam or a missing file). Everything else: SPA
(`index.html` fallback). `robots.txt` disallows all.

`GET /healthz` (no session) → `{"ok":true,"questions":7870,"version":"…","exams":["kcet"]}`.
